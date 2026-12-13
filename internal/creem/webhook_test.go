package creem

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func webhookSignature(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestParseWebhookRejectsInvalidSignatures(t *testing.T) {
	const secret = "test-secret"
	const body = `{"eventType":"checkout.completed","object":{}}`
	for _, tt := range []struct{ name, body, signature, secret string }{
		{"missing signature", body, "", secret},
		{"non-hex signature", body, "not-hex", secret},
		{"missing secret", body, webhookSignature(body, ""), ""},
		{"wrong secret", body, webhookSignature(body, "other-secret"), secret},
		{"modified body", body + " ", webhookSignature(body, secret), secret},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseWebhook([]byte(tt.body), tt.signature, tt.secret)
			require.ErrorIs(t, err, ErrInvalidWebhookSignature)
		})
	}
	malformed := `{"eventType":`
	_, err := ParseWebhook([]byte(malformed), webhookSignature(malformed, secret), secret)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrInvalidWebhookSignature)
}

func TestParseCheckoutWebhook(t *testing.T) {
	const body = `{"eventType":"checkout.completed","object":{"status":"completed",
		"order":{"id":"ord_pass","status":"paid","product":"prod_pass","created_at":"2026-01-31T12:00:00Z"},
		"product":{"id":"prod_pass","billing_type":"onetime"},"metadata":{"nekobox_reference":"42.reference"}}}`
	event, err := ParseWebhook([]byte(body), webhookSignature(body, "test-secret"), "test-secret")
	require.NoError(t, err)
	require.Equal(t, EventCheckoutCompleted, event.Type)
	checkout, err := event.CompletedCheckout()
	require.NoError(t, err)
	require.Equal(t, CompletedCheckout{
		Status: "completed",
		Order: Order{ID: "ord_pass", Status: "paid", ProductID: "prod_pass",
			CreatedAt: time.Date(2026, time.January, 31, 12, 0, 0, 0, time.UTC)},
		Product:  Product{ID: "prod_pass", BillingType: BillingTypeOneTime},
		Metadata: map[string]any{"nekobox_reference": "42.reference"},
	}, checkout)
	require.Equal(t, 1, checkout.EffectiveUnits())

	for _, tt := range []struct {
		name, body string
		wantUnits  int
	}{
		{"explicit units", `{"eventType":"checkout.completed","object":{"status":"completed","units":3}}`, 3},
		{"zero units", `{"eventType":"checkout.completed","object":{"status":"completed","units":0}}`, 0},
		{"negative units", `{"eventType":"checkout.completed","object":{"status":"completed","units":-2}}`, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ev, err := ParseWebhook([]byte(tt.body), webhookSignature(tt.body, "test-secret"), "test-secret")
			require.NoError(t, err)
			got, err := ev.CompletedCheckout()
			require.NoError(t, err)
			require.Equal(t, tt.wantUnits, got.EffectiveUnits())
		})
	}
}

func TestParseRefundWebhook(t *testing.T) {
	const body = `{"eventType":"refund.created","object":{"status":"succeeded","refund_amount":250,
		"transaction":{"order":"ord_pass","amount_paid":1250,"refunded_amount":1250}}}`
	event, err := ParseWebhook([]byte(body), webhookSignature(body, "test-secret"), "test-secret")
	require.NoError(t, err)
	require.Equal(t, EventRefundCreated, event.Type)
	refund, err := event.Refund()
	require.NoError(t, err)
	require.Equal(t, "ord_pass", refund.Transaction.OrderID)
	require.True(t, refund.IsFull())
	for _, tt := range []struct {
		name, status   string
		paid, refunded int64
		full           bool
	}{
		{"full", "succeeded", 1250, 1250, true},
		{"partial", "succeeded", 1250, 250, false},
		{"pending", "pending", 1250, 1250, false},
		{"unpaid", "succeeded", 0, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			refund := refund
			refund.Status = tt.status
			refund.Transaction.AmountPaid = tt.paid
			refund.Transaction.RefundedAmount = tt.refunded
			require.Equal(t, tt.full, refund.IsFull())
		})
	}
}
