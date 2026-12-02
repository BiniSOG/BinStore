package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/httpx"
)

func (s *svc) adminOrders(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 25)
	qv := r.URL.Query()
	conds := []string{"TRUE"}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args))))
	}
	switch st := qv.Get("status"); st {
	case "":
	case "active":
		add("o.status = ANY(?)", activeStatuses)
	default:
		add("o.status = ?", st)
	}
	if httpx.QueryBool(r, "delayed") {
		conds = append(conds, "o.is_delayed AND o.status IN ('placed','confirmed','packed','driver_assigned','on_the_way')")
	}
	if v := qv.Get("store_id"); v != "" {
		add("o.store_id = ?", v)
	}
	if v := qv.Get("subcity"); v != "" {
		add("o.subcity = ?", v)
	}
	if v := strings.TrimSpace(qv.Get("q")); v != "" {
		add("(o.number ILIKE '%'||?||'%' OR o.customer_phone ILIKE '%'||?||'%')", v)
	}
	if v := qv.Get("from"); v != "" {
		add("o.created_at >= ?", httpx.QueryDate(r, "from", time.Time{}))
	}
	if v := qv.Get("to"); v != "" {
		add("o.created_at < ?", httpx.QueryDate(r, "to", time.Now()).Add(24*time.Hour))
	}
	res, err := s.listOrders(r.Context(), " WHERE "+strings.Join(conds, " AND "), "o.is_delayed DESC, o.created_at DESC", args, p)
	if err != nil {
		return err
	}
	return httpx.OK(w, res)
}

func (s *svc) adminOrderStats(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.DB.Query(r.Context(), `SELECT status, count(*) FROM orders WHERE created_at > now() - interval '24 hours' GROUP BY status`)
	if err != nil {
		return err
	}
	byStatus := map[string]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			rows.Close()
			return err
		}
		byStatus[st] = n
	}
	rows.Close()
	var delayed, active int
	_ = s.DB.QueryRow(r.Context(), `SELECT count(*) FILTER (WHERE is_delayed), count(*) FROM orders WHERE status = ANY($1)`, activeStatuses).Scan(&delayed, &active)
	return httpx.OK(w, map[string]any{"last_24h_by_status": byStatus, "active": active, "delayed": delayed})
}

func (s *svc) adminOrder(w http.ResponseWriter, r *http.Request) error {
	o, err := s.getOrder(r.Context(), s.DB, r.PathValue("id"))
	if err != nil {
		return err
	}
	return httpx.OK(w, o)
}

func (s *svc) adminCancel(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Reason string `json:"reason"`
	}
	_ = httpx.Decode(r, &req)
	if strings.TrimSpace(req.Reason) == "" {
		return httpx.Validation(map[string]string{"reason": "A reason is required"})
	}
	o, err := s.transition(r.Context(), r.PathValue("id"),
		[]string{events.OrderPendingPayment, events.OrderPlaced, events.OrderConfirmed, events.OrderPacked, events.OrderDriverAssigned, events.OrderOnTheWay},
		events.OrderCancelled, "admin", req.Reason)
	if err != nil {
		return err
	}
	return httpx.OK(w, o)
}

// --- coupons (campaign management) ---

func (s *svc) adminCoupons(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.DB.Query(r.Context(), `SELECT `+couponCols+` FROM coupons ORDER BY created_at DESC`)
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

func (c *Coupon) validate() error {
	f := map[string]string{}
	c.Code = strings.ToUpper(strings.TrimSpace(c.Code))
	if len(c.Code) < 3 {
		f["code"] = "Code must be at least 3 characters"
	}
	switch c.DiscountType {
	case "percent":
		if c.DiscountValue <= 0 || c.DiscountValue > 100 {
			f["discount_value"] = "Percent must be between 1 and 100"
		}
	case "flat":
		if c.DiscountValue <= 0 {
			f["discount_value"] = "Amount must be positive"
		}
	case "free_delivery":
	default:
		f["discount_type"] = "must be percent, flat or free_delivery"
	}
	if c.StartsAt.IsZero() {
		c.StartsAt = time.Now()
	}
	if c.EndsAt != nil && c.EndsAt.Before(c.StartsAt) {
		f["ends_at"] = "End date must be after start date"
	}
	if len(f) > 0 {
		return httpx.Validation(f)
	}
	return nil
}

func (s *svc) createCoupon(w http.ResponseWriter, r *http.Request) error {
	c := Coupon{IsActive: true, IsPublic: true, PerUserLimit: 1}
	if err := httpx.Decode(r, &c); err != nil {
		return err
	}
	if err := c.validate(); err != nil {
		return err
	}
	out, err := scanCoupon(s.DB.QueryRow(r.Context(), `INSERT INTO coupons(code,title,description,discount_type,discount_value,max_discount,min_order,
		starts_at,ends_at,usage_limit,per_user_limit,first_order_only,is_public,is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING `+couponCols,
		c.Code, c.Title, c.Description, c.DiscountType, c.DiscountValue, c.MaxDiscount, c.MinOrder, c.StartsAt, c.EndsAt,
		c.UsageLimit, c.PerUserLimit, c.FirstOrderOnly, c.IsPublic, c.IsActive))
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("A coupon with this code already exists")
	}
	if err != nil {
		return err
	}
	return httpx.Created(w, out)
}

