package storage

import (
	"context"
	"crypto/md5"
	"fmt"
	"io"
	"mime/multipart"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/cockroachdb/errors"
	"github.com/rs/xid"

	"github.com/wuhan005/NekoBox/internal/conf"
)

// ImageUploader shares one S3 client across a batch of images.
type ImageUploader struct {
	client   *s3.Client
	uploader *manager.Uploader
	bucket   string
}

func NewImageUploader(ctx context.Context) (*ImageUploader, error) {
	client, err := getS3Client(ctx)
	if err != nil {
		return nil, err
	}
	return &ImageUploader{
		client:   client,
		uploader: manager.NewUploader(client),
		bucket:   conf.Upload.ImageBucket,
	}, nil
}

// Upload stores an image and computes its MD5 digest while reading the file.
// If the S3 upload fails after an object key is chosen, the key is still returned
// so callers can clean up objects whose upload outcome is uncertain.
func (u *ImageUploader) Upload(ctx context.Context, image *multipart.FileHeader) (key, digest string, err error) {
	file, err := image.Open()
	if err != nil {
		return "", "", errors.Wrap(err, "open image")
	}
	defer func() { _ = file.Close() }()

	now := time.Now()
	key = fmt.Sprintf("%d/%d/%s%s", now.Year(), now.Month(), xid.New(), safeFileExt(image.Filename))
	hasher := md5.New()
	if _, err := u.uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(u.bucket),
		Key:           aws.String(key),
		Body:          io.TeeReader(file, hasher),
		ContentLength: aws.Int64(image.Size),
	}); err != nil {
		return key, "", errors.Wrap(err, "put object")
	}
	return key, fmt.Sprintf("%x", hasher.Sum(nil)), nil
}

func (u *ImageUploader) Delete(ctx context.Context, key string) error {
	_, err := u.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(u.bucket),
		Key:    aws.String(key),
	})
	return err
}

// safeFileExt returns a lowercase ASCII alphanumeric file extension (e.g. ".png"),
// or "" when the filename has no URL-safe extension.
func safeFileExt(filename string) string {
	ext := filepath.Ext(filename)
	if len(ext) < 2 || len(ext) > 16 {
		return ""
	}
	for i := 1; i < len(ext); i++ {
		b := ext[i]
		if (b < 'a' || b > 'z') && (b < 'A' || b > 'Z') && (b < '0' || b > '9') {
			return ""
		}
	}
	return strings.ToLower(ext)
}
