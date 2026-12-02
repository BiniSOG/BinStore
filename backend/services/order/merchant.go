package main

import (
	"net/http"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/httpx"
)

func (s *svc) myStoreID(r *http.Request) (string, error) {
	var id, status string
	err := s.DB.QueryRow(r.Context(), `SELECT id, status FROM stores WHERE owner_user_id=$1`, auth.MustUser(r).UserID).Scan(&id, &status)
	if database.IsNotFound(err) {
		return "", httpx.Forbidden("Register your store first")
	}
	if err != nil {
		return "", err
	}
	if status != "approved" {
		return "", httpx.Forbidden("Your store is not approved (status: " + status + ")")
	}
	return id, nil
}

func (s *svc) merchantOrders(w http.ResponseWriter, r *http.Request) error {
	storeID, err := s.myStoreID(r)
	if err != nil {
		return err
	}
	p := httpx.Paginate(r, 30)
	where := ` WHERE o.store_id=$1 AND o.status <> 'pending_payment'`
	args := []any{storeID}
	order := "o.created_at DESC"
	switch r.URL.Query().Get("tab") {
	case "active":
		// Orders the store still has to act on, most urgent promise time first.
		where += ` AND o.status IN ('placed','confirmed','packed','driver_assigned')`
		order = "o.promise_at ASC NULLS LAST"
	case "past":
		where += ` AND o.status IN ('on_the_way','delivered','cancelled','rejected')`
	}
	if st := r.URL.Query().Get("status"); st != "" {
		args = append(args, st)
		where += ` AND o.status=$2`
	}
	res, err := s.listOrders(r.Context(), where, order, args, p)
	if err != nil {
		return err
	}
	for i := range res.Items {
		res.Items[i].DeliveryOTP = "" // the store must never see the customer's code
	}
	return httpx.OK(w, res)
}

func (s *svc) storeOrder(r *http.Request) (Order, error) {
	storeID, err := s.myStoreID(r)
	if err != nil {
		return Order{}, err
	}
	o, err := s.getOrder(r.Context(), s.DB, r.PathValue("id"))
	if err != nil {
		return o, err
	}
	if o.StoreID != storeID || o.Status == events.OrderPendingPayment {
		return o, httpx.NotFound("Order not found")
	}
	o.DeliveryOTP = ""
	return o, nil
}

func (s *svc) merchantOrder(w http.ResponseWriter, r *http.Request) error {
	o, err := s.storeOrder(r)
	if err != nil {
		return err
	}
	return httpx.OK(w, o)
}

func (s *svc) merchantAct(w http.ResponseWriter, r *http.Request, from []string, to, note string) error {
	o, err := s.storeOrder(r)
	if err != nil {
		return err
	}
	o, err = s.transition(r.Context(), o.ID, from, to, "merchant", note)
	if err != nil {
		return err
	}
	o.DeliveryOTP = ""
	return httpx.OK(w, o)
}

func (s *svc) merchantAccept(w http.ResponseWriter, r *http.Request) error {
	return s.merchantAct(w, r, []string{events.OrderPlaced}, events.OrderConfirmed, "Accepted by store")
}

func (s *svc) merchantReject(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Reason string `json:"reason"`
	}
	_ = httpx.Decode(r, &req)
	if strings.TrimSpace(req.Reason) == "" {
		return httpx.Validation(map[string]string{"reason": "Please give a reason"})
	}
	return s.merchantAct(w, r, []string{events.OrderPlaced}, events.OrderRejected, req.Reason)
}

func (s *svc) merchantPacked(w http.ResponseWriter, r *http.Request) error {
	return s.merchantAct(w, r, []string{events.OrderConfirmed}, events.OrderPacked, "Packed and ready for pickup")
}

func (s *svc) merchantDashboard(w http.ResponseWriter, r *http.Request) error {
	storeID, err := s.myStoreID(r)
	if err != nil {
		return err
	}
	loc := httpx.Location()
	now := time.Now().In(loc)
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	var out struct {
		TodayOrders    int     `json:"today_orders"`
		TodaySales     float64 `json:"today_sales"`
		PendingAccept  int     `json:"pending_accept"`
		ToPack         int     `json:"to_pack"`
		AwaitingRider  int     `json:"awaiting_rider"`
		Rating         float64 `json:"rating"`
		RatingCount    int     `json:"rating_count"`
		TodayCancelled int     `json:"today_cancelled"`
	}
	err = s.DB.QueryRow(r.Context(), `SELECT
		count(*) FILTER (WHERE placed_at >= $2),
		COALESCE(sum(subtotal) FILTER (WHERE placed_at >= $2 AND status NOT IN ('cancelled','rejected')),0)::float8,
		count(*) FILTER (WHERE status='placed'),
		count(*) FILTER (WHERE status='confirmed'),
		count(*) FILTER (WHERE status IN ('packed','driver_assigned')),
		count(*) FILTER (WHERE cancelled_at >= $2)
		FROM orders WHERE store_id=$1 AND status <> 'pending_payment'`, storeID, startOfDay).
		Scan(&out.TodayOrders, &out.TodaySales, &out.PendingAccept, &out.ToPack, &out.AwaitingRider, &out.TodayCancelled)
	if err != nil {
		return err
	}
	_ = s.DB.QueryRow(r.Context(), `SELECT COALESCE(avg(stars),0)::float8, count(*) FROM ratings WHERE store_id=$1`, storeID).Scan(&out.Rating, &out.RatingCount)
	out.Rating = httpx.Round2(out.Rating)
	return httpx.OK(w, out)
}

