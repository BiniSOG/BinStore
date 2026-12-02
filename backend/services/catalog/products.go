package main

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/jackc/pgx/v5"
)

type Product struct {
	ID                string    `json:"id"`
	StoreID           string    `json:"store_id"`
	CategoryID        *string   `json:"category_id"`
	CategoryName      string    `json:"category_name"`
	SKU               string    `json:"sku"`
	Name              string    `json:"name"`
	Description       string    `json:"description"`
	Price             float64   `json:"price"`
	MRP               float64   `json:"mrp"`
	Unit              string    `json:"unit"`
	ImageURL          string    `json:"image_url"`
	Stock             int       `json:"stock"`
	LowStockThreshold int       `json:"low_stock_threshold"`
	ShelfLocation     string    `json:"shelf_location"`
	IsActive          bool      `json:"is_active"`
	InStock           bool      `json:"in_stock"`
	LowStock          bool      `json:"low_stock"`
	SoldCount         int       `json:"sold_count"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

const productCols = `p.id, p.store_id, p.category_id, COALESCE(c.name,''), p.sku, p.name, p.description, p.price::float8, p.mrp::float8,
	p.unit, p.image_url, p.stock, p.low_stock_threshold, p.shelf_location, p.is_active, p.sold_count, p.created_at, p.updated_at`

const productFrom = ` FROM products p LEFT JOIN categories c ON c.id = p.category_id JOIN stores s ON s.id = p.store_id `

func scanProduct(row pgx.Row) (Product, error) {
	var p Product
	err := row.Scan(&p.ID, &p.StoreID, &p.CategoryID, &p.CategoryName, &p.SKU, &p.Name, &p.Description, &p.Price, &p.MRP,
		&p.Unit, &p.ImageURL, &p.Stock, &p.LowStockThreshold, &p.ShelfLocation, &p.IsActive, &p.SoldCount, &p.CreatedAt, &p.UpdatedAt)
	p.InStock = p.Stock > 0                    // stock = 0 → automatically "Out of Stock"
	p.LowStock = p.Stock < p.LowStockThreshold // highlighted for merchants
	return p, err
}

func collect(rows pgx.Rows) ([]Product, error) {
	defer rows.Close()
	out := []Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// query builder for dynamic filters.
type qb struct {
	where []string
	args  []any
}

func (q *qb) add(cond string, args ...any) {
	for _, a := range args {
		q.args = append(q.args, a)
		cond = strings.Replace(cond, "?", "$"+strconv.Itoa(len(q.args)), 1)
	}
	q.where = append(q.where, cond)
}

func (q *qb) arg(a any) string { q.args = append(q.args, a); return "$" + strconv.Itoa(len(q.args)) }

func (q *qb) sql() string {
	if len(q.where) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(q.where, " AND ")
}

// listProducts is the customer facing product listing with search and filters.
func (s *svc) listProducts(w http.ResponseWriter, r *http.Request) error {
	qv := r.URL.Query()
	p := httpx.Paginate(r, 30)
	q := &qb{}
	q.add("p.deleted_at IS NULL AND p.is_active AND s.status='approved'")
	if v := qv.Get("store_id"); v != "" {
		q.add("p.store_id = ?", v)
	} else if lat, ok := httpx.QueryFloat(r, "lat"); ok {
		lng, _ := httpx.QueryFloat(r, "lng")
		stores, err := s.nearby(r.Context(), lat, lng)
		if err != nil {
			return err
		}
		ids := []string{}
		for _, st := range stores {
			if !httpx.QueryBool(r, "fast_delivery") || st.ETAMinutes <= s.fastETAMin {
				ids = append(ids, st.ID)
			}
		}
		q.add("p.store_id = ANY(?)", ids)
	}
	if v := qv.Get("category_id"); v != "" {
		q.add("p.category_id = ?", v)
	}
	if v := qv.Get("category"); v != "" {
		q.add("c.slug = ?", v)
	}
	if v, ok := httpx.QueryFloat(r, "min_price"); ok {
		q.add("p.price >= ?", v)
	}
	if v, ok := httpx.QueryFloat(r, "max_price"); ok {
		q.add("p.price <= ?", v)
	}
	if httpx.QueryBool(r, "in_stock") {
		q.add("p.stock > 0")
	}
	order := "(p.stock > 0) DESC, p.sold_count DESC, p.name"
	if term := strings.TrimSpace(qv.Get("q")); term != "" {
		ph := q.arg(term)
		q.where = append(q.where, "(p.name ILIKE '%'||"+ph+"||'%' OR p.name % "+ph+" OR p.description ILIKE '%'||"+ph+"||'%' OR c.name ILIKE '%'||"+ph+"||'%')")
		// Direct name matches first, then fuzzy matches; category-only matches last.
		order = "(p.name ILIKE '%'||" + ph + "||'%') DESC, similarity(p.name, " + ph + ") DESC, (p.stock > 0) DESC, p.sold_count DESC"
	}
	switch qv.Get("sort") {
	case "price_asc":
		order = "p.price ASC"
	case "price_desc":
		order = "p.price DESC"
	case "popular":
		order = "p.sold_count DESC"
	case "name":
		order = "p.name ASC"
	}
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*)`+productFrom+q.sql(), q.args...).Scan(&total); err != nil {
		return err
	}
	lim, off := q.arg(p.Limit), q.arg(p.Offset)
	rows, err := s.DB.Query(r.Context(), `SELECT `+productCols+productFrom+q.sql()+` ORDER BY `+order+` LIMIT `+lim+` OFFSET `+off, q.args...)
	if err != nil {
		return err
	}
	items, err := collect(rows)
	if err != nil {
		return err
	}
	return httpx.OK(w, httpx.Paged[Product]{Items: items, Page: p.Page, Limit: p.Limit, Total: total})
}

