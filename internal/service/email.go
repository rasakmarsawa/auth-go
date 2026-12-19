package service

import (
	"fmt"
	"net/smtp"
	"time"
)

type EmailSender struct {
	host     string
	port     string
	user     string
	password string
	from     string
}

func NewEmailSender(host, port, user, password, from string) *EmailSender {
	return &EmailSender{
		host:     host,
		port:     port,
		user:     user,
		password: password,
		from:     from,
	}
}

// SendResetPassword sends a password reset email synchronously.
func (e *EmailSender) SendResetPassword(to, resetToken, frontendURL string) error {
	link := fmt.Sprintf("%s/reset-password?token=%s", frontendURL, resetToken)
	subject := "Reset Password - Auth Service"
	body := fmt.Sprintf(
		"Halo,\n\nKamu menerima permintaan reset kata sandi. Klik tautan berikut untuk mengubah kata sandimu:\n%s\n\nTautan ini berlaku selama 15 menit.\n\nJika kamu tidak meminta hal ini, abaikan email ini.\n",
		link,
	)
	return e.send(to, subject, body)
}

// SendResetPasswordAsync sends a password reset email asynchronously via goroutine (FSD1 pattern).
func (e *EmailSender) SendResetPasswordAsync(to, resetToken, frontendURL string) {
	go func() {
		if err := e.SendResetPassword(to, resetToken, frontendURL); err != nil {
			_ = err
		}
	}()
}

// SendVerification sends an email verification email synchronously containing both the magic link and OTP.
func (e *EmailSender) SendVerification(to, token, otp, frontendURL string, timeoutSec int) error {
	link := fmt.Sprintf("%s/verify-email?token=%s", frontendURL, token)
	subject := "Verifikasi Email - Auth Service"
	body := fmt.Sprintf(
		"Halo,\n\nKamu menerima permintaan verifikasi email untuk pendaftaran akun.\n\n"+
			"Tautan verifikasi (magic link):\n%s\n\n"+
			"Kode OTP verifikasi (6 digit):\n%s\n\n"+
			"Kode OTP dan tautan verifikasi berlaku selama 15 menit.\n\n"+
			"Jangan membagikan tautan atau kode ini kepada siapapun.\n"+
			"Jika kamu tidak meminta verifikasi ini, abaikan email ini.\n",
		link, otp,
	)
	return e.sendWithTimeout(to, subject, body, timeoutSec)
}

func (e *EmailSender) send(to, subject, body string) error {
	msg := "From: " + e.from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" + body

	auth := smtp.PlainAuth("", e.user, e.password, e.host)
	addr := e.host + ":" + e.port
	return smtp.SendMail(addr, auth, e.from, []string{to}, []byte(msg))
}

func (e *EmailSender) sendWithTimeout(to, subject, body string, timeoutSec int) error {
	msg := "From: " + e.from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" + body

	auth := smtp.PlainAuth("", e.user, e.password, e.host)
	addr := e.host + ":" + e.port

	type result struct {
		err error
	}
	done := make(chan result, 1)
	go func() {
		done <- result{err: smtp.SendMail(addr, auth, e.from, []string{to}, []byte(msg))}
	}()

	select {
	case res := <-done:
		return res.err
	case <-time.After(time.Duration(timeoutSec) * time.Second):
		return fmt.Errorf("email delivery timeout after %d seconds", timeoutSec)
	}
}
