// Copyright 2022 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package censor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/wuhan005/NekoBox/internal/i18n"
)

type ForbiddenType string

const (
	ForbiddenTypeSpam        ForbiddenType = "spam"
	ForbiddenTypeAd          ForbiddenType = "ad"
	ForbiddenTypePolitics    ForbiddenType = "politics"
	ForbiddenTypeTerrorism   ForbiddenType = "terrorism"
	ForbiddenTypeAbuse       ForbiddenType = "abuse"
	ForbiddenTypePorn        ForbiddenType = "porn"
	ForbiddenTypeFlood       ForbiddenType = "flood"
	ForbiddenTypeContraband  ForbiddenType = "contraband"
	ForbiddenTypeMeaningless ForbiddenType = "meaningless"
	ForbiddenTypeHarmful     ForbiddenType = "harmful"
)

func (f ForbiddenType) LocaleKey() string {
	return map[ForbiddenType]string{
		ForbiddenTypeSpam:        "censor::type_spam",
		ForbiddenTypeAd:          "censor::type_ad",
		ForbiddenTypePolitics:    "censor::type_politics",
		ForbiddenTypeTerrorism:   "censor::type_terrorism",
		ForbiddenTypeAbuse:       "censor::type_abuse",
		ForbiddenTypePorn:        "censor::type_porn",
		ForbiddenTypeFlood:       "censor::type_flood",
		ForbiddenTypeContraband:  "censor::type_contraband",
		ForbiddenTypeMeaningless: "censor::type_meaningless",
		ForbiddenTypeHarmful:     "censor::type_harmful",
	}[f]
}

type TextCensorResponse struct {
	SourceName    string          `json:"source_name"`
	Pass          bool            `json:"pass"`
	ForbiddenType ForbiddenType   `json:"forbidden_type"`
	Hint          string          `json:"hint"`
	Confidence    float64         `json:"confidence"`
	RawResponse   json.RawMessage `json:"raw_response"`
}

func (r *TextCensorResponse) ToJSON() []byte {
	jsonBytes, _ := json.Marshal(r)
	return jsonBytes
}

func (r *TextCensorResponse) ErrorMessage(l i18n.Locale) string {
	if l == nil {
		l = i18n.LocaleOf(i18n.LangZhCN)
	}
	errorMessage := l.Translate("censor::rejected")
	if key := r.ForbiddenType.LocaleKey(); key != "" {
		errorMessage += fmt.Sprintf(" [%s]", l.Translate(key))
	}
	if r.Hint != "" {
		errorMessage += l.Translate("censor::hint_suffix", r.Hint)
	}
	return errorMessage
}

type TextCensor interface {
	Censor(ctx context.Context, text string) (*TextCensorResponse, error)
	String() string
}

var TrustedHosts = []string{
	"xhslink.com", // Xiaohongshu
	"weibo.com",   // Weibo
	"b23.tv",      // Bilibili
}

// RemoveTrustedURL removes the trusted URL from the text,
// in order to bypass the URL censoring.
func RemoveTrustedURL(str string) string {
	for _, host := range TrustedHosts {
		for _, protocol := range []string{"http://", "https://"} {
			replaceText := fmt.Sprintf("%s%s", protocol, host)
			str = strings.ReplaceAll(str, replaceText, "")
		}
	}
	return str
}
