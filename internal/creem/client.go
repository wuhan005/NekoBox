package creem

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	BillingTypeOneTime = "onetime"
	TaxModeInclusive   = "inclusive"
	TaxModeExclusive   = "exclusive"
	TaxCategorySaaS    = "saas"

	CheckoutStatusPending    = "pending"
	CheckoutStatusProcessing = "processing"
	CheckoutStatusCompleted  = "completed"
	CheckoutStatusExpired    = "expired"
)

type Client struct {
	apiKey  string
	baseURL string
	http    *http.Client
}

func NewClient(apiKey string, transport http.RoundTripper) *Client {
	baseURL := "https://api.creem.io/v1"
	if strings.HasPrefix(apiKey, "creem_test_") {
		baseURL = "https://test-api.creem.io/v1"
	}
	return &Client{
		apiKey:  apiKey,
		baseURL: baseURL,
		http: &http.Client{
			Transport: transport,
			Timeout:   10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

type Product struct {
	ID          string `json:"id"`
	Name        string `json:"name,omitempty"`
	BillingType string `json:"billing_type"`
	PriceCents  int64  `json:"price"`
	Currency    string `json:"currency"`
}

type Checkout struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	RequestID string `json:"request_id"`
	Units     *int   `json:"units"`
	URL       string `json:"checkout_url"`
	Order     *Order `json:"order"`
}

// EffectiveUnits returns the purchased unit count (defaulting to 1 if omitted), or 0 if invalid.
func (c Checkout) EffectiveUnits() int {
	return effectiveUnits(c.Units)
}

func (c *Client) GetProduct(ctx context.Context, productID string) (Product, error) {
	var product Product
	err := c.request(ctx, http.MethodGet, "/products/"+url.PathEscape(productID), nil, &product)
	return product, err
}

type CreateProductOptions struct {
	Name              string `json:"name"`
	Description       string `json:"description,omitempty"`
	PriceCents        int64  `json:"price"`
	Currency          string `json:"currency"`
	BillingType       string `json:"billing_type"`
	BillingPeriod     string `json:"billing_period,omitempty"`
	TaxMode           string `json:"tax_mode,omitempty"`
	TaxCategory       string `json:"tax_category,omitempty"`
	DefaultSuccessURL string `json:"default_success_url,omitempty"`
}

func (c *Client) CreateProduct(ctx context.Context, opts CreateProductOptions) (Product, error) {
	var product Product
	if err := c.request(ctx, http.MethodPost, "/products", opts, &product); err != nil {
		return Product{}, err
	}

	if product.ID == "" {
		return Product{}, errors.New("creem did not return a product ID")
	}

	return product, nil
}

type CreateCheckoutOptions struct {
	RequestID  string            `json:"request_id,omitempty"`
	ProductID  string            `json:"product_id"`
	Units      int               `json:"units,omitempty"`
	SuccessURL string            `json:"success_url"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

func (c *Client) CreateCheckout(ctx context.Context, opts CreateCheckoutOptions) (Checkout, error) {
	var checkout Checkout
	if err := c.request(ctx, http.MethodPost, "/checkouts", opts, &checkout); err != nil {
		return Checkout{}, err
	}

	checkoutURL, err := url.Parse(checkout.URL)
	if err != nil || checkoutURL.Scheme != "https" || checkoutURL.Hostname() == "" || checkoutURL.User != nil {
		return Checkout{}, errors.New("creem did not return an HTTPS checkout URL")
	}

	return checkout, nil
}

func (c *Client) GetCheckout(ctx context.Context, checkoutID string) (Checkout, error) {
	var checkout Checkout
	err := c.request(ctx, http.MethodGet, "/checkouts?checkout_id="+url.QueryEscape(checkoutID), nil, &checkout)
	return checkout, err
}

func (c *Client) request(ctx context.Context, method, path string, payload, result any) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return err
	}
	request.Header.Set("x-api-key", c.apiKey)
	request.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		if msg := strings.TrimSpace(string(errBody)); msg != "" {
			return fmt.Errorf("creem %s returned HTTP %d: %s", method, resp.StatusCode, msg)
		}

		return fmt.Errorf("creem %s returned HTTP %d", method, resp.StatusCode)
	}

	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(result)
}
