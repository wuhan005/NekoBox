package route

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/cockroachdb/errors"
	"github.com/flamego/cache"
	"github.com/samber/lo"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/wuhan005/NekoBox/internal/captcha"
	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/context"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/dbutil"
	"github.com/wuhan005/NekoBox/internal/form"
	"github.com/wuhan005/NekoBox/internal/imageupload"
	"github.com/wuhan005/NekoBox/internal/mail"
	"github.com/wuhan005/NekoBox/internal/response"
	"github.com/wuhan005/NekoBox/internal/security/censor"
	"github.com/wuhan005/NekoBox/internal/storage"
)

type UserHandler struct {
	notifications *sync.WaitGroup
}

func (*UserHandler) Domainer(ctx context.Context) error {
	domain := ctx.Param("domain")
	pageUser, err := db.Users.GetByDomain(ctx.Request().Context(), domain)
	if err != nil {
		if errors.Is(err, db.ErrUserNotExists) {
			return ctx.Error(http.StatusNotFound, "user::box_not_found")
		}

		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get user by domain")
		return ctx.ServerError()
	}

	ctx.Map(pageUser)
	return nil
}

func (*UserHandler) OwnerRequired(ctx context.Context, pageUser *db.User) error {
	if ctx.IsSignedIn && pageUser.ID == ctx.User.ID {
		return nil
	}
	return ctx.Error(http.StatusForbidden, "common::forbidden")
}

// Profile
// @Summary Get the profile of a question box
// @Tags Question Box
// @Produce json
// @Param domain path string true "Domain of the question box"
// @Success 200 {object} response.UserProfile
// @Failure 404 {string} string "The question box does not exist"
// @Failure 500 {string} string "Internal server error"
// @ID getUserProfile
// @Router /users/{domain}/profile [get]
func (*UserHandler) Profile(ctx context.Context, pageUser *db.User) error {
	requestContext := ctx.Request().Context()
	now := dbutil.Now()
	features, err := db.SubscriptionFeatures.ListForUser(requestContext, pageUser.ID, now)
	if err != nil {
		logrus.WithContext(requestContext).WithError(err).Error("Failed to list subscription features")
		features = map[string]any{}
	}

	var viewerFeatures map[string]any
	if ctx.IsSignedIn {
		if ctx.User.ID == pageUser.ID {
			viewerFeatures = features
		} else {
			viewerFeatures, err = db.SubscriptionFeatures.ListForUser(requestContext, ctx.User.ID, now)
			if err != nil {
				logrus.WithContext(requestContext).WithError(err).Error("Failed to list viewer features")
			}
		}
	}
	ctx.ResponseWriter().Header().Set("Cache-Control", "private, no-store")
	return ctx.Success(&response.UserProfile{
		UID:               pageUser.UID,
		Name:              pageUser.Name,
		Avatar:            pageUser.Avatar,
		Domain:            pageUser.Domain,
		Background:        pageUser.Background,
		Intro:             pageUser.Intro,
		HarassmentSetting: string(pageUser.EffectiveHarassmentSetting()),
		Features:          features,
		ViewerImageLimit:  db.QuestionImageLimit(viewerFeatures),
	})
}

// ListQuestions
// @Summary List the answered public questions of a question box
// @Tags Question Box
// @Produce json
// @Param domain path string true "Domain of the question box"
// @Param cursor query string false "Cursor returned by the previous page, empty for the first page"
// @Param pageSize query int false "Page size, defaults to 20 and at most 100"
// @Success 200 {object} response.PageQuestions
// @Failure 404 {string} string "The question box does not exist"
// @Failure 500 {string} string "Internal server error"
// @ID listUserQuestions
// @Router /users/{domain}/questions [get]
func (*UserHandler) ListQuestions(ctx context.Context, pageUser *db.User) error {
	pageSize := ctx.QueryInt("pageSize")
	cursorValue := ctx.Query("cursor")

	total, err := db.Questions.Count(ctx.Request().Context(), pageUser.ID, db.GetQuestionsCountOptions{
		FilterAnswered: true,
		ShowPrivate:    false,
	})
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get questions count")
		return ctx.ServerError()
	}

	questions, err := db.Questions.GetByUserID(ctx.Request().Context(), pageUser.ID, db.GetQuestionsByUserIDOptions{
		Cursor: &dbutil.Cursor{
			Value:    cursorValue,
			PageSize: pageSize,
		},
		FilterAnswered: true,
		ShowPrivate:    false,
	})
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get questions by user ID")
		return ctx.ServerError()
	}

	respQuestions := lo.Map(questions, func(question *db.Question, _ int) *response.PageQuestionsItem {
		return &response.PageQuestionsItem{
			ID:        question.ID,
			CreatedAt: response.Time(question.CreatedAt),
			Content:   question.Content,
			Answer:    question.Answer,
		}
	})

	var cursor string
	if len(questions) > 0 {
		cursor = strconv.Itoa(int(questions[len(questions)-1].ID))
	}

	return ctx.Success(&response.PageQuestions{
		Total:     total,
		Cursor:    cursor,
		Questions: respQuestions,
	})
}

