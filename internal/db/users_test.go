// Copyright 2023 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package db

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestUsers(t *testing.T) {
	t.Parallel()

	db, cleanup := newTestDB(t)
	ctx := context.Background()

	usersStore := NewUsersStore(db)

	for _, tc := range []struct {
		name string
		test func(t *testing.T, ctx context.Context, db *users)
	}{
		{"Create", testUsersCreate},
		{"GetByID", testUsersGetByID},
		{"GetByIDs", testUsersGetByIDs},
		{"GetByEmail", testUsersGetByEmail},
		{"GetByDomain", testUsersGetByDomain},
		{"Update", testUsersUpdate},
		{"SetName", testUsersSetName},
		{"UpdateHarassmentSetting", testUsersUpdateHarassmentSetting},
		{"SetTheme", testUsersSetTheme},
		{"Authenticate", testUsersAuthenticate},
		{"ChangePassword", testUsersChangePassword},
		{"UpdatePassword", testUsersUpdatePassword},
		{"Deactivate", testUsersDeactivate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(func() {
				if err := cleanup("users"); err != nil {
					t.Fatal(err)
				}
			})
			tc.test(t, ctx, usersStore.(*users))
		})
	}
}

func testUsersCreate(t *testing.T, ctx context.Context, db *users) {
	t.Run("normal", func(t *testing.T) {
		err := db.Create(ctx, CreateUserOptions{
			Name:       "E99p1ant",
			Password:   "super_secret",
			Email:      "i@github.red",
			Avatar:     "avater.png",
			Domain:     "e99",
			Background: "background.png",
			Intro:      "Be cool, but also be warm.",
		})
		require.Nil(t, err)
	})

	t.Run("repeat email", func(t *testing.T) {
		err := db.Create(ctx, CreateUserOptions{
			Name:       "E99p1ant",
			Password:   "super_secret",
			Email:      "i@github.red",
			Avatar:     "avater.png",
			Domain:     "e99p1ant",
			Background: "background.png",
			Intro:      "Be cool, but also be warm.",
		})
		require.Equal(t, ErrDuplicateEmail, err)
	})

	t.Run("repeat domain", func(t *testing.T) {
		err := db.Create(ctx, CreateUserOptions{
			Name:       "E99p1ant",
			Password:   "super_secret",
			Email:      "e99@github.red",
			Avatar:     "avater.png",
			Domain:     "e99",
			Background: "background.png",
			Intro:      "Be cool, but also be warm.",
		})
		require.Equal(t, ErrDuplicateDomain, err)
	})
}

func testUsersGetByID(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		got, err := db.GetByID(ctx, 1)
		require.Nil(t, err)

		got.CreatedAt = time.Time{}
		got.UpdatedAt = time.Time{}

		want := &User{
			Model: gorm.Model{
				ID: 1,
			},
			UID:        got.UID,
			Name:       "E99p1ant",
			Password:   "super_secret",
			Email:      "i@github.red",
			Avatar:     "avater.png",
			Domain:     "e99",
			Background: "background.png",
			Intro:      "Be cool, but also be warm.",
			Notify:     NotifyTypeEmail,
		}
		want.EncodePassword()
		require.Equal(t, want, got)
	})

	t.Run("not found", func(t *testing.T) {
		_, err := db.GetByID(ctx, 404)
		require.Equal(t, ErrUserNotExists, err)
	})
}

func testUsersGetByIDs(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	err = db.Create(ctx, CreateUserOptions{
		Name:       "Wuhan",
		Password:   "super_secret",
		Email:      "w@github.red",
		Avatar:     "avater2.png",
		Domain:     "wuhan",
		Background: "background2.png",
		Intro:      "Go and Vue.",
	})
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		got, err := db.GetByIDs(ctx, []uint{1, 2})
		require.Nil(t, err)
		require.Len(t, got, 2)

		byID := make(map[uint]*User, len(got))
		for _, u := range got {
			byID[u.ID] = u
		}

		require.Equal(t, "e99", byID[1].Domain)
		require.Equal(t, "wuhan", byID[2].Domain)
	})

	t.Run("partial not found and duplicate IDs", func(t *testing.T) {
		got, err := db.GetByIDs(ctx, []uint{1, 404, 1})
		require.Nil(t, err)
		require.Len(t, got, 1)
		require.Equal(t, uint(1), got[0].ID)
	})

	t.Run("empty IDs", func(t *testing.T) {
		got, err := db.GetByIDs(ctx, []uint{})
		require.Nil(t, err)
		require.Empty(t, got)
	})
}

