package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/mail"
	"strings"

	"github.com/redis/go-redis/v9"

	"auth-go/internal/config"
	"auth-go/internal/model"
	"auth-go/internal/repository"
	"auth-go/internal/utils"
)

const (
	devFallbackMarker = "DEV ONLY EMAIL VERIFICATION FALLBACK"
)

func isValidEmail(email string) bool {
	_, err := mail.ParseAddress(email)
	return err == nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func generateRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

func (s *AuthService) RequestEmailVerification(ctx context.Context, email, ip string, cfg *config.Config) *AppError {
	normEmail := normalizeEmail(email)
	if normEmail == "" || !isValidEmail(normEmail) {
		return &AppError{Code: 400, Message: "format email tidak valid", ErrorCode: model.ErrorValidation}
	}

	// 1. Cek cooldown email.
	hasCoolDown, err := s.verificationRepo.HasCooldown(ctx, normEmail)
	if err != nil {
		return &AppError{Code: 500, Message: "gagal memeriksa cooldown", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if hasCoolDown {
		return &AppError{Code: 429, Message: "mohon tunggu sebelum meminta verifikasi ulang", ErrorCode: model.ErrorTooManyRequests}
	}

	// 2. Cek batas global attempt per email.
	globalAttempts, err := s.verificationRepo.CheckGlobalAttempts(ctx, normEmail)
	if err != nil && err != redis.Nil {
		return &AppError{Code: 500, Message: "gagal memeriksa batas percobaan", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if globalAttempts >= int64(cfg.VerificationGlobalAttemptBudget) {
		return &AppError{Code: 429, Message: "batas percobaan verifikasi tercapai, coba lagi nanti", ErrorCode: model.ErrorTooManyRequests}
	}

	// 3. Reservasi counter pengiriman per email (dibatalkan bila pengiriman gagal tanpa fallback).
	requestCount, err := s.verificationRepo.CheckAndReserveRequestCounter(ctx, normEmail)
	if err != nil {
		return &AppError{Code: 500, Message: "gagal memeriksa batas pengiriman", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if requestCount > int64(cfg.VerificationEmailMaxRequests) {
		s.verificationRepo.CancelRequestCounter(ctx, normEmail)
		return &AppError{Code: 429, Message: "batas pengiriman verifikasi per email tercapai", ErrorCode: model.ErrorTooManyRequests}
	}

	// 4. Reservasi counter per IP.
	ipCount, err := s.verificationRepo.CheckAndReserveIPCounter(ctx, ip)
	if err != nil {
		s.verificationRepo.CancelRequestCounter(ctx, normEmail)
		return &AppError{Code: 500, Message: "gagal memeriksa batas IP", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if ipCount > int64(cfg.VerificationIPMaxRequests) {
		s.verificationRepo.CancelRequestCounter(ctx, normEmail)
		return &AppError{Code: 429, Message: "batas verifikasi per IP tercapai", ErrorCode: model.ErrorTooManyRequests}
	}

	// 5. Generate token dan OTP.
	token, err := utils.GenerateVerificationToken()
	if err != nil {
		s.verificationRepo.CancelRequestCounter(ctx, normEmail)
		return &AppError{Code: 500, Message: "gagal menghasilkan token", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	otp, err := utils.GenerateVerificationOTP()
	if err != nil {
		s.verificationRepo.CancelRequestCounter(ctx, normEmail)
		return &AppError{Code: 500, Message: "gagal menghasilkan OTP", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	// 6. Hash keduanya.
	tokenHash := utils.HashVerificationCredential(token, cfg.VerificationHashSecret)
	otpHash := utils.HashVerificationCredential(otp, cfg.VerificationHashSecret)

	// 7. Simpan record verifikasi.
	if err := s.verificationRepo.StoreVerificationRecord(ctx, normEmail, tokenHash, otpHash); err != nil {
		s.verificationRepo.CancelRequestCounter(ctx, normEmail)
		return &AppError{Code: 500, Message: "gagal menyimpan verifikasi", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	// 8. Set cooldown.
	if err := s.verificationRepo.SetCooldown(ctx, normEmail); err != nil {
		s.verificationRepo.CancelRequestCounter(ctx, normEmail)
		return &AppError{Code: 500, Message: "gagal mengatur cooldown", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	// 9/10. Kirim email secara sinkron.
	smtpConfigured := cfg.SMTPHost != ""
	devFallback := cfg.AppEnv == "development" && cfg.VerificationLogFallback && !smtpConfigured

	var deliveryErr error
	if smtpConfigured {
		deliveryErr = s.emailSender.SendVerification(normEmail, token, otp, cfg.FrontendURL, cfg.VerificationDeliveryTimeoutSec)
	} else if devFallback {
		requestID := generateRequestID()
		log.Printf("WARN %s request_id=%s token=%s otp=%s expires_in=%ds", devFallbackMarker, requestID, token, otp, int(cfg.VerificationTTL.Seconds()))
		deliveryErr = nil
	} else {
		deliveryErr = fmt.Errorf("smtp not configured")
	}

	if deliveryErr != nil {
		s.verificationRepo.DeleteVerificationRecord(ctx, normEmail)
		s.verificationRepo.DeleteCooldown(ctx, normEmail)
		s.verificationRepo.CancelRequestCounter(ctx, normEmail)
		_ = s.userRepo.InsertAuthLog(ctx, repository.AuthLog{
			Action:    "EMAIL_VERIFICATION",
			IPAddress: ip,
			Status:    "FAILED",
		})
		return &AppError{Code: 503, Message: "layanan pengiriman email tidak tersedia", ErrorCode: model.ErrorEmailDeliveryUnavailable}
	}

	_ = s.userRepo.InsertAuthLog(ctx, repository.AuthLog{
		Action:    "EMAIL_VERIFICATION",
		IPAddress: ip,
		Status:    "SUCCESS",
	})

	return nil
}
