// Copyright 2026 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package tracing

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type expectedCreateErrorKey struct{}

// WithExpectedCreateError scopes a handled error to one GORM create session.
// Both otelgorm and GORM's SQL logger run before the caller sees the error.
// Keep the original error on the result for the caller to handle.
func WithExpectedCreateError(ctx context.Context, db *gorm.DB, expected func(error) bool) *gorm.DB {
	return db.Session(&gorm.Session{
		Context: context.WithValue(ctx, expectedCreateErrorKey{}, expected),
		Logger:  createLogger{Interface: db.Logger, expected: expected},
	})
}

type createLogger struct {
	logger.Interface
	expected func(error) bool
}

func (l createLogger) Trace(ctx context.Context, begin time.Time, sql func() (string, int64), err error) {
	if err != nil && l.expected(err) {
		err = nil
	}
	l.Interface.Trace(ctx, begin, sql, err)
}
