// Copyright 2026 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cmd

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/cockroachdb/errors"
	"github.com/sirupsen/logrus"
	"github.com/urfave/cli/v2"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/creem"
	"github.com/wuhan005/NekoBox/internal/db"
)

const (
	defaultCNYPerUSD  = 6.68
	minCreemPriceCent = 100
)

var Creem = &cli.Command{
	Name:  "creem",
	Usage: "Manage Creem products and subscriptions",
	Subcommands: []*cli.Command{
		{
			Name:   "seed",
			Usage:  "Create Creem one-time products for subscriptions and bind them in the database",
			Action: runCreemSeed,
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:  "code",
					Value: db.NekoPassCode,
					Usage: "Subscription plan code to seed",
				},
				&cli.Float64Flag{
					Name:  "usd-rate",
					Value: defaultCNYPerUSD,
					Usage: "CNY per USD exchange rate used to convert CNY display prices to USD Creem products",
				},
				&cli.StringFlag{
					Name:  "tax-mode",
					Value: creem.TaxModeInclusive,
					Usage: "Creem product tax mode (inclusive or exclusive)",
				},
				&cli.StringFlag{
					Name:  "tax-category",
					Value: creem.TaxCategorySaaS,
					Usage: "Creem product tax category (e.g. saas, digital-goods-service, ebooks)",
				},
				&cli.BoolFlag{
					Name:  "enable",
					Usage: "Enable subscriptions after linking Creem products",
				},
				&cli.BoolFlag{
					Name:  "force",
					Usage: "Create new Creem products even when subscriptions are already linked",
				},
				&cli.BoolFlag{
					Name:  "dry-run",
					Usage: "Preview Creem products to be created without calling Creem or modifying the database",
				},
			},
		},
	},
}

func runCreemSeed(ctx *cli.Context) error {
	if err := conf.Init(); err != nil {
		return errors.Wrap(err, "load configuration")
	}

	opts := creemSeedOptions{
		Code:        strings.TrimSpace(ctx.String("code")),
		CNYPerUSD:   ctx.Float64("usd-rate"),
		TaxMode:     strings.TrimSpace(ctx.String("tax-mode")),
		TaxCategory: strings.TrimSpace(ctx.String("tax-category")),
		ExternalURL: conf.App.ExternalURL,
		Enable:      ctx.Bool("enable"),
		Force:       ctx.Bool("force"),
		DryRun:      ctx.Bool("dry-run"),
	}

	var client *creem.Client
	if !opts.DryRun {
		if conf.Creem.APIKey == "" {
			return errors.New("creem.api_key is required in configuration")
		}

		if opts.Enable && conf.Creem.WebhookSecret == "" {
			logrus.WithContext(ctx.Context).Warn("creem.webhook_secret is empty; checkout will remain unavailable until webhook_secret is configured")
		}

		client = creem.NewClient(conf.Creem.APIKey, nil)
	}

	dbType := conf.Database.Type

	var dsn string
	switch dbType {
	case "mysql", "":
		dsn = conf.MySQLDsn()
	case "postgres":
		dsn = conf.PostgresDsn()
	default:
		return errors.Errorf("unknown database type: %q", dbType)
	}
	conf.Database.DSN = dsn

	database, err := db.Init(dbType, dsn)
	if err != nil {
		return errors.Wrap(err, "connect to database")
	}

	sqlDB, err := database.DB()
	if err != nil {
		return errors.Wrap(err, "get database connection pool")
	}
	defer func() { _ = sqlDB.Close() }()

	return seedCreemSubscriptions(ctx.Context, db.Subscriptions, client, opts)
}

type creemSeedOptions struct {
	Code        string
	CNYPerUSD   float64
	TaxMode     string
	TaxCategory string
	ExternalURL string
	Enable      bool
	Force       bool
	DryRun      bool
}

