package imageupload

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/storage"
)

type unavailableFeatures struct {
	db.SubscriptionFeaturesStore
}

func (unavailableFeatures) ListForUser(context.Context, uint, time.Time) (map[string]any, error) {
	return nil, errors.New("database unavailable")
}

func multipartFileHeader(t *testing.T, field, filename, content string) *multipart.FileHeader {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile(field, filename)
	require.NoError(t, err)
	_, err = io.WriteString(file, content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	form, err := multipart.NewReader(&body, writer.Boundary()).ReadForm(1024)
	require.NoError(t, err)
	t.Cleanup(func() { _ = form.RemoveAll() })
	return form.File[field][0]
}

func TestQuestionImageValidation(t *testing.T) {
	features := db.SubscriptionFeatures
	t.Cleanup(func() { db.SubscriptionFeatures = features })
	db.SubscriptionFeatures = unavailableFeatures{}
	files := []*multipart.FileHeader{{Filename: "a.png"}, {Filename: "b.png"}}

	_, err := ForQuestion(t.Context(), 0, files)
	var limit *LimitError
	require.ErrorAs(t, err, &limit)
	require.Equal(t, 1, limit.Limit)

	_, err = ForQuestion(t.Context(), 1, files)
	require.ErrorIs(t, err, ErrLimitUnavailable)

	files[0].Size = MaxImageSize + 1
	_, err = ValidateForQuestion(t.Context(), 1, files[:1])
	require.ErrorIs(t, err, ErrTooLarge)

	var profileErr *ProfileImageError
	_, err = ForProfile(t.Context(), 1, files[0], nil)
	require.ErrorIs(t, err, ErrTooLarge)
	require.ErrorAs(t, err, &profileErr)
	require.Equal(t, "avatar", profileErr.Field)

	_, err = ForProfile(t.Context(), 1, &multipart.FileHeader{
		Filename: "ok.png",
		Size:     10,
	}, files[0])
	require.ErrorIs(t, err, ErrTooLarge)
	require.ErrorAs(t, err, &profileErr)
	require.Equal(t, "background", profileErr.Field)
}

type profileImages struct {
	db.UploadImagesStore
	created []db.CreateUploadImageOptions
	err     error
}

func (s *profileImages) Create(_ context.Context, opts db.CreateUploadImageOptions) (*db.UploadImage, error) {
	s.created = append(s.created, opts)
	return &db.UploadImage{Key: opts.Key}, s.err
}

func setupImageStorage(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	config := conf.Upload
	t.Cleanup(func() { conf.Upload = config })
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	conf.Upload.ImageEndpoint, conf.Upload.ImageBucket = server.URL, "images"
	conf.Upload.ImageAccessID, conf.Upload.ImageAccessSecret = "test", "test"
	conf.Upload.ImageBucketCDNHost = "cdn.example.test"
}

func TestUploadRunsConcurrentlyAndPreservesOrder(t *testing.T) {
	secondStarted := make(chan struct{})
	setupImageStorage(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, ".png"):
			select {
			case <-secondStarted:
			case <-time.After(2 * time.Second):
				t.Error("the first upload blocked the second")
			}
		case strings.HasSuffix(r.URL.Path, ".jpg"):
			close(secondStarted)
		}
		w.WriteHeader(http.StatusOK)
	})

	first := multipartFileHeader(t, "images[]", "first.png", "one")
	second := multipartFileHeader(t, "images[]", "second.jpg", "two")

	batch, _, err := upload(t.Context(), 7, []*multipart.FileHeader{first, second})
	require.NoError(t, err)
	require.Len(t, batch.files, 2)
	require.Equal(t, "first.png", batch.files[0].Name)
	require.Equal(t, "second.jpg", batch.files[1].Name)
}

func TestUploadPartialFailureDiscardsUploaded(t *testing.T) {
	firstUploaded := make(chan struct{})
	var deleted atomic.Int32
	setupImageStorage(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			if strings.HasSuffix(r.URL.Path, ".fail") {
				<-firstUploaded
				http.Error(w, "upload failed", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Length", "0")
			w.WriteHeader(http.StatusOK)
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			close(firstUploaded)
		case http.MethodDelete:
			deleted.Add(1)
			w.WriteHeader(http.StatusNoContent)
		}
	})

	okFile := multipartFileHeader(t, "images[]", "ok.png", "ok")
	failFile := multipartFileHeader(t, "images[]", "bad.fail", "bad")

	batch, failedIdx, err := upload(t.Context(), 7, []*multipart.FileHeader{okFile, failFile})
	require.Error(t, err)
	require.Nil(t, batch)
	require.Equal(t, 1, failedIdx)
	require.EqualValues(t, 1, deleted.Load())
}

