package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/httpx"
)

// ownOrder loads an order and ensures it belongs to the calling customer.
func (s *svc) ownOrder(r *http.Request) (Order, error) {
	o, err := s.getOrder(r.Context(), s.DB, r.PathValue("id"))
	if err != nil {
		return o, err
	}
	if o.CustomerID != auth.MustUser(r).UserID {
		return o, httpx.NotFound("Order not found")
	}
	return o, nil
}

func (s *svc) myOrders(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 20)
	where := ` WHERE o.customer_id=$1`
	args := []any{auth.MustUser(r).UserID}
	switch r.URL.Query().Get("status") {
	case "active":
		where += ` AND o.status = ANY($2)`
		args = append(args, append([]string{events.OrderPendingPayment}, activeStatuses...))
	case "past":
		where += ` AND o.status IN ('delivered','cancelled','rejected')`
	}
	res, err := s.listOrders(r.Context(), where, "o.created_at DESC", args, p)
	if err != nil {
		return err
	}
	return httpx.OK(w, res)
}

func (s *svc) myOrder(w http.ResponseWriter, r *http.Request) error {
	o, err := s.ownOrder(r)
	if err != nil {
		return err
	}
	return httpx.OK(w, o)
}

func (s *svc) customerCancel(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Reason string `json:"reason"`
	}
	_ = httpx.Decode(r, &req)
	o, err := s.ownOrder(r)
	if err != nil {
		return err
	}
	if req.Reason == "" {
		req.Reason = "Cancelled by customer"
	}
	o, err = s.transition(r.Context(), o.ID, []string{events.OrderPendingPayment, events.OrderPlaced}, events.OrderCancelled, "customer", req.Reason)
	if err != nil {
		if e, ok := err.(*httpx.APIError); ok && e.Status == http.StatusConflict {
			return httpx.Conflict("The store has already accepted this order, it can no longer be cancelled")
		}
		return err
	}
	return httpx.OK(w, o)
}

// markReceived lets the receiver confirm delivery instead of sharing the OTP.
func (s *svc) markReceived(w http.ResponseWriter, r *http.Request) error {
	o, err := s.ownOrder(r)
	if err != nil {
		return err
	}
	o, err = s.transition(r.Context(), o.ID, []string{events.OrderOnTheWay}, events.OrderDelivered, "customer", "Receipt confirmed by customer")
	if err != nil {
		return err
	}
	return httpx.OK(w, o)
}

func (s *svc) rate(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Stars       int    `json:"stars"`
		DriverStars *int   `json:"driver_stars"`
		Feedback    string `json:"feedback"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if req.Stars < 1 || req.Stars > 5 || (req.DriverStars != nil && (*req.DriverStars < 1 || *req.DriverStars > 5)) {
		return httpx.Validation(map[string]string{"stars": "Rating must be between 1 and 5 stars"})
	}
	// Only the customer who ordered and received the order may rate it.
	o, err := s.ownOrder(r)
	if err != nil {
		return err
	}
	if o.Status != events.OrderDelivered {
		return httpx.Unprocessable("not_delivered", "You can rate an order once it has been delivered")
	}
	_, err = s.DB.Exec(r.Context(), `INSERT INTO ratings(order_id, customer_id, store_id, driver_id, stars, driver_stars, feedback) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		o.ID, o.CustomerID, o.StoreID, o.DriverID, req.Stars, req.DriverStars, strings.TrimSpace(req.Feedback))
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("You have already rated this order")
	}
	if err != nil {
		return err
	}
	o, err = s.getOrder(r.Context(), s.DB, o.ID)
	if err != nil {
		return err
	}
	return httpx.OK(w, o)
}

type Issue struct {
	ID             string          `json:"id"`
	OrderID        string          `json:"order_id"`
	OrderNumber    string          `json:"order_number"`
	CustomerID     string          `json:"customer_id"`
	Type           string          `json:"type"`
	Description    string          `json:"description"`
	PhotoURLs      []string        `json:"photo_urls"`
	Items          json.RawMessage `json:"items"`
	RefundAmount   float64         `json:"refund_amount"`
	Status         string          `json:"status"`
	ResolutionNote string          `json:"resolution_note"`
	CreatedAt      time.Time       `json:"created_at"`
	ResolvedAt     *time.Time      `json:"resolved_at"`
}

const issueCols = `i.id, i.order_id, o.number, i.customer_id, i.type, i.description, i.photo_urls, i.items, i.refund_amount::float8, i.status,
	i.resolution_note, i.created_at, i.resolved_at`

func scanIssue(row interface{ Scan(...any) error }) (Issue, error) {
	var i Issue
	err := row.Scan(&i.ID, &i.OrderID, &i.OrderNumber, &i.CustomerID, &i.Type, &i.Description, &i.PhotoURLs, &i.Items, &i.RefundAmount,
		&i.Status, &i.ResolutionNote, &i.CreatedAt, &i.ResolvedAt)
	return i, err
}

var issueTypes = map[string]bool{"wrong_item": true, "missing_item": true, "damaged_item": true, "quality": true, "late_delivery": true, "other": true}
var itemIssue = map[string]bool{"wrong_item": true, "missing_item": true, "damaged_item": true, "quality": true}

