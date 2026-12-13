package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wuhan005/NekoBox/internal/creem"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/dbutil"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSeedCreemSubscriptions(t *testing.T) {
	ctx := context.Background()
	database, _ := dbutil.NewTestDB(t, &db.Subscription{}, &db.SubscriptionFeature{})
	store := db.NewSubscriptionsStore(database)
	require.NoError(t, store.SeedNekoPass(ctx))

	// Unsupported period row should be skipped cleanly.
	require.NoError(t, database.Create(&db.Subscription{
		Code: db.NekoPassCode, Period: "week", Name: "Unsupported", Currency: "CNY", PriceCents: 100,
	}).Error)

	var created []creem.CreateProductOptions
	products := map[string]creem.Product{}
	nextID := 0

	client := creem.NewClient("creem_test_seed", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "test-api.creem.io", r.URL.Host)
		require.Equal(t, "creem_test_seed", r.Header.Get("x-api-key"))

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/products":
			var opts creem.CreateProductOptions
			require.NoError(t, json.NewDecoder(r.Body).Decode(&opts))

			created = append(created, opts)
			nextID++
			product := creem.Product{
				ID:          fmt.Sprintf("prod_seed_%d", nextID),
				Name:        opts.Name,
				BillingType: opts.BillingType,
				PriceCents:  opts.PriceCents,
				Currency:    opts.Currency,
			}
			products[product.ID] = product

			encoded, err := json.Marshal(product)
			require.NoError(t, err)
			return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader(string(encoded)))}, nil

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/products/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/products/")
			product, ok := products[id]
			if !ok {
				return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(`{"error":"not found"}`))}, nil
			}

			encoded, err := json.Marshal(product)
			require.NoError(t, err)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(encoded)))}, nil

		default:
			return nil, fmt.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))

	baseOpts := creemSeedOptions{
		Code:        db.NekoPassCode,
		CNYPerUSD:   defaultCNYPerUSD,
		TaxMode:     creem.TaxModeInclusive,
		TaxCategory: creem.TaxCategorySaaS,
		ExternalURL: "https://box.example.test/",
	}

	// Dry run must not call Creem or modify the database.
	dryRun := baseOpts
	dryRun.DryRun = true
	require.NoError(t, seedCreemSubscriptions(ctx, store, nil, dryRun))
	require.Empty(t, created)

	monthly, err := store.GetByCodeAndPeriod(ctx, db.NekoPassCode, db.SubscriptionPeriodMonth)
	require.NoError(t, err)
	require.Empty(t, monthly.CreemProductID)

	// First seed creates USD products converted at 6.68 CNY/USD and keeps subscriptions disabled by default.
	require.NoError(t, seedCreemSubscriptions(ctx, store, client, baseOpts))
	require.Equal(t, []creem.CreateProductOptions{
		{
			Name:              "NekoPass (Monthly)",
			Description:       "One-time payment for 1 month of NekoPass.",
			PriceCents:        148,
			Currency:          "USD",
			BillingType:       creem.BillingTypeOneTime,
			TaxMode:           creem.TaxModeInclusive,
			TaxCategory:       creem.TaxCategorySaaS,
			DefaultSuccessURL: "https://box.example.test/pass?checkout=returned",
		},
		{
			Name:              "NekoPass (Yearly)",
			Description:       "One-time payment for 1 year of NekoPass.",
			PriceCents:        1482,
			Currency:          "USD",
			BillingType:       creem.BillingTypeOneTime,
			TaxMode:           creem.TaxModeInclusive,
			TaxCategory:       creem.TaxCategorySaaS,
			DefaultSuccessURL: "https://box.example.test/pass?checkout=returned",
		},
	}, created)

	monthly, err = store.GetByCodeAndPeriod(ctx, db.NekoPassCode, db.SubscriptionPeriodMonth)
	require.NoError(t, err)
	require.Equal(t, "prod_seed_1", monthly.CreemProductID)
	require.Equal(t, "CNY", monthly.Currency)
	require.Equal(t, int64(990), monthly.PriceCents)
	require.Equal(t, "USD", monthly.CreemCurrency)
	require.Equal(t, int64(148), monthly.CreemPriceCents)
	require.False(t, monthly.Enabled)

	yearly, err := store.GetByCodeAndPeriod(ctx, db.NekoPassCode, db.SubscriptionPeriodYear)
	require.NoError(t, err)
	require.Equal(t, "prod_seed_2", yearly.CreemProductID)
	require.Equal(t, "CNY", yearly.Currency)
	require.Equal(t, int64(9900), yearly.PriceCents)
	require.Equal(t, "USD", yearly.CreemCurrency)
	require.Equal(t, int64(1482), yearly.CreemPriceCents)
	require.False(t, yearly.Enabled)

	// Re-running seed without --force skips creating duplicates; --enable enables existing linked rows.
	enableOpts := baseOpts
	enableOpts.Enable = true
	require.NoError(t, seedCreemSubscriptions(ctx, store, client, enableOpts))
	require.Len(t, created, 2)

	monthly, err = store.GetByCodeAndPeriod(ctx, db.NekoPassCode, db.SubscriptionPeriodMonth)
	require.NoError(t, err)
	require.True(t, monthly.Enabled)
	require.True(t, monthly.CanPurchase())

	yearly, err = store.GetByCodeAndPeriod(ctx, db.NekoPassCode, db.SubscriptionPeriodYear)
	require.NoError(t, err)
	require.True(t, yearly.Enabled)
	require.True(t, yearly.CanPurchase())

	// Re-running with --force and a new rate creates replacement products and preserves enabled=true.
	forceOpts := baseOpts
	forceOpts.CNYPerUSD = 7.0
	forceOpts.Force = true
	require.NoError(t, seedCreemSubscriptions(ctx, store, client, forceOpts))
	require.Len(t, created, 4)
	require.Equal(t, int64(141), created[2].PriceCents)
	require.Equal(t, int64(1414), created[3].PriceCents)

	monthly, err = store.GetByCodeAndPeriod(ctx, db.NekoPassCode, db.SubscriptionPeriodMonth)
	require.NoError(t, err)
	require.Equal(t, "prod_seed_3", monthly.CreemProductID)
	require.Equal(t, int64(141), monthly.CreemPriceCents)
	require.True(t, monthly.Enabled)

	// USD-native plans keep their original currency and price without conversion.
	require.NoError(t, database.Create(&db.Subscription{
		Code: "usd_plan", Period: db.SubscriptionPeriodMonth, Name: "USD Plan", Currency: "USD", PriceCents: 499,
	}).Error)

	usdOpts := baseOpts
	usdOpts.Code = "usd_plan"
	require.NoError(t, seedCreemSubscriptions(ctx, store, client, usdOpts))

	usdPlan, err := store.GetByCodeAndPeriod(ctx, "usd_plan", db.SubscriptionPeriodMonth)
	require.NoError(t, err)
	require.Equal(t, "USD", usdPlan.CreemCurrency)
	require.Equal(t, int64(499), usdPlan.CreemPriceCents)
}

