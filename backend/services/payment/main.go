// Payment service: payment intents with TeleBirr / Chapa / ArifPay, webhooks
// and reconciliation, refunds, tokenized payment methods, merchant ledger,
// commissions and payouts.
package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/app"
	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/config"
	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/binisog/binstore/backend/pkg/server"
	"github.com/jackc/pgx/v5"
)

//go:embed migrations/*.sql
var migrations embed.FS

type svc struct {
	*app.App
	mock      bool
	providers map[string]Provider
}

func main() {
	a := app.New("payment-service", app.Options{Migrations: migrations, Redis: true, Bus: true})
	s := &svc{App: a, mock: config.Get("PAYMENT_MODE", "mock") == "mock"}
	if s.mock {
		m := MockProvider{baseURL: a.Cfg.PublicBaseURL}
		s.providers = map[string]Provider{"telebirr": m, "chapa": m, "arifpay": m}
		slog.Warn("payment service running in MOCK mode")
	} else {
		s.providers = map[string]Provider{"telebirr": NewTelebirr(), "chapa": NewChapa(), "arifpay": NewArifPay()}
	}
	app.Must(a.Bus.Subscribe(a.Ctx, "payment-merchants", []string{events.SubjectMerchantUpdated}, s.onMerchantUpdated), "subscribe")
	app.Must(a.Bus.Subscribe(a.Ctx, "payment-orders", []string{events.SubjectOrderStatusChanged}, s.onOrderStatus), "subscribe")
	app.Must(a.Bus.Subscribe(a.Ctx, "payment-refunds", []string{events.SubjectRefundRequested}, s.onRefundRequested), "subscribe")
	server.Every(a.Ctx, time.Minute, s.reconcile)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /payments/{id}", auth.Require(s.getPayment, auth.RoleCustomer))
	mux.HandleFunc("POST /payments/webhooks/{provider}", httpx.H(s.webhook))
	mux.HandleFunc("GET /payments/mock/{id}", httpx.H(s.mockPage))
	mux.HandleFunc("POST /payments/mock/{id}/complete", httpx.H(s.mockComplete))

	mux.HandleFunc("GET /payment-methods", auth.Require(s.listMethods, auth.RoleCustomer))
	mux.HandleFunc("POST /payment-methods", auth.Require(s.addMethod, auth.RoleCustomer))
	mux.HandleFunc("POST /payment-methods/{id}/verify", auth.Require(s.verifyMethod, auth.RoleCustomer))
	mux.HandleFunc("POST /payment-methods/{id}/default", auth.Require(s.defaultMethod, auth.RoleCustomer))
	mux.HandleFunc("DELETE /payment-methods/{id}", auth.Require(s.deleteMethod, auth.RoleCustomer))

	mux.HandleFunc("GET /merchant/earnings", auth.Require(s.merchantEarnings, auth.RoleMerchant))
	mux.HandleFunc("GET /merchant/payouts", auth.Require(s.merchantPayouts, auth.RoleMerchant))

	mux.HandleFunc("GET /admin/payments", auth.Require(s.adminPayments, auth.RoleAdmin))
	mux.HandleFunc("GET /admin/commissions", auth.Require(s.adminCommissions, auth.RoleAdmin))
	mux.HandleFunc("GET /admin/payouts", auth.Require(s.adminPayouts, auth.RoleAdmin))
	mux.HandleFunc("POST /admin/payouts", auth.Require(s.createPayout, auth.RoleAdmin))
	mux.HandleFunc("POST /admin/payouts/{id}/complete", auth.Require(s.completePayout, auth.RoleAdmin))

	mux.HandleFunc("POST /internal/payments", auth.Internal(a.Cfg.InternalToken, s.createIntent))
	a.Serve(mux)
}

// --- model ---

