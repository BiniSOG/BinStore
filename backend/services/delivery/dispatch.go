package main

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"time"

	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/geo"
	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/jackc/pgx/v5"
)

type Delivery struct {
	ID            string     `json:"id"`
	OrderID       string     `json:"order_id"`
	OrderNumber   string     `json:"order_number"`
	CustomerID    string     `json:"customer_id"`
	CustomerName  string     `json:"customer_name"`
	StoreID       string     `json:"store_id"`
	StoreOwnerID  *string    `json:"-"`
	StoreName     string     `json:"store_name"`
	StorePhone    string     `json:"store_phone"`
	StoreAddress  string     `json:"store_address"`
	StoreLat      float64    `json:"store_lat"`
	StoreLng      float64    `json:"store_lng"`
	DropAddress   string     `json:"drop_address"`
	DropLat       float64    `json:"drop_lat"`
	DropLng       float64    `json:"drop_lng"`
	Subcity       string     `json:"subcity"`
	ItemCount     int        `json:"item_count"`
	OrderTotal    float64    `json:"order_total"`
	DistanceKm    float64    `json:"distance_km"`
	BasePay       float64    `json:"base_pay"`
	Incentive     float64    `json:"incentive"`
	Tip           float64    `json:"tip"`
	Payout        float64    `json:"payout"`
	Status        string     `json:"status"`
	DriverID      *string    `json:"driver_id"`
	DriverName    string     `json:"driver_name"`
	DriverLat     *float64   `json:"driver_lat"`
	DriverLng     *float64   `json:"driver_lng"`
	DriverSeenAt  *time.Time `json:"driver_seen_at"`
	Attempts      int        `json:"attempts"`
	NeedsAdmin    bool       `json:"needs_admin"`
	PromiseAt     *time.Time `json:"promise_at"`
	CreatedAt     time.Time  `json:"created_at"`
	AssignedAt    *time.Time `json:"assigned_at"`
	ArrivedAt     *time.Time `json:"arrived_at"`
	PickedAt      *time.Time `json:"picked_at"`
	DeliveredAt   *time.Time `json:"delivered_at"`
	CancelledAt   *time.Time `json:"cancelled_at"`
	customerPhone string
}

const deliveryCols = `d.id, d.order_id, d.order_number, d.customer_id, d.customer_name, d.customer_phone, d.store_id, d.store_owner_id, d.store_name,
	d.store_phone, d.store_address, d.store_lat, d.store_lng, d.drop_address, d.drop_lat, d.drop_lng, d.subcity, d.item_count, d.order_total::float8,
	d.distance_km::float8, d.base_pay::float8, d.incentive::float8, d.tip::float8, d.payout::float8, d.status, d.driver_id, COALESCE(dr.name,''),
	d.driver_lat, d.driver_lng, d.driver_seen_at, d.attempts, d.needs_admin, d.promise_at, d.created_at, d.assigned_at, d.arrived_at,
	d.picked_at, d.delivered_at, d.cancelled_at`

const deliveryFrom = ` FROM deliveries d LEFT JOIN drivers dr ON dr.user_id = d.driver_id `

func scanDelivery(row pgx.Row) (Delivery, error) {
	var d Delivery
	err := row.Scan(&d.ID, &d.OrderID, &d.OrderNumber, &d.CustomerID, &d.CustomerName, &d.customerPhone, &d.StoreID, &d.StoreOwnerID,
		&d.StoreName, &d.StorePhone, &d.StoreAddress, &d.StoreLat, &d.StoreLng, &d.DropAddress, &d.DropLat, &d.DropLng, &d.Subcity,
		&d.ItemCount, &d.OrderTotal, &d.DistanceKm, &d.BasePay, &d.Incentive, &d.Tip, &d.Payout, &d.Status, &d.DriverID, &d.DriverName,
		&d.DriverLat, &d.DriverLng, &d.DriverSeenAt, &d.Attempts, &d.NeedsAdmin, &d.PromiseAt, &d.CreatedAt, &d.AssignedAt,
		&d.ArrivedAt, &d.PickedAt, &d.DeliveredAt, &d.CancelledAt)
	return d, err
}

