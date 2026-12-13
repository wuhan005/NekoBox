package route

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/sirupsen/logrus"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/context"
	"github.com/wuhan005/NekoBox/internal/creem"
	"github.com/wuhan005/NekoBox/internal/db"
)

type WebhookHandler struct{}

func NewWebhookHandler() *WebhookHandler {
	return &WebhookHandler{}
}

func (*WebhookHandler) Creem(ctx context.Context) error {
	if !conf.Creem.Ready() {
		return ctx.Error(http.StatusServiceUnavailable, "webhook::payment_unavailable")
	}

	request := ctx.Request().Request
	body, err := io.ReadAll(http.MaxBytesReader(ctx.ResponseWriter(), request.Body, 1<<20))
	if err != nil {
		return ctx.Error(http.StatusBadRequest, "webhook::invalid_request")
	}

	event, err := creem.ParseWebhook(body, request.Header.Get(creem.WebhookSignatureHeader), conf.Creem.WebhookSecret)
	if errors.Is(err, creem.ErrInvalidWebhookSignature) {
		return ctx.Error(http.StatusUnauthorized, "webhook::invalid_signature")
	}
	if err != nil {
		return ctx.Error(http.StatusBadRequest, "webhook::invalid_request")
	}
	switch event.Type {
	case creem.EventCheckoutCompleted:
		return handleCreemCheckout(ctx, event)
	case creem.EventRefundCreated:
		return handleCreemRefund(ctx, event)
	default:
		return ctx.Success()
	}
}

func handleCreemCheckout(ctx context.Context, event creem.WebhookEvent) error {
	checkout, err := event.CompletedCheckout()
	if err != nil {
		return ctx.Error(http.StatusBadRequest, "webhook::invalid_request")
	}
	productID := checkout.Order.ProductID
	if checkout.Status != "completed" || checkout.Order.Status != "paid" ||
		productID == "" || checkout.Product.ID != productID || checkout.Product.BillingType != creem.BillingTypeOneTime {
		return ctx.Success()
	}

	reference, _ := checkout.Metadata["nekobox_reference"].(string)
	userIDText, _, _ := strings.Cut(reference, ".")
	userID, err := strconv.ParseUint(userIDText, 10, strconv.IntSize)
	if err != nil || userID == 0 || !hmac.Equal([]byte(reference), []byte(creemUserReference(userIDText, productID))) {
		return ctx.Success()
	}
	if checkout.Order.ID == "" || checkout.Order.CreatedAt.IsZero() {
		return ctx.Error(http.StatusBadRequest, "webhook::incomplete_order")
	}
	units := checkout.EffectiveUnits()
	if units <= 0 || units > db.MaxSubscriptionGrantUnits {
		return ctx.Error(http.StatusBadRequest, "webhook::incomplete_order")
	}

	requestContext := ctx.Request().Context()
	plan, err := db.Subscriptions.GetByCreemProductID(requestContext, productID)
	if err == nil {
		err = db.UserSubscriptions.Grant(requestContext, uint(userID), plan, units, checkout.Order.ID, checkout.Order.CreatedAt)
	}
	if err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to grant subscription period")
		return ctx.ServerError()
	}

	creemCurrency, creemUnitCents := plan.ExpectedCreemPrice()
	creemAmount := creemUnitCents * int64(units)
	if checkout.Order.Amount > 0 {
		creemAmount = checkout.Order.Amount
	}
	if checkout.Order.Currency != "" {
		creemCurrency = checkout.Order.Currency
	}

	if err := db.SubscriptionOrders.MarkPaid(requestContext, db.MarkSubscriptionOrderPaidOptions{
		UserID:           uint(userID),
		SubscriptionID:   plan.ID,
		PlanCode:         plan.Code,
		Period:           plan.Period,
		Units:            units,
		RequestID:        checkout.RequestID,
		CreemCheckoutID:  checkout.ID,
		CreemOrderID:     checkout.Order.ID,
		Currency:         plan.Currency,
		AmountCents:      plan.PriceCents * int64(units),
		CreemCurrency:    creemCurrency,
		CreemAmountCents: creemAmount,
		PaidAt:           checkout.Order.CreatedAt,
	}); err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to mark subscription order paid")
		return ctx.ServerError()
	}

	return ctx.Success()
}

func handleCreemRefund(ctx context.Context, event creem.WebhookEvent) error {
	refund, err := event.Refund()
	if err != nil {
		return ctx.Error(http.StatusBadRequest, "webhook::invalid_request")
	}
	if !refund.IsFull() {
		return ctx.Success()
	}
	orderID := refund.Transaction.OrderID
	if orderID == "" {
		return ctx.Error(http.StatusBadRequest, "webhook::incomplete_refund")
	}
	requestContext := ctx.Request().Context()
	if err := db.SubscriptionRefunds.CreateIfNotExist(requestContext, orderID); err != nil {
		logrus.WithContext(requestContext).WithField("creem_order_id", orderID).WithError(err).Error("Failed to record subscription refund")
		return ctx.ServerError()
	}

	if err := db.SubscriptionOrders.MarkRefunded(requestContext, orderID, time.Now().UTC()); err != nil {
		logrus.WithContext(requestContext).WithField("creem_order_id", orderID).WithError(err).Error("Failed to mark subscription order refunded")
		return ctx.ServerError()
	}

	return ctx.Success()
}

func creemUserReference(userID, productID string) string {
	mac := hmac.New(sha256.New, []byte(conf.Creem.WebhookSecret))
	_, _ = mac.Write([]byte("nekobox-account:" + userID + ":" + productID))
	return userID + "." + hex.EncodeToString(mac.Sum(nil))
}