func (s *svc) updateCoupon(w http.ResponseWriter, r *http.Request) error {
	var c Coupon
	if err := httpx.Decode(r, &c); err != nil {
		return err
	}
	if err := c.validate(); err != nil {
		return err
	}
	out, err := scanCoupon(s.DB.QueryRow(r.Context(), `UPDATE coupons SET code=$2,title=$3,description=$4,discount_type=$5,discount_value=$6,
		max_discount=$7,min_order=$8,starts_at=$9,ends_at=$10,usage_limit=$11,per_user_limit=$12,first_order_only=$13,is_public=$14,is_active=$15
		WHERE id=$1 RETURNING `+couponCols, r.PathValue("id"),
		c.Code, c.Title, c.Description, c.DiscountType, c.DiscountValue, c.MaxDiscount, c.MinOrder, c.StartsAt, c.EndsAt,
		c.UsageLimit, c.PerUserLimit, c.FirstOrderOnly, c.IsPublic, c.IsActive))
	if database.IsNotFound(err) {
		return httpx.NotFound("Coupon not found")
	}
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("A coupon with this code already exists")
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (s *svc) deleteCoupon(w http.ResponseWriter, r *http.Request) error {
	// Coupons referenced by orders are deactivated instead of deleted.
	tag, err := s.DB.Exec(r.Context(), `UPDATE coupons SET is_active=false WHERE id=$1`, r.PathValue("id"))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Coupon not found")
	}
	return httpx.NoContent(w)
}

// --- issues & ratings ---

func (s *svc) adminIssues(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 25)
	status := r.URL.Query().Get("status")
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM issues WHERE ($1='' OR status=$1)`, status).Scan(&total); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+issueCols+` FROM issues i JOIN orders o ON o.id=i.order_id
		WHERE ($1='' OR i.status=$1) ORDER BY i.created_at DESC LIMIT $2 OFFSET $3`, status, p.Limit, p.Offset)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []Issue{}
	for rows.Next() {
		i, err := scanIssue(rows)
		if err != nil {
			return err
		}
		items = append(items, i)
	}
	return httpx.OK(w, httpx.Paged[Issue]{Items: items, Page: p.Page, Limit: p.Limit, Total: total})
}

func (s *svc) resolveIssue(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Action string  `json:"action"` // refund | reject | resolve
		Amount float64 `json:"amount"`
		Note   string  `json:"note"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	is, err := scanIssue(s.DB.QueryRow(r.Context(), `SELECT `+issueCols+` FROM issues i JOIN orders o ON o.id=i.order_id WHERE i.id=$1`, r.PathValue("id")))
	if database.IsNotFound(err) {
		return httpx.NotFound("Issue not found")
	}
	if err != nil {
		return err
	}
	if is.Status != "open" {
		return httpx.Conflict("Issue is already " + is.Status)
	}
	switch req.Action {
	case "refund":
		if req.Amount <= 0 {
			req.Amount = is.RefundAmount
		}
		if req.Amount <= 0 {
			return httpx.Validation(map[string]string{"amount": "Refund amount is required"})
		}
		_, err = s.DB.Exec(r.Context(), `UPDATE issues SET status='refund_pending', refund_amount=$2, resolution_note=$3 WHERE id=$1`, is.ID, req.Amount, req.Note)
		if err == nil {
			_ = s.Bus.Publish(r.Context(), events.SubjectRefundRequested, events.RefundRequested{OrderID: is.OrderID, Amount: req.Amount, Reason: is.Type, IssueID: is.ID})
		}
	case "reject", "resolve":
		st := "rejected"
		if req.Action == "resolve" {
			st = "resolved"
		}
		_, err = s.DB.Exec(r.Context(), `UPDATE issues SET status=$2, resolution_note=$3, resolved_at=now() WHERE id=$1`, is.ID, st, req.Note)
		if err == nil {
			s.Bus.Notify(r.Context(), events.Notification{UserIDs: []string{is.CustomerID}, Type: "issue." + st, Title: "Update on your report for #" + is.OrderNumber,
				Body: req.Note, Data: map[string]any{"order_id": is.OrderID}})
		}
	default:
		return httpx.Validation(map[string]string{"action": "must be refund, reject or resolve"})
	}
	if err != nil {
		return err
	}
	is, err = scanIssue(s.DB.QueryRow(r.Context(), `SELECT `+issueCols+` FROM issues i JOIN orders o ON o.id=i.order_id WHERE i.id=$1`, is.ID))
	if err != nil {
		return err
	}
	return httpx.OK(w, is)
}

func (s *svc) adminRatings(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 25)
	rows, err := s.DB.Query(r.Context(), `SELECT r.order_id, o.number, s.name, r.stars, r.driver_stars, r.feedback, r.created_at
		FROM ratings r JOIN orders o ON o.id=r.order_id JOIN stores s ON s.id=r.store_id ORDER BY r.created_at DESC LIMIT $1 OFFSET $2`, p.Limit, p.Offset)
	if err != nil {
		return err
	}
	defer rows.Close()
	type row struct {
		OrderID     string    `json:"order_id"`
		OrderNumber string    `json:"order_number"`
		StoreName   string    `json:"store_name"`
		Stars       int       `json:"stars"`
		DriverStars *int      `json:"driver_stars"`
		Feedback    string    `json:"feedback"`
		CreatedAt   time.Time `json:"created_at"`
	}
	out := []row{}
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.OrderID, &x.OrderNumber, &x.StoreName, &x.Stars, &x.DriverStars, &x.Feedback, &x.CreatedAt); err != nil {
			return err
		}
		out = append(out, x)
	}
	return httpx.OK(w, out)
}