func (s *svc) getDelivery(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, where string, arg any) (Delivery, error) {
	d, err := scanDelivery(q.QueryRow(ctx, `SELECT `+deliveryCols+deliveryFrom+` WHERE `+where, arg))
	if database.IsNotFound(err) {
		return d, httpx.NotFound("Delivery not found")
	}
	return d, err
}

func (s *svc) event(d Delivery) events.DeliveryEvent {
	ev := events.DeliveryEvent{DeliveryID: d.ID, OrderID: d.OrderID, OrderNumber: d.OrderNumber, CustomerID: d.CustomerID, StoreID: d.StoreID, Status: d.Status}
	if d.DriverID != nil {
		ev.DriverID = *d.DriverID
		_ = s.DB.QueryRow(context.Background(), `SELECT name, vehicle_type, vehicle_plate FROM drivers WHERE user_id=$1`, *d.DriverID).
			Scan(&ev.DriverName, &ev.VehicleType, &ev.Plate)
	}
	return ev
}

// payoutFor computes rider pay: base + per-km, plus a peak-hour incentive.
func (s *svc) payoutFor(km float64, at time.Time) (base, incentive float64) {
	base = httpx.Round2(s.basePay + s.perKm*km)
	h := at.In(httpx.Location()).Hour()
	if (h >= 11 && h < 14) || (h >= 18 && h < 21) {
		incentive = s.peakBonus
	}
	return
}

// --- order events ---

func (s *svc) onOrderStatus(ctx context.Context, e events.Event) error {
	var o events.OrderSnapshot
	if err := e.Decode(&o); err != nil {
		return nil
	}
	switch o.Status {
	case events.OrderPacked:
		return s.createDelivery(ctx, o)
	case events.OrderDelivered:
		d, err := s.getDelivery(ctx, s.DB, "d.order_id=$1", o.ID)
		if err != nil {
			return ignoreAPI(err)
		}
		if d.Status != "delivered" && d.DriverID != nil {
			return s.finish(ctx, d)
		}
	case events.OrderCancelled, events.OrderRejected:
		d, err := s.getDelivery(ctx, s.DB, "d.order_id=$1", o.ID)
		if err != nil {
			return ignoreAPI(err)
		}
		if d.Status == "delivered" || d.Status == "cancelled" {
			return nil
		}
		if _, err := s.DB.Exec(ctx, `UPDATE deliveries SET status='cancelled', cancelled_at=now() WHERE id=$1`, d.ID); err != nil {
			return err
		}
		_, _ = s.DB.Exec(ctx, `UPDATE delivery_offers SET status='withdrawn' WHERE delivery_id=$1 AND status='pending'`, d.ID)
		if d.DriverID != nil {
			s.Bus.Notify(ctx, events.Notification{UserIDs: []string{*d.DriverID}, Type: "delivery.cancelled", Title: "Order #" + d.OrderNumber + " cancelled",
				Body: "This delivery was cancelled. You are free for new orders.", Data: map[string]any{"delivery_id": d.ID}, Alert: true})
		}
	}
	return nil
}

func ignoreAPI(err error) error {
	if _, ok := err.(*httpx.APIError); ok {
		return nil
	}
	return err
}

