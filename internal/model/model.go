package model

type Response struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

type ErrorResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	ErrorCode string `json:"error_code"`
}

const (
	ErrorValidation                   = "VALIDATION_ERROR"
	ErrorResetTokenInvalid            = "AUTH_RESET_TOKEN_INVALID"
	ErrorOldPasswordMismatch          = "AUTH_OLD_PASSWORD_MISMATCH"
	ErrorInvalidCredentials           = "AUTH_INVALID_CREDENTIALS"
	ErrorTokenMissing                 = "AUTH_TOKEN_MISSING"
	ErrorTokenExpired                 = "AUTH_TOKEN_EXPIRED"
	ErrorTokenRevoked                 = "AUTH_TOKEN_REVOKED"
	ErrorTokenInvalid                 = "AUTH_TOKEN_INVALID"
	ErrorEmailAlreadyExists           = "AUTH_EMAIL_ALREADY_EXISTS"
	ErrorTooManyRequests              = "AUTH_TOO_MANY_REQUESTS"
	ErrorInternalServerError          = "INTERNAL_SERVER_ERROR"
	ErrorEmailDeliveryUnavailable     = "AUTH_EMAIL_DELIVERY_UNAVAILABLE"
	ErrorAuthVerificationRequired     = "AUTH_VERIFICATION_REQUIRED"
	ErrorAuthVerificationInvalid      = "AUTH_VERIFICATION_INVALID"
	ErrorAuthVerificationExpired      = "AUTH_VERIFICATION_EXPIRED"
)

// Register request/response
type RegisterRequest struct {
	FullName         string `json:"full_name"`
	Email            string `json:"email"`
	Password         string `json:"password"`
	VerificationToken string `json:"verification_token"`
	OTP              string `json:"otp"`
}

type RegisterResponse struct {
	ID       string `json:"id"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
}

// Login request/response
type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

type LoginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

// Refresh request
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// Logout request
type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// Forgot password request
type ForgotPasswordRequest struct {
	Email string `json:"email" validate:"required,email"`
}

// Reset password request
type ResetPasswordRequest struct {
	ResetToken   string `json:"reset_token" validate:"required"`
	NewPassword  string `json:"new_password" validate:"required,min=8"`
}

// Email verification request
type EmailVerificationRequest struct {
	Email string `json:"email"`
}

// Change password request
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8"`
}

// Me response
type MeResponse struct {
	ID       string `json:"id"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
}

// User domain entity
type User struct {
	ID        string
	FullName  string
	Email     string
	PasswordHash string
	IsActive  bool
	CreatedAt string
	UpdatedAt string
}
