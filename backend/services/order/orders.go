package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/jackc/pgx/v5"
)

type Item struct {
	ID        string  `json:"id"`
	ProductID string  `json:"product_id"`
	SKU       string  `json:"sku"`
	Name      string  `json:"name"`
	Unit      string  `json:"unit"`
	ImageURL  string  `json:"image_url"`
	UnitPrice float64 `json:"unit_price"`
	Quantity  int     `json:"quantity"`
	LineTotal float64 `json:"line_total"`
}

type TimelineEntry struct {
	Status    string    `json:"status"`
	Note      string    `json:"note"`
	Actor     string    `json:"actor"`
	CreatedAt time.Time `json:"created_at"`
}

type Rating struct {
	Stars       int       `json:"stars"`
	DriverStars *int      `json:"driver_stars"`
	Feedback    string    `json:"feedback"`
	CreatedAt   time.Time `json:"created_at"`
}

type Order struct {
	ID             string          `json:"id"`
	Number         string          `json:"number"`
	CustomerID     string          `json:"customer_id"`
	CustomerName   string          `json:"customer_name"`
	CustomerPhone  string          `json:"customer_phone,omitempty"`
	StoreID        string          `json:"store_id"`
	StoreName      string          `json:"store_name"`
	StorePhone     string          `json:"store_phone"`
	StoreAddress   string          `json:"store_address"`
	StoreLat       float64         `json:"store_lat"`
	StoreLng       float64         `json:"store_lng"`
	StoreOwnerID   string          `json:"-"`
	Status         string          `json:"status"`
	Subtotal       float64         `json:"subtotal"`
	Discount       float64         `json:"discount"`
	DeliveryFee    float64         `json:"delivery_fee"`
	Tip            float64         `json:"tip"`
	Total          float64         `json:"total"`
	RefundedAmount float64         `json:"refunded_amount"`
	CouponCode     string          `json:"coupon_code"`
	PaymentMethod  string          `json:"payment_method"`
	PaymentStatus  string          `json:"payment_status"`
	PaymentID      string          `json:"payment_id"`
	DropAddress    json.RawMessage `json:"drop_address"`
	DropLat        float64         `json:"drop_lat"`
	DropLng        float64         `json:"drop_lng"`
	Subcity        string          `json:"subcity"`
	Notes          string          `json:"notes"`
	DeliveryOTP    string          `json:"delivery_otp,omitempty"`
	ETAMinutes     int             `json:"eta_minutes"`
	PromiseAt      *time.Time      `json:"promise_at"`
	DriverID       *string         `json:"driver_id"`
	DriverName     string          `json:"driver_name"`
	DriverVehicle  string          `json:"driver_vehicle"`
	IsDelayed      bool            `json:"is_delayed"`
	Reason         string          `json:"reason"`
	PlacedAt       *time.Time      `json:"placed_at"`
	ConfirmedAt    *time.Time      `json:"confirmed_at"`
	PackedAt       *time.Time      `json:"packed_at"`
	AssignedAt     *time.Time      `json:"assigned_at"`
	PickedAt       *time.Time      `json:"picked_at"`
	DeliveredAt    *time.Time      `json:"delivered_at"`
	CancelledAt    *time.Time      `json:"cancelled_at"`
	CreatedAt      time.Time       `json:"created_at"`
	ItemCount      int             `json:"item_count"`
	Items          []Item          `json:"items"`
	Timeline       []TimelineEntry `json:"timeline,omitempty"`
	Rating         *Rating         `json:"rating,omitempty"`
}