func testUsersGetByEmail(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		got, err := db.GetByEmail(ctx, "i@github.red")
		require.Nil(t, err)

		got.CreatedAt = time.Time{}
		got.UpdatedAt = time.Time{}

		want := &User{
			Model: gorm.Model{
				ID: 1,
			},
			UID:        got.UID,
			Name:       "E99p1ant",
			Password:   "super_secret",
			Email:      "i@github.red",
			Avatar:     "avater.png",
			Domain:     "e99",
			Background: "background.png",
			Intro:      "Be cool, but also be warm.",
			Notify:     NotifyTypeEmail,
		}
		want.EncodePassword()
		require.Equal(t, want, got)
	})

	t.Run("not found", func(t *testing.T) {
		_, err := db.GetByEmail(ctx, "404")
		require.Equal(t, ErrUserNotExists, err)
	})
}

func testUsersGetByDomain(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		got, err := db.GetByDomain(ctx, "e99")
		require.Nil(t, err)

		got.CreatedAt = time.Time{}
		got.UpdatedAt = time.Time{}

		want := &User{
			Model: gorm.Model{
				ID: 1,
			},
			UID:        got.UID,
			Name:       "E99p1ant",
			Password:   "super_secret",
			Email:      "i@github.red",
			Avatar:     "avater.png",
			Domain:     "e99",
			Background: "background.png",
			Intro:      "Be cool, but also be warm.",
			Notify:     NotifyTypeEmail,
		}
		want.EncodePassword()
		require.Equal(t, want, got)
	})

	t.Run("not found", func(t *testing.T) {
		_, err := db.GetByDomain(ctx, "404")
		require.Equal(t, ErrUserNotExists, err)
	})
}

func testUsersUpdate(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		err := db.Update(ctx, 1, UpdateUserOptions{
			Name:       "e99",
			Avatar:     "new_avatar.png",
			Background: "new_background.png",
			Intro:      "Be cool, but also be warm!!",
			Notify:     NotifyTypeNone,
		})
		require.Nil(t, err)

		got, err := db.GetByID(ctx, 1)
		require.Nil(t, err)

		got.CreatedAt = time.Time{}
		got.UpdatedAt = time.Time{}

		want := &User{
			Model: gorm.Model{
				ID: 1,
			},
			UID:        got.UID,
			Name:       "e99",
			Password:   "super_secret",
			Email:      "i@github.red",
			Avatar:     "new_avatar.png",
			Domain:     "e99",
			Background: "new_background.png",
			Intro:      "Be cool, but also be warm!!",
			Notify:     NotifyTypeNone,
		}
		want.EncodePassword()
		require.Equal(t, want, got)
	})
}

func testUsersSetName(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		err := db.SetName(ctx, 1, "new-name")
		require.Nil(t, err)

		got, err := db.GetByID(ctx, 1)
		require.Nil(t, err)
		require.Equal(t, "new-name", got.Name)
	})

	t.Run("empty name", func(t *testing.T) {
		err := db.SetName(ctx, 1, "   ")
		require.EqualError(t, err, "name cannot be empty")
	})
}

func testUsersUpdateHarassmentSetting(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		err := db.UpdateHarassmentSetting(ctx, 1, HarassmentSettingOptions{
			Type: HarassmentSettingNone,
		})
		require.Nil(t, err)
	})

	t.Run("unexpected harassment setting", func(t *testing.T) {
		err := db.UpdateHarassmentSetting(ctx, 1, HarassmentSettingOptions{
			Type: "not found",
		})
		require.NotNil(t, err)
	})
}

func testUsersSetTheme(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	got, err := db.GetByID(ctx, 1)
	require.Nil(t, err)
	require.Equal(t, ThemeType(""), got.Theme)

	t.Run("normal", func(t *testing.T) {
		err := db.SetTheme(ctx, 1, ThemeDark)
		require.Nil(t, err)

		got, err := db.GetByID(ctx, 1)
		require.Nil(t, err)
		require.Equal(t, ThemeDark, got.Theme)
	})

	t.Run("unexpected theme", func(t *testing.T) {
		err := db.SetTheme(ctx, 1, "sepia")
		require.EqualError(t, err, `unexpected theme: "sepia"`)

		got, err := db.GetByID(ctx, 1)
		require.Nil(t, err)
		require.Equal(t, ThemeDark, got.Theme)
	})
}

func testUsersAuthenticate(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	got, err := db.Authenticate(ctx, "i@github.red", "super_secret")
	require.Nil(t, err)

	got.CreatedAt = time.Time{}
	got.UpdatedAt = time.Time{}

	want := &User{
		Model: gorm.Model{
			ID: 1,
		},
		UID:        got.UID,
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
		Notify:     NotifyTypeEmail,
	}
	want.EncodePassword()
	require.Equal(t, want, got)
}

func testUsersChangePassword(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		err := db.ChangePassword(ctx, 1, "super_secret", "new_password")
		require.Nil(t, err)

		got, err := db.GetByID(ctx, 1)
		require.Nil(t, err)
		require.True(t, got.Authenticate("new_password"))
		require.Equal(t, uint(1), got.SessionVersion)
	})

	t.Run("wrong password", func(t *testing.T) {
		err := db.ChangePassword(ctx, 1, "wrong_password", "new_password")
		require.Equal(t, ErrBadCredential, err)

		got, err := db.GetByID(ctx, 1)
		require.Nil(t, err)
		require.Equal(t, uint(1), got.SessionVersion)
	})
}

