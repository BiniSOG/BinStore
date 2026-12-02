package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/geo"
	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/jackc/pgx/v5"
)

type Doc struct {
	ID      string `json:"id"`
	DocType string `json:"doc_type"`
	URL     string `json:"url"`
}

type Driver struct {
	UserID       string     `json:"user_id"`
	Name         string     `json:"name"`
	Phone        string     `json:"phone"`
	VehicleType  string     `json:"vehicle_type"`
	VehiclePlate string     `json:"vehicle_plate"`
	KYCStatus    string     `json:"kyc_status"`
	KYCReason    string     `json:"kyc_reason"`
	IsOnline     bool       `json:"is_online"`
	BlockedUntil *time.Time `json:"blocked_until"`
	IsBlocked    bool       `json:"is_blocked"`
	LastLat      *float64   `json:"last_lat"`
	LastLng      *float64   `json:"last_lng"`
	LastSeenAt   *time.Time `json:"last_seen_at"`
	CreatedAt    time.Time  `json:"created_at"`
	Documents    []Doc      `json:"documents,omitempty"`
	DistanceKm   *float64   `json:"distance_km,omitempty"`
	Busy         bool       `json:"busy"`
}

const driverCols = `user_id, name, phone, vehicle_type, vehicle_plate, kyc_status, kyc_reason, is_online, blocked_until, last_lat, last_lng,
	last_seen_at, created_at, EXISTS(SELECT 1 FROM deliveries x WHERE x.driver_id=drivers.user_id AND x.status IN ('assigned','arrived','picked_up'))`

func scanDriver(row pgx.Row) (Driver, error) {
	var d Driver
	err := row.Scan(&d.UserID, &d.Name, &d.Phone, &d.VehicleType, &d.VehiclePlate, &d.KYCStatus, &d.KYCReason, &d.IsOnline, &d.BlockedUntil,
		&d.LastLat, &d.LastLng, &d.LastSeenAt, &d.CreatedAt, &d.Busy)
	d.IsBlocked = d.BlockedUntil != nil && d.BlockedUntil.After(time.Now())
	return d, err
}

// ensureDriver returns the caller's driver profile, creating it on first use.
func (s *svc) ensureDriver(r *http.Request) (Driver, error) {
	p := auth.MustUser(r)
	_, err := s.DB.Exec(r.Context(), `INSERT INTO drivers(user_id, name, phone) VALUES ($1,$2,$3) ON CONFLICT (user_id) DO NOTHING`, p.UserID, p.Name, p.Phone)
	if err != nil {
		return Driver{}, err
	}
	d, err := scanDriver(s.DB.QueryRow(r.Context(), `SELECT `+driverCols+` FROM drivers WHERE user_id=$1`, p.UserID))
	if err != nil {
		return d, err
	}
	d.Documents, err = s.docs(r.Context(), d.UserID)
	return d, err
}

