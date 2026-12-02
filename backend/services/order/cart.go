package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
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

// catalogProduct mirrors the catalog service's internal lookup response.
type catalogProduct struct {
	ID          string  `json:"id"`
	StoreID     string  `json:"store_id"`
	SKU         string  `json:"sku"`
	Name        string  `json:"name"`
	Price       float64 `json:"price"`
	MRP         float64 `json:"mrp"`
	Unit        string  `json:"unit"`
	ImageURL    string  `json:"image_url"`
	Stock       int     `json:"stock"`
	IsActive    bool    `json:"is_active"`
	StoreStatus string  `json:"store_status"`
	StoreOpen   bool    `json:"store_open"`
}

func (s *svc) lookupProducts(ctx context.Context, ids []string) (map[string]catalogProduct, error) {
	var list []catalogProduct
	if err := s.catalog.Do(ctx, http.MethodPost, "/internal/products/lookup", map[string]any{"ids": ids}, &list); err != nil {
		return nil, err
	}
	out := make(map[string]catalogProduct, len(list))
	for _, p := range list {
		out[p.ID] = p
	}
	return out, nil
}

type CartItem struct {
	ProductID string  `json:"product_id"`
	SKU       string  `json:"sku"`
	Name      string  `json:"name"`
	Unit      string  `json:"unit"`
	ImageURL  string  `json:"image_url"`
	Price     float64 `json:"price"`
	MRP       float64 `json:"mrp"`
	Quantity  int     `json:"quantity"`
	Stock     int     `json:"stock"`
	LineTotal float64 `json:"line_total"`
	Available bool    `json:"available"`
}

type CartStore struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Lat         float64 `json:"lat"`
	Lng         float64 `json:"lng"`
	PrepMinutes int     `json:"prep_minutes"`
	IsOpen      bool    `json:"is_open"`
}

type Cart struct {
	Store                 *CartStore `json:"store"`
	Items                 []CartItem `json:"items"`
	ItemCount             int        `json:"item_count"`
	Subtotal              float64    `json:"subtotal"`
	Savings               float64    `json:"savings"`
	DeliveryFee           float64    `json:"delivery_fee"`
	FreeDeliveryThreshold float64    `json:"free_delivery_threshold"`
	Total                 float64    `json:"total"`
	HasUnavailable        bool       `json:"has_unavailable"`
}

func (s *svc) loadCart(ctx context.Context, userID string) (Cart, error) {
	cart := Cart{Items: []CartItem{}, FreeDeliveryThreshold: s.freeDeliveryOver}
	rows, err := s.DB.Query(ctx, `SELECT product_id, store_id, quantity FROM cart_items WHERE user_id=$1 ORDER BY added_at`, userID)
	if err != nil {
		return cart, err
	}
	type raw struct {
		pid, sid string
		qty      int
	}
	var raws []raw
	for rows.Next() {
		var r raw
		if err := rows.Scan(&r.pid, &r.sid, &r.qty); err != nil {
			rows.Close()
			return cart, err
		}
		raws = append(raws, r)
	}
	rows.Close()
	if len(raws) == 0 {
		return cart, nil
	}
	ids := make([]string, len(raws))
	for i, r := range raws {
		ids[i] = r.pid
	}
	products, err := s.lookupProducts(ctx, ids)
	if err != nil {
		return cart, err
	}
	var st CartStore
	if err := s.DB.QueryRow(ctx, `SELECT id, name, lat, lng, prep_minutes, is_open AND status='approved' FROM stores WHERE id=$1`, raws[0].sid).
		Scan(&st.ID, &st.Name, &st.Lat, &st.Lng, &st.PrepMinutes, &st.IsOpen); err == nil {
		cart.Store = &st
	}
	for _, r := range raws {
		p, ok := products[r.pid]
		item := CartItem{ProductID: r.pid, Quantity: r.qty}
		if ok {
			item.SKU, item.Name, item.Unit, item.ImageURL, item.Price, item.MRP, item.Stock = p.SKU, p.Name, p.Unit, p.ImageURL, p.Price, p.MRP, p.Stock
			item.Available = p.IsActive && p.StoreStatus == "approved" && p.Stock >= r.qty
		}
		if item.Available {
			item.LineTotal = httpx.Round2(item.Price * float64(r.qty))
			cart.Subtotal += item.LineTotal
			cart.ItemCount += r.qty
			if item.MRP > item.Price {
				cart.Savings += (item.MRP - item.Price) * float64(r.qty)
			}
		} else {
			cart.HasUnavailable = true
		}
		cart.Items = append(cart.Items, item)
	}
	cart.Subtotal = httpx.Round2(cart.Subtotal)
	cart.Savings = httpx.Round2(cart.Savings)
	cart.DeliveryFee = s.feeFor(cart.Subtotal)
	cart.Total = httpx.Round2(cart.Subtotal + cart.DeliveryFee)
	return cart, nil
}

