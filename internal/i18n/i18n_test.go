// Copyright 2026 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package i18n

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/flamego/flamego"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMiddlewareResolution(t *testing.T) {
	f := flamego.New()
	f.Use(Middleware())
	f.Get("/test", func(l Locale) string {
		return l.Lang() + "|" + l.Translate("auth::sign_in_required")
	})

	tests := []struct {
		name           string
		url            string
		cookie         string
		acceptLanguage string
		wantLang       string
		wantContains   string
	}{
		{
			name:         "default fallback",
			url:          "/test",
			wantLang:     LangZhCN,
			wantContains: "请先登录账号",
		},
		{
			name:           "Accept-Language en-US normalized to en",
			url:            "/test",
			acceptLanguage: "en-US,en;q=0.9",
			wantLang:       LangEn,
			wantContains:   "Please sign in first",
		},
		{
			name:           "Accept-Language ja-JP normalized to ja",
			url:            "/test",
			acceptLanguage: "ja-JP,ja;q=0.9",
			wantLang:       LangJa,
			wantContains:   "先にログインしてください",
		},
		{
			name:           "Accept-Language ko-KR normalized to ko",
			url:            "/test",
			acceptLanguage: "ko-KR,ko;q=0.9",
			wantLang:       LangKo,
			wantContains:   "먼저 로그인해 주세요",
		},
		{
			name:           "Accept-Language unsupported falls back to zh-CN",
			url:            "/test",
			acceptLanguage: "fr-FR,de;q=0.8",
			wantLang:       LangZhCN,
			wantContains:   "请先登录账号",
		},
		{
			name:           "cookie overrides Accept-Language",
			url:            "/test",
			cookie:         LangJa,
			acceptLanguage: "en-US",
			wantLang:       LangJa,
			wantContains:   "先にログインしてください",
		},
		{
			name:           "query overrides cookie and Accept-Language",
			url:            "/test?lang=ko",
			cookie:         LangJa,
			acceptLanguage: "en-US",
			wantLang:       LangKo,
			wantContains:   "먼저 로그인해 주세요",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: CookieName, Value: tc.cookie})
			}
			if tc.acceptLanguage != "" {
				req.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			rec := httptest.NewRecorder()
			f.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, tc.wantLang+"|"+tc.wantContains, rec.Body.String())

			var langCookies []*http.Cookie
			for _, cookie := range rec.Result().Cookies() {
				if cookie.Name == CookieName {
					langCookies = append(langCookies, cookie)
				}
			}
			if tc.name == "default fallback" || tc.name == "Accept-Language unsupported falls back to zh-CN" {
				assert.Empty(t, langCookies, "inferred default should not persist a lang cookie")
			}
			if tc.name == "query overrides cookie and Accept-Language" {
				require.Len(t, langCookies, 1)
				assert.Equal(t, LangKo, langCookies[0].Value)
			}
		})
	}
}

func TestLocaleOfAndHelpers(t *testing.T) {
	assert.True(t, IsSupported(LangZhCN))
	assert.True(t, IsSupported(LangEn))
	assert.True(t, IsSupported(LangJa))
	assert.True(t, IsSupported(LangKo))
	assert.False(t, IsSupported("fr"))
	assert.False(t, IsSupported(""))

	assert.Equal(t, LangJa, LocaleOf(LangJa).Lang())
	assert.Equal(t, "質問が見つかりません", LocaleOf(LangJa).Translate("user::question_not_found"))
	assert.Equal(t, LangZhCN, LocaleOf("unknown").Lang())

	assert.Equal(t, "form_field::new_password", FieldLabelKey("NewPassword"))
	assert.Equal(t, "form_field::plan_code", FieldLabelKey("plan_code"))
	assert.Equal(t, "form_field::email", FieldLabelKey("Email"))
}

func TestHasExplicitLanguage(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/mine/settings/profile", nil)
	assert.False(t, HasExplicitLanguage(req))

	reqUnsupported := httptest.NewRequest(http.MethodGet, "/api/mine/settings/profile", nil)
	reqUnsupported.Header.Set("Accept-Language", "fr-FR")
	assert.False(t, HasExplicitLanguage(reqUnsupported))

	reqHeader := httptest.NewRequest(http.MethodGet, "/api/mine/settings/profile", nil)
	reqHeader.Header.Set("Accept-Language", "ja-JP")
	assert.True(t, HasExplicitLanguage(reqHeader))

	reqCookie := httptest.NewRequest(http.MethodGet, "/api/mine/settings/profile", nil)
	reqCookie.AddCookie(&http.Cookie{Name: CookieName, Value: LangKo})
	assert.True(t, HasExplicitLanguage(reqCookie))

	reqQuery := httptest.NewRequest(http.MethodGet, "/api/mine/settings/profile?lang=en", nil)
	assert.True(t, HasExplicitLanguage(reqQuery))
}
