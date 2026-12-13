// Copyright 2024 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package storage

import (
	"context"
	"fmt"
	"mime/multipart"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/cockroachdb/errors"
	"github.com/thanhpk/randstr"
	"github.com/wuhan005/gadget"

	"github.com/wuhan005/NekoBox/internal/conf"
)

type s3ClientConfig struct {
	endpoint     string
	accessID     string
	accessSecret string
}

var (
	s3ClientMu     sync.Mutex
	cachedS3Config s3ClientConfig
	cachedS3Client *s3.Client
)

func getS3Client(ctx context.Context) (*s3.Client, error) {
	cfgKey := s3ClientConfig{
		endpoint:     conf.Upload.ImageEndpoint,
		accessID:     conf.Upload.ImageAccessID,
		accessSecret: conf.Upload.ImageAccessSecret,
	}

	s3ClientMu.Lock()
	defer s3ClientMu.Unlock()
	if cachedS3Client != nil && cachedS3Config == cfgKey {
		return cachedS3Client, nil
	}

	r2Resolver := aws.EndpointResolverWithOptionsFunc(func(service, region string, options ...interface{}) (aws.Endpoint, error) {
		return aws.Endpoint{
			URL:               cfgKey.endpoint,
			HostnameImmutable: true,
			Source:            aws.EndpointSourceCustom,
		}, nil
	})

	cfg, err := config.LoadDefaultConfig(context.WithoutCancel(ctx),
		config.WithEndpointResolverWithOptions(r2Resolver),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfgKey.accessID, cfgKey.accessSecret, "")),
		config.WithRegion("auto"),
	)
	if err != nil {
		return nil, errors.Wrap(err, "load config")
	}

	cachedS3Client = s3.NewFromConfig(cfg)
	cachedS3Config = cfgKey
	return cachedS3Client, nil
}

// ImageURL returns the public CDN URL for an uploaded image.
func ImageURL(key string) string {
	return "https://" + conf.Upload.ImageBucketCDNHost + "/" + key
}

func UploadPictureToS3(file multipart.File, fileHeader *multipart.FileHeader) (string, error) {
	now := time.Now()
	year := now.Year()
	month := int(now.Month())
	day := now.Day()

	key := fmt.Sprintf("%s%d/%02d/%02d/%s", PictureKeyPrefix, year, month, day, randstr.Hex(15))

	ctx := context.Background()
	client, err := getS3Client(ctx)
	if err != nil {
		return "", err
	}
	if err := gadget.Retry(5, func() error {
		if _, err := client.PutObject(ctx, &s3.PutObjectInput{
			Bucket:        aws.String(conf.Upload.ImageBucket),
			Key:           aws.String(key),
			Body:          file,
			ContentLength: aws.Int64(fileHeader.Size),
		}); err != nil {
			return errors.Wrap(err, "put object")
		}
		return nil
	}); err != nil {
		return "", errors.Wrap(err, "retry 5 times")
	}

	return ImageURL(key), nil
}
