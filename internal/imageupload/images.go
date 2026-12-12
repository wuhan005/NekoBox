// Package imageupload handles attachments for questions, answers and user profiles.
package imageupload

import (
	"context"
	"fmt"
	"mime/multipart"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/sirupsen/logrus"

	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/dbutil"
	"github.com/wuhan005/NekoBox/internal/storage"
)

const MaxImageSize = 5 << 20

var (
	ErrTooLarge         = errors.New("image file size exceeds 5 MiB")
	ErrLimitUnavailable = errors.New("cannot determine image limit")
)

type LimitError struct {
	Limit int
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("image count exceeds limit of %d", e.Limit)
}

// Batch holds the uploaded objects until their metadata is saved in the caller's transaction.
type Batch struct {
	uploader *storage.ImageUploader
	files    []db.CreateUploadImageOptions
}

// ForQuestion checks the sender's current entitlement for a question or answer.
func ForQuestion(ctx context.Context, userID uint, files []*multipart.FileHeader) (*Batch, error) {
	if len(files) > 1 {
		limit := 1
		if userID != 0 {
			features, err := db.SubscriptionFeatures.ListForUser(ctx, userID, dbutil.Now())
			if err != nil {
				return nil, fmt.Errorf("%w: %w", ErrLimitUnavailable, err)
			}
			limit = db.QuestionImageLimit(features)
		}
		if len(files) > limit {
			return nil, &LimitError{Limit: limit}
		}
	}
	return upload(ctx, userID, files)
}

// ForProfile persists an avatar or background and returns its public URL.
func ForProfile(ctx context.Context, userID uint, file *multipart.FileHeader) (string, error) {
	batch, err := upload(ctx, userID, []*multipart.FileHeader{file})
	if err != nil {
		return "", err
	}
	image, err := db.UploadImages.Create(ctx, batch.files[0])
	if err != nil {
		batch.Discard(ctx)
		return "", errors.Wrap(err, "create upload image")
	}
	return storage.ImageURL(image.Key), nil
}

func upload(ctx context.Context, userID uint, files []*multipart.FileHeader) (*Batch, error) {
	if len(files) == 0 {
		return &Batch{}, nil
	}
	for _, file := range files {
		if file.Size > MaxImageSize {
			return nil, ErrTooLarge
		}
	}

	uploader, err := storage.NewImageUploader(ctx)
	if err != nil {
		return nil, err
	}
	batch := &Batch{uploader: uploader, files: make([]db.CreateUploadImageOptions, 0, len(files))}
	for _, file := range files {
		key, digest, err := uploader.Upload(ctx, file)
		if err != nil {
			batch.Discard(ctx)
			return nil, err
		}
		batch.files = append(batch.files, db.CreateUploadImageOptions{
			UploaderUserID: userID,
			Name:           file.Filename,
			FileSize:       file.Size,
			Md5:            digest,
			Key:            key,
		})
	}
	return batch, nil
}

// Save binds the images using the same transaction as the question or answer.
func (b *Batch) Save(ctx context.Context, store db.UploadImagesStore, typ db.UploadImageQuestionType, questionID uint) error {
	return store.SaveQuestionImages(ctx, b.files, typ, questionID)
}

// Discard removes the objects from a failed upload or transaction, even after a disconnect.
func (b *Batch) Discard(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()

	// Start every delete before a slow object can exhaust the shared deadline.
	var wg sync.WaitGroup
	for _, file := range b.files {
		wg.Go(func() {
			if err := b.uploader.Delete(ctx, file.Key); err != nil {
				logrus.WithContext(ctx).WithError(err).WithField("key", file.Key).Warn("Failed to discard uploaded image")
			}
		})
	}
	wg.Wait()
}
