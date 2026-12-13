package db

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func TestSubscriptionPeriods(t *testing.T) {
	database, _ := newTestDB(t)
	subscriptions := NewSubscriptionsStore(database)
	userSubscriptions := NewUserSubscriptionsStore(database)
	subscriptionFeatures := NewSubscriptionFeaturesStore(database)
	ctx := context.Background()
	require.NoError(t, subscriptions.SeedNekoPass(ctx))
	plans, err := subscriptions.ListByCode(ctx, NekoPassCode)
	require.NoError(t, err)
	require.Len(t, plans, 2)
	monthly, yearly := plans[0], plans[1]
	require.Equal(t, SubscriptionPeriodMonth, monthly.Period)
	require.Equal(t, 12, monthly.Period.MaxUnits())
	require.Equal(t, int64(990), monthly.PriceCents)
	require.Equal(t, SubscriptionPeriodYear, yearly.Period)
	require.Equal(t, 1, yearly.Period.MaxUnits())
	require.Equal(t, int64(9900), yearly.PriceCents)
	require.Equal(t, 0, SubscriptionPeriod("week").MaxUnits())
	for _, plan := range plans {
		require.Empty(t, plan.CreemProductID)
		require.False(t, plan.CanPurchase())
	}
	gotByID, err := subscriptions.GetByID(ctx, yearly.ID)
	require.NoError(t, err)
	require.Equal(t, yearly.ID, gotByID.ID)
	_, err = subscriptions.GetByID(ctx, 999999)
	require.ErrorIs(t, err, ErrSubscriptionNotExist)
	got, err := subscriptions.GetByCodeAndPeriod(ctx, NekoPassCode, SubscriptionPeriodYear)
	require.NoError(t, err)
	require.Equal(t, yearly.ID, got.ID)
	_, err = subscriptions.GetByCodeAndPeriod(ctx, NekoPassCode, "week")
	require.ErrorIs(t, err, ErrSubscriptionNotExist)
	_, err = subscriptions.GetByCreemProductID(ctx, "prod_unknown")
	require.ErrorIs(t, err, ErrSubscriptionNotExist)
	user := User{Domain: "pass-owner"}
	require.NoError(t, database.Create(&user).Error)

	paid := time.Date(2026, time.January, 31, 0, 30, 0, 0, passCalendar)
	threeMonthsEnd := time.Date(2026, time.April, 30, 0, 30, 0, 0, passCalendar)
	twoYearsEnd := time.Date(2028, time.April, 30, 0, 30, 0, 0, passCalendar)
	require.NoError(t, userSubscriptions.Grant(ctx, user.ID, monthly, 3, "ord_month", paid))
	require.NoError(t, userSubscriptions.Grant(ctx, user.ID, monthly, 3, "ord_month", paid))
	require.NoError(t, userSubscriptions.Grant(ctx, user.ID, yearly, 2, "ord_year", paid.Add(time.Hour)))
	require.Error(t, userSubscriptions.Grant(ctx, user.ID, Subscription{Code: NekoPassCode, Period: "week"}, 1, "ord_week", paid))
	require.Error(t, userSubscriptions.Grant(ctx, user.ID, monthly, 0, "ord_zero", paid))
	require.Error(t, userSubscriptions.Grant(ctx, user.ID, monthly, -1, "ord_neg", paid))
	require.Error(t, userSubscriptions.Grant(ctx, user.ID, monthly, MaxSubscriptionGrantUnits+1, "ord_huge", paid))

	var periods []UserSubscription
	require.NoError(t, database.Order("starts_at").Find(&periods).Error)
	require.Len(t, periods, 2)
	require.Equal(t, monthly.ID, periods[0].SubscriptionID)
	require.WithinDuration(t, paid, periods[0].StartsAt, 0)
	require.WithinDuration(t, threeMonthsEnd, periods[0].EndsAt, 0)
	require.Equal(t, yearly.ID, periods[1].SubscriptionID)
	require.WithinDuration(t, threeMonthsEnd, periods[1].StartsAt, 0)
	require.WithinDuration(t, twoYearsEnd, periods[1].EndsAt, 0)

	windows, err := userSubscriptions.ListPeriodsByCreemOrderIDs(ctx, user.ID, []string{"ord_month", "ord_year", "ord_missing"})
	require.NoError(t, err)
	require.Len(t, windows, 2)
	require.WithinDuration(t, paid, windows["ord_month"].StartsAt, 0)
	require.WithinDuration(t, threeMonthsEnd, windows["ord_month"].EndsAt, 0)
	require.WithinDuration(t, threeMonthsEnd, windows["ord_year"].StartsAt, 0)
	require.WithinDuration(t, twoYearsEnd, windows["ord_year"].EndsAt, 0)

	emptyWindows, err := userSubscriptions.ListPeriodsByCreemOrderIDs(ctx, user.ID, nil)
	require.NoError(t, err)
	require.Empty(t, emptyWindows)

	otherUserWindows, err := userSubscriptions.ListPeriodsByCreemOrderIDs(ctx, user.ID+999, []string{"ord_month"})
	require.NoError(t, err)
	require.Empty(t, otherUserWindows)

	passFeatures := map[string]any{
		AvatarBadgeFeature: datatypes.JSON("true"),
		MaxImagesFeature:   datatypes.JSON("9"),
	}
	emptyFeatures := map[string]any{}
	for _, tt := range []struct {
		at   time.Time
		want map[string]any
	}{
		{paid.Add(-time.Second), emptyFeatures},
		{paid, passFeatures},
		{threeMonthsEnd, passFeatures},
		{twoYearsEnd.Add(-time.Second), passFeatures},
		{twoYearsEnd, emptyFeatures},
	} {
		features, err := subscriptionFeatures.ListForUser(ctx, user.ID, tt.at)
		require.NoError(t, err)
		require.Equal(t, tt.want, features, "at %v", tt.at)
	}

	// GetActivePeriod merges contiguous renewals and returns nil outside active spans.
	inactiveBefore, err := userSubscriptions.GetActivePeriod(ctx, user.ID, NekoPassCode, paid.Add(-time.Second))
	require.NoError(t, err)
	require.Nil(t, inactiveBefore)

	mergedActive, err := userSubscriptions.GetActivePeriod(ctx, user.ID, NekoPassCode, paid)
	require.NoError(t, err)
	require.NotNil(t, mergedActive)
	require.Equal(t, SubscriptionPeriodYear, mergedActive.Period)
	require.WithinDuration(t, paid, mergedActive.StartsAt, 0)
	require.WithinDuration(t, twoYearsEnd, mergedActive.EndsAt, 0)

	atBoundary, err := userSubscriptions.GetActivePeriod(ctx, user.ID, NekoPassCode, threeMonthsEnd)
	require.NoError(t, err)
	require.NotNil(t, atBoundary)
	require.Equal(t, SubscriptionPeriodYear, atBoundary.Period)
	require.WithinDuration(t, threeMonthsEnd, atBoundary.StartsAt, 0)
	require.WithinDuration(t, twoYearsEnd, atBoundary.EndsAt, 0)

	expiredAfter, err := userSubscriptions.GetActivePeriod(ctx, user.ID, NekoPassCode, twoYearsEnd)
	require.NoError(t, err)
	require.Nil(t, expiredAfter)

	require.NoError(t, database.Model(&monthly).Update("creem_product_id", "prod_test").Error)
	require.NoError(t, subscriptions.SeedNekoPass(ctx))

	updated, err := subscriptions.GetByCreemProductID(ctx, "prod_test")
	require.NoError(t, err)
	require.Equal(t, monthly.ID, updated.ID)
	require.False(t, updated.Enabled)
	plans, err = subscriptions.ListByCode(ctx, NekoPassCode)
	require.NoError(t, err)
	require.Len(t, plans, 2)
	features, err := subscriptionFeatures.ListForUser(ctx, user.ID, paid)
	require.NoError(t, err)
	require.Equal(t, passFeatures, features)

	refunds := NewSubscriptionRefundsStore(database)
	require.NoError(t, refunds.CreateIfNotExist(ctx, "ord_month"))
	require.NoError(t, refunds.CreateIfNotExist(ctx, "ord_month"))
	var refundCount int64
	require.NoError(t, database.Model(&SubscriptionRefund{}).Where("creem_order_id = ?", "ord_month").Count(&refundCount).Error)
	require.EqualValues(t, 1, refundCount)
	features, err = subscriptionFeatures.ListForUser(ctx, user.ID, paid)
	require.NoError(t, err)
	require.Empty(t, features)
	refundedGap, err := userSubscriptions.GetActivePeriod(ctx, user.ID, NekoPassCode, paid)
	require.NoError(t, err)
	require.Nil(t, refundedGap)
	features, err = subscriptionFeatures.ListForUser(ctx, user.ID, threeMonthsEnd)
	require.NoError(t, err)
	require.Equal(t, passFeatures, features)
	afterGap, err := userSubscriptions.GetActivePeriod(ctx, user.ID, NekoPassCode, threeMonthsEnd)
	require.NoError(t, err)
	require.NotNil(t, afterGap)
	require.WithinDuration(t, threeMonthsEnd, afterGap.StartsAt, 0)
	require.WithinDuration(t, twoYearsEnd, afterGap.EndsAt, 0)
}

