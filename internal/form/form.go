// Copyright 2025 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package form

import (
	"encoding/json"
	"mime"
	"mime/multipart"
	"net/http"
	"reflect"
	"strings"

	"github.com/flamego/flamego"
	"github.com/unknwon/com"
	"github.com/wuhan005/govalid"

	"github.com/wuhan005/NekoBox/internal/context"
	"github.com/wuhan005/NekoBox/internal/i18n"
)

// Validate checks v using its govalid tags and returns the first localized error message.
func Validate(l i18n.Locale, v interface{}) (string, bool) {
	if l == nil {
		l = i18n.LocaleOf(i18n.LangZhCN)
	}
	errs, ok := govalid.Check(v, i18n.ValidLanguage(l))
	if ok {
		return "", true
	}
	err := errs[0]
	msg := err.Error()
	if err.FieldLabel == "" && strings.Contains(msg, "::") {
		return l.Translate(msg), false
	}
	if err.FieldLabel != "" && strings.HasPrefix(msg, err.FieldLabel) {
		msg = l.Translate(i18n.FieldLabelKey(err.FieldLabel)) + strings.TrimPrefix(msg, err.FieldLabel)
	}
	return msg, false
}

func Bind(model interface{}) flamego.Handler {
	// Ensure not pointer.
	if reflect.TypeOf(model).Kind() == reflect.Pointer {
		panic("form: pointer can not be accepted as binding model")
	}

	return func(ctx context.Context) error {
		obj := reflect.New(reflect.TypeOf(model))
		r := ctx.Request().Request
		if r.Body != nil {
			defer func() { _ = r.Body.Close() }()
			if err := json.NewDecoder(r.Body).Decode(obj.Interface()); err != nil {
				return ctx.Error(http.StatusBadRequest, "common::invalid_form")
			}
		}

		if msg, ok := Validate(ctx.Locale(), obj.Interface()); !ok {
			return ctx.ErrorMessage(http.StatusBadRequest, msg)
		}

		// Validation passed.
		ctx.Map(obj.Elem().Interface())
		return nil
	}
}

func BindMultipart(model interface{}) flamego.Handler {
	// Ensure not pointer.
	if reflect.TypeOf(model).Kind() == reflect.Pointer {
		panic("form: pointer can not be accepted as binding model")
	}

	return func(ctx context.Context) error {
		obj := reflect.New(reflect.TypeOf(model))

		r := ctx.Request()

		contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		switch contentType {
		case "application/x-www-form-urlencoded", "":
			if err := r.ParseForm(); err != nil {
				return ctx.Error(http.StatusBadRequest, "common::invalid_form")
			}
		case "multipart/form-data":
			if err := r.ParseMultipartForm(10 * 1 << 20); err != nil { // 10 MiB
				return ctx.Error(http.StatusBadRequest, "common::invalid_form")
			}
		default:
			return ctx.Error(http.StatusBadRequest, "common::unsupported_content_type")
		}

		// Bind the form data to the given struct.
		typ := reflect.TypeOf(obj.Interface())
		val := reflect.ValueOf(obj.Interface())
		if typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
			val = val.Elem()
		}
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			fieldName := typ.Field(i).Tag.Get("form")
			if fieldName == "" {
				fieldName = com.ToSnakeCase(field.Name)
			}

			if r.MultipartForm != nil {
				fhType := reflect.TypeOf((*multipart.FileHeader)(nil))

				value, ok := r.MultipartForm.Value[fieldName]
				if ok {
					fieldValue := reflect.ValueOf(value[0])
					switch val.Field(i).Kind() {
					case reflect.Bool:
						val.Field(i).SetBool(fieldValue.String() == "true" || fieldValue.String() == "on" || fieldValue.String() == "1")
						continue
					case reflect.Slice:
						numElems := len(value)
						slice := reflect.MakeSlice(val.Field(i).Type(), numElems, numElems)
						for j := 0; j < numElems; j++ {
							slice.Index(j).Set(reflect.ValueOf(value[j]))
						}
						val.Field(i).Set(slice)
						continue
					default:
						val.Field(i).Set(fieldValue)
					}

				} else {
					value, ok := r.MultipartForm.File[fieldName]
					if ok {
						numElems := len(value)

						if val.Field(i).Kind() == reflect.Slice && numElems > 0 && val.Field(i).Type().Elem() == fhType {
							slice := reflect.MakeSlice(val.Field(i).Type(), numElems, numElems)
							for i := 0; i < numElems; i++ {
								slice.Index(i).Set(reflect.ValueOf(value[i]))
							}
							val.Field(i).Set(slice)
						} else if val.Field(i).Type() == fhType {
							val.Field(i).Set(reflect.ValueOf(value[0]))
						}
					}
				}
			} else {
				val.Field(i).Set(reflect.ValueOf(r.Form.Get(fieldName)))
			}
		}

		if msg, ok := Validate(ctx.Locale(), obj.Interface()); !ok {
			return ctx.ErrorMessage(http.StatusBadRequest, msg)
		}

		// Validation passed.
		ctx.Map(obj.Elem().Interface())
		return nil
	}
}
