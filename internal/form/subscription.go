package form

type CheckoutSubscription struct {
	Code   string `json:"code" valid:"required;maxlen:64" label:"套餐代码"`
	Period string `json:"period" valid:"required" enums:"month,year" label:"付费周期"`
} // @name CheckoutSubscription
