// Copyright 2026 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package tracing

import (
	"context"
	"sync/atomic"

	"github.com/cockroachdb/errors"
	"github.com/sirupsen/logrus"
	"github.com/uptrace/opentelemetry-go-extra/otellogrus"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type requestTraceKey struct{}

type requestTrace struct {
	ctx      context.Context
	canceled atomic.Bool
	failed   atomic.Bool
}

func requestTraceFromContext(ctx context.Context) *requestTrace {
	if ctx == nil {
		return nil
	}

	request, _ := ctx.Value(requestTraceKey{}).(*requestTrace)
	return request
}

func (r *requestTrace) isCanceled(err error) bool {
	return r.ctx.Err() == context.Canceled && errors.Is(err, context.Canceled)
}

// LogHook adds logs to the active span and leaves request cancellation in the application logs.
func LogHook() logrus.Hook {
	return logHook{Hook: otellogrus.NewHook()}
}

type logHook struct{ logrus.Hook }

func (h logHook) Fire(entry *logrus.Entry) error {
	if request := requestTraceFromContext(entry.Context); request != nil {
		err, _ := entry.Data[logrus.ErrorKey].(error)
		if request.isCanceled(err) {
			if entry.Level <= logrus.ErrorLevel {
				request.canceled.Store(true)
			}
			return nil
		}

		if entry.Level <= logrus.ErrorLevel {
			request.failed.Store(true)
		}
	}

	return h.Hook.Fire(entry)
}

// FilterExpectedErrors preserves dependency spans but omits client cancellations
// and errors explicitly handled by the operation that started the span.
func FilterExpectedErrors(provider trace.TracerProvider) trace.TracerProvider {
	return filteringTracerProvider{TracerProvider: provider}
}

type filteringTracerProvider struct{ trace.TracerProvider }

func (p filteringTracerProvider) Tracer(name string, opts ...trace.TracerOption) trace.Tracer {
	return filteringTracer{Tracer: p.TracerProvider.Tracer(name, opts...)}
}

type filteringTracer struct{ trace.Tracer }

func (t filteringTracer) Start(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	request := requestTraceFromContext(ctx)
	var expected func(error) bool
	if name == "gorm.Create" {
		expected, _ = ctx.Value(expectedCreateErrorKey{}).(func(error) bool)
	}
	ctx, span := t.Tracer.Start(ctx, name, opts...)

	if (request == nil && expected == nil) || !span.IsRecording() {
		return ctx, span
	}

	filtered := &filteredSpan{Span: span, request: request, expected: expected}
	return trace.ContextWithSpan(ctx, filtered), filtered
}

type filteredSpan struct {
	trace.Span
	request    *requestTrace
	expected   func(error) bool
	ignoredMsg atomic.Pointer[string]
}

func (s *filteredSpan) RecordError(err error, opts ...trace.EventOption) {
	if (s.request != nil && s.request.isCanceled(err)) || (s.expected != nil && s.expected(err)) {
		message := err.Error()
		s.ignoredMsg.Store(&message)
		return
	}

	s.ignoredMsg.Store(nil)
	s.Span.RecordError(err, opts...)
}

func (s *filteredSpan) SetStatus(code codes.Code, description string) {
	// GORM and Redis set the status to the same error message after RecordError.
	if message := s.ignoredMsg.Swap(nil); code == codes.Error && message != nil && description == *message {
		return
	}

	s.Span.SetStatus(code, description)
}
