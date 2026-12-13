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

const (
	MaxImageSize         = 5 << 20
	maxUploadConcurrency = 4
)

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

// ProfileImageError identifies whether an avatar or background failed validation or upload.
type ProfileImageError struct {
	Field string
	Err   error
}

func (e *ProfileImageError) Error() string {
	return fmt.Sprintf("%s: %v", e.Field, e.Err)
}

func (e *ProfileImageError) Unwrap() error {
	return e.Err
}

// QuestionImages holds validated question or answer files ready to upload.
type QuestionImages struct {
	userID uint
	files  []*multipart.FileHeader
}

// ValidateForQuestion checks the sender's entitlement and file sizes before external checks or uploads.
func ValidateForQuestion(ctx context.Context, userID uint, files []*multipart.FileHeader) (*QuestionImages, error) {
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
	for _, file := range files {
		if file.Size > MaxImageSize {
			return nil, ErrTooLarge
		}
	}
	return &QuestionImages{
		userID: userID,
		files:  files,
	}, nil
}

// Upload stores the validated files concurrently while preserving their original order.
func (q *QuestionImages) Upload(ctx context.Context) (*Batch, error) {
	if q == nil || len(q.files) == 0 {
		return &Batch{}, nil
	}
	batch, _, err := upload(ctx, q.userID, q.files)
	return batch, err
}

// Batch holds the uploaded objects until their metadata is saved in the caller's transaction.
type Batch struct {
	uploader *storage.ImageUploader
	files    []db.CreateUploadImageOptions
}

// ForQuestion checks the sender's current entitlement for a question or answer and uploads the files.
func ForQuestion(ctx context.Context, userID uint, files []*multipart.FileHeader) (*Batch, error) {
	validated, err := ValidateForQuestion(ctx, userID, files)
	if err != nil {
		return nil, err
	}
	return validated.Upload(ctx)
}

// ProfileImages holds uploaded avatar and background objects until saved in the caller's transaction.
type ProfileImages struct {
	batch         *Batch
	AvatarURL     string
	BackgroundURL string
}

// ForProfile validates and uploads an optional avatar and background together so failures do not leave orphans.
func ForProfile(ctx context.Context, userID uint, avatar, background *multipart.FileHeader) (*ProfileImages, error) {
	if avatar != nil && avatar.Size > MaxImageSize {
		return nil, &ProfileImageError{
			Field: "avatar",
			Err:   ErrTooLarge,
		}
	}
	if background != nil && background.Size > MaxImageSize {
		return nil, &ProfileImageError{
			Field: "background",
			Err:   ErrTooLarge,
		}
	}

	var (
		files         []*multipart.FileHeader
		fields        []string
		avatarIdx     = -1
		backgroundIdx = -1
	)
	if avatar != nil {
		avatarIdx = len(files)
		files = append(files, avatar)
		fields = append(fields, "avatar")
	}
	if background != nil {
		backgroundIdx = len(files)
		files = append(files, background)
		fields = append(fields, "background")
	}
	if len(files) == 0 {
		return &ProfileImages{}, nil
	}

	batch, failedIdx, err := upload(ctx, userID, files)
	if err != nil {
		field := fields[0]
		if failedIdx >= 0 && failedIdx < len(fields) {
			field = fields[failedIdx]
		}
		return nil, &ProfileImageError{
			Field: field,
			Err:   err,
		}
	}

	res := &ProfileImages{
		batch: batch,
	}
	if avatarIdx >= 0 {
		res.AvatarURL = storage.ImageURL(batch.files[avatarIdx].Key)
	}
	if backgroundIdx >= 0 {
		res.BackgroundURL = storage.ImageURL(batch.files[backgroundIdx].Key)
	}
	return res, nil
}

// Save writes the uploaded image metadata rows inside the caller's transaction.
func (p *ProfileImages) Save(ctx context.Context, store db.UploadImagesStore) error {
	if p == nil || p.batch == nil {
		return nil
	}
	for _, opts := range p.batch.files {
		if _, err := store.Create(ctx, opts); err != nil {
			return errors.Wrap(err, "create upload image")
		}
	}
	return nil
}

// Discard removes any uploaded profile objects after a failed transaction.
func (p *ProfileImages) Discard(ctx context.Context) {
	if p == nil {
		return
	}
	p.batch.Discard(ctx)
}

func upload(ctx context.Context, userID uint, files []*multipart.FileHeader) (*Batch, int, error) {
	if len(files) == 0 {
		return &Batch{}, -1, nil
	}
	for i, file := range files {
		if file.Size > MaxImageSize {
			return nil, i, ErrTooLarge
		}
	}

	uploader, err := storage.NewImageUploader(ctx)
	if err != nil {
		return nil, -1, err
	}

	uploadCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg        sync.WaitGroup
		sem       = make(chan struct{}, min(maxUploadConcurrency, len(files)))
		uploaded  = make([]db.CreateUploadImageOptions, len(files))
		firstOnce sync.Once
		firstIdx  = -1
		firstErr  error
	)

	for i, file := range files {
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-uploadCtx.Done():
				return
			}
			if uploadCtx.Err() != nil {
				return
			}
			key, digest, err := uploader.Upload(uploadCtx, file)
			if err != nil {
				wasFirst := false
				firstOnce.Do(func() {
					wasFirst = true
					firstIdx = i
					firstErr = err
					cancel()
				})
				// If the upload was canceled or timed out mid-flight, S3 may still have
				// committed the object; record its key so Discard cleans it up.
				if key != "" && (!wasFirst || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
					uploaded[i] = db.CreateUploadImageOptions{
						Key: key,
					}
				}
				return
			}
			uploaded[i] = db.CreateUploadImageOptions{
				UploaderUserID: userID,
				Name:           file.Filename,
				FileSize:       file.Size,
				Md5:            digest,
				Key:            key,
			}
		})
	}
	wg.Wait()

	batch := &Batch{
		uploader: uploader,
		files:    make([]db.CreateUploadImageOptions, 0, len(files)),
	}
	for _, item := range uploaded {
		if item.Key != "" {
			batch.files = append(batch.files, item)
		}
	}
	if firstErr != nil {
		batch.Discard(ctx)
		return nil, firstIdx, firstErr
	}
	if err := ctx.Err(); err != nil {
		batch.Discard(ctx)
		return nil, -1, err
	}
	return batch, -1, nil
}

// Save binds the images using the same transaction as the question or answer.
func (b *Batch) Save(ctx context.Context, store db.UploadImagesStore, typ db.UploadImageQuestionType, questionID uint) error {
	return store.SaveQuestionImages(ctx, b.files, typ, questionID)
}

// Discard removes the objects from a failed upload or transaction, even after a disconnect.
func (b *Batch) Discard(ctx context.Context) {
	if b == nil || len(b.files) == 0 {
		return
	}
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
