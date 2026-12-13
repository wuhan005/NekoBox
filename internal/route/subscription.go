package route

import (
	"net/http"
	"strconv"

	"github.com/cockroachdb/errors"
	"github.com/sirupsen/logrus"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/context"
	"github.com/wuhan005/NekoBox/internal/creem"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/form"
	"github.com/wuhan005/NekoBox/internal/response"
)

var creemTransport http.RoundTripper

type SubscriptionHandler struct {
	creem *creem.Client
}

func NewSubscriptionHandler() *SubscriptionHandler {
	return &SubscriptionHandler{creem: creem.NewClient(conf.Creem.APIKey, creemTransport)}
}

// Plan returns the priced billing periods of a plan, which are listed even if Creem is not ready.
// @Summary Get a subscription plan
// @Tags Subscriptions
// @Produce json
// @Param code path string true "Subscription plan code"
// @Success 200 {object} response.SubscriptionPlan
// @Failure 404 {string} string "Subscription not found"
// @Failure 500 {string} string "Internal server error"
// @ID getSubscriptionPlan
// @Router /subscription/plans/{code} [get]
func (*SubscriptionHandler) Plan(ctx context.Context) error {
	requestContext := ctx.Request().Context()
	code := ctx.Param("code")
	plans, err := db.Subscriptions.ListByCode(requestContext, code)
	if err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to list subscription plans")
		return ctx.ServerError()
	}
	if len(plans) == 0 {
		return ctx.Error(http.StatusNotFound, "subscription::plan_not_found")
	}

	resp := response.SubscriptionPlan{Code: code, Prices: []response.SubscriptionPrice{}}
	for _, plan := range plans {
		if plan.Period.Months() == 0 || !plan.HasValidPrice() {
			continue
		}
		resp.Prices = append(resp.Prices, response.SubscriptionPrice{
			Period:     string(plan.Period),
			Enabled:    conf.Creem.Ready() && plan.CanPurchase(),
			Currency:   plan.Currency,
			PriceCents: plan.PriceCents,
			MaxUnits:   plan.Period.MaxUnits(),
		})
	}
	return ctx.Success(resp)
}

// Checkout creates a hosted checkout for a plan selected by code and billing period.
// @Summary Create a subscription checkout
// @Tags Subscriptions
// @Accept json
// @Produce json
// @Security SessionToken
// @Param data body form.CheckoutSubscription true "Subscription plan"
// @Success 200 {object} response.SubscriptionCheckout
// @Failure 400 {string} string "Invalid request body or unknown billing period"
// @Failure 401 {string} string "Sign-in required"
// @Failure 404 {string} string "Subscription not found"
// @Failure 500 {string} string "Internal server error"
// @Failure 502 {string} string "Creem checkout unavailable"
// @Failure 503 {string} string "Subscription unavailable"
// @ID createSubscriptionCheckout
// @Router /subscription/checkout [post]
func (h *SubscriptionHandler) Checkout(ctx context.Context, f form.CheckoutSubscription) error {
	period := db.SubscriptionPeriod(f.Period)
	if period.Months() == 0 {
		return ctx.Error(http.StatusBadRequest, "subscription::unknown_period")
	}
	units := 1
	if f.Units != nil {
		units = *f.Units
	}
	if units < 1 || units > period.MaxUnits() {
		return ctx.Error(http.StatusBadRequest, "subscription::invalid_units")
	}
	if !conf.Creem.Ready() {
		return ctx.Error(http.StatusServiceUnavailable, "subscription::plan_unavailable")
	}

	requestContext := ctx.Request().Context()
	plan, err := db.Subscriptions.ByCodeAndPeriod(requestContext, f.Code, period)
	if errors.Is(err, db.ErrSubscriptionNotExist) {
		return ctx.Error(http.StatusNotFound, "subscription::plan_not_found")
	}
	if err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to load subscription plan")
		return ctx.ServerError()
	}

	if !plan.CanPurchase() {
		return ctx.Error(http.StatusServiceUnavailable, "subscription::plan_unavailable")
	}
	productID := plan.CreemProductID

	product, err := h.creem.GetProduct(requestContext, productID)
	if err != nil {
		return creemCheckoutError(ctx, err)
	}
	if product.ID != productID || product.BillingType != creem.BillingTypeOneTime {
		return creemCheckoutError(ctx, errors.New("subscription must use a one-time Creem product"))
	}

	expectedCurrency, expectedPriceCents := plan.ExpectedCreemPrice()
	if product.PriceCents != expectedPriceCents || product.Currency != expectedCurrency {
		return creemCheckoutError(ctx, errors.Errorf("Creem price %d %s cents does not match subscription price %d %s cents",
			product.PriceCents, product.Currency, expectedPriceCents, expectedCurrency))
	}

	// A signed reference also protects account attribution on shared Creem payment links.
	userID := strconv.FormatUint(uint64(ctx.User.ID), 10)
	checkout, err := h.creem.CreateCheckout(requestContext, creem.CreateCheckoutOptions{
		ProductID:  product.ID,
		Units:      units,
		SuccessURL: conf.App.ExternalURL + "/pass?checkout=returned",
		Metadata:   map[string]string{"nekobox_reference": creemUserReference(userID, product.ID)},
	})
	if err != nil {
		return creemCheckoutError(ctx, err)
	}
	return ctx.Success(response.SubscriptionCheckout{URL: checkout.URL})
}

func creemCheckoutError(ctx context.Context, err error) error {
	logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to create Creem checkout")
	return ctx.Error(http.StatusBadGateway, "subscription::checkout_unavailable")
}
