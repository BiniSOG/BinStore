// Order service: carts, coupons, checkout, the order state machine, ratings,
// issue reports & refunds, merchant order handling and admin order views.
//
// Order lifecycle:
//
//	pending_payment → placed (paid) → confirmed (merchant accepted) → packed
//	→ driver_assigned → on_the_way (picked up) → delivered
//	placed → rejected (merchant) ; pending_payment|placed → cancelled
package main

import (
	"context"
	"embed"
	"log/slog"
	"net/http"
	"time"

	"github.com/binisog/binstore/backend/pkg/app"
	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/client"
	"github.com/binisog/binstore/backend/pkg/config"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/server"
)

//go:embed migrations/*.sql
var migrations embed.FS

type svc struct {
	*app.App
	catalog, payment, users *client.Client

	deliveryFee      float64
	freeDeliveryOver float64
	radiusKm         float64
	paymentTimeout   time.Duration
	delayThreshold   time.Duration
}

func main() {
	a := app.New("order-service", app.Options{Migrations: migrations, Bus: true})
	tok := a.Cfg.InternalToken
	s := &svc{
		App:              a,
		catalog:          client.New(config.Get("CATALOG_URL", "http://catalog-service:8080"), tok),
		payment:          client.New(config.Get("PAYMENT_URL", "http://payment-service:8080"), tok),
		users:            client.New(config.Get("AUTH_URL", "http://auth-service:8080"), tok),
		deliveryFee:      config.Float("DELIVERY_FEE", 25),
		freeDeliveryOver: config.Float("FREE_DELIVERY_THRESHOLD", 500),
		radiusKm:         config.Float("STORE_RADIUS_KM", 10),
		paymentTimeout:   config.Duration("PAYMENT_TIMEOUT", 15*time.Minute),
		delayThreshold:   config.Duration("DELAY_THRESHOLD", 30*time.Minute),
	}

	sub := func(durable string, subject string, h events.Handler) {
		app.Must(a.Bus.Subscribe(a.Ctx, durable, []string{subject}, h), "subscribe "+subject)
	}
	sub("order-merchants", events.SubjectMerchantUpdated, s.onMerchantUpdated)
	sub("order-payment-succeeded", events.SubjectPaymentSucceeded, s.onPaymentSucceeded)
	sub("order-payment-failed", events.SubjectPaymentFailed, s.onPaymentFailed)
	sub("order-payment-refunded", events.SubjectPaymentRefunded, s.onPaymentRefunded)
	sub("order-delivery-assigned", events.SubjectDeliveryAssigned, s.onDeliveryAssigned)
	sub("order-delivery-arrived", events.SubjectDeliveryArrived, s.onDeliveryArrived)
	sub("order-delivery-picked", events.SubjectDeliveryPickedUp, s.onDeliveryPicked)
	sub("order-delivery-completed", events.SubjectDeliveryCompleted, s.onDeliveryCompleted)
	sub("order-delivery-unassigned", events.SubjectDeliveryUnassigned, s.onDeliveryUnassigned)

	server.Every(a.Ctx, 30*time.Second, s.expireUnpaid)
	server.Every(a.Ctx, time.Minute, s.flagDelayed)

	mux := http.NewServeMux()
	cust := func(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
		return auth.Require(h, auth.RoleCustomer)
	}
	merch := func(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
		return auth.Require(h, auth.RoleMerchant)
	}
	admin := func(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
		return auth.Require(h, auth.RoleAdmin)
	}
	// Customer: cart & checkout.
	mux.HandleFunc("GET /cart", cust(s.getCart))
	mux.HandleFunc("PUT /cart/items", cust(s.setCartItem))
	mux.HandleFunc("DELETE /cart/items/{product_id}", cust(s.removeCartItem))
	mux.HandleFunc("DELETE /cart", cust(s.clearCart))
	mux.HandleFunc("POST /cart/coupon", cust(s.validateCoupon))
	mux.HandleFunc("GET /coupons", cust(s.publicCoupons))
	mux.HandleFunc("POST /orders/checkout", cust(s.checkout))
	// Customer: orders.
	mux.HandleFunc("GET /orders", cust(s.myOrders))
	mux.HandleFunc("GET /orders/{id}", cust(s.myOrder))
	mux.HandleFunc("POST /orders/{id}/pay", cust(s.retryPayment))
	mux.HandleFunc("POST /orders/{id}/cancel", cust(s.customerCancel))
	mux.HandleFunc("POST /orders/{id}/received", cust(s.markReceived))
	mux.HandleFunc("POST /orders/{id}/rating", cust(s.rate))
	mux.HandleFunc("POST /orders/{id}/issues", cust(s.reportIssue))
	mux.HandleFunc("GET /orders/{id}/issues", cust(s.orderIssues))
	// Merchant.
	mux.HandleFunc("GET /merchant/orders", merch(s.merchantOrders))
	mux.HandleFunc("GET /merchant/orders/{id}", merch(s.merchantOrder))
	mux.HandleFunc("POST /merchant/orders/{id}/accept", merch(s.merchantAccept))
	mux.HandleFunc("POST /merchant/orders/{id}/reject", merch(s.merchantReject))
	mux.HandleFunc("POST /merchant/orders/{id}/packed", merch(s.merchantPacked))
	mux.HandleFunc("GET /merchant/dashboard", merch(s.merchantDashboard))
	mux.HandleFunc("GET /merchant/reports/sales", merch(s.merchantSalesReport))
	// Admin.
	mux.HandleFunc("GET /admin/orders", admin(s.adminOrders))
	mux.HandleFunc("GET /admin/orders/stats", admin(s.adminOrderStats))
	mux.HandleFunc("GET /admin/orders/{id}", admin(s.adminOrder))
	mux.HandleFunc("POST /admin/orders/{id}/cancel", admin(s.adminCancel))
	mux.HandleFunc("GET /admin/coupons", admin(s.adminCoupons))
	mux.HandleFunc("POST /admin/coupons", admin(s.createCoupon))
	mux.HandleFunc("PUT /admin/coupons/{id}", admin(s.updateCoupon))
	mux.HandleFunc("DELETE /admin/coupons/{id}", admin(s.deleteCoupon))
	mux.HandleFunc("GET /admin/issues", admin(s.adminIssues))
	mux.HandleFunc("POST /admin/issues/{id}/resolve", admin(s.resolveIssue))
	mux.HandleFunc("GET /admin/ratings", admin(s.adminRatings))
	// Internal.
	mux.HandleFunc("GET /internal/orders/{id}", auth.Internal(tok, s.internalOrder))
	mux.HandleFunc("POST /internal/orders/{id}/verify-otp", auth.Internal(tok, s.verifyOTP))
	a.Serve(mux)
}

