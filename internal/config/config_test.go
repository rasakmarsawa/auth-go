package config

import (
	"os"
	"testing"
)

func setenv(t *testing.T, kv map[string]string) {
	t.Helper()
	for k, v := range kv {
		if v == "" {
			os.Unsetenv(k)
		} else {
			os.Setenv(k, v)
		}
	}
}

func TestLoadValidConfig(t *testing.T) {
	setenv(t, map[string]string{
		"APP_ENV":                 "development",
		"JWT_ACCESS_SECRET":       "access-secret",
		"JWT_REFRESH_SECRET":      "refresh-secret",
		"VERIFICATION_HASH_SECRET": "verification-secret",
	})
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.VerificationHashSecret != "verification-secret" {
		t.Fatal("VERIFICATION_HASH_SECRET not loaded")
	}
}

func TestLoadMissingVerificationSecret(t *testing.T) {
	setenv(t, map[string]string{
		"APP_ENV":              "development",
		"JWT_ACCESS_SECRET":    "access-secret",
		"JWT_REFRESH_SECRET":   "refresh-secret",
		"VERIFICATION_HASH_SECRET": "",
	})
	if _, err := Load(); err == nil {
		t.Fatal("expected error when VERIFICATION_HASH_SECRET is empty")
	}
}

func TestLoadProductionWithoutSMTP(t *testing.T) {
	setenv(t, map[string]string{
		"APP_ENV":                 "production",
		"JWT_ACCESS_SECRET":       "access-secret",
		"JWT_REFRESH_SECRET":      "refresh-secret",
		"VERIFICATION_HASH_SECRET": "verification-secret",
		"SMTP_HOST":               "",
	})
	if _, err := Load(); err == nil {
		t.Fatal("expected error when production without SMTP_HOST")
	}
}

func TestLoadProductionWithFallback(t *testing.T) {
	setenv(t, map[string]string{
		"APP_ENV":                 "production",
		"JWT_ACCESS_SECRET":       "access-secret",
		"JWT_REFRESH_SECRET":      "refresh-secret",
		"VERIFICATION_HASH_SECRET": "verification-secret",
		"SMTP_HOST":               "smtp.example.com",
		"VERIFICATION_LOG_FALLBACK": "true",
	})
	if _, err := Load(); err == nil {
		t.Fatal("expected error when production with VERIFICATION_LOG_FALLBACK=true")
	}
}
