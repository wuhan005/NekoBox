package route

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/opentelemetry-go-extra/otelgorm"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	semconv "go.opentelemetry.io/otel/semconv/v1.12.0"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/dbutil"
	"github.com/wuhan005/NekoBox/internal/i18n"
	"github.com/wuhan005/NekoBox/internal/response"
	"github.com/wuhan005/NekoBox/internal/settings"
	"github.com/wuhan005/NekoBox/internal/tracing"
)

func newAuthTestRouter(t *testing.T, database *gorm.DB) http.Handler {
	t.Helper()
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

	router, err := New(database, nil)
	require.NoError(t, err)
	return router
}

func TestSignUpTracing(t *testing.T) {
	database, _ := dbutil.NewTestDB(t, &db.User{})
	sqlLog := logger.Recorder.New()
	database.Logger = sqlLog
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(tracing.FilterExpectedErrors(provider))
	hooks := logrus.StandardLogger().ReplaceHooks(make(logrus.LevelHooks))
	logrus.AddHook(tracing.LogHook())
	systemSettings := db.SystemSettings
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		logrus.StandardLogger().ReplaceHooks(hooks)
		db.SystemSettings = systemSettings
		assert.NoError(t, provider.Shutdown(context.Background()))
	})
	db.SystemSettings = &memorySystemSettings{settings: map[string]*db.SystemSetting{
		settings.KeyDefaultAvatar:     {Type: db.SystemSettingTypeString},
		settings.KeyDefaultBackground: {Type: db.SystemSettingTypeString},
	}}
	require.NoError(t, database.Use(otelgorm.NewPlugin(otelgorm.WithoutMetrics())))
	router := newAuthTestRouter(t, database)

	signUp := func(t *testing.T, email, domain string, status int, messageKey string) {
		t.Helper()
		start := len(recorder.Ended())
		body := fmt.Sprintf(`{"email":%q,"domain":%q,"name":"Alice","password":"test-password","repeatPassword":"test-password","captcha":"test"}`, email, domain)
		request := httptest.NewRequest(http.MethodPost, "/api/auth/sign-up", strings.NewReader(body))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request)
		require.Equal(t, status, w.Code, w.Body.String())
		if messageKey != "" {
			var payload struct{ Msg string }
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
			assert.Equal(t, i18n.LocaleOf(i18n.LangZhCN).Translate(messageKey), payload.Msg)
		}

		spans := recorder.Ended()[start:]
		require.Len(t, spans, 2)
		insert, httpSpan := spans[0], spans[1]
		assert.Equal(t, "gorm.Create", insert.Name())
		assert.Equal(t, httpSpan.SpanContext(), insert.Parent())
		assert.Contains(t, httpSpan.Attributes(), semconv.HTTPStatusCodeKey.Int(status))
		assert.Contains(t, sqlLog.SQL, "INSERT INTO")
		if status == http.StatusInternalServerError {
			assert.Error(t, sqlLog.Err)
			assert.Equal(t, codes.Error, insert.Status().Code)
			assert.Equal(t, codes.Error, httpSpan.Status().Code)
			require.Len(t, insert.Events(), 1)
			assert.Equal(t, "exception", insert.Events()[0].Name)
			require.Len(t, httpSpan.Events(), 1)
			assert.Equal(t, "log", httpSpan.Events()[0].Name)
			return
		}
		assert.NoError(t, sqlLog.Err)
		assert.Equal(t, codes.Unset, insert.Status().Code)
		assert.Empty(t, insert.Events())
		assert.Equal(t, codes.Unset, httpSpan.Status().Code)
		assert.Empty(t, httpSpan.Events())
	}

	signUp(t, "alice@example.com", "alice", http.StatusOK, "")
	t.Run("duplicate email", func(t *testing.T) {
		signUp(t, "alice@example.com", "bob", http.StatusBadRequest, "auth::duplicate_email")
	})
	t.Run("duplicate domain", func(t *testing.T) {
		signUp(t, "bob@example.com", "alice", http.StatusBadRequest, "auth::duplicate_domain")
	})
	t.Run("repeated submission", func(t *testing.T) {
		// Either unique index can reject an identical request.
		signUp(t, "alice@example.com", "alice", http.StatusBadRequest, "")
	})
	t.Run("same constraint outside registration", func(t *testing.T) {
		start := len(recorder.Ended())
		err := database.Create(&db.User{Email: "bob@example.com", Domain: "alice"}).Error
		require.True(t, dbutil.IsUniqueViolation(err, "idx_users_domain_unique"))
		assert.ErrorIs(t, sqlLog.Err, err)
		spans := recorder.Ended()[start:]
		require.Len(t, spans, 1)
		assert.Equal(t, codes.Error, spans[0].Status().Code)
		require.Len(t, spans[0].Events(), 1)
		assert.Equal(t, "exception", spans[0].Events()[0].Name)
	})
	t.Run("check constraint", func(t *testing.T) {
		require.NoError(t, database.Exec("ALTER TABLE users ADD CONSTRAINT test_domain CHECK (domain <> 'blocked')").Error)
		signUp(t, "bob@example.com", "blocked", http.StatusInternalServerError, "common::internal_error")
	})
	t.Run("unexpected unique constraint", func(t *testing.T) {
		require.NoError(t, database.Exec("CREATE UNIQUE INDEX test_unique_version ON users (session_version)").Error)
		signUp(t, "bob@example.com", "bob", http.StatusInternalServerError, "common::internal_error")
		assert.True(t, dbutil.IsUniqueViolation(sqlLog.Err, "test_unique_version"))
	})
}

