package storage

import (
	"context"
	"crypto/md5"
	"fmt"
	"io"
	"mime/multipart"
	"path/filepath"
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
	client, err := newS3Client(ctx)
	if err != nil {
		return nil, err
	}
	return &ImageUploader{client: client, uploader: manager.NewUploader(client), bucket: conf.Upload.ImageBucket}, nil
}

// Upload stores an image and computes its MD5 digest while reading the file.
func (u *ImageUploader) Upload(ctx context.Context, image *multipart.FileHeader) (key, digest string, err error) {
	file, err := image.Open()
	if err != nil {
		return "", "", errors.Wrap(err, "open image")
	}
	defer func() { _ = file.Close() }()

	now := time.Now()
	key = fmt.Sprintf("%d/%d/%s%s", now.Year(), now.Month(), xid.New(), filepath.Ext(image.Filename))
	hasher := md5.New()
	if _, err := u.uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(u.bucket),
		Key:           aws.String(key),
		Body:          io.TeeReader(file, hasher),
		ContentLength: aws.Int64(image.Size),
	}); err != nil {
		return "", "", errors.Wrap(err, "put object")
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
