package route

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/flamego/session"
	"github.com/samber/lo"
	"github.com/sirupsen/logrus"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/context"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/dbutil"
	"github.com/wuhan005/NekoBox/internal/form"
	"github.com/wuhan005/NekoBox/internal/i18n"
	"github.com/wuhan005/NekoBox/internal/mail"
	"github.com/wuhan005/NekoBox/internal/response"
	"github.com/wuhan005/NekoBox/internal/security/censor"
)

type MineHandler struct {
	notifications *sync.WaitGroup
}

// ListQuestions
// @Summary List the questions received by the signed-in user
// @Tags My Questions
// @Produce json
// @Param cursor query string false "Cursor returned by the previous page, empty for the first page"
// @Param pageSize query int false "Page size, defaults to 20 and at most 100"
// @Success 200 {object} response.MineQuestions
// @Failure 401 {string} string "Not signed in"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID listMineQuestions
// @Router /mine/questions [get]
func (*MineHandler) ListQuestions(ctx context.Context) error {
	pageSize := ctx.QueryInt("pageSize")
	cursorValue := ctx.Query("cursor")

	total, err := db.Questions.Count(ctx.Request().Context(), ctx.User.ID, db.GetQuestionsCountOptions{
		FilterAnswered: false,
		ShowPrivate:    true,
	})
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get questions count")
		return ctx.ServerError()
	}

	questions, err := db.Questions.GetByUserID(ctx.Request().Context(), ctx.User.ID, db.GetQuestionsByUserIDOptions{
		Cursor: &dbutil.Cursor{
			Value:    cursorValue,
			PageSize: pageSize,
		},
		FilterAnswered: false,
		ShowPrivate:    true,
	})
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get questions by user ID")
		return ctx.ServerError()
	}

	respQuestions := lo.Map(questions, func(question *db.Question, _ int) *response.MineQuestionsItem {
		return &response.MineQuestionsItem{
			ID:         question.ID,
			CreatedAt:  response.Time(question.CreatedAt),
			Content:    question.Content,
			IsAnswered: question.Answer != "",
			IsPrivate:  question.IsPrivate,
		}
	})

	var cursor string
	if len(questions) > 0 {
		cursor = strconv.Itoa(int(questions[len(questions)-1].ID))
	}

	return ctx.Success(&response.MineQuestions{
		Total:     total,
		Cursor:    cursor,
		Questions: respQuestions,
	})
}

// ListSentQuestions
// @Summary List the questions asked by the signed-in user
// @Tags My Questions
// @Produce json
// @Param cursor query string false "Cursor returned by the previous page, empty for the first page"
// @Param pageSize query int false "Page size, defaults to 20 and at most 100"
// @Success 200 {object} response.MineSentQuestions
// @Failure 401 {string} string "Not signed in"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID listMineSentQuestions
// @Router /mine/questions/sent [get]
func (*MineHandler) ListSentQuestions(ctx context.Context) error {
	pageSize := ctx.QueryInt("pageSize")
	cursorValue := ctx.Query("cursor")

	total, err := db.Questions.CountByAskUserID(ctx.Request().Context(), ctx.User.ID, db.GetQuestionsCountOptions{
		FilterAnswered: false,
		ShowPrivate:    true,
	})
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get sent questions count")
		return ctx.ServerError()
	}

	questions, err := db.Questions.GetByAskUserID(ctx.Request().Context(), ctx.User.ID, db.GetQuestionsByAskUserIDOptions{
		Cursor: &dbutil.Cursor{
			Value:    cursorValue,
			PageSize: pageSize,
		},
		FilterAnswered: false,
		ShowPrivate:    true,
	})
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get sent questions by ask user ID")
		return ctx.ServerError()
	}

	targetUserIDs := make([]uint, 0, len(questions))
	for _, question := range questions {
		targetUserIDs = append(targetUserIDs, question.UserID)
	}

	targetUserList, err := db.Users.GetByIDs(ctx.Request().Context(), targetUserIDs)
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get target users by IDs")
		return ctx.ServerError()
	}

	targetUsers := make(map[uint]*db.User, len(targetUserList))
	for _, targetUser := range targetUserList {
		targetUsers[targetUser.ID] = targetUser
	}

	respQuestions := lo.Map(questions, func(question *db.Question, _ int) *response.MineSentQuestionsItem {
		respItem := &response.MineSentQuestionsItem{
			ID:         question.ID,
			CreatedAt:  response.Time(question.CreatedAt),
			Content:    question.Content,
			IsAnswered: question.Answer != "",
			IsPrivate:  question.IsPrivate,
		}
		if targetUser, ok := targetUsers[question.UserID]; ok {
			respItem.TargetDomain = targetUser.Domain
			respItem.TargetName = targetUser.Name
		}
		return respItem
	})

	var cursor string
	if len(questions) > 0 {
		cursor = strconv.Itoa(int(questions[len(questions)-1].ID))
	}

	return ctx.Success(&response.MineSentQuestions{
		Total:     total,
		Cursor:    cursor,
		Questions: respQuestions,
	})
}

