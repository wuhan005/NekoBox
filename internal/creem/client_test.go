package creem

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClientGetProduct(t *testing.T) {
	for _, tt := range []struct{ name, key, host string }{
		{"live", "creem_live_example", "api.creem.io"},
		{"test", "creem_test_example", "test-api.creem.io"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := NewClient(tt.key, roundTripFunc(func(r *http.Request) (*http.Response, error) {
				require.Equal(t, http.MethodGet, r.Method)
				require.Equal(t, "https://"+tt.host+"/v1/products/prod%2Fspecial%3F", r.URL.String())
				require.Equal(t, tt.key, r.Header.Get("x-api-key"))
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(
					`{"id":"prod/special?","billing_type":"onetime","price":1250,"currency":"USD"}`))}, nil
			}))
			product, err := client.GetProduct(t.Context(), "prod/special?")
			require.NoError(t, err)
			require.Equal(t, Product{ID: "prod/special?", BillingType: BillingTypeOneTime, PriceCents: 1250, Currency: "USD"}, product)
		})
	}
}

func TestClientCreateProduct(t *testing.T) {
	want := CreateProductOptions{
		Name:              "NekoPass (Monthly)",
		Description:       "One-time payment for 1 month of NekoPass.",
		PriceCents:        148,
		Currency:          "USD",
		BillingType:       BillingTypeOneTime,
		TaxMode:           TaxModeInclusive,
		TaxCategory:       TaxCategorySaaS,
		DefaultSuccessURL: "https://box.example/pass?checkout=returned",
	}

	client := NewClient("creem_test_example", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "https://test-api.creem.io/v1/products", r.URL.String())
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))

		rawBody, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NotContains(t, string(rawBody), "billing_period")

		var opts CreateProductOptions
		require.NoError(t, json.Unmarshal(rawBody, &opts))
		require.Equal(t, want, opts)

		return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader(
			`{"id":"prod_new","name":"NekoPass (Monthly)","billing_type":"onetime","price":148,"currency":"USD"}`))}, nil
	}))

	product, err := client.CreateProduct(t.Context(), want)
	require.NoError(t, err)
	require.Equal(t, Product{
		ID: "prod_new", Name: "NekoPass (Monthly)", BillingType: BillingTypeOneTime, PriceCents: 148, Currency: "USD",
	}, product)

	missingIDClient := NewClient("creem_test_example", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"billing_type":"onetime"}`))}, nil
	}))

	_, err = missingIDClient.CreateProduct(t.Context(), want)
	require.ErrorContains(t, err, "product ID")
}

func TestClientCreateCheckout(t *testing.T) {
	want := CreateCheckoutOptions{
		RequestID:  "ord_req_1",
		ProductID:  "prod_pass",
		Units:      3,
		SuccessURL: "https://box.example/pass?checkout=returned",
		Metadata:   map[string]string{"nekobox_reference": "signed-reference"},
	}

	client := NewClient("creem_test_example", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "https://test-api.creem.io/v1/checkouts", r.URL.String())
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))

		var opts CreateCheckoutOptions
		require.NoError(t, json.NewDecoder(r.Body).Decode(&opts))
		require.Equal(t, want, opts)

		return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader(
			`{"id":"ch_123","status":"pending","request_id":"ord_req_1","checkout_url":"https://checkout.creem.io/pay"}`))}, nil
	}))

	checkout, err := client.CreateCheckout(t.Context(), want)
	require.NoError(t, err)
	require.Equal(t, Checkout{
		ID: "ch_123", Status: CheckoutStatusPending, RequestID: "ord_req_1", URL: "https://checkout.creem.io/pay",
	}, checkout)
}

func TestClientGetCheckout(t *testing.T) {
	client := NewClient("creem_test_example", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "https://test-api.creem.io/v1/checkouts?checkout_id=ch_123%2Fabc", r.URL.String())

		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(
			`{"id":"ch_123/abc","status":"completed","request_id":"ord_req_1","units":2,"order":{"id":"ord_99","product":"prod_pass","status":"paid","amount":296,"currency":"USD","created_at":"2026-01-31T12:00:00Z"}}`))}, nil
	}))

	checkout, err := client.GetCheckout(t.Context(), "ch_123/abc")
	require.NoError(t, err)
	require.Equal(t, "ch_123/abc", checkout.ID)
	require.Equal(t, CheckoutStatusCompleted, checkout.Status)
	require.Equal(t, "ord_req_1", checkout.RequestID)
	require.Equal(t, 2, checkout.EffectiveUnits())
	require.NotNil(t, checkout.Order)
	require.Equal(t, "ord_99", checkout.Order.ID)
	require.Equal(t, int64(296), checkout.Order.Amount)
	require.Equal(t, "USD", checkout.Order.Currency)
}

func TestClientRejectsUnusableCheckoutResponses(t *testing.T) {
	for _, tt := range []struct {
		name, body, wantErr string
		status              int
	}{
		{"HTTP error", `{"error":"unavailable"}`, "returned HTTP 502", http.StatusBadGateway},
		{"invalid JSON", `{`, "unexpected EOF", http.StatusOK},
		{"invalid URL", `{"checkout_url":"https://%zz"}`, "HTTPS checkout URL", http.StatusOK},
		{"insecure URL", `{"checkout_url":"http://checkout.creem.io/pay"}`, "HTTPS checkout URL", http.StatusOK},
		{"missing host", `{"checkout_url":"https:///pay"}`, "HTTPS checkout URL", http.StatusOK},
		{"credentials", `{"checkout_url":"https://user@checkout.creem.io/pay"}`, "HTTPS checkout URL", http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := NewClient("creem_test_example", roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tt.status, Body: io.NopCloser(strings.NewReader(tt.body))}, nil
			}))
			checkout, err := client.CreateCheckout(t.Context(), CreateCheckoutOptions{ProductID: "prod_pass"})
			require.ErrorContains(t, err, tt.wantErr)
			require.Empty(t, checkout)
		})
	}
}

func TestClientPropagatesTransportError(t *testing.T) {
	transportErr := errors.New("connection failed")
	client := NewClient("creem_test_example", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, transportErr
	}))
	_, err := client.CreateCheckout(t.Context(), CreateCheckoutOptions{ProductID: "prod_pass"})
	require.ErrorIs(t, err, transportErr)
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	client := NewClient("creem_live_example", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "api.creem.io", r.URL.Host)
		return &http.Response{
			StatusCode: http.StatusTemporaryRedirect,
			Header:     http.Header{"Location": {"https://other.example/products/prod_pass"}},
			Body:       http.NoBody,
		}, nil
	}))
	_, err := client.GetProduct(t.Context(), "prod_pass")
	require.ErrorContains(t, err, "returned HTTP 307")
}
