package utils

import (
	"testing"
	"time"

	"auth-go/internal/config"
)

func TestJWTGenerateAndValidateAccess(t *testing.T) {
	cfg := &config.Config{
		JWTAccessSecret:  "test-access-secret",
		JWTRefreshSecret: "test-refresh-secret",
		JWTAccessTTL:     15 * time.Minute,
		JWTRefreshTTL:    time.Hour,
	}
	m := NewJWTManager(cfg)

	pair, err := m.GenerateTokenPair("user-123")
	if err != nil {
		t.Fatalf("GenerateTokenPair error: %v", err)
	}
	if pair.AccessToken == "" || pair.RefreshToken == "" {
		t.Fatal("tokens should not be empty")
	}
	if pair.AccessJTI == "" || pair.RefreshJTI == "" {
		t.Fatal("jti should not be empty")
	}

	claims, err := m.ValidateToken(pair.AccessToken, "access")
	if err != nil {
		t.Fatalf("ValidateToken access error: %v", err)
	}
	if claims.UserID != "user-123" || claims.JTI != pair.AccessJTI || claims.Type != "access" {
		t.Fatal("access claims mismatch")
	}

	// Wrong type should fail
	if _, err := m.ValidateToken(pair.AccessToken, "refresh"); err == nil {
		t.Fatal("validating access token as refresh should fail")
	}
}