// suggest powers search-bar autocomplete.
func (s *svc) suggest(w http.ResponseWriter, r *http.Request) error {
	term := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(term) < 1 {
		return httpx.OK(w, []string{})
	}
	storeID := r.URL.Query().Get("store_id")
	rows, err := s.DB.Query(r.Context(), `SELECT name FROM (
		  SELECT DISTINCT ON (lower(p.name)) p.name, similarity(p.name,$1) AS sim, (p.name ILIKE $1||'%') AS prefix
		  FROM products p JOIN stores s ON s.id=p.store_id
		  WHERE p.deleted_at IS NULL AND p.is_active AND s.status='approved' AND ($2='' OR p.store_id::text=$2)
		    AND (p.name ILIKE '%'||$1||'%' OR p.name % $1)
		  ORDER BY lower(p.name)) x
		ORDER BY prefix DESC, sim DESC LIMIT 8`, term, storeID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return err
		}
		out = append(out, n)
	}
	return httpx.OK(w, out)
}

func (s *svc) getProduct(w http.ResponseWriter, r *http.Request) error {
	p, err := scanProduct(s.DB.QueryRow(r.Context(), `SELECT `+productCols+productFrom+` WHERE p.id=$1 AND p.deleted_at IS NULL AND s.status='approved'`, r.PathValue("id")))
	if database.IsNotFound(err) {
		return httpx.NotFound("Product not found")
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, p)
}

// --- merchant ---

type storeRef struct{ ID, Status, OwnerID string }

func (s *svc) myStore(r *http.Request) (storeRef, error) {
	var st storeRef
	err := s.DB.QueryRow(r.Context(), `SELECT id, status, owner_user_id FROM stores WHERE owner_user_id=$1`, auth.MustUser(r).UserID).Scan(&st.ID, &st.Status, &st.OwnerID)
	if database.IsNotFound(err) {
		return st, httpx.Forbidden("Register your store first")
	}
	if err != nil {
		return st, err
	}
	if st.Status != "approved" {
		return st, httpx.Forbidden("Your store is not approved yet (status: " + st.Status + ")")
	}
	return st, nil
}

