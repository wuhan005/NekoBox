// Copyright 2026 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package db

import (
	"context"
	"time"

	"github.com/cockroachdb/errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SubscriptionOrderStatus string

const (
	SubscriptionOrderStatusPending  SubscriptionOrderStatus = "pending"
	SubscriptionOrderStatusPaid     SubscriptionOrderStatus = "paid"
	SubscriptionOrderStatusCanceled SubscriptionOrderStatus = "canceled"
	SubscriptionOrderStatusExpired  SubscriptionOrderStatus = "expired"
	SubscriptionOrderStatusRefunded SubscriptionOrderStatus = "refunded"
)

const SubscriptionOrderTTL = 24 * time.Hour

var SubscriptionOrders SubscriptionOrdersStore

var (
	ErrSubscriptionOrderNotExist     = errors.New("subscription order does not exist")
	ErrSubscriptionOrderCannotCancel = errors.New("only pending subscription orders can be canceled")
	ErrSubscriptionOrderCannotHide   = errors.New("only canceled subscription orders can be hidden")
)

type SubscriptionOrdersStore interface {
	// Create records a pending checkout attempt for a user.
	Create(ctx context.Context, opts CreateSubscriptionOrderOptions) (*SubscriptionOrder, error)
	// ListByUser marks stale pending orders expired and returns the user's visible orders, newest first.
	ListByUser(ctx context.Context, userID uint, now time.Time, limit int) ([]SubscriptionOrder, error)
	// GetByUserAndRequestID returns a single visible order belonging to the given user by request ID.
	GetByUserAndRequestID(ctx context.Context, userID uint, requestID string) (SubscriptionOrder, error)
	// Cancel transitions a pending, unexpired order belonging to the user to canceled.
	Cancel(ctx context.Context, userID uint, requestID string, now time.Time) (SubscriptionOrder, error)
	// Hide hides a canceled order from the user's view while keeping the database record intact.
	Hide(ctx context.Context, userID uint, requestID string, now time.Time) error
	// MarkPaid records a completed Creem order on a matching checkout attempt or creates a paid record if none exists.
	MarkPaid(ctx context.Context, opts MarkSubscriptionOrderPaidOptions) error
	// MarkExpired transitions a pending order to expired.
	MarkExpired(ctx context.Context, id uint) error
	// MarkRefunded marks the order linked to the given Creem order ID as refunded.
	MarkRefunded(ctx context.Context, creemOrderID string, refundedAt time.Time) error
}

func NewSubscriptionOrdersStore(db *gorm.DB) SubscriptionOrdersStore {
	return &subscriptionOrders{db}
}

type subscriptionOrders struct {
	*gorm.DB
}

// SubscriptionOrder tracks each checkout attempt and its payment lifecycle (pending, paid, canceled, expired, or refunded).
// HiddenAt marks when the user hid a canceled order from their purchase history; the database row is preserved.
type SubscriptionOrder struct {
	gorm.Model

	UserID           uint                    `gorm:"not null;index:idx_subscription_orders_user_created"`
	SubscriptionID   uint                    `gorm:"not null;index"`
	PlanCode         string                  `gorm:"size:64;not null"`
	Period           SubscriptionPeriod      `gorm:"size:16;not null"`
	Units            int                     `gorm:"not null;default:1"`
	RequestID        string                  `gorm:"size:64;not null;uniqueIndex"`
	CreemCheckoutID  string                  `gorm:"size:128;uniqueIndex;default:null"`
	CreemOrderID     string                  `gorm:"size:128;uniqueIndex;default:null"`
	CheckoutURL      string                  `gorm:"size:512;not null;default:''"`
	Status           SubscriptionOrderStatus `gorm:"size:16;not null;index"`
	Currency         string                  `gorm:"size:3;not null;default:''"`
	AmountCents      int64                   `gorm:"not null;default:0"`
	CreemCurrency    string                  `gorm:"size:3;not null;default:''"`
	CreemAmountCents int64                   `gorm:"not null;default:0"`
	ExpiresAt        time.Time               `gorm:"not null"`
	PaidAt           *time.Time
	CanceledAt       *time.Time
	RefundedAt       *time.Time
	HiddenAt         *time.Time `gorm:"index"`
}

// EffectiveStatus returns expired for unpaid pending orders past ExpiresAt.
func (o SubscriptionOrder) EffectiveStatus(now time.Time) SubscriptionOrderStatus {
	if o.Status == SubscriptionOrderStatusPending && !o.ExpiresAt.IsZero() && !now.Before(o.ExpiresAt) {
		return SubscriptionOrderStatusExpired
	}

	return o.Status
}

type CreateSubscriptionOrderOptions struct {
	UserID           uint
	SubscriptionID   uint
	PlanCode         string
	Period           SubscriptionPeriod
	Units            int
	RequestID        string
	CreemCheckoutID  string
	CheckoutURL      string
	Currency         string
	AmountCents      int64
	CreemCurrency    string
	CreemAmountCents int64
	ExpiresAt        time.Time
}

func (db *subscriptionOrders) Create(ctx context.Context, opts CreateSubscriptionOrderOptions) (*SubscriptionOrder, error) {
	if opts.UserID == 0 || opts.SubscriptionID == 0 || opts.RequestID == "" {
		return nil, errors.New("user ID, subscription ID, and request ID are required")
	}

	if opts.Units <= 0 {
		return nil, errors.Errorf("invalid order units %d", opts.Units)
	}

	order := &SubscriptionOrder{
		UserID:           opts.UserID,
		SubscriptionID:   opts.SubscriptionID,
		PlanCode:         opts.PlanCode,
		Period:           opts.Period,
		Units:            opts.Units,
		RequestID:        opts.RequestID,
		CreemCheckoutID:  opts.CreemCheckoutID,
		CheckoutURL:      opts.CheckoutURL,
		Status:           SubscriptionOrderStatusPending,
		Currency:         opts.Currency,
		AmountCents:      opts.AmountCents,
		CreemCurrency:    opts.CreemCurrency,
		CreemAmountCents: opts.CreemAmountCents,
		ExpiresAt:        opts.ExpiresAt.UTC(),
	}

	if err := db.WithContext(ctx).Create(order).Error; err != nil {
		return nil, errors.Wrap(err, "create subscription order")
	}

	return order, nil
}

func (db *subscriptionOrders) ListByUser(ctx context.Context, userID uint, now time.Time, limit int) ([]SubscriptionOrder, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	tx := db.WithContext(ctx)

	if err := tx.Model(&SubscriptionOrder{}).
		Where("user_id = ? AND status = ? AND expires_at <= ?", userID, SubscriptionOrderStatusPending, now.UTC()).
		Update("status", SubscriptionOrderStatusExpired).Error; err != nil {
		return nil, errors.Wrap(err, "expire stale subscription orders")
	}

	var orders []SubscriptionOrder
	if err := tx.Where("user_id = ? AND hidden_at IS NULL", userID).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&orders).Error; err != nil {
		return nil, errors.Wrap(err, "list subscription orders")
	}

	return orders, nil
}