// PostQuestion
// @Summary Ask a question
// @Tags Question Box
// @Description Signing in is required if the owner only allows registered users to ask.
// @Accept multipart/form-data
// @Produce json
// @Param domain path string true "Domain of the question box"
// @Param content formData string true "Content of the question, at most 1000 characters"
// @Param receiveReplyEmail formData string false "Email to notify when the question is answered"
// @Param isPrivate formData boolean false "Whether to keep the question private after it is answered"
// @Param images[] formData []file false "Up to viewerImageLimit images, 5 MiB each." collectionFormat(multi)
// @Param captcha formData string true "Captcha token"
// @Success 200 {string} string "Message with the HTML link to view the question privately"
// @Failure 400 {string} string "Invalid form, captcha failed, signing in is required, too many images, an image is too large, or the content is blocked"
// @Failure 404 {string} string "The question box does not exist"
// @Failure 500 {string} string "Internal server error"
// @ID postQuestion
// @Router /users/{domain}/questions [post]
func (h *UserHandler) PostQuestion(ctx context.Context, pageUser *db.User, v captcha.Verifier, c cache.Cache, tx dbutil.Transactor, f form.PostQuestion) error {
	if !ctx.IsSignedIn && pageUser.HarassmentSetting == db.HarassmentSettingTypeRegisterOnly {
		return ctx.Error(http.StatusBadRequest, "user::register_only")
	}

	receiveReplyEmail := f.ReceiveReplyEmail
	if receiveReplyEmail != "" {
		// Check the email address is valid.
		if msg, ok := form.Validate(ctx.Locale(), struct {
			Email string `valid:"required;email"`
		}{
			Email: receiveReplyEmail,
		}); !ok {
			return ctx.ErrorMessage(http.StatusBadRequest, msg)
		}
	}

	// Try to get current logged user.
	var askerUserID uint
	if ctx.IsSignedIn {
		askerUserID = ctx.User.ID
	}

	pendingImages, err := imageupload.ValidateForQuestion(ctx.Request().Context(), askerUserID, f.Images)
	if err != nil {
		return questionImageError(ctx, err)
	}

	verifyCaptchaToken(ctx, v, c, f.Captcha)
	if ctx.ResponseWriter().Written() {
		return nil
	}

	content := f.Content
	// 🚨 User's block words check.
	if len(pageUser.BlockWords) > 0 {
		blockWords := strings.Split(pageUser.BlockWords, ",")
		for _, word := range blockWords {
			if strings.Contains(content, word) {
				return ctx.Error(http.StatusBadRequest, "user::blocked_word")
			}
		}
	}

	// 🚨 Content security check.
	censorResponse, err := censor.Text(ctx.Request().Context(), content)
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to censor text")
	} else if !censorResponse.Pass {
		return ctx.ErrorMessage(http.StatusBadRequest, censorResponse.ErrorMessage(ctx.Locale()))
	}

	// ⚠️ Here is the aliyun CDN origin IP header.
	// A security problem may occur if the CDN is enabled and users can modify the header.
	fromIP := ctx.Request().Header.Get("Ali-CDN-Real-IP")
	if fromIP == "" {
		fromIP = ctx.Request().Header.Get("CF-Connecting-IP")
	}
	if fromIP == "" {
		fromIP = ctx.Request().Header.Get("X-Real-IP")
	}

	images, err := pendingImages.Upload(ctx.Request().Context())
	if err != nil {
		return questionImageError(ctx, err)
	}

	var receiveReplyLanguage string
	if receiveReplyEmail != "" {
		receiveReplyLanguage = ctx.Locale().Lang()
	}

	var question *db.Question
	if err := tx.Transaction(func(tx *gorm.DB) error {
		questionsStore := db.NewQuestionsStore(tx)

		question, err = questionsStore.Create(ctx.Request().Context(), db.CreateQuestionOptions{
			FromIP:               fromIP,
			UserID:               pageUser.ID,
			Content:              content,
			ReceiveReplyEmail:    receiveReplyEmail,
			ReceiveReplyLanguage: receiveReplyLanguage,
			AskerUserID:          askerUserID,
			IsPrivate:            f.IsPrivate,
		})
		if err != nil {
			return errors.Wrap(err, "create question")
		}

		// Update censor result.
		if censorResponse != nil {
			if err := questionsStore.UpdateCensor(ctx.Request().Context(), question.ID, db.UpdateQuestionCensorOptions{
				ContentCensorMetadata: censorResponse.ToJSON(),
			}); err != nil {
				logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to update question censor result")
				return errors.Wrap(err, "update question censor")
			}
		}

		return images.Save(ctx.Request().Context(), db.NewUploadImagesStore(tx), db.UploadImageQuestionTypeAsk, question.ID)
	}); err != nil {
		images.Discard(ctx.Request().Context())
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to post question")
		return ctx.ServerError()
	}

	if pageUser.Notify == db.NotifyTypeEmail {
		requestCtx := ctx.Request().Context()
		h.notifications.Add(1)
		go func() {
			defer h.notifications.Done()
			if err := mail.SendNewQuestionMail(pageUser.Email, pageUser.Language, pageUser.Domain, question.ID, question.Content); err != nil {
				logrus.WithContext(requestCtx).WithError(err).Error("Failed to send new question mail to user")
			}
		}()
	}

	questionPrivateURL := fmt.Sprintf("/@%s/%d?t=%s", pageUser.Domain, question.ID, question.Token)
	questionPrivateAbsURL := fmt.Sprintf("%s%s", strings.TrimRight(conf.App.ExternalURL, "/"), questionPrivateURL)
	return ctx.SuccessMessage("user::post_question_success", fmt.Sprintf(`<a href="%s" target="_blank">%[1]s</a>`, questionPrivateAbsURL))
}

