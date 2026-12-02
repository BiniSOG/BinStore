// Delivery service: delivery partners (KYC, online status, location), order
// dispatch with timed offers and reallocation, pickup / drop-off with OTP,
// cancellations & temporary blocking, live tracking, masked calling,
// earnings and weekly statements.
package main

import (
	"context"
	"embed"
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
	orders *client.Client

	offerTTL       time.Duration
	dispatchRadius float64
	maxAttempts    int
	basePay, perKm float64
	peakBonus      float64
	cancelLimit    int
	blockFor       time.Duration
	maskedNumber   string
}

func main() {
	a := app.New("delivery-service", app.Options{Migrations: migrations, Redis: true, Bus: true})
	s := &svc{
		App:            a,
		orders:         client.New(config.Get("ORDER_URL", "http://order-service:8080"), a.Cfg.InternalToken),
		offerTTL:       config.Duration("OFFER_TTL", 25*time.Second),
		dispatchRadius: config.Float("DISPATCH_RADIUS_KM", 8),
		maxAttempts:    config.Int("DISPATCH_MAX_ATTEMPTS", 5),
		basePay:        config.Float("DRIVER_BASE_PAY", 30),
		perKm:          config.Float("DRIVER_PER_KM", 8),
		peakBonus:      config.Float("DRIVER_PEAK_BONUS", 15),
		cancelLimit:    config.Int("DRIVER_WEEKLY_CANCEL_LIMIT", 3),
		blockFor:       config.Duration("DRIVER_BLOCK_DURATION", 48*time.Hour),
		maskedNumber:   config.Get("CALL_MASKING_NUMBER", "+251116880000"),
	}
	app.Must(a.Bus.Subscribe(a.Ctx, "delivery-orders", []string{events.SubjectOrderStatusChanged}, s.onOrderStatus), "subscribe")
	app.Must(a.Bus.Subscribe(a.Ctx, "delivery-users", []string{events.SubjectUserBlocked}, s.onUserBlocked), "subscribe")

	server.Every(a.Ctx, 2*time.Second, s.expireOffers)
	server.Every(a.Ctx, 15*time.Second, s.retrySearching)
	server.Every(a.Ctx, time.Hour, s.generateStatements)

	mux := http.NewServeMux()
	drv := func(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
		return auth.Require(h, auth.RoleDriver)
	}
	adm := func(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
		return auth.Require(h, auth.RoleAdmin)
	}

	mux.HandleFunc("GET /drivers/me", drv(s.me))
	mux.HandleFunc("POST /drivers/me/kyc", drv(s.submitKYC))
	mux.HandleFunc("POST /drivers/me/status", drv(s.setOnline))
	mux.HandleFunc("POST /drivers/me/location", drv(s.updateLocation))
	mux.HandleFunc("GET /drivers/me/dashboard", drv(s.dashboard))
	mux.HandleFunc("GET /drivers/me/offer", drv(s.currentOffer))
	mux.HandleFunc("GET /drivers/me/deliveries/active", drv(s.activeDelivery))
	mux.HandleFunc("GET /drivers/me/deliveries", drv(s.deliveryHistory))
	mux.HandleFunc("GET /drivers/me/cancellations", drv(s.cancellations))
	mux.HandleFunc("GET /drivers/me/earnings", drv(s.earnings))
	mux.HandleFunc("GET /drivers/me/statements", drv(s.statements))
	mux.HandleFunc("POST /offers/{id}/accept", drv(s.acceptOffer))
	mux.HandleFunc("POST /offers/{id}/reject", drv(s.rejectOffer))
	mux.HandleFunc("POST /deliveries/{id}/arrived", drv(s.markArrived))
	mux.HandleFunc("POST /deliveries/{id}/picked", drv(s.markPicked))
	mux.HandleFunc("POST /deliveries/{id}/complete", drv(s.complete))
	mux.HandleFunc("POST /deliveries/{id}/cancel", drv(s.driverCancel))
	mux.HandleFunc("GET /deliveries/{id}/contact", drv(s.driverContact))

	mux.HandleFunc("GET /deliveries/order/{order_id}/tracking", auth.Require(s.tracking, auth.RoleCustomer, auth.RoleAdmin))
	mux.HandleFunc("GET /deliveries/order/{order_id}/contact", auth.Require(s.customerContact, auth.RoleCustomer))

	mux.HandleFunc("GET /admin/drivers", adm(s.adminDrivers))
	mux.HandleFunc("GET /admin/drivers/available", adm(s.availableDrivers))
	mux.HandleFunc("GET /admin/drivers/{id}", adm(s.adminDriver))
	mux.HandleFunc("POST /admin/drivers/{id}/kyc/approve", adm(s.adminKYC("approved")))
	mux.HandleFunc("POST /admin/drivers/{id}/kyc/reject", adm(s.adminKYC("rejected")))
	mux.HandleFunc("POST /admin/drivers/{id}/unblock", adm(s.adminUnblock))
	mux.HandleFunc("GET /admin/deliveries", adm(s.adminDeliveries))
	mux.HandleFunc("POST /admin/deliveries/{id}/assign", adm(s.adminAssign))

	mux.HandleFunc("GET /internal/call-masking/{pin}", auth.Internal(a.Cfg.InternalToken, s.resolveMaskedCall))
	a.Serve(mux)
}

func (s *svc) onUserBlocked(ctx context.Context, e events.Event) error {
	var u events.UserBlocked
	if err := e.Decode(&u); err != nil || u.Role != auth.RoleDriver || !u.Blocked {
		return nil
	}
	_, err := s.DB.Exec(ctx, `UPDATE drivers SET is_online=false, updated_at=now() WHERE user_id=$1`, u.UserID)
	return err
}