func (db *subscriptionOrders) GetByUserAndRequestID(ctx context.Context, userID uint, requestID string) (SubscriptionOrder, error) {
	var order SubscriptionOrder
	err := db.WithContext(ctx).
		Where("user_id = ? AND request_id = ? AND hidden_at IS NULL", userID, requestID).
		Take(&order).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return SubscriptionOrder{}, ErrSubscriptionOrderNotExist
	}

	if err != nil {
		return SubscriptionOrder{}, errors.Wrap(err, "get subscription order")
	}

	return order, nil
}

func (db *subscriptionOrders) Cancel(ctx context.Context, userID uint, requestID string, now time.Time) (SubscriptionOrder, error) {
	var canceled SubscriptionOrder

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize order state transitions for the same user (matching MarkPaid).
		var user User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Take(&user, userID).Error; err != nil {
			return err
		}

		var order SubscriptionOrder
		err := tx.Where("user_id = ? AND request_id = ? AND hidden_at IS NULL", userID, requestID).Take(&order).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrSubscriptionOrderNotExist
		}
		if err != nil {
			return errors.Wrap(err, "get subscription order")
		}

		if order.EffectiveStatus(now) != SubscriptionOrderStatusPending {
			return ErrSubscriptionOrderCannotCancel
		}

		canceledAt := now.UTC()
		result := tx.Model(&SubscriptionOrder{}).
			Where("id = ? AND status = ?", order.ID, SubscriptionOrderStatusPending).
			Updates(map[string]any{
				"status":      SubscriptionOrderStatusCanceled,
				"canceled_at": canceledAt,
			})
		if result.Error != nil {
			return errors.Wrap(result.Error, "cancel subscription order")
		}

		if result.RowsAffected == 0 {
			return ErrSubscriptionOrderCannotCancel
		}

		order.Status = SubscriptionOrderStatusCanceled
		order.CanceledAt = &canceledAt
		canceled = order
		return nil
	})
	if err != nil {
		return SubscriptionOrder{}, err
	}

	return canceled, nil
}