func (s *svc) createDelivery(ctx context.Context, o events.OrderSnapshot) error {
	km := httpx.Round2(geo.DistanceKm(o.StoreLat, o.StoreLng, o.DropLat, o.DropLng))
	base, incentive := s.payoutFor(km, time.Now())
	items := 0
	for _, it := range o.Items {
		items += it.Quantity
	}
	var id string
	err := s.DB.QueryRow(ctx, `INSERT INTO deliveries(order_id, order_number, customer_id, customer_name, customer_phone, store_id, store_owner_id, store_name,
		store_phone, store_address, store_lat, store_lng, drop_address, drop_lat, drop_lng, subcity, item_count, order_total, distance_km,
		base_pay, incentive, tip, payout, promise_at)
		VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,'')::uuid,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24)
		ON CONFLICT (order_id) DO NOTHING RETURNING id`,
		o.ID, o.Number, o.CustomerID, o.CustomerName, o.CustomerPhone, o.StoreID, o.StoreOwnerID, o.StoreName, o.StorePhone, o.StoreAddress,
		o.StoreLat, o.StoreLng, o.DropAddress, o.DropLat, o.DropLng, o.Subcity, items, o.Total, km, base, incentive, o.Tip,
		httpx.Round2(base+incentive+o.Tip), o.PromiseAt).Scan(&id)
	if database.IsNotFound(err) {
		return nil // already created (redelivery)
	}
	if err != nil {
		return err
	}
	s.dispatch(ctx, id)
	return nil
}

// --- dispatch ---

type candidate struct {
	ID   string
	Name string
	Km   float64
}

// dispatch offers a searching delivery to the nearest free, eligible rider.
func (s *svc) dispatch(ctx context.Context, deliveryID string) {
	var offered *candidate
	var d Delivery
	err := database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		var err error
		d, err = scanDelivery(tx.QueryRow(ctx, `SELECT `+deliveryCols+deliveryFrom+` WHERE d.id=$1 AND d.status='searching' FOR UPDATE OF d SKIP LOCKED`, deliveryID))
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT dr.user_id, dr.name, dr.last_lat, dr.last_lng FROM drivers dr
			WHERE dr.is_online AND dr.kyc_status='approved' AND (dr.blocked_until IS NULL OR dr.blocked_until < now())
			  AND dr.last_lat IS NOT NULL AND dr.last_seen_at > now() - interval '3 minutes'
			  AND NOT EXISTS (SELECT 1 FROM deliveries x WHERE x.driver_id=dr.user_id AND x.status IN ('assigned','arrived','picked_up'))
			  AND NOT EXISTS (SELECT 1 FROM delivery_offers o WHERE o.driver_id=dr.user_id AND o.status='pending')
			  AND NOT EXISTS (SELECT 1 FROM delivery_offers o WHERE o.driver_id=dr.user_id AND o.delivery_id=$1)`, deliveryID)
		if err != nil {
			return err
		}
		var cands []candidate
		for rows.Next() {
			var c candidate
			var lat, lng float64
			if err := rows.Scan(&c.ID, &c.Name, &lat, &lng); err != nil {
				rows.Close()
				return err
			}
			c.Km = geo.DistanceKm(lat, lng, d.StoreLat, d.StoreLng)
			if c.Km <= s.dispatchRadius {
				cands = append(cands, c)
			}
		}
		rows.Close()
		sort.Slice(cands, func(i, j int) bool { return cands[i].Km < cands[j].Km })
		if len(cands) == 0 {
			// Nobody available: escalate to admins once attempts are exhausted or it's been waiting too long.
			_, err := tx.Exec(ctx, `UPDATE deliveries SET needs_admin = (attempts >= $2 OR created_at < now() - interval '3 minutes') WHERE id=$1`, deliveryID, s.maxAttempts)
			return err
		}
		c := cands[0]
		if _, err := tx.Exec(ctx, `INSERT INTO delivery_offers(delivery_id, driver_id, distance_km, expires_at) VALUES ($1,$2,$3,$4)`,
			deliveryID, c.ID, httpx.Round2(c.Km), time.Now().Add(s.offerTTL)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE deliveries SET status='offered', attempts=attempts+1, needs_admin = (attempts+1 > $2) WHERE id=$1`, deliveryID, s.maxAttempts)
		offered = &c
		return err
	})
	if err != nil {
		if !database.IsNotFound(err) {
			slog.Error("dispatch", "delivery", deliveryID, "err", err)
		}
		return
	}
	if offered != nil {
		slog.Info("delivery offered", "order", d.OrderNumber, "driver", offered.ID, "km", offered.Km)
		s.Bus.Notify(ctx, events.Notification{UserIDs: []string{offered.ID}, Type: "delivery.offer", Alert: true,
			Title: fmt.Sprintf("New order · %.0f ETB", d.Payout),
			Body:  fmt.Sprintf("Pickup %s (%.1f km away) → drop %.1f km. Accept within %d s.", d.StoreName, offered.Km, d.DistanceKm, int(s.offerTTL.Seconds())),
			Data:  map[string]any{"delivery_id": d.ID, "order_number": d.OrderNumber, "payout": d.Payout, "expires_in": int(s.offerTTL.Seconds())}})
	}
}

