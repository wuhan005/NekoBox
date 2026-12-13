package response

type SubscriptionCheckout struct {
	URL string `json:"url"`
} // @name SubscriptionCheckout

type SubscriptionPlan struct {
	// Code identifies the plan.
	Code string `json:"code"`
	// Prices lists the billing periods with a valid price, shortest period first.
	Prices []SubscriptionPrice `json:"prices"`
} // @name SubscriptionPlan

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
