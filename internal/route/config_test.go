package route

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/response"
	"github.com/wuhan005/NekoBox/internal/settings"
)

// memorySystemSettings is an in-memory db.SystemSettingsStore that only supports Get.
type memorySystemSettings struct {
	db.SystemSettingsStore
	settings map[string]*db.SystemSetting
	readErr  error
}

func (s *memorySystemSettings) Get(_ context.Context, key string) (*db.SystemSetting, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	setting, ok := s.settings[key]
	if !ok {
		return nil, db.ErrSystemSettingNotExist
	}
	return setting, nil
}

func TestGlobalConfig(t *testing.T) {
	app, captcha, recaptcha, redis, systemSettings := conf.App, conf.Captcha, conf.Recaptcha, conf.Redis, db.SystemSettings
	t.Cleanup(func() {
		conf.App, conf.Captcha, conf.Recaptcha, conf.Redis, db.SystemSettings = app, captcha, recaptcha, redis, systemSettings
	})
	conf.App.ExternalURL = "https://box.example.com"
	conf.App.ICP = "Static ICP"
	conf.Recaptcha.SiteKey = "public-key"
	conf.Recaptcha.ServerKey = "private-key"
	conf.Recaptcha.VerifyURL = "https://internal.example/verify"
	conf.Redis.Addr = "" // Use the router's in-memory session store.
	store := &memorySystemSettings{settings: map[string]*db.SystemSetting{
		settings.KeyICP: {Key: settings.KeyICP, Type: db.SystemSettingTypeString, Value: "Example ICP"},
	}}
	db.SystemSettings = store

	for _, tt := range []struct {
		name, driver, domain, icp, wantCaptcha string
		readErr                                error
	}{
		{"default driver and domain", "", "", "Example ICP", `{"type":"recaptcha","siteKey":"public-key","domain":"https://recaptcha.net"}`, nil},
		{"custom script domain", "recaptcha", "https://www.recaptcha.net", "Example ICP", `{"type":"recaptcha","siteKey":"public-key","domain":"https://www.recaptcha.net"}`, nil},
		{"slide captcha", "go_captcha", "https://www.recaptcha.net", "Example ICP", `{"type":"go_captcha"}`, nil},
		{"settings read fails", "recaptcha", "", "", `{"type":"recaptcha","siteKey":"public-key","domain":"https://recaptcha.net"}`, context.DeadlineExceeded},
		{"ICP key is missing", "go_captcha", "", "", `{"type":"go_captcha"}`, db.ErrSystemSettingNotExist},
	} {
		t.Run(tt.name, func(t *testing.T) {
			conf.Captcha.Type, conf.Recaptcha.Domain = tt.driver, tt.domain
			store.readErr = tt.readErr
			router, err := New(nil, nil)
			require.NoError(t, err)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/config", nil))
			require.Equal(t, http.StatusOK, w.Code)
			require.JSONEq(t, `{"data":{"externalURL":"https://box.example.com","icp":"`+tt.icp+`","captcha":`+tt.wantCaptcha+`}}`, w.Body.String())
		})
	}
}

func TestGlobalConfigAppUpdate(t *testing.T) {
	redis, systemSettings := conf.Redis, db.SystemSettings
	t.Cleanup(func() { conf.Redis, db.SystemSettings = redis, systemSettings })
	conf.Redis.Addr = ""
	store := &memorySystemSettings{settings: map[string]*db.SystemSetting{
		settings.KeyICP: {Key: settings.KeyICP, Type: db.SystemSettingTypeString, Value: "Example ICP"},
	}}
	db.SystemSettings = store

	router, err := New(nil, nil)
	require.NoError(t, err)
	getConfig := func(query url.Values) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		path := "/api/config"
		if len(query) != 0 {
			path += "?" + query.Encode()
		}
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	t.Run("unconfigured", func(t *testing.T) {
		w := getConfig(url.Values{"appVersion": {"v1.8.0"}})
		require.Equal(t, http.StatusOK, w.Code)
		require.NotContains(t, w.Body.String(), `"appUpdate"`)
	})

	t.Run("invalid policy leaves the public config available", func(t *testing.T) {
		store.settings[settings.KeyAppUpdate] = &db.SystemSetting{
			Key: settings.KeyAppUpdate, Type: db.SystemSettingTypeJSON,
			Value: `{"latest_version":"v1.10.0","minimum_supported_version":"v1.8.0"}`,
		}
		w := getConfig(url.Values{"appVersion": {"v1.7.0"}})
		require.Equal(t, http.StatusOK, w.Code)
		require.NotContains(t, w.Body.String(), `"appUpdate"`)
	})

	for _, tt := range []struct {
		name, version, minimum, status string
		promptEnabled                  bool
	}{
		{"policy only", "", "v1.8.0", "", true},
		{"required takes precedence", "v1.7.9", "v1.8.0", "required", true},
		{"required with optional prompts disabled", "v1.7.9", "v1.8.0", "required", false},
		{"minimum version is supported", "v1.8.0", "v1.8.0", "optional", true},
		{"numeric order", "v1.9.9", "v1.8.0", "optional", true},
		{"latest", "v1.10.0", "v1.8.0", "none", true},
		{"newer than latest", "v2.0.0", "v1.8.0", "none", true},
		{"optional prompts disabled", "v1.9.9", "v1.8.0", "none", false},
		{"no minimum allows optional prompts", "v0.1.0", "", "optional", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			policy, err := json.Marshal(settings.AppUpdatePolicy{
				LatestVersion:           "v1.10.0",
				MinimumSupportedVersion: tt.minimum,
				PromptEnabled:           tt.promptEnabled,
				UpdateURL:               "https://example.com/app",
				ReleaseNotes:            "错误修复",
			})
			require.NoError(t, err)
			store.settings[settings.KeyAppUpdate] = &db.SystemSetting{
				Key: settings.KeyAppUpdate, Type: db.SystemSettingTypeJSON, Value: string(policy),
			}

			query := url.Values{}
			if tt.version != "" {
				query.Set("appVersion", tt.version)
			}
			w := getConfig(query)
			require.Equal(t, http.StatusOK, w.Code)
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			var result struct{ Data response.GlobalConfig }
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
			require.Equal(t, "Example ICP", result.Data.ICP)
			require.Equal(t, &response.AppUpdateConfig{
				LatestVersion:           "v1.10.0",
				MinimumSupportedVersion: tt.minimum,
				PromptEnabled:           tt.promptEnabled,
				UpdateURL:               "https://example.com/app",
				ReleaseNotes:            "错误修复",
				Status:                  tt.status,
			}, result.Data.AppUpdate)
			if tt.version == "" {
				require.NotContains(t, w.Body.String(), `"status"`)
			}
		})
	}

	for _, versions := range [][]string{{""}, {"1.8.0"}, {"v1.8"}, {"v1.08.0"}, {"v1.8.0-beta"}, {"v1.8.0+build"}, {"v1.8.0", "v1.7.0"}} {
		query := url.Values{"appVersion": versions}
		t.Run("invalid/"+query.Encode(), func(t *testing.T) {
			w := getConfig(query)
			require.Equal(t, http.StatusBadRequest, w.Code)
			require.JSONEq(t, `{"error":400,"msg":"appVersion 必须为 va.b.c 格式"}`, w.Body.String())
		})
	}

	t.Run("malformed query", func(t *testing.T) {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/config?appVersion=v1.8.%zz", nil))
		require.Equal(t, http.StatusBadRequest, w.Code)
	})
}
