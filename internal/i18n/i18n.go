// Copyright 2026 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

// Package i18n provides request localization middleware, standalone locale lookup,
// and multilingual validation templates for govalid.
package i18n

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"unicode"

	"github.com/flamego/flamego"
	flamei18n "github.com/flamego/i18n"
	"github.com/wuhan005/govalid"
	"golang.org/x/text/language"
	unknwoni18n "unknwon.dev/i18n"
)

//go:embed locales/*.ini
var localeFS embed.FS

// Locale translates message keys in the active language.
type Locale = flamei18n.Locale

const (
	LangZhCN = "zh-CN"
	LangEn   = "en"
	LangJa   = "ja"
	LangKo   = "ko"

	// CookieName is the cookie written by the frontend and read by the backend.
	CookieName = "lang"
)

// Languages lists all supported languages with native display names.
var Languages = []flamei18n.Language{
	{Name: LangZhCN, Description: "简体中文"},
	{Name: LangEn, Description: "English"},
	{Name: LangJa, Description: "日本語"},
	{Name: LangKo, Description: "한국어"},
}

var (
	matcher        language.Matcher
	store          *unknwoni18n.Store
	fallbackLocale *unknwoni18n.Locale
)

func init() {
	tags := make([]language.Tag, len(Languages))
	s := unknwoni18n.NewStore()
	for i, lang := range Languages {
		tags[i] = language.MustParse(lang.Name)

		data, err := localeFS.ReadFile(fmt.Sprintf("locales/locale_%s.ini", lang.Name))
		if err != nil {
			panic("i18n: read embedded locale: " + err.Error())
		}
		if _, err := s.AddLocale(lang.Name, lang.Description, data); err != nil {
			panic("i18n: add locale " + lang.Name + ": " + err.Error())
		}
	}

	matcher = language.NewMatcher(tags)
	store = s

	var err error
	fallbackLocale, err = store.Locale(LangZhCN)
	if err != nil {
		panic("i18n: load fallback locale: " + err.Error())
	}

	registerValidationTemplates()
}

// IsSupported reports whether lang is one of the supported language codes.
func IsSupported(lang string) bool {
	for _, l := range Languages {
		if l.Name == lang {
			return true
		}
	}
	return false
}

// MatchLanguage matches an Accept-Language header value to a supported canonical language name.
func MatchLanguage(header string) (string, bool) {
	if header == "" {
		return "", false
	}
	tags, _, _ := language.ParseAcceptLanguage(header)
	if len(tags) == 0 {
		return "", false
	}
	if _, index, confidence := matcher.Match(tags...); confidence != language.No {
		return Languages[index].Name, true
	}
	return "", false
}

// HasExplicitLanguage reports whether the request specifies a supported language
// via the query parameter, language cookie, or Accept-Language header.
func HasExplicitLanguage(r *http.Request) bool {
	if r == nil {
		return false
	}
	if IsSupported(r.URL.Query().Get("lang")) {
		return true
	}
	if cookie, err := r.Cookie(CookieName); err == nil && IsSupported(cookie.Value) {
		return true
	}
	_, matched := MatchLanguage(r.Header.Get("Accept-Language"))
	return matched
}

type fallbackTranslator struct {
	fallback *unknwoni18n.Locale
	current  *unknwoni18n.Locale
}

func (l *fallbackTranslator) Lang() string {
	return l.current.Lang()
}

func (l *fallbackTranslator) Description() string {
	return l.current.Description()
}

func (l *fallbackTranslator) Translate(key string, args ...interface{}) string {
	return l.current.TranslateWithFallback(l.fallback, key, args...)
}

// LocaleOf returns a Locale for the given language code, falling back to Simplified Chinese.
func LocaleOf(lang string) Locale {
	if IsSupported(lang) {
		if current, err := store.Locale(lang); err == nil {
			return &fallbackTranslator{fallback: fallbackLocale, current: current}
		}
	}
	return &fallbackTranslator{fallback: fallbackLocale, current: fallbackLocale}
}

// normalizeAcceptLanguage rewrites Accept-Language to the best supported canonical language name.
// flamego/i18n looks up locales using the matched tag's String(), which preserves region extensions
// (e.g. "en-u-rg-uszzzz" for "en-US") and fails to match "en".
func normalizeAcceptLanguage(r *http.Request) {
	header := r.Header.Get("Accept-Language")
	if header == "" {
		return
	}
	if matched, ok := MatchLanguage(header); ok {
		r.Header.Set("Accept-Language", matched)
	} else {
		r.Header.Del("Accept-Language")
	}
}

// stripLangSetCookie removes any Set-Cookie header for CookieName while keeping other cookies intact.
func stripLangSetCookie(headers http.Header) {
	cookies := headers.Values("Set-Cookie")
	if len(cookies) == 0 {
		return
	}
	prefix := CookieName + "="
	kept := make([]string, 0, len(cookies))
	for _, cookie := range cookies {
		if strings.HasPrefix(cookie, prefix) {
			continue
		}
		kept = append(kept, cookie)
	}
	if len(kept) == 0 {
		headers.Del("Set-Cookie")
	} else {
		headers["Set-Cookie"] = kept
	}
}

