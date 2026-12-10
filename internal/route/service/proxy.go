package service

import (
	"crypto/tls"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"

	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/context"
)

func Proxy(ctx context.Context) error {
	span := trace.SpanFromContext(ctx.Request().Context())

	var userID uint
	if ctx.IsSignedIn {
		userID = ctx.User.ID
	}

	if span.SpanContext().IsValid() {
		span.SetAttributes(
			attribute.Int("nekobox.service.user-id", int(userID)),
		)
	}

	uri := ctx.Param("**")
	basePath := strings.Split(uri, "/")[0]
	forwardPath := strings.TrimPrefix(uri, basePath)

	var forwardURLStr string
	for _, backend := range conf.Service.Backends {
		if backend.Prefix == basePath {
			forwardURLStr = backend.ForwardURL
			break
		}
	}
	if len(forwardURLStr) == 0 {
		return ctx.Error(http.StatusNotFound, "common::page_not_found")
	}

	forwardURL, err := url.Parse(forwardURLStr)
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to parse forward URL")
		return ctx.Error(http.StatusInternalServerError, "common::gateway_error")
	}

	reverseProxy := httputil.ReverseProxy{
		Rewrite: func(proxyReq *httputil.ProxyRequest) {
			req := proxyReq.Out
			req.URL = forwardURL
			req.URL.Path = strings.TrimRight(req.URL.Path, "/") + forwardPath
			req.Host = forwardURL.Host
			proxyReq.SetXForwarded()

			traceHeaders := http.Header{}
			otel.GetTextMapPropagator().Inject(ctx.Request().Context(), propagation.HeaderCarrier(traceHeaders))
			for key := range traceHeaders {
				req.Header.Set(key, traceHeaders.Get(key))
			}

			req.Header.Set("X-NekoBox-From", "nekobox-gateway")
			req.Header.Set("X-NekoBox-User-ID", strconv.Itoa(int(userID)))
		},
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
			},
		},
		ErrorHandler: func(writer http.ResponseWriter, request *http.Request, err error) {
			logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to handle reverse proxy request")
			_ = ctx.Error(http.StatusInternalServerError, "common::gateway_error")
		},
	}

	reverseProxy.ServeHTTP(ctx.ResponseWriter(), ctx.Request().Request)
	return nil
}
