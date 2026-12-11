package route

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/dbutil"
	"github.com/wuhan005/NekoBox/internal/response"
)

func TestThemeSettings(t *testing.T) {
	database, _ := dbutil.NewTestDB(t, &db.User{})
	users := db.Users
	captchaConfig, recaptchaConfig, redisConfig := conf.Captcha, conf.Recaptcha, conf.Redis
	t.Cleanup(func() {
		db.Users = users
		conf.Captcha, conf.Recaptcha, conf.Redis = captchaConfig, recaptchaConfig, redisConfig
	})
	db.Users = db.NewUsersStore(database)
	verifier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	t.Cleanup(verifier.Close)
	conf.Captcha.Type, conf.Recaptcha.VerifyURL, conf.Redis.Addr = "recaptcha", verifier.URL, ""

	user := db.User{Domain: "theme-user", Name: "Theme Owner", Email: "theme@example.com", Password: "test-password"}
	user.EncodePassword()
	require.NoError(t, database.Create(&user).Error)

	router, err := New(database, nil)
	require.NoError(t, err)
	const themePath = "/api/mine/settings/theme"
	do := func(method, sessionID, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(method, themePath, strings.NewReader(body))
		if sessionID != "" {
			request.Header.Set("Authorization", "Token "+sessionID)
		}
		router.ServeHTTP(recorder, request)
		return recorder
	}
	require.Equal(t, http.StatusUnauthorized, do(http.MethodGet, "", "").Code)
	require.Equal(t, http.StatusUnauthorized, do(http.MethodPut, "", `{"theme":"dark"}`).Code)

	signIn := httptest.NewRecorder()
	router.ServeHTTP(signIn, httptest.NewRequest(http.MethodPost, "/api/auth/sign-in", strings.NewReader(
		`{"email":"theme@example.com","password":"test-password","captcha":"test"}`,
	)))
	require.Equal(t, http.StatusOK, signIn.Code, signIn.Body.String())
	var auth struct{ Data response.SignIn }
	require.NoError(t, json.Unmarshal(signIn.Body.Bytes(), &auth))
	sessionID := auth.Data.SessionID

	unset := do(http.MethodGet, sessionID, "")
	require.Equal(t, http.StatusOK, unset.Code, unset.Body.String())
	require.JSONEq(t, `{"data":{}}`, unset.Body.String())

	unknown := do(http.MethodPut, sessionID, `{"theme":"sepia"}`)
	require.Equal(t, http.StatusBadRequest, unknown.Code, unknown.Body.String())

	updated := do(http.MethodPut, sessionID, `{"theme":"dark"}`)
	require.Equal(t, http.StatusOK, updated.Code, updated.Body.String())

	got := do(http.MethodGet, sessionID, "")
	require.Equal(t, http.StatusOK, got.Code, got.Body.String())
	require.JSONEq(t, `{"data":{"theme":"dark"}}`, got.Body.String())
}

func TestLanguageSettings(t *testing.T) {
	database, _ := dbutil.NewTestDB(t, &db.User{})
	users := db.Users
	captchaConfig, recaptchaConfig, redisConfig := conf.Captcha, conf.Recaptcha, conf.Redis
	t.Cleanup(func() {
		db.Users = users
		conf.Captcha, conf.Recaptcha, conf.Redis = captchaConfig, recaptchaConfig, redisConfig
	})
	db.Users = db.NewUsersStore(database)
	verifier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	t.Cleanup(verifier.Close)
	conf.Captcha.Type, conf.Recaptcha.VerifyURL, conf.Redis.Addr = "recaptcha", verifier.URL, ""

	user := db.User{Domain: "lang-user", Name: "Lang Owner", Email: "lang@example.com", Password: "test-password"}
	user.EncodePassword()
	require.NoError(t, database.Create(&user).Error)

	router, err := New(database, nil)
	require.NoError(t, err)
	const langPath = "/api/mine/settings/language"
	do := func(method, sessionID, body, acceptLang string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(method, langPath, strings.NewReader(body))
		if sessionID != "" {
			request.Header.Set("Authorization", "Token "+sessionID)
		}
		if acceptLang != "" {
			request.Header.Set("Accept-Language", acceptLang)
		}
		router.ServeHTTP(recorder, request)
		return recorder
	}

	unauthEn := do(http.MethodGet, "", "", "en-US")
	require.Equal(t, http.StatusUnauthorized, unauthEn.Code)
	require.Contains(t, unauthEn.Body.String(), "Please sign in first")

	signIn := httptest.NewRecorder()
	router.ServeHTTP(signIn, httptest.NewRequest(http.MethodPost, "/api/auth/sign-in", strings.NewReader(
		`{"email":"lang@example.com","password":"test-password","captcha":"test"}`,
	)))
	require.Equal(t, http.StatusOK, signIn.Code, signIn.Body.String())
	var auth struct{ Data response.SignIn }
	require.NoError(t, json.Unmarshal(signIn.Body.Bytes(), &auth))
	sessionID := auth.Data.SessionID
	require.Empty(t, auth.Data.Profile.Language)

	unset := do(http.MethodGet, sessionID, "", "")
	require.Equal(t, http.StatusOK, unset.Code, unset.Body.String())
	require.JSONEq(t, `{"data":{}}`, unset.Body.String())

	unknown := do(http.MethodPut, sessionID, `{"language":"fr"}`, "ja-JP")
	require.Equal(t, http.StatusBadRequest, unknown.Code, unknown.Body.String())
	require.Contains(t, unknown.Body.String(), "サポートされていない言語です")

	updated := do(http.MethodPut, sessionID, `{"language":"ja"}`, "")
	require.Equal(t, http.StatusOK, updated.Code, updated.Body.String())
	require.Contains(t, updated.Body.String(), "言語設定を更新しました")

	got := do(http.MethodGet, sessionID, "", "")
	require.Equal(t, http.StatusOK, got.Code, got.Body.String())
	require.JSONEq(t, `{"data":{"language":"ja"}}`, got.Body.String())

	// Subsequent sign-in returns the saved language on profile.
	signIn2 := httptest.NewRecorder()
	router.ServeHTTP(signIn2, httptest.NewRequest(http.MethodPost, "/api/auth/sign-in", strings.NewReader(
		`{"email":"lang@example.com","password":"test-password","captcha":"test"}`,
	)))
	require.Equal(t, http.StatusOK, signIn2.Code, signIn2.Body.String())
	var auth2 struct{ Data response.SignIn }
	require.NoError(t, json.Unmarshal(signIn2.Body.Bytes(), &auth2))
	require.Equal(t, "ja", auth2.Data.Profile.Language)

	// Without explicit language headers, authenticated API responses fall back to user's saved language
	// and do not emit a default lang cookie that would override the saved preference on later requests.
	badTheme := httptest.NewRecorder()
	badThemeReq := httptest.NewRequest(http.MethodPut, "/api/mine/settings/theme", strings.NewReader(`{"theme":"sepia"}`))
	badThemeReq.Header.Set("Authorization", "Token "+sessionID)
	router.ServeHTTP(badTheme, badThemeReq)
	require.Equal(t, http.StatusBadRequest, badTheme.Code)
	require.Contains(t, badTheme.Body.String(), "不明なテーマです")
	for _, cookie := range badTheme.Result().Cookies() {
		require.NotEqual(t, "lang", cookie.Name)
	}
}

