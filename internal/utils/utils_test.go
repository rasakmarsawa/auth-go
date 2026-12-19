package utils

import (
	"testing"
)

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("PasswordKuat123!")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	if hash == "PasswordKuat123!" {
		t.Fatal("hash should not equal plaintext")
	}
	if !CheckPassword("PasswordKuat123!", hash) {
		t.Fatal("CheckPassword should return true for correct password")
	}
	if CheckPassword("WrongPassword123!", hash) {
		t.Fatal("CheckPassword should return false for wrong password")
	}
}
