package db

import (
	"context"
	"encoding/json"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	AvatarBadgeFeature = "avatar_badge"
	MaxImagesFeature   = "max_images"
	MaxQuestionImages  = 9
)

// QuestionImageLimit applies to the sender of a question or answer.
func QuestionImageLimit(features map[string]any) int {
	value, ok := features[MaxImagesFeature].(datatypes.JSON)
	var limit int
	if !ok || json.Unmarshal(value, &limit) != nil || limit < 1 {
		return 1
	}
	return min(limit, MaxQuestionImages)
}

var SubscriptionFeatures SubscriptionFeaturesStore

type SubscriptionFeaturesStore interface {
	CreateIfNotExist(ctx context.Context, feature SubscriptionFeature) error
	ListForUser(ctx context.Context, userID uint, now time.Time) (map[string]any, error)
}

func NewSubscriptionFeaturesStore(db *gorm.DB) SubscriptionFeaturesStore {
	return &subscriptionFeatures{db}
}

type subscriptionFeatures struct {
	*gorm.DB
}

type SubscriptionFeature struct {
	SubscriptionID uint           `gorm:"primaryKey;autoIncrement:false"`
	FeatureKey     string         `gorm:"primaryKey;size:64"`
	Value          datatypes.JSON `gorm:"not null"`
}

func (db *subscriptionFeatures) CreateIfNotExist(ctx context.Context, feature SubscriptionFeature) error {
	return db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&feature).Error
}

func (db *subscriptionFeatures) ListForUser(ctx context.Context, userID uint, now time.Time) (map[string]any, error) {
	var rows []SubscriptionFeature
	err := db.WithContext(ctx).Model(&UserSubscription{}).
		Select("subscription_features.*").
		Joins("JOIN subscription_features ON subscription_features.subscription_id = user_subscriptions.subscription_id").
		Where("user_subscriptions.user_id = ?", userID).
		Where("user_subscriptions.starts_at <= ? AND user_subscriptions.ends_at > ?", now, now).
		Scopes(excludeRefundedSubscriptions).
		Order("user_subscriptions.starts_at DESC, user_subscriptions.id DESC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	features := make(map[string]any, len(rows))
	for _, row := range rows {
		// The latest active period takes precedence when plans share a feature key.
		if _, exists := features[row.FeatureKey]; !exists {
			features[row.FeatureKey] = row.Value
		}
	}
	return features, nil
}
