package settings

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAppUpdatePolicyValidation(t *testing.T) {
	const updateURL = "https://example.com/app"
	for _, tt := range []struct {
		name      string
		policy    AppUpdatePolicy
		wantError string
	}{
		{"latest only", AppUpdatePolicy{LatestVersion: "v1.10.0"}, ""},
		{"optional prompts", AppUpdatePolicy{LatestVersion: "v1.10.0", PromptEnabled: true, UpdateURL: updateURL}, ""},
		{"minimum equals latest", AppUpdatePolicy{LatestVersion: "v1.10.0", MinimumSupportedVersion: "v1.10.0", UpdateURL: updateURL}, ""},
		{"missing latest", AppUpdatePolicy{MinimumSupportedVersion: "v1.2.0"}, "latest_version"},
		{"short latest", AppUpdatePolicy{LatestVersion: "v1.2"}, "latest_version"},
		{"invalid minimum", AppUpdatePolicy{LatestVersion: "v1.10.0", MinimumSupportedVersion: "v1.2.0-rc.1"}, "minimum_supported_version"},
		{"minimum above latest", AppUpdatePolicy{LatestVersion: "v1.9.0", MinimumSupportedVersion: "v1.10.0"}, "must not exceed latest_version"},
		{"optional prompt lacks destination", AppUpdatePolicy{LatestVersion: "v1.10.0", PromptEnabled: true}, "update_url is required"},
		{"required update lacks destination", AppUpdatePolicy{LatestVersion: "v1.10.0", MinimumSupportedVersion: "v1.2.0"}, "update_url is required"},
		{"non-HTTPS destination", AppUpdatePolicy{LatestVersion: "v1.10.0", UpdateURL: "http://example.com/app"}, "must be an absolute HTTPS URL"},
		{"relative destination", AppUpdatePolicy{LatestVersion: "v1.10.0", UpdateURL: "/app"}, "must be an absolute HTTPS URL"},
		{"credentialed destination", AppUpdatePolicy{LatestVersion: "v1.10.0", UpdateURL: "https://user:pass@example.com/app"}, "without credentials"},
		{"cleared settings", AppUpdatePolicy{}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.policy.validate()
			if tt.wantError != "" {
				require.ErrorContains(t, err, tt.wantError)
				return
			}
			require.NoError(t, err)
		})
	}
}