func (s *svc) docs(ctx context.Context, driverID string) ([]Doc, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, doc_type, url FROM driver_documents WHERE driver_id=$1 ORDER BY created_at`, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Doc{}
	for rows.Next() {
		var d Doc
		if err := rows.Scan(&d.ID, &d.DocType, &d.URL); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *svc) me(w http.ResponseWriter, r *http.Request) error {
	d, err := s.ensureDriver(r)
	if err != nil {
		return err
	}
	// First login → the app forces KYC upload while kyc_required is true.
	return httpx.OK(w, map[string]any{"driver": d, "kyc_required": d.KYCStatus == "not_submitted" || d.KYCStatus == "rejected"})
}

func (s *svc) submitKYC(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Name         string `json:"name"`
		VehicleType  string `json:"vehicle_type"`
		VehiclePlate string `json:"vehicle_plate"`
		Documents    []Doc  `json:"documents"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	d, err := s.ensureDriver(r)
	if err != nil {
		return err
	}
	if d.KYCStatus == "approved" || d.KYCStatus == "pending" {
		return httpx.Conflict("KYC is already " + d.KYCStatus)
	}
	f := map[string]string{}
	if strings.TrimSpace(req.Name) == "" {
		f["name"] = "Full name is required"
	}
	switch req.VehicleType {
	case "bicycle", "on_foot":
	case "motorbike", "car":
		if strings.TrimSpace(req.VehiclePlate) == "" {
			f["vehicle_plate"] = "Plate number is required"
		}
	default:
		f["vehicle_type"] = "Choose your vehicle type"
	}
	has := map[string]bool{}
	for _, doc := range req.Documents {
		if doc.URL != "" {
			has[doc.DocType] = true
		}
	}
	if !has["national_id"] {
		f["documents.national_id"] = "National ID is required"
	}
	if (req.VehicleType == "motorbike" || req.VehicleType == "car") && !has["driving_license"] {
		f["documents.driving_license"] = "Driving license is required"
	}
	if !has["selfie"] {
		f["documents.selfie"] = "A selfie is required"
	}
	if len(f) > 0 {
		return httpx.Validation(f)
	}
	err = database.InTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `UPDATE drivers SET name=$2, vehicle_type=$3, vehicle_plate=$4, kyc_status='pending', kyc_reason='', updated_at=now() WHERE user_id=$1`,
			d.UserID, req.Name, req.VehicleType, strings.ToUpper(req.VehiclePlate)); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM driver_documents WHERE driver_id=$1`, d.UserID); err != nil {
			return err
		}
		for _, doc := range req.Documents {
			dt := doc.DocType
			switch dt {
			case "national_id", "driving_license", "vehicle_registration", "selfie":
			default:
				dt = "other"
			}
			if _, err := tx.Exec(r.Context(), `INSERT INTO driver_documents(driver_id, doc_type, url) VALUES ($1,$2,$3)`, d.UserID, dt, doc.URL); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.me(w, r)
}

func (s *svc) setOnline(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Online bool     `json:"online"`
		Lat    *float64 `json:"lat"`
		Lng    *float64 `json:"lng"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	d, err := s.ensureDriver(r)
	if err != nil {
		return err
	}
	if req.Online {
		if d.KYCStatus != "approved" {
			return httpx.Forbidden("Your KYC must be approved before your first delivery")
		}
		if d.IsBlocked {
			return httpx.Err(http.StatusForbidden, "driver_blocked",
				"You are blocked until "+d.BlockedUntil.In(httpx.Location()).Format("Mon 2 Jan 15:04")+" due to repeated cancellations")
		}
	}
	_, err = s.DB.Exec(r.Context(), `UPDATE drivers SET is_online=$2, last_lat=COALESCE($3,last_lat), last_lng=COALESCE($4,last_lng),
		last_seen_at=CASE WHEN $3::float8 IS NOT NULL THEN now() ELSE last_seen_at END, updated_at=now() WHERE user_id=$1`, d.UserID, req.Online, req.Lat, req.Lng)
	if err != nil {
		return err
	}
	return s.me(w, r)
}