func (s *svc) onMerchantUpdated(ctx context.Context, e events.Event) error {
	var m events.MerchantUpdated
	if err := e.Decode(&m); err != nil {
		return nil
	}
	_, err := s.DB.Exec(ctx, `INSERT INTO stores(id, owner_user_id, name, phone, address, subcity, lat, lng, prep_minutes, status, is_open, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,now())
		ON CONFLICT (id) DO UPDATE SET name=EXCLUDED.name, phone=EXCLUDED.phone, address=EXCLUDED.address, subcity=EXCLUDED.subcity,
		  lat=EXCLUDED.lat, lng=EXCLUDED.lng, prep_minutes=EXCLUDED.prep_minutes, status=EXCLUDED.status, is_open=EXCLUDED.is_open, updated_at=now()`,
		m.MerchantID, m.OwnerUserID, m.Name, m.Phone, m.Address, m.Subcity, m.Lat, m.Lng, m.PrepMinutes, m.Status, m.IsOpen)
	return err
}

// expireUnpaid cancels orders whose payment never completed and frees their stock.
func (s *svc) expireUnpaid(ctx context.Context) {
	rows, err := s.DB.Query(ctx, `SELECT id FROM orders WHERE status=$1 AND created_at < $2 LIMIT 100`,
		events.OrderPendingPayment, time.Now().Add(-s.paymentTimeout))
	if err != nil {
		slog.Error("expire unpaid", "err", err)
		return
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if _, err := s.transition(ctx, id, []string{events.OrderPendingPayment}, events.OrderCancelled, "system", "Payment not completed in time"); err != nil {
			slog.Error("expire order", "order", id, "err", err)
		}
	}
}

// flagDelayed marks active orders not delivered within the delay threshold.
func (s *svc) flagDelayed(ctx context.Context) {
	rows, err := s.DB.Query(ctx, `UPDATE orders SET is_delayed=true, updated_at=now()
		WHERE NOT is_delayed AND status = ANY($1) AND placed_at < $2 RETURNING id, number, customer_id`,
		activeStatuses, time.Now().Add(-s.delayThreshold))
	if err != nil {
		slog.Error("flag delayed", "err", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, number, customer string
		if rows.Scan(&id, &number, &customer) == nil {
			slog.Warn("order delayed", "order", number)
			s.Bus.Notify(ctx, events.Notification{UserIDs: []string{customer}, Type: "order.delayed", Title: "Your order is running late",
				Body: "Sorry! Order #" + number + " is taking longer than expected. We're on it.", Data: map[string]any{"order_id": id}})
		}
	}
}

var activeStatuses = []string{events.OrderPlaced, events.OrderConfirmed, events.OrderPacked, events.OrderDriverAssigned, events.OrderOnTheWay}