func (s *svc) merchantProducts(w http.ResponseWriter, r *http.Request) error {
	st, err := s.myStore(r)
	if err != nil {
		return err
	}
	p := httpx.Paginate(r, 50)
	q := &qb{}
	q.add("p.deleted_at IS NULL AND p.store_id = ?", st.ID)
	if term := strings.TrimSpace(r.URL.Query().Get("q")); term != "" {
		q.add("(p.name ILIKE '%'||?||'%' OR p.sku ILIKE '%'||?||'%')", term, term)
	}
	if v := r.URL.Query().Get("category_id"); v != "" {
		q.add("p.category_id = ?", v)
	}
	switch r.URL.Query().Get("stock") {
	case "low":
		q.add("p.stock < p.low_stock_threshold AND p.stock > 0")
	case "out":
		q.add("p.stock = 0")
	}
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*)`+productFrom+q.sql(), q.args...).Scan(&total); err != nil {
		return err
	}
	lim, off := q.arg(p.Limit), q.arg(p.Offset)
	rows, err := s.DB.Query(r.Context(), `SELECT `+productCols+productFrom+q.sql()+` ORDER BY (p.stock < p.low_stock_threshold) DESC, p.name LIMIT `+lim+` OFFSET `+off, q.args...)
	if err != nil {
		return err
	}
	items, err := collect(rows)
	if err != nil {
		return err
	}
	return httpx.OK(w, httpx.Paged[Product]{Items: items, Page: p.Page, Limit: p.Limit, Total: total})
}

type productInput struct {
	CategoryID        *string `json:"category_id"`
	SKU               string  `json:"sku"`
	Name              string  `json:"name"`
	Description       string  `json:"description"`
	Price             float64 `json:"price"`
	MRP               float64 `json:"mrp"`
	Unit              string  `json:"unit"`
	ImageURL          string  `json:"image_url"`
	Stock             int     `json:"stock"`
	LowStockThreshold *int    `json:"low_stock_threshold"`
	ShelfLocation     string  `json:"shelf_location"`
	IsActive          *bool   `json:"is_active"`
}

func (in *productInput) validate() error {
	f := map[string]string{}
	in.Name = strings.TrimSpace(in.Name)
	in.SKU = strings.TrimSpace(in.SKU)
	if in.Name == "" {
		f["name"] = "Name is required"
	}
	if in.SKU == "" {
		f["sku"] = "SKU is required"
	}
	if in.Price <= 0 {
		f["price"] = "Price must be greater than 0"
	}
	if in.Stock < 0 {
		f["stock"] = "Stock cannot be negative"
	}
	if in.MRP != 0 && in.MRP < in.Price {
		f["mrp"] = "MRP cannot be lower than price"
	}
	if in.CategoryID != nil && *in.CategoryID == "" {
		in.CategoryID = nil
	}
	if in.LowStockThreshold == nil {
		d := 5
		in.LowStockThreshold = &d
	}
	if in.IsActive == nil {
		t := true
		in.IsActive = &t
	}
	if len(f) > 0 {
		return httpx.Validation(f)
	}
	return nil
}

func (s *svc) productByID(ctx context.Context, id string) (Product, error) {
	return scanProduct(s.DB.QueryRow(ctx, `SELECT `+productCols+productFrom+` WHERE p.id=$1`, id))
}

func (s *svc) createProduct(w http.ResponseWriter, r *http.Request) error {
	st, err := s.myStore(r)
	if err != nil {
		return err
	}
	var in productInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	var id string
	err = s.DB.QueryRow(r.Context(), `INSERT INTO products(store_id, category_id, sku, name, description, price, mrp, unit, image_url, stock, low_stock_threshold, shelf_location, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`,
		st.ID, in.CategoryID, in.SKU, in.Name, in.Description, in.Price, in.MRP, in.Unit, in.ImageURL, in.Stock, *in.LowStockThreshold, in.ShelfLocation, *in.IsActive).Scan(&id)
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("A product with this SKU already exists")
	}
	if err != nil {
		return err
	}
	p, err := s.productByID(r.Context(), id)
	if err != nil {
		return err
	}
	return httpx.Created(w, p)
}

func (s *svc) updateProduct(w http.ResponseWriter, r *http.Request) error {
	st, err := s.myStore(r)
	if err != nil {
		return err
	}
	var in productInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	var oldStock int
	err = database.InTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `SELECT stock FROM products WHERE id=$1 AND store_id=$2 AND deleted_at IS NULL FOR UPDATE`, r.PathValue("id"), st.ID).Scan(&oldStock); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `UPDATE products SET category_id=$3, sku=$4, name=$5, description=$6, price=$7, mrp=$8, unit=$9, image_url=$10,
			stock=$11, low_stock_threshold=$12, shelf_location=$13, is_active=$14, updated_at=now() WHERE id=$1 AND store_id=$2`,
			r.PathValue("id"), st.ID, in.CategoryID, in.SKU, in.Name, in.Description, in.Price, in.MRP, in.Unit, in.ImageURL,
			in.Stock, *in.LowStockThreshold, in.ShelfLocation, *in.IsActive)
		return err
	})
	if database.IsNotFound(err) {
		return httpx.NotFound("Product not found")
	}
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("A product with this SKU already exists")
	}
	if err != nil {
		return err
	}
	p, err := s.productByID(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	s.checkLowStock(r.Context(), st.OwnerID, p, oldStock)
	return httpx.OK(w, p)
}

func (s *svc) deleteProduct(w http.ResponseWriter, r *http.Request) error {
	st, err := s.myStore(r)
	if err != nil {
		return err
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE products SET deleted_at=now(), is_active=false WHERE id=$1 AND store_id=$2 AND deleted_at IS NULL`, r.PathValue("id"), st.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Product not found")
	}
	return httpx.NoContent(w)
}

