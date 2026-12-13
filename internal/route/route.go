// Copyright 2022 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package route

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/flamego/cache"
	cacheRedis "github.com/flamego/cache/redis"
	"github.com/flamego/cors"
	"github.com/flamego/flamego"
	"github.com/flamego/session"
	"github.com/flamego/session/mysql"
	"github.com/flamego/session/postgres"
	sessionRedis "github.com/flamego/session/redis"
	semconv "go.opentelemetry.io/otel/semconv/v1.12.0"
	"gorm.io/gorm"

	"github.com/wuhan005/NekoBox/internal/captcha"
	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/context"
	"github.com/wuhan005/NekoBox/internal/form"
	"github.com/wuhan005/NekoBox/internal/i18n"
	"github.com/wuhan005/NekoBox/internal/route/service"
	"github.com/wuhan005/NekoBox/internal/tracing"
)

// New creates the router of the application.
// @Title NekoBox API
// @Version 1.0
// @Description The successful responses wrap the documented schema as `{"data": ...}`, and the errors respond `{"error": <status code>, "msg": "<message>"}`.
// @BasePath /api
// @SecurityDefinitions.apikey SessionToken
// @In header
// @Name Authorization
// @Description The session ID returned by signing in, sent as `Token <sessionID>`. It is required by the routes of the signed-in user, and the question box routes also accept it to respond according to the signed-in user.
func New(db *gorm.DB, notifications *sync.WaitGroup) (*flamego.Flame, error) {
	f := flamego.Classic()
	if conf.App.Production {
		flamego.SetEnv(flamego.EnvTypeProd)
	}

	captchaService, err := captcha.New(captcha.Type(conf.Captcha.Type))
	if err != nil {
		return nil, errors.Wrap(err, "init captcha service")
	}

	// We prefer to save session into database,
	// if no database configuration, the session will be saved into memory instead.
	var sessionStorage interface{}
	initer := session.MemoryIniter()
	if conf.Database.DSN != "" {
		switch conf.Database.Type {
		case "mysql":
			initer = mysql.Initer()
			sessionStorage = mysql.Config{
				DSN:      conf.Database.DSN,
				Lifetime: 7 * 24 * time.Hour,
			}
		case "postgres":
			initer = postgres.Initer()
			sessionStorage = postgres.Config{
				DSN:      conf.Database.DSN,
				Lifetime: 7 * 24 * time.Hour,
			}
		}
	}
	if conf.Redis.Addr != "" {
		initer = tracing.SessionIniter(sessionRedis.Initer(), semconv.DBSystemRedis)
		sessionStorage = sessionRedis.Config{
			Options: &cacheRedis.Options{
				Addr:     conf.Redis.Addr,
				Password: conf.Redis.Password,
				DB:       1,
			},
			Lifetime: 30 * 24 * time.Hour,
		}
	}
	sessioner := session.Sessioner(session.Options{
		Initer: initer,
		Config: sessionStorage,
		ReadIDFunc: func(r *http.Request) string {
			authorizationHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			groups := strings.Fields(authorizationHeader)
			if len(groups) != 2 {
				return ""
			}
			return groups[1]
		},
		WriteIDFunc: func(_ http.ResponseWriter, _ *http.Request, _ string, _ bool) {},
	})

	f.Use(
		tracing.Middleware("NekoBox"),
		cors.CORS(cors.Options{
			Scheme:      "*",
			AllowDomain: conf.App.CorsAllowDomains,
			Methods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions},
		}),
		i18n.Middleware(),
		sessioner,
		cache.Cacher(cache.Options{
			Initer: tracing.CacheIniter(cacheRedis.Initer(), semconv.DBSystemRedis),
			Config: cacheRedis.Config{
				Options: &cacheRedis.Options{
					Addr:     conf.Redis.Addr,
					Password: conf.Redis.Password,
					DB:       0,
				},
			},
		}),
		captcha.Provider(captchaService),
		context.Contexter(db),
	)

	reqUserSignOut := context.Toggle(&context.ToggleOptions{UserSignOutRequired: true})
	reqUserSignIn := context.Toggle(&context.ToggleOptions{UserSignInRequired: true})

	f.Group("/api", func() {
		configHandler := NewConfigHandler()
		f.Get("/config", configHandler.Get)

		subscriptionHandler := NewSubscriptionHandler()
		f.Group("/subscription", func() {
			f.Get("/plans/{code}", subscriptionHandler.Plan)
			f.Post("/checkout", reqUserSignIn, form.Bind(form.CheckoutSubscription{}), subscriptionHandler.Checkout)
			f.Group("/orders", func() {
				f.Get("", subscriptionHandler.ListOrders)
				f.Post("/{orderID}/sync", subscriptionHandler.SyncOrder)
				f.Post("/{orderID}/cancel", subscriptionHandler.CancelOrder)
				f.Delete("/{orderID}", subscriptionHandler.DeleteOrder)
			}, reqUserSignIn)
		})

		captchaHandler := NewCaptchaHandler()
		f.Group("/captcha", func() {
			f.Get("/challenge", captchaHandler.Challenge)
			f.Post("/verify", form.Bind(form.VerifyCaptcha{}), captchaHandler.Verify)
		})

		authHandler := NewAuthHandler()
		f.Group("/auth", func() {
			f.Post("/sign-up", form.Bind(form.SignUp{}), authHandler.SignUp)
			f.Post("/sign-in", form.Bind(form.SignIn{}), authHandler.SignIn)
			f.Post("/forgot-password", form.Bind(form.ForgotPassword{}), authHandler.ForgotPassword)
			f.Combo("/recover-password").Get(authHandler.GetRecoverPasswordCode).Post(form.Bind(form.RecoverPassword{}), authHandler.RecoverPassword)
		}, reqUserSignOut)
		f.Post("/auth/sign-out", authHandler.SignOut)

		userHandler := &UserHandler{notifications: notifications}
		f.Group("/users/{domain}", func() {
			f.Get("/profile", userHandler.Profile)
			f.Group("/questions", func() {
				f.Combo("").
					Get(userHandler.ListQuestions).
					Post(form.BindMultipart(form.PostQuestion{}), userHandler.PostQuestion)
				f.Get("/{questionID}", userHandler.GetQuestion)
			})
		}, userHandler.Domainer)

		mineHandler := &MineHandler{notifications: notifications}
		f.Group("/mine", func() {
			f.Group("/questions", func() {
				f.Get("", mineHandler.ListQuestions)
				f.Get("/sent", mineHandler.ListSentQuestions)
				f.Group("/{questionID}", func() {
					f.Put("/answer", form.BindMultipart(form.AnswerQuestion{}), mineHandler.AnswerQuestion)
					f.Delete("", mineHandler.DeleteQuestion)
					f.Put("/visible", form.Bind(form.QuestionVisible{}), mineHandler.SetQuestionVisible)
				}, mineHandler.Questioner)
			})

			f.Group("/settings", func() {
				f.Combo("/profile").Get(mineHandler.Profile).Put(form.Bind(form.UpdateProfile{}), mineHandler.UpdateProfileSettings)
				f.Combo("/box").Get(mineHandler.BoxSettings).Put(form.BindMultipart(form.UpdateBoxSettings{}), mineHandler.UpdateBoxSettings)
				f.Combo("/harassment").Get(mineHandler.HarassmentSettings).Put(form.Bind(form.UpdateHarassmentSettings{}), mineHandler.UpdateHarassmentSettings)
				f.Combo("/theme").Get(mineHandler.ThemeSettings).Put(form.Bind(form.UpdateThemeSettings{}), mineHandler.UpdateThemeSettings)
				f.Combo("/language").Get(mineHandler.LanguageSettings).Put(form.Bind(form.UpdateLanguageSettings{}), mineHandler.UpdateLanguageSettings)
				f.Post("/export-data", mineHandler.ExportData)
				f.Post("/deactivate", mineHandler.Deactivate)
			})
		}, reqUserSignIn)

		webhookHandler := NewWebhookHandler()
		f.Group("/webhook", func() {
			f.Post("/creem", webhookHandler.Creem)
		})
	})

	f.Any("/service/{**}", service.Proxy)
	f.NotFound(func(ctx context.Context) error {
		return ctx.Error(http.StatusNotFound, "common::not_found")
	})

	return f, nil
}