const orderCols = `o.id, o.number, o.customer_id, o.customer_name, o.customer_phone, o.store_id, s.name, s.phone, s.address, s.lat, s.lng,
	s.owner_user_id, o.status, o.subtotal::float8, o.discount::float8, o.delivery_fee::float8, o.tip::float8, o.total::float8,
	o.refunded_amount::float8, o.coupon_code, o.payment_method, o.payment_status, o.payment_id, o.drop_address, o.drop_lat, o.drop_lng,
	o.subcity, o.notes, o.delivery_otp, o.eta_minutes, o.promise_at, o.driver_id, o.driver_name, o.driver_vehicle, o.is_delayed, o.reason,
	o.placed_at, o.confirmed_at, o.packed_at, o.assigned_at, o.picked_at, o.delivered_at, o.cancelled_at, o.created_at,
	(SELECT COALESCE(sum(quantity),0) FROM order_items WHERE order_id=o.id)`

const orderFrom = ` FROM orders o JOIN stores s ON s.id=o.store_id `

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.Number, &o.CustomerID, &o.CustomerName, &o.CustomerPhone, &o.StoreID, &o.StoreName, &o.StorePhone,
		&o.StoreAddress, &o.StoreLat, &o.StoreLng, &o.StoreOwnerID, &o.Status, &o.Subtotal, &o.Discount, &o.DeliveryFee, &o.Tip,
		&o.Total, &o.RefundedAmount, &o.CouponCode, &o.PaymentMethod, &o.PaymentStatus, &o.PaymentID, &o.DropAddress, &o.DropLat,
		&o.DropLng, &o.Subcity, &o.Notes, &o.DeliveryOTP, &o.ETAMinutes, &o.PromiseAt, &o.DriverID, &o.DriverName, &o.DriverVehicle,
		&o.IsDelayed, &o.Reason, &o.PlacedAt, &o.ConfirmedAt, &o.PackedAt, &o.AssignedAt, &o.PickedAt, &o.DeliveredAt,
		&o.CancelledAt, &o.CreatedAt, &o.ItemCount)
	o.Items = []Item{}
	return o, err
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *svc) loadItems(ctx context.Context, q querier, orders []Order) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]string, len(orders))
	pos := map[string]int{}
	for i, o := range orders {
		ids[i] = o.ID
		pos[o.ID] = i
	}
	rows, err := q.Query(ctx, `SELECT order_id, id, product_id, sku, name, unit, image_url, unit_price::float8, quantity, line_total::float8
		FROM order_items WHERE order_id = ANY($1) ORDER BY name`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var oid string
		var it Item
		if err := rows.Scan(&oid, &it.ID, &it.ProductID, &it.SKU, &it.Name, &it.Unit, &it.ImageURL, &it.UnitPrice, &it.Quantity, &it.LineTotal); err != nil {
			return err
		}
		orders[pos[oid]].Items = append(orders[pos[oid]].Items, it)
	}
	return rows.Err()
}

// getOrder loads a full order with items, timeline and rating.
func (s *svc) getOrder(ctx context.Context, q querier, id string) (Order, error) {
	o, err := scanOrder(q.QueryRow(ctx, `SELECT `+orderCols+orderFrom+` WHERE o.id=$1`, id))
	if database.IsNotFound(err) {
		return o, httpx.NotFound("Order not found")
	}
	if err != nil {
		return o, err
	}
	list := []Order{o}
	if err := s.loadItems(ctx, q, list); err != nil {
		return o, err
	}
	o = list[0]
	rows, err := q.Query(ctx, `SELECT status, note, actor, created_at FROM order_events WHERE order_id=$1 ORDER BY id`, id)
	if err != nil {
		return o, err
	}
	o.Timeline = []TimelineEntry{}
	for rows.Next() {
		var t TimelineEntry
		if err := rows.Scan(&t.Status, &t.Note, &t.Actor, &t.CreatedAt); err != nil {
			rows.Close()
			return o, err
		}
		o.Timeline = append(o.Timeline, t)
	}
	rows.Close()
	var rt Rating
	if err := q.QueryRow(ctx, `SELECT stars, driver_stars, feedback, created_at FROM ratings WHERE order_id=$1`, id).
		Scan(&rt.Stars, &rt.DriverStars, &rt.Feedback, &rt.CreatedAt); err == nil {
		o.Rating = &rt
	}
	return o, nil
}