func (s *svc) feeFor(subtotal float64) float64 {
	if subtotal == 0 || subtotal >= s.freeDeliveryOver {
		return 0
	}
	return s.deliveryFee
}

func (s *svc) getCart(w http.ResponseWriter, r *http.Request) error {
	cart, err := s.loadCart(r.Context(), auth.MustUser(r).UserID)
	if err != nil {
		return err
	}
	return httpx.OK(w, cart)
}

func (s *svc) setCartItem(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ProductID   string `json:"product_id"`
		Quantity    int    `json:"quantity"`
		ReplaceCart bool   `json:"replace_cart"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	uid := auth.MustUser(r).UserID
	if req.Quantity <= 0 {
		_, err := s.DB.Exec(r.Context(), `DELETE FROM cart_items WHERE user_id=$1 AND product_id=$2`, uid, req.ProductID)
		if err != nil {
			return err
		}
		return s.getCart(w, r)
	}
	if req.Quantity > 50 {
		return httpx.Validation(map[string]string{"quantity": "Maximum 50 per item"})
	}
	products, err := s.lookupProducts(r.Context(), []string{req.ProductID})
	if err != nil {
		return err
	}
	p, ok := products[req.ProductID]
	if !ok || !p.IsActive || p.StoreStatus != "approved" {
		return httpx.NotFound("Product is not available")
	}
	if p.Stock == 0 {
		return httpx.Unprocessable("out_of_stock", p.Name+" is out of stock")
	}
	if req.Quantity > p.Stock {
		return httpx.Unprocessable("insufficient_stock", fmt.Sprintf("Only %d left in stock", p.Stock))
	}
	var otherStore string
	_ = s.DB.QueryRow(r.Context(), `SELECT store_id FROM cart_items WHERE user_id=$1 AND store_id<>$2 LIMIT 1`, uid, p.StoreID).Scan(&otherStore)
	if otherStore != "" {
		if !req.ReplaceCart {
			e := httpx.Conflict("Your cart has items from another store. Replace them?")
			e.Code = "cart_store_conflict"
			return e
		}
		if _, err := s.DB.Exec(r.Context(), `DELETE FROM cart_items WHERE user_id=$1`, uid); err != nil {
			return err
		}
	}
	if _, err := s.DB.Exec(r.Context(), `INSERT INTO cart_items(user_id, product_id, store_id, quantity) VALUES ($1,$2,$3,$4)
		ON CONFLICT (user_id, product_id) DO UPDATE SET quantity=EXCLUDED.quantity`, uid, req.ProductID, p.StoreID, req.Quantity); err != nil {
		return err
	}
	return s.getCart(w, r)
}

func (s *svc) removeCartItem(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM cart_items WHERE user_id=$1 AND product_id=$2`, auth.MustUser(r).UserID, r.PathValue("product_id")); err != nil {
		return err
	}
	return s.getCart(w, r)
}