func testUsersUpdatePassword(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		err := db.UpdatePassword(ctx, 1, "new_password")
		require.Nil(t, err)

		got, err := db.GetByID(ctx, 1)
		require.Nil(t, err)
		require.True(t, got.Authenticate("new_password"))
		require.Equal(t, uint(1), got.SessionVersion)
	})
}

func testUsersDeactivate(t *testing.T, ctx context.Context, db *users) {
	err := db.Create(ctx, CreateUserOptions{
		Name:       "E99p1ant",
		Password:   "super_secret",
		Email:      "i@github.red",
		Avatar:     "avater.png",
		Domain:     "e99",
		Background: "background.png",
		Intro:      "Be cool, but also be warm.",
	})
	require.Nil(t, err)

	t.Run("normal", func(t *testing.T) {
		err := db.Deactivate(ctx, 1)
		require.Nil(t, err)
	})

	t.Run("not found", func(t *testing.T) {
		err := db.Deactivate(ctx, 404)
		require.NotNil(t, err)
	})
}

func TestUsersParallelRegistration(t *testing.T) {
	for _, tc := range []struct {
		name, secondEmail, secondDomain string
		conflict                        error
	}{
		{"same email", "alice@example.test", "bob", ErrDuplicateEmail},
		{"same domain", "bob@example.test", "alice", ErrDuplicateDomain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, _ := newTestDB(t)
			store := NewUsersStore(conn)
			// Pause immediately before insertion so both availability checks can finish.
			// The timeout allows implementations that serialize registration to proceed.
			ready := make(chan struct{}, 2)
			release := make(chan struct{})
			require.NoError(t, conn.Callback().Create().Before("gorm:create").Register("test:parallel_registration", func(tx *gorm.DB) {
				if tx.Statement.Table != "users" {
					return
				}
				select {
				case ready <- struct{}{}:
				case <-release:
					return
				}
				<-release
			}))
			results := make(chan error, 2)
			register := func(email, domain string) {
				results <- store.Create(t.Context(), CreateUserOptions{
					Email: email, Domain: domain, Name: "Registration", Password: "test-password",
				})
			}
			go register("alice@example.test", "alice")
			go register(tc.secondEmail, tc.secondDomain)
			timer := time.NewTimer(2 * time.Second)
			defer timer.Stop()
		wait:
			for range 2 {
				select {
				case <-ready:
				case <-timer.C:
					break wait
				}
			}
			close(release)
			first, second := <-results, <-results
			if first != nil {
				first, second = second, first
			}
			require.NoError(t, first)
			var count int64
			require.NoError(t, conn.Model(&User{}).Count(&count).Error)
			require.EqualValues(t, 1, count, "only one registration should be active")
			require.ErrorIs(t, second, tc.conflict)
		})
	}
}

func TestUsersReuseDeactivatedRegistration(t *testing.T) {
	conn, _ := newTestDB(t)
	store := NewUsersStore(conn)
	opts := CreateUserOptions{Email: "alice@example.test", Domain: "alice", Password: "test-password"}
	for range 2 {
		require.NoError(t, store.Create(t.Context(), opts))
		user, err := store.GetByEmail(t.Context(), opts.Email)
		require.NoError(t, err)
		require.NoError(t, store.Deactivate(t.Context(), user.ID))
	}
	require.NoError(t, store.Create(t.Context(), opts))
	require.NoError(t, conn.AutoMigrate(&User{}))
	var count int64
	require.NoError(t, conn.Unscoped().Model(&User{}).Count(&count).Error)
	require.EqualValues(t, 3, count)
}

func TestUsersMigrateExistingRegistrations(t *testing.T) {
	conn, _ := newTestDB(t)
	const index = "uidx_users_active_email"
	require.NoError(t, conn.Migrator().DropIndex(&User{}, index))
	first := User{Email: "alice@example.test", Domain: "alice"}
	second := User{Email: first.Email, Domain: "bob"}
	require.NoError(t, conn.Create(&first).Error)
	require.NoError(t, conn.Create(&second).Error)

	// Migration must leave both accounts intact for an operator to resolve.
	require.Error(t, conn.AutoMigrate(&User{}))
	var count int64
	require.NoError(t, conn.Model(&User{}).Count(&count).Error)
	require.EqualValues(t, 2, count)
	require.NoError(t, conn.Delete(&second).Error)
	require.NoError(t, conn.AutoMigrate(&User{}))
	require.True(t, conn.Migrator().HasIndex(&User{}, index))
	require.ErrorIs(t, NewUsersStore(conn).Create(t.Context(), CreateUserOptions{
		Email: first.Email, Domain: "another",
	}), ErrDuplicateEmail)
}
