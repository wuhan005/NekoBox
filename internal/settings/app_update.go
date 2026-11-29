package settings

import (
	"context"
	"net/url"
	"strings"

	"github.com/cockroachdb/errors"
	"golang.org/x/mod/semver"

	"github.com/wuhan005/NekoBox/internal/db"
)

// AppUpdatePolicy holds the fields that must be read and updated together.
type AppUpdatePolicy struct {
	LatestVersion           string `json:"latest_version,omitempty"`
	MinimumSupportedVersion string `json:"minimum_supported_version,omitempty"`
	PromptEnabled           bool   `json:"prompt_enabled,omitempty"`
	UpdateURL               string `json:"update_url,omitempty"`
	ReleaseNotes            string `json:"release_notes,omitempty"`
}

// ValidAppVersion accepts stable versions in va.b.c format.
func ValidAppVersion(version string) bool {
	return strings.Count(version, ".") == 2 && !strings.ContainsAny(version, "-+") && semver.IsValid(version)
}

func (update AppUpdatePolicy) validate() error {
	if update != (AppUpdatePolicy{}) && !ValidAppVersion(update.LatestVersion) {
		return errors.New("latest_version must be in va.b.c format when app updates are configured")
	}
	if minimum := update.MinimumSupportedVersion; minimum != "" {
		if !ValidAppVersion(minimum) {
			return errors.New("minimum_supported_version must be in va.b.c format")
		}
		if semver.Compare(minimum, update.LatestVersion) > 0 {
			return errors.New("minimum_supported_version must not exceed latest_version")
		}
	}
	if update.UpdateURL != "" {
		target, err := url.Parse(update.UpdateURL)
		if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil {
			return errors.New("update_url must be an absolute HTTPS URL without credentials")
		}
	} else if update.PromptEnabled || update.MinimumSupportedVersion != "" {
		return errors.New("update_url is required for optional prompts or required updates")
	}
	return nil
}

// GetAppUpdate reads and validates the current policy. A missing setting disables update prompts.
func GetAppUpdate(ctx context.Context) (AppUpdatePolicy, error) {
	setting, err := Store().Get(ctx, KeyAppUpdate)
	if errors.Is(err, db.ErrSystemSettingNotExist) {
		return AppUpdatePolicy{}, nil
	}
	if err != nil {
		return AppUpdatePolicy{}, err
	}
	var update AppUpdatePolicy
	if err := setting.AsJSON(&update); err != nil {
		return AppUpdatePolicy{}, err
	}
	if err := update.validate(); err != nil {
		return AppUpdatePolicy{}, err
	}
	return update, nil
}