func questionImageError(ctx context.Context, err error) error {
	var limit *imageupload.LimitError
	switch {
	case errors.As(err, &limit):
		return ctx.Error(http.StatusBadRequest, "user::too_many_images", limit.Limit)
	case errors.Is(err, imageupload.ErrTooLarge):
		return ctx.Error(http.StatusBadRequest, "user::image_too_large")
	case errors.Is(err, imageupload.ErrLimitUnavailable):
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to check image limit")
		return ctx.ServerError()
	default:
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to upload question images")
		return ctx.Error(http.StatusInternalServerError, "user::image_upload_failed")
	}
}

// GetQuestion
// @Summary Get a question of a question box
// @Tags Question Box
// @Description Unanswered or private questions are only visible to the owner, the asker, or with the token of the private link.
// @Produce json
// @Param domain path string true "Domain of the question box"
// @Param questionID path int true "Question ID"
// @Param t query string false "Token of the private link"
// @Success 200 {object} response.PageQuestion
// @Failure 404 {string} string "The question box or the question does not exist"
// @Failure 500 {string} string "Internal server error"
// @ID getUserQuestion
// @Router /users/{domain}/questions/{questionID} [get]
func (*UserHandler) GetQuestion(ctx context.Context, pageUser *db.User) error {
	questionID := uint(ctx.ParamInt("questionID"))
	questionToken := ctx.Query("t")

	question, err := db.Questions.GetByID(ctx.Request().Context(), questionID)
	if err != nil {
		if errors.Is(err, db.ErrQuestionNotExist) {
			return ctx.Error(http.StatusNotFound, "user::question_not_found")
		}
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get question by ID")
		return ctx.ServerError()
	}

	// Check the question is belongs to the correct page user.
	if question.UserID != pageUser.ID {
		return ctx.Error(http.StatusNotFound, "user::question_not_found")
	}

	// For unanswered/private questions, only owner, asker, or token holder can view details.
	canAccessSensitive := ctx.IsSignedIn && (ctx.User.ID == question.UserID || ctx.User.ID == question.AskerUserID)
	if (question.Answer == "" || question.IsPrivate) && !canAccessSensitive && (question.Token != "" && question.Token != questionToken) {
		return ctx.Error(http.StatusNotFound, "user::question_not_found")
	}

	questionUploadImages, err := db.UploadImages.GetByTypeQuestionID(ctx.Request().Context(), db.UploadImageQuestionTypeAsk, questionID)
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get ask upload images")
		return ctx.ServerError()
	}
	questionImageURLs := lo.Map(questionUploadImages, func(item *db.UploadImage, _ int) string {
		return storage.ImageURL(item.Key)
	})

	answerUploadImages, err := db.UploadImages.GetByTypeQuestionID(ctx.Request().Context(), db.UploadImageQuestionTypeAnswer, questionID)
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get answer upload images")
		return ctx.ServerError()
	}
	answerImageURLs := lo.Map(answerUploadImages, func(item *db.UploadImage, _ int) string {
		return storage.ImageURL(item.Key)
	})

	return ctx.Success(&response.PageQuestion{
		ID:                question.ID,
		IsOwner:           ctx.IsSignedIn && ctx.User.ID == question.UserID,
		CreatedAt:         response.Time(question.CreatedAt),
		AnsweredAt:        response.Time(question.UpdatedAt),
		Content:           question.Content,
		Answer:            question.Answer,
		QuestionImageURLs: questionImageURLs,
		AnswerImageURLs:   answerImageURLs,
		HasReplyEmail:     question.ReceiveReplyEmail != "",
		IsPrivate:         question.IsPrivate,
	})
}
