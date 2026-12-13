package response

import (
	"github.com/wuhan005/NekoBox/internal/db"
)

type MineQuestionsItem struct {
	ID         uint   `json:"id"`
	CreatedAt  Time   `json:"createdAt" format:"date-time"`
	Content    string `json:"content"`
	IsAnswered bool   `json:"isAnswered"`
	IsPrivate  bool   `json:"isPrivate"`
} // @name MineQuestionsItem

type MineQuestions struct {
	// Total counts all questions received, including private questions.
	Total int64 `json:"total"`
	// Cursor is passed to get the next page, empty if there are no questions.
	Cursor string `json:"cursor"`
	// Questions lists the received questions on this page.
	Questions []*MineQuestionsItem `json:"questions"`
} // @name MineQuestions

type MineSentQuestionsItem struct {
	// ID identifies the question in the recipient's box.
	ID uint `json:"id"`
	// CreatedAt records when the question was sent.
	CreatedAt Time `json:"createdAt" format:"date-time"`
	// Content is the original question text.
	Content string `json:"content"`
	// IsAnswered reports whether the recipient has answered.
	IsAnswered bool `json:"isAnswered"`
	// IsPrivate reports whether the answer is hidden from the public.
	IsPrivate bool `json:"isPrivate"`
	// TargetDomain is the recipient's box handle, empty if the account no longer exists.
	TargetDomain string `json:"targetDomain"`
	// TargetName is the recipient's display name, empty if the account no longer exists.
	TargetName string `json:"targetName"`
} // @name MineSentQuestionsItem

type MineSentQuestions struct {
	// Total counts all questions sent by the signed-in user.
	Total int64 `json:"total"`
	// Cursor is passed to get the next page, empty if there are no questions.
	Cursor string `json:"cursor"`
	// Questions lists the sent questions on this page.
	Questions []*MineSentQuestionsItem `json:"questions"`
} // @name MineSentQuestions

type MineProfile struct {
	Email string `json:"email"`
	Name  string `json:"name"`
} // @name MineProfile

type MineBoxSettings struct {
	Intro         string `json:"intro"`
	NotifyType    string `json:"notifyType" enums:"none,email"`
	AvatarURL     string `json:"avatarURL"`
	BackgroundURL string `json:"backgroundURL"`
} // @name MineBoxSettings

type HarassmentSettings struct {
	HarassmentSettingType db.HarassmentSettingType `json:"harassmentSettingType" swaggertype:"string" enums:"none,register_only"`
	BlockWords            string                   `json:"blockWords"`
} // @name HarassmentSettings

type ThemeSettings struct {
	// Theme is absent if the user has never chosen one.
	Theme db.ThemeType `json:"theme,omitempty" swaggertype:"string" enums:"auto,light,dark"`
} // @name ThemeSettings

type LanguageSettings struct {
	// Language is absent if no language is stored.
	Language string `json:"language,omitempty" enums:"zh-CN,en,ja,ko"`
} // @name LanguageSettings
