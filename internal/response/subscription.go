package response

type SubscriptionCheckout struct {
	URL     string `json:"url"`
	OrderID string `json:"orderId,omitempty"`
} // @name SubscriptionCheckout

type SubscriptionOrderList struct {
	Orders []SubscriptionOrder `json:"orders"`
} // @name SubscriptionOrderList

type SubscriptionOrder struct {
	// ID is the order request identifier.
	ID string `json:"id"`
	// PlanCode identifies the subscription plan.
	PlanCode string `json:"planCode"`
	// Period is the billing period of one unit.
	Period string `json:"period" enums:"month,year"`
	// Units is the number of billing periods purchased.
	Units int `json:"units"`
	// Status is the current lifecycle state of the order.
	Status string `json:"status" enums:"pending,paid,canceled,expired,refunded"`
	// Currency is the ISO 4217 display currency code.
	Currency string `json:"currency"`
	// AmountCents is the display total amount in minor currency units.
	AmountCents int64 `json:"amountCents"`
	// CheckoutURL is returned while the order is still pending so the user can resume payment.
	CheckoutURL string `json:"checkoutUrl,omitempty"`
	// CreatedAt is the RFC3339 timestamp when the checkout was created.
	CreatedAt string `json:"createdAt"`
	// PaidAt is the RFC3339 timestamp when payment was confirmed.
	PaidAt *string `json:"paidAt,omitempty"`
	// StartsAt is the RFC3339 timestamp when the granted membership period begins.
	StartsAt *string `json:"startsAt,omitempty"`
	// EndsAt is the RFC3339 timestamp when the granted membership period ends.
	EndsAt *string `json:"endsAt,omitempty"`
	// CanceledAt is the RFC3339 timestamp when the user canceled the pending order.
	CanceledAt *string `json:"canceledAt,omitempty"`
	// RefundedAt is the RFC3339 timestamp when a full refund was recorded.
	RefundedAt *string `json:"refundedAt,omitempty"`
} // @name SubscriptionOrder

type SubscriptionPlan struct {
	// Code identifies the plan.
	Code string `json:"code"`
	// Prices lists the billing periods with a valid price, shortest period first.
	Prices []SubscriptionPrice `json:"prices"`
	// Membership describes the signed-in user's currently active membership for this plan, if any.
	Membership *SubscriptionMembership `json:"membership,omitempty"`
} // @name SubscriptionPlan

type SubscriptionMembership struct {
	// Period is the billing period of the latest grant in the active span.
	Period string `json:"period" enums:"month,year"`
	// StartsAt is the RFC3339 timestamp when the current active membership span began.
	StartsAt string `json:"startsAt"`
	// EndsAt is the RFC3339 timestamp when the current active membership span ends (including contiguous renewals).
	EndsAt string `json:"endsAt"`
} // @name SubscriptionMembership

type SubscriptionPrice struct {
	// Period is the length of time granted by one purchase.
	Period string `json:"period" enums:"month,year"`
	// Enabled reports whether the period can be checked out.
	Enabled bool `json:"enabled"`
	// Currency is the ISO 4217 currency code of the price.
	Currency string `json:"currency"`
	// PriceCents is the price in the smallest unit of the currency.
	PriceCents int64 `json:"priceCents"`
	// MaxUnits is the maximum quantity that can be purchased in one checkout.
	MaxUnits int `json:"maxUnits"`
} // @name SubscriptionPrice
