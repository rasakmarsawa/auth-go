package utils

import (
	"strings"
	"testing"
)

func TestGenerateVerificationToken(t *testing.T) {
	token, err := GenerateVerificationToken()
	if err != nil {
		t.Fatalf("GenerateVerificationToken error: %v", err)
	}
	if token == "" {
		t.Fatal("token should not be empty")
	}
	// 32 bytes base64url = 43 chars, no padding
	if len(token) != 43 {
		t.Fatalf("expected token length 43, got %d", len(token))
	}
	if strings.Contains(token, "=") {
		t.Fatal("token should not contain base64 padding")
	}
	// two calls should differ
	token2, _ := GenerateVerificationToken()
	if token == token2 {
		t.Fatal("two tokens should not be identical")
	}
}

func TestGenerateVerificationOTP(t *testing.T) {
	otp, err := GenerateVerificationOTP()
	if err != nil {
		t.Fatalf("GenerateVerificationOTP error: %v", err)
	}
	if len(otp) != 6 {
		t.Fatalf("expected OTP length 6, got %d", len(otp))
	}
	for _, c := range otp {
		if c < '0' || c > '9' {
			t.Fatalf("OTP contains non-digit: %c", c)
		}
	}
}

func TestHashVerificationCredential(t *testing.T) {
	secret := "test-secret"
	h1 := HashVerificationCredential("value1", secret)
	h2 := HashVerificationCredential("value1", secret)
	h3 := HashVerificationCredential("value2", secret)

	if h1 != h2 {
		t.Fatal("same input should produce same hash")
	}
	if h1 == h3 {
		t.Fatal("different input should produce different hash")
	}
	if len(h1) != 64 {
		t.Fatalf("expected HMAC-SHA256 hex length 64, got %d", len(h1))
	}
}

func TestCompareHash(t *testing.T) {
	secret := "test-secret"
	value := "my-value"
	hash := HashVerificationCredential(value, secret)

	if !CompareHash(value, secret, hash) {
		t.Fatal("CompareHash should return true for matching value")
	}
	if CompareHash("wrong-value", secret, hash) {
		t.Fatal("CompareHash should return false for non-matching value")
	}
	if CompareHash(value, "wrong-secret", hash) {
		t.Fatal("CompareHash should return false for wrong secret")
	}
}