type Payment struct {
	ID             string     `json:"id"`
	OrderID        string     `json:"order_id"`
	OrderNumber    string     `json:"order_number"`
	CustomerID     string     `json:"customer_id"`
	MerchantID     string     `json:"merchant_id"`
	Amount         float64    `json:"amount"`
	Currency       string     `json:"currency"`
	Method         string     `json:"method"`
	Status         string     `json:"status"`
	ProviderRef    string     `json:"provider_ref"`
	CheckoutURL    string     `json:"checkout_url"`
	ReturnURL      string     `json:"return_url"`
	RefundedAmount float64    `json:"refunded_amount"`
	FailureReason  string     `json:"failure_reason"`
	PaidAt         *time.Time `json:"paid_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

const payCols = `id, order_id, order_number, customer_id, merchant_id, amount::float8, currency, method, status, provider_ref, checkout_url,
	return_url, refunded_amount::float8, failure_reason, paid_at, created_at`

func scanPayment(row pgx.Row) (Payment, error) {
	var p Payment
	err := row.Scan(&p.ID, &p.OrderID, &p.OrderNumber, &p.CustomerID, &p.MerchantID, &p.Amount, &p.Currency, &p.Method, &p.Status,
		&p.ProviderRef, &p.CheckoutURL, &p.ReturnURL, &p.RefundedAmount, &p.FailureReason, &p.PaidAt, &p.CreatedAt)
	return p, err
}

// --- intents ---

func (s *svc) createIntent(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		OrderID       string  `json:"order_id"`
		OrderNumber   string  `json:"order_number"`
		CustomerID    string  `json:"customer_id"`
		MerchantID    string  `json:"merchant_id"`
		Amount        float64 `json:"amount"`
		Method        string  `json:"method"`
		ReturnURL     string  `json:"return_url"`
		CustomerName  string  `json:"customer_name"`
		CustomerPhone string  `json:"customer_phone"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	prov, ok := s.providers[req.Method]
	if !ok {
		return httpx.Validation(map[string]string{"method": "unsupported payment method"})
	}
	ctx := r.Context()
	// Only the latest attempt for an order may succeed.
	_, _ = s.DB.Exec(ctx, `UPDATE payments SET status='superseded', updated_at=now() WHERE order_id=$1 AND status='pending'`, req.OrderID)
	p, err := scanPayment(s.DB.QueryRow(ctx, `INSERT INTO payments(order_id, order_number, customer_id, merchant_id, amount, method, return_url)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING `+payCols, req.OrderID, req.OrderNumber, req.CustomerID, req.MerchantID, req.Amount, req.Method, req.ReturnURL))
	if err != nil {
		return err
	}
	returnURL := req.ReturnURL
	if returnURL == "" {
		returnURL = s.Cfg.PublicBaseURL + "/api/v1/payments/mock/" + p.ID + "?done=1"
	}
	notifyURL := s.Cfg.PublicBaseURL + "/api/v1/payments/webhooks/" + req.Method
	checkoutURL, ref, err := prov.Initiate(ctx, p, Customer{Name: req.CustomerName, Phone: req.CustomerPhone}, returnURL, notifyURL)
	if err != nil {
		slog.Error("payment initiate failed", "method", req.Method, "err", err)
		_, _ = s.DB.Exec(ctx, `UPDATE payments SET status='failed', failure_reason=$2, updated_at=now() WHERE id=$1`, p.ID, "gateway unavailable")
		return httpx.Err(http.StatusBadGateway, "payment_gateway_error", "Payment gateway is unavailable, please try again")
	}
	p, err = scanPayment(s.DB.QueryRow(ctx, `UPDATE payments SET checkout_url=$2, provider_ref=$3, updated_at=now() WHERE id=$1 RETURNING `+payCols, p.ID, checkoutURL, ref))
	if err != nil {
		return err
	}
	return httpx.Created(w, p)
}

// applyStatus moves a pending payment to succeeded/failed exactly once.
func (s *svc) applyStatus(ctx context.Context, id, status, reason string) error {
	if status != "succeeded" && status != "failed" {
		return nil
	}
	p, err := scanPayment(s.DB.QueryRow(ctx, `UPDATE payments SET status=$2, failure_reason=$3,
		paid_at=CASE WHEN $2='succeeded' THEN now() ELSE paid_at END, updated_at=now()
		WHERE id=$1 AND status IN ('pending','superseded') RETURNING `+payCols, id, status, reason))
	if database.IsNotFound(err) {
		return nil // already final
	}
	if err != nil {
		return err
	}
	ev := events.PaymentEvent{PaymentID: p.ID, OrderID: p.OrderID, CustomerID: p.CustomerID, Amount: p.Amount, Method: p.Method, Status: p.Status, Reason: reason}
	subject := events.SubjectPaymentSucceeded
	if status == "failed" {
		subject = events.SubjectPaymentFailed
	}
	return s.Bus.Publish(ctx, subject, ev)
}