func (s *svc) updateStock(w http.ResponseWriter, r *http.Request) error {
	st, err := s.myStore(r)
	if err != nil {
		return err
	}
	var req struct {
		Stock *int `json:"stock"`
		Delta *int `json:"delta"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if req.Stock == nil && req.Delta == nil {
		return httpx.Validation(map[string]string{"stock": "stock or delta is required"})
	}
	var oldStock int
	err = s.DB.QueryRow(r.Context(), `WITH old AS (SELECT stock FROM products WHERE id=$1 AND store_id=$2 AND deleted_at IS NULL FOR UPDATE)
		UPDATE products SET stock = GREATEST(0, COALESCE($3, stock + COALESCE($4,0))), updated_at=now()
		WHERE id=$1 AND store_id=$2 AND deleted_at IS NULL RETURNING (SELECT stock FROM old)`, r.PathValue("id"), st.ID, req.Stock, req.Delta).Scan(&oldStock)
	if database.IsNotFound(err) {
		return httpx.NotFound("Product not found")
	}
	if err != nil {
		return err
	}
	p, err := s.productByID(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	s.checkLowStock(r.Context(), st.OwnerID, p, oldStock)
	return httpx.OK(w, p)
}

// checkLowStock alerts the merchant when stock crosses below the threshold.
func (s *svc) checkLowStock(ctx context.Context, ownerID string, p Product, oldStock int) {
	if p.Stock < p.LowStockThreshold && oldStock >= p.LowStockThreshold {
		_ = s.Bus.Publish(ctx, events.SubjectLowStock, events.LowStock{StoreID: p.StoreID, OwnerUserID: ownerID, ProductID: p.ID, Name: p.Name, Stock: p.Stock})
		title := "Low stock: " + p.Name
		if p.Stock == 0 {
			title = "Out of stock: " + p.Name
		}
		s.Bus.Notify(ctx, events.Notification{UserIDs: []string{ownerID}, Type: "inventory.low_stock", Title: title,
			Body: fmt.Sprintf("Only %d left in stock. Restock soon.", p.Stock), Data: map[string]any{"product_id": p.ID}})
	}
}

func (s *svc) inventorySummary(w http.ResponseWriter, r *http.Request) error {
	st, err := s.myStore(r)
	if err != nil {
		return err
	}
	var total, low, out, inactive int
	err = s.DB.QueryRow(r.Context(), `SELECT count(*),
		count(*) FILTER (WHERE stock>0 AND stock<low_stock_threshold), count(*) FILTER (WHERE stock=0), count(*) FILTER (WHERE NOT is_active)
		FROM products WHERE store_id=$1 AND deleted_at IS NULL`, st.ID).Scan(&total, &low, &out, &inactive)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]int{"total": total, "low_stock": low, "out_of_stock": out, "inactive": inactive})
}

// --- CSV bulk upload ---

var csvHeader = []string{"sku", "name", "description", "category", "price", "mrp", "unit", "stock", "low_stock_threshold", "image_url", "shelf_location"}

func (s *svc) csvTemplate(w http.ResponseWriter, _ *http.Request) error {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="binstore-products-template.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write(csvHeader)
	_ = cw.Write([]string{"MILK-1L", "Fresh Milk 1L", "Pasteurized whole milk", "dairy-bread-eggs", "65", "70", "1 L", "40", "5", "", "A1-03"})
	cw.Flush()
	return nil
}

type bulkResult struct {
	Created int        `json:"created"`
	Updated int        `json:"updated"`
	Failed  int        `json:"failed"`
	Errors  []rowError `json:"errors"`
}

type rowError struct {
	Row     int    `json:"row"`
	SKU     string `json:"sku"`
	Message string `json:"message"`
}

func (s *svc) bulkUpload(w http.ResponseWriter, r *http.Request) error {
	st, err := s.myStore(r)
	if err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	var src io.Reader = r.Body
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		f, _, err := r.FormFile("file")
		if err != nil {
			return httpx.BadRequest("Upload a CSV file in the 'file' field")
		}
		defer f.Close()
		src = f
	}
	cr := csv.NewReader(src)
	cr.TrimLeadingSpace = true
	cr.FieldsPerRecord = -1
	header, err := cr.Read()
	if err != nil {
		return httpx.BadRequest("CSV file is empty or invalid")
	}
	idx := map[string]int{}
	for i, h := range header {
		idx[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))] = i
	}
	for _, req := range []string{"sku", "name", "price", "stock"} {
		if _, ok := idx[req]; !ok {
			return httpx.BadRequest("CSV is missing required column: " + req)
		}
	}
	cats, err := s.categories(r.Context(), false)
	if err != nil {
		return err
	}
	catBy := map[string]string{}
	for _, c := range cats {
		catBy[strings.ToLower(c.Slug)] = c.ID
		catBy[strings.ToLower(c.Name)] = c.ID
	}
	get := func(rec []string, col string) string {
		if i, ok := idx[col]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	res := bulkResult{Errors: []rowError{}}
	rowNum := 1
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		rowNum++
		if err != nil {
			res.Failed++
			res.Errors = append(res.Errors, rowError{Row: rowNum, Message: err.Error()})
			continue
		}
		in := productInput{SKU: get(rec, "sku"), Name: get(rec, "name"), Description: get(rec, "description"),
			Unit: get(rec, "unit"), ImageURL: get(rec, "image_url"), ShelfLocation: get(rec, "shelf_location")}
		var perr error
		in.Price, perr = strconv.ParseFloat(get(rec, "price"), 64)
		if v := get(rec, "mrp"); v != "" {
			in.MRP, _ = strconv.ParseFloat(v, 64)
		}
		in.Stock, err = strconv.Atoi(get(rec, "stock"))
		if perr != nil || err != nil {
			res.Failed++
			res.Errors = append(res.Errors, rowError{Row: rowNum, SKU: in.SKU, Message: "price and stock must be numbers"})
			continue
		}
		if v := get(rec, "low_stock_threshold"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				in.LowStockThreshold = &n
			}
		}
		if c := strings.ToLower(get(rec, "category")); c != "" {
			id, ok := catBy[c]
			if !ok {
				res.Failed++
				res.Errors = append(res.Errors, rowError{Row: rowNum, SKU: in.SKU, Message: "unknown category: " + c})
				continue
			}
			in.CategoryID = &id
		}
		if err := in.validate(); err != nil {
			msg := err.Error()
			var ae *httpx.APIError
			if errors.As(err, &ae) {
				parts := []string{}
				for k, v := range ae.Details {
					parts = append(parts, fmt.Sprintf("%s: %v", k, v))
				}
				msg = strings.Join(parts, "; ")
			}
			res.Failed++
			res.Errors = append(res.Errors, rowError{Row: rowNum, SKU: in.SKU, Message: msg})
			continue
		}
		var inserted bool
		err = s.DB.QueryRow(r.Context(), `INSERT INTO products(store_id, category_id, sku, name, description, price, mrp, unit, image_url, stock, low_stock_threshold, shelf_location, is_active)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,true)
			ON CONFLICT (store_id, sku) WHERE deleted_at IS NULL DO UPDATE SET
			  category_id=COALESCE(EXCLUDED.category_id, products.category_id), name=EXCLUDED.name, description=EXCLUDED.description,
			  price=EXCLUDED.price, mrp=EXCLUDED.mrp, unit=EXCLUDED.unit, image_url=COALESCE(NULLIF(EXCLUDED.image_url,''), products.image_url),
			  stock=EXCLUDED.stock, low_stock_threshold=EXCLUDED.low_stock_threshold, shelf_location=EXCLUDED.shelf_location, updated_at=now()
			RETURNING (xmax = 0)`,
			st.ID, in.CategoryID, in.SKU, in.Name, in.Description, in.Price, in.MRP, in.Unit, in.ImageURL, in.Stock, *in.LowStockThreshold, in.ShelfLocation).Scan(&inserted)
		if err != nil {
			res.Failed++
			res.Errors = append(res.Errors, rowError{Row: rowNum, SKU: in.SKU, Message: "could not save row"})
			continue
		}
		if inserted {
			res.Created++
		} else {
			res.Updated++
		}
	}
	return httpx.OK(w, res)
}

// --- admin ---

func (s *svc) adminProducts(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 50)
	q := &qb{}
	q.add("p.deleted_at IS NULL")
	if v := r.URL.Query().Get("store_id"); v != "" {
		q.add("p.store_id = ?", v)
	}
	if term := strings.TrimSpace(r.URL.Query().Get("q")); term != "" {
		q.add("p.name ILIKE '%'||?||'%'", term)
	}
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*)`+productFrom+q.sql(), q.args...).Scan(&total); err != nil {
		return err
	}
	lim, off := q.arg(p.Limit), q.arg(p.Offset)
	rows, err := s.DB.Query(r.Context(), `SELECT `+productCols+productFrom+q.sql()+` ORDER BY p.created_at DESC LIMIT `+lim+` OFFSET `+off, q.args...)
	if err != nil {
		return err
	}
	items, err := collect(rows)
	if err != nil {
		return err
	}
	return httpx.OK(w, httpx.Paged[Product]{Items: items, Page: p.Page, Limit: p.Limit, Total: total})
}