func TestUploadMidFlightCancelDiscardsAttempted(t *testing.T) {
	firstStarted := make(chan struct{})
	done := make(chan struct{})
	var deleted atomic.Int32
	setupImageStorage(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			if strings.HasSuffix(r.URL.Path, ".fail") {
				<-firstStarted
				http.Error(w, "upload failed", http.StatusBadRequest)
				return
			}
			_, _ = io.Copy(io.Discard, r.Body)
			close(firstStarted)
			select {
			case <-r.Context().Done():
			case <-done:
			}
		case http.MethodDelete:
			deleted.Add(1)
			w.WriteHeader(http.StatusNoContent)
		}
	})
	t.Cleanup(func() { close(done) })

	okFile := multipartFileHeader(t, "images[]", "ok.png", "ok")
	failFile := multipartFileHeader(t, "images[]", "bad.fail", "bad")

	batch, failedIdx, err := upload(t.Context(), 7, []*multipart.FileHeader{okFile, failFile})
	require.Error(t, err)
	require.Nil(t, batch)
	require.Equal(t, 1, failedIdx)
	require.EqualValues(t, 1, deleted.Load())
}

func TestDiscardNilAndEmpty(t *testing.T) {
	var nilBatch *Batch
	nilBatch.Discard(t.Context())
	(&Batch{}).Discard(t.Context())
	var nilProfile *ProfileImages
	nilProfile.Discard(t.Context())
	(&ProfileImages{}).Discard(t.Context())
}

func TestDiscardDoesNotBlockOtherDeletes(t *testing.T) {
	requests := make(chan string, 2)
	second := make(chan struct{})
	setupImageStorage(t, func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Method + " " + r.URL.Path
		switch r.URL.Path {
		case "/images/first.png":
			select {
			case <-second:
			case <-time.After(2 * time.Second):
				t.Error("the first DELETE blocked the second")
			}
		case "/images/second.png":
			close(second)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	uploader, err := storage.NewImageUploader(t.Context())
	require.NoError(t, err)
	batch := Batch{
		uploader: uploader,
		files:    []db.CreateUploadImageOptions{{Key: "first.png"}, {Key: "second.png"}},
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	batch.Discard(ctx)

	require.Len(t, requests, 2)
	require.ElementsMatch(t, []string{"DELETE /images/first.png", "DELETE /images/second.png"}, []string{<-requests, <-requests})
}

func TestProfileImage(t *testing.T) {
	store := &profileImages{}
	requests := make(chan string, 8)
	setupImageStorage(t, func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Method + " " + r.URL.Path
		w.WriteHeader(http.StatusOK)
	})

	avatar := multipartFileHeader(t, "avatar", "example.png", "abc")
	background := multipartFileHeader(t, "background", "bg.jpg", "xyz")

	uploaded, err := ForProfile(t.Context(), 42, avatar, background)
	require.NoError(t, err)
	require.NoError(t, uploaded.Save(t.Context(), store))
	require.Len(t, store.created, 2)
	avatarKey, bgKey := store.created[0].Key, store.created[1].Key
	require.True(t, strings.HasSuffix(avatarKey, ".png"))
	require.True(t, strings.HasSuffix(bgKey, ".jpg"))
	require.Equal(t, "https://cdn.example.test/"+avatarKey, uploaded.AvatarURL)
	require.Equal(t, "https://cdn.example.test/"+bgKey, uploaded.BackgroundURL)
	require.Equal(t, db.CreateUploadImageOptions{
		UploaderUserID: 42,
		Name:           "example.png",
		FileSize:       3,
		Md5:            "900150983cd24fb0d6963f7d28e17f72",
		Key:            avatarKey,
	}, store.created[0])
	require.Len(t, requests, 2)
	require.ElementsMatch(t, []string{"PUT /images/" + avatarKey, "PUT /images/" + bgKey}, []string{<-requests, <-requests})

	store.created = nil
	store.err = errors.New("metadata write failed")
	uploaded, err = ForProfile(t.Context(), 42, avatar, nil)
	require.NoError(t, err)
	require.ErrorIs(t, uploaded.Save(t.Context(), store), store.err)
	uploaded.Discard(t.Context())
	require.Len(t, store.created, 1)
	require.NotEqual(t, avatarKey, store.created[0].Key)
	require.Len(t, requests, 2)
	require.Equal(t, "PUT /images/"+store.created[0].Key, <-requests)
	require.Equal(t, "DELETE /images/"+store.created[0].Key, <-requests)
}