func TestExportAccountData(t *testing.T) {
	database, _ := dbutil.NewTestDB(t, &db.User{}, &db.Question{})
	users, questions := db.Users, db.Questions
	captchaConfig, recaptchaConfig, redisConfig := conf.Captcha, conf.Recaptcha, conf.Redis
	t.Cleanup(func() {
		db.Users, db.Questions = users, questions
		conf.Captcha, conf.Recaptcha, conf.Redis = captchaConfig, recaptchaConfig, redisConfig
	})
	db.Users = db.NewUsersStore(database)
	db.Questions = db.NewQuestionsStore(database)
	verifier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	t.Cleanup(verifier.Close)
	conf.Captcha.Type, conf.Recaptcha.VerifyURL, conf.Redis.Addr = "recaptcha", verifier.URL, ""

	user := db.User{Domain: "export-user", Name: "Export Owner", Email: "export@example.com", Password: "test-password", Intro: "Ask away"}
	user.EncodePassword()
	require.NoError(t, database.Create(&user).Error)
	require.NoError(t, database.Create(&[]db.Question{
		{UserID: user.ID, Content: "Public question", Answer: "Public answer"},
		{UserID: user.ID, Content: "Private question", Answer: "Private answer", IsPrivate: true},
		{UserID: user.ID, Content: "Unanswered question"},
		{UserID: user.ID + 1, Content: "Another user's question", Answer: "Another user's answer"},
	}).Error)

	router, err := New(database, nil)
	require.NoError(t, err)
	const exportPath = "/api/mine/settings/export-data"
	unauthorized := httptest.NewRecorder()
	router.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, exportPath, nil))
	require.Equal(t, http.StatusUnauthorized, unauthorized.Code)

	signIn := httptest.NewRecorder()
	router.ServeHTTP(signIn, httptest.NewRequest(http.MethodPost, "/api/auth/sign-in", strings.NewReader(
		`{"email":"export@example.com","password":"test-password","captcha":"test"}`,
	)))
	require.Equal(t, http.StatusOK, signIn.Code, signIn.Body.String())
	var auth struct{ Data response.SignIn }
	require.NoError(t, json.Unmarshal(signIn.Body.Bytes(), &auth))
	require.NotEmpty(t, auth.Data.SessionID)

	export := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, exportPath, nil)
	request.Header.Set("Authorization", "Token "+auth.Data.SessionID)
	router.ServeHTTP(export, request)
	require.Equal(t, http.StatusOK, export.Code)
	require.Equal(t, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", export.Header().Get("Content-Type"))
	require.Regexp(t, `^attachment; filename\*=UTF-8''.*-export-user-\d{14}\.xlsx$`, export.Header().Get("Content-Disposition"))

	workbook, err := excelize.OpenReader(bytes.NewReader(export.Body.Bytes()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = workbook.Close() })
	require.ElementsMatch(t, []string{"账号信息", "提问"}, workbook.GetSheetList())
	for cell, expected := range map[string]string{"B2": user.Email, "B3": user.Name, "B4": user.Domain, "B5": user.Intro} {
		value, err := workbook.GetCellValue("账号信息", cell)
		require.NoError(t, err)
		require.Equal(t, expected, value, cell)
	}
	rows, err := workbook.GetRows("提问")
	require.NoError(t, err)
	require.Len(t, rows, 4)
	require.Equal(t, []string{"提问时间", "问题", "回答"}, rows[0])
	entries := make(map[string]string, len(rows)-1)
	for _, row := range rows[1:] {
		require.GreaterOrEqual(t, len(row), 2)
		entries[row[1]] = ""
		if len(row) == 3 {
			entries[row[1]] = row[2]
		}
	}
	require.Equal(t, map[string]string{
		"Public question": "Public answer", "Private question": "Private answer", "Unanswered question": "",
	}, entries)
}