func (*MineHandler) Questioner(ctx context.Context) error {
	questionID := uint(ctx.ParamInt("questionID"))
	question, err := db.Questions.GetByID(ctx.Request().Context(), questionID)
	if err != nil {
		if errors.Is(err, db.ErrQuestionNotExist) {
			return ctx.Error(http.StatusNotFound, "user::question_not_found")
		}
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get question")
		return ctx.ServerError()
	}

	if question.UserID != ctx.User.ID {
		return ctx.Error(http.StatusNotFound, "user::question_not_found")
	}

	ctx.Map(question)
	return nil
}

// AnswerQuestion
// @Summary Answer a received question
// @Tags My Questions
// @Description The asker is notified by email on the first answer if they left an email.
// @Accept multipart/form-data
// @Produce json
// @Param questionID path int true "Question ID"
// @Param answer formData string true "Answer, at most 1000 characters"
// @Param images[] formData file false "Image of the answer, at most 5 MiB"
// @Success 200 {string} string "Message of the question answered"
// @Failure 400 {string} string "Invalid form, the image is too large, or the answer is blocked"
// @Failure 401 {string} string "Not signed in"
// @Failure 404 {string} string "The question does not exist"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID answerQuestion
// @Router /mine/questions/{questionID}/answer [put]
func (h *MineHandler) AnswerQuestion(ctx context.Context, question *db.Question, tx dbutil.Transactor, f form.AnswerQuestion) error {
	answer := f.Answer

	// 🚨 Content security check.
	censorResponse, err := censor.Text(ctx.Request().Context(), answer)
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to censor text")
	} else if !censorResponse.Pass {
		return ctx.ErrorMessage(http.StatusBadRequest, censorResponse.ErrorMessage(ctx.Locale()))
	}

	// Upload image if exists.
	var uploadImage *db.UploadImage
	if len(f.Images) > 0 {
		image := f.Images[0]
		uploadImage, err = uploadImageFile(ctx, uploadImageFileOptions{
			Image:          image,
			UploaderUserID: ctx.User.ID,
		})
		if err != nil {
			if errors.Is(err, ErrUploadImageSizeTooLarge) {
				return ctx.Error(http.StatusBadRequest, "user::image_too_large")
			} else {
				logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to upload image")
				return ctx.Error(http.StatusInternalServerError, "user::image_upload_failed")
			}
		}
	}

	if err := tx.Transaction(func(tx *gorm.DB) error {
		questionsStore := db.NewQuestionsStore(tx)
		if err := questionsStore.AnswerByID(ctx.Request().Context(), question.ID, f.Answer); err != nil {
			return errors.Wrap(err, "answer by ID")
		}

		// Update censor result.
		if censorResponse != nil {
			if err := questionsStore.UpdateCensor(ctx.Request().Context(), question.ID, db.UpdateQuestionCensorOptions{
				AnswerCensorMetadata: censorResponse.ToJSON(),
			}); err != nil {
				logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to update answer censor result")
				return errors.Wrap(err, "update question censor")
			}
		}

		if uploadImage != nil {
			// Bind the uploaded image with the question.
			if err := db.NewUploadImagesStore(tx).BindUploadImageWithQuestion(ctx.Request().Context(), uploadImage.ID, db.UploadImageQuestionTypeAnswer, question.ID); err != nil {
				return errors.Wrap(err, "bind upload image with question")
			}
		}
		return nil
	}); err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to answer question")
		return ctx.ServerError()
	}

	if question.ReceiveReplyEmail != "" && question.Answer == "" {
		requestCtx, domain := ctx.Request().Context(), ctx.User.Domain
		h.notifications.Add(1)
		go func() {
			defer h.notifications.Done()
			if err := mail.SendNewAnswerMail(question.ReceiveReplyEmail, question.ReceiveReplyLanguage, domain, question.ID, question.IsPrivate, question.Token, question.Content, f.Answer); err != nil {
				logrus.WithContext(requestCtx).WithError(err).Error("Failed to send receive reply mail to questioner")
			}
		}()
	}
	return ctx.SuccessMessage("mine::answer_success")
}