// Middleware injects the request's Locale via flamego/i18n, resolving ?lang, the lang cookie,
// Accept-Language, and finally falling back to Simplified Chinese.
func Middleware() flamego.Handler {
	sub, err := fs.Sub(localeFS, "locales")
	if err != nil {
		panic("i18n: " + err.Error())
	}
	handler := flamei18n.I18n(flamei18n.Options{
		FileSystem: http.FS(sub),
		Languages:  Languages,
		Default:    LangZhCN,
		NameFormat: "locale_%s.ini",
		// The frontend updates the cookie when switching languages on same-origin deployments.
		Cookie: flamei18n.CookieOptions{Name: CookieName, HTTPOnly: false},
	})
	return flamego.ContextInvoker(func(c flamego.Context) {
		explicit := HasExplicitLanguage(c.Request().Request)
		normalizeAcceptLanguage(c.Request().Request)
		if _, err := c.Invoke(handler); err != nil {
			panic("i18n: " + err.Error())
		}
		// Do not persist an inferred default language cookie before Contexter can apply the account's saved language.
		if !explicit {
			stripLangSetCookie(c.ResponseWriter().Header())
		}
	})
}

// ValidLanguage maps a Locale to the language.Tag used by govalid message templates.
func ValidLanguage(l Locale) language.Tag {
	if l == nil {
		return language.Chinese
	}
	switch l.Lang() {
	case LangEn:
		return language.English
	case LangJa:
		return language.Japanese
	case LangKo:
		return language.Korean
	default:
		return language.Chinese
	}
}

// FieldLabelKey returns the locale key for a form field name, e.g. "form_field::new_password" for NewPassword.
func FieldLabelKey(fieldName string) string {
	runes := []rune(fieldName)
	var b strings.Builder
	for i, r := range runes {
		if i > 0 && unicode.IsUpper(r) {
			prev := runes[i-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				b.WriteByte('_')
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return "form_field::" + b.String()
}

func registerValidationTemplates() {
	govalid.SetMessageTemplates(map[string]string{
		"required":       " cannot be empty",
		"min":            " must be at least {limit}}}",
		"max":            " must be at most {limit}}}",
		"minlen":         " must be at least {limit} characters}}",
		"maxlen":         " must be at most {limit} characters}}",
		"alpha":          " must contain only letters",
		"alphanumeric":   " must contain only letters or numbers",
		"alphadash":      " must contain only letters, numbers, or underscores",
		"firstCharAlpha": " must start with a letter",
		"lastUnderline":  " cannot end with an underscore",
		"email":          " is not a valid email address",
		"ipv4":           " is not a valid IPv4 address",
		"mobile":         " is not a valid mobile phone number",
		"tel":            " is not a valid telephone number",
		"phone":          " is not a valid phone number",
		"idcard":         " is not a valid ID card number",
		"equal":          " does not match",
		"list":           " is not a valid value",
	}, language.English)

	govalid.SetMessageTemplates(map[string]string{
		"required":              "は必須です",
		"min":                   "は{limit}以上である必要があります}}",
		"max":                   "は{limit}以下である必要があります}}",
		"minlen":                "は{limit}文字以上である必要があります}}",
		"maxlen":                "は{limit}文字以下である必要があります}}",
		"alpha":                 "は英字のみ使用できます",
		"alphanumeric":          "は英数字のみ使用できます",
		"alphadash":             "は英数字とアンダースコアのみ使用できます",
		"firstCharAlpha":        "の先頭文字は英字である必要があります",
		"lastUnderline":         "の末尾にアンダースコアは使用できません",
		"email":                 "のメールアドレス形式が正しくありません",
		"ipv4":                  "の IPv4 アドレス形式が正しくありません",
		"mobile":                "の携帯電話番号形式が正しくありません",
		"tel":                   "の電話番号形式が正しくありません",
		"phone":                 "の電話番号形式が正しくありません",
		"idcard":                "の身分証明書番号形式が正しくありません",
		"equal":                 "が一致しません",
		"list":                  "の値が無効です",
		"_checkerNotFound":      "の検証ルールが見つかりません}}",
		"_unknownErrorTemplate": "{{不明な検証エラー}}",
		"_paramError":           "の検証ルール引数が正しくありません}}",
		"_valueTypeError":       "のパラメータ型が正しくありません}}",
		"_fieldNotFound":        "{{フィールドが存在しません}}",
	}, language.Japanese)

	govalid.SetMessageTemplates(map[string]string{
		"required":              " 항목은 필수입니다",
		"min":                   " 값은 {limit} 이상이어야 합니다}}",
		"max":                   " 값은 {limit} 이하여야 합니다}}",
		"minlen":                "의 길이는 {limit}자 이상이어야 합니다}}",
		"maxlen":                "의 길이는 {limit}자 이하여야 합니다}}",
		"alpha":                 " 항목은 영문자만 포함해야 합니다",
		"alphanumeric":          " 항목은 영문자와 숫자만 포함해야 합니다",
		"alphadash":             " 항목은 영문자, 숫자, 밑줄(_)만 포함해야 합니다",
		"firstCharAlpha":        "의 첫 글자는 영문자여야 합니다",
		"lastUnderline":         "의 마지막 글자는 밑줄(_)일 수 없습니다",
		"email":                 " 형식이 올바르지 않습니다",
		"ipv4":                  "의 IPv4 주소 형식이 올바르지 않습니다",
		"mobile":                "의 휴대전화 번호 형식이 올바르지 않습니다",
		"tel":                   "의 전화번호 형식이 올바르지 않습니다",
		"phone":                 "의 전화번호 형식이 올바르지 않습니다",
		"idcard":                "의 신분증 번호 형식이 올바르지 않습니다",
		"equal":                 " 값이 일치하지 않습니다",
		"list":                  " 값이 올바르지 않습니다",
		"_checkerNotFound":      " 검증 규칙을 찾을 수 없습니다}}",
		"_unknownErrorTemplate": "{{알 수 없는 검증 오류}}",
		"_paramError":           " 검증 규칙 매개변수가 올바르지 않습니다}}",
		"_valueTypeError":       " 매개변수 유형이 올바르지 않습니다}}",
		"_fieldNotFound":        "{{필드가 존재하지 않습니다}}",
	}, language.Korean)
}
