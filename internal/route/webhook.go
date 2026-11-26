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
		return ctx.Error(http.StatusServiceUnavailable, "支付服务暂未开放")
	}

	request := ctx.Request().Request
	body, err := io.ReadAll(http.MaxBytesReader(ctx.ResponseWriter(), request.Body, 1<<20))
	if err != nil {
		return ctx.Error(http.StatusBadRequest, "无效的回调请求")
	}

	event, err := creem.ParseWebhook(body, request.Header.Get(creem.WebhookSignatureHeader), conf.Creem.WebhookSecret)
	if errors.Is(err, creem.ErrInvalidWebhookSignature) {
		return ctx.Error(http.StatusUnauthorized, "回调签名无效")
	}
	if err != nil {
		return ctx.Error(http.StatusBadRequest, "无效的回调请求")
	}
	if event.Type != creem.EventCheckoutCompleted {
		return ctx.Success()
	}

	checkout, err := event.CompletedCheckout()
	if err != nil {
		return ctx.Error(http.StatusBadRequest, "无效的回调请求")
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
	if checkout.Order.ID == "" || event.CreatedAt <= 0 {
		return ctx.Error(http.StatusBadRequest, "付款订单信息不完整")
	}

	plan, err := db.Subscriptions.ByCreemProductID(request.Context(), productID)
	if err == nil {
		err = db.UserSubscriptions.Grant(request.Context(), uint(userID), plan, checkout.Order.ID, time.UnixMilli(event.CreatedAt))
	}
	if err != nil {
		logrus.WithContext(request.Context()).WithError(err).Error("Failed to grant subscription period")
		return ctx.ServerError()
	}
	return ctx.Success()
}

func creemUserReference(userID, productID string) string {
	mac := hmac.New(sha256.New, []byte(conf.Creem.WebhookSecret))
	_, _ = mac.Write([]byte("nekobox-account:" + userID + ":" + productID))
	return userID + "." + hex.EncodeToString(mac.Sum(nil))
}