// expireOffers reallocates deliveries whose offer timed out.
func (s *svc) expireOffers(ctx context.Context) {
	rows, err := s.DB.Query(ctx, `WITH exp AS (UPDATE delivery_offers SET status='expired', responded_at=now()
		WHERE status='pending' AND expires_at < now() RETURNING delivery_id, driver_id)
		UPDATE deliveries d SET status='searching' FROM exp WHERE d.id=exp.delivery_id AND d.status='offered' RETURNING d.id, exp.driver_id`)
	if err != nil {
		slog.Error("expire offers", "err", err)
		return
	}
	type pair struct{ delivery, driver string }
	var list []pair
	for rows.Next() {
		var p pair
		if rows.Scan(&p.delivery, &p.driver) == nil {
			list = append(list, p)
		}
	}
	rows.Close()
	for _, p := range list {
		_ = s.PublishRTToUser(p.driver, "delivery.offer_expired", map[string]any{"delivery_id": p.delivery})
		s.dispatch(ctx, p.delivery)
	}
}

func (s *svc) retrySearching(ctx context.Context) {
	rows, err := s.DB.Query(ctx, `SELECT id FROM deliveries WHERE status='searching' ORDER BY created_at LIMIT 50`)
	if err != nil {
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		s.dispatch(ctx, id)
	}
}

// PublishRTToUser pushes a realtime (non-persisted) message to a user's live sessions.
func (s *svc) PublishRTToUser(userID, typ string, data any) error {
	return s.Bus.PublishRT(events.RTUserSubject(userID), events.RTMessage{Type: typ, Data: data})
}

// --- offers ---

type offerView struct {
	ID         string    `json:"id"`
	ExpiresAt  time.Time `json:"expires_at"`
	ExpiresIn  int       `json:"expires_in"`
	DistanceKm float64   `json:"distance_to_store_km"`
	Delivery   Delivery  `json:"delivery"`
}

func (s *svc) currentOffer(w http.ResponseWriter, r *http.Request) error {
	var o offerView
	var deliveryID string
	err := s.DB.QueryRow(r.Context(), `SELECT id, delivery_id, expires_at, distance_km::float8 FROM delivery_offers
		WHERE driver_id=$1 AND status='pending' AND expires_at > now() ORDER BY created_at DESC LIMIT 1`, auth.MustUser(r).UserID).
		Scan(&o.ID, &deliveryID, &o.ExpiresAt, &o.DistanceKm)
	if database.IsNotFound(err) {
		return httpx.OK(w, map[string]any{"offer": nil})
	}
	if err != nil {
		return err
	}
	if o.Delivery, err = s.getDelivery(r.Context(), s.DB, "d.id=$1", deliveryID); err != nil {
		return err
	}
	o.ExpiresIn = int(math.Max(0, time.Until(o.ExpiresAt).Seconds()))
	return httpx.OK(w, map[string]any{"offer": o})
}

