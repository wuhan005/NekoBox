package conf

import (
	"net/url"
	"strings"

	"github.com/cockroachdb/errors"
	"golang.org/x/mod/semver"
	"gopkg.in/ini.v1"
)

type appUpdateConfig struct {
	LatestVersion           string `ini:"latest_version"`
	MinimumSupportedVersion string `ini:"minimum_supported_version"`
	PromptEnabled           bool   `ini:"prompt_enabled"`
	UpdateURL               string `ini:"update_url"`
	ReleaseNotes            string `ini:"release_notes"`
}

// ValidAppVersion accepts stable versions in va.b.c format.
func ValidAppVersion(version string) bool {
	return strings.Count(version, ".") == 2 && !strings.ContainsAny(version, "-+") && semver.IsValid(version)
}

func loadAppUpdate(section *ini.Section) error {
	var update appUpdateConfig
	if err := section.StrictMapTo(&update); err != nil {
		return errors.Wrap(err, "map 'app_update'")
	}
	if update != (appUpdateConfig{}) && !ValidAppVersion(update.LatestVersion) {
		return errors.New("app_update.latest_version must be in va.b.c format when app updates are configured")
	}
	if minimum := update.MinimumSupportedVersion; minimum != "" {
		if !ValidAppVersion(minimum) {
			return errors.New("app_update.minimum_supported_version must be in va.b.c format")
		}
		if semver.Compare(minimum, update.LatestVersion) > 0 {
			return errors.New("app_update.minimum_supported_version must not exceed latest_version")
		}
	}
	if update.UpdateURL != "" {
		target, err := url.Parse(update.UpdateURL)
		if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil {
			return errors.New("app_update.update_url must be an absolute HTTPS URL without credentials")
		}
	} else if update.PromptEnabled || update.MinimumSupportedVersion != "" {
		return errors.New("app_update.update_url is required for optional prompts or required updates")
	}
	AppUpdate = update
	return nil
}
