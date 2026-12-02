// Merchant service: merchant (dark store) registration with KYC, admin
// approval / rejection / suspension and store settings. Store data is
// replicated to other services through merchant.updated events.
package main

import (
	"context"
	"embed"
	"net/http"
	"strings"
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
	a := app.New("merchant-service", app.Options{Migrations: migrations, Bus: true})
	s := &svc{a}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /merchants/register", auth.Require(s.register, auth.RoleMerchant))
	mux.HandleFunc("GET /merchants/me", auth.Require(s.me, auth.RoleMerchant))
	mux.HandleFunc("PATCH /merchants/me", auth.Require(s.updateMe, auth.RoleMerchant))

	mux.HandleFunc("GET /admin/merchants", auth.Require(s.adminList, auth.RoleAdmin))
	mux.HandleFunc("GET /admin/merchants/{id}", auth.Require(s.adminGet, auth.RoleAdmin))
	mux.HandleFunc("POST /admin/merchants/{id}/approve", auth.Require(s.adminSetStatus("approved"), auth.RoleAdmin))
	mux.HandleFunc("POST /admin/merchants/{id}/reject", auth.Require(s.adminSetStatus("rejected"), auth.RoleAdmin))
	mux.HandleFunc("POST /admin/merchants/{id}/suspend", auth.Require(s.adminSetStatus("suspended"), auth.RoleAdmin))
	mux.HandleFunc("POST /admin/merchants/{id}/reinstate", auth.Require(s.adminSetStatus("approved"), auth.RoleAdmin))
	mux.HandleFunc("PATCH /admin/merchants/{id}", auth.Require(s.adminUpdate, auth.RoleAdmin))

	mux.HandleFunc("GET /internal/merchants/{id}", auth.Internal(a.Cfg.InternalToken, s.internalGet))
	a.Serve(mux)
}

type Doc struct {
	ID        string    `json:"id"`
	DocType   string    `json:"doc_type"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"created_at"`
}

type Merchant struct {
	ID                string     `json:"id"`
	OwnerUserID       string     `json:"owner_user_id"`
	BusinessName      string     `json:"business_name"`
	OwnerName         string     `json:"owner_name"`
	Phone             string     `json:"phone"`
	Email             string     `json:"email"`
	BusinessLicenseNo string     `json:"business_license_no"`
	TIN               string     `json:"tin"`
	Address           string     `json:"address"`
	Subcity           string     `json:"subcity"`
	City              string     `json:"city"`
	Lat               float64    `json:"lat"`
	Lng               float64    `json:"lng"`
	PrepMinutes       int        `json:"prep_minutes"`
	CommissionRate    float64    `json:"commission_rate"`
	IsOpen            bool       `json:"is_open"`
	Status            string     `json:"status"`
	StatusReason      string     `json:"status_reason"`
	ApprovedAt        *time.Time `json:"approved_at"`
	CreatedAt         time.Time  `json:"created_at"`
	Documents         []Doc      `json:"documents"`
}

const cols = `id, owner_user_id, business_name, owner_name, phone, email, business_license_no, tin, address, subcity, city,
	lat, lng, prep_minutes, commission_rate::float8, is_open, status, status_reason, approved_at, created_at`

func scan(row pgx.Row) (Merchant, error) {
	var m Merchant
	err := row.Scan(&m.ID, &m.OwnerUserID, &m.BusinessName, &m.OwnerName, &m.Phone, &m.Email, &m.BusinessLicenseNo, &m.TIN,
		&m.Address, &m.Subcity, &m.City, &m.Lat, &m.Lng, &m.PrepMinutes, &m.CommissionRate, &m.IsOpen, &m.Status,
		&m.StatusReason, &m.ApprovedAt, &m.CreatedAt)
	m.Documents = []Doc{}
	return m, err
}

func (s *svc) loadDocs(ctx context.Context, m *Merchant) error {
	rows, err := s.DB.Query(ctx, `SELECT id, doc_type, url, created_at FROM kyc_documents WHERE merchant_id=$1 ORDER BY created_at`, m.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d Doc
		if err := rows.Scan(&d.ID, &d.DocType, &d.URL, &d.CreatedAt); err != nil {
			return err
		}
		m.Documents = append(m.Documents, d)
	}
	return rows.Err()
}

func (s *svc) publish(ctx context.Context, m Merchant) {
	_ = s.Bus.Publish(ctx, events.SubjectMerchantUpdated, events.MerchantUpdated{
		MerchantID: m.ID, OwnerUserID: m.OwnerUserID, Name: m.BusinessName, Phone: m.Phone, Address: m.Address,
		Subcity: m.Subcity, Lat: m.Lat, Lng: m.Lng, PrepMinutes: m.PrepMinutes, CommissionRate: m.CommissionRate,
		Status: m.Status, IsOpen: m.IsOpen,
	})
}

