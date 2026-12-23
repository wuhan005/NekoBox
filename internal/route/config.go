package route

import (
	"net/http"

	"github.com/sirupsen/logrus"
	"golang.org/x/mod/semver"

	"github.com/wuhan005/NekoBox/internal/captcha"
	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/context"
	"github.com/wuhan005/NekoBox/internal/response"
	"github.com/wuhan005/NekoBox/internal/settings"
)

type ConfigHandler struct{}

func NewConfigHandler() *ConfigHandler {
	return &ConfigHandler{}
}

// Get returns the public site configuration.
// @Summary Get the public site configuration
// @Tags Config
// @Produce json
// @Param appVersion query string false "Installed App version in va.b.c format, e.g. v1.8.0. Omit it to fetch only the policy."
// @Success 200 {object} response.GlobalConfig
// @Failure 400 {object} object{error=int,msg=string} "Invalid query or appVersion"
// @ID getGlobalConfig
// @Router /config [get]
func (*ConfigHandler) Get(ctx context.Context, v captcha.Verifier) error {
	ctx.ResponseWriter().Header().Set("Cache-Control", "no-store")

	icp, err := settings.GetString(ctx.Request().Context(), settings.KeyICP)
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get ICP setting")
	}

	changeLogURL, err := settings.GetString(ctx.Request().Context(), settings.KeyChangeLogURL)
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get change log URL setting")
	}

	config := response.GlobalConfig{
		ExternalURL:  conf.App.ExternalURL,
		ICP:          icp,
		ChangeLogURL: changeLogURL,
		Captcha:      response.CaptchaConfig{Type: v.Type()},
	}
	if config.Captcha.Type == captcha.TypeRecaptcha {
		config.Captcha.SiteKey = conf.Recaptcha.SiteKey
		config.Captcha.Domain = conf.Recaptcha.Domain
		if config.Captcha.Domain == "" {
			config.Captcha.Domain = "https://recaptcha.net"
		}
	}

	appVersion := ctx.Query("appVersion")
	if appVersion != "" && !settings.ValidAppVersion(appVersion) {
		return ctx.Error(http.StatusBadRequest, "config::invalid_app_version")
	}

	update, err := settings.GetAppUpdate(ctx.Request().Context())
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get App update setting")
	} else if update.LatestVersion != "" {
		config.AppUpdate = &response.AppUpdateConfig{
			LatestVersion:           update.LatestVersion,
			MinimumSupportedVersion: update.MinimumSupportedVersion,
			PromptEnabled:           update.PromptEnabled,
			UpdateURL:               update.UpdateURL,
			ReleaseNotes:            update.ReleaseNotes,
		}
		if appVersion != "" {
			switch {
			case update.MinimumSupportedVersion != "" && semver.Compare(appVersion, update.MinimumSupportedVersion) < 0:
				config.AppUpdate.Status = "required"
			case update.PromptEnabled && semver.Compare(appVersion, update.LatestVersion) < 0:
				config.AppUpdate.Status = "optional"
			default:
				config.AppUpdate.Status = "none"
			}
		}
	}

	return ctx.Success(config)
}
