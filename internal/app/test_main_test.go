package app

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("JWT_SECRET", "app-test-jwt-secret")
	_ = os.Setenv("ACCOUNT_HASH_SALT", "app-test-account-salt")
	os.Exit(m.Run())
}