func (s *svc) acceptOffer(w http.ResponseWriter, r *http.Request) error {
	uid := auth.MustUser(r).UserID
	ctx := r.Context()
	var deliveryID string
	err := database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE delivery_offers SET status='accepted', responded_at=now()
			WHERE id=$1 AND driver_id=$2 AND status='pending' AND expires_at > now() RETURNING delivery_id`, r.PathValue("id"), uid).Scan(&deliveryID)
		if database.IsNotFound(err) {
			return httpx.Err(http.StatusGone, "offer_expired", "This offer has expired")
		}
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE deliveries SET status='assigned', driver_id=$2, assigned_at=now(), needs_admin=false
			WHERE id=$1 AND status='offered'`, deliveryID, uid)
		if err == nil && tag.RowsAffected() == 0 {
			return httpx.Err(http.StatusGone, "offer_expired", "This order is no longer available")
		}
		return err
	})
	if err != nil {
		return err
	}
	d, err := s.getDelivery(ctx, s.DB, "d.id=$1", deliveryID)
	if err != nil {
		return err
	}
	_ = s.Bus.Publish(ctx, events.SubjectDeliveryAssigned, s.event(d))
	return httpx.OK(w, d) // the app opens navigation to the store
}

func (s *svc) rejectOffer(w http.ResponseWriter, r *http.Request) error {
	var deliveryID string
	err := s.DB.QueryRow(r.Context(), `UPDATE delivery_offers SET status='rejected', responded_at=now()
		WHERE id=$1 AND driver_id=$2 AND status='pending' RETURNING delivery_id`, r.PathValue("id"), auth.MustUser(r).UserID).Scan(&deliveryID)
	if database.IsNotFound(err) {
		return httpx.NotFound("Offer not found")
	}
	if err != nil {
		return err
	}
	_, _ = s.DB.Exec(r.Context(), `UPDATE deliveries SET status='searching' WHERE id=$1 AND status='offered'`, deliveryID)
	go s.dispatch(context.Background(), deliveryID) // reallocate immediately
	return httpx.OK(w, map[string]bool{"rejected": true})
}

// --- delivery actions ---

func (s *svc) myDelivery(r *http.Request) (Delivery, error) {
	d, err := s.getDelivery(r.Context(), s.DB, "d.id=$1", r.PathValue("id"))
	if err != nil {
		return d, err
	}
	if d.DriverID == nil || *d.DriverID != auth.MustUser(r).UserID {
		return d, httpx.NotFound("Delivery not found")
	}
	return d, nil
}

func (s *svc) step(w http.ResponseWriter, r *http.Request, from []string, to, tsCol, subject string) error {
	d, err := s.myDelivery(r)
	if err != nil {
		return err
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE deliveries SET status=$2, `+tsCol+`=now() WHERE id=$1 AND status = ANY($3)`, d.ID, to, from)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.Conflict("Delivery is " + d.Status)
	}
	d, err = s.getDelivery(r.Context(), s.DB, "d.id=$1", d.ID)
	if err != nil {
		return err
	}
	_ = s.Bus.Publish(r.Context(), subject, s.event(d))
	return httpx.OK(w, d)
}

func (s *svc) markArrived(w http.ResponseWriter, r *http.Request) error {
	return s.step(w, r, []string{"assigned"}, "arrived", "arrived_at", events.SubjectDeliveryArrived)
}

func (s *svc) markPicked(w http.ResponseWriter, r *http.Request) error {
	return s.step(w, r, []string{"assigned", "arrived"}, "picked_up", "picked_at", events.SubjectDeliveryPickedUp)
}

// complete requires the customer's 4-digit OTP (or the customer confirming receipt in their app).
func (s *svc) complete(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		OTP string `json:"otp"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	d, err := s.myDelivery(r)
	if err != nil {
		return err
	}
	if d.Status == "delivered" {
		return httpx.OK(w, d)
	}
	if d.Status != "picked_up" {
		return httpx.Conflict("Pick up the order before completing the delivery")
	}
	if len(req.OTP) != 4 {
		return httpx.Validation(map[string]string{"otp": "Enter the 4-digit code from the customer"})
	}
	var res struct {
		Valid bool `json:"valid"`
	}
	if err := s.orders.Do(r.Context(), http.MethodPost, "/internal/orders/"+d.OrderID+"/verify-otp",
		map[string]string{"otp": req.OTP, "driver_id": *d.DriverID}, &res); err != nil {
		return err
	}
	if !res.Valid {
		return httpx.Unprocessable("invalid_otp", "Invalid OTP. Ask the customer to check the code in their app.")
	}
	if err := s.finish(r.Context(), d); err != nil {
		return err
	}
	d, err = s.getDelivery(r.Context(), s.DB, "d.id=$1", d.ID)
	if err != nil {
		return err
	}
	return httpx.OK(w, d)
}

// finish marks a delivery delivered and books the rider's earnings instantly.
func (s *svc) finish(ctx context.Context, d Delivery) error {
	err := database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE deliveries SET status='delivered', delivered_at=now() WHERE id=$1 AND status <> 'delivered'`, d.ID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO earnings(driver_id, delivery_id, order_number, distance_km, base_pay, incentive, tip, total)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (delivery_id) DO NOTHING`,
			*d.DriverID, d.ID, d.OrderNumber, d.DistanceKm, d.BasePay, d.Incentive, d.Tip, d.Payout)
		return err
	})
	if err != nil {
		return err
	}
	d.Status = "delivered"
	_ = s.Bus.Publish(ctx, events.SubjectDeliveryCompleted, s.event(d))
	s.Bus.Notify(ctx, events.Notification{UserIDs: []string{*d.DriverID}, Type: "delivery.completed", Title: fmt.Sprintf("+%.2f ETB earned", d.Payout),
		Body: "Order #" + d.OrderNumber + " delivered. Great job!", Data: map[string]any{"delivery_id": d.ID}})
	return nil
}

