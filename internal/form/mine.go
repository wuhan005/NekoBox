package form

import (
	"mime/multipart"
)

type AnswerQuestion struct {
	Answer string                  `form:"answer" valid:"required;maxlen:1000"`
	Images []*multipart.FileHeader `form:"images[]"`
}

type QuestionVisible struct {
	Visible bool `json:"visible"`
} // @name QuestionVisible

type UpdateProfile struct {
	// Name is the display name shown on the question box.
	Name string `json:"name" valid:"required;maxlen:20"`
	// OldPassword is required only when changing the password.
	OldPassword string `json:"oldPassword,omitempty"`
	// NewPassword changes the password if it is not empty.
	NewPassword string `json:"newPassword,omitempty" valid:"maxlen:30"`
} // @name UpdateProfile

type UpdateBoxSettings struct {
	Intro      string                `form:"intro" valid:"required;maxlen:100"`
	NotifyType string                `form:"notifyType" valid:"required"`
	Avatar     *multipart.FileHeader `form:"avatar"`
	Background *multipart.FileHeader `form:"background"`
}

type UpdateHarassmentSettings struct {
	// HarassmentSettingType falls back to none if it is unknown.
	HarassmentSettingType string `json:"harassmentSettingType" enums:"none,register_only"`
	// BlockWords are at most 10 words separated by commas, each of them is at most 10 bytes.
	BlockWords string `json:"blockWords"`
} // @name UpdateHarassmentSettings

type UpdateThemeSettings struct {
	Theme string `json:"theme" enums:"auto,light,dark"`
} // @name UpdateThemeSettings

type UpdateLanguageSettings struct {
	Language string `json:"language" valid:"required" enums:"zh-CN,en,ja,ko"`
} // @name UpdateLanguageSettings