func (s *svc) clearCart(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM cart_items WHERE user_id=$1`, auth.MustUser(r).UserID); err != nil {
		return err
	}
	return s.getCart(w, r)
}

// --- coupons ---

type Coupon struct {
	ID             string     `json:"id"`
	Code           string     `json:"code"`
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	DiscountType   string     `json:"discount_type"`
	DiscountValue  float64    `json:"discount_value"`
	MaxDiscount    float64    `json:"max_discount"`
	MinOrder       float64    `json:"min_order"`
	StartsAt       time.Time  `json:"starts_at"`
	EndsAt         *time.Time `json:"ends_at"`
	UsageLimit     int        `json:"usage_limit"`
	PerUserLimit   int        `json:"per_user_limit"`
	UsedCount      int        `json:"used_count"`
	FirstOrderOnly bool       `json:"first_order_only"`
	IsPublic       bool       `json:"is_public"`
	IsActive       bool       `json:"is_active"`
	CreatedAt      time.Time  `json:"created_at"`
}

const couponCols = `id, code, title, description, discount_type, discount_value::float8, max_discount::float8, min_order::float8,
	starts_at, ends_at, usage_limit, per_user_limit, used_count, first_order_only, is_public, is_active, created_at`

func scanCoupon(row pgx.Row) (Coupon, error) {
	var c Coupon
	err := row.Scan(&c.ID, &c.Code, &c.Title, &c.Description, &c.DiscountType, &c.DiscountValue, &c.MaxDiscount, &c.MinOrder,
		&c.StartsAt, &c.EndsAt, &c.UsageLimit, &c.PerUserLimit, &c.UsedCount, &c.FirstOrderOnly, &c.IsPublic, &c.IsActive, &c.CreatedAt)
	return c, err
}

type couponResult struct {
	Coupon       Coupon  `json:"coupon"`
	Discount     float64 `json:"discount"`
	FreeDelivery bool    `json:"free_delivery"`
}

// applyCoupon validates a code for a user and subtotal and computes the discount.
func (s *svc) applyCoupon(ctx context.Context, q querier, code, userID string, subtotal float64) (couponResult, error) {
	invalid := func(msg string) error { return httpx.Unprocessable("invalid_coupon", msg) }
	c, err := scanCoupon(q.QueryRow(ctx, `SELECT `+couponCols+` FROM coupons WHERE upper(code)=upper($1)`, strings.TrimSpace(code)))
	if database.IsNotFound(err) {
		return couponResult{}, invalid("Invalid promo code")
	}
	if err != nil {
		return couponResult{}, err
	}
	now := time.Now()
	if !c.IsActive || now.Before(c.StartsAt) || (c.EndsAt != nil && now.After(*c.EndsAt)) {
		return couponResult{}, invalid("This promo code has expired")
	}
	if c.UsageLimit > 0 && c.UsedCount >= c.UsageLimit {
		return couponResult{}, invalid("This promo code has reached its usage limit")
	}
	if subtotal < c.MinOrder {
		return couponResult{}, invalid(fmt.Sprintf("Add items worth %.2f ETB more to use this code", c.MinOrder-subtotal))
	}
	if c.PerUserLimit > 0 {
		var used int
		_ = q.QueryRow(ctx, `SELECT count(*) FROM coupon_redemptions WHERE coupon_id=$1 AND user_id=$2`, c.ID, userID).Scan(&used)
		if used >= c.PerUserLimit {
			return couponResult{}, invalid("You have already used this promo code")
		}
	}
	if c.FirstOrderOnly {
		var n int
		_ = q.QueryRow(ctx, `SELECT count(*) FROM orders WHERE customer_id=$1 AND status NOT IN ('pending_payment','cancelled','rejected')`, userID).Scan(&n)
		if n > 0 {
			return couponResult{}, invalid("This promo code is valid on your first order only")
		}
	}
	res := couponResult{Coupon: c}
	switch c.DiscountType {
	case "percent":
		res.Discount = subtotal * c.DiscountValue / 100
		if c.MaxDiscount > 0 && res.Discount > c.MaxDiscount {
			res.Discount = c.MaxDiscount
		}
	case "flat":
		res.Discount = c.DiscountValue
	case "free_delivery":
		res.FreeDelivery = true
	}
	if res.Discount > subtotal {
		res.Discount = subtotal
	}
	res.Discount = httpx.Round2(res.Discount)
	return res, nil
}

func (s *svc) validateCoupon(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Code string `json:"code"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	uid := auth.MustUser(r).UserID
	cart, err := s.loadCart(r.Context(), uid)
	if err != nil {
		return err
	}
	res, err := s.applyCoupon(r.Context(), s.DB, req.Code, uid, cart.Subtotal)
	if err != nil {
		return err
	}
	fee := cart.DeliveryFee
	if res.FreeDelivery {
		fee = 0
	}
	return httpx.OK(w, map[string]any{
		"code": res.Coupon.Code, "title": res.Coupon.Title, "discount": res.Discount, "free_delivery": res.FreeDelivery,
		"subtotal": cart.Subtotal, "delivery_fee": fee, "total": httpx.Round2(cart.Subtotal - res.Discount + fee),
	})
}

