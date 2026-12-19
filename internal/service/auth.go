package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"

	"github.com/go-sql-driver/mysql"

	"auth-go/internal/model"
	"auth-go/internal/repository"
	"auth-go/internal/utils"
)

var (
	ErrEmailAlreadyExists = errors.New("email already exists")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrTokenMissing       = errors.New("token missing")
	ErrTokenExpired       = errors.New("token expired")
	ErrTokenRevoked       = errors.New("token revoked")
	ErrTokenInvalid       = errors.New("token invalid")
	ErrTooManyRequests    = errors.New("too many requests")
	ErrResetTokenInvalid  = errors.New("reset token invalid")
	ErrOldPasswordMismatch = errors.New("old password mismatch")
	ErrInternal           = errors.New("internal server error")
)

type AppError struct {
	Code    int
	Message string
	ErrorCode string
	Err     error
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.Err
}

type AuthService struct {
	userRepo        *repository.UserRepository
	tokenStore      *repository.RedisTokenStore
	verificationRepo *repository.VerificationRepository
	jwtManager      *utils.JWTManager
	emailSender     *EmailSender
	frontendURL     string
}

func NewAuthService(userRepo *repository.UserRepository, tokenStore *repository.RedisTokenStore, verificationRepo *repository.VerificationRepository, jwtManager *utils.JWTManager, emailSender *EmailSender, frontendURL string) *AuthService {
	return &AuthService{
		userRepo:          userRepo,
		tokenStore:        tokenStore,
		verificationRepo:  verificationRepo,
		jwtManager:        jwtManager,
		emailSender:       emailSender,
		frontendURL:       frontendURL,
	}
}

func (s *AuthService) Register(ctx context.Context, fullName, email, password string) (*model.RegisterResponse, *AppError) {
	existing, err := s.userRepo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal memeriksa email", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if existing != nil {
		return nil, &AppError{Code: http.StatusConflict, Message: "email sudah terdaftar", ErrorCode: model.ErrorEmailAlreadyExists}
	}

	hash, err := utils.HashPassword(password)
	if err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal mengenkripsi password", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	tx, err := s.userRepo.DB().BeginTx(ctx, nil)
	if err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal memulai transaksi", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	defer tx.Rollback()

	user, err := s.userRepo.CreateUserInTx(ctx, tx, fullName, email, hash)
	if err != nil {
		if isDuplicateEntry(err) {
			return nil, &AppError{Code: http.StatusConflict, Message: "email sudah terdaftar", ErrorCode: model.ErrorEmailAlreadyExists}
		}
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal membuat akun", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.userRepo.InsertAuthLogInTx(ctx, tx, repository.AuthLog{
		UserID: &user.ID,
		Action: "REGISTER",
		Status: "SUCCESS",
	}); err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal mencatat log", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := tx.Commit(); err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal menyimpan transaksi", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	return &model.RegisterResponse{
		ID:       user.ID,
		FullName: user.FullName,
		Email:    user.Email,
	}, nil
}

func isDuplicateEntry(err error) bool {
	if err == nil {
		return false
	}
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		return mysqlErr.Number == 1062
	}
	return false
}

type LoginResult struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64
	User         *model.User
}

func (s *AuthService) Login(ctx context.Context, email, password, ip string, maxAttempts int) (*LoginResult, *AppError) {
	count, err := s.tokenStore.IncrementLoginRate(ctx, ip, email)
	if err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal memeriksa rate limit", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if count > int64(maxAttempts) {
		return nil, &AppError{Code: http.StatusTooManyRequests, Message: "terlalu banyak percobaan login, coba lagi nanti", ErrorCode: model.ErrorTooManyRequests}
	}

	user, err := s.userRepo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal memeriksa akun", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if user == nil || !utils.CheckPassword(password, user.PasswordHash) {
		if err := s.userRepo.InsertAuthLog(ctx, repository.AuthLog{
			Action:    "LOGIN",
			IPAddress: ip,
			Status:    "FAILED",
		}); err != nil {
			return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal mencatat log", ErrorCode: model.ErrorInternalServerError, Err: err}
		}
		return nil, &AppError{Code: http.StatusUnauthorized, Message: "email atau password salah", ErrorCode: model.ErrorInvalidCredentials}
	}

	pair, err := s.jwtManager.GenerateTokenPair(user.ID)
	if err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal menghasilkan token", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.tokenStore.StoreAccessToken(ctx, user.ID, pair.AccessJTI); err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal menyimpan access token", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if err := s.tokenStore.StoreRefreshToken(ctx, user.ID, pair.RefreshJTI); err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal menyimpan refresh token", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.userRepo.InsertAuthLog(ctx, repository.AuthLog{
		UserID:    &user.ID,
		Action:    "LOGIN",
		IPAddress: ip,
		Status:    "SUCCESS",
	}); err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal mencatat log", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	return &LoginResult{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
		ExpiresIn:    int64(s.jwtManager.AccessTTL().Seconds()),
		User:         user,
	}, nil
}