// updateLocation is called every ~15 s by the rider app; it powers dispatch and live tracking.
func (s *svc) updateLocation(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Lat     float64 `json:"lat"`
		Lng     float64 `json:"lng"`
		Heading float64 `json:"heading"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	uid := auth.MustUser(r).UserID
	if _, err := s.DB.Exec(r.Context(), `UPDATE drivers SET last_lat=$2, last_lng=$3, last_seen_at=now() WHERE user_id=$1`, uid, req.Lat, req.Lng); err != nil {
		return err
	}
	d, err := scanDelivery(s.DB.QueryRow(r.Context(), `UPDATE deliveries d SET driver_lat=$2, driver_lng=$3, driver_seen_at=now()
		FROM deliveries d2 LEFT JOIN drivers dr ON dr.user_id=d2.driver_id
		WHERE d.id=d2.id AND d.driver_id=$1 AND d.status IN ('assigned','arrived','picked_up') RETURNING `+deliveryCols, uid, req.Lat, req.Lng))
	if err == nil {
		eta := s.etaMinutes(d)
		_ = s.PublishRTToUser(d.CustomerID, "driver.location", map[string]any{
			"order_id": d.OrderID, "lat": req.Lat, "lng": req.Lng, "heading": req.Heading, "eta_minutes": eta, "status": d.Status})
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

// etaMinutes estimates minutes until drop-off from the rider's current position.
func (s *svc) etaMinutes(d Delivery) int {
	if d.DriverLat == nil || d.DriverLng == nil {
		return int(geo.TravelMinutes(d.DistanceKm)) + 5
	}
	if d.Status == "picked_up" {
		return int(geo.TravelMinutes(geo.DistanceKm(*d.DriverLat, *d.DriverLng, d.DropLat, d.DropLng))) + 1
	}
	toStore := geo.TravelMinutes(geo.DistanceKm(*d.DriverLat, *d.DriverLng, d.StoreLat, d.StoreLng))
	return int(toStore+geo.TravelMinutes(d.DistanceKm)) + 3
}

func (s *svc) dashboard(w http.ResponseWriter, r *http.Request) error {
	d, err := s.ensureDriver(r)
	if err != nil {
		return err
	}
	loc := httpx.Location()
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	var out struct {
		Driver        Driver  `json:"driver"`
		TodayTrips    int     `json:"today_trips"`
		TodayEarnings float64 `json:"today_earnings"`
		WeekTrips     int     `json:"week_trips"`
		WeekEarnings  float64 `json:"week_earnings"`
		TotalTrips    int     `json:"total_trips"`
		TotalEarnings float64 `json:"total_earnings"`
		WeekCancels   int     `json:"week_cancellations"`
		CancelLimit   int     `json:"cancellation_limit"`
	}
	out.Driver, out.CancelLimit = d, s.cancelLimit
	err = s.DB.QueryRow(r.Context(), `SELECT count(*) FILTER (WHERE created_at >= $2), COALESCE(sum(total) FILTER (WHERE created_at >= $2),0)::float8,
		count(*) FILTER (WHERE created_at >= $3), COALESCE(sum(total) FILTER (WHERE created_at >= $3),0)::float8,
		count(*), COALESCE(sum(total),0)::float8 FROM earnings WHERE driver_id=$1`, d.UserID, today, weekStart(now)).
		Scan(&out.TodayTrips, &out.TodayEarnings, &out.WeekTrips, &out.WeekEarnings, &out.TotalTrips, &out.TotalEarnings)
	if err != nil {
		return err
	}
	_ = s.DB.QueryRow(r.Context(), `SELECT count(*) FROM driver_cancellations WHERE driver_id=$1 AND created_at >= $2`, d.UserID, weekStart(now)).Scan(&out.WeekCancels)
	return httpx.OK(w, out)
}

func (s *svc) activeDelivery(w http.ResponseWriter, r *http.Request) error {
	d, err := s.getDelivery(r.Context(), s.DB, "d.driver_id=$1 AND d.status IN ('assigned','arrived','picked_up') ORDER BY d.assigned_at DESC LIMIT 1", auth.MustUser(r).UserID)
	if err != nil {
		if e, ok := err.(*httpx.APIError); ok && e.Status == 404 {
			return httpx.OK(w, map[string]any{"delivery": nil})
		}
		return err
	}
	return httpx.OK(w, map[string]any{"delivery": d, "customer_phone_masked": true})
}

func (s *svc) deliveryHistory(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 20)
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "delivered"
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+deliveryCols+deliveryFrom+` WHERE d.driver_id=$1 AND d.status=$2
		ORDER BY COALESCE(d.delivered_at, d.cancelled_at, d.created_at) DESC LIMIT $3 OFFSET $4`, auth.MustUser(r).UserID, status, p.Limit, p.Offset)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Delivery{}
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return err
		}
		out = append(out, d)
	}
	return httpx.OK(w, out)
}

// cancellations lists orders the rider accepted then cancelled, with the weekly count.
func (s *svc) cancellations(w http.ResponseWriter, r *http.Request) error {
	d, err := s.ensureDriver(r)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT c.id, c.order_number, c.reason, c.created_at, dl.store_name FROM driver_cancellations c
		JOIN deliveries dl ON dl.id=c.delivery_id WHERE c.driver_id=$1 ORDER BY c.created_at DESC LIMIT 100`, d.UserID)
	if err != nil {
		return err
	}
	defer rows.Close()
	type item struct {
		ID          string    `json:"id"`
		OrderNumber string    `json:"order_number"`
		Reason      string    `json:"reason"`
		CreatedAt   time.Time `json:"created_at"`
		StoreName   string    `json:"store_name"`
	}
	items := []item{}
	week := 0
	ws := weekStart(time.Now())
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.OrderNumber, &it.Reason, &it.CreatedAt, &it.StoreName); err != nil {
			return err
		}
		if !it.CreatedAt.Before(ws) {
			week++
		}
		items = append(items, it)
	}
	return httpx.OK(w, map[string]any{"items": items, "this_week": week, "limit": s.cancelLimit, "blocked_until": d.BlockedUntil, "is_blocked": d.IsBlocked})
}

