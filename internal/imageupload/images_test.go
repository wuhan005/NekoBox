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
	_, err = ForQuestion(t.Context(), 1, files[:1])
	require.ErrorIs(t, err, ErrTooLarge)
	_, err = ForProfile(t.Context(), 1, files[0])
	require.ErrorIs(t, err, ErrTooLarge)
}

type profileImages struct {
	db.UploadImagesStore
	created db.CreateUploadImageOptions
	err     error
}

func (s *profileImages) Create(_ context.Context, opts db.CreateUploadImageOptions) (*db.UploadImage, error) {
	s.created = opts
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
	images := db.UploadImages
	t.Cleanup(func() { db.UploadImages = images })
	store := &profileImages{}
	db.UploadImages = store
	requests := make(chan string, 4)
	setupImageStorage(t, func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Method + " " + r.URL.Path
		w.WriteHeader(http.StatusOK)
	})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("avatar", "example.png")
	require.NoError(t, err)
	_, err = io.WriteString(file, "abc")
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	form, err := multipart.NewReader(&body, writer.Boundary()).ReadForm(1024)
	require.NoError(t, err)
	t.Cleanup(func() { _ = form.RemoveAll() })
	header := form.File["avatar"][0]

	url, err := ForProfile(t.Context(), 42, header)
	require.NoError(t, err)
	key := store.created.Key
	require.True(t, strings.HasSuffix(key, ".png"))
	require.Equal(t, "https://cdn.example.test/"+key, url)
	require.Equal(t, db.CreateUploadImageOptions{
		UploaderUserID: 42, Name: "example.png", FileSize: 3,
		Md5: "900150983cd24fb0d6963f7d28e17f72", Key: key,
	}, store.created)
	require.Len(t, requests, 1)
	require.Equal(t, "PUT /images/"+key, <-requests)

	store.err = errors.New("metadata write failed")
	url, err = ForProfile(t.Context(), 42, header)
	require.ErrorIs(t, err, store.err)
	require.Empty(t, url)
	require.NotEqual(t, key, store.created.Key)
	require.Len(t, requests, 2)
	require.Equal(t, "PUT /images/"+store.created.Key, <-requests)
	require.Equal(t, "DELETE /images/"+store.created.Key, <-requests)
}