// DeleteQuestion
// @Summary Delete a received question
// @Tags My Questions
// @Produce json
// @Param questionID path int true "Question ID"
// @Success 200 {string} string "Message of the question deleted"
// @Failure 401 {string} string "Not signed in"
// @Failure 404 {string} string "The question does not exist"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID deleteQuestion
// @Router /mine/questions/{questionID} [delete]
func (*MineHandler) DeleteQuestion(ctx context.Context, question *db.Question) error {
	if err := db.Questions.DeleteByID(ctx.Request().Context(), question.ID); err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to delete question")
		return ctx.ServerError()
	}
	return ctx.SuccessMessage("mine::delete_success")
}

// SetQuestionVisible
// @Summary Set whether a received question is public
// @Tags My Questions
// @Accept json
// @Produce json
// @Param questionID path int true "Question ID"
// @Param data body form.QuestionVisible true "Visibility"
// @Success 200 {string} string "Message of the visibility changed"
// @Failure 400 {string} string "Invalid request body"
// @Failure 401 {string} string "Not signed in"
// @Failure 404 {string} string "The question does not exist"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID setQuestionVisible
// @Router /mine/questions/{questionID}/visible [put]
func (*MineHandler) SetQuestionVisible(ctx context.Context, question *db.Question, f form.QuestionVisible) error {
	if f.Visible {
		if err := db.Questions.SetPublic(ctx.Request().Context(), question.ID); err != nil {
			logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to set question public")
			return ctx.ServerError()
		}
		return ctx.SuccessMessage("mine::set_public_success")

	} else {
		if err := db.Questions.SetPrivate(ctx.Request().Context(), question.ID); err != nil {
			logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to set question private")
			return ctx.ServerError()
		}
		return ctx.SuccessMessage("mine::set_private_success")
	}
}

// Profile
// @Summary Get the profile settings of the signed-in user
// @Tags Settings
// @Produce json
// @Success 200 {object} response.MineProfile
// @Failure 401 {string} string "Not signed in"
// @Security SessionToken
// @ID getMineProfile
// @Router /mine/settings/profile [get]
func (*MineHandler) Profile(ctx context.Context) error {
	user := ctx.User
	return ctx.Success(&response.MineProfile{
		Email: user.Email,
		Name:  user.Name,
	})
}

