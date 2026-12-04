// Copyright 2026 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package db

import (
	"context"

	"github.com/cockroachdb/errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var SubscriptionRefunds SubscriptionRefundsStore

var _ SubscriptionRefundsStore = (*subscriptionRefunds)(nil)

type SubscriptionRefundsStore interface {
	// CreateIfNotExist records a full refund for the given Creem order.
	CreateIfNotExist(ctx context.Context, orderID string) error
}

func NewSubscriptionRefundsStore(db *gorm.DB) SubscriptionRefundsStore {
	return &subscriptionRefunds{db}
}

type subscriptionRefunds struct {
	*gorm.DB
}

// SubscriptionRefund records a full refund even when it arrives before checkout completion.
type SubscriptionRefund struct {
	CreemOrderID string `gorm:"size:128;primaryKey"`
}

func (db *subscriptionRefunds) CreateIfNotExist(ctx context.Context, orderID string) error {
	refund := SubscriptionRefund{CreemOrderID: orderID}
	if err := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&refund).Error; err != nil {
		return errors.Wrap(err, "create subscription refund")
	}
	return nil
}

func excludeRefundedSubscriptions(query *gorm.DB) *gorm.DB {
	return query.Where(`NOT EXISTS (
		SELECT 1 FROM subscription_refunds WHERE subscription_refunds.creem_order_id = user_subscriptions.creem_order_id
	)`)
}