type registerReq struct {
	BusinessName      string  `json:"business_name"`
	OwnerName         string  `json:"owner_name"`
	Phone             string  `json:"phone"`
	Email             string  `json:"email"`
	BusinessLicenseNo string  `json:"business_license_no"`
	TIN               string  `json:"tin"`
	Address           string  `json:"address"`
	Subcity           string  `json:"subcity"`
	Lat               float64 `json:"lat"`
	Lng               float64 `json:"lng"`
	Documents         []struct {
		DocType string `json:"doc_type"`
		URL     string `json:"url"`
	} `json:"documents"`
}

// register submits (or re-submits after rejection) the merchant KYC application.
func (s *svc) register(w http.ResponseWriter, r *http.Request) error {
	var req registerReq
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	f := map[string]string{}
	if strings.TrimSpace(req.BusinessName) == "" {
		f["business_name"] = "Business name is required"
	}
	if strings.TrimSpace(req.OwnerName) == "" {
		f["owner_name"] = "Owner name is required"
	}
	if strings.TrimSpace(req.Phone) == "" {
		f["phone"] = "Phone number is required"
	}
	if strings.TrimSpace(req.BusinessLicenseNo) == "" {
		f["business_license_no"] = "Business license number is required"
	}
	if strings.TrimSpace(req.Address) == "" || strings.TrimSpace(req.Subcity) == "" {
		f["address"] = "Store address and sub city are required"
	}
	if req.Lat == 0 && req.Lng == 0 {
		f["location"] = "Store location is required"
	}
	has := map[string]bool{}
	for _, d := range req.Documents {
		if d.URL != "" {
			has[d.DocType] = true
		}
	}
	if !has["business_license"] {
		f["documents.business_license"] = "Business license document is required"
	}
	if !has["national_id"] {
		f["documents.national_id"] = "Owner ID document is required"
	}
	if len(f) > 0 {
		return httpx.Validation(f)
	}
	uid := auth.MustUser(r).UserID
	var m Merchant
	err := database.InTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		var existing string
		err := tx.QueryRow(r.Context(), `SELECT status FROM merchants WHERE owner_user_id=$1`, uid).Scan(&existing)
		if err == nil && existing != "rejected" {
			return httpx.Conflict("Your store application already exists (status: " + existing + ")")
		}
		m, err = scan(tx.QueryRow(r.Context(), `INSERT INTO merchants(owner_user_id,business_name,owner_name,phone,email,business_license_no,tin,address,subcity,lat,lng)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
			ON CONFLICT (owner_user_id) DO UPDATE SET business_name=EXCLUDED.business_name, owner_name=EXCLUDED.owner_name,
			  phone=EXCLUDED.phone, email=EXCLUDED.email, business_license_no=EXCLUDED.business_license_no, tin=EXCLUDED.tin,
			  address=EXCLUDED.address, subcity=EXCLUDED.subcity, lat=EXCLUDED.lat, lng=EXCLUDED.lng,
			  status='pending', status_reason='', updated_at=now()
			RETURNING `+cols, uid, req.BusinessName, req.OwnerName, req.Phone, req.Email, req.BusinessLicenseNo, req.TIN,
			req.Address, req.Subcity, req.Lat, req.Lng))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM kyc_documents WHERE merchant_id=$1`, m.ID); err != nil {
			return err
		}
		for _, d := range req.Documents {
			if d.URL == "" {
				continue
			}
			dt := d.DocType
			if dt != "business_license" && dt != "national_id" && dt != "tin_certificate" {
				dt = "other"
			}
			if _, err := tx.Exec(r.Context(), `INSERT INTO kyc_documents(merchant_id, doc_type, url) VALUES ($1,$2,$3)`, m.ID, dt, d.URL); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := s.loadDocs(r.Context(), &m); err != nil {
		return err
	}
	s.publish(r.Context(), m)
	return httpx.Created(w, m)
}

func (s *svc) me(w http.ResponseWriter, r *http.Request) error {
	m, err := scan(s.DB.QueryRow(r.Context(), `SELECT `+cols+` FROM merchants WHERE owner_user_id=$1`, auth.MustUser(r).UserID))
	if database.IsNotFound(err) {
		return httpx.NotFound("No store registered yet")
	}
	if err != nil {
		return err
	}
	if err := s.loadDocs(r.Context(), &m); err != nil {
		return err
	}
	return httpx.OK(w, m)
}

// updateMe lets an approved merchant change operational settings.
func (s *svc) updateMe(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		IsOpen      *bool   `json:"is_open"`
		PrepMinutes *int    `json:"prep_minutes"`
		Phone       *string `json:"phone"`
		Email       *string `json:"email"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if req.PrepMinutes != nil && (*req.PrepMinutes < 1 || *req.PrepMinutes > 60) {
		return httpx.Validation(map[string]string{"prep_minutes": "must be between 1 and 60"})
	}
	m, err := scan(s.DB.QueryRow(r.Context(), `UPDATE merchants SET is_open=COALESCE($2,is_open), prep_minutes=COALESCE($3,prep_minutes),
		phone=COALESCE($4,phone), email=COALESCE($5,email), updated_at=now() WHERE owner_user_id=$1 RETURNING `+cols,
		auth.MustUser(r).UserID, req.IsOpen, req.PrepMinutes, req.Phone, req.Email))
	if database.IsNotFound(err) {
		return httpx.NotFound("No store registered yet")
	}
	if err != nil {
		return err
	}
	s.publish(r.Context(), m)
	return httpx.OK(w, m)
}