func (s *svc) earnings(w http.ResponseWriter, r *http.Request) error {
	uid := auth.MustUser(r).UserID
	from := httpx.QueryDate(r, "from", weekStart(time.Now()))
	to := httpx.QueryDate(r, "to", time.Now()).Add(24 * time.Hour)
	rows, err := s.DB.Query(r.Context(), `SELECT id, order_number, distance_km::float8, base_pay::float8, incentive::float8, tip::float8, total::float8, created_at
		FROM earnings WHERE driver_id=$1 AND created_at >= $2 AND created_at < $3 ORDER BY created_at DESC`, uid, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	type item struct {
		ID          string    `json:"id"`
		OrderNumber string    `json:"order_number"`
		DistanceKm  float64   `json:"distance_km"`
		BasePay     float64   `json:"base_pay"`
		Incentive   float64   `json:"incentive"`
		Tip         float64   `json:"tip"`
		Total       float64   `json:"total"`
		CreatedAt   time.Time `json:"created_at"`
	}
	items := []item{}
	var sum struct {
		Trips      int     `json:"trips"`
		BasePay    float64 `json:"base_pay"`
		Incentives float64 `json:"incentives"`
		Tips       float64 `json:"tips"`
		Total      float64 `json:"total"`
	}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.OrderNumber, &it.DistanceKm, &it.BasePay, &it.Incentive, &it.Tip, &it.Total, &it.CreatedAt); err != nil {
			return err
		}
		sum.Trips++
		sum.BasePay += it.BasePay
		sum.Incentives += it.Incentive
		sum.Tips += it.Tip
		sum.Total += it.Total
		items = append(items, it)
	}
	sum.BasePay, sum.Incentives, sum.Tips, sum.Total = httpx.Round2(sum.BasePay), httpx.Round2(sum.Incentives), httpx.Round2(sum.Tips), httpx.Round2(sum.Total)
	return httpx.OK(w, map[string]any{"from": from, "to": to, "summary": sum, "items": items})
}

// generateStatements creates last week's statement for every rider (runs hourly; statements appear on Monday).
func (s *svc) generateStatements(ctx context.Context) {
	thisWeek := weekStart(time.Now())
	lastWeek := thisWeek.AddDate(0, 0, -7)
	tag, err := s.DB.Exec(ctx, `INSERT INTO weekly_statements(driver_id, week_start, week_end, trips, distance_km, base_pay, incentives, tips, total)
		SELECT driver_id, $1::date, ($2::date - 1), count(*), COALESCE(sum(distance_km),0), COALESCE(sum(base_pay),0), COALESCE(sum(incentive),0),
		  COALESCE(sum(tip),0), COALESCE(sum(total),0)
		FROM earnings WHERE created_at >= $1 AND created_at < $2 GROUP BY driver_id
		ON CONFLICT (driver_id, week_start) DO NOTHING`, lastWeek, thisWeek)
	if err != nil {
		slog.Error("weekly statements", "err", err)
		return
	}
	if n := tag.RowsAffected(); n > 0 {
		slog.Info("weekly statements generated", "count", n, "week", lastWeek.Format("2006-01-02"))
	}
}

func (s *svc) statements(w http.ResponseWriter, r *http.Request) error {
	s.generateStatements(r.Context())
	rows, err := s.DB.Query(r.Context(), `SELECT id, week_start, week_end, trips, distance_km::float8, base_pay::float8, incentives::float8, tips::float8, total::float8, generated_at
		FROM weekly_statements WHERE driver_id=$1 ORDER BY week_start DESC LIMIT 52`, auth.MustUser(r).UserID)
	if err != nil {
		return err
	}
	defer rows.Close()
	type st struct {
		ID          string    `json:"id"`
		WeekStart   time.Time `json:"week_start"`
		WeekEnd     time.Time `json:"week_end"`
		Trips       int       `json:"trips"`
		DistanceKm  float64   `json:"distance_km"`
		BasePay     float64   `json:"base_pay"`
		Incentives  float64   `json:"incentives"`
		Tips        float64   `json:"tips"`
		Total       float64   `json:"total"`
		GeneratedAt time.Time `json:"generated_at"`
	}
	out := []st{}
	for rows.Next() {
		var x st
		if err := rows.Scan(&x.ID, &x.WeekStart, &x.WeekEnd, &x.Trips, &x.DistanceKm, &x.BasePay, &x.Incentives, &x.Tips, &x.Total, &x.GeneratedAt); err != nil {
			return err
		}
		out = append(out, x)
	}
	return httpx.OK(w, out)
}

