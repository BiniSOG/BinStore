// Analytics service: maintains an order read model from events and serves
// admin KPIs (GMV, orders, on-time %, avg delivery time, cancellation rate)
// filtered by sub city / store / date, plus downloadable CSV reports.
package main

import (
	"context"
	"embed"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/binisog/binstore/backend/pkg/app"
	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/jackc/pgx/v5"
)

//go:embed migrations/*.sql
var migrations embed.FS

type svc struct{ *app.App }

func main() {
	a := app.New("analytics-service", app.Options{Migrations: migrations, Bus: true})
	s := &svc{a}
	app.Must(a.Bus.Subscribe(a.Ctx, "analytics-orders", []string{events.SubjectOrderStatusChanged}, s.onOrder), "subscribe")
	mux := http.NewServeMux()
	adm := func(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
		return auth.Require(h, auth.RoleAdmin)
	}
	mux.HandleFunc("GET /admin/analytics/kpis", adm(s.kpis))
	mux.HandleFunc("GET /admin/analytics/timeseries", adm(s.timeseries))
	mux.HandleFunc("GET /admin/analytics/subcities", adm(s.subcities))
	mux.HandleFunc("GET /admin/analytics/stores", adm(s.stores))
	mux.HandleFunc("GET /admin/reports/top-skus", adm(s.topSKUs))
	mux.HandleFunc("GET /admin/reports/orders", adm(s.ordersReport))
	a.Serve(mux)
}