// --- internal (order service) ---

type lookupProduct struct {
	Product
	StoreStatus string `json:"store_status"`
	StoreOpen   bool   `json:"store_open"`
}

func (s *svc) lookup(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+productCols+`, s.status, s.is_open`+productFrom+` WHERE p.id = ANY($1)`, req.IDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []lookupProduct{}
	for rows.Next() {
		var lp lookupProduct
		p := &lp.Product
		if err := rows.Scan(&p.ID, &p.StoreID, &p.CategoryID, &p.CategoryName, &p.SKU, &p.Name, &p.Description, &p.Price, &p.MRP,
			&p.Unit, &p.ImageURL, &p.Stock, &p.LowStockThreshold, &p.ShelfLocation, &p.IsActive, &p.SoldCount, &p.CreatedAt, &p.UpdatedAt,
			&lp.StoreStatus, &lp.StoreOpen); err != nil {
			return err
		}
		p.InStock = p.Stock > 0
		out = append(out, lp)
	}
	return httpx.OK(w, out)
}

type stockItem struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
}

// reserve atomically decrements stock for all items or none.
func (s *svc) reserve(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Items []stockItem `json:"items"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	type low struct {
		p     Product
		owner string
		old   int
	}
	var lows []low
	err := database.InTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		for _, it := range req.Items {
			if it.Quantity <= 0 {
				continue
			}
			var p Product
			var owner string
			err := tx.QueryRow(r.Context(), `UPDATE products p SET stock = stock - $2, sold_count = sold_count + $2, updated_at=now()
				FROM stores s WHERE p.id=$1 AND s.id=p.store_id AND p.stock >= $2 AND p.is_active AND p.deleted_at IS NULL
				RETURNING p.id, p.store_id, p.name, p.stock, p.low_stock_threshold, s.owner_user_id`, it.ProductID, it.Quantity).
				Scan(&p.ID, &p.StoreID, &p.Name, &p.Stock, &p.LowStockThreshold, &owner)
			if database.IsNotFound(err) {
				var name string
				_ = tx.QueryRow(r.Context(), `SELECT name FROM products WHERE id=$1`, it.ProductID).Scan(&name)
				e := httpx.Conflict(name + " is out of stock or has insufficient quantity")
				e.Code = "insufficient_stock"
				e.Details = map[string]any{"product_id": it.ProductID}
				return e
			}
			if err != nil {
				return err
			}
			lows = append(lows, low{p, owner, p.Stock + it.Quantity})
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, l := range lows {
		s.checkLowStock(r.Context(), l.owner, l.p, l.old)
	}
	return httpx.OK(w, map[string]bool{"reserved": true})
}

func (s *svc) release(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Items []stockItem `json:"items"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	for _, it := range req.Items {
		if _, err := s.DB.Exec(r.Context(), `UPDATE products SET stock = stock + $2, sold_count = GREATEST(0, sold_count - $2), updated_at=now() WHERE id=$1`,
			it.ProductID, it.Quantity); err != nil {
			return err
		}
	}
	return httpx.OK(w, map[string]bool{"released": true})
}