func (s *svc) listOrders(ctx context.Context, where string, order string, args []any, p httpx.Page) (httpx.Paged[Order], error) {
	out := httpx.Paged[Order]{Items: []Order{}, Page: p.Page, Limit: p.Limit}
	if err := s.DB.QueryRow(ctx, `SELECT count(*)`+orderFrom+where, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	n := len(args)
	rows, err := s.DB.Query(ctx, `SELECT `+orderCols+orderFrom+where+` ORDER BY `+order+
		fmt.Sprintf(` LIMIT $%d OFFSET $%d`, n+1, n+2), append(args, p.Limit, p.Offset)...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		out.Items = append(out.Items, o)
	}
	rows.Close()
	return out, s.loadItems(ctx, s.DB, out.Items)
}

func (o Order) snapshot(prev string) events.OrderSnapshot {
	items := make([]events.OrderItem, len(o.Items))
	for i, it := range o.Items {
		items[i] = events.OrderItem{ProductID: it.ProductID, SKU: it.SKU, Name: it.Name, Quantity: it.Quantity, UnitPrice: it.UnitPrice, LineTotal: it.LineTotal}
	}
	var addr struct {
		Line1, Line2 string
	}
	_ = json.Unmarshal(o.DropAddress, &addr)
	driver := ""
	if o.DriverID != nil {
		driver = *o.DriverID
	}
	drop := addr.Line1
	if addr.Line2 != "" {
		drop += ", " + addr.Line2
	}
	return events.OrderSnapshot{
		ID: o.ID, Number: o.Number, CustomerID: o.CustomerID, CustomerName: o.CustomerName, CustomerPhone: o.CustomerPhone,
		StoreID: o.StoreID, StoreName: o.StoreName, StoreOwnerID: o.StoreOwnerID, StorePhone: o.StorePhone, StoreAddress: o.StoreAddress,
		StoreLat: o.StoreLat, StoreLng: o.StoreLng, Subcity: o.Subcity, Status: o.Status, PrevStatus: prev,
		Subtotal: o.Subtotal, Discount: o.Discount, DeliveryFee: o.DeliveryFee, Tip: o.Tip, Total: o.Total,
		PaymentMethod: o.PaymentMethod, PaymentStatus: o.PaymentStatus, PaymentID: o.PaymentID,
		DropAddress: drop, DropLat: o.DropLat, DropLng: o.DropLng, ETAMinutes: o.ETAMinutes, PromiseAt: o.PromiseAt,
		PlacedAt: o.PlacedAt, DeliveredAt: o.DeliveredAt, CancelledAt: o.CancelledAt, DriverID: driver, Reason: o.Reason,
		CreatedAt: o.CreatedAt, Items: items,
	}
}

var statusTimeColumn = map[string]string{
	events.OrderPlaced:         "placed_at",
	events.OrderConfirmed:      "confirmed_at",
	events.OrderPacked:         "packed_at",
	events.OrderDriverAssigned: "assigned_at",
	events.OrderOnTheWay:       "picked_at",
	events.OrderDelivered:      "delivered_at",
	events.OrderCancelled:      "cancelled_at",
	events.OrderRejected:       "cancelled_at",
}

// transition moves an order to status `to` if its current status is in `from`,
// records the timeline, then publishes the change and side effects.
func (s *svc) transition(ctx context.Context, id string, from []string, to, actor, note string, extra ...func(pgx.Tx) error) (Order, error) {
	var o Order
	var prev string
	err := database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT status FROM orders WHERE id=$1 FOR UPDATE`, id).Scan(&prev); err != nil {
			if database.IsNotFound(err) {
				return httpx.NotFound("Order not found")
			}
			return err
		}
		if !slices.Contains(from, prev) {
			return httpx.Conflict(fmt.Sprintf("Order is %s and cannot become %s", prev, to))
		}
		reason := ""
		if to == events.OrderCancelled || to == events.OrderRejected {
			reason = note
		}
		if _, err := tx.Exec(ctx, `UPDATE orders SET status=$2, `+statusTimeColumn[to]+`=now(), reason=CASE WHEN $3<>'' THEN $3 ELSE reason END,
			updated_at=now() WHERE id=$1`, id, to, reason); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO order_events(order_id, status, note, actor) VALUES ($1,$2,$3,$4)`, id, to, note, actor); err != nil {
			return err
		}
		for _, fn := range extra {
			if err := fn(tx); err != nil {
				return err
			}
		}
		var err error
		o, err = s.getOrder(ctx, tx, id)
		return err
	})
	if err != nil {
		return o, err
	}
	s.afterTransition(ctx, o, prev)
	return o, nil
}

