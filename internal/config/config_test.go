package config

import "testing"

func TestValidateRequiresPrivateSecrets(t *testing.T) {
	for _, tc := range []struct {
		name      string
		cfg       Config
		wantError bool
	}{
		{name: "missing jwt", cfg: Config{AccountHashSalt: "test-salt"}, wantError: true},
		{name: "missing account salt", cfg: Config{JWTSecret: "test-jwt"}, wantError: true},
		{name: "known jwt fallback", cfg: Config{JWTSecret: "ruang-aman-default-secret-key-change-in-production-2026", AccountHashSalt: "test-salt"}, wantError: true},
		{name: "known salt example", cfg: Config{JWTSecret: "test-jwt", AccountHashSalt: "ruang-aman-protected-anonymous-account-salt-2026"}, wantError: true},
		{name: "both configured", cfg: Config{JWTSecret: "test-jwt", AccountHashSalt: "test-salt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cfg.Validate(); (err != nil) != tc.wantError {
				t.Fatalf("Validate() error = %v, wantError = %v", err, tc.wantError)
			}
		})
	}
}
