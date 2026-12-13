package db

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSubscriptionOrdersLifecycle(t *testing.T) {
	database, _ := newTestDB(t)
	subscriptions := NewSubscriptionsStore(database)
	orders := NewSubscriptionOrdersStore(database)
	refunds := NewSubscriptionRefundsStore(database)
	ctx := context.Background()

	require.NoError(t, subscriptions.SeedNekoPass(ctx))
	monthly, err := subscriptions.GetByCodeAndPeriod(ctx, NekoPassCode, SubscriptionPeriodMonth)
	require.NoError(t, err)

	user := User{Domain: "order-owner"}
	require.NoError(t, database.Create(&user).Error)

	now := time.Date(2026, time.December, 13, 10, 0, 0, 0, time.UTC)

	// Validation errors.
	_, err = orders.Create(ctx, CreateSubscriptionOrderOptions{UserID: user.ID, SubscriptionID: monthly.ID})
	require.Error(t, err)
	_, err = orders.Create(ctx, CreateSubscriptionOrderOptions{UserID: user.ID, SubscriptionID: monthly.ID, RequestID: "ord_bad", Units: 0})
	require.Error(t, err)

	// Multiple pending orders for the same user with NULL creem_order_id must coexist.
	first, err := orders.Create(ctx, CreateSubscriptionOrderOptions{
		UserID: user.ID, SubscriptionID: monthly.ID, PlanCode: NekoPassCode, Period: SubscriptionPeriodMonth,
		Units: 1, RequestID: "ord_stale", CreemCheckoutID: "ch_stale", CheckoutURL: "https://checkout.creem.io/stale",
		Currency: "CNY", AmountCents: 990, CreemCurrency: "USD", CreemAmountCents: 148,
		ExpiresAt: now.Add(-time.Minute),
	})
	require.NoError(t, err)

	second, err := orders.Create(ctx, CreateSubscriptionOrderOptions{
		UserID: user.ID, SubscriptionID: monthly.ID, PlanCode: NekoPassCode, Period: SubscriptionPeriodMonth,
		Units: 3, RequestID: "ord_active", CreemCheckoutID: "ch_active", CheckoutURL: "https://checkout.creem.io/active",
		Currency: "CNY", AmountCents: 2970, CreemCurrency: "USD", CreemAmountCents: 444,
		ExpiresAt: now.Add(SubscriptionOrderTTL),
	})
	require.NoError(t, err)

	// ListByUser marks stale pending orders expired and returns newest first.
	listed, err := orders.ListByUser(ctx, user.ID, now, 20)
	require.NoError(t, err)
	require.Len(t, listed, 2)
	require.Equal(t, second.RequestID, listed[0].RequestID)
	require.Equal(t, SubscriptionOrderStatusPending, listed[0].Status)
	require.Equal(t, first.RequestID, listed[1].RequestID)
	require.Equal(t, SubscriptionOrderStatusExpired, listed[1].Status)

	// MarkPaid matches the pending order by request ID and updates status to paid.
	paidAt := now.Add(5 * time.Minute)
	paidOpts := MarkSubscriptionOrderPaidOptions{
		UserID: user.ID, SubscriptionID: monthly.ID, PlanCode: NekoPassCode, Period: SubscriptionPeriodMonth,
		Units: 3, RequestID: "ord_active", CreemCheckoutID: "ch_active", CreemOrderID: "creem_ord_1",
		Currency: "CNY", AmountCents: 2970, CreemCurrency: "USD", CreemAmountCents: 444, PaidAt: paidAt,
	}
	require.NoError(t, orders.MarkPaid(ctx, paidOpts))
	require.NoError(t, orders.MarkPaid(ctx, paidOpts)) // idempotent

	got, err := orders.GetByUserAndRequestID(ctx, user.ID, "ord_active")
	require.NoError(t, err)
	require.Equal(t, SubscriptionOrderStatusPaid, got.Status)
	require.Equal(t, "creem_ord_1", got.CreemOrderID)
	require.NotNil(t, got.PaidAt)
	require.WithinDuration(t, paidAt, *got.PaidAt, time.Second)

	// MarkExpired must not overwrite an already-paid order.
	require.NoError(t, orders.MarkExpired(ctx, got.ID))
	got, err = orders.GetByUserAndRequestID(ctx, user.ID, "ord_active")
	require.NoError(t, err)
	require.Equal(t, SubscriptionOrderStatusPaid, got.Status)

	// MarkRefunded transitions the paid order to refunded.
	refundedAt := now.Add(time.Hour)
	require.NoError(t, orders.MarkRefunded(ctx, "creem_ord_1", refundedAt))
	got, err = orders.GetByUserAndRequestID(ctx, user.ID, "ord_active")
	require.NoError(t, err)
	require.Equal(t, SubscriptionOrderStatusRefunded, got.Status)
	require.NotNil(t, got.RefundedAt)

	// MarkPaid without a pre-existing pending order inserts a paid row (or refunded if refund arrived first).
	require.NoError(t, refunds.CreateIfNotExist(ctx, "creem_ord_refund_first"))
	require.NoError(t, orders.MarkPaid(ctx, MarkSubscriptionOrderPaidOptions{
		UserID: user.ID, SubscriptionID: monthly.ID, PlanCode: NekoPassCode, Period: SubscriptionPeriodMonth,
		Units: 1, CreemOrderID: "creem_ord_refund_first", Currency: "CNY", AmountCents: 990,
		CreemCurrency: "USD", CreemAmountCents: 148, PaidAt: paidAt,
	}))

	refundFirst, err := orders.GetByUserAndRequestID(ctx, user.ID, "creem_ord_refund_first")
	require.NoError(t, err)
	require.Equal(t, SubscriptionOrderStatusRefunded, refundFirst.Status)

	// Unknown order returns ErrSubscriptionOrderNotExist.
	_, err = orders.GetByUserAndRequestID(ctx, user.ID, "missing")
	require.ErrorIs(t, err, ErrSubscriptionOrderNotExist)
}

