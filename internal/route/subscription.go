package route

import (
	stdctx "context"
	"net/http"
	"strconv"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/rs/xid"
	"github.com/sirupsen/logrus"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/context"
	"github.com/wuhan005/NekoBox/internal/creem"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/dbutil"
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
	if ctx.IsSignedIn && db.UserSubscriptions != nil {
		active, err := db.UserSubscriptions.GetActivePeriod(requestContext, ctx.User.ID, code, dbutil.Now())
		if err != nil {
			logrus.WithContext(requestContext).WithError(err).Error("Failed to load active user subscription")
			return ctx.ServerError()
		}
		if active != nil {
			resp.Membership = &response.SubscriptionMembership{
				Period:   string(active.Period),
				StartsAt: active.StartsAt.UTC().Format(time.RFC3339),
				EndsAt:   active.EndsAt.UTC().Format(time.RFC3339),
			}
		}
	}

	ctx.ResponseWriter().Header().Set("Cache-Control", "private, no-store")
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
	plan, err := db.Subscriptions.GetByCodeAndPeriod(requestContext, f.Code, period)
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
	requestID := "ord_" + xid.New().String()

	checkout, err := h.creem.CreateCheckout(requestContext, creem.CreateCheckoutOptions{
		RequestID:  requestID,
		ProductID:  product.ID,
		Units:      units,
		SuccessURL: conf.App.ExternalURL + "/pass?checkout=returned",
		Metadata:   map[string]string{"nekobox_reference": creemUserReference(userID, product.ID)},
	})
	if err != nil {
		return creemCheckoutError(ctx, err)
	}

	if _, err := db.SubscriptionOrders.Create(requestContext, db.CreateSubscriptionOrderOptions{
		UserID:           ctx.User.ID,
		SubscriptionID:   plan.ID,
		PlanCode:         plan.Code,
		Period:           plan.Period,
		Units:            units,
		RequestID:        requestID,
		CreemCheckoutID:  checkout.ID,
		CheckoutURL:      checkout.URL,
		Currency:         plan.Currency,
		AmountCents:      plan.PriceCents * int64(units),
		CreemCurrency:    expectedCurrency,
		CreemAmountCents: expectedPriceCents * int64(units),
		ExpiresAt:        time.Now().UTC().Add(db.SubscriptionOrderTTL),
	}); err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to record pending subscription order")
		return ctx.ServerError()
	}

	return ctx.Success(response.SubscriptionCheckout{URL: checkout.URL, OrderID: requestID})
}

// ListOrders returns the signed-in user's subscription purchase records.
// @Summary List subscription orders
// @Tags Subscriptions
// @Produce json
// @Security SessionToken
// @Success 200 {object} response.SubscriptionOrderList
// @Failure 401 {string} string "Sign-in required"
// @Failure 500 {string} string "Internal server error"
// @ID listSubscriptionOrders
// @Router /subscription/orders [get]
func (*SubscriptionHandler) ListOrders(ctx context.Context) error {
	requestContext := ctx.Request().Context()
	now := time.Now().UTC()

	orders, err := db.SubscriptionOrders.ListByUser(requestContext, ctx.User.ID, now, 50)
	if err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to list subscription orders")
		return ctx.ServerError()
	}

	periods, err := loadSubscriptionOrderPeriods(requestContext, ctx.User.ID, orders, now)
	if err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to load subscription order periods")
		return ctx.ServerError()
	}

	items := make([]response.SubscriptionOrder, 0, len(orders))
	for _, order := range orders {
		items = append(items, toSubscriptionOrderResponse(order, periods, now))
	}

	return ctx.Success(response.SubscriptionOrderList{Orders: items})
}