func (s *svc) publicCoupons(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.DB.Query(r.Context(), `SELECT `+couponCols+` FROM coupons WHERE is_active AND is_public AND starts_at <= now()
		AND (ends_at IS NULL OR ends_at > now()) AND (usage_limit = 0 OR used_count < usage_limit) ORDER BY created_at DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Coupon{}
	for rows.Next() {
		c, err := scanCoupon(rows)
		if err != nil {
			return err
		}
		out = append(out, c)
	}
	return httpx.OK(w, out)
}

// --- checkout ---

type checkoutAddress struct {
	Label        string  `json:"label"`
	Line1        string  `json:"line1"`
	Line2        string  `json:"line2"`
	Subcity      string  `json:"subcity"`
	City         string  `json:"city"`
	Lat          float64 `json:"lat"`
	Lng          float64 `json:"lng"`
	ContactName  string  `json:"contact_name"`
	ContactPhone string  `json:"contact_phone"`
}

type checkoutReq struct {
	Address       checkoutAddress `json:"address"`
	PaymentMethod string          `json:"payment_method"`
	CouponCode    string          `json:"coupon_code"`
	Tip           float64         `json:"tip"`
	Notes         string          `json:"notes"`
	ReturnURL     string          `json:"return_url"`
}

var paymentMethods = map[string]bool{"telebirr": true, "chapa": true, "arifpay": true}

type paymentIntent struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	CheckoutURL string `json:"checkout_url"`
	Method      string `json:"method"`
}

func otp4() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(10000))
	return fmt.Sprintf("%04d", n.Int64())
}

func (s *svc) checkout(w http.ResponseWriter, r *http.Request) error {
	var req checkoutReq
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	f := map[string]string{}
	if !paymentMethods[req.PaymentMethod] {
		f["payment_method"] = "Choose TeleBirr, Chapa or ArifPay"
	}
	if strings.TrimSpace(req.Address.Line1) == "" || (req.Address.Lat == 0 && req.Address.Lng == 0) {
		f["address"] = "A delivery address is required"
	}
	if req.Tip < 0 || req.Tip > 1000 {
		f["tip"] = "Tip must be between 0 and 1000"
	}
	if len(f) > 0 {
		return httpx.Validation(f)
	}
	user := auth.MustUser(r)
	ctx := r.Context()
	cart, err := s.loadCart(ctx, user.UserID)
	if err != nil {
		return err
	}
	if len(cart.Items) == 0 || cart.Store == nil {
		return httpx.Unprocessable("empty_cart", "Your cart is empty")
	}
	if cart.HasUnavailable {
		return httpx.Unprocessable("cart_unavailable", "Some items in your cart are no longer available. Please review your cart.")
	}
	if !cart.Store.IsOpen {
		return httpx.Unprocessable("store_closed", cart.Store.Name+" is not accepting orders right now")
	}
	km := geo.DistanceKm(cart.Store.Lat, cart.Store.Lng, req.Address.Lat, req.Address.Lng)
	if km > s.radiusKm {
		return httpx.Unprocessable("out_of_area", "This address is outside the store's delivery area")
	}
	eta := geo.ETAMinutes(cart.Store.PrepMinutes, km)

	discount, fee := 0.0, cart.DeliveryFee
	var coupon *Coupon
	if strings.TrimSpace(req.CouponCode) != "" {
		res, err := s.applyCoupon(ctx, s.DB, req.CouponCode, user.UserID, cart.Subtotal)
		if err != nil {
			return err
		}
		discount, coupon = res.Discount, &res.Coupon
		if res.FreeDelivery {
			fee = 0
		}
	}
	tip := httpx.Round2(req.Tip)
	total := httpx.Round2(cart.Subtotal - discount + fee + tip)

	// Contact details for the rider.
	name, phone := req.Address.ContactName, req.Address.ContactPhone
	if name == "" || phone == "" {
		var u struct{ Name, Phone string }
		if err := s.users.Do(ctx, http.MethodGet, "/internal/users/"+user.UserID, nil, &u); err == nil {
			if name == "" {
				name = u.Name
			}
			if phone == "" {
				phone = u.Phone
			}
		}
	}

	// Reserve stock first; release it if anything below fails.
	stock := make([]map[string]any, 0, len(cart.Items))
	for _, it := range cart.Items {
		stock = append(stock, map[string]any{"product_id": it.ProductID, "quantity": it.Quantity})
	}
	if err := s.catalog.Do(ctx, http.MethodPost, "/internal/inventory/reserve", map[string]any{"items": stock}, nil); err != nil {
		return err
	}
	addr, _ := json.Marshal(req.Address)
	var orderID string
	err = database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		var seq int64
		if err := tx.QueryRow(ctx, `SELECT nextval('order_number_seq')`).Scan(&seq); err != nil {
			return err
		}
		number := fmt.Sprintf("BS%d", seq)
		couponID, couponCode := (*string)(nil), ""
		if coupon != nil {
			couponID, couponCode = &coupon.ID, coupon.Code
		}
		if err := tx.QueryRow(ctx, `INSERT INTO orders(number, customer_id, customer_name, customer_phone, store_id, status, subtotal, discount,
			delivery_fee, tip, total, coupon_id, coupon_code, payment_method, drop_address, drop_lat, drop_lng, subcity, notes, delivery_otp,
			eta_minutes, promise_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22) RETURNING id`,
			number, user.UserID, name, phone, cart.Store.ID, events.OrderPendingPayment, cart.Subtotal, discount, fee, tip, total,
			couponID, couponCode, req.PaymentMethod, addr, req.Address.Lat, req.Address.Lng, req.Address.Subcity, req.Notes, otp4(),
			eta, time.Now().Add(time.Duration(eta)*time.Minute)).Scan(&orderID); err != nil {
			return err
		}
		for _, it := range cart.Items {
			if _, err := tx.Exec(ctx, `INSERT INTO order_items(order_id, product_id, sku, name, unit, image_url, unit_price, quantity, line_total)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, orderID, it.ProductID, it.SKU, it.Name, it.Unit, it.ImageURL, it.Price, it.Quantity, it.LineTotal); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO order_events(order_id, status, note, actor) VALUES ($1,$2,'Order created','customer')`, orderID, events.OrderPendingPayment); err != nil {
			return err
		}
		if coupon != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO coupon_redemptions(coupon_id, user_id, order_id) VALUES ($1,$2,$3)`, coupon.ID, user.UserID, orderID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE coupons SET used_count=used_count+1 WHERE id=$1`, coupon.ID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `DELETE FROM cart_items WHERE user_id=$1`, user.UserID)
		return err
	})
	if err != nil {
		_ = s.catalog.Do(context.Background(), http.MethodPost, "/internal/inventory/release", map[string]any{"items": stock}, nil)
		return err
	}
	o, err := s.getOrder(ctx, s.DB, orderID)
	if err != nil {
		return err
	}
	_ = s.Bus.Publish(ctx, events.SubjectOrderStatusChanged, o.snapshot(""))
	pay, payErr := s.createPayment(ctx, o, req.PaymentMethod, req.ReturnURL)
	resp := map[string]any{"order": o, "payment": pay}
	if payErr != nil {
		resp["payment_error"] = "Could not start payment. Please retry."
	}
	return httpx.Created(w, resp)
}

func (s *svc) createPayment(ctx context.Context, o Order, method, returnURL string) (*paymentIntent, error) {
	var pi paymentIntent
	err := s.payment.Do(ctx, http.MethodPost, "/internal/payments", map[string]any{
		"order_id": o.ID, "order_number": o.Number, "customer_id": o.CustomerID, "merchant_id": o.StoreID,
		"amount": o.Total, "method": method, "return_url": returnURL, "customer_phone": o.CustomerPhone, "customer_name": o.CustomerName,
	}, &pi)
	if err != nil {
		return nil, err
	}
	_, _ = s.DB.Exec(ctx, `UPDATE orders SET payment_id=$2, payment_method=$3, payment_status='pending' WHERE id=$1`, o.ID, pi.ID, method)
	return &pi, nil
}

func (s *svc) retryPayment(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		PaymentMethod string `json:"payment_method"`
		ReturnURL     string `json:"return_url"`
	}
	_ = httpx.Decode(r, &req)
	o, err := s.ownOrder(r)
	if err != nil {
		return err
	}
	if o.Status != events.OrderPendingPayment {
		return httpx.Conflict("This order does not need payment")
	}
	if req.PaymentMethod == "" {
		req.PaymentMethod = o.PaymentMethod
	}
	if !paymentMethods[req.PaymentMethod] {
		return httpx.Validation(map[string]string{"payment_method": "Choose TeleBirr, Chapa or ArifPay"})
	}
	pi, err := s.createPayment(r.Context(), o, req.PaymentMethod, req.ReturnURL)
	if err != nil {
		return httpx.Err(http.StatusBadGateway, "payment_unavailable", "Could not start payment. Please try again.")
	}
	return httpx.OK(w, map[string]any{"payment": pi})
}