// merchantSalesReport returns daily or weekly sales buckets from order data.
func (s *svc) merchantSalesReport(w http.ResponseWriter, r *http.Request) error {
	storeID, err := s.myStoreID(r)
	if err != nil {
		return err
	}
	loc := httpx.Location()
	now := time.Now().In(loc)
	period := r.URL.Query().Get("period")
	if period != "weekly" {
		period = "daily"
	}
	defFrom := now.AddDate(0, 0, -13)
	if period == "weekly" {
		defFrom = now.AddDate(0, 0, -7*11)
	}
	from := httpx.QueryDate(r, "from", time.Date(defFrom.Year(), defFrom.Month(), defFrom.Day(), 0, 0, 0, 0, loc))
	to := httpx.QueryDate(r, "to", now).Add(24 * time.Hour)
	trunc := "day"
	if period == "weekly" {
		trunc = "week"
	}
	type bucket struct {
		Period    time.Time `json:"period"`
		Orders    int       `json:"orders"`
		Sales     float64   `json:"sales"`
		Items     int       `json:"items"`
		Cancelled int       `json:"cancelled"`
		AvgOrder  float64   `json:"avg_order"`
	}
	rows, err := s.DB.Query(r.Context(), `SELECT date_trunc('`+trunc+`', o.placed_at AT TIME ZONE 'Africa/Addis_Ababa') AS p,
		count(*) FILTER (WHERE o.status NOT IN ('cancelled','rejected')),
		COALESCE(sum(o.subtotal) FILTER (WHERE o.status NOT IN ('cancelled','rejected')),0)::float8,
		COALESCE(sum((SELECT sum(quantity) FROM order_items WHERE order_id=o.id)) FILTER (WHERE o.status NOT IN ('cancelled','rejected')),0)::int,
		count(*) FILTER (WHERE o.status IN ('cancelled','rejected'))
		FROM orders o WHERE o.store_id=$1 AND o.placed_at >= $2 AND o.placed_at < $3 GROUP BY p ORDER BY p`, storeID, from, to)
	if err != nil {
		return err
	}
	buckets := []bucket{}
	var totals bucket
	for rows.Next() {
		var b bucket
		if err := rows.Scan(&b.Period, &b.Orders, &b.Sales, &b.Items, &b.Cancelled); err != nil {
			rows.Close()
			return err
		}
		if b.Orders > 0 {
			b.AvgOrder = httpx.Round2(b.Sales / float64(b.Orders))
		}
		totals.Orders += b.Orders
		totals.Sales += b.Sales
		totals.Items += b.Items
		totals.Cancelled += b.Cancelled
		buckets = append(buckets, b)
	}
	rows.Close()
	if totals.Orders > 0 {
		totals.AvgOrder = httpx.Round2(totals.Sales / float64(totals.Orders))
	}
	totals.Sales = httpx.Round2(totals.Sales)
	type top struct {
		ProductID string  `json:"product_id"`
		Name      string  `json:"name"`
		SKU       string  `json:"sku"`
		Quantity  int     `json:"quantity"`
		Revenue   float64 `json:"revenue"`
	}
	tops := []top{}
	trows, err := s.DB.Query(r.Context(), `SELECT i.product_id, max(i.name), max(i.sku), sum(i.quantity)::int, sum(i.line_total)::float8
		FROM order_items i JOIN orders o ON o.id=i.order_id
		WHERE o.store_id=$1 AND o.placed_at >= $2 AND o.placed_at < $3 AND o.status NOT IN ('cancelled','rejected','pending_payment')
		GROUP BY i.product_id ORDER BY 4 DESC LIMIT 10`, storeID, from, to)
	if err != nil {
		return err
	}
	for trows.Next() {
		var t top
		if err := trows.Scan(&t.ProductID, &t.Name, &t.SKU, &t.Quantity, &t.Revenue); err != nil {
			trows.Close()
			return err
		}
		tops = append(tops, t)
	}
	trows.Close()
	return httpx.OK(w, map[string]any{"period": period, "from": from, "to": to, "buckets": buckets, "totals": totals, "top_products": tops})
}
