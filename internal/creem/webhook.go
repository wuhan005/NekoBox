package creem

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

const (
	WebhookSignatureHeader = "creem-signature"
	EventCheckoutCompleted = "checkout.completed"
	EventRefundCreated     = "refund.created"
)

var ErrInvalidWebhookSignature = errors.New("invalid Creem webhook signature")

type WebhookEvent struct {
	Type   string          `json:"eventType"`
	Object json.RawMessage `json:"object"`
}

type CompletedCheckout struct {
	Status   string         `json:"status"`
	Units    *int           `json:"units"`
	Order    Order          `json:"order"`
	Product  Product        `json:"product"`
	Metadata map[string]any `json:"metadata"`
}

// EffectiveUnits returns the purchased unit count (defaulting to 1 if omitted), or 0 if invalid.
func (c CompletedCheckout) EffectiveUnits() int {
	if c.Units == nil {
		return 1
	}
	if *c.Units <= 0 {
		return 0
	}
	return *c.Units
}

type Order struct {
	ID        string    `json:"id"`
	ProductID string    `json:"product"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type Refund struct {
	Status      string `json:"status"`
	Transaction struct {
		OrderID        string `json:"order"`
		AmountPaid     int64  `json:"amount_paid"`
		RefundedAmount int64  `json:"refunded_amount"`
	} `json:"transaction"`
}

func (r Refund) IsFull() bool {
	return r.Status == "succeeded" &&
		r.Transaction.AmountPaid > 0 && r.Transaction.RefundedAmount >= r.Transaction.AmountPaid
}

func ParseWebhook(body []byte, signature, secret string) (WebhookEvent, error) {
	provided, err := hex.DecodeString(signature)
	if err != nil || secret == "" {
		return WebhookEvent{}, ErrInvalidWebhookSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	if !hmac.Equal(provided, mac.Sum(nil)) {
		return WebhookEvent{}, ErrInvalidWebhookSignature
	}

	var event WebhookEvent
	err = json.Unmarshal(body, &event)
	return event, err
}

func (e WebhookEvent) CompletedCheckout() (CompletedCheckout, error) {
	var checkout CompletedCheckout
	err := json.Unmarshal(e.Object, &checkout)
	return checkout, err
}

func (e WebhookEvent) Refund() (Refund, error) {
	var refund Refund
	err := json.Unmarshal(e.Object, &refund)
	return refund, err
}