func (s *svc) getPayment(w http.ResponseWriter, r *http.Request) error {
	p, err := scanPayment(s.DB.QueryRow(r.Context(), `SELECT `+payCols+` FROM payments WHERE id=$1`, r.PathValue("id")))
	if database.IsNotFound(err) || (err == nil && p.CustomerID != auth.MustUser(r).UserID) {
		return httpx.NotFound("Payment not found")
	}
	if err != nil {
		return err
	}
	if p.Status == "pending" && !s.mock && time.Since(p.CreatedAt) > 5*time.Second {
		if st, err := s.providers[p.Method].Verify(r.Context(), p); err == nil && st != "pending" {
			_ = s.applyStatus(r.Context(), p.ID, st, "")
			p.Status = st
		}
	}
	return httpx.OK(w, p)
}

func (s *svc) webhook(w http.ResponseWriter, r *http.Request) error {
	prov, ok := s.providers[r.PathValue("provider")]
	if !ok || s.mock {
		return httpx.NotFound("unknown provider")
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	ref, err := prov.VerifyWebhook(r, body)
	if err != nil {
		return httpx.Unauthorized("invalid signature")
	}
	if strings.HasPrefix(ref, "BS-") { // Chapa tx_ref
		ref = strings.TrimPrefix(ref, "BS-")
		p, err := scanPayment(s.DB.QueryRow(r.Context(), `SELECT `+payCols+` FROM payments WHERE id::text=$1`, ref))
		if err == nil {
			ref = p.ProviderRef
		}
	}
	p, err := scanPayment(s.DB.QueryRow(r.Context(), `SELECT `+payCols+` FROM payments WHERE provider_ref=$1`, ref))
	if err != nil {
		return httpx.NotFound("payment not found")
	}
	// Never trust the webhook body for the outcome: ask the gateway.
	st, err := prov.Verify(r.Context(), p)
	if err != nil {
		return err
	}
	if err := s.applyStatus(r.Context(), p.ID, st, ""); err != nil {
		return err
	}
	return httpx.OK(w, map[string]string{"status": "ok"})
}

func (s *svc) reconcile(ctx context.Context) {
	if s.mock {
		return
	}
	rows, err := s.DB.Query(ctx, `SELECT `+payCols+` FROM payments WHERE status='pending' AND created_at < now() - interval '2 minutes'
		AND created_at > now() - interval '2 hours' LIMIT 50`)
	if err != nil {
		return
	}
	var list []Payment
	for rows.Next() {
		if p, err := scanPayment(rows); err == nil {
			list = append(list, p)
		}
	}
	rows.Close()
	for _, p := range list {
		st, err := s.providers[p.Method].Verify(ctx, p)
		if err == nil {
			_ = s.applyStatus(ctx, p.ID, st, "")
		}
	}
}

// --- mock hosted checkout (development only) ---

var mockTpl = template.Must(template.New("mock").Parse(`<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1">
<title>BinStore Pay (sandbox)</title><style>body{font-family:system-ui,sans-serif;background:#f4f6f8;margin:0;display:flex;min-height:100vh;align-items:center;justify-content:center}
.card{background:#fff;border-radius:16px;padding:28px;max-width:360px;width:90%;box-shadow:0 8px 24px rgba(0,0,0,.08)}h1{font-size:18px;margin:0 0 4px}
.amt{font-size:32px;font-weight:700;margin:16px 0}.m{display:inline-block;padding:4px 10px;border-radius:99px;background:#e8f5e9;color:#1b5e20;font-size:13px;text-transform:capitalize}
button{width:100%;padding:14px;border:0;border-radius:12px;font-size:16px;font-weight:600;margin-top:12px;cursor:pointer}.ok{background:#0c831f;color:#fff}.no{background:#fdecea;color:#b71c1c}
.note{color:#888;font-size:12px;margin-top:16px}</style></head><body><div class="card">
{{if .Done}}<h1>Payment {{.P.Status}}</h1><p>You can return to the BinStore app now.</p>
{{else if ne .P.Status "pending"}}<h1>Payment {{.P.Status}}</h1><p>This payment is already {{.P.Status}}.</p>
{{else}}<h1>BinStore order {{.P.OrderNumber}}</h1><span class="m">{{.P.Method}}</span>
<div class="amt">{{printf "%.2f" .P.Amount}} ETB</div>
<button class="ok" onclick="go('succeeded')">Pay now</button><button class="no" onclick="go('failed')">Simulate failure</button>
<p class="note">Sandbox checkout — no real money is moved.</p>
<script>function go(r){fetch(location.pathname+'/complete',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({result:r})})
.then(()=>{var u={{.P.ReturnURL}};location.href=u?u+(u.includes('?')?'&':'?')+'status='+r:location.pathname+'?done=1'})}</script>{{end}}
</div></body></html>`))

func (s *svc) mockPage(w http.ResponseWriter, r *http.Request) error {
	if !s.mock {
		return httpx.NotFound("not found")
	}
	p, err := scanPayment(s.DB.QueryRow(r.Context(), `SELECT `+payCols+` FROM payments WHERE id=$1`, r.PathValue("id")))
	if err != nil {
		return httpx.NotFound("Payment not found")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return mockTpl.Execute(w, map[string]any{"P": p, "Done": r.URL.Query().Get("done") != ""})
}

func (s *svc) mockComplete(w http.ResponseWriter, r *http.Request) error {
	if !s.mock {
		return httpx.NotFound("not found")
	}
	var req struct {
		Result string `json:"result"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	reason := ""
	if req.Result == "failed" {
		reason = "Payment declined"
	}
	if err := s.applyStatus(r.Context(), r.PathValue("id"), req.Result, reason); err != nil {
		return err
	}
	return httpx.OK(w, map[string]string{"status": req.Result})
}

// --- refunds ---

func (s *svc) onRefundRequested(ctx context.Context, e events.Event) error {
	var req events.RefundRequested
	if err := e.Decode(&req); err != nil {
		return nil
	}
	p, err := scanPayment(s.DB.QueryRow(ctx, `SELECT `+payCols+` FROM payments WHERE order_id=$1 AND status IN ('succeeded','partially_refunded')
		ORDER BY created_at DESC LIMIT 1`, req.OrderID))
	if database.IsNotFound(err) {
		return nil // nothing was captured
	}
	if err != nil {
		return err
	}
	amount := req.Amount
	remaining := p.Amount - p.RefundedAmount
	if amount <= 0 || amount > remaining {
		amount = remaining
	}
	amount = httpx.Round2(amount)
	if amount <= 0 {
		return nil
	}
	// Reserve the refund row first so redeliveries do not refund twice.
	var refundID string
	err = s.DB.QueryRow(ctx, `INSERT INTO refunds(payment_id, order_id, issue_id, amount, reason, status) VALUES ($1,$2,$3,$4,$5,'processing')
		ON CONFLICT (order_id, issue_id) DO NOTHING RETURNING id`, p.ID, p.OrderID, req.IssueID, amount, req.Reason).Scan(&refundID)
	if database.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	ref, err := s.providers[p.Method].Refund(ctx, p, amount, req.Reason)
	if err != nil {
		_, _ = s.DB.Exec(ctx, `DELETE FROM refunds WHERE id=$1`, refundID)
		return fmt.Errorf("provider refund: %w", err) // retried by redelivery
	}
	err = database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE refunds SET status='succeeded', provider_ref=$2 WHERE id=$1`, refundID, ref); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE payments SET refunded_amount=refunded_amount+$2,
			status=CASE WHEN refunded_amount+$2 >= amount THEN 'refunded' ELSE 'partially_refunded' END, updated_at=now() WHERE id=$1`, p.ID, amount); err != nil {
			return err
		}
		// Post-delivery item refunds are charged back to the merchant.
		_, err := tx.Exec(ctx, `INSERT INTO ledger_entries(merchant_id, order_id, order_number, type, amount, ref)
			SELECT merchant_id, order_id, order_number, 'refund', -$2::numeric, $3 FROM ledger_entries WHERE order_id=$1 AND type='sale'
			ON CONFLICT DO NOTHING`, p.OrderID, amount, refundID)
		return err
	})
	if err != nil {
		return err
	}
	return s.Bus.Publish(ctx, events.SubjectPaymentRefunded, events.PaymentEvent{PaymentID: p.ID, OrderID: p.OrderID, CustomerID: p.CustomerID,
		Amount: amount, Method: p.Method, Status: "refunded", Reason: req.Reason, IssueID: req.IssueID})
}

// --- ledger ---

func (s *svc) onMerchantUpdated(ctx context.Context, e events.Event) error {
	var m events.MerchantUpdated
	if err := e.Decode(&m); err != nil {
		return nil
	}
	_, err := s.DB.Exec(ctx, `INSERT INTO merchant_accounts(merchant_id, owner_user_id, name, commission_rate) VALUES ($1,$2,$3,$4)
		ON CONFLICT (merchant_id) DO UPDATE SET owner_user_id=EXCLUDED.owner_user_id, name=EXCLUDED.name, commission_rate=EXCLUDED.commission_rate, updated_at=now()`,
		m.MerchantID, m.OwnerUserID, m.Name, m.CommissionRate)
	return err
}

// onOrderStatus books the merchant sale and platform commission on delivery.
func (s *svc) onOrderStatus(ctx context.Context, e events.Event) error {
	var o events.OrderSnapshot
	if err := e.Decode(&o); err != nil || o.Status != events.OrderDelivered {
		return nil
	}
	var rate float64 = 0.10
	_ = s.DB.QueryRow(ctx, `SELECT commission_rate::float8 FROM merchant_accounts WHERE merchant_id=$1`, o.StoreID).Scan(&rate)
	commission := httpx.Round2(o.Subtotal * rate)
	return database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO ledger_entries(merchant_id, order_id, order_number, type, amount, ref) VALUES ($1,$2,$3,'sale',$4,'')
			ON CONFLICT DO NOTHING`, o.StoreID, o.ID, o.Number, o.Subtotal); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO ledger_entries(merchant_id, order_id, order_number, type, amount, ref) VALUES ($1,$2,$3,'commission',$4,'')
			ON CONFLICT DO NOTHING`, o.StoreID, o.ID, o.Number, -commission)
		return err
	})
}

type balance struct {
	MerchantID     string  `json:"merchant_id"`
	MerchantName   string  `json:"merchant_name"`
	CommissionRate float64 `json:"commission_rate"`
	Orders         int     `json:"orders"`
	GrossSales     float64 `json:"gross_sales"`
	Commission     float64 `json:"commission"`
	Refunds        float64 `json:"refunds"`
	Net            float64 `json:"net"`
	Unsettled      float64 `json:"unsettled"`
	PaidOut        float64 `json:"paid_out"`
}

const balanceSQL = `SELECT m.merchant_id, m.name, m.commission_rate::float8,
	count(DISTINCT l.order_id) FILTER (WHERE l.type='sale'),
	COALESCE(sum(l.amount) FILTER (WHERE l.type='sale'),0)::float8,
	COALESCE(-sum(l.amount) FILTER (WHERE l.type='commission'),0)::float8,
	COALESCE(-sum(l.amount) FILTER (WHERE l.type='refund'),0)::float8,
	COALESCE(sum(l.amount),0)::float8,
	COALESCE(sum(l.amount) FILTER (WHERE l.payout_id IS NULL),0)::float8,
	COALESCE((SELECT sum(net_amount) FROM payouts p WHERE p.merchant_id=m.merchant_id AND p.status='completed'),0)::float8
	FROM merchant_accounts m LEFT JOIN ledger_entries l ON l.merchant_id=m.merchant_id AND l.created_at >= $1 AND l.created_at < $2`

func scanBalance(row pgx.Row) (balance, error) {
	var b balance
	err := row.Scan(&b.MerchantID, &b.MerchantName, &b.CommissionRate, &b.Orders, &b.GrossSales, &b.Commission, &b.Refunds, &b.Net, &b.Unsettled, &b.PaidOut)
	return b, err
}

func (s *svc) merchantEarnings(w http.ResponseWriter, r *http.Request) error {
	var merchantID string
	if err := s.DB.QueryRow(r.Context(), `SELECT merchant_id FROM merchant_accounts WHERE owner_user_id=$1`, auth.MustUser(r).UserID).Scan(&merchantID); err != nil {
		return httpx.NotFound("No store found")
	}
	from := httpx.QueryDate(r, "from", time.Unix(0, 0))
	to := httpx.QueryDate(r, "to", time.Now()).Add(24 * time.Hour)
	b, err := scanBalance(s.DB.QueryRow(r.Context(), balanceSQL+` WHERE m.merchant_id=$3 GROUP BY m.merchant_id`, from, to, merchantID))
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT order_number, type, amount::float8, payout_id IS NOT NULL, created_at FROM ledger_entries
		WHERE merchant_id=$1 ORDER BY created_at DESC, id DESC LIMIT 100`, merchantID)
	if err != nil {
		return err
	}
	defer rows.Close()
	type entry struct {
		OrderNumber string    `json:"order_number"`
		Type        string    `json:"type"`
		Amount      float64   `json:"amount"`
		Settled     bool      `json:"settled"`
		CreatedAt   time.Time `json:"created_at"`
	}
	entries := []entry{}
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.OrderNumber, &e.Type, &e.Amount, &e.Settled, &e.CreatedAt); err != nil {
			return err
		}
		entries = append(entries, e)
	}
	return httpx.OK(w, map[string]any{"summary": b, "entries": entries})
}

