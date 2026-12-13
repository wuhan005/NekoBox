package form

type CheckoutSubscription struct {
	Code   string `json:"code" valid:"required;maxlen:64" label:"plan_code"`
	Period string `json:"period" valid:"required" enums:"month,year"`
	Units  *int   `json:"units,omitempty" minimum:"1"`
} // @name CheckoutSubscription
