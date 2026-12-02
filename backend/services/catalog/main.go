// Catalog service: categories, dark stores (replicated), products, search
// with autocomplete, merchant product management incl. CSV bulk upload, and
// inventory reservation for checkout.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/app"
	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/config"
	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/geo"
	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/jackc/pgx/v5"
)

//go:embed migrations/*.sql
var migrations embed.FS

const categoriesCacheKey = "catalog:categories"

type svc struct {
	*app.App
	radiusKm   float64
	fastETAMin int
}

func main() {
	a := app.New("catalog-service", app.Options{Migrations: migrations, Redis: true, Bus: true})
	s := &svc{App: a, radiusKm: config.Float("STORE_RADIUS_KM", 10), fastETAMin: config.Int("FAST_DELIVERY_MINUTES", 15)}
	app.Must(a.Bus.Subscribe(a.Ctx, "catalog-merchants", []string{events.SubjectMerchantUpdated}, s.onMerchantUpdated), "subscribe")

	mux := http.NewServeMux()
	// Public catalog.
	mux.HandleFunc("GET /categories", httpx.H(s.listCategories))
	mux.HandleFunc("GET /stores/nearby", httpx.H(s.nearbyStores))
	mux.HandleFunc("GET /stores/{id}", httpx.H(s.getStore))
	mux.HandleFunc("GET /products", httpx.H(s.listProducts))
	mux.HandleFunc("GET /products/suggest", httpx.H(s.suggest))
	mux.HandleFunc("GET /products/{id}", httpx.H(s.getProduct))
	// Merchant.
	mux.HandleFunc("GET /merchant/products", auth.Require(s.merchantProducts, auth.RoleMerchant))
	mux.HandleFunc("POST /merchant/products", auth.Require(s.createProduct, auth.RoleMerchant))
	mux.HandleFunc("PUT /merchant/products/{id}", auth.Require(s.updateProduct, auth.RoleMerchant))
	mux.HandleFunc("DELETE /merchant/products/{id}", auth.Require(s.deleteProduct, auth.RoleMerchant))
	mux.HandleFunc("PATCH /merchant/products/{id}/stock", auth.Require(s.updateStock, auth.RoleMerchant))
	mux.HandleFunc("POST /merchant/products/bulk", auth.Require(s.bulkUpload, auth.RoleMerchant))
	mux.HandleFunc("GET /merchant/products/template.csv", httpx.H(s.csvTemplate))
	mux.HandleFunc("GET /merchant/inventory/summary", auth.Require(s.inventorySummary, auth.RoleMerchant))
	// Admin.
	mux.HandleFunc("GET /admin/categories", auth.Require(s.adminCategories, auth.RoleAdmin))
	mux.HandleFunc("POST /admin/categories", auth.Require(s.createCategory, auth.RoleAdmin))
	mux.HandleFunc("PUT /admin/categories/{id}", auth.Require(s.updateCategory, auth.RoleAdmin))
	mux.HandleFunc("DELETE /admin/categories/{id}", auth.Require(s.deleteCategory, auth.RoleAdmin))
	mux.HandleFunc("GET /admin/products", auth.Require(s.adminProducts, auth.RoleAdmin))
	// Internal.
	mux.HandleFunc("POST /internal/products/lookup", auth.Internal(a.Cfg.InternalToken, s.lookup))
	mux.HandleFunc("POST /internal/inventory/reserve", auth.Internal(a.Cfg.InternalToken, s.reserve))
	mux.HandleFunc("POST /internal/inventory/release", auth.Internal(a.Cfg.InternalToken, s.release))
	mux.HandleFunc("GET /internal/stores/{id}", auth.Internal(a.Cfg.InternalToken, s.getStore))
	a.Serve(mux)
}

// --- store replica ---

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

type Store struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Address     string  `json:"address"`
	Subcity     string  `json:"subcity"`
	Lat         float64 `json:"lat"`
	Lng         float64 `json:"lng"`
	PrepMinutes int     `json:"prep_minutes"`
	IsOpen      bool    `json:"is_open"`
	Status      string  `json:"status"`
	DistanceKm  float64 `json:"distance_km,omitempty"`
	ETAMinutes  int     `json:"eta_minutes,omitempty"`
}

const storeCols = `id, name, address, subcity, lat, lng, prep_minutes, is_open, status`

func scanStore(row pgx.Row) (Store, error) {
	var st Store
	err := row.Scan(&st.ID, &st.Name, &st.Address, &st.Subcity, &st.Lat, &st.Lng, &st.PrepMinutes, &st.IsOpen, &st.Status)
	return st, err
}

// nearby returns approved, open stores within the service radius sorted by fastest ETA.
func (s *svc) nearby(ctx context.Context, lat, lng float64) ([]Store, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+storeCols+` FROM stores WHERE status='approved' AND is_open`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Store{}
	for rows.Next() {
		st, err := scanStore(rows)
		if err != nil {
			return nil, err
		}
		st.DistanceKm = httpx.Round2(geo.DistanceKm(lat, lng, st.Lat, st.Lng))
		if st.DistanceKm > s.radiusKm {
			continue
		}
		st.ETAMinutes = geo.ETAMinutes(st.PrepMinutes, st.DistanceKm)
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ETAMinutes < out[j].ETAMinutes })
	return out, rows.Err()
}