func seedCreemSubscriptions(ctx context.Context, store db.SubscriptionsStore, client *creem.Client, opts creemSeedOptions) error {
	if opts.Code == "" {
		return errors.New("subscription code is required")
	}
	if opts.CNYPerUSD <= 0 || math.IsNaN(opts.CNYPerUSD) || math.IsInf(opts.CNYPerUSD, 0) {
		return errors.Errorf("invalid usd-rate: %v", opts.CNYPerUSD)
	}
	if opts.TaxMode != creem.TaxModeInclusive && opts.TaxMode != creem.TaxModeExclusive {
		return errors.Errorf("invalid tax-mode %q: must be %q or %q", opts.TaxMode, creem.TaxModeInclusive, creem.TaxModeExclusive)
	}
	if opts.TaxCategory == "" {
		return errors.New("tax-category is required")
	}
	if !opts.DryRun && client == nil {
		return errors.New("Creem client is required")
	}

	plans, err := store.ListByCode(ctx, opts.Code)
	if err != nil {
		return errors.Wrap(err, "list subscriptions")
	}

	if len(plans) == 0 {
		return errors.Errorf("no subscriptions found for code %q", opts.Code)
	}

	logger := logrus.WithContext(ctx)
	seeded := 0

	for _, plan := range plans {
		if plan.Period.Months() == 0 || !plan.HasValidPrice() {
			logger.WithFields(logrus.Fields{
				"code": plan.Code, "period": plan.Period,
			}).Warn("Skipping subscription with unsupported period or invalid price")
			continue
		}

		creemCurrency, creemPriceCents, err := creemSettlementPrice(plan, opts.CNYPerUSD)
		if err != nil {
			return errors.Wrapf(err, "resolve Creem price for %s/%s", plan.Code, plan.Period)
		}

		fields := logrus.Fields{
			"code":          plan.Code,
			"period":        plan.Period,
			"display_price": formatCents(plan.Currency, plan.PriceCents),
			"creem_price":   formatCents(creemCurrency, creemPriceCents),
		}

		if plan.CreemProductID != "" && !opts.Force {
			fields["product_id"] = plan.CreemProductID

			if opts.DryRun {
				fields["action"] = "skip"
				if opts.Enable && !plan.Enabled {
					fields["action"] = "enable"
				}

				logger.WithFields(fields).Info("Dry run: subscription already linked to Creem product")
				seeded++
				continue
			}

			product, err := client.GetProduct(ctx, plan.CreemProductID)
			if err != nil {
				return errors.Wrapf(err, "verify linked Creem product %s for %s/%s", plan.CreemProductID, plan.Code, plan.Period)
			}

			if product.ID != plan.CreemProductID || product.BillingType != creem.BillingTypeOneTime {
				return errors.Errorf("linked Creem product %s for %s/%s is not a valid one-time product (use --force to create a new product)",
					plan.CreemProductID, plan.Code, plan.Period)
			}

			if product.Currency != creemCurrency || product.PriceCents != creemPriceCents {
				logger.WithFields(logrus.Fields{
					"code":          plan.Code,
					"period":        plan.Period,
					"product_id":    product.ID,
					"actual_price":  formatCents(product.Currency, product.PriceCents),
					"desired_price": formatCents(creemCurrency, creemPriceCents),
				}).Warn("Linked Creem product price differs from target converted price; rerun with --force to create a new product")
			}

			needsSync := plan.CreemCurrency != product.Currency || plan.CreemPriceCents != product.PriceCents || (opts.Enable && !plan.Enabled)
			if needsSync {
				if err := store.LinkCreemProduct(ctx, plan.ID, db.LinkCreemProductOptions{
					ProductID:  product.ID,
					Currency:   product.Currency,
					PriceCents: product.PriceCents,
					Enable:     opts.Enable,
				}); err != nil {
					return errors.Wrapf(err, "sync Creem product link for %s/%s", plan.Code, plan.Period)
				}

				fields["creem_price"] = formatCents(product.Currency, product.PriceCents)
				fields["enabled"] = plan.Enabled || opts.Enable
				logger.WithFields(fields).Info("Synced existing Creem product link")
			} else {
				logger.WithFields(fields).Info("Subscription already linked to Creem product, skipping")
			}

			seeded++
			continue
		}

		createOpts := creem.CreateProductOptions{
			Name:              creemProductName(plan),
			Description:       creemProductDescription(plan),
			PriceCents:        creemPriceCents,
			Currency:          creemCurrency,
			BillingType:       creem.BillingTypeOneTime,
			TaxMode:           opts.TaxMode,
			TaxCategory:       opts.TaxCategory,
			DefaultSuccessURL: creemSuccessURL(opts.ExternalURL),
		}

		if opts.DryRun {
			fields["action"] = "create"
			fields["name"] = createOpts.Name
			fields["enable"] = opts.Enable

			logger.WithFields(fields).Info("Dry run: would create and link Creem product")
			seeded++
			continue
		}

		product, err := client.CreateProduct(ctx, createOpts)
		if err != nil {
			return errors.Wrapf(err, "create Creem product for %s/%s", plan.Code, plan.Period)
		}

		if product.BillingType != creem.BillingTypeOneTime {
			return errors.Errorf("created Creem product %s has unexpected billing_type %q", product.ID, product.BillingType)
		}

		if product.Currency != creemCurrency || product.PriceCents != creemPriceCents {
			return errors.Errorf("created Creem product %s price %d %s does not match requested %d %s",
				product.ID, product.PriceCents, product.Currency, creemPriceCents, creemCurrency)
		}

		if err := store.LinkCreemProduct(ctx, plan.ID, db.LinkCreemProductOptions{
			ProductID:  product.ID,
			Currency:   product.Currency,
			PriceCents: product.PriceCents,
			Enable:     opts.Enable,
		}); err != nil {
			return errors.Wrapf(err, "link Creem product %s to %s/%s", product.ID, plan.Code, plan.Period)
		}

		fields["product_id"] = product.ID
		fields["enabled"] = plan.Enabled || opts.Enable
		logger.WithFields(fields).Info("Created and linked Creem product")
		seeded++
	}

	if seeded == 0 {
		return errors.Errorf("no valid subscriptions found for code %q", opts.Code)
	}

	return nil
}

