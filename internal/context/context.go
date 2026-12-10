// Copyright 2022 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package context

import (
	"encoding/json"
	"net/http"

	"github.com/flamego/flamego"
	"github.com/flamego/session"
	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/dbutil"
	"github.com/wuhan005/NekoBox/internal/i18n"
)

// Context represents context of a request.
type Context struct {
	flamego.Context

	IsSignedIn bool
	User       *db.User
	locale     i18n.Locale
}

// Locale returns the active locale of the request, falling back to Simplified Chinese.
func (c *Context) Locale() i18n.Locale {
	if c.locale == nil {
		return i18n.LocaleOf(i18n.LangZhCN)
	}
	return c.locale
}

// Tr translates a message key in the active language of the request.
func (c *Context) Tr(key string, args ...interface{}) string {
	return c.Locale().Translate(key, args...)
}

// Success sends a successful response with optional data.
func (c *Context) Success(data ...interface{}) error {
	c.ResponseWriter().Header().Set("Content-Type", "application/json; charset=utf-8")
	c.ResponseWriter().WriteHeader(http.StatusOK)

	var d interface{}
	if len(data) == 1 {
		d = data[0]
	}

	err := json.NewEncoder(c.ResponseWriter()).Encode(
		map[string]interface{}{
			"data": d,
		},
	)
	if err != nil {
		logrus.WithContext(c.Request().Context()).WithError(err).Error("Failed to encode")
		return c.ServerError()
	}
	return nil
}

// SuccessMessage sends a successful response whose data is a translated message.
func (c *Context) SuccessMessage(key string, args ...interface{}) error {
	return c.Success(c.Tr(key, args...))
}

// ServerError sends a 500 Internal Server Error response.
func (c *Context) ServerError() error {
	return c.Error(http.StatusInternalServerError, "common::internal_error")
}

// Error translates key and sends an error response with a specific status code.
func (c *Context) Error(statusCode int, key string, args ...interface{}) error {
	return c.ErrorMessage(statusCode, c.Tr(key, args...))
}

// ErrorMessage sends an error response with an already-translated message (e.g. validation or censor errors).
func (c *Context) ErrorMessage(statusCode int, message string) error {
	c.ResponseWriter().Header().Set("Content-Type", "application/json; charset=utf-8")
	c.ResponseWriter().WriteHeader(statusCode)

	err := json.NewEncoder(c.ResponseWriter()).Encode(
		map[string]interface{}{
			"error": statusCode,
			"msg":   message,
		},
	)
	if err != nil {
		logrus.WithContext(c.Request().Context()).WithError(err).Error("Failed to encode")
		return c.ServerError()
	}
	return nil
}

// Status sets the HTTP status code for the response.
func (c *Context) Status(statusCode int) {
	c.ResponseWriter().WriteHeader(statusCode)
}

// IP retrieves the client's IP address from the request.
func (c *Context) IP() string {
	ipHeader := conf.App.IPHeader
	if ipHeader != "" {
		return c.Request().Header.Get(ipHeader)
	}
	return c.Request().RemoteAddr
}

// Contexter initializes a classic context for a request.
func Contexter(gormDB *gorm.DB) flamego.Handler {
	return func(ctx flamego.Context, sess session.Session, l i18n.Locale) {
		c := Context{
			Context: ctx,
			locale:  l,
		}

		// Get user from session or header when possible
		c.User = authenticatedUser(c.Context, sess)

		var userID uint
		if c.User != nil {
			c.IsSignedIn = true
			userID = c.User.ID
			// For API clients authenticated by token without an explicit language preference,
			// fall back to the signed-in user's saved language.
			if !i18n.HasExplicitLanguage(ctx.Request().Request) && i18n.IsSupported(c.User.Language) {
				c.locale = i18n.LocaleOf(c.User.Language)
				c.MapTo(c.locale, (*i18n.Locale)(nil))
			}
		}

		span := trace.SpanFromContext(ctx.Request().Context())
		if span.IsRecording() {
			span.SetAttributes(
				attribute.Bool("nekobox.user.is-login", c.IsSignedIn),
				attribute.Int("nekobox.user.id", int(userID)),
			)
		}
		c.ResponseWriter().Header().Set("Trace-ID", span.SpanContext().TraceID().String())

		c.MapTo(gormDB, (*dbutil.Transactor)(nil))
		c.Map(c)
	}
}