func (db *subscriptionOrders) Hide(ctx context.Context, userID uint, requestID string, now time.Time) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize order visibility changes for the same user (matching MarkPaid).
		var user User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Take(&user, userID).Error; err != nil {
			return err
		}

		var order SubscriptionOrder
		err := tx.Where("user_id = ? AND request_id = ? AND hidden_at IS NULL", userID, requestID).Take(&order).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrSubscriptionOrderNotExist
		}
		if err != nil {
			return errors.Wrap(err, "get subscription order")
		}

		if order.Status != SubscriptionOrderStatusCanceled {
			return ErrSubscriptionOrderCannotHide
		}

		hiddenAt := now.UTC()
		result := tx.Model(&SubscriptionOrder{}).
			Where("id = ? AND status = ? AND hidden_at IS NULL", order.ID, SubscriptionOrderStatusCanceled).
			Update("hidden_at", hiddenAt)
		if result.Error != nil {
			return errors.Wrap(result.Error, "hide subscription order")
		}

		if result.RowsAffected == 0 {
			return ErrSubscriptionOrderCannotHide
		}

		return nil
	})
}

type MarkSubscriptionOrderPaidOptions struct {
	UserID           uint
	SubscriptionID   uint
	PlanCode         string
	Period           SubscriptionPeriod
	Units            int
	RequestID        string
	CreemCheckoutID  string
	CreemOrderID     string
	Currency         string
	AmountCents      int64
	CreemCurrency    string
	CreemAmountCents int64
	PaidAt           time.Time
}

