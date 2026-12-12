package response

type UserProfile struct {
	// UID is the public identifier of the box owner.
	UID string `json:"uid"`
	// Name is the display name of the box owner.
	Name string `json:"name"`
	// Avatar is the URL of the owner's avatar.
	Avatar string `json:"avatar"`
	// Domain is the handle used in the public box URL.
	Domain string `json:"domain"`
	// Background is the URL of the box background image.
	Background string `json:"background"`
	// Intro is the introduction displayed on the box.
	Intro string `json:"intro"`
	// HarassmentSetting controls whether visitors must sign in to ask a question.
	HarassmentSetting string `json:"harassmentSetting" enums:"none,register_only"`
	// Features contains the box owner's active subscription benefits.
	Features map[string]any `json:"features"`
	// ViewerImageLimit is the number of images the current visitor may attach per question or answer.
	ViewerImageLimit int `json:"viewerImageLimit"`
} // @name UserProfile

type PageQuestionsItem struct {
	ID        uint   `json:"id"`
	CreatedAt Time   `json:"createdAt" format:"date-time"`
	Content   string `json:"content"`
	Answer    string `json:"answer"`
} // @name PageQuestionsItem

type PageQuestions struct {
	// Total counts the publicly visible answered questions in this box.
	Total int64 `json:"total"`
	// Cursor is passed to get the next page, empty if there are no questions.
	Cursor string `json:"cursor"`
	// Questions lists the public questions and answers on this page.
	Questions []*PageQuestionsItem `json:"questions"`
} // @name PageQuestions

type PageQuestion struct {
	ID                uint     `json:"id"`
	IsOwner           bool     `json:"isOwner"`
	CreatedAt         Time     `json:"createdAt" format:"date-time"`
	AnsweredAt        Time     `json:"answeredAt" format:"date-time"`
	Content           string   `json:"content"`
	Answer            string   `json:"answer"`
	QuestionImageURLs []string `json:"questionImageURLs"`
	AnswerImageURLs   []string `json:"answerImageURLs"`
	HasReplyEmail     bool     `json:"hasReplyEmail"`
	IsPrivate         bool     `json:"isPrivate"`
} // @name PageQuestion
