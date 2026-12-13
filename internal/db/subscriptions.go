package db

import (
	"context"
	"slices"
	"strconv"

	"github.com/cockroachdb/errors"
	"golang.org/x/text/currency"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const NekoPassCode = "neko_pass"

type SubscriptionPeriod string

const (
	SubscriptionPeriodMonth SubscriptionPeriod = "month"
	SubscriptionPeriodYear  SubscriptionPeriod = "year"
)

// Months returns the length of the period in months, or 0 if the period is unknown.
func (p SubscriptionPeriod) Months() int {
	switch p {
	case SubscriptionPeriodMonth:
		return 1
	case SubscriptionPeriodYear:
		return 12
	default:
		return 0
	}
}

// MaxUnits returns the maximum quantity that can be purchased in one checkout for the period, or 0 if unknown.
func (p SubscriptionPeriod) MaxUnits() int {
	switch p {
	case SubscriptionPeriodMonth:
		return 12
	case SubscriptionPeriodYear:
		return 1
	default:
		return 0
	}
}

var Subscriptions SubscriptionsStore

var ErrSubscriptionNotExist = errors.New("subscription does not exist")

type SubscriptionsStore interface {
	// SeedNekoPass creates the monthly and yearly NekoPass plans with their features, leaving existing ones untouched.
	SeedNekoPass(ctx context.Context) error
	// ListByCode returns the plans of every billing period sharing the code, shortest period first.
	ListByCode(ctx context.Context, code string) ([]Subscription, error)
	// GetByID returns the plan with the given ID, or ErrSubscriptionNotExist if it does not exist.
	GetByID(ctx context.Context, id uint) (Subscription, error)
	// GetByCodeAndPeriod returns the plan with the given code and billing period, or ErrSubscriptionNotExist if it does not exist.
	GetByCodeAndPeriod(ctx context.Context, code string, period SubscriptionPeriod) (Subscription, error)
	// GetByCreemProductID returns the plan linked to the given Creem product, or ErrSubscriptionNotExist if it does not exist.
	GetByCreemProductID(ctx context.Context, productID string) (Subscription, error)
	// LinkCreemProduct binds a Creem product and its settlement price to the subscription, optionally enabling it.
	LinkCreemProduct(ctx context.Context, id uint, opts LinkCreemProductOptions) error
}

func NewSubscriptionsStore(db *gorm.DB) SubscriptionsStore {
	return &subscriptions{db}
}

type subscriptions struct {
	*gorm.DB
}

// Subscription is a plan for one billing period; plans sharing a code stack, and an unlinked CreemProductID is stored as NULL.
// Currency and PriceCents are shown to users; when Creem settles in another currency (e.g. USD for CNY display prices),
// CreemCurrency and CreemPriceCents store the linked Creem product's price for checkout verification.
type Subscription struct {
	gorm.Model

	Code            string             `gorm:"size:64;not null;uniqueIndex:idx_subscriptions_code_period"`
	Period          SubscriptionPeriod `gorm:"size:16;not null;uniqueIndex:idx_subscriptions_code_period"`
	Name            string             `gorm:"not null"`
	CreemProductID  string             `gorm:"size:128;uniqueIndex;default:null"`
	CreemCurrency   string             `gorm:"size:3;not null;default:''"`
	CreemPriceCents int64              `gorm:"not null;default:0"`
	Enabled         bool               `gorm:"not null"`
	Currency        string             `gorm:"size:3;not null;default:''"`
	PriceCents      int64              `gorm:"not null;default:0"`
}

// ExpectedCreemPrice returns the Creem product currency and price in cents expected at checkout,
// falling back to the display price when no separate Creem settlement price is stored.
func (s Subscription) ExpectedCreemPrice() (string, int64) {
	if s.CreemCurrency != "" || s.CreemPriceCents > 0 {
		return s.CreemCurrency, s.CreemPriceCents
	}

	return s.Currency, s.PriceCents
}

// CanPurchase reports whether the plan is enabled, linked to a Creem product and has a valid period, display price, and Creem price.
func (s Subscription) CanPurchase() bool {
	creemCurrency, creemPriceCents := s.ExpectedCreemPrice()
	return s.Enabled && s.CreemProductID != "" && s.Period.Months() > 0 &&
		s.HasValidPrice() && hasValidPrice(creemCurrency, creemPriceCents)
}

// HasValidPrice reports whether the plan has a positive display price in a valid ISO 4217 currency.
func (s Subscription) HasValidPrice() bool {
	return hasValidPrice(s.Currency, s.PriceCents)
}

func hasValidPrice(code string, priceCents int64) bool {
	if priceCents <= 0 {
		return false
	}

	unit, err := currency.ParseISO(code)
	return err == nil && unit.String() == code
}

func (db *subscriptions) SeedNekoPass(ctx context.Context) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, plan := range []Subscription{
			{Code: NekoPassCode, Period: SubscriptionPeriodMonth, Name: "NekoPass", Currency: "CNY", PriceCents: 990},
			{Code: NekoPassCode, Period: SubscriptionPeriodYear, Name: "NekoPass", Currency: "CNY", PriceCents: 9900},
		} {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&plan).Error; err != nil {
				return err
			}

			var saved Subscription
			if err := tx.Where("code = ? AND period = ?", plan.Code, plan.Period).Take(&saved).Error; err != nil {
				return err
			}

			features := NewSubscriptionFeaturesStore(tx)
			for _, feature := range []SubscriptionFeature{
				{SubscriptionID: saved.ID, FeatureKey: AvatarBadgeFeature, Value: datatypes.JSON("true")},
				{SubscriptionID: saved.ID, FeatureKey: MaxImagesFeature, Value: datatypes.JSON(strconv.Itoa(MaxQuestionImages))},
			} {
				if err := features.CreateIfNotExist(ctx, feature); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (db *subscriptions) ListByCode(ctx context.Context, code string) ([]Subscription, error) {
	var plans []Subscription
	if err := db.WithContext(ctx).Where("code = ?", code).Find(&plans).Error; err != nil {
		return nil, errors.Wrap(err, "list subscriptions")
	}
	slices.SortStableFunc(plans, func(a, b Subscription) int { return a.Period.Months() - b.Period.Months() })
	return plans, nil
}

func (db *subscriptions) GetByID(ctx context.Context, id uint) (Subscription, error) {
	return db.getBy(ctx, "id = ?", id)
}

func (db *subscriptions) GetByCodeAndPeriod(ctx context.Context, code string, period SubscriptionPeriod) (Subscription, error) {
	return db.getBy(ctx, "code = ? AND period = ?", code, period)
}

func (db *subscriptions) GetByCreemProductID(ctx context.Context, productID string) (Subscription, error) {
	return db.getBy(ctx, "creem_product_id = ?", productID)
}

type LinkCreemProductOptions struct {
	ProductID  string
	Currency   string
	PriceCents int64
	Enable     bool
}

func (db *subscriptions) LinkCreemProduct(ctx context.Context, id uint, opts LinkCreemProductOptions) error {
	if opts.ProductID == "" {
		return errors.New("Creem product ID is required")
	}
	if !hasValidPrice(opts.Currency, opts.PriceCents) {
		return errors.Errorf("invalid Creem price %d %q", opts.PriceCents, opts.Currency)
	}

	updates := map[string]any{
		"creem_product_id":  opts.ProductID,
		"creem_currency":    opts.Currency,
		"creem_price_cents": opts.PriceCents,
	}
	if opts.Enable {
		updates["enabled"] = true
	}

	result := db.WithContext(ctx).Model(&Subscription{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		return errors.Wrap(result.Error, "link Creem product")
	}

	if result.RowsAffected == 0 {
		return ErrSubscriptionNotExist
	}

	return nil
}

func (db *subscriptions) getBy(ctx context.Context, query string, args ...any) (Subscription, error) {
	var plan Subscription
	if err := db.WithContext(ctx).Where(query, args...).Take(&plan).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Subscription{}, ErrSubscriptionNotExist
		}
		return Subscription{}, errors.Wrap(err, "get subscription")
	}
	return plan, nil
}