func (s *svc) reportIssue(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Type        string   `json:"type"`
		Description string   `json:"description"`
		PhotoURLs   []string `json:"photo_urls"`
		Items       []struct {
			OrderItemID string `json:"order_item_id"`
			Quantity    int    `json:"quantity"`
		} `json:"items"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	o, err := s.ownOrder(r)
	if err != nil {
		return err
	}
	if o.Status != events.OrderDelivered {
		return httpx.Unprocessable("not_delivered", "Issues can be reported for delivered orders")
	}
	if o.DeliveredAt != nil && time.Since(*o.DeliveredAt) > 48*time.Hour {
		return httpx.Unprocessable("too_late", "Issues must be reported within 48 hours of delivery")
	}
	f := map[string]string{}
	if !issueTypes[req.Type] {
		f["type"] = "Choose an issue type"
	}
	if (req.Type == "wrong_item" || req.Type == "damaged_item") && len(req.PhotoURLs) == 0 {
		f["photo_urls"] = "Please upload a photo of the item"
	}
	if itemIssue[req.Type] && len(req.Items) == 0 {
		f["items"] = "Select the affected items"
	}
	if len(f) > 0 {
		return httpx.Validation(f)
	}
	byID := map[string]Item{}
	for _, it := range o.Items {
		byID[it.ID] = it
	}
	refund := 0.0
	for _, sel := range req.Items {
		it, ok := byID[sel.OrderItemID]
		if !ok || sel.Quantity < 1 || sel.Quantity > it.Quantity {
			return httpx.Validation(map[string]string{"items": "Invalid item selection"})
		}
		refund += it.UnitPrice * float64(sel.Quantity)
	}
	if max := o.Total - o.RefundedAmount; refund > max {
		refund = max
	}
	refund = httpx.Round2(refund)
	itemsJSON, _ := json.Marshal(req.Items)
	if req.PhotoURLs == nil {
		req.PhotoURLs = []string{}
	}
	// Item problems backed by evidence are refunded automatically; others go to support.
	status := "open"
	if itemIssue[req.Type] && refund > 0 && (len(req.PhotoURLs) > 0 || req.Type == "missing_item") {
		status = "refund_pending"
	}
	var id string
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO issues(order_id, customer_id, type, description, photo_urls, items, refund_amount, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, o.ID, o.CustomerID, req.Type, req.Description, req.PhotoURLs, itemsJSON, refund, status).Scan(&id); err != nil {
		return err
	}
	if status == "refund_pending" {
		_ = s.Bus.Publish(r.Context(), events.SubjectRefundRequested, events.RefundRequested{OrderID: o.ID, Amount: refund, Reason: req.Type, IssueID: id})
	}
	is, err := scanIssue(s.DB.QueryRow(r.Context(), `SELECT `+issueCols+` FROM issues i JOIN orders o ON o.id=i.order_id WHERE i.id=$1`, id))
	if err != nil {
		return err
	}
	return httpx.Created(w, is)
}

func (s *svc) orderIssues(w http.ResponseWriter, r *http.Request) error {
	o, err := s.ownOrder(r)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+issueCols+` FROM issues i JOIN orders o ON o.id=i.order_id WHERE i.order_id=$1 ORDER BY i.created_at DESC`, o.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Issue{}
	for rows.Next() {
		i, err := scanIssue(rows)
		if err != nil {
			return err
		}
		out = append(out, i)
	}
	return httpx.OK(w, out)
}

// --- internal ---

func (s *svc) internalOrder(w http.ResponseWriter, r *http.Request) error {
	o, err := s.getOrder(r.Context(), s.DB, r.PathValue("id"))
	if err != nil {
		return err
	}
	return httpx.OK(w, o)
}

// verifyOTP is called by the delivery service when a rider completes a drop.
func (s *svc) verifyOTP(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		OTP      string `json:"otp"`
		DriverID string `json:"driver_id"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	o, err := s.getOrder(r.Context(), s.DB, r.PathValue("id"))
	if err != nil {
		return err
	}
	if o.Status != events.OrderOnTheWay {
		return httpx.Conflict("Order is not out for delivery")
	}
	if o.DriverID == nil || *o.DriverID != req.DriverID {
		return httpx.Forbidden("Order is assigned to another delivery partner")
	}
	if strings.TrimSpace(req.OTP) != o.DeliveryOTP {
		// Alert the receiver in-app that a wrong code was entered.
		s.Bus.Notify(r.Context(), events.Notification{UserIDs: []string{o.CustomerID}, Type: "delivery.otp_failed",
			Title: "Wrong delivery code entered", Body: "Your rider entered an incorrect code for order #" + o.Number +
				". Share code " + o.DeliveryOTP + " or tap 'I received my order'.", Data: map[string]any{"order_id": o.ID}, Alert: true})
		return httpx.OK(w, map[string]bool{"valid": false})
	}
	if _, err := s.transition(r.Context(), o.ID, []string{events.OrderOnTheWay}, events.OrderDelivered, "driver", "Delivered (OTP verified)"); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"valid": true})
}
