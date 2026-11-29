package app

import "testing"

func TestNewRejectsMissingSecrets(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	if _, err := New(); err == nil {
		t.Fatal("startup should reject a missing JWT_SECRET")
	}
	t.Setenv("JWT_SECRET", "test-jwt")
	t.Setenv("ACCOUNT_HASH_SALT", "")
	if _, err := New(); err == nil {
		t.Fatal("startup should reject a missing ACCOUNT_HASH_SALT")
	}
}