func (s *svc) afterTransition(ctx context.Context, o Order, prev string) {
	_ = s.Bus.Publish(ctx, events.SubjectOrderStatusChanged, o.snapshot(prev))
	data := map[string]any{"order_id": o.ID, "number": o.Number, "status": o.Status}
	notifyCustomer := func(title, body string) {
		s.Bus.Notify(ctx, events.Notification{UserIDs: []string{o.CustomerID}, Type: "order.status", Title: title, Body: body, Data: data})
	}
	notifyStore := func(title, body string, alert bool) {
		s.Bus.Notify(ctx, events.Notification{UserIDs: []string{o.StoreOwnerID}, Type: "merchant.order", Title: title, Body: body, Data: data, Alert: alert})
	}
	switch o.Status {
	case events.OrderPlaced:
		notifyCustomer("Order placed", "Payment received. Waiting for "+o.StoreName+" to confirm your order.")
		notifyStore("New order #"+o.Number, fmt.Sprintf("%d items · %.2f ETB — accept it now", o.ItemCount, o.Subtotal), true)
	case events.OrderConfirmed:
		notifyCustomer("Order confirmed", o.StoreName+" is preparing your order.")
	case events.OrderPacked:
		notifyCustomer("Order packed", "Your order is packed. Assigning a delivery partner.")
	case events.OrderDriverAssigned:
		notifyCustomer("Delivery partner assigned", o.DriverName+" will pick up your order.")
	case events.OrderOnTheWay:
		notifyCustomer("Your order is on the way 🛵", "Share delivery code "+o.DeliveryOTP+" with "+o.DriverName+" on arrival.")
	case events.OrderDelivered:
		notifyCustomer("Delivered!", "Enjoy your order. Tap to rate your experience.")
		notifyStore("Order #"+o.Number+" delivered", "", false)
	case events.OrderRejected, events.OrderCancelled:
		body := "Order #" + o.Number + " was cancelled."
		if o.Reason != "" {
			body += " Reason: " + o.Reason + "."
		}
		if o.PaymentStatus == "paid" {
			body += " Your refund is being processed."
		}
		title := "Order cancelled"
		if o.Status == events.OrderRejected {
			title = "Store couldn't accept your order"
		}
		notifyCustomer(title, body)
		if prev != events.OrderPendingPayment {
			notifyStore("Order #"+o.Number+" cancelled", o.Reason, false)
		}
		s.releaseStock(ctx, o)
		if o.PaymentStatus == "paid" || o.PaymentStatus == "partially_refunded" {
			_ = s.Bus.Publish(ctx, events.SubjectRefundRequested, events.RefundRequested{OrderID: o.ID, Reason: "order " + o.Status})
		}
		// Give the coupon back.
		_, _ = s.DB.Exec(ctx, `WITH d AS (DELETE FROM coupon_redemptions WHERE order_id=$1 RETURNING coupon_id)
			UPDATE coupons SET used_count = GREATEST(0, used_count-1) WHERE id IN (SELECT coupon_id FROM d)`, o.ID)
	}
}

func (s *svc) releaseStock(ctx context.Context, o Order) {
	items := make([]map[string]any, 0, len(o.Items))
	for _, it := range o.Items {
		items = append(items, map[string]any{"product_id": it.ProductID, "quantity": it.Quantity})
	}
	if err := s.catalog.Do(ctx, http.MethodPost, "/internal/inventory/release", map[string]any{"items": items}, nil); err != nil {
		_ = err // best effort; stock can be corrected by the merchant
	}
}

