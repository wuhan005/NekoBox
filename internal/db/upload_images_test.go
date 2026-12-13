// Copyright 2023 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package db

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUploadImages(t *testing.T) {
	t.Parallel()

	db, cleanup := newTestDB(t)
	ctx := context.Background()

	uploadImagesStore := NewUploadImagesStore(db)

	for _, tc := range []struct {
		name string
		test func(t *testing.T, ctx context.Context, db *uploadImages)
	}{
		{"Create", testUploadImagesCreate},
		{"SaveQuestionImages", testUploadImagesSaveQuestionImages},
		{"GetByQuestionID", testUploadImagesGetByQuestionID},
		{"GetByTypeQuestionID", testUploadImagesGetByTypeQuestionID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(func() {
				if err := cleanup("upload_images", "upload_image_questions"); err != nil {
					t.Fatal(err)
				}
			})
			tc.test(t, ctx, uploadImagesStore.(*uploadImages))
		})
	}
}

func testUploadImagesCreate(t *testing.T, ctx context.Context, db *uploadImages) {
	got, err := db.Create(ctx, CreateUploadImageOptions{
		UploaderUserID: 1,
		Name:           "test.png",
		FileSize:       12345,
		Md5:            "d41d8cd98f00b204e9800998ecf8427e",
		Key:            "uploads/test.png",
	})
	require.Nil(t, err)

	want := &UploadImage{
		Model:          got.Model,
		UploaderUserID: 1,
		Name:           "test.png",
		FileSize:       12345,
		Md5:            "d41d8cd98f00b204e9800998ecf8427e",
		Key:            "uploads/test.png",
	}
	require.Equal(t, want, got)
}

func testUploadImagesSaveQuestionImages(t *testing.T, ctx context.Context, db *uploadImages) {
	ask := UploadImageQuestionTypeAsk
	answer := UploadImageQuestionTypeAnswer
	require.NoError(t, db.SaveQuestionImages(ctx, []CreateUploadImageOptions{{Name: "b.png"}, {Name: "a.png"}}, ask, 1))
	require.NoError(t, db.SaveQuestionImages(ctx, []CreateUploadImageOptions{{Name: "old.png"}}, answer, 1))
	require.NoError(t, db.SaveQuestionImages(ctx, []CreateUploadImageOptions{{Name: "2.png"}, {Name: "1.png"}}, answer, 1))
	require.NoError(t, db.SaveQuestionImages(ctx, nil, answer, 1))

	for typ, names := range map[UploadImageQuestionType][]string{
		ask: {"b.png", "a.png"}, answer: {"2.png", "1.png"},
	} {
		got, err := db.GetByTypeQuestionID(ctx, typ, 1)
		require.NoError(t, err)
		require.Len(t, got, len(names))
		for i, name := range names {
			require.Equal(t, name, got[i].Name)
		}
	}
}

func testUploadImagesGetByQuestionID(t *testing.T, ctx context.Context, db *uploadImages) {
	err := db.SaveQuestionImages(ctx, []CreateUploadImageOptions{{
		UploaderUserID: 1,
		Name:           "test.png",
		FileSize:       12345,
		Md5:            "d41d8cd98f00b204e9800998ecf8427e",
		Key:            "uploads/test.png",
	}}, UploadImageQuestionTypeAsk, 1)
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		got, err := db.GetByQuestionID(ctx, 1)
		require.Nil(t, err)

		want := []*UploadImage{{
			Model:          got[0].Model,
			UploaderUserID: 1,
			Name:           "test.png",
			FileSize:       12345,
			Md5:            "d41d8cd98f00b204e9800998ecf8427e",
			Key:            "uploads/test.png",
		}}
		require.Equal(t, got, want)
	})

	t.Run("not found", func(t *testing.T) {
		got, err := db.GetByQuestionID(ctx, 2)
		require.Nil(t, err)
		require.Equal(t, 0, len(got))
	})
}

func testUploadImagesGetByTypeQuestionID(t *testing.T, ctx context.Context, db *uploadImages) {
	err := db.SaveQuestionImages(ctx, []CreateUploadImageOptions{{
		UploaderUserID: 1,
		Name:           "test.png",
		FileSize:       12345,
		Md5:            "d41d8cd98f00b204e9800998ecf8427e",
		Key:            "uploads/test.png",
	}}, UploadImageQuestionTypeAsk, 1)
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		got, err := db.GetByTypeQuestionID(ctx, UploadImageQuestionTypeAsk, 1)
		require.Nil(t, err)

		want := []*UploadImage{{
			Model:          got[0].Model,
			UploaderUserID: 1,
			Name:           "test.png",
			FileSize:       12345,
			Md5:            "d41d8cd98f00b204e9800998ecf8427e",
			Key:            "uploads/test.png",
		}}
		require.Equal(t, got, want)
	})

	t.Run("not found", func(t *testing.T) {
		got, err := db.GetByTypeQuestionID(ctx, UploadImageQuestionTypeAsk, 2)
		require.Nil(t, err)
		require.Equal(t, 0, len(got))
	})
}