// UpdateProfileSettings
// @Summary Update the profile settings of the signed-in user
// @Tags Settings
// @Description The password is changed only if the new password is not empty, which signs out all the other sessions of the user.
// @Accept json
// @Produce json
// @Param data body form.UpdateProfile true "Profile"
// @Success 200 {string} string "Message of the profile updated"
// @Failure 400 {string} string "Invalid request body or wrong old password"
// @Failure 401 {string} string "Not signed in"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID updateMineProfile
// @Router /mine/settings/profile [put]
func (*MineHandler) UpdateProfileSettings(ctx context.Context, sess session.Session, tx dbutil.Transactor, f form.UpdateProfile) error {
	var passwordChangedUser *db.User
	if err := tx.Transaction(func(tx *gorm.DB) error {
		usersStore := db.NewUsersStore(tx)
		if err := usersStore.SetName(ctx.Request().Context(), ctx.User.ID, f.Name); err != nil {
			return errors.Wrap(err, "update user profile")
		}

		if f.NewPassword != "" {
			if err := usersStore.ChangePassword(ctx.Request().Context(), ctx.User.ID, f.OldPassword, f.NewPassword); err != nil {
				return errors.Wrap(err, "change password")
			}

			user, err := usersStore.GetByID(ctx.Request().Context(), ctx.User.ID)
			if err != nil {
				return errors.Wrap(err, "get user by id")
			}
			passwordChangedUser = user
		}
		return nil
	}); err != nil {
		if errors.Is(err, db.ErrBadCredential) {
			return ctx.Error(http.StatusBadRequest, "mine::wrong_old_password")
		} else {
			logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to update profile")
			return ctx.ServerError()
		}
	}

	if passwordChangedUser != nil {
		context.SignInSession(sess, passwordChangedUser)
	}
	return ctx.SuccessMessage("mine::profile_updated")
}

// BoxSettings
// @Summary Get the question box settings of the signed-in user
// @Tags Settings
// @Produce json
// @Success 200 {object} response.MineBoxSettings
// @Failure 401 {string} string "Not signed in"
// @Security SessionToken
// @ID getMineBoxSettings
// @Router /mine/settings/box [get]
func (*MineHandler) BoxSettings(ctx context.Context) error {
	user := ctx.User

	return ctx.Success(&response.MineBoxSettings{
		Intro:         user.Intro,
		NotifyType:    string(user.Notify),
		AvatarURL:     user.Avatar,
		BackgroundURL: user.Background,
	})
}

// UpdateBoxSettings
// @Summary Update the question box settings of the signed-in user
// @Tags Settings
// @Description The avatar and the background are kept if they are not uploaded.
// @Accept multipart/form-data
// @Produce json
// @Param intro formData string true "Introduction, at most 100 characters"
// @Param notifyType formData string true "Notification of the new questions" Enums(none, email)
// @Param avatar formData file false "Avatar, at most 5 MiB"
// @Param background formData file false "Background, at most 5 MiB"
// @Success 200 {string} string "Message of the settings updated"
// @Failure 400 {string} string "Invalid form, unknown notification type, or the image is too large"
// @Failure 401 {string} string "Not signed in"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID updateMineBoxSettings
// @Router /mine/settings/box [put]
func (*MineHandler) UpdateBoxSettings(ctx context.Context, f form.UpdateBoxSettings) error {
	user := ctx.User

	notifyType := db.NotifyType(f.NotifyType)
	switch notifyType {
	case db.NotifyTypeEmail, db.NotifyTypeNone:
	default:
		return ctx.Error(http.StatusBadRequest, "mine::unknown_notify_type")
	}

	var avatarURL string
	if f.Avatar != nil {
		uploadAvatar, err := uploadImageFile(ctx, uploadImageFileOptions{
			Image:          f.Avatar,
			UploaderUserID: user.ID,
		})
		if err != nil {
			if errors.Is(err, ErrUploadImageSizeTooLarge) {
				return ctx.Error(http.StatusBadRequest, "mine::avatar_too_large")
			} else {
				logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to upload avatar")
				return ctx.Error(http.StatusInternalServerError, "mine::avatar_upload_failed")
			}
		}
		avatarURL = "https://" + conf.Upload.ImageBucketCDNHost + "/" + uploadAvatar.Key
	}

	var backgroundURL string
	if f.Background != nil {
		uploadBackground, err := uploadImageFile(ctx, uploadImageFileOptions{
			Image:          f.Background,
			UploaderUserID: ctx.User.ID,
		})
		if err != nil {
			if errors.Is(err, ErrUploadImageSizeTooLarge) {
				return ctx.Error(http.StatusBadRequest, "mine::background_too_large")
			} else {
				logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to upload background")
				return ctx.Error(http.StatusInternalServerError, "mine::background_upload_failed")
			}
		}
		backgroundURL = "https://" + conf.Upload.ImageBucketCDNHost + "/" + uploadBackground.Key
	}

	if err := db.Users.Update(ctx.Request().Context(), user.ID, db.UpdateUserOptions{
		Avatar:     avatarURL,
		Background: backgroundURL,
		Intro:      f.Intro,
		Notify:     notifyType,
	}); err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to update box settings")
		return ctx.ServerError()
	}
	return ctx.SuccessMessage("mine::box_settings_updated")
}

