package db

import (
	"context"
	"time"

	"github.com/cockroachdb/errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const MaxSubscriptionGrantUnits = 1000

var UserSubscriptions UserSubscriptionsStore

type UserSubscriptionsStore interface {
	// Grant adds units billing periods after the latest period that has not been refunded for any plan sharing its code.
	Grant(ctx context.Context, userID uint, plan Subscription, units int, orderID string, paidAt time.Time) error
}

func NewUserSubscriptionsStore(db *gorm.DB) UserSubscriptionsStore {
	return &userSubscriptions{db}
}

type userSubscriptions struct {
	*gorm.DB
}

var passCalendar = time.FixedZone("UTC+8", 8*60*60)

type UserSubscription struct {
	gorm.Model

	UserID         uint      `gorm:"not null;index:idx_user_subscription_period"`
	SubscriptionID uint      `gorm:"not null;index:idx_user_subscription_period"`
	StartsAt       time.Time `gorm:"not null"`
	EndsAt         time.Time `gorm:"not null;index:idx_user_subscription_period"`
	CreemOrderID   string    `gorm:"size:128;not null;uniqueIndex"`
}

func (db *userSubscriptions) Grant(ctx context.Context, userID uint, plan Subscription, units int, orderID string, paidAt time.Time) error {
	periodMonths := plan.Period.Months()
	if periodMonths <= 0 {
		return errors.Errorf("unknown subscription period %q", plan.Period)
	}
	if units <= 0 || units > MaxSubscriptionGrantUnits {
		return errors.Errorf("invalid subscription units %d", units)
	}
	months := periodMonths * units

	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize purchases for the same user before reading the latest period.
		var user User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Take(&user, userID).Error; err != nil {
			return err
		}
		var latest UserSubscription
		if err := tx.Model(&UserSubscription{}).
			Select("user_subscriptions.ends_at").
			Joins("JOIN subscriptions ON subscriptions.id = user_subscriptions.subscription_id").
			Where("user_subscriptions.user_id = ? AND subscriptions.code = ?", userID, plan.Code).
			Scopes(excludeRefundedSubscriptions).
			Order("user_subscriptions.ends_at DESC").Limit(1).Scan(&latest).Error; err != nil {
			return err
		}

		startsAt := paidAt.In(passCalendar)
		if latest.EndsAt.After(startsAt) {
			startsAt = latest.EndsAt.In(passCalendar)
		}
		endsAt := startsAt.AddDate(0, months, 0)
		// Clamp dates like January 31 to the last day of the target month.
		if endsAt.Day() < startsAt.Day() {
			endsAt = endsAt.AddDate(0, 0, -endsAt.Day())
		}

		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "creem_order_id"}},
			DoNothing: true,
		}).Create(&UserSubscription{
			UserID: userID, SubscriptionID: plan.ID, CreemOrderID: orderID,
			StartsAt: startsAt.UTC(), EndsAt: endsAt.UTC(),
		}).Error
	})
}
