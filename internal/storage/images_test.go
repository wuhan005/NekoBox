package storage

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wuhan005/NekoBox/internal/conf"
)

func TestSafeFileExt(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{"lowercase", "photo.png", ".png"},
		{"uppercase", "PHOTO.JPG", ".jpg"},
		{"alphanumeric", "image.jp2", ".jp2"},
		{"no extension", "photo", ""},
		{"trailing dot", "photo.", ""},
		{"query string", "photo.png?v=1", ""},
		{"fragment", "photo.png#section", ""},
		{"space", "photo.png copy", ""},
		{"percent encoded", "photo.png%20", ""},
		{"unicode", "photo.图片", ""},
		{"too long", "photo." + strings.Repeat("a", 16), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, safeFileExt(tc.in))
		})
	}
}

func TestGetS3ClientReuse(t *testing.T) {
	orig := conf.Upload
	t.Cleanup(func() { conf.Upload = orig })

	conf.Upload.ImageEndpoint = "http://127.0.0.1:9001"
	conf.Upload.ImageAccessID = "key-1"
	conf.Upload.ImageAccessSecret = "secret-1"

	first, err := getS3Client(t.Context())
	require.NoError(t, err)
	second, err := getS3Client(t.Context())
	require.NoError(t, err)
	require.Same(t, first, second)

	conf.Upload.ImageEndpoint = "http://127.0.0.1:9002"
	third, err := getS3Client(t.Context())
	require.NoError(t, err)
	require.NotSame(t, first, third)
}
