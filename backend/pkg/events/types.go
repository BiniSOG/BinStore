package events

import "time"

// Durable event subjects.
const (
	SubjectUserBlocked        = "binstore.user.blocked"
	SubjectMerchantUpdated    = "binstore.merchant.updated"
	SubjectOrderStatusChanged = "binstore.order.status_changed"
	SubjectPaymentSucceeded   = "binstore.payment.succeeded"
	SubjectPaymentFailed      = "binstore.payment.failed"
	SubjectPaymentRefunded    = "binstore.payment.refunded"
	SubjectRefundRequested    = "binstore.refund.requested"
	SubjectPayoutCompleted    = "binstore.payout.completed"
	SubjectDeliveryAssigned   = "binstore.delivery.assigned"
	SubjectDeliveryArrived    = "binstore.delivery.arrived"
	SubjectDeliveryPickedUp   = "binstore.delivery.picked_up"
	SubjectDeliveryCompleted  = "binstore.delivery.completed"
	SubjectDeliveryUnassigned = "binstore.delivery.unassigned"
	SubjectLowStock           = "binstore.inventory.low_stock"
	SubjectNotify             = "binstore.notify"
)

// RTUserSubject is the realtime subject for messages addressed to one user.
func RTUserSubject(userID string) string { return "rt.user." + userID }

// RTMessage is pushed to a user's live connections (WebSocket).
type RTMessage struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// Order statuses.
const (
	OrderPendingPayment = "pending_payment"
	OrderPlaced         = "placed"
	OrderConfirmed      = "confirmed"
	OrderPacked         = "packed"
	OrderDriverAssigned = "driver_assigned"
	OrderOnTheWay       = "on_the_way"
	OrderDelivered      = "delivered"
	OrderCancelled      = "cancelled"
	OrderRejected       = "rejected"
)

// UserBlocked is emitted when an admin blocks or unblocks an account.
type UserBlocked struct {
	UserID  string `json:"user_id"`
	Role    string `json:"role"`
	Blocked bool   `json:"blocked"`
}

// MerchantUpdated replicates merchant/store information to other services.
type MerchantUpdated struct {
	MerchantID     string  `json:"merchant_id"`
	OwnerUserID    string  `json:"owner_user_id"`
	Name           string  `json:"name"`
	Phone          string  `json:"phone"`
	Address        string  `json:"address"`
	Subcity        string  `json:"subcity"`
	Lat            float64 `json:"lat"`
	Lng            float64 `json:"lng"`
	PrepMinutes    int     `json:"prep_minutes"`
	CommissionRate float64 `json:"commission_rate"`
	Status         string  `json:"status"`
	IsOpen         bool    `json:"is_open"`
}

// OrderItem is part of an order snapshot.
type OrderItem struct {
	ProductID string  `json:"product_id"`
	SKU       string  `json:"sku"`
	Name      string  `json:"name"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unit_price"`
	LineTotal float64 `json:"line_total"`
}

// OrderSnapshot is the full state of an order, emitted on every status change.
type OrderSnapshot struct {
	ID            string      `json:"id"`
	Number        string      `json:"number"`
	CustomerID    string      `json:"customer_id"`
	CustomerName  string      `json:"customer_name"`
	CustomerPhone string      `json:"customer_phone"`
	StoreID       string      `json:"store_id"`
	StoreName     string      `json:"store_name"`
	StoreOwnerID  string      `json:"store_owner_id"`
	StorePhone    string      `json:"store_phone"`
	StoreAddress  string      `json:"store_address"`
	StoreLat      float64     `json:"store_lat"`
	StoreLng      float64     `json:"store_lng"`
	Subcity       string      `json:"subcity"`
	Status        string      `json:"status"`
	PrevStatus    string      `json:"prev_status"`
	Subtotal      float64     `json:"subtotal"`
	Discount      float64     `json:"discount"`
	DeliveryFee   float64     `json:"delivery_fee"`
	Tip           float64     `json:"tip"`
	Total         float64     `json:"total"`
	PaymentMethod string      `json:"payment_method"`
	PaymentStatus string      `json:"payment_status"`
	PaymentID     string      `json:"payment_id"`
	DropAddress   string      `json:"drop_address"`
	DropLat       float64     `json:"drop_lat"`
	DropLng       float64     `json:"drop_lng"`
	ETAMinutes    int         `json:"eta_minutes"`
	PromiseAt     *time.Time  `json:"promise_at"`
	PlacedAt      *time.Time  `json:"placed_at"`
	DeliveredAt   *time.Time  `json:"delivered_at"`
	CancelledAt   *time.Time  `json:"cancelled_at"`
	DriverID      string      `json:"driver_id"`
	Reason        string      `json:"reason"`
	CreatedAt     time.Time   `json:"created_at"`
	Items         []OrderItem `json:"items"`
}

// PaymentEvent describes a payment state change.
type PaymentEvent struct {
	PaymentID  string  `json:"payment_id"`
	OrderID    string  `json:"order_id"`
	CustomerID string  `json:"customer_id"`
	Amount     float64 `json:"amount"`
	Method     string  `json:"method"`
	Status     string  `json:"status"`
	Reason     string  `json:"reason"`
	IssueID    string  `json:"issue_id,omitempty"`
}

// RefundRequested asks the payment service to refund (part of) an order.
type RefundRequested struct {
	OrderID string  `json:"order_id"`
	Amount  float64 `json:"amount"` // 0 = full remaining amount
	Reason  string  `json:"reason"`
	IssueID string  `json:"issue_id,omitempty"`
}

// DeliveryEvent describes a delivery lifecycle change.
type DeliveryEvent struct {
	DeliveryID  string  `json:"delivery_id"`
	OrderID     string  `json:"order_id"`
	OrderNumber string  `json:"order_number"`
	CustomerID  string  `json:"customer_id"`
	StoreID     string  `json:"store_id"`
	DriverID    string  `json:"driver_id"`
	DriverName  string  `json:"driver_name"`
	VehicleType string  `json:"vehicle_type"`
	Plate       string  `json:"plate"`
	Status      string  `json:"status"`
	Lat         float64 `json:"lat"`
	Lng         float64 `json:"lng"`
}

// LowStock is emitted when product stock falls below its threshold.
type LowStock struct {
	StoreID     string `json:"store_id"`
	OwnerUserID string `json:"owner_user_id"`
	ProductID   string `json:"product_id"`
	Name        string `json:"name"`
	Stock       int    `json:"stock"`
}

// PayoutCompleted is emitted when an admin marks a merchant payout as paid.
type PayoutCompleted struct {
	PayoutID    string  `json:"payout_id"`
	MerchantID  string  `json:"merchant_id"`
	OwnerUserID string  `json:"owner_user_id"`
	Amount      float64 `json:"amount"`
	Reference   string  `json:"reference"`
}

// Notification is a request to notify one or more users.
type Notification struct {
	UserIDs []string       `json:"user_ids"`
	Type    string         `json:"type"`
	Title   string         `json:"title"`
	Body    string         `json:"body"`
	Data    map[string]any `json:"data,omitempty"`
	// Alert asks clients to play an audible alert (e.g. new delivery offer).
	Alert bool `json:"alert,omitempty"`
}
