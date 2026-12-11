// Copyright 2026 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package form

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wuhan005/NekoBox/internal/i18n"
)

func TestValidateMultilingual(t *testing.T) {
	t.Run("required email field", func(t *testing.T) {
		input := &SignIn{Email: "", Password: "secret", Captcha: "tok"}
		for lang, want := range map[string]string{
			i18n.LangZhCN: "电子邮箱不能为空",
			i18n.LangEn:   "Email cannot be empty",
			i18n.LangJa:   "メールアドレスは必須です",
			i18n.LangKo:   "이메일 항목은 필수입니다",
		} {
			msg, ok := Validate(i18n.LocaleOf(lang), input)
			require.False(t, ok)
			assert.Equal(t, want, msg, "lang=%s", lang)
		}
	})

	t.Run("minlen limit interpolation", func(t *testing.T) {
		input := &SignUp{
			Email:          "alice@example.com",
			Domain:         "ab",
			Name:           "Alice",
			Password:       "12345678",
			RepeatPassword: "12345678",
			Captcha:        "tok",
		}
		for lang, want := range map[string]string{
			i18n.LangZhCN: "个性域名长度应大于3",
			i18n.LangEn:   "Custom domain must be at least 3 characters",
			i18n.LangJa:   "カスタムドメインは3文字以上である必要があります",
			i18n.LangKo:   "커스텀 도메인의 길이는 3자 이상이어야 합니다",
		} {
			msg, ok := Validate(i18n.LocaleOf(lang), input)
			require.False(t, ok)
			assert.Equal(t, want, msg, "lang=%s", lang)
		}
	})

	t.Run("custom msg key for captcha", func(t *testing.T) {
		input := &SignIn{Email: "alice@example.com", Password: "secret", Captcha: ""}
		for lang, want := range map[string]string{
			i18n.LangZhCN: "验证码加载错误，请尝试刷新页面重试。",
			i18n.LangEn:   "Captcha failed to load. Please refresh the page and try again.",
			i18n.LangJa:   "認証の読み込みに失敗しました。ページを更新してもう一度お試しください。",
			i18n.LangKo:   "보안 문자를 불러오지 못했습니다. 페이지를 새로고침한 후 다시 시도해 주세요.",
		} {
			msg, ok := Validate(i18n.LocaleOf(lang), input)
			require.False(t, ok)
			assert.Equal(t, want, msg, "lang=%s", lang)
		}
	})

	t.Run("custom label key for subscription code", func(t *testing.T) {
		input := &CheckoutSubscription{Code: "", Period: "month"}
		msg, ok := Validate(i18n.LocaleOf(i18n.LangEn), input)
		require.False(t, ok)
		assert.Equal(t, "Plan code cannot be empty", msg)
	})
}
