// Copyright 2022 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package form

import (
	"mime/multipart"
)

type PostQuestion struct {
	Content           string                  `form:"content" valid:"required;maxlen:1000"`
	ReceiveReplyEmail string                  `form:"receiveReplyEmail"`
	Images            []*multipart.FileHeader `form:"images[]"`
	IsPrivate         bool                    `form:"isPrivate"`
	Captcha           string                  `form:"captcha" valid:"required" msg:"captcha::load_error"`
}
