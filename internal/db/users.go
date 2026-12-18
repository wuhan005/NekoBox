// Copyright 2022 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package db

import (
	"context"
	"strings"

	"github.com/cockroachdb/errors"
	"github.com/rs/xid"
	"github.com/samber/lo"
	"github.com/wuhan005/gadget"
	"gorm.io/gorm"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/dbutil"
	"github.com/wuhan005/NekoBox/internal/i18n"
	"github.com/wuhan005/NekoBox/internal/tracing"
)

var Users UsersStore

var _ UsersStore = (*users)(nil)

type UsersStore interface {
	Create(ctx context.Context, opts CreateUserOptions) error
	GetByID(ctx context.Context, id uint) (*User, error)
	GetByIDs(ctx context.Context, ids []uint) ([]*User, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetByDomain(ctx context.Context, domain string) (*User, error)
	Update(ctx context.Context, id uint, opts UpdateUserOptions) error
	SetName(ctx context.Context, id uint, name string) error
	UpdateHarassmentSetting(ctx context.Context, id uint, options HarassmentSettingOptions) error
	SetTheme(ctx context.Context, id uint, theme ThemeType) error
	SetLanguage(ctx context.Context, id uint, language string) error
	Authenticate(ctx context.Context, email, password string) (*User, error)
	ChangePassword(ctx context.Context, id uint, oldPassword, newPassword string) error
	UpdatePassword(ctx context.Context, id uint, newPassword string) error
	Deactivate(ctx context.Context, id uint) error
}

func NewUsersStore(db *gorm.DB) UsersStore {
	return &users{db}
}

type users struct {
	*gorm.DB
}

// The second part of each unique index is NULL for deactivated accounts.
// Both databases allow multiple NULLs, so names can be reused after deletion.
type User struct {
	gorm.Model
	UID               string
	Name              string
	Password          string
	Email             string `gorm:"index:idx_users_email_unique,unique,expression:email\\,(CASE WHEN deleted_at IS NULL THEN 1 END)"`
	Avatar            string
	Domain            string `gorm:"index:idx_users_domain_unique,unique,expression:domain\\,(CASE WHEN deleted_at IS NULL THEN 1 END)"`
	Background        string
	Intro             string
	Notify            NotifyType
	HarassmentSetting HarassmentSettingType
	BlockWords        string
	Theme             ThemeType
	Language          string `gorm:"size:16"`
	SessionVersion    uint   `gorm:"not null;default:0"`
}

func (u *User) BeforeCreate(_ *gorm.DB) error {
	u.UID = xid.New().String()
	return nil
}

type NotifyType string

const (
	NotifyTypeEmail NotifyType = "email"
	NotifyTypeNone  NotifyType = "none"
)

type HarassmentSettingType string

const (
	HarassmentSettingNone             HarassmentSettingType = "none"
	HarassmentSettingTypeRegisterOnly HarassmentSettingType = "register_only"
)

type ThemeType string

const (
	ThemeAuto  ThemeType = "auto"
	ThemeLight ThemeType = "light"
	ThemeDark  ThemeType = "dark"
)

// EffectiveHarassmentSetting returns the harassment setting of the user, which is none if it has never been set.
func (u *User) EffectiveHarassmentSetting() HarassmentSettingType {
	if u.HarassmentSetting == "" {
		return HarassmentSettingNone
	}
	return u.HarassmentSetting
}

func (u *User) EncodePassword() {
	u.Password = gadget.HmacSha1(u.Password, conf.Server.Salt)
}

func (u *User) Authenticate(password string) bool {
	password = gadget.HmacSha1(password, conf.Server.Salt)
	return u.Password == password
}

type CreateUserOptions struct {
	Name       string
	Password   string
	Email      string
	Avatar     string
	Domain     string
	Background string
	Intro      string
	Language   string
}

var (
	ErrUserNotExists   = errors.New("user does not exist")
	ErrBadCredential   = errors.New("bad credential")
	ErrDuplicateEmail  = errors.New("duplicate email")
	ErrDuplicateDomain = errors.New("duplicate domain")
)

func (db *users) Create(ctx context.Context, opts CreateUserOptions) error {
	lang := ""
	if i18n.IsSupported(opts.Language) {
		lang = opts.Language
	}
	newUser := &User{
		Name:       opts.Name,
		Password:   opts.Password,
		Email:      opts.Email,
		Avatar:     opts.Avatar,
		Domain:     opts.Domain,
		Background: opts.Background,
		Intro:      opts.Intro,
		Notify:     NotifyTypeEmail,
		Language:   lang,
	}
	newUser.EncodePassword()

	// Let the unique indexes arbitrate concurrent registrations. otelgorm sees
	// the driver error before Create returns, so give it the same classification.
	tx := tracing.WithExpectedCreateError(ctx, db.DB, func(err error) bool {
		return registrationConflict(err) != nil
	})
	if err := tx.Create(newUser).Error; err != nil {
		if conflict := registrationConflict(err); conflict != nil {
			return conflict
		}
		return errors.Wrap(err, "create user")
	}
	return nil
}

func registrationConflict(err error) error {
	switch {
	case dbutil.IsUniqueViolation(err, "idx_users_email_unique"):
		return ErrDuplicateEmail
	case dbutil.IsUniqueViolation(err, "idx_users_domain_unique"):
		return ErrDuplicateDomain
	default:
		return nil
	}
}

func (db *users) getBy(ctx context.Context, where string, args ...interface{}) (*User, error) {
	var user User
	if err := db.WithContext(ctx).Where(where, args...).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotExists
		}
		return nil, errors.Wrap(err, "get user")
	}
	return &user, nil
}