func (db *subscriptionOrders) MarkPaid(ctx context.Context, opts MarkSubscriptionOrderPaidOptions) error {
	if opts.UserID == 0 || opts.SubscriptionID == 0 || opts.CreemOrderID == "" {
		return errors.New("user ID, subscription ID, and Creem order ID are required")
	}

	if opts.Units <= 0 {
		return errors.Errorf("invalid order units %d", opts.Units)
	}

	paidAt := opts.PaidAt.UTC()

	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize order state transitions for the same user (matching UserSubscriptions.Grant).
		var user User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Take(&user, opts.UserID).Error; err != nil {
			return err
		}

		var existingByOrder SubscriptionOrder
		err := tx.Where("creem_order_id = ?", opts.CreemOrderID).Take(&existingByOrder).Error
		if err == nil {
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.Wrap(err, "lookup subscription order by Creem order ID")
		}

		var refundCount int64
		if err := tx.Model(&SubscriptionRefund{}).Where("creem_order_id = ?", opts.CreemOrderID).Count(&refundCount).Error; err != nil {
			return errors.Wrap(err, "check subscription refund")
		}

		targetStatus := SubscriptionOrderStatusPaid
		var refundedAt *time.Time
		if refundCount > 0 {
			targetStatus = SubscriptionOrderStatusRefunded
			now := time.Now().UTC()
			refundedAt = &now
		}

		matched, found, err := findUnpaidOrder(tx, opts)
		if err != nil {
			return err
		}

		if found {
			updates := map[string]any{
				"status":             targetStatus,
				"creem_order_id":     opts.CreemOrderID,
				"units":              opts.Units,
				"currency":           opts.Currency,
				"amount_cents":       opts.AmountCents,
				"creem_currency":     opts.CreemCurrency,
				"creem_amount_cents": opts.CreemAmountCents,
				"paid_at":            paidAt,
				"canceled_at":        nil,
				"hidden_at":          nil,
			}
			if opts.CreemCheckoutID != "" && matched.CreemCheckoutID == "" {
				updates["creem_checkout_id"] = opts.CreemCheckoutID
			}
			if refundedAt != nil {
				updates["refunded_at"] = *refundedAt
			}

			if err := tx.Model(&SubscriptionOrder{}).Where("id = ?", matched.ID).Updates(updates).Error; err != nil {
				return errors.Wrap(err, "mark subscription order paid")
			}

			return nil
		}

		requestID := opts.RequestID
		if requestID == "" {
			requestID = opts.CreemOrderID
		}

		order := SubscriptionOrder{
			UserID:           opts.UserID,
			SubscriptionID:   opts.SubscriptionID,
			PlanCode:         opts.PlanCode,
			Period:           opts.Period,
			Units:            opts.Units,
			RequestID:        requestID,
			CreemCheckoutID:  opts.CreemCheckoutID,
			CreemOrderID:     opts.CreemOrderID,
			Status:           targetStatus,
			Currency:         opts.Currency,
			AmountCents:      opts.AmountCents,
			CreemCurrency:    opts.CreemCurrency,
			CreemAmountCents: opts.CreemAmountCents,
			ExpiresAt:        paidAt,
			PaidAt:           &paidAt,
			RefundedAt:       refundedAt,
		}

		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&order).Error; err != nil {
			return errors.Wrap(err, "insert paid subscription order")
		}

		return nil
	})
}

func findUnpaidOrder(tx *gorm.DB, opts MarkSubscriptionOrderPaidOptions) (SubscriptionOrder, bool, error) {
	if opts.RequestID != "" {
		var order SubscriptionOrder
		err := tx.Where("user_id = ? AND subscription_id = ? AND request_id = ? AND creem_order_id IS NULL",
			opts.UserID, opts.SubscriptionID, opts.RequestID).Take(&order).Error
		if err == nil {
			return order, true, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return SubscriptionOrder{}, false, errors.Wrap(err, "lookup subscription order by request ID")
		}
	}

	if opts.CreemCheckoutID != "" {
		var order SubscriptionOrder
		err := tx.Where("user_id = ? AND subscription_id = ? AND creem_checkout_id = ? AND creem_order_id IS NULL",
			opts.UserID, opts.SubscriptionID, opts.CreemCheckoutID).Take(&order).Error
		if err == nil {
			return order, true, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return SubscriptionOrder{}, false, errors.Wrap(err, "lookup subscription order by Creem checkout ID")
		}
	}

	return SubscriptionOrder{}, false, nil
}

func (db *subscriptionOrders) MarkExpired(ctx context.Context, id uint) error {
	if err := db.WithContext(ctx).Model(&SubscriptionOrder{}).
		Where("id = ? AND status = ?", id, SubscriptionOrderStatusPending).
		Update("status", SubscriptionOrderStatusExpired).Error; err != nil {
		return errors.Wrap(err, "mark subscription order expired")
	}

	return nil
}

func (db *subscriptionOrders) MarkRefunded(ctx context.Context, creemOrderID string, refundedAt time.Time) error {
	if creemOrderID == "" {
		return nil
	}

	if err := db.WithContext(ctx).Model(&SubscriptionOrder{}).
		Where("creem_order_id = ? AND status <> ?", creemOrderID, SubscriptionOrderStatusRefunded).
		Updates(map[string]any{
			"status":      SubscriptionOrderStatusRefunded,
			"refunded_at": refundedAt.UTC(),
		}).Error; err != nil {
		return errors.Wrap(err, "mark subscription order refunded")
	}

	return nil
}