func (s *svc) nearbyStores(w http.ResponseWriter, r *http.Request) error {
	lat, ok1 := httpx.QueryFloat(r, "lat")
	lng, ok2 := httpx.QueryFloat(r, "lng")
	if !ok1 || !ok2 {
		return httpx.BadRequest("lat and lng are required")
	}
	stores, err := s.nearby(r.Context(), lat, lng)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"stores": stores, "serviceable": len(stores) > 0})
}

func (s *svc) getStore(w http.ResponseWriter, r *http.Request) error {
	st, err := scanStore(s.DB.QueryRow(r.Context(), `SELECT `+storeCols+` FROM stores WHERE id=$1`, r.PathValue("id")))
	if database.IsNotFound(err) {
		return httpx.NotFound("Store not found")
	}
	if err != nil {
		return err
	}
	if lat, ok := httpx.QueryFloat(r, "lat"); ok {
		if lng, ok := httpx.QueryFloat(r, "lng"); ok {
			st.DistanceKm = httpx.Round2(geo.DistanceKm(lat, lng, st.Lat, st.Lng))
			st.ETAMinutes = geo.ETAMinutes(st.PrepMinutes, st.DistanceKm)
		}
	}
	return httpx.OK(w, st)
}

// --- categories ---

type Category struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	IconURL   string `json:"icon_url"`
	Color     string `json:"color"`
	SortOrder int    `json:"sort_order"`
	IsActive  bool   `json:"is_active"`
}

func (s *svc) categories(ctx context.Context, onlyActive bool) ([]Category, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, name, slug, icon_url, color, sort_order, is_active FROM categories
		WHERE ($1 = false OR is_active) ORDER BY sort_order, name`, onlyActive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &c.IconURL, &c.Color, &c.SortOrder, &c.IsActive); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *svc) listCategories(w http.ResponseWriter, r *http.Request) error {
	if cached, err := s.Redis.Get(r.Context(), categoriesCacheKey).Bytes(); err == nil {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(cached)
		return nil
	}
	cats, err := s.categories(r.Context(), true)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(cats)
	s.Redis.Set(r.Context(), categoriesCacheKey, b, 5*time.Minute)
	return httpx.OK(w, cats)
}

func (s *svc) adminCategories(w http.ResponseWriter, r *http.Request) error {
	cats, err := s.categories(r.Context(), false)
	if err != nil {
		return err
	}
	return httpx.OK(w, cats)
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

func (s *svc) createCategory(w http.ResponseWriter, r *http.Request) error {
	var c Category
	if err := httpx.Decode(r, &c); err != nil {
		return err
	}
	if strings.TrimSpace(c.Name) == "" {
		return httpx.Validation(map[string]string{"name": "Name is required"})
	}
	if c.Slug == "" {
		c.Slug = slugify(c.Name)
	}
	if c.Color == "" {
		c.Color = "#E8F5E9"
	}
	err := s.DB.QueryRow(r.Context(), `INSERT INTO categories(name, slug, icon_url, color, sort_order, is_active) VALUES ($1,$2,$3,$4,$5,true) RETURNING id, is_active`,
		c.Name, c.Slug, c.IconURL, c.Color, c.SortOrder).Scan(&c.ID, &c.IsActive)
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("A category with this slug already exists")
	}
	if err != nil {
		return err
	}
	s.Redis.Del(r.Context(), categoriesCacheKey) // new category visible instantly
	return httpx.Created(w, c)
}

func (s *svc) updateCategory(w http.ResponseWriter, r *http.Request) error {
	var c Category
	if err := httpx.Decode(r, &c); err != nil {
		return err
	}
	if c.Slug == "" {
		c.Slug = slugify(c.Name)
	}
	err := s.DB.QueryRow(r.Context(), `UPDATE categories SET name=$2, slug=$3, icon_url=$4, color=COALESCE(NULLIF($5,''),color), sort_order=$6, is_active=$7, updated_at=now()
		WHERE id=$1 RETURNING id, color`, r.PathValue("id"), c.Name, c.Slug, c.IconURL, c.Color, c.SortOrder, c.IsActive).Scan(&c.ID, &c.Color)
	if database.IsNotFound(err) {
		return httpx.NotFound("Category not found")
	}
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("A category with this slug already exists")
	}
	if err != nil {
		return err
	}
	s.Redis.Del(r.Context(), categoriesCacheKey)
	return httpx.OK(w, c)
}

func (s *svc) deleteCategory(w http.ResponseWriter, r *http.Request) error {
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM categories WHERE id=$1`, r.PathValue("id"))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Category not found")
	}
	s.Redis.Del(r.Context(), categoriesCacheKey)
	return httpx.NoContent(w)
}
