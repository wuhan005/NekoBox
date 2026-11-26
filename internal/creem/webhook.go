package creem

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

const (
	WebhookSignatureHeader = "creem-signature"
	EventCheckoutCompleted = "checkout.completed"
)

var ErrInvalidWebhookSignature = errors.New("invalid Creem webhook signature")

type WebhookEvent struct {
	Type      string          `json:"eventType"`
	CreatedAt int64           `json:"created_at"`
	Object    json.RawMessage `json:"object"`
}

type CompletedCheckout struct {
	Status   string         `json:"status"`
	Order    Order          `json:"order"`
	Product  Product        `json:"product"`
	Metadata map[string]any `json:"metadata"`
}

type Order struct {
	ID        string `json:"id"`
	ProductID string `json:"product"`
	Status    string `json:"status"`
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