// --- event handlers ---

func (s *svc) onPaymentSucceeded(ctx context.Context, e events.Event) error {
	var p events.PaymentEvent
	if err := e.Decode(&p); err != nil {
		return nil
	}
	var status string
	if err := s.DB.QueryRow(ctx, `UPDATE orders SET payment_status='paid', payment_id=$2, updated_at=now() WHERE id=$1 RETURNING status`,
		p.OrderID, p.PaymentID).Scan(&status); err != nil {
		if database.IsNotFound(err) {
			return nil
		}
		return err
	}
	if status == events.OrderPendingPayment {
		_, err := s.transition(ctx, p.OrderID, []string{events.OrderPendingPayment}, events.OrderPlaced, "payment", "Paid via "+p.Method)
		return ignoreConflict(err)
	}
	if status == events.OrderCancelled {
		// Paid after the order expired: refund automatically.
		return s.Bus.Publish(ctx, events.SubjectRefundRequested, events.RefundRequested{OrderID: p.OrderID, Reason: "payment received after cancellation"})
	}
	return nil
}

func (s *svc) onPaymentFailed(ctx context.Context, e events.Event) error {
	var p events.PaymentEvent
	if err := e.Decode(&p); err != nil {
		return nil
	}
	var number, customer string
	err := s.DB.QueryRow(ctx, `UPDATE orders SET payment_status='failed', updated_at=now() WHERE id=$1 AND status=$2 RETURNING number, customer_id`,
		p.OrderID, events.OrderPendingPayment).Scan(&number, &customer)
	if database.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	s.Bus.Notify(ctx, events.Notification{UserIDs: []string{customer}, Type: "payment.failed", Title: "Payment failed",
		Body: "Payment for order #" + number + " failed. Tap to retry.", Data: map[string]any{"order_id": p.OrderID, "reason": p.Reason}})
	return nil
}

func (s *svc) onPaymentRefunded(ctx context.Context, e events.Event) error {
	var p events.PaymentEvent
	if err := e.Decode(&p); err != nil {
		return nil
	}
	var number, customer string
	err := s.DB.QueryRow(ctx, `UPDATE orders SET refunded_amount = LEAST(total, refunded_amount + $2),
		payment_status = CASE WHEN refunded_amount + $2 >= total THEN 'refunded' ELSE 'partially_refunded' END, updated_at=now()
		WHERE id=$1 RETURNING number, customer_id`, p.OrderID, p.Amount).Scan(&number, &customer)
	if database.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if p.IssueID != "" {
		_, _ = s.DB.Exec(ctx, `UPDATE issues SET status='refunded', resolved_at=now() WHERE id=$1`, p.IssueID)
	}
	s.Bus.Notify(ctx, events.Notification{UserIDs: []string{customer}, Type: "payment.refunded", Title: "Refund issued",
		Body: fmt.Sprintf("%.2f ETB has been refunded for order #%s.", p.Amount, number), Data: map[string]any{"order_id": p.OrderID}})
	return nil
}