// --- customer tracking & masked calling ---

func (s *svc) tracking(w http.ResponseWriter, r *http.Request) error {
	d, err := s.getDelivery(r.Context(), s.DB, "d.order_id=$1", r.PathValue("order_id"))
	if err != nil {
		if e, ok := err.(*httpx.APIError); ok && e.Status == 404 {
			return httpx.OK(w, map[string]any{"status": "pending", "driver": nil, "refresh_seconds": 15})
		}
		return err
	}
	p := auth.MustUser(r)
	if p.Role == auth.RoleCustomer && d.CustomerID != p.UserID {
		return httpx.NotFound("Order not found")
	}
	resp := map[string]any{
		"status": d.Status, "store": map[string]any{"name": d.StoreName, "lat": d.StoreLat, "lng": d.StoreLng},
		"drop": map[string]any{"lat": d.DropLat, "lng": d.DropLng, "address": d.DropAddress}, "refresh_seconds": 15,
		"eta_minutes": s.etaMinutes(d), "driver": nil,
	}
	if d.DriverID != nil {
		var vt, plate string
		_ = s.DB.QueryRow(r.Context(), `SELECT vehicle_type, vehicle_plate FROM drivers WHERE user_id=$1`, *d.DriverID).Scan(&vt, &plate)
		resp["driver"] = map[string]any{"name": d.DriverName, "vehicle_type": vt, "plate": plate, "lat": d.DriverLat, "lng": d.DriverLng, "updated_at": d.DriverSeenAt}
	}
	return httpx.OK(w, resp)
}

func pin4() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(9000))
	return fmt.Sprint(1000 + n.Int64())
}

// maskedSession creates a short-lived call bridge so neither party sees the other's number.
func (s *svc) maskedSession(ctx context.Context, d Delivery, callerPhone, calleePhone string) (map[string]any, error) {
	if calleePhone == "" {
		return nil, httpx.Unprocessable("no_phone", "Contact number is not available")
	}
	pin := pin4()
	b, _ := json.Marshal(map[string]string{"caller": callerPhone, "callee": calleePhone, "order_id": d.OrderID})
	if err := s.Redis.Set(ctx, "callmask:"+pin, b, 2*time.Hour).Err(); err != nil {
		return nil, err
	}
	return map[string]any{"masked_number": s.maskedNumber, "pin": pin, "dial": "tel:" + s.maskedNumber + ",," + pin + "#", "expires_in": 7200}, nil
}

