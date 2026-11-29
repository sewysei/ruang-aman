package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPurgeRejectsUnconfiguredCronSecret(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("CRON_SECRET", "")
	instance, err := New()
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/internal/cron/purge-vault", nil)
	req.Header.Set("Authorization", "Bearer ruangaman_cron_secret_2026")
	res := httptest.NewRecorder()
	instance.Handler.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("unconfigured cron secret should reject source-known fallback, got %d", res.Code)
	}
	t.Setenv("CRON_SECRET", "test-cron-secret")
	req = httptest.NewRequest(http.MethodGet, "/api/internal/cron/purge-vault", nil)
	req.Header.Set("Authorization", "Bearer test-cron-secret")
	res = httptest.NewRecorder()
	instance.Handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("configured cron secret should allow scheduled GET, got %d: %s", res.Code, res.Body.String())
	}
}