func (s *svc) onDeliveryAssigned(ctx context.Context, e events.Event) error {
	var d events.DeliveryEvent
	if err := e.Decode(&d); err != nil {
		return nil
	}
	vehicle := d.VehicleType
	if d.Plate != "" {
		vehicle += " · " + d.Plate
	}
	setDriver := func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE orders SET driver_id=$2, driver_name=$3, driver_vehicle=$4 WHERE id=$1`, d.OrderID, d.DriverID, d.DriverName, vehicle)
		return err
	}
	var status string
	if err := s.DB.QueryRow(ctx, `SELECT status FROM orders WHERE id=$1`, d.OrderID).Scan(&status); err != nil {
		return ignoreNotFound(err)
	}
	if status == events.OrderPacked || status == events.OrderConfirmed {
		_, err := s.transition(ctx, d.OrderID, []string{events.OrderPacked, events.OrderConfirmed}, events.OrderDriverAssigned, "delivery",
			d.DriverName+" assigned", setDriver)
		return ignoreConflict(err)
	}
	// Re-assignment while already assigned / on the way.
	if status == events.OrderDriverAssigned || status == events.OrderOnTheWay {
		if err := database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
			if err := setDriver(tx); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `INSERT INTO order_events(order_id,status,note,actor) VALUES ($1,$2,$3,'admin')`, d.OrderID, status, "Reassigned to "+d.DriverName)
			return err
		}); err != nil {
			return err
		}
		o, err := s.getOrder(ctx, s.DB, d.OrderID)
		if err != nil {
			return err
		}
		_ = s.Bus.Publish(ctx, events.SubjectOrderStatusChanged, o.snapshot(status))
		s.Bus.Notify(ctx, events.Notification{UserIDs: []string{o.CustomerID}, Type: "order.status", Title: "New delivery partner",
			Body: d.DriverName + " is now delivering your order.", Data: map[string]any{"order_id": o.ID, "status": o.Status}})
	}
	return nil
}

func (s *svc) onDeliveryArrived(ctx context.Context, e events.Event) error {
	var d events.DeliveryEvent
	if err := e.Decode(&d); err != nil {
		return nil
	}
	var owner, number string
	if err := s.DB.QueryRow(ctx, `SELECT s.owner_user_id, o.number FROM orders o JOIN stores s ON s.id=o.store_id WHERE o.id=$1`, d.OrderID).Scan(&owner, &number); err != nil {
		return ignoreNotFound(err)
	}
	_, _ = s.DB.Exec(ctx, `INSERT INTO order_events(order_id,status,note,actor) SELECT $1, status, 'Delivery partner arrived at store', 'delivery' FROM orders WHERE id=$1`, d.OrderID)
	s.Bus.Notify(ctx, events.Notification{UserIDs: []string{owner}, Type: "merchant.driver_arrived", Title: "Rider arrived for #" + number,
		Body: d.DriverName + " is at the store to pick up the order.", Data: map[string]any{"order_id": d.OrderID}, Alert: true})
	return nil
}

func (s *svc) onDeliveryPicked(ctx context.Context, e events.Event) error {
	var d events.DeliveryEvent
	if err := e.Decode(&d); err != nil {
		return nil
	}
	_, err := s.transition(ctx, d.OrderID, []string{events.OrderDriverAssigned, events.OrderPacked}, events.OrderOnTheWay, "delivery", "Picked up by "+d.DriverName)
	return ignoreConflict(err)
}

func (s *svc) onDeliveryCompleted(ctx context.Context, e events.Event) error {
	var d events.DeliveryEvent
	if err := e.Decode(&d); err != nil {
		return nil
	}
	_, err := s.transition(ctx, d.OrderID, []string{events.OrderOnTheWay, events.OrderDriverAssigned}, events.OrderDelivered, "delivery", "Delivered")
	return ignoreConflict(err)
}

func (s *svc) onDeliveryUnassigned(ctx context.Context, e events.Event) error {
	var d events.DeliveryEvent
	if err := e.Decode(&d); err != nil {
		return nil
	}
	_, err := s.transition(ctx, d.OrderID, []string{events.OrderDriverAssigned}, events.OrderPacked, "delivery", "Delivery partner cancelled, finding a new one",
		func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE orders SET driver_id=NULL, driver_name='', driver_vehicle='' WHERE id=$1`, d.OrderID)
			return err
		})
	return ignoreConflict(err)
}

func ignoreConflict(err error) error {
	if e, ok := err.(*httpx.APIError); ok && (e.Status == http.StatusConflict || e.Status == http.StatusNotFound) {
		return nil
	}
	return err
}

func ignoreNotFound(err error) error {
	if database.IsNotFound(err) {
		return nil
	}
	return err
}
