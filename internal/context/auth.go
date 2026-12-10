// Copyright 2022 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package context

import (
	"net/http"

	"github.com/flamego/flamego"
	"github.com/flamego/session"

	"github.com/wuhan005/NekoBox/internal/db"
)

const (
	SessionKeyUserID         = "nekobox:auth:user-id"
	SessionKeySessionVersion = "nekobox:auth:session-version"
)

// SignInSession signs the user in the session, which is invalidated once the session version of the user changes.
func SignInSession(sess session.Session, user *db.User) {
	sess.Set(SessionKeyUserID, user.ID)
	sess.Set(SessionKeySessionVersion, user.SessionVersion)
}

// authenticatedUser returns the user object of the authenticated user.
func authenticatedUser(ctx flamego.Context, sess session.Session) *db.User {
	uid, ok := sess.Get(SessionKeyUserID).(uint)
	if !ok {
		return nil
	}

	user, err := db.Users.GetByID(ctx.Request().Context(), uid)
	if err != nil {
		return nil
	}

	// Sessions without a version are treated as version 0, so they are kept until the next password change.
	version, _ := sess.Get(SessionKeySessionVersion).(uint)
	if version != user.SessionVersion {
		sess.Flush()
		return nil
	}
	return user
}

type ToggleOptions struct {
	UserSignInRequired  bool
	UserSignOutRequired bool
}

func Toggle(options *ToggleOptions) flamego.Handler {
	return func(ctx Context) error {
		if options.UserSignOutRequired && ctx.IsSignedIn {
			return ctx.Error(http.StatusForbidden, "auth::sign_out_required")
		}

		if options.UserSignInRequired && !ctx.IsSignedIn {
			return ctx.Error(http.StatusUnauthorized, "auth::sign_in_required")
		}
		return nil
	}
}
