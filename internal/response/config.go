package response

import "github.com/wuhan005/NekoBox/internal/captcha"

type GlobalConfig struct {
	ExternalURL  string           `json:"externalURL"`
	ICP          string           `json:"icp"`
	ChangeLogURL string           `json:"changeLogURL"`
	Captcha      CaptchaConfig    `json:"captcha"`
	AppUpdate    *AppUpdateConfig `json:"appUpdate,omitempty"`
} // @name GlobalConfig

type CaptchaConfig struct {
	// Type selects the verification method for this site.
	Type captcha.Type `json:"type" swaggertype:"string" enums:"recaptcha,go_captcha"`
	// SiteKey is the public reCAPTCHA site key.
	SiteKey string `json:"siteKey,omitempty"`
	// Domain is the origin used to load the reCAPTCHA script.
	Domain string `json:"domain,omitempty"`
} // @name CaptchaConfig

type AppUpdateConfig struct {
	// LatestVersion is the newest available app version.
	LatestVersion string `json:"latestVersion" example:"v1.10.0"`
	// MinimumSupportedVersion is the oldest version that can continue without updating.
	MinimumSupportedVersion string `json:"minimumSupportedVersion,omitempty" example:"v1.8.0"`
	// PromptEnabled controls optional update prompts.
	PromptEnabled bool `json:"promptEnabled"`
	// UpdateURL opens the store, download page, or release page.
	UpdateURL string `json:"updateURL,omitempty"`
	// ReleaseNotes summarizes the changes in the latest version.
	ReleaseNotes string `json:"releaseNotes,omitempty"`
	// Status is required below the minimum, optional below the latest when prompts are enabled, or none otherwise. It is omitted if no appVersion is supplied.
	Status string `json:"status,omitempty" enums:"none,optional,required"`
} // @name AppUpdateConfig