func (s *svc) onOrder(ctx context.Context, e events.Event) error {
	var o events.OrderSnapshot
	if err := e.Decode(&o); err != nil || o.ID == "" {
		return nil
	}
	var minutes *float64
	var onTime *bool
	if o.DeliveredAt != nil && o.PlacedAt != nil {
		m := httpx.Round2(o.DeliveredAt.Sub(*o.PlacedAt).Minutes())
		minutes = &m
		if o.PromiseAt != nil {
			ot := !o.DeliveredAt.After(o.PromiseAt.Add(2 * time.Minute)) // ±2 min tolerance
			onTime = &ot
		}
	}
	return database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO order_facts(order_id, order_number, store_id, store_name, customer_id, subcity, status, payment_method,
			subtotal, discount, delivery_fee, tip, total, created_at, placed_at, promise_at, delivered_at, cancelled_at, delivery_minutes, on_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
			ON CONFLICT (order_id) DO UPDATE SET status=EXCLUDED.status, store_name=EXCLUDED.store_name, subtotal=EXCLUDED.subtotal,
			  discount=EXCLUDED.discount, total=EXCLUDED.total, placed_at=COALESCE(EXCLUDED.placed_at, order_facts.placed_at),
			  promise_at=EXCLUDED.promise_at, delivered_at=EXCLUDED.delivered_at, cancelled_at=EXCLUDED.cancelled_at,
			  delivery_minutes=EXCLUDED.delivery_minutes, on_time=EXCLUDED.on_time, updated_at=now()`,
			o.ID, o.Number, o.StoreID, o.StoreName, o.CustomerID, o.Subcity, o.Status, o.PaymentMethod, o.Subtotal, o.Discount,
			o.DeliveryFee, o.Tip, o.Total, o.CreatedAt, o.PlacedAt, o.PromiseAt, o.DeliveredAt, o.CancelledAt, minutes, onTime); err != nil {
			return err
		}
		for _, it := range o.Items {
			if _, err := tx.Exec(ctx, `INSERT INTO order_item_facts(order_id, product_id, sku, name, quantity, line_total) VALUES ($1,$2,$3,$4,$5,$6)
				ON CONFLICT (order_id, product_id) DO NOTHING`, o.ID, it.ProductID, it.SKU, it.Name, it.Quantity, it.LineTotal); err != nil {
				return err
			}
		}
		return nil
	})
}

// filter reads from/to/subcity/store_id; defaults to the last 30 days.
type filter struct {
	from, to         time.Time
	subcity, storeID string
}

func readFilter(r *http.Request) filter {
	loc := httpx.Location()
	now := time.Now().In(loc)
	def := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -29)
	return filter{
		from:    httpx.QueryDate(r, "from", def),
		to:      httpx.QueryDate(r, "to", now).Add(24 * time.Hour).Truncate(time.Second),
		subcity: r.URL.Query().Get("subcity"),
		storeID: r.URL.Query().Get("store_id"),
	}
}

const factWhere = ` WHERE f.placed_at >= $1 AND f.placed_at < $2 AND ($3='' OR f.subcity=$3) AND ($4='' OR f.store_id::text=$4)`

func (f filter) args() []any { return []any{f.from, f.to, f.subcity, f.storeID} }

type KPIs struct {
	GMV              float64 `json:"gmv"`
	Orders           int     `json:"orders"`
	Delivered        int     `json:"delivered"`
	Cancelled        int     `json:"cancelled"`
	OnTimePct        float64 `json:"on_time_pct"`
	AvgDeliveryMin   float64 `json:"avg_delivery_minutes"`
	CancellationRate float64 `json:"cancellation_rate"`
	AvgOrderValue    float64 `json:"avg_order_value"`
	UniqueCustomers  int     `json:"unique_customers"`
	DiscountsGiven   float64 `json:"discounts_given"`
	DeliveredUnder30 float64 `json:"delivered_under_30_pct"`
}

func (s *svc) computeKPIs(ctx context.Context, f filter) (KPIs, error) {
	var k KPIs
	var onTime, timed, under30 int
	err := s.DB.QueryRow(ctx, `SELECT
		COALESCE(sum(total) FILTER (WHERE status NOT IN ('cancelled','rejected')),0)::float8,
		count(*),
		count(*) FILTER (WHERE status='delivered'),
		count(*) FILTER (WHERE status IN ('cancelled','rejected')),
		count(*) FILTER (WHERE on_time),
		count(*) FILTER (WHERE on_time IS NOT NULL),
		COALESCE(avg(delivery_minutes),0)::float8,
		count(DISTINCT customer_id),
		COALESCE(sum(discount),0)::float8,
		count(*) FILTER (WHERE delivery_minutes <= 30)
		FROM order_facts f`+factWhere, f.args()...).
		Scan(&k.GMV, &k.Orders, &k.Delivered, &k.Cancelled, &onTime, &timed, &k.AvgDeliveryMin, &k.UniqueCustomers, &k.DiscountsGiven, &under30)
	if err != nil {
		return k, err
	}
	if timed > 0 {
		k.OnTimePct = httpx.Round2(float64(onTime) * 100 / float64(timed))
	}
	if k.Delivered > 0 {
		k.DeliveredUnder30 = httpx.Round2(float64(under30) * 100 / float64(k.Delivered))
	}
	if k.Orders > 0 {
		k.CancellationRate = httpx.Round2(float64(k.Cancelled) * 100 / float64(k.Orders))
	}
	if n := k.Orders - k.Cancelled; n > 0 {
		k.AvgOrderValue = httpx.Round2(k.GMV / float64(n))
	}
	k.GMV, k.AvgDeliveryMin, k.DiscountsGiven = httpx.Round2(k.GMV), httpx.Round2(k.AvgDeliveryMin), httpx.Round2(k.DiscountsGiven)
	return k, nil
}

func (s *svc) kpis(w http.ResponseWriter, r *http.Request) error {
	f := readFilter(r)
	cur, err := s.computeKPIs(r.Context(), f)
	if err != nil {
		return err
	}
	// Previous period of equal length for trend arrows.
	span := f.to.Sub(f.from)
	prev, err := s.computeKPIs(r.Context(), filter{from: f.from.Add(-span), to: f.from, subcity: f.subcity, storeID: f.storeID})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"from": f.from, "to": f.to, "subcity": f.subcity, "current": cur, "previous": prev})
}

func (s *svc) timeseries(w http.ResponseWriter, r *http.Request) error {
	f := readFilter(r)
	rows, err := s.DB.Query(r.Context(), `SELECT (f.placed_at AT TIME ZONE 'Africa/Addis_Ababa')::date AS d,
		count(*), COALESCE(sum(total) FILTER (WHERE status NOT IN ('cancelled','rejected')),0)::float8,
		count(*) FILTER (WHERE status IN ('cancelled','rejected')), COALESCE(avg(delivery_minutes),0)::float8
		FROM order_facts f`+factWhere+` GROUP BY d ORDER BY d`, f.args()...)
	if err != nil {
		return err
	}
	defer rows.Close()
	type pt struct {
		Date        string  `json:"date"`
		Orders      int     `json:"orders"`
		GMV         float64 `json:"gmv"`
		Cancelled   int     `json:"cancelled"`
		AvgDelivery float64 `json:"avg_delivery_minutes"`
	}
	out := []pt{}
	for rows.Next() {
		var p pt
		var d time.Time
		if err := rows.Scan(&d, &p.Orders, &p.GMV, &p.Cancelled, &p.AvgDelivery); err != nil {
			return err
		}
		p.Date = d.Format("2006-01-02")
		p.AvgDelivery = httpx.Round2(p.AvgDelivery)
		out = append(out, p)
	}
	return httpx.OK(w, out)
}

func (s *svc) subcities(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.DB.Query(r.Context(), `SELECT DISTINCT subcity FROM order_facts WHERE subcity <> '' ORDER BY subcity`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var sc string
		if err := rows.Scan(&sc); err != nil {
			return err
		}
		out = append(out, sc)
	}
	return httpx.OK(w, out)
}

func (s *svc) stores(w http.ResponseWriter, r *http.Request) error {
	f := readFilter(r)
	rows, err := s.DB.Query(r.Context(), `SELECT f.store_id, max(f.store_name), count(*),
		COALESCE(sum(total) FILTER (WHERE status NOT IN ('cancelled','rejected')),0)::float8,
		COALESCE(avg(delivery_minutes),0)::float8, count(*) FILTER (WHERE status IN ('cancelled','rejected'))
		FROM order_facts f`+factWhere+` GROUP BY f.store_id ORDER BY 4 DESC LIMIT 20`, f.args()...)
	if err != nil {
		return err
	}
	defer rows.Close()
	type st struct {
		StoreID     string  `json:"store_id"`
		StoreName   string  `json:"store_name"`
		Orders      int     `json:"orders"`
		GMV         float64 `json:"gmv"`
		AvgDelivery float64 `json:"avg_delivery_minutes"`
		Cancelled   int     `json:"cancelled"`
	}
	out := []st{}
	for rows.Next() {
		var x st
		if err := rows.Scan(&x.StoreID, &x.StoreName, &x.Orders, &x.GMV, &x.AvgDelivery, &x.Cancelled); err != nil {
			return err
		}
		x.AvgDelivery = httpx.Round2(x.AvgDelivery)
		out = append(out, x)
	}
	return httpx.OK(w, out)
}

func writeCSV(w http.ResponseWriter, name string, header []string, rows [][]string) error {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	cw := csv.NewWriter(w)
	_ = cw.Write(header)
	_ = cw.WriteAll(rows)
	cw.Flush()
	return cw.Error()
}

func money(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

// topSKUs is the "Top Selling SKUs" report, downloadable as CSV with ?format=csv.
func (s *svc) topSKUs(w http.ResponseWriter, r *http.Request) error {
	f := readFilter(r)
	limit := httpx.QueryInt(r, "limit", 50)
	args := append(f.args(), limit)
	rows, err := s.DB.Query(r.Context(), `SELECT i.sku, max(i.name), sum(i.quantity)::int, sum(i.line_total)::float8, count(DISTINCT i.order_id)
		FROM order_item_facts i JOIN order_facts f ON f.order_id=i.order_id`+factWhere+` AND f.status NOT IN ('cancelled','rejected')
		GROUP BY i.sku ORDER BY 3 DESC LIMIT $5`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	type sku struct {
		SKU      string  `json:"sku"`
		Name     string  `json:"name"`
		Quantity int     `json:"quantity"`
		Revenue  float64 `json:"revenue"`
		Orders   int     `json:"orders"`
	}
	out := []sku{}
	for rows.Next() {
		var x sku
		if err := rows.Scan(&x.SKU, &x.Name, &x.Quantity, &x.Revenue, &x.Orders); err != nil {
			return err
		}
		out = append(out, x)
	}
	if r.URL.Query().Get("format") == "csv" {
		recs := make([][]string, len(out))
		for i, x := range out {
			recs[i] = []string{strconv.Itoa(i + 1), x.SKU, x.Name, strconv.Itoa(x.Quantity), strconv.Itoa(x.Orders), money(x.Revenue)}
		}
		name := fmt.Sprintf("top-selling-skus_%s_%s.csv", f.from.Format("20060102"), f.to.Add(-time.Second).Format("20060102"))
		return writeCSV(w, name, []string{"rank", "sku", "name", "units_sold", "orders", "revenue_etb"}, recs)
	}
	return httpx.OK(w, out)
}

// ordersReport exports order-level data for custom analysis.
func (s *svc) ordersReport(w http.ResponseWriter, r *http.Request) error {
	f := readFilter(r)
	rows, err := s.DB.Query(r.Context(), `SELECT order_number, store_name, subcity, status, payment_method, subtotal::float8, discount::float8,
		delivery_fee::float8, tip::float8, total::float8, placed_at, delivered_at, delivery_minutes::float8, on_time
		FROM order_facts f`+factWhere+` ORDER BY placed_at`, f.args()...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var recs [][]string
	for rows.Next() {
		var num, store, sc, st, pm string
		var sub, disc, fee, tip, total float64
		var placed time.Time
		var delivered *time.Time
		var mins *float64
		var onTime *bool
		if err := rows.Scan(&num, &store, &sc, &st, &pm, &sub, &disc, &fee, &tip, &total, &placed, &delivered, &mins, &onTime); err != nil {
			return err
		}
		del, m, ot := "", "", ""
		if delivered != nil {
			del = delivered.In(httpx.Location()).Format(time.DateTime)
		}
		if mins != nil {
			m = money(*mins)
		}
		if onTime != nil {
			ot = strconv.FormatBool(*onTime)
		}
		recs = append(recs, []string{num, store, sc, st, pm, money(sub), money(disc), money(fee), money(tip), money(total),
			placed.In(httpx.Location()).Format(time.DateTime), del, m, ot})
	}
	return writeCSV(w, "orders-report.csv", []string{"order", "store", "subcity", "status", "payment_method", "subtotal", "discount",
		"delivery_fee", "tip", "total", "placed_at", "delivered_at", "delivery_minutes", "on_time"}, recs)
}
