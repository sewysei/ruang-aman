package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerHidesInitializationError(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	res := httptest.NewRecorder()
	Handler(res, req)
	if res.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", res.Code)
	}
	if strings.Contains(res.Body.String(), "JWT_SECRET") || !strings.Contains(res.Body.String(), "Silakan coba kembali") {
		t.Fatalf("response exposed initialization details: %s", res.Body.String())
	}
}