// HarassmentSettings
// @Summary Get the harassment settings of the signed-in user
// @Tags Settings
// @Produce json
// @Success 200 {object} response.HarassmentSettings
// @Failure 401 {string} string "Not signed in"
// @Security SessionToken
// @ID getMineHarassmentSettings
// @Router /mine/settings/harassment [get]
func (*MineHandler) HarassmentSettings(ctx context.Context) error {
	user := ctx.User
	return ctx.Success(&response.HarassmentSettings{
		HarassmentSettingType: user.EffectiveHarassmentSetting(),
		BlockWords:            user.BlockWords,
	})
}

// UpdateHarassmentSettings
// @Summary Update the harassment settings of the signed-in user
// @Tags Settings
// @Accept json
// @Produce json
// @Param data body form.UpdateHarassmentSettings true "Harassment settings"
// @Success 200 {string} string "Message of the settings updated"
// @Failure 400 {string} string "Invalid request body, or too many or too long block words"
// @Failure 401 {string} string "Not signed in"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID updateMineHarassmentSettings
// @Router /mine/settings/harassment [put]
func (*MineHandler) UpdateHarassmentSettings(ctx context.Context, f form.UpdateHarassmentSettings) error {
	user := ctx.User

	harassmentSettingType := db.HarassmentSettingType(f.HarassmentSettingType)
	switch harassmentSettingType {
	case db.HarassmentSettingTypeRegisterOnly:
	default:
		harassmentSettingType = db.HarassmentSettingNone
	}

	blockWords := f.BlockWords
	blockWords = strings.ReplaceAll(blockWords, "，", ",")
	blockWords = strings.TrimSpace(blockWords)

	words := make([]string, 0)
	wordSet := make(map[string]struct{})
	for _, word := range strings.Split(blockWords, ",") {
		word := strings.TrimSpace(word)
		if word == "" {
			continue
		}
		if _, ok := wordSet[word]; ok {
			continue
		}
		wordSet[word] = struct{}{}

		if len(word) > 10 {
			return ctx.Error(http.StatusBadRequest, "mine::block_word_too_long", word)
		}
		words = append(words, word)
	}
	if len(words) > 10 {
		return ctx.Error(http.StatusBadRequest, "mine::too_many_block_words")
	}

	if err := db.Users.UpdateHarassmentSetting(ctx.Request().Context(), user.ID, db.HarassmentSettingOptions{
		Type:       harassmentSettingType,
		BlockWords: strings.Join(words, ","),
	}); err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to update harassment setting")
		return ctx.ServerError()
	}
	return ctx.SuccessMessage("mine::harassment_settings_updated")
}

// ThemeSettings
// @Summary Get the color theme of the signed-in user
// @Tags Settings
// @Produce json
// @Success 200 {object} response.ThemeSettings
// @Failure 401 {string} string "Not signed in"
// @Security SessionToken
// @ID getMineThemeSettings
// @Router /mine/settings/theme [get]
func (*MineHandler) ThemeSettings(ctx context.Context) error {
	return ctx.Success(&response.ThemeSettings{
		Theme: ctx.User.Theme,
	})
}

