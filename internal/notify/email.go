// Package notify sends alerts by email (Gmail SMTP) and as GitHub issues.
package notify

import (
	"fmt"
	"mime"
	"net/smtp"
	"strings"
	"time"
)

// Email sends plain-text mail through Gmail's SMTP server using an app password.
type Email struct {
	User        string   // Gmail address, also the sender
	AppPassword string   // 16-char Google app password
	To          []string // defaults to User
}

func (e Email) Send(subject, body string) error {
	to := e.To
	if len(to) == 0 {
		to = []string{e.User}
	}
	headers := []string{
		"From: Uptime Monitor <" + e.User + ">",
		"To: " + strings.Join(to, ", "),
		"Subject: " + mime.QEncoding.Encode("utf-8", subject),
		"Date: " + time.Now().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
	}
	msg := strings.Join(headers, "\r\n") + "\r\n\r\n" + strings.ReplaceAll(body, "\n", "\r\n")
	auth := smtp.PlainAuth("", e.User, e.AppPassword, "smtp.gmail.com")
	if err := smtp.SendMail("smtp.gmail.com:587", auth, e.User, to, []byte(msg)); err != nil {
		return fmt.Errorf("send email: %w", err)
	}
	return nil
}
