package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv            string
	AppPort           string
	FrontendURL       string
	CORSAllowedOrigins []string

	DBHost           string
	DBPort           string
	DBRootPassword   string
	DBUser           string
	DBPassword       string
	DBName           string

	RedisHost     string
	RedisPort     string
	RedisPassword string

	JWTAccessSecret  string
	JWTRefreshSecret string
	JWTAccessTTL     time.Duration
	JWTRefreshTTL    time.Duration

	LoginMaxAttempts  int
	LoginWindowMinutes int
	ForgotMaxAttempts int
	ForgotWindowMinutes int

	SMTPHost     string
	SMTPPort     string
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string

	VerificationTTL               time.Duration
	VerificationResendCoolDownSec int
	VerificationMaxAttempts       int
	VerificationGlobalAttemptBudget int
	VerificationEmailMaxRequests  int
	VerificationHashSecret        string
	VerificationIPMaxRequests     int
	VerificationIPWindowMinutes   int
	VerificationDeliveryTimeoutSec int
	VerificationLogFallback       bool
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getenvDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

func getenvBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "yes", "on":
			return true
		case "false", "0", "no", "off":
			return false
		}
	}
	return def
}

func Load() (*Config, error) {
	cfg := &Config{
		AppEnv:            getenv("APP_ENV", "development"),
		AppPort:           getenv("APP_PORT", "8080"),
		FrontendURL:       getenv("FRONTEND_URL", "http://localhost:3000"),
		CORSAllowedOrigins: parseList(getenv("CORS_ALLOWED_ORIGINS", "http://localhost:3000")),

		DBHost:           getenv("DB_HOST", "localhost"),
		DBPort:           getenv("DB_PORT", "3306"),
		DBRootPassword:   getenv("DB_ROOT_PASSWORD", ""),
		DBUser:           getenv("DB_USER", "auth_user"),
		DBPassword:       getenv("DB_PASSWORD", ""),
		DBName:           getenv("DB_NAME", "auth_db"),

		RedisHost:     getenv("REDIS_HOST", "localhost"),
		RedisPort:     getenv("REDIS_PORT", "6379"),
		RedisPassword: getenv("REDIS_PASSWORD", ""),

		JWTAccessSecret:  getenv("JWT_ACCESS_SECRET", ""),
		JWTRefreshSecret: getenv("JWT_REFRESH_SECRET", ""),
		JWTAccessTTL:     getenvDuration("JWT_ACCESS_TTL", 15*time.Minute),
		JWTRefreshTTL:    getenvDuration("JWT_REFRESH_TTL", 60*time.Minute),

		LoginMaxAttempts:  getenvInt("LOGIN_MAX_ATTEMPTS", 5),
		LoginWindowMinutes: getenvInt("LOGIN_WINDOW_MINUTES", 15),
		ForgotMaxAttempts: getenvInt("FORGOT_MAX_ATTEMPTS", 3),
		ForgotWindowMinutes: getenvInt("FORGOT_WINDOW_MINUTES", 60),

		SMTPHost:     getenv("SMTP_HOST", ""),
		SMTPPort:     getenv("SMTP_PORT", ""),
		SMTPUser:     getenv("SMTP_USER", ""),
		SMTPPassword: getenv("SMTP_PASSWORD", ""),
		SMTPFrom:     getenv("SMTP_FROM", ""),

		VerificationTTL:               getenvDuration("VERIFICATION_TTL", 15*time.Minute),
		VerificationResendCoolDownSec: getenvInt("VERIFICATION_RESEND_COOLDOWN_SECONDS", 60),
		VerificationMaxAttempts:       getenvInt("VERIFICATION_MAX_ATTEMPTS", 5),
		VerificationGlobalAttemptBudget: getenvInt("VERIFICATION_GLOBAL_ATTEMPT_BUDGET", 10),
		VerificationEmailMaxRequests:  getenvInt("VERIFICATION_EMAIL_MAX_REQUESTS", 5),
		VerificationHashSecret:        getenv("VERIFICATION_HASH_SECRET", ""),
		VerificationIPMaxRequests:     getenvInt("VERIFICATION_IP_MAX_REQUESTS", 20),
		VerificationIPWindowMinutes:   getenvInt("VERIFICATION_IP_WINDOW_MINUTES", 15),
		VerificationDeliveryTimeoutSec: getenvInt("VERIFICATION_DELIVERY_TIMEOUT_SECONDS", 10),
		VerificationLogFallback:       getenvBool("VERIFICATION_LOG_FALLBACK", false),
	}

	if cfg.JWTAccessSecret == "" || cfg.JWTRefreshSecret == "" {
		return nil, fmt.Errorf("JWT_ACCESS_SECRET and JWT_REFRESH_SECRET must be set")
	}

	if cfg.VerificationHashSecret == "" {
		return nil, fmt.Errorf("VERIFICATION_HASH_SECRET must be set")
	}

	if cfg.AppEnv == "production" && cfg.SMTPHost == "" {
		return nil, fmt.Errorf("SMTP_HOST must be set in production")
	}

	if cfg.AppEnv == "production" && cfg.VerificationLogFallback {
		return nil, fmt.Errorf("VERIFICATION_LOG_FALLBACK must not be true in production")
	}

	return cfg, nil
}

func parseList(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