func TestSessionRevocation(t *testing.T) {
	database, _ := dbutil.NewTestDB(t, &db.User{})
	router := newAuthTestRouter(t, database)

	createUser := func(t *testing.T, email string) *db.User {
		user := db.User{Domain: strings.Split(email, "@")[0], Name: "Session Owner", Email: email, Password: "old-password"}
		user.EncodePassword()
		require.NoError(t, database.Create(&user).Error)
		return &user
	}
	signIn := func(t *testing.T, email, password string) string {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/auth/sign-in", strings.NewReader(
			`{"email":"`+email+`","password":"`+password+`","captcha":"test"}`,
		)))
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		var auth struct{ Data response.SignIn }
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &auth))
		require.NotEmpty(t, auth.Data.SessionID)
		return auth.Data.SessionID
	}
	do := func(method, path, sessionID, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Token "+sessionID)
		router.ServeHTTP(recorder, request)
		return recorder
	}
	profileStatus := func(sessionID string) int {
		return do(http.MethodGet, "/api/mine/settings/profile", sessionID, "").Code
	}

	t.Run("sign out", func(t *testing.T) {
		createUser(t, "sign-out@example.com")
		current := signIn(t, "sign-out@example.com", "old-password")
		other := signIn(t, "sign-out@example.com", "old-password")

		require.Equal(t, http.StatusOK, do(http.MethodPost, "/api/auth/sign-out", current, "").Code)
		require.Equal(t, http.StatusUnauthorized, profileStatus(current))
		require.Equal(t, http.StatusOK, profileStatus(other))

		require.Equal(t, http.StatusOK, do(http.MethodPost, "/api/auth/sign-out", current, "").Code)
	})

	t.Run("change password", func(t *testing.T) {
		createUser(t, "change-password@example.com")
		current := signIn(t, "change-password@example.com", "old-password")
		other := signIn(t, "change-password@example.com", "old-password")

		wrongPassword := do(http.MethodPut, "/api/mine/settings/profile", current, `{"name":"Session Owner","oldPassword":"wrong-password","newPassword":"new-password"}`)
		require.Equal(t, http.StatusBadRequest, wrongPassword.Code, wrongPassword.Body.String())
		require.Equal(t, http.StatusOK, profileStatus(other))

		changed := do(http.MethodPut, "/api/mine/settings/profile", current, `{"name":"Session Owner","oldPassword":"old-password","newPassword":"new-password"}`)
		require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
		require.Equal(t, http.StatusOK, profileStatus(current))
		require.Equal(t, http.StatusUnauthorized, profileStatus(other))
		require.Equal(t, http.StatusUnauthorized, profileStatus(other))

		renamed := do(http.MethodPut, "/api/mine/settings/profile", current, `{"name":"Renamed Owner"}`)
		require.Equal(t, http.StatusOK, renamed.Code, renamed.Body.String())
		require.Equal(t, http.StatusOK, profileStatus(current))
		require.Equal(t, http.StatusOK, profileStatus(signIn(t, "change-password@example.com", "new-password")))
	})

	t.Run("recover password", func(t *testing.T) {
		user := createUser(t, "recover-password@example.com")
		first := signIn(t, "recover-password@example.com", "old-password")
		second := signIn(t, "recover-password@example.com", "old-password")

		require.NoError(t, db.Users.UpdatePassword(context.Background(), user.ID, "new-password"))
		require.Equal(t, http.StatusUnauthorized, profileStatus(first))
		require.Equal(t, http.StatusUnauthorized, profileStatus(second))
		require.Equal(t, http.StatusUnauthorized, do(http.MethodPut, "/api/mine/settings/profile", first, `{"name":"Stale Token"}`).Code)
		require.Equal(t, http.StatusOK, profileStatus(signIn(t, "recover-password@example.com", "new-password")))
	})

	t.Run("stale session version", func(t *testing.T) {
		createUser(t, "legacy-session@example.com")
		sessionID := signIn(t, "legacy-session@example.com", "old-password")
		require.NoError(t, database.Model(&db.User{}).Where("email = ?", "legacy-session@example.com").Update("session_version", 1).Error)
		require.Equal(t, http.StatusUnauthorized, profileStatus(sessionID))
	})
}
