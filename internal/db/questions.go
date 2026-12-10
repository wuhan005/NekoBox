// Copyright 2022 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package db

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/cockroachdb/errors"
	"github.com/thanhpk/randstr"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/wuhan005/NekoBox/internal/dbutil"
)

var Questions QuestionsStore

type QuestionsStore interface {
	Create(ctx context.Context, opts CreateQuestionOptions) (*Question, error)
	GetByID(ctx context.Context, id uint) (*Question, error)
	GetByUserID(ctx context.Context, userID uint, opts GetQuestionsByUserIDOptions) ([]*Question, error)
	GetByAskUserID(ctx context.Context, userID uint, opts GetQuestionsByAskUserIDOptions) ([]*Question, error)
	CountByAskUserID(ctx context.Context, userID uint, opts GetQuestionsCountOptions) (int64, error)
	AnswerByID(ctx context.Context, id uint, answer string) error
	DeleteByID(ctx context.Context, id uint) error
	UpdateCensor(ctx context.Context, id uint, opts UpdateQuestionCensorOptions) error
	Count(ctx context.Context, userID uint, opts GetQuestionsCountOptions) (int64, error)
	SetPrivate(ctx context.Context, id uint) error
	SetPublic(ctx context.Context, id uint) error
}

func NewQuestionsStore(db *gorm.DB) QuestionsStore {
	return &questions{db}
}

type questions struct {
	*gorm.DB
}

type Question struct {
	dbutil.Model
	FromIP                string
	UserID                uint `gorm:"index:idx_question_user_id_id,expression:user_id\\,id"`
	Content               string
	ContentCensorMetadata datatypes.JSON
	Token                 string
	Answer                string
	AnswerCensorMetadata  datatypes.JSON
	ReceiveReplyEmail     string
	ReceiveReplyLanguage  string `gorm:"size:16"`
	AskerUserID           uint   `gorm:"index:idx_question_asker_user_id_id,expression:asker_user_id\\,id"`
	IsPrivate             bool `gorm:"default: FALSE; NOT NULL"`
}

type CreateQuestionOptions struct {
	FromIP               string
	UserID               uint
	Content              string
	ReceiveReplyEmail    string
	ReceiveReplyLanguage string
	AskerUserID          uint
	IsPrivate            bool
}

func (db *questions) Create(ctx context.Context, opts CreateQuestionOptions) (*Question, error) {
	question := Question{
		FromIP:               opts.FromIP,
		UserID:               opts.UserID,
		Token:                randstr.String(6),
		Content:              opts.Content,
		ReceiveReplyEmail:    opts.ReceiveReplyEmail,
		ReceiveReplyLanguage: opts.ReceiveReplyLanguage,
		AskerUserID:          opts.AskerUserID,
		IsPrivate:            opts.IsPrivate,
	}
	return &question, db.WithContext(ctx).Create(&question).Error
}

type UpdateQuestionCensorOptions struct {
	ContentCensorMetadata json.RawMessage
	AnswerCensorMetadata  json.RawMessage
}

// UpdateCensor writes only the valid censor results and keeps the original values for the invalid ones. It is a no-op if the question does not exist.
func (db *questions) UpdateCensor(ctx context.Context, id uint, opts UpdateQuestionCensorOptions) error {
	updates := make(map[string]interface{}, 2)
	if checkTextCensorResponseValid(opts.ContentCensorMetadata) {
		updates["content_censor_metadata"] = datatypes.JSON(opts.ContentCensorMetadata)
	}
	if checkTextCensorResponseValid(opts.AnswerCensorMetadata) {
		updates["answer_censor_metadata"] = datatypes.JSON(opts.AnswerCensorMetadata)
	}
	if len(updates) == 0 {
		return nil
	}

	return db.WithContext(ctx).Model(&Question{}).Where("id = ?", id).Updates(updates).Error
}