type RefreshResult struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64
}

func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (*RefreshResult, *AppError) {
	claims, err := s.jwtManager.ValidateToken(refreshToken, "refresh")
	if err != nil {
		if errors.Is(err, utils.ErrTokenExpired) {
			return nil, &AppError{Code: http.StatusUnauthorized, Message: "refresh token kedaluwarsa", ErrorCode: model.ErrorTokenExpired}
		}
		return nil, &AppError{Code: http.StatusUnauthorized, Message: "refresh token tidak valid", ErrorCode: model.ErrorTokenInvalid}
	}

	ok, err := s.tokenStore.HasRefreshToken(ctx, claims.UserID, claims.JTI)
	if err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal memeriksa token", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if !ok {
		return nil, &AppError{Code: http.StatusUnauthorized, Message: "token telah dicabut", ErrorCode: model.ErrorTokenRevoked}
	}

	newPair, err := s.jwtManager.GenerateTokenPair(claims.UserID)
	if err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal menghasilkan token baru", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.tokenStore.DeleteRefreshToken(ctx, claims.UserID, claims.JTI); err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal mencabut token lama", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if err := s.tokenStore.StoreAccessToken(ctx, claims.UserID, newPair.AccessJTI); err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal menyimpan access token baru", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if err := s.tokenStore.StoreRefreshToken(ctx, claims.UserID, newPair.RefreshJTI); err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal menyimpan refresh token baru", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.userRepo.InsertAuthLog(ctx, repository.AuthLog{
		UserID: &claims.UserID,
		Action: "REFRESH_TOKEN",
		Status: "SUCCESS",
	}); err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal mencatat log", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	return &RefreshResult{
		AccessToken:  newPair.AccessToken,
		RefreshToken: newPair.RefreshToken,
		ExpiresIn:    int64(s.jwtManager.AccessTTL().Seconds()),
	}, nil
}

type LogoutResult struct{}

func (s *AuthService) Logout(ctx context.Context, accessToken string, refreshToken string) *AppError {
	claims, err := s.jwtManager.ValidateToken(accessToken, "access")
	if err != nil {
		if errors.Is(err, utils.ErrTokenExpired) {
			return &AppError{Code: http.StatusUnauthorized, Message: "access token kedaluwarsa", ErrorCode: model.ErrorTokenExpired}
		}
		return &AppError{Code: http.StatusUnauthorized, Message: "access token tidak valid", ErrorCode: model.ErrorTokenInvalid}
	}

	if err := s.tokenStore.DeleteAccessToken(ctx, claims.UserID, claims.JTI); err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mencabut access token", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	// Revoke refresh token if provided
	if refreshToken != "" {
		rClaims, rErr := s.jwtManager.ValidateToken(refreshToken, "refresh")
		if rErr == nil {
			s.tokenStore.DeleteRefreshToken(ctx, rClaims.UserID, rClaims.JTI)
		}
	}

	if err := s.userRepo.InsertAuthLog(ctx, repository.AuthLog{
		UserID: &claims.UserID,
		Action: "LOGOUT",
		Status: "SUCCESS",
	}); err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mencatat log", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	return nil
}

