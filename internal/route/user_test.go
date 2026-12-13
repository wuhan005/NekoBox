package route

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/dbutil"
	"github.com/wuhan005/NekoBox/internal/imageupload"
	"github.com/wuhan005/NekoBox/internal/response"
	"github.com/wuhan005/NekoBox/internal/settings"
)

func TestQuestionImages(t *testing.T) {
	ctx := t.Context()
	database, _ := dbutil.NewTestDB(t, db.AllTables...)
	users, questions, images := db.Users, db.Questions, db.UploadImages
	features, systemSettings := db.SubscriptionFeatures, db.SystemSettings
	captcha, recaptcha, redis, upload := conf.Captcha, conf.Recaptcha, conf.Redis, conf.Upload
	t.Cleanup(func() {
		db.Users, db.Questions, db.UploadImages = users, questions, images
		db.SubscriptionFeatures, db.SystemSettings = features, systemSettings
		conf.Captcha, conf.Recaptcha, conf.Redis, conf.Upload = captcha, recaptcha, redis, upload
	})
	db.Users, db.Questions, db.UploadImages = db.NewUsersStore(database), db.NewQuestionsStore(database), db.NewUploadImagesStore(database)
	db.SubscriptionFeatures = db.NewSubscriptionFeaturesStore(database)
	db.SystemSettings = &memorySystemSettings{settings: map[string]*db.SystemSetting{
		settings.KeyEnableTextCensor: {Key: settings.KeyEnableTextCensor, Type: db.SystemSettingTypeBool, Value: "false"},
	}}

	var captchaChecks, puts, deletes atomic.Int32
	partialUploaded := make(chan struct{})
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			captchaChecks.Add(1)
			_, _ = io.WriteString(w, `{"success":true}`)
		case http.MethodPut:
			puts.Add(1)
			if strings.HasSuffix(r.URL.Path, ".fail") {
				<-partialUploaded
				http.Error(w, "upload failed", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Length", "0")
			w.WriteHeader(http.StatusOK)
			if strings.HasSuffix(r.URL.Path, ".partial") {
				if flusher, ok := w.(http.Flusher); ok {
					flusher.Flush()
				}
				close(partialUploaded)
			}
		case http.MethodDelete:
			deletes.Add(1)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(storage.Close)
	conf.Captcha.Type, conf.Recaptcha.VerifyURL, conf.Redis.Addr = "recaptcha", storage.URL, ""
	conf.Upload.ImageEndpoint, conf.Upload.ImageBucket = storage.URL, "images"
	conf.Upload.ImageAccessID, conf.Upload.ImageAccessSecret = "test", "test"
	conf.Upload.ImageBucketCDNHost = "images.example.test"

	router, err := New(database, nil)
	require.NoError(t, err)
	request := func(method, path, token, contentType string, body io.Reader, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, body)
		req.Header.Set("Content-Type", contentType)
		if token != "" {
			req.Header.Set("Authorization", "Token "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, w.Body.String())
		return w
	}
	signIn := func(domain string) (uint, string) {
		t.Helper()
		user := db.User{Domain: domain, Email: domain + "@example.test", Password: "test-password"}
		user.EncodePassword()
		require.NoError(t, database.Create(&user).Error)
		body := fmt.Sprintf(`{"email":%q,"password":"test-password","captcha":"test"}`, user.Email)
		w := request(http.MethodPost, "/api/auth/sign-in", "", "application/json", strings.NewReader(body), http.StatusOK)
		var auth struct{ Data response.SignIn }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &auth))
		require.NotEmpty(t, auth.Data.SessionID)
		return user.ID, auth.Data.SessionID
	}
	ownerID, owner := signIn("owner")
	askerID, asker := signIn("asker")
	plans := db.NewSubscriptionsStore(database)
	require.NoError(t, plans.SeedNekoPass(ctx))
	plan, err := plans.GetByCodeAndPeriod(ctx, db.NekoPassCode, db.SubscriptionPeriodMonth)
	require.NoError(t, err)
	passes := db.NewUserSubscriptionsStore(database)
	require.NoError(t, passes.Grant(ctx, askerID, plan, 1, "asker-pass", time.Now().Add(-time.Hour)))

	const box = "/api/users/owner"
	const askPath = box + "/questions"
	imageLimit := func(token string) int {
		t.Helper()
		w := request(http.MethodGet, box+"/profile", token, "", nil, http.StatusOK)
		var profile struct{ Data response.UserProfile }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &profile))
		return profile.Data.ViewerImageLimit
	}
	send := func(token, path, text string, status int, files ...string) {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		method, field := http.MethodPut, "answer"
		if path == askPath {
			method, field = http.MethodPost, "content"
			require.NoError(t, form.WriteField("captcha", "test"))
		}
		require.NoError(t, form.WriteField(field, text))
		for _, name := range files {
			file, err := form.CreateFormFile("images[]", name)
			require.NoError(t, err)
			if name == "oversize.png" {
				_, err = file.Write(make([]byte, imageupload.MaxImageSize+1))
			} else {
				_, err = io.WriteString(file, name)
			}
			require.NoError(t, err)
		}
		require.NoError(t, form.Close())
		request(method, path, token, form.FormDataContentType(), &body, status)
	}

	require.Equal(t, 1, imageLimit(owner))
	require.Equal(t, 9, imageLimit(asker))
	checksBeforeInvalid := captchaChecks.Load()
	send(asker, askPath, "too many", 400, slices.Repeat([]string{"extra.png"}, 10)...)
	send(asker, askPath, "too large", 400, "first.png", "oversize.png")
	require.Equal(t, checksBeforeInvalid, captchaChecks.Load())
	require.Zero(t, puts.Load())
	send(asker, askPath, "question", 200, "first.png", "second.jpg")
	var question db.Question
	require.NoError(t, database.Take(&question).Error)
	answerPath := fmt.Sprintf("/api/mine/questions/%d/answer", question.ID)
	type questionDetail struct {
		Answer                             string
		QuestionImageURLs, AnswerImageURLs []string
	}
	detail := func() questionDetail {
		t.Helper()
		w := request(http.MethodGet, fmt.Sprintf("%s/%d", askPath, question.ID), owner, "", nil, 200)
		var result struct{ Data questionDetail }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		return result.Data
	}
	asked := detail().QuestionImageURLs
	require.Len(t, asked, 2)
	require.True(t, strings.HasSuffix(asked[0], ".png"))
	require.True(t, strings.HasSuffix(asked[1], ".jpg"))
	send(owner, answerPath, "no pass", 400, "a.png", "b.png")
	require.NoError(t, passes.Grant(ctx, ownerID, plan, 1, "owner-pass", time.Now().Add(-time.Hour)))
	require.Equal(t, 9, imageLimit(owner))
	send(owner, answerPath, "first answer", 200, "a.png", "b.png")
	answered := detail().AnswerImageURLs
	require.Len(t, answered, 2)
	require.NotEqual(t, answered[0], answered[1])
	send(owner, answerPath, "text only", 200)
	require.Equal(t, answered, detail().AnswerImageURLs)

	send(owner, answerPath, "partial upload", 500, "ok.partial", "bad.fail")
	require.EqualValues(t, 1, deletes.Load())
	require.Equal(t, "text only", detail().Answer)
	require.Equal(t, answered, detail().AnswerImageURLs)
	var count int64
	require.NoError(t, database.Model(&db.UploadImage{}).Count(&count).Error)
	require.EqualValues(t, 4, count)
	send(owner, answerPath, "replace", 200, "new.png")
	saved := detail()
	require.Len(t, saved.AnswerImageURLs, 1)
	require.NotContains(t, answered, saved.AnswerImageURLs[0])
	require.Equal(t, asked, saved.QuestionImageURLs)

	require.NoError(t, db.NewSubscriptionRefundsStore(database).CreateIfNotExist(ctx, "asker-pass"))
	require.Equal(t, 1, imageLimit(asker))
	require.Equal(t, 1, imageLimit(""))
	for _, token := range []string{asker, ""} {
		send(token, askPath, "cannot borrow owner's pass", 400, "1.png", "2.png")
	}
	require.NoError(t, database.Model(&db.Question{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
	send("", askPath, "single image", 200, "single.png")

	// Fail after the answer and image rows have been written but before the new links are saved.
	require.NoError(t, database.Callback().Create().Before("gorm:create").Register("test:fail_image_links", func(tx *gorm.DB) {
		if tx.Statement.Table == "upload_image_questions" {
			_ = tx.AddError(errors.New("failed to bind images"))
		}
	}))
	send(owner, answerPath, "rollback", 500, "one.png", "two.png")
	require.Equal(t, saved, detail())
	require.NoError(t, database.Model(&db.UploadImage{}).Count(&count).Error)
	require.EqualValues(t, 6, count)
	require.EqualValues(t, 3, deletes.Load())

	// Box settings: oversize background must not upload avatar, and a DB failure must discard both objects.
	sendBox := func(avatarName, bgName string, status int) {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		require.NoError(t, form.WriteField("intro", "Updated intro"))
		require.NoError(t, form.WriteField("notifyType", "none"))
		for field, name := range map[string]string{"avatar": avatarName, "background": bgName} {
			if name == "" {
				continue
			}
			file, err := form.CreateFormFile(field, name)
			require.NoError(t, err)
			if name == "oversize.png" {
				_, err = file.Write(make([]byte, imageupload.MaxImageSize+1))
			} else {
				_, err = io.WriteString(file, name)
			}
			require.NoError(t, err)
		}
		require.NoError(t, form.Close())
		request(http.MethodPut, "/api/mine/settings/box", owner, form.FormDataContentType(), &body, status)
	}
	putsBeforeBox := puts.Load()
	sendBox("avatar.png", "oversize.png", 400)
	require.Equal(t, putsBeforeBox, puts.Load())
	require.NoError(t, database.Model(&db.UploadImage{}).Count(&count).Error)
	require.EqualValues(t, 6, count)

	require.NoError(t, database.Callback().Update().Before("gorm:update").Register("test:fail_user_update", func(tx *gorm.DB) {
		if tx.Statement.Table == "users" {
			_ = tx.AddError(errors.New("failed to update user"))
		}
	}))
	sendBox("avatar.png", "bg.jpg", 500)
	require.NoError(t, database.Model(&db.UploadImage{}).Count(&count).Error)
	require.EqualValues(t, 6, count)
	require.EqualValues(t, 5, deletes.Load())
}