func TestSubscriptionOrdersCancelAndHide(t *testing.T) {
	database, _ := newTestDB(t)
	subscriptions := NewSubscriptionsStore(database)
	orders := NewSubscriptionOrdersStore(database)
	ctx := context.Background()

	require.NoError(t, subscriptions.SeedNekoPass(ctx))
	monthly, err := subscriptions.GetByCodeAndPeriod(ctx, NekoPassCode, SubscriptionPeriodMonth)
	require.NoError(t, err)

	user := User{Domain: "cancel-owner"}
	require.NoError(t, database.Create(&user).Error)

	now := time.Date(2026, time.December, 13, 12, 0, 0, 0, time.UTC)

	pending, err := orders.Create(ctx, CreateSubscriptionOrderOptions{
		UserID: user.ID, SubscriptionID: monthly.ID, PlanCode: NekoPassCode, Period: SubscriptionPeriodMonth,
		Units: 2, RequestID: "ord_cancelable", CreemCheckoutID: "ch_cancelable", CheckoutURL: "https://checkout.creem.io/c",
		Currency: "CNY", AmountCents: 1980, CreemCurrency: "USD", CreemAmountCents: 296,
		ExpiresAt: now.Add(SubscriptionOrderTTL),
	})
	require.NoError(t, err)

	stale, err := orders.Create(ctx, CreateSubscriptionOrderOptions{
		UserID: user.ID, SubscriptionID: monthly.ID, PlanCode: NekoPassCode, Period: SubscriptionPeriodMonth,
		Units: 1, RequestID: "ord_expired", CreemCheckoutID: "ch_expired", CheckoutURL: "https://checkout.creem.io/e",
		Currency: "CNY", AmountCents: 990, CreemCurrency: "USD", CreemAmountCents: 148,
		ExpiresAt: now.Add(-time.Minute),
	})
	require.NoError(t, err)

	// Only canceled orders can be hidden; pending and expired orders cannot.
	require.ErrorIs(t, orders.Hide(ctx, user.ID, pending.RequestID, now), ErrSubscriptionOrderCannotHide)
	require.ErrorIs(t, orders.Hide(ctx, user.ID, stale.RequestID, now), ErrSubscriptionOrderCannotHide)

	// Expired pending orders cannot be canceled.
	_, err = orders.Cancel(ctx, user.ID, stale.RequestID, now)
	require.ErrorIs(t, err, ErrSubscriptionOrderCannotCancel)

	// Active pending orders can be canceled once.
	cancelTime := now.Add(2 * time.Minute)
	canceled, err := orders.Cancel(ctx, user.ID, pending.RequestID, cancelTime)
	require.NoError(t, err)
	require.Equal(t, SubscriptionOrderStatusCanceled, canceled.Status)
	require.NotNil(t, canceled.CanceledAt)
	require.WithinDuration(t, cancelTime, *canceled.CanceledAt, time.Second)

	_, err = orders.Cancel(ctx, user.ID, pending.RequestID, cancelTime)
	require.ErrorIs(t, err, ErrSubscriptionOrderCannotCancel)

	// Hiding a canceled order removes it from user-facing queries while keeping the DB row intact.
	hideTime := now.Add(3 * time.Minute)
	require.NoError(t, orders.Hide(ctx, user.ID, pending.RequestID, hideTime))
	require.ErrorIs(t, orders.Hide(ctx, user.ID, pending.RequestID, hideTime), ErrSubscriptionOrderNotExist)

	_, err = orders.GetByUserAndRequestID(ctx, user.ID, pending.RequestID)
	require.ErrorIs(t, err, ErrSubscriptionOrderNotExist)

	listed, err := orders.ListByUser(ctx, user.ID, hideTime, 20)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.Equal(t, stale.RequestID, listed[0].RequestID)

	var persisted SubscriptionOrder
	require.NoError(t, database.Where("request_id = ?", pending.RequestID).Take(&persisted).Error)
	require.Equal(t, SubscriptionOrderStatusCanceled, persisted.Status)
	require.NotNil(t, persisted.HiddenAt)
	require.WithinDuration(t, hideTime, *persisted.HiddenAt, time.Second)

	// A late payment webhook on a canceled and hidden order reconciles it to paid and restores visibility.
	paidAt := now.Add(10 * time.Minute)
	require.NoError(t, orders.MarkPaid(ctx, MarkSubscriptionOrderPaidOptions{
		UserID: user.ID, SubscriptionID: monthly.ID, PlanCode: NekoPassCode, Period: SubscriptionPeriodMonth,
		Units: 2, RequestID: pending.RequestID, CreemCheckoutID: "ch_cancelable", CreemOrderID: "creem_ord_late",
		Currency: "CNY", AmountCents: 1980, CreemCurrency: "USD", CreemAmountCents: 296, PaidAt: paidAt,
	}))

	restored, err := orders.GetByUserAndRequestID(ctx, user.ID, pending.RequestID)
	require.NoError(t, err)
	require.Equal(t, SubscriptionOrderStatusPaid, restored.Status)
	require.Nil(t, restored.CanceledAt)
	require.Nil(t, restored.HiddenAt)
	require.NotNil(t, restored.PaidAt)
}
