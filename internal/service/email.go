package service

import (
	"fmt"
	"net/smtp"

	"auth-go/internal/config"
)

type EmailSender struct {
	host     string
	port     string
	user     string
	password string
	from     string
}

func NewEmailSender(cfg *config.Config) *EmailSender {
	return &EmailSender{
		host:     cfg.SMTPHost,
		port:     cfg.SMTPPort,
		user:     cfg.SMTPUser,
		password: cfg.SMTPPassword,
		from:     cfg.SMTPFrom,
	}
}

func (e *EmailSender) SendResetPassword(to, resetToken, frontendURL string) error {
	link := fmt.Sprintf("%s/reset-password?token=%s", frontendURL, resetToken)
	subject := "Reset Password - Auth Service"
	body := fmt.Sprintf(
		"Halo,\n\nKamu menerima permintaan reset kata sandi. Klik tautan berikut untuk mengubah kata sandimu:\n%s\n\nTautan ini berlaku selama 15 menit.\n\nJika kamu tidak meminta hal ini, abaikan email ini.\n",
		link,
	)
	msg := "From: " + e.from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" + body

	auth := smtp.PlainAuth("", e.user, e.password, e.host)
	addr := e.host + ":" + e.port
	return smtp.SendMail(addr, auth, e.from, []string{to}, []byte(msg))
}

func (e *EmailSender) SendResetPasswordAsync(to, resetToken, frontendURL string) {
	go func() {
		if err := e.SendResetPassword(to, resetToken, frontendURL); err != nil {
			// In production, log this error to a monitoring system.
			_ = err
		}
	}()
}
