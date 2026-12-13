// Copyright 2022 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package mail

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"os"
	"time"

	"github.com/cockroachdb/errors"
	"gopkg.in/gomail.v2"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/i18n"
	"github.com/wuhan005/NekoBox/templates"
)

func SendNewQuestionMail(email, lang, domain string, questionID uint, questionContent string) error {
	l := i18n.LocaleOf(lang)
	params := map[string]string{
		"lang":     l.Lang(),
		"heading":  l.Translate("mail::new_question_heading"),
		"action":   l.Translate("mail::new_question_action"),
		"footer":   l.Translate("mail::new_question_footer"),
		"link":     fmt.Sprintf("%s/@%s/%d", conf.App.ExternalURL, domain, questionID),
		"question": questionContent,
	}
	return sendTemplateMail(email, l.Translate("mail::new_question_subject"), templates.FS, "mail/new-question.html", params)
}

func SendNewAnswerMail(email, lang, domain string, questionID uint, isPrivate bool, token, question, answer string) error {
	l := i18n.LocaleOf(lang)
	link := fmt.Sprintf("%s/@%s/%d", conf.App.ExternalURL, domain, questionID)
	// Append token to the link so the questioner can access private questions.
	if isPrivate && token != "" {
		link = fmt.Sprintf("%s?t=%s", link, token)
	}
	params := map[string]string{
		"lang":     l.Lang(),
		"heading":  l.Translate("mail::new_answer_heading"),
		"action":   l.Translate("mail::new_answer_action"),
		"footer":   l.Translate("mail::new_answer_footer"),
		"link":     link,
		"question": question,
		"answer":   answer,
	}
	return sendTemplateMail(email, l.Translate("mail::new_answer_subject"), templates.FS, "mail/new-answer.html", params)
}

func SendPasswordRecoveryMail(email, lang, code string) error {
	l := i18n.LocaleOf(lang)
	params := map[string]string{
		"lang":    l.Lang(),
		"heading": l.Translate("mail::password_recovery_heading"),
		"action":  l.Translate("mail::password_recovery_action"),
		"footer":  l.Translate("mail::password_recovery_footer"),
		"link":    fmt.Sprintf("%s/recover-password?code=%s", conf.App.ExternalURL, code),
		"email":   email,
	}
	return sendTemplateMail(email, l.Translate("mail::password_recovery_subject"), templates.FS, "mail/password-recovery.html", params)
}

func sendTemplateMail(email, title string, templateFS embed.FS, templatePath string, params map[string]string) error {
	var content bytes.Buffer
	t, err := template.ParseFS(templateFS, templatePath)
	if err != nil {
		return errors.Wrap(err, "parse template file")
	}

	// General params.
	params["year"] = time.Now().Format("2006")

	if err := t.Execute(&content, params); err != nil {
		return errors.Wrap(err, "execute template")
	}

	return sendMail(email, title, content.String())
}

func sendMail(to, title, content string) error {
	if shouldUseSequenzy(conf.Mail.SMTP) {
		from := os.Getenv("SEQUENZY_FROM")
		if from == "" {
			from = fmt.Sprintf("NekoBox <%s>", conf.Mail.Account)
		}
		_, err := sendViaSequenzy(
			os.Getenv("SEQUENZY_API_KEY"),
			os.Getenv("SEQUENZY_API_URL"),
			from,
			to,
			title,
			content,
			nil,
		)
		return err
	}

	m := gomail.NewMessage()
	m.SetHeader("From", fmt.Sprintf("NekoBox <%s>", conf.Mail.Account))
	m.SetHeader("To", to)
	m.SetHeader("Subject", title)
	m.SetBody("text/html", content)

	d := gomail.NewDialer(
		conf.Mail.SMTP,
		conf.Mail.Port,
		conf.Mail.Account,
		conf.Mail.Password,
	)
	return d.DialAndSend(m)
}
