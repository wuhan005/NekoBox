package conf

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/ini.v1"
)

func TestLoadAppUpdate(t *testing.T) {
	previous := AppUpdate
	t.Cleanup(func() { AppUpdate = previous })

	for _, tt := range []struct {
		name, settings, wantError string
	}{
		{"latest only", "latest_version=v1.10.0", ""},
		{"optional prompts", "latest_version=v1.10.0\nprompt_enabled=true\nupdate_url=https://example.com/app", ""},
		{"minimum equals latest", "latest_version=v1.10.0\nminimum_supported_version=v1.10.0\nupdate_url=https://example.com/app", ""},
		{"missing latest", "minimum_supported_version=v1.2.0", "app_update.latest_version"},
		{"short latest", "latest_version=v1.2", "app_update.latest_version"},
		{"invalid minimum", "latest_version=v1.10.0\nminimum_supported_version=v1.2.0-rc.1", "app_update.minimum_supported_version"},
		{"minimum above latest", "latest_version=v1.9.0\nminimum_supported_version=v1.10.0", "must not exceed latest_version"},
		{"invalid boolean", "latest_version=v1.10.0\nprompt_enabled=maybe", "prompt_enabled"},
		{"optional prompt lacks destination", "latest_version=v1.10.0\nprompt_enabled=true", "app_update.update_url is required"},
		{"required update lacks destination", "latest_version=v1.10.0\nminimum_supported_version=v1.2.0", "app_update.update_url is required"},
		{"non-HTTPS destination", "latest_version=v1.10.0\nupdate_url=http://example.com/app", "must be an absolute HTTPS URL"},
		{"relative destination", "latest_version=v1.10.0\nupdate_url=/app", "must be an absolute HTTPS URL"},
		{"cleared settings", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			file, err := ini.Load([]byte("[app_update]\n" + tt.settings))
			require.NoError(t, err)
			before := AppUpdate
			err = loadAppUpdate(file.Section("app_update"))
			if tt.wantError != "" {
				require.ErrorContains(t, err, tt.wantError)
				require.Equal(t, before, AppUpdate)
				return
			}
			require.NoError(t, err)
			if tt.settings == "" {
				require.Zero(t, AppUpdate)
			} else {
				require.Equal(t, "v1.10.0", AppUpdate.LatestVersion)
			}
		})
	}
}