// SyncOrder refreshes a pending subscription order against Creem on demand.
// @Summary Sync a subscription order status
// @Tags Subscriptions
// @Produce json
// @Security SessionToken
// @Param orderID path string true "Order ID"
// @Success 200 {object} response.SubscriptionOrder
// @Failure 401 {string} string "Sign-in required"
// @Failure 404 {string} string "Order not found"
// @Failure 500 {string} string "Internal server error"
// @Failure 502 {string} string "Creem checkout unavailable"
// @ID syncSubscriptionOrder
// @Router /subscription/orders/{orderID}/sync [post]
func (h *SubscriptionHandler) SyncOrder(ctx context.Context) error {
	requestContext := ctx.Request().Context()
	orderID := ctx.Param("orderID")

	order, err := db.SubscriptionOrders.GetByUserAndRequestID(requestContext, ctx.User.ID, orderID)
	if errors.Is(err, db.ErrSubscriptionOrderNotExist) {
		return ctx.Error(http.StatusNotFound, "subscription::order_not_found")
	}
	if err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to load subscription order")
		return ctx.ServerError()
	}

	now := time.Now().UTC()
	if order.Status != db.SubscriptionOrderStatusPending {
		periods, err := loadSubscriptionOrderPeriods(requestContext, ctx.User.ID, []db.SubscriptionOrder{order}, now)
		if err != nil {
			logrus.WithContext(requestContext).WithError(err).Error("Failed to load subscription order period")
			return ctx.ServerError()
		}

		return ctx.Success(toSubscriptionOrderResponse(order, periods, now))
	}

	if conf.Creem.Ready() && order.CreemCheckoutID != "" {
		checkout, err := h.creem.GetCheckout(requestContext, order.CreemCheckoutID)
		if err != nil {
			return creemCheckoutError(ctx, err)
		}

		switch checkout.Status {
		case creem.CheckoutStatusExpired:
			if err := db.SubscriptionOrders.MarkExpired(requestContext, order.ID); err != nil {
				logrus.WithContext(requestContext).WithError(err).Error("Failed to mark subscription order expired")
				return ctx.ServerError()
			}

		case creem.CheckoutStatusCompleted:
			if checkout.Order != nil && checkout.Order.Status == "paid" &&
				checkout.Order.ID != "" && !checkout.Order.CreatedAt.IsZero() {
				if err := fulfillPaidOrder(requestContext, order, checkout); err != nil {
					logrus.WithContext(requestContext).WithError(err).Error("Failed to fulfill synced subscription order")
					return ctx.ServerError()
				}
			}

		default:
			if !now.Before(order.ExpiresAt) {
				if err := db.SubscriptionOrders.MarkExpired(requestContext, order.ID); err != nil {
					logrus.WithContext(requestContext).WithError(err).Error("Failed to mark stale subscription order expired")
					return ctx.ServerError()
				}
			}
		}
	} else if !now.Before(order.ExpiresAt) {
		if err := db.SubscriptionOrders.MarkExpired(requestContext, order.ID); err != nil {
			logrus.WithContext(requestContext).WithError(err).Error("Failed to mark stale subscription order expired")
			return ctx.ServerError()
		}
	}

	updated, err := db.SubscriptionOrders.GetByUserAndRequestID(requestContext, ctx.User.ID, orderID)
	if err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to reload subscription order")
		return ctx.ServerError()
	}

	updatedAt := time.Now().UTC()
	periods, err := loadSubscriptionOrderPeriods(requestContext, ctx.User.ID, []db.SubscriptionOrder{updated}, updatedAt)
	if err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to load subscription order period")
		return ctx.ServerError()
	}

	return ctx.Success(toSubscriptionOrderResponse(updated, periods, updatedAt))
}

// CancelOrder cancels a pending subscription order belonging to the signed-in user.
// @Summary Cancel a pending subscription order
// @Tags Subscriptions
// @Produce json
// @Security SessionToken
// @Param orderID path string true "Order ID"
// @Success 200 {object} response.SubscriptionOrder
// @Failure 400 {string} string "Order cannot be canceled"
// @Failure 401 {string} string "Sign-in required"
// @Failure 404 {string} string "Order not found"
// @Failure 500 {string} string "Internal server error"
// @ID cancelSubscriptionOrder
// @Router /subscription/orders/{orderID}/cancel [post]
func (*SubscriptionHandler) CancelOrder(ctx context.Context) error {
	requestContext := ctx.Request().Context()
	orderID := ctx.Param("orderID")
	now := time.Now().UTC()

	order, err := db.SubscriptionOrders.Cancel(requestContext, ctx.User.ID, orderID, now)
	if errors.Is(err, db.ErrSubscriptionOrderNotExist) {
		return ctx.Error(http.StatusNotFound, "subscription::order_not_found")
	}
	if errors.Is(err, db.ErrSubscriptionOrderCannotCancel) {
		return ctx.Error(http.StatusBadRequest, "subscription::order_cannot_cancel")
	}
	if err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to cancel subscription order")
		return ctx.ServerError()
	}

	return ctx.Success(toSubscriptionOrderResponse(order, nil, now))
}

// DeleteOrder hides a canceled subscription order from the signed-in user's purchase history.
// @Summary Hide a canceled subscription order
// @Tags Subscriptions
// @Produce json
// @Security SessionToken
// @Param orderID path string true "Order ID"
// @Success 200 {string} string "Order deleted"
// @Failure 400 {string} string "Order cannot be deleted"
// @Failure 401 {string} string "Sign-in required"
// @Failure 404 {string} string "Order not found"
// @Failure 500 {string} string "Internal server error"
// @ID deleteSubscriptionOrder
// @Router /subscription/orders/{orderID} [delete]
func (*SubscriptionHandler) DeleteOrder(ctx context.Context) error {
	requestContext := ctx.Request().Context()
	orderID := ctx.Param("orderID")

	err := db.SubscriptionOrders.Hide(requestContext, ctx.User.ID, orderID, time.Now().UTC())
	if errors.Is(err, db.ErrSubscriptionOrderNotExist) {
		return ctx.Error(http.StatusNotFound, "subscription::order_not_found")
	}
	if errors.Is(err, db.ErrSubscriptionOrderCannotHide) {
		return ctx.Error(http.StatusBadRequest, "subscription::order_cannot_delete")
	}
	if err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to hide subscription order")
		return ctx.ServerError()
	}

	return ctx.SuccessMessage("subscription::order_deleted")
}