func (db *users) GetByID(ctx context.Context, id uint) (*User, error) {
	return db.getBy(ctx, "id = ?", id)
}

func (db *users) GetByIDs(ctx context.Context, ids []uint) ([]*User, error) {
	if len(ids) == 0 {
		return []*User{}, nil
	}

	ids = lo.Uniq(ids)
	users := make([]*User, 0, len(ids))
	if err := db.WithContext(ctx).Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, errors.Wrap(err, "get users by IDs")
	}
	return users, nil
}

func (db *users) GetByEmail(ctx context.Context, email string) (*User, error) {
	return db.getBy(ctx, "email = ?", email)
}

func (db *users) GetByDomain(ctx context.Context, domain string) (*User, error) {
	return db.getBy(ctx, "domain = ?", domain)
}

type UpdateUserOptions struct {
	Name       string
	Avatar     string
	Background string
	Intro      string
	Notify     NotifyType
}

func (db *users) Update(ctx context.Context, id uint, opts UpdateUserOptions) error {
	_, err := db.GetByID(ctx, id)
	if err != nil {
		return errors.Wrap(err, "get user by id")
	}

	switch opts.Notify {
	case NotifyTypeEmail, NotifyTypeNone:
	default:
		return errors.Errorf("unexpected notify type: %q", opts.Notify)
	}

	if err := db.WithContext(ctx).Where("id = ?", id).Updates(&User{
		Name:       opts.Name,
		Avatar:     opts.Avatar,
		Background: opts.Background,
		Intro:      opts.Intro,
		Notify:     opts.Notify,
	}).Error; err != nil {
		return errors.Wrap(err, "update user")
	}
	return nil
}

func (db *users) SetName(ctx context.Context, id uint, name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("name cannot be empty")
	}

	if err := db.WithContext(ctx).Model(&User{}).Where("id = ?", id).Update("name", name).Error; err != nil {
		return errors.Wrap(err, "update user name")
	}
	return nil
}

type HarassmentSettingOptions struct {
	Type       HarassmentSettingType
	BlockWords string
}

func (db *users) UpdateHarassmentSetting(ctx context.Context, id uint, options HarassmentSettingOptions) error {
	typ := options.Type

	switch typ {
	case HarassmentSettingNone, HarassmentSettingTypeRegisterOnly:
	default:
		return errors.Errorf("unexpected harassment setting type: %q", typ)
	}

	if err := db.WithContext(ctx).Model(&User{}).Where("id = ?", id).Updates(map[string]interface{}{
		"HarassmentSetting": typ,
		"BlockWords":        options.BlockWords,
	}).Error; err != nil {
		return errors.Wrap(err, "update user")
	}
	return nil
}

func (db *users) SetTheme(ctx context.Context, id uint, theme ThemeType) error {
	switch theme {
	case ThemeAuto, ThemeLight, ThemeDark:
	default:
		return errors.Errorf("unexpected theme: %q", theme)
	}

	if err := db.WithContext(ctx).Model(&User{}).Where("id = ?", id).Update("theme", theme).Error; err != nil {
		return errors.Wrap(err, "update user theme")
	}
	return nil
}

func (db *users) SetLanguage(ctx context.Context, id uint, language string) error {
	if !i18n.IsSupported(language) {
		return errors.Errorf("unexpected language: %q", language)
	}

	if err := db.WithContext(ctx).Model(&User{}).Where("id = ?", id).Update("language", language).Error; err != nil {
		return errors.Wrap(err, "update user language")
	}
	return nil
}

func (db *users) Authenticate(ctx context.Context, email, password string) (*User, error) {
	u, err := db.GetByEmail(ctx, email)
	if err != nil {
		return nil, ErrBadCredential
	}

	if !u.Authenticate(password) {
		return nil, ErrBadCredential
	}

	return u, nil
}

func (db *users) ChangePassword(ctx context.Context, id uint, oldPassword, newPassword string) error {
	u, err := db.GetByID(ctx, id)
	if err != nil {
		return errors.Wrap(err, "get user by id")
	}

	if !u.Authenticate(oldPassword) {
		return ErrBadCredential
	}

	return db.setPassword(ctx, u, newPassword)
}

func (db *users) UpdatePassword(ctx context.Context, id uint, newPassword string) error {
	u, err := db.GetByID(ctx, id)
	if err != nil {
		return errors.Wrap(err, "get user by id")
	}

	return db.setPassword(ctx, u, newPassword)
}

// setPassword updates the password and bumps the session version to sign out all the existing sessions.
func (db *users) setPassword(ctx context.Context, u *User, newPassword string) error {
	u.Password = newPassword
	u.EncodePassword()

	if err := db.WithContext(ctx).Model(&User{}).Where("id = ?", u.ID).Updates(map[string]interface{}{
		"password":        u.Password,
		"session_version": gorm.Expr("session_version + 1"),
	}).Error; err != nil {
		return errors.Wrap(err, "change password")
	}
	return nil
}

func (db *users) Deactivate(ctx context.Context, id uint) error {
	u, err := db.GetByID(ctx, id)
	if err != nil {
		return errors.Wrap(err, "get user by id")
	}

	if err := db.WithContext(ctx).Model(&User{}).Delete("id = ?", u.ID).Error; err != nil {
		return errors.Wrap(err, "delete user")
	}
	return nil
}