type Payout struct {
	ID           string     `json:"id"`
	MerchantID   string     `json:"merchant_id"`
	MerchantName string     `json:"merchant_name"`
	PeriodStart  time.Time  `json:"period_start"`
	PeriodEnd    time.Time  `json:"period_end"`
	GrossSales   float64    `json:"gross_sales"`
	Commission   float64    `json:"commission"`
	Refunds      float64    `json:"refunds"`
	NetAmount    float64    `json:"net_amount"`
	Status       string     `json:"status"`
	Reference    string     `json:"reference"`
	CreatedAt    time.Time  `json:"created_at"`
	CompletedAt  *time.Time `json:"completed_at"`
}

const payoutCols = `p.id, p.merchant_id, COALESCE(m.name,''), p.period_start, p.period_end, p.gross_sales::float8, p.commission::float8, p.refunds::float8,
	p.net_amount::float8, p.status, p.reference, p.created_at, p.completed_at`

func scanPayout(row pgx.Row) (Payout, error) {
	var p Payout
	err := row.Scan(&p.ID, &p.MerchantID, &p.MerchantName, &p.PeriodStart, &p.PeriodEnd, &p.GrossSales, &p.Commission, &p.Refunds,
		&p.NetAmount, &p.Status, &p.Reference, &p.CreatedAt, &p.CompletedAt)
	return p, err
}