func (s *svc) customerContact(w http.ResponseWriter, r *http.Request) error {
	d, err := s.getDelivery(r.Context(), s.DB, "d.order_id=$1", r.PathValue("order_id"))
	if err != nil {
		return err
	}
	if d.CustomerID != auth.MustUser(r).UserID || d.DriverID == nil || d.Status == "delivered" || d.Status == "cancelled" {
		return httpx.NotFound("No active delivery partner for this order")
	}
	var driverPhone string
	_ = s.DB.QueryRow(r.Context(), `SELECT phone FROM drivers WHERE user_id=$1`, *d.DriverID).Scan(&driverPhone)
	out, err := s.maskedSession(r.Context(), d, d.customerPhone, driverPhone)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (s *svc) driverContact(w http.ResponseWriter, r *http.Request) error {
	d, err := s.myDelivery(r)
	if err != nil {
		return err
	}
	target := d.customerPhone
	if r.URL.Query().Get("who") == "store" {
		target = d.StorePhone
	}
	out, err := s.maskedSession(r.Context(), d, auth.MustUser(r).Phone, target)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

// resolveMaskedCall is used by the telephony (IVR) provider to bridge a call by PIN.
func (s *svc) resolveMaskedCall(w http.ResponseWriter, r *http.Request) error {
	raw, err := s.Redis.Get(r.Context(), "callmask:"+r.PathValue("pin")).Result()
	if err != nil {
		return httpx.NotFound("Unknown or expired PIN")
	}
	var m map[string]string
	_ = json.Unmarshal([]byte(raw), &m)
	return httpx.OK(w, map[string]string{"connect_to": m["callee"], "order_id": m["order_id"]})
}

// --- admin ---

func (s *svc) adminDrivers(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 25)
	kyc := r.URL.Query().Get("kyc_status")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	online := r.URL.Query().Get("online")
	where := ` WHERE ($1='' OR kyc_status=$1) AND ($2='' OR name ILIKE '%'||$2||'%' OR phone ILIKE '%'||$2||'%') AND ($3='' OR is_online = ($3='true'))`
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM drivers`+where, kyc, q, online).Scan(&total); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+driverCols+` FROM drivers`+where+` ORDER BY (kyc_status='pending') DESC, created_at DESC LIMIT $4 OFFSET $5`,
		kyc, q, online, p.Limit, p.Offset)
	if err != nil {
		return err
	}
	items := []Driver{}
	for rows.Next() {
		d, err := scanDriver(rows)
		if err != nil {
			rows.Close()
			return err
		}
		items = append(items, d)
	}
	rows.Close()
	for i := range items {
		items[i].Documents, _ = s.docs(r.Context(), items[i].UserID)
	}
	return httpx.OK(w, httpx.Paged[Driver]{Items: items, Page: p.Page, Limit: p.Limit, Total: total})
}

func (s *svc) adminDriver(w http.ResponseWriter, r *http.Request) error {
	d, err := scanDriver(s.DB.QueryRow(r.Context(), `SELECT `+driverCols+` FROM drivers WHERE user_id=$1`, r.PathValue("id")))
	if database.IsNotFound(err) {
		return httpx.NotFound("Driver not found")
	}
	if err != nil {
		return err
	}
	d.Documents, err = s.docs(r.Context(), d.UserID)
	if err != nil {
		return err
	}
	return httpx.OK(w, d)
}

func (s *svc) adminKYC(status string) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		var req struct {
			Reason string `json:"reason"`
		}
		_ = httpx.Decode(r, &req)
		if status == "rejected" && strings.TrimSpace(req.Reason) == "" {
			return httpx.Validation(map[string]string{"reason": "A reason is required"})
		}
		d, err := scanDriver(s.DB.QueryRow(r.Context(), `UPDATE drivers SET kyc_status=$2, kyc_reason=$3, updated_at=now() WHERE user_id=$1 RETURNING `+driverCols,
			r.PathValue("id"), status, req.Reason))
		if database.IsNotFound(err) {
			return httpx.NotFound("Driver not found")
		}
		if err != nil {
			return err
		}
		title, body := "KYC approved ✅", "You can now go online and start delivering."
		if status == "rejected" {
			title, body = "KYC needs attention", req.Reason
		}
		s.Bus.Notify(r.Context(), events.Notification{UserIDs: []string{d.UserID}, Type: "driver.kyc", Title: title, Body: body, Data: map[string]any{"kyc_status": status}})
		return httpx.OK(w, d)
	}
}

func (s *svc) adminUnblock(w http.ResponseWriter, r *http.Request) error {
	d, err := scanDriver(s.DB.QueryRow(r.Context(), `UPDATE drivers SET blocked_until=NULL, updated_at=now() WHERE user_id=$1 RETURNING `+driverCols, r.PathValue("id")))
	if database.IsNotFound(err) {
		return httpx.NotFound("Driver not found")
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, d)
}

func (s *svc) adminDeliveries(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 25)
	status := r.URL.Query().Get("status")
	needs := httpx.QueryBool(r, "needs_admin")
	orderID := r.URL.Query().Get("order_id")
	where := ` WHERE ($1='' OR d.status=$1 OR ($1='active' AND d.status IN ('searching','offered','assigned','arrived','picked_up'))) AND ($2=false OR (d.needs_admin AND d.status IN ('searching','offered'))) AND ($3='' OR d.order_id::text=$3)`
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM deliveries d`+where, status, needs, orderID).Scan(&total); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+deliveryCols+deliveryFrom+where+` ORDER BY d.needs_admin DESC, d.created_at DESC LIMIT $4 OFFSET $5`, status, needs, orderID, p.Limit, p.Offset)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []Delivery{}
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return err
		}
		items = append(items, d)
	}
	return httpx.OK(w, httpx.Paged[Delivery]{Items: items, Page: p.Page, Limit: p.Limit, Total: total})
}