func fulfillPaidOrder(ctx stdctx.Context, order db.SubscriptionOrder, checkout creem.Checkout) error {
	units := checkout.EffectiveUnits()
	if units <= 0 || units > db.MaxSubscriptionGrantUnits {
		return errors.Errorf("invalid checkout units %d", units)
	}

	plan, err := db.Subscriptions.GetByID(ctx, order.SubscriptionID)
	if err != nil {
		return err
	}

	if err := db.UserSubscriptions.Grant(ctx, order.UserID, plan, units, checkout.Order.ID, checkout.Order.CreatedAt); err != nil {
		return err
	}

	creemCurrency, creemUnitCents := plan.ExpectedCreemPrice()
	creemAmount := creemUnitCents * int64(units)
	if checkout.Order.Amount > 0 {
		creemAmount = checkout.Order.Amount
	}
	if checkout.Order.Currency != "" {
		creemCurrency = checkout.Order.Currency
	}

	return db.SubscriptionOrders.MarkPaid(ctx, db.MarkSubscriptionOrderPaidOptions{
		UserID:           order.UserID,
		SubscriptionID:   plan.ID,
		PlanCode:         plan.Code,
		Period:           plan.Period,
		Units:            units,
		RequestID:        order.RequestID,
		CreemCheckoutID:  order.CreemCheckoutID,
		CreemOrderID:     checkout.Order.ID,
		Currency:         plan.Currency,
		AmountCents:      plan.PriceCents * int64(units),
		CreemCurrency:    creemCurrency,
		CreemAmountCents: creemAmount,
		PaidAt:           checkout.Order.CreatedAt,
	})
}

func loadSubscriptionOrderPeriods(ctx stdctx.Context, userID uint, orders []db.SubscriptionOrder, now time.Time) (map[string]db.SubscriptionPeriodWindow, error) {
	if db.UserSubscriptions == nil || len(orders) == 0 {
		return nil, nil
	}

	creemOrderIDs := make([]string, 0, len(orders))
	for _, order := range orders {
		if order.EffectiveStatus(now) == db.SubscriptionOrderStatusPaid && order.CreemOrderID != "" {
			creemOrderIDs = append(creemOrderIDs, order.CreemOrderID)
		}
	}
	if len(creemOrderIDs) == 0 {
		return nil, nil
	}

	return db.UserSubscriptions.ListPeriodsByCreemOrderIDs(ctx, userID, creemOrderIDs)
}

func toSubscriptionOrderResponse(order db.SubscriptionOrder, periods map[string]db.SubscriptionPeriodWindow, now time.Time) response.SubscriptionOrder {
	status := order.EffectiveStatus(now)
	resp := response.SubscriptionOrder{
		ID:          order.RequestID,
		PlanCode:    order.PlanCode,
		Period:      string(order.Period),
		Units:       order.Units,
		Status:      string(status),
		Currency:    order.Currency,
		AmountCents: order.AmountCents,
		CreatedAt:   order.CreatedAt.UTC().Format(time.RFC3339),
	}

	if status == db.SubscriptionOrderStatusPending {
		resp.CheckoutURL = order.CheckoutURL
	}

	if order.PaidAt != nil {
		formatted := order.PaidAt.UTC().Format(time.RFC3339)
		resp.PaidAt = &formatted
	}

	if status == db.SubscriptionOrderStatusPaid && order.CreemOrderID != "" {
		if period, ok := periods[order.CreemOrderID]; ok {
			startsAt := period.StartsAt.UTC().Format(time.RFC3339)
			endsAt := period.EndsAt.UTC().Format(time.RFC3339)
			resp.StartsAt = &startsAt
			resp.EndsAt = &endsAt
		}
	}

	if order.CanceledAt != nil {
		formatted := order.CanceledAt.UTC().Format(time.RFC3339)
		resp.CanceledAt = &formatted
	}

	if order.RefundedAt != nil {
		formatted := order.RefundedAt.UTC().Format(time.RFC3339)
		resp.RefundedAt = &formatted
	}

	return resp
}

func creemCheckoutError(ctx context.Context, err error) error {
	logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to create Creem checkout")
	return ctx.Error(http.StatusBadGateway, "subscription::checkout_unavailable")
}