// UpdateThemeSettings
// @Summary Update the color theme of the signed-in user
// @Tags Settings
// @Accept json
// @Produce json
// @Param data body form.UpdateThemeSettings true "Color theme"
// @Success 200 {string} string "Message of the theme updated"
// @Failure 400 {string} string "Invalid request body or unknown theme"
// @Failure 401 {string} string "Not signed in"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID updateMineThemeSettings
// @Router /mine/settings/theme [put]
func (*MineHandler) UpdateThemeSettings(ctx context.Context, f form.UpdateThemeSettings) error {
	theme := db.ThemeType(f.Theme)
	switch theme {
	case db.ThemeAuto, db.ThemeLight, db.ThemeDark:
	default:
		return ctx.Error(http.StatusBadRequest, "mine::unknown_theme")
	}

	if err := db.Users.SetTheme(ctx.Request().Context(), ctx.User.ID, theme); err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to update theme")
		return ctx.ServerError()
	}
	return ctx.SuccessMessage("mine::theme_settings_updated")
}

// LanguageSettings
// @Summary Get the language preference of the signed-in user
// @Tags Settings
// @Produce json
// @Success 200 {object} response.LanguageSettings
// @Failure 401 {string} string "Not signed in"
// @Security SessionToken
// @ID getMineLanguageSettings
// @Router /mine/settings/language [get]
func (*MineHandler) LanguageSettings(ctx context.Context) error {
	return ctx.Success(&response.LanguageSettings{
		Language: ctx.User.Language,
	})
}

// UpdateLanguageSettings
// @Summary Update the language preference of the signed-in user
// @Tags Settings
// @Accept json
// @Produce json
// @Param data body form.UpdateLanguageSettings true "Language preference"
// @Success 200 {string} string "Message of the language updated"
// @Failure 400 {string} string "Invalid request body or unsupported language"
// @Failure 401 {string} string "Not signed in"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID updateMineLanguageSettings
// @Router /mine/settings/language [put]
func (*MineHandler) UpdateLanguageSettings(ctx context.Context, f form.UpdateLanguageSettings) error {
	if !i18n.IsSupported(f.Language) {
		return ctx.Error(http.StatusBadRequest, "mine::unknown_language")
	}

	if err := db.Users.SetLanguage(ctx.Request().Context(), ctx.User.ID, f.Language); err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to update language")
		return ctx.ServerError()
	}
	return ctx.Success(i18n.LocaleOf(f.Language).Translate("mine::language_settings_updated"))
}

// ExportData
// @Summary Export the data of the signed-in user
// @Tags Settings
// @Description Export the profile and the received questions as an Excel workbook.
// @Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,json
// @Success 200 {file} file "Excel workbook"
// @Failure 401 {string} string "Not signed in"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID exportMineData
// @Router /mine/settings/export-data [post]
func (*MineHandler) ExportData(ctx context.Context) error {
	user := ctx.User

	questions, err := db.Questions.GetByUserID(ctx.Request().Context(), user.ID, db.GetQuestionsByUserIDOptions{
		FilterAnswered: false,
		ShowPrivate:    true,
	})
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to get questions")
		return ctx.Error(http.StatusInternalServerError, "export::fetch_questions_failed")
	}

	f, err := createExportExcelFile(ctx.Locale(), user, questions)
	if err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to create excel file")
		return ctx.Error(http.StatusInternalServerError, "export::create_file_failed")
	}

	fileName := fmt.Sprintf("%s-%s-%s.xlsx", ctx.Tr("export::filename_prefix"), user.Domain, time.Now().Format("20060102150405"))
	ctx.ResponseWriter().Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	ctx.ResponseWriter().Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.QueryEscape(fileName))

	if err := f.Write(ctx.ResponseWriter()); err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to write excel file")
		return ctx.Error(http.StatusInternalServerError, "export::write_file_failed")
	}
	return nil
}