func checkTextCensorResponseValid(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}

	if bytes.EqualFold(raw, []byte("null")) {
		return false
	}

	var response struct {
		SourceName string `json:"source_name"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return false
	}
	return response.SourceName != ""
}

var ErrQuestionNotExist = errors.New("question does not exist")

func (db *questions) GetByID(ctx context.Context, id uint) (*Question, error) {
	var question Question
	if err := db.WithContext(ctx).First(&question, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrQuestionNotExist
		}
		return nil, errors.Wrap(err, "get question by ID")
	}
	return &question, nil
}

func (db *questions) getBy(ctx context.Context, cursor *dbutil.Cursor, whereQuery string, args ...interface{}) ([]*Question, error) {
	var questions []*Question
	q := db.WithContext(ctx).Where(whereQuery, args...)

	if cursor != nil {
		cursorID := cursor.Value
		if cursorID != nil && fmt.Sprintf("%v", cursorID) != "" {
			// For we ordered by ID DESC, so we need to use `>` instead of `<`.
			q = q.Where(`id < ?`, cursorID)
		}

		limit := cursor.Limit()
		q = q.Limit(limit)
	}

	q = q.Order("id DESC")
	if err := q.Find(&questions).Error; err != nil {
		return nil, errors.Wrap(err, "get questions by page ID")
	}
	return questions, nil
}

type GetQuestionsByUserIDOptions struct {
	*dbutil.Cursor
	FilterAnswered bool
	ShowPrivate    bool
}

func (db *questions) GetByUserID(ctx context.Context, userID uint, opts GetQuestionsByUserIDOptions) ([]*Question, error) {
	where := `user_id = ?`
	args := userID

	if opts.FilterAnswered {
		where = `user_id = ? AND answer != ''`
	}
	if !opts.ShowPrivate {
		where += ` AND is_private = false`
	}

	questions, err := db.getBy(ctx, opts.Cursor, where, args)
	if err != nil {
		return nil, errors.Wrap(err, "get by")
	}
	return questions, nil
}

type GetQuestionsByAskUserIDOptions struct {
	*dbutil.Cursor
	FilterAnswered bool
	ShowPrivate    bool
}

func (db *questions) GetByAskUserID(ctx context.Context, userID uint, opts GetQuestionsByAskUserIDOptions) ([]*Question, error) {
	where := `asker_user_id = ?`
	args := userID

	if opts.FilterAnswered {
		where = `asker_user_id = ? AND answer != ''`
	}
	if !opts.ShowPrivate {
		where += ` AND is_private = false`
	}

	questions, err := db.getBy(ctx, opts.Cursor, where, args)
	if err != nil {
		return nil, errors.Wrap(err, "get by")
	}
	return questions, nil
}

func (db *questions) AnswerByID(ctx context.Context, id uint, answer string) error {
	result := db.WithContext(ctx).Model(&Question{}).Where("id = ?", id).Update("answer", answer)
	if result.Error != nil {
		return errors.Wrap(result.Error, "update question answer")
	}
	// updated_at always changes, so RowsAffected is reliable even though MySQL only counts the changed rows.
	if result.RowsAffected == 0 {
		return ErrQuestionNotExist
	}
	return nil
}

func (db *questions) DeleteByID(ctx context.Context, id uint) error {
	result := db.WithContext(ctx).Delete(&Question{}, id)
	if result.Error != nil {
		return errors.Wrap(result.Error, "delete question")
	}
	if result.RowsAffected == 0 {
		return ErrQuestionNotExist
	}
	return nil
}

type GetQuestionsCountOptions struct {
	FilterAnswered bool
	ShowPrivate    bool
}

func (db *questions) Count(ctx context.Context, userID uint, opts GetQuestionsCountOptions) (int64, error) {
	return db.countBy(ctx, "user_id", userID, opts)
}

func (db *questions) CountByAskUserID(ctx context.Context, userID uint, opts GetQuestionsCountOptions) (int64, error) {
	return db.countBy(ctx, "asker_user_id", userID, opts)
}

func (db *questions) countBy(ctx context.Context, column string, userID uint, opts GetQuestionsCountOptions) (int64, error) {
	q := db.WithContext(ctx).Model(&Question{})
	if opts.FilterAnswered {
		q = q.Where(fmt.Sprintf("%s = ? AND answer != ''", column), userID)
	} else {
		q = q.Where(fmt.Sprintf("%s = ?", column), userID)
	}
	if !opts.ShowPrivate {
		q = q.Where(`is_private = ?`, false)
	}

	var count int64
	return count, q.Count(&count).Error
}

func (db *questions) SetPrivate(ctx context.Context, id uint) error {
	return db.WithContext(ctx).Model(&Question{}).Where("id = ?", id).Update("is_private", true).Error
}

func (db *questions) SetPublic(ctx context.Context, id uint) error {
	return db.WithContext(ctx).Model(&Question{}).Where("id = ?", id).Update("is_private", false).Error
}
