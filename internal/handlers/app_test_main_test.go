package handlers_test

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("JWT_SECRET", "handlers-test-jwt-secret")
	_ = os.Setenv("ACCOUNT_HASH_SALT", "handlers-test-account-salt")
	os.Exit(m.Run())
}
