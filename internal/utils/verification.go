package utils

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
)

const (
	verificationTokenBytes = 32
	verificationOTPDigits  = 6
)

// GenerateVerificationToken creates a 32-byte random token encoded as base64url (no padding).
func GenerateVerificationToken() (string, error) {
	b := make([]byte, verificationTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// GenerateVerificationOTP creates a 6-digit numeric OTP string (leading zeros allowed).
func GenerateVerificationOTP() (string, error) {
	max := big.NewInt(1)
	for i := 0; i < verificationOTPDigits; i++ {
		max.Mul(max, big.NewInt(10))
	}
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	otp := fmt.Sprintf("%06d", n.Int64())
	return otp, nil
}

// HashVerificationCredential computes HMAC-SHA256 of the value using the secret, returned as hex.
func HashVerificationCredential(value, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

// CompareHash compares a provided value against an expected HMAC hex hash in constant time.
func CompareHash(value, secret, expectedHash string) bool {
	actual := HashVerificationCredential(value, secret)
	return hmac.Equal([]byte(actual), []byte(expectedHash))
}