// weekStart returns Monday 00:00 (Addis Ababa) of the week containing t.
func weekStart(t time.Time) time.Time {
	t = t.In(httpx.Location())
	offset := (int(t.Weekday()) + 6) % 7
	d := t.AddDate(0, 0, -offset)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, httpx.Location())
}

// driverCancel releases an accepted delivery; 3 cancellations in a week block the rider for 2 days.
func (s *svc) driverCancel(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Reason string `json:"reason"`
	}
	_ = httpx.Decode(r, &req)
	d, err := s.myDelivery(r)
	if err != nil {
		return err
	}
	uid := auth.MustUser(r).UserID
	ctx := r.Context()
	var count int
	var blockedUntil *time.Time
	err = database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE deliveries SET status='searching', driver_id=NULL, assigned_at=NULL, arrived_at=NULL
			WHERE id=$1 AND driver_id=$2 AND status IN ('assigned','arrived')`, d.ID, uid)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.Conflict("This delivery can no longer be cancelled")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO driver_cancellations(driver_id, delivery_id, order_number, reason) VALUES ($1,$2,$3,$4)`,
			uid, d.ID, d.OrderNumber, req.Reason); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM driver_cancellations WHERE driver_id=$1 AND created_at >= $2`, uid, weekStart(time.Now())).Scan(&count); err != nil {
			return err
		}
		if count >= s.cancelLimit {
			t := time.Now().Add(s.blockFor)
			blockedUntil = &t
			_, err = tx.Exec(ctx, `UPDATE drivers SET blocked_until=$2, is_online=false, updated_at=now() WHERE user_id=$1`, uid, t)
		}
		return err
	})
	if err != nil {
		return err
	}
	_ = s.Bus.Publish(ctx, events.SubjectDeliveryUnassigned, s.event(d))
	if blockedUntil != nil {
		s.Bus.Notify(ctx, events.Notification{UserIDs: []string{uid}, Type: "driver.blocked", Title: "Account paused for 2 days",
			Body: fmt.Sprintf("You cancelled %d orders this week. You can go online again on %s.", count, blockedUntil.In(httpx.Location()).Format("Mon 2 Jan 15:04"))})
	}
	go s.dispatch(context.Background(), d.ID)
	return httpx.OK(w, map[string]any{"cancelled": true, "weekly_cancellations": count, "limit": s.cancelLimit, "blocked_until": blockedUntil})
}