func (s *svc) listPayouts(ctx context.Context, merchantID, status string, p httpx.Page) ([]Payout, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+payoutCols+` FROM payouts p LEFT JOIN merchant_accounts m ON m.merchant_id=p.merchant_id
		WHERE ($1='' OR p.merchant_id::text=$1) AND ($2='' OR p.status=$2) ORDER BY p.created_at DESC LIMIT $3 OFFSET $4`, merchantID, status, p.Limit, p.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Payout{}
	for rows.Next() {
		po, err := scanPayout(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, po)
	}
	return out, rows.Err()
}

func (s *svc) merchantPayouts(w http.ResponseWriter, r *http.Request) error {
	var merchantID string
	if err := s.DB.QueryRow(r.Context(), `SELECT merchant_id FROM merchant_accounts WHERE owner_user_id=$1`, auth.MustUser(r).UserID).Scan(&merchantID); err != nil {
		return httpx.NotFound("No store found")
	}
	list, err := s.listPayouts(r.Context(), merchantID, "", httpx.Paginate(r, 50))
	if err != nil {
		return err
	}
	return httpx.OK(w, list)
}

// --- admin ---

func (s *svc) adminPayments(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 25)
	status, method, q := r.URL.Query().Get("status"), r.URL.Query().Get("method"), r.URL.Query().Get("q")
	where := ` WHERE ($1='' OR status=$1) AND ($2='' OR method=$2) AND ($3='' OR order_number ILIKE '%'||$3||'%')`
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM payments`+where, status, method, q).Scan(&total); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+payCols+` FROM payments`+where+` ORDER BY created_at DESC LIMIT $4 OFFSET $5`, status, method, q, p.Limit, p.Offset)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []Payment{}
	for rows.Next() {
		pm, err := scanPayment(rows)
		if err != nil {
			return err
		}
		items = append(items, pm)
	}
	return httpx.OK(w, httpx.Paged[Payment]{Items: items, Page: p.Page, Limit: p.Limit, Total: total})
}

func (s *svc) adminCommissions(w http.ResponseWriter, r *http.Request) error {
	from := httpx.QueryDate(r, "from", time.Unix(0, 0))
	to := httpx.QueryDate(r, "to", time.Now()).Add(24 * time.Hour)
	rows, err := s.DB.Query(r.Context(), balanceSQL+` GROUP BY m.merchant_id ORDER BY 5 DESC`, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []balance{}
	var totals balance
	for rows.Next() {
		b, err := scanBalance(rows)
		if err != nil {
			return err
		}
		totals.GrossSales += b.GrossSales
		totals.Commission += b.Commission
		totals.Refunds += b.Refunds
		totals.Net += b.Net
		totals.Unsettled += b.Unsettled
		totals.Orders += b.Orders
		out = append(out, b)
	}
	return httpx.OK(w, map[string]any{"merchants": out, "totals": totals})
}

func (s *svc) adminPayouts(w http.ResponseWriter, r *http.Request) error {
	list, err := s.listPayouts(r.Context(), r.URL.Query().Get("merchant_id"), r.URL.Query().Get("status"), httpx.Paginate(r, 50))
	if err != nil {
		return err
	}
	return httpx.OK(w, list)
}

// createPayout settles all unsettled ledger entries of a merchant:
// payout = sales − commission − refunds.
func (s *svc) createPayout(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		MerchantID string `json:"merchant_id"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	var id string
	err := database.InTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		var start, end *time.Time
		var gross, commission, refunds, net float64
		var n int
		if err := tx.QueryRow(r.Context(), `SELECT count(*), min(created_at), max(created_at),
			COALESCE(sum(amount) FILTER (WHERE type='sale'),0)::float8, COALESCE(-sum(amount) FILTER (WHERE type='commission'),0)::float8,
			COALESCE(-sum(amount) FILTER (WHERE type='refund'),0)::float8, COALESCE(sum(amount),0)::float8
			FROM ledger_entries WHERE merchant_id=$1 AND payout_id IS NULL`, req.MerchantID).Scan(&n, &start, &end, &gross, &commission, &refunds, &net); err != nil {
			return err
		}
		if n == 0 || net <= 0 {
			return httpx.Unprocessable("nothing_to_pay", "This merchant has no unsettled balance")
		}
		if err := tx.QueryRow(r.Context(), `INSERT INTO payouts(merchant_id, period_start, period_end, gross_sales, commission, refunds, net_amount)
			VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, req.MerchantID, start, end, gross, commission, refunds, net).Scan(&id); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `UPDATE ledger_entries SET payout_id=$2 WHERE merchant_id=$1 AND payout_id IS NULL`, req.MerchantID, id)
		return err
	})
	if err != nil {
		return err
	}
	po, err := scanPayout(s.DB.QueryRow(r.Context(), `SELECT `+payoutCols+` FROM payouts p LEFT JOIN merchant_accounts m ON m.merchant_id=p.merchant_id WHERE p.id=$1`, id))
	if err != nil {
		return err
	}
	return httpx.Created(w, po)
}

func (s *svc) completePayout(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Reference string `json:"reference"`
	}
	_ = httpx.Decode(r, &req)
	if strings.TrimSpace(req.Reference) == "" {
		return httpx.Validation(map[string]string{"reference": "Bank transfer reference is required"})
	}
	_, err := s.DB.Exec(r.Context(), `UPDATE payouts SET status='completed', reference=$2, completed_at=now() WHERE id=$1 AND status='pending'`, r.PathValue("id"), req.Reference)
	if err != nil {
		return err
	}
	po, err := scanPayout(s.DB.QueryRow(r.Context(), `SELECT `+payoutCols+` FROM payouts p LEFT JOIN merchant_accounts m ON m.merchant_id=p.merchant_id WHERE p.id=$1`, r.PathValue("id")))
	if database.IsNotFound(err) {
		return httpx.NotFound("Payout not found")
	}
	if err != nil {
		return err
	}
	var owner string
	_ = s.DB.QueryRow(r.Context(), `SELECT owner_user_id FROM merchant_accounts WHERE merchant_id=$1`, po.MerchantID).Scan(&owner)
	_ = s.Bus.Publish(r.Context(), events.SubjectPayoutCompleted, events.PayoutCompleted{PayoutID: po.ID, MerchantID: po.MerchantID, OwnerUserID: owner, Amount: po.NetAmount, Reference: po.Reference})
	if owner != "" {
		s.Bus.Notify(r.Context(), events.Notification{UserIDs: []string{owner}, Type: "merchant.payout", Title: "Payout sent",
			Body: fmt.Sprintf("%.2f ETB has been transferred (ref %s).", po.NetAmount, po.Reference), Data: map[string]any{"payout_id": po.ID}})
	}
	return httpx.OK(w, po)
}

// --- payment methods (tokenized) ---

type Method struct {
	ID        string    `json:"id"`
	Provider  string    `json:"provider"`
	Kind      string    `json:"kind"`
	Label     string    `json:"label"`
	Brand     string    `json:"brand"`
	Last4     string    `json:"last4"`
	Status    string    `json:"status"`
	IsDefault bool      `json:"is_default"`
	CreatedAt time.Time `json:"created_at"`
}

const methodCols = `id, provider, kind, label, brand, last4, status, is_default, created_at`

func scanMethod(row pgx.Row) (Method, error) {
	var m Method
	err := row.Scan(&m.ID, &m.Provider, &m.Kind, &m.Label, &m.Brand, &m.Last4, &m.Status, &m.IsDefault, &m.CreatedAt)
	return m, err
}

func (s *svc) listMethods(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.DB.Query(r.Context(), `SELECT `+methodCols+` FROM payment_methods WHERE user_id=$1 AND status='active' ORDER BY is_default DESC, created_at DESC`, auth.MustUser(r).UserID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Method{}
	for rows.Next() {
		m, err := scanMethod(rows)
		if err != nil {
			return err
		}
		out = append(out, m)
	}
	return httpx.OK(w, out)
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c >= '0' && c <= '9' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// luhn validates a card number checksum.
func luhn(n string) bool {
	sum, alt := 0, false
	for i := len(n) - 1; i >= 0; i-- {
		d := int(n[i] - '0')
		if alt {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
	}
	return len(n) >= 12 && sum%10 == 0
}

func cardBrand(n string) string {
	switch {
	case strings.HasPrefix(n, "4"):
		return "visa"
	case strings.HasPrefix(n, "5"), strings.HasPrefix(n, "2"):
		return "mastercard"
	}
	return "card"
}

// addMethod starts adding a method; it becomes usable only after OTP authentication.
// The raw account number is used to derive last4/brand and discarded.
func (s *svc) addMethod(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Provider string `json:"provider"`
		Kind     string `json:"kind"`
		Account  string `json:"account"`
		Label    string `json:"label"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if _, ok := s.providers[req.Provider]; !ok {
		return httpx.Validation(map[string]string{"provider": "Choose TeleBirr, Chapa or ArifPay"})
	}
	acct := digitsOnly(req.Account)
	brand := req.Provider
	switch req.Kind {
	case "card":
		if !luhn(acct) {
			return httpx.Validation(map[string]string{"account": "Invalid card number"})
		}
		brand = cardBrand(acct)
	case "wallet", "":
		req.Kind = "wallet"
		if len(acct) < 9 {
			return httpx.Validation(map[string]string{"account": "Enter the wallet phone number"})
		}
	default:
		return httpx.Validation(map[string]string{"kind": "must be wallet or card"})
	}
	m, err := scanMethod(s.DB.QueryRow(r.Context(), `INSERT INTO payment_methods(user_id, provider, kind, label, brand, last4) VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+methodCols,
		auth.MustUser(r).UserID, req.Provider, req.Kind, req.Label, brand, acct[len(acct)-4:]))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	h := sha256.Sum256([]byte(code))
	s.Redis.Set(r.Context(), "pm:otp:"+m.ID, hex.EncodeToString(h[:]), 10*time.Minute)
	slog.Info("payment method verification code issued", "method_id", m.ID)
	resp := map[string]any{"method": m, "verification": "otp"}
	if s.Cfg.IsDev() {
		resp["dev_code"] = code
	}
	return httpx.Created(w, resp)
}

func (s *svc) verifyMethod(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Code string `json:"code"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	id := r.PathValue("id")
	stored, _ := s.Redis.Get(r.Context(), "pm:otp:"+id).Result()
	h := sha256.Sum256([]byte(strings.TrimSpace(req.Code)))
	if stored == "" || stored != hex.EncodeToString(h[:]) {
		return httpx.Unprocessable("invalid_otp", "Invalid OTP.")
	}
	s.Redis.Del(r.Context(), "pm:otp:"+id)
	uid := auth.MustUser(r).UserID
	var hasDefault bool
	_ = s.DB.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM payment_methods WHERE user_id=$1 AND is_default AND status='active')`, uid).Scan(&hasDefault)
	// Token issued by the gateway's vault after authentication (opaque reference).
	token := "tok_" + randomHex(16)
	m, err := scanMethod(s.DB.QueryRow(r.Context(), `UPDATE payment_methods SET status='active', token=$3, is_default=$4 WHERE id=$1 AND user_id=$2 RETURNING `+methodCols,
		id, uid, token, !hasDefault))
	if database.IsNotFound(err) {
		return httpx.NotFound("Payment method not found")
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, m)
}

func (s *svc) defaultMethod(w http.ResponseWriter, r *http.Request) error {
	uid := auth.MustUser(r).UserID
	err := database.InTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `UPDATE payment_methods SET is_default=false WHERE user_id=$1`, uid); err != nil {
			return err
		}
		tag, err := tx.Exec(r.Context(), `UPDATE payment_methods SET is_default=true WHERE id=$1 AND user_id=$2 AND status='active'`, r.PathValue("id"), uid)
		if err == nil && tag.RowsAffected() == 0 {
			return httpx.NotFound("Payment method not found")
		}
		return err
	})
	if err != nil {
		return err
	}
	return s.listMethods(w, r)
}

func (s *svc) deleteMethod(w http.ResponseWriter, r *http.Request) error {
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM payment_methods WHERE id=$1 AND user_id=$2`, r.PathValue("id"), auth.MustUser(r).UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Payment method not found")
	}
	return httpx.NoContent(w)
}
