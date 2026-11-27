package middleware

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ruangaman/internal/security"
)

func TestRequireRoleDistinguishesUnavailableAccountLookup(t *testing.T) {
	previous := userActiveChecker
	t.Cleanup(func() { userActiveChecker = previous })

	const secret = "middleware-test-secret"
	token, err := security.GenerateJWT("usr_test", "test", "Test", "admin", secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	secured := OptionalAuthMiddleware(secret, RequireRole("admin")(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, tc := range []struct {
		name   string
		active bool
		err    error
		status int
	}{
		{"database unavailable", false, errors.New("database unavailable"), http.StatusServiceUnavailable},
		{"user missing", false, sql.ErrNoRows, http.StatusForbidden},
		{"user inactive", false, nil, http.StatusForbidden},
		{"user active", true, nil, http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			SetUserActiveChecker(func(string) (bool, error) { return tc.active, tc.err })
			request := httptest.NewRequest(http.MethodGet, "/api/admin/university", nil)
			request.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			secured.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("expected %d, got %d: %s", tc.status, response.Code, response.Body.String())
			}
			if tc.status == http.StatusServiceUnavailable && (strings.Contains(response.Body.String(), tc.err.Error()) || !strings.Contains(response.Body.String(), "Silakan coba kembali")) {
				t.Fatalf("service error should be safe and retryable: %s", response.Body.String())
			}
		})
	}
}