func TestSeedCreemSubscriptionsValidation(t *testing.T) {
	ctx := context.Background()
	database, _ := dbutil.NewTestDB(t, &db.Subscription{}, &db.SubscriptionFeature{})
	store := db.NewSubscriptionsStore(database)
	require.NoError(t, store.SeedNekoPass(ctx))

	client := creem.NewClient("creem_test_seed", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	}))

	valid := creemSeedOptions{
		Code: db.NekoPassCode, CNYPerUSD: defaultCNYPerUSD,
		TaxMode: creem.TaxModeInclusive, TaxCategory: creem.TaxCategorySaaS,
	}

	for _, tt := range []struct {
		name   string
		mutate func(*creemSeedOptions)
		client *creem.Client
	}{
		{"missing code", func(o *creemSeedOptions) { o.Code = "" }, client},
		{"unknown code", func(o *creemSeedOptions) { o.Code = "missing" }, client},
		{"nonpositive rate", func(o *creemSeedOptions) { o.CNYPerUSD = 0 }, client},
		{"rate produces sub-dollar USD price", func(o *creemSeedOptions) { o.CNYPerUSD = 20 }, client},
		{"invalid tax mode", func(o *creemSeedOptions) { o.TaxMode = "unknown" }, client},
		{"empty tax category", func(o *creemSeedOptions) { o.TaxCategory = "" }, client},
		{"missing client when not dry-run", func(*creemSeedOptions) {}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := valid
			tt.mutate(&opts)
			require.Error(t, seedCreemSubscriptions(ctx, store, tt.client, opts))
		})
	}
}