func (s *AuthService) Me(ctx context.Context, accessToken string) (*model.MeResponse, *AppError) {
	claims, err := s.jwtManager.ValidateToken(accessToken, "access")
	if err != nil {
		if errors.Is(err, utils.ErrTokenExpired) {
			return nil, &AppError{Code: http.StatusUnauthorized, Message: "access token kedaluwarsa", ErrorCode: model.ErrorTokenExpired}
		}
		return nil, &AppError{Code: http.StatusUnauthorized, Message: "access token tidak valid", ErrorCode: model.ErrorTokenInvalid}
	}

	ok, err := s.tokenStore.HasAccessToken(ctx, claims.UserID, claims.JTI)
	if err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal memeriksa token", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if !ok {
		return nil, &AppError{Code: http.StatusUnauthorized, Message: "token telah dicabut", ErrorCode: model.ErrorTokenRevoked}
	}

	user, err := s.userRepo.GetUserByID(ctx, claims.UserID)
	if err != nil {
		return nil, &AppError{Code: http.StatusInternalServerError, Message: "gagal mengambil data pengguna", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if user == nil {
		return nil, &AppError{Code: http.StatusUnauthorized, Message: "pengguna tidak ditemukan", ErrorCode: model.ErrorTokenInvalid}
	}

	return &model.MeResponse{
		ID:       user.ID,
		FullName: user.FullName,
		Email:    user.Email,
	}, nil
}

func (s *AuthService) ForgotPassword(ctx context.Context, email, ip string, maxAttempts int) *AppError {
	count, err := s.tokenStore.IncrementForgotRate(ctx, ip)
	if err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal memeriksa rate limit", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if count > int64(maxAttempts) {
		return &AppError{Code: http.StatusTooManyRequests, Message: "terlalu banyak permintaan reset password, coba lagi nanti", ErrorCode: model.ErrorTooManyRequests}
	}

	user, err := s.userRepo.GetUserByEmail(ctx, email)
	if err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal memeriksa akun", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if user != nil {
		resetToken := generateResetToken()
		if err := s.tokenStore.StoreResetToken(ctx, resetToken, user.ID); err != nil {
			return &AppError{Code: http.StatusInternalServerError, Message: "gagal menyimpan token reset", ErrorCode: model.ErrorInternalServerError, Err: err}
		}
		s.emailSender.SendResetPasswordAsync(user.Email, resetToken, s.frontendURL)
	}

	if err := s.userRepo.InsertAuthLog(ctx, repository.AuthLog{
		UserID:    func() *string { if user != nil { return &user.ID }; return nil }(),
		Action:    "FORGOT_PASSWORD",
		IPAddress: ip,
		Status:    "SUCCESS",
	}); err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mencatat log", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	return nil
}

func (s *AuthService) ResetPassword(ctx context.Context, resetToken, newPassword string) *AppError {
	userID, err := s.tokenStore.GetResetTokenUserID(ctx, resetToken)
	if err != nil {
		return &AppError{Code: http.StatusBadRequest, Message: "token reset password salah, kedaluwarsa, atau sudah dipakai", ErrorCode: model.ErrorResetTokenInvalid}
	}
	if userID == "" {
		return &AppError{Code: http.StatusBadRequest, Message: "token reset password salah, kedaluwarsa, atau sudah dipakai", ErrorCode: model.ErrorResetTokenInvalid}
	}

	hash, err := utils.HashPassword(newPassword)
	if err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mengenkripsi password", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.userRepo.UpdatePassword(ctx, userID, hash); err != nil {
		if err == sql.ErrNoRows {
			return &AppError{Code: http.StatusBadRequest, Message: "token reset password salah, kedaluwarsa, atau sudah dipakai", ErrorCode: model.ErrorResetTokenInvalid}
		}
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mengubah password", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.tokenStore.DeleteResetToken(ctx, resetToken); err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal menghapus token reset", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.tokenStore.RevokeAllUserTokens(ctx, userID); err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mencabut semua sesi aktif", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.userRepo.InsertAuthLog(ctx, repository.AuthLog{
		UserID: &userID,
		Action: "RESET_PASSWORD",
		Status: "SUCCESS",
	}); err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mencatat log", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	return nil
}

func (s *AuthService) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) *AppError {
	user, err := s.userRepo.GetUserByID(ctx, userID)
	if err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mengambil data pengguna", ErrorCode: model.ErrorInternalServerError, Err: err}
	}
	if user == nil {
		return &AppError{Code: http.StatusUnauthorized, Message: "pengguna tidak ditemukan", ErrorCode: model.ErrorTokenInvalid}
	}

	if !utils.CheckPassword(oldPassword, user.PasswordHash) {
		return &AppError{Code: http.StatusBadRequest, Message: "password lama tidak sesuai", ErrorCode: model.ErrorOldPasswordMismatch}
	}

	hash, err := utils.HashPassword(newPassword)
	if err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mengenkripsi password", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.userRepo.UpdatePassword(ctx, userID, hash); err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mengubah password", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.tokenStore.RevokeAllUserTokens(ctx, userID); err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mencabut semua sesi aktif", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	if err := s.userRepo.InsertAuthLog(ctx, repository.AuthLog{
		UserID: &userID,
		Action: "CHANGE_PASSWORD",
		Status: "SUCCESS",
	}); err != nil {
		return &AppError{Code: http.StatusInternalServerError, Message: "gagal mencatat log", ErrorCode: model.ErrorInternalServerError, Err: err}
	}

	return nil
}

func generateResetToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