func creemSettlementPrice(plan db.Subscription, cnyPerUSD float64) (string, int64, error) {
	var targetCurrency string
	var targetCents int64

	switch plan.Currency {
	case "CNY":
		targetCurrency = "USD"
		targetCents = int64(math.Round(float64(plan.PriceCents) / cnyPerUSD))
	case "USD", "EUR":
		targetCurrency = plan.Currency
		targetCents = plan.PriceCents
	default:
		return "", 0, errors.Errorf("unsupported display currency %q for Creem (supported: CNY, USD, EUR)", plan.Currency)
	}

	if targetCents < minCreemPriceCent {
		return "", 0, errors.Errorf("Creem price %d %s cents is below the minimum of %d cents", targetCents, targetCurrency, minCreemPriceCent)
	}

	return targetCurrency, targetCents, nil
}

func creemProductName(plan db.Subscription) string {
	switch plan.Period {
	case db.SubscriptionPeriodMonth:
		return fmt.Sprintf("%s (Monthly)", plan.Name)
	case db.SubscriptionPeriodYear:
		return fmt.Sprintf("%s (Yearly)", plan.Name)
	default:
		return plan.Name
	}
}

func creemProductDescription(plan db.Subscription) string {
	switch plan.Period {
	case db.SubscriptionPeriodMonth:
		return fmt.Sprintf("One-time payment for 1 month of %s.", plan.Name)
	case db.SubscriptionPeriodYear:
		return fmt.Sprintf("One-time payment for 1 year of %s.", plan.Name)
	default:
		return plan.Name
	}
}

func creemSuccessURL(externalURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(externalURL), "/")
	if trimmed == "" {
		return ""
	}

	return trimmed + "/pass?checkout=returned"
}

func formatCents(currency string, cents int64) string {
	return fmt.Sprintf("%s %.2f", currency, float64(cents)/100)
}