func (s *svc) adminList(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 20)
	status := r.URL.Query().Get("status")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	where := `WHERE ($1='' OR status=$1) AND ($2='' OR business_name ILIKE '%'||$2||'%' OR phone ILIKE '%'||$2||'%')`
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM merchants `+where, status, q).Scan(&total); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+cols+` FROM merchants `+where+` ORDER BY created_at DESC LIMIT $3 OFFSET $4`, status, q, p.Limit, p.Offset)
	if err != nil {
		return err
	}
	items := []Merchant{}
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			rows.Close()
			return err
		}
		items = append(items, m)
	}
	rows.Close()
	for i := range items {
		if err := s.loadDocs(r.Context(), &items[i]); err != nil {
			return err
		}
	}
	return httpx.OK(w, httpx.Paged[Merchant]{Items: items, Page: p.Page, Limit: p.Limit, Total: total})
}

func (s *svc) adminGet(w http.ResponseWriter, r *http.Request) error {
	m, err := scan(s.DB.QueryRow(r.Context(), `SELECT `+cols+` FROM merchants WHERE id=$1`, r.PathValue("id")))
	if database.IsNotFound(err) {
		return httpx.NotFound("Merchant not found")
	}
	if err != nil {
		return err
	}
	if err := s.loadDocs(r.Context(), &m); err != nil {
		return err
	}
	return httpx.OK(w, m)
}

func (s *svc) adminSetStatus(status string) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		var req struct {
			Reason         string   `json:"reason"`
			CommissionRate *float64 `json:"commission_rate"`
		}
		_ = httpx.Decode(r, &req)
		if (status == "rejected" || status == "suspended") && strings.TrimSpace(req.Reason) == "" {
			return httpx.Validation(map[string]string{"reason": "A reason is required"})
		}
		if req.CommissionRate != nil && (*req.CommissionRate < 0 || *req.CommissionRate > 0.5) {
			return httpx.Validation(map[string]string{"commission_rate": "must be between 0 and 0.5"})
		}
		m, err := scan(s.DB.QueryRow(r.Context(), `UPDATE merchants SET status=$2, status_reason=$3,
			commission_rate=COALESCE($4, commission_rate),
			approved_at=CASE WHEN $2='approved' THEN COALESCE(approved_at, now()) ELSE approved_at END, updated_at=now()
			WHERE id=$1 RETURNING `+cols, r.PathValue("id"), status, req.Reason, req.CommissionRate))
		if database.IsNotFound(err) {
			return httpx.NotFound("Merchant not found")
		}
		if err != nil {
			return err
		}
		if err := s.loadDocs(r.Context(), &m); err != nil {
			return err
		}
		s.publish(r.Context(), m)
		titles := map[string]string{
			"approved":  "Your store is approved 🎉",
			"rejected":  "Store application rejected",
			"suspended": "Your store has been suspended",
		}
		body := "You can now start receiving orders on BinStore."
		if status != "approved" {
			body = req.Reason
		}
		s.Bus.Notify(r.Context(), events.Notification{UserIDs: []string{m.OwnerUserID}, Type: "merchant.status", Title: titles[status], Body: body,
			Data: map[string]any{"status": status}})
		return httpx.OK(w, m)
	}
}

func (s *svc) adminUpdate(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		CommissionRate *float64 `json:"commission_rate"`
		PrepMinutes    *int     `json:"prep_minutes"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	m, err := scan(s.DB.QueryRow(r.Context(), `UPDATE merchants SET commission_rate=COALESCE($2,commission_rate), prep_minutes=COALESCE($3,prep_minutes),
		updated_at=now() WHERE id=$1 RETURNING `+cols, r.PathValue("id"), req.CommissionRate, req.PrepMinutes))
	if database.IsNotFound(err) {
		return httpx.NotFound("Merchant not found")
	}
	if err != nil {
		return err
	}
	s.publish(r.Context(), m)
	return httpx.OK(w, m)
}

func (s *svc) internalGet(w http.ResponseWriter, r *http.Request) error {
	m, err := scan(s.DB.QueryRow(r.Context(), `SELECT `+cols+` FROM merchants WHERE id=$1`, r.PathValue("id")))
	if database.IsNotFound(err) {
		return httpx.NotFound("Merchant not found")
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, m)
}
