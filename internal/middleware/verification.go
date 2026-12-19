package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"auth-go/internal/config"
	"auth-go/internal/model"
	"auth-go/internal/repository"
	"auth-go/internal/utils"
)

const maxRegisterBodySize = 1 << 20 // 1 MB

type registerVerificationInput struct {
	Email             string `json:"email"`
	VerificationToken string `json:"verification_token"`
	OTP               string `json:"otp"`
}

type EmailVerificationMiddleware struct {
	verificationRepo *repository.VerificationRepository
	hashSecret       string
	maxRecordAttempt int
	maxGlobalAttempt int
}

func NewEmailVerificationMiddleware(verificationRepo *repository.VerificationRepository, cfg *config.Config) *EmailVerificationMiddleware {
	return &EmailVerificationMiddleware{
		verificationRepo: verificationRepo,
		hashSecret:       cfg.VerificationHashSecret,
		maxRecordAttempt: cfg.VerificationMaxAttempts,
		maxGlobalAttempt: cfg.VerificationGlobalAttemptBudget,
	}
}

func (m *EmailVerificationMiddleware) RequireVerification(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 1. Baca body dengan batas ukuran.
		r.Body = http.MaxBytesReader(w, r.Body, maxRegisterBodySize)
		rawBody, err := io.ReadAll(r.Body)
		if err != nil {
			utils.RespondError(w, http.StatusBadRequest, "payload tidak valid", model.ErrorValidation)
			return
		}

		// 2. Parse JSON ke struktur minimal.
		var input registerVerificationInput
		if err := json.Unmarshal(rawBody, &input); err != nil {
			utils.RespondError(w, http.StatusBadRequest, "payload tidak valid", model.ErrorValidation)
			return
		}

		// 3. Normalisasi email.
		input.Email = strings.ToLower(strings.TrimSpace(input.Email))

		// 4. Tentukan kredensial.
		token := strings.TrimSpace(input.VerificationToken)
		otp := strings.TrimSpace(input.OTP)
		tokenEmpty := token == ""
		otpEmpty := otp == ""

		if tokenEmpty && otpEmpty {
			utils.RespondError(w, http.StatusBadRequest, "verification_token atau otp wajib diisi", model.ErrorAuthVerificationRequired)
			return
		}
		if !tokenEmpty && !otpEmpty {
			utils.RespondError(w, http.StatusBadRequest, "hanya salah satu kredensial yang boleh diisi", model.ErrorAuthVerificationInvalid)
			return
		}

		// 5. Validasi format.
		if !tokenEmpty && !isValidVerificationToken(token) {
			utils.RespondError(w, http.StatusBadRequest, "format verification_token tidak valid", model.ErrorAuthVerificationInvalid)
			return
		}
		if !otpEmpty && !isValidVerificationOTP(otp) {
			utils.RespondError(w, http.StatusBadRequest, "format otp tidak valid", model.ErrorAuthVerificationInvalid)
			return
		}

		// 6. Hitung HMAC-SHA256 hash untuk kredensial yang dipakai.
		var tokenHash, otpHash string
		if !tokenEmpty {
			tokenHash = utils.HashVerificationCredential(token, m.hashSecret)
		}
		if !otpEmpty {
			otpHash = utils.HashVerificationCredential(otp, m.hashSecret)
		}

		// 7. Panggil verifier Redis yang melakukan pengecekan dan pemusnahan atomik.
		result, err := m.verificationRepo.ConsumeVerification(r.Context(), input.Email, tokenHash, otpHash, m.maxRecordAttempt, m.maxGlobalAttempt)
		if err != nil {
			utils.RespondError(w, http.StatusInternalServerError, "gagal memverifikasi kredensial", model.ErrorInternalServerError)
			return
		}

		// 8. Terapkan hasil.
		switch result {
		case "OK":
			// Kredensial valid dan dikonsumsi; restore body agar handler dapat membaca ulang.
			r.Body = io.NopCloser(bytes.NewReader(rawBody))
			next.ServeHTTP(w, r.WithContext(r.Context()))
			return
		case "EXPIRED":
			utils.RespondError(w, http.StatusBadRequest, "kredensial verifikasi tidak valid atau kedaluwarsa", model.ErrorAuthVerificationExpired)
			return
		case "EXHAUSTED":
			utils.RespondError(w, http.StatusBadRequest, "batas percobaan verifikasi tercapai", model.ErrorAuthVerificationExpired)
			return
		default: // "INVALID"
			utils.RespondError(w, http.StatusBadRequest, "kredensial verifikasi tidak valid", model.ErrorAuthVerificationInvalid)
			return
		}
	})
}

func isValidVerificationToken(token string) bool {
	return len(token) > 0
}

func isValidVerificationOTP(otp string) bool {
	if len(otp) != 6 {
		return false
	}
	for _, c := range otp {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