func TestQuestionImageLimit(t *testing.T) {
	require.Equal(t, 1, QuestionImageLimit(nil))
	for _, tc := range []struct {
		value string
		want  int
	}{
		{"null", 1}, {"true", 1}, {"-1", 1}, {"2.5", 1}, {"3", 3}, {"99", 9},
	} {
		features := map[string]any{MaxImagesFeature: datatypes.JSON(tc.value)}
		require.Equal(t, tc.want, QuestionImageLimit(features), tc.value)
	}
}

func TestSubscriptionCanPurchase(t *testing.T) {
	for _, tt := range []struct {
		name, currency, creemCurrency, productID string
		period                                   SubscriptionPeriod
		priceCents, creemPriceCents              int64
		enabled, want                            bool
	}{
		{"available", "CNY", "", "prod_pass", SubscriptionPeriodMonth, 990, 0, true, true},
		{"available with separate Creem USD price", "CNY", "USD", "prod_pass", SubscriptionPeriodMonth, 990, 148, true, true},
		{"disabled", "CNY", "", "prod_pass", SubscriptionPeriodMonth, 990, 0, false, false},
		{"unlinked", "CNY", "", "", SubscriptionPeriodMonth, 990, 0, true, false},
		{"unsupported period", "CNY", "", "prod_pass", "week", 990, 0, true, false},
		{"nonpositive price", "CNY", "", "prod_pass", SubscriptionPeriodMonth, 0, 0, true, false},
		{"invalid currency", "???", "", "prod_pass", SubscriptionPeriodMonth, 990, 0, true, false},
		{"noncanonical currency", "cny", "", "prod_pass", SubscriptionPeriodMonth, 990, 0, true, false},
		{"missing Creem price with Creem currency set", "CNY", "USD", "prod_pass", SubscriptionPeriodMonth, 990, 0, true, false},
		{"missing Creem currency with Creem price set", "CNY", "", "prod_pass", SubscriptionPeriodMonth, 990, 148, true, false},
		{"invalid Creem currency", "CNY", "usd", "prod_pass", SubscriptionPeriodMonth, 990, 148, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plan := Subscription{
				Period: tt.period, PriceCents: tt.priceCents, Currency: tt.currency,
				CreemCurrency: tt.creemCurrency, CreemPriceCents: tt.creemPriceCents,
				Enabled: tt.enabled, CreemProductID: tt.productID,
			}
			require.Equal(t, tt.want, plan.CanPurchase())
		})
	}
}