// availableDrivers lists approved riders (nearest first) an admin can assign.
func (s *svc) availableDrivers(w http.ResponseWriter, r *http.Request) error {
	lat, hasLat := httpx.QueryFloat(r, "lat")
	lng, _ := httpx.QueryFloat(r, "lng")
	if id := r.URL.Query().Get("delivery_id"); id != "" {
		if d, err := s.getDelivery(r.Context(), s.DB, "d.id=$1", id); err == nil {
			lat, lng, hasLat = d.StoreLat, d.StoreLng, true
		}
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+driverCols+` FROM drivers WHERE kyc_status='approved' AND (blocked_until IS NULL OR blocked_until < now())
		ORDER BY is_online DESC, last_seen_at DESC NULLS LAST LIMIT 100`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Driver{}
	for rows.Next() {
		d, err := scanDriver(rows)
		if err != nil {
			return err
		}
		if hasLat && d.LastLat != nil && d.LastLng != nil {
			km := httpx.Round2(geo.DistanceKm(lat, lng, *d.LastLat, *d.LastLng))
			d.DistanceKm = &km
		}
		out = append(out, d)
	}
	return httpx.OK(w, out)
}

// adminAssign assigns (or reassigns) a delivery directly; the rider sees it in the app.
func (s *svc) adminAssign(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		DriverID string `json:"driver_id"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	var prevDriver *string
	err := database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		var kyc string
		var busy bool
		if err := tx.QueryRow(ctx, `SELECT kyc_status, EXISTS(SELECT 1 FROM deliveries x WHERE x.driver_id=$1 AND x.status IN ('assigned','arrived','picked_up') AND x.id<>$2)
			FROM drivers WHERE user_id=$1`, req.DriverID, r.PathValue("id")).Scan(&kyc, &busy); err != nil {
			if database.IsNotFound(err) {
				return httpx.NotFound("Driver not found")
			}
			return err
		}
		if kyc != "approved" {
			return httpx.Unprocessable("kyc_not_approved", "This driver's KYC is not approved")
		}
		if busy {
			return httpx.Conflict("This driver is already on another delivery")
		}
		var status string
		if err := tx.QueryRow(ctx, `SELECT status, driver_id FROM deliveries WHERE id=$1 FOR UPDATE`, r.PathValue("id")).Scan(&status, &prevDriver); err != nil {
			if database.IsNotFound(err) {
				return httpx.NotFound("Delivery not found")
			}
			return err
		}
		if status == "delivered" || status == "cancelled" {
			return httpx.Conflict("Delivery is already " + status)
		}
		if _, err := tx.Exec(ctx, `UPDATE delivery_offers SET status='withdrawn', responded_at=now() WHERE delivery_id=$1 AND status='pending'`, r.PathValue("id")); err != nil {
			return err
		}
		newStatus := "assigned"
		if status == "picked_up" {
			newStatus = "picked_up" // handover mid-route keeps the picked state
		}
		_, err := tx.Exec(ctx, `UPDATE deliveries SET driver_id=$2, status=$3, assigned_at=now(), needs_admin=false WHERE id=$1`, r.PathValue("id"), req.DriverID, newStatus)
		return err
	})
	if err != nil {
		return err
	}
	d, err := s.getDelivery(ctx, s.DB, "d.id=$1", r.PathValue("id"))
	if err != nil {
		return err
	}
	if prevDriver != nil && *prevDriver != req.DriverID {
		s.Bus.Notify(ctx, events.Notification{UserIDs: []string{*prevDriver}, Type: "delivery.unassigned", Title: "Order #" + d.OrderNumber + " reassigned",
			Body: "An admin reassigned this delivery to another partner.", Data: map[string]any{"delivery_id": d.ID}, Alert: true})
	}
	s.Bus.Notify(ctx, events.Notification{UserIDs: []string{req.DriverID}, Type: "delivery.assigned", Alert: true, Title: "New delivery assigned",
		Body: fmt.Sprintf("Admin assigned order #%s from %s to you · %.0f ETB", d.OrderNumber, d.StoreName, d.Payout),
		Data: map[string]any{"delivery_id": d.ID}})
	_ = s.Bus.Publish(ctx, events.SubjectDeliveryAssigned, s.event(d))
	return httpx.OK(w, d)
}