// Deactivate
// @Summary Deactivate the signed-in user
// @Tags Settings
// @Description The account can no longer sign in, its question box is no longer accessible, and the session is signed out.
// @Produce json
// @Success 200 {string} string "Farewell message"
// @Failure 401 {string} string "Not signed in"
// @Failure 500 {string} string "Internal server error"
// @Security SessionToken
// @ID deactivateAccount
// @Router /mine/settings/deactivate [post]
func (*MineHandler) Deactivate(ctx context.Context, session session.Session) error {
	if err := db.Users.Deactivate(ctx.Request().Context(), ctx.User.ID); err != nil {
		logrus.WithContext(ctx.Request().Context()).WithError(err).Error("Failed to deactivate user")
		return ctx.ServerError()
	}

	session.Flush()

	return ctx.SuccessMessage("mine::deactivate_success")
}

func createXLSXStreamWriter(xlsx *excelize.File, sheet string, headers []string) (*excelize.StreamWriter, error) {
	xlsx.NewSheet(sheet)
	sw, err := xlsx.NewStreamWriter(sheet)
	if err != nil {
		return nil, errors.Wrap(err, "new stream writer")
	}

	cols := make([]interface{}, 0, len(headers))
	for _, c := range headers {
		cols = append(cols, c)
	}
	err = sw.SetRow("A1", cols)
	if err != nil {
		return nil, errors.Wrap(err, "set header row")
	}
	return sw, nil
}

func createExportExcelFile(l i18n.Locale, user *db.User, questions []*db.Question) (*excelize.File, error) {
	if l == nil {
		l = i18n.LocaleOf(i18n.LangZhCN)
	}
	f := excelize.NewFile()

	accountSheet := l.Translate("export::sheet_account")
	sw, err := createXLSXStreamWriter(f, accountSheet, nil)
	if err != nil {
		return nil, errors.Wrap(err, "create xlsx stream writer: account")
	}
	// Set personal information sheet.
	personalData := [][]interface{}{
		{l.Translate("export::title"), l.Translate("export::exported_at", time.Now().Format("2006-01-02 15:04:05"))},
		{l.Translate("export::field_email"), user.Email},
		{l.Translate("export::field_name"), user.Name},
		{l.Translate("export::field_domain"), user.Domain},
		{l.Translate("export::field_intro"), user.Intro},
		{l.Translate("export::field_avatar_url"), user.Avatar},
		{l.Translate("export::field_background_url"), user.Background},
		{l.Translate("export::field_created_at"), user.CreatedAt},
	}
	currentRow := 1
	for _, row := range personalData {
		cell, _ := excelize.CoordinatesToCellName(1, currentRow)
		_ = sw.SetRow(cell, row)
		currentRow++
	}
	if err := sw.Flush(); err != nil {
		return nil, errors.Wrap(err, "flush personal data")
	}

	// Set questions sheet.
	questionsSheet := l.Translate("export::sheet_questions")
	sw, err = createXLSXStreamWriter(f, questionsSheet, []string{
		l.Translate("export::col_asked_at"),
		l.Translate("export::col_question"),
		l.Translate("export::col_answer"),
	})
	if err != nil {
		return nil, errors.Wrap(err, "create xlsx stream writer: questions")
	}

	currentRow = 2 // Include header row.
	for _, question := range questions {
		question := question
		vals := []interface{}{question.CreatedAt, question.Content, question.Answer}
		cell, _ := excelize.CoordinatesToCellName(1, currentRow)
		_ = sw.SetRow(cell, vals)
		currentRow++
	}
	if err := sw.Flush(); err != nil {
		return nil, errors.Wrap(err, "flush questions data")
	}

	f.SetActiveSheet(f.GetSheetIndex(questionsSheet))
	f.DeleteSheet("Sheet1") // Delete default sheet.

	return f, nil
}