func TestLinkCreemProduct(t *testing.T) {
	database, _ := newTestDB(t)
	subscriptions := NewSubscriptionsStore(database)
	ctx := context.Background()
	require.NoError(t, subscriptions.SeedNekoPass(ctx))

	monthly, err := subscriptions.GetByCodeAndPeriod(ctx, NekoPassCode, SubscriptionPeriodMonth)
	require.NoError(t, err)

	require.Error(t, subscriptions.LinkCreemProduct(ctx, monthly.ID, LinkCreemProductOptions{Currency: "USD", PriceCents: 148}))
	require.Error(t, subscriptions.LinkCreemProduct(ctx, monthly.ID, LinkCreemProductOptions{ProductID: "prod_m", Currency: "usd", PriceCents: 148}))
	require.ErrorIs(t, subscriptions.LinkCreemProduct(ctx, 999999, LinkCreemProductOptions{ProductID: "prod_m", Currency: "USD", PriceCents: 148}), ErrSubscriptionNotExist)

	require.NoError(t, subscriptions.LinkCreemProduct(ctx, monthly.ID, LinkCreemProductOptions{
		ProductID: "prod_month", Currency: "USD", PriceCents: 148, Enable: false,
	}))

	linked, err := subscriptions.GetByCodeAndPeriod(ctx, NekoPassCode, SubscriptionPeriodMonth)
	require.NoError(t, err)
	require.Equal(t, "prod_month", linked.CreemProductID)
	require.Equal(t, "USD", linked.CreemCurrency)
	require.Equal(t, int64(148), linked.CreemPriceCents)
	require.Equal(t, "CNY", linked.Currency)
	require.Equal(t, int64(990), linked.PriceCents)
	require.False(t, linked.Enabled)

	cur, cents := linked.ExpectedCreemPrice()
	require.Equal(t, "USD", cur)
	require.Equal(t, int64(148), cents)

	require.NoError(t, subscriptions.LinkCreemProduct(ctx, monthly.ID, LinkCreemProductOptions{
		ProductID: "prod_month", Currency: "USD", PriceCents: 148, Enable: true,
	}))

	enabled, err := subscriptions.GetByCodeAndPeriod(ctx, NekoPassCode, SubscriptionPeriodMonth)
	require.NoError(t, err)
	require.True(t, enabled.Enabled)
	require.True(t, enabled.CanPurchase())
}
