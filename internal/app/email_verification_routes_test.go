package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEmailVerificationRoutesAndPendingLogin(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("SMTP_HOST", "")
	instance, err := New()
	if err != nil {
		t.Fatal(err)
	}
	universities, err := instance.Store.ListUniversities(true)
	if err != nil || len(universities) == 0 {
		t.Fatalf("seeded universities: %v", err)
	}
	call := func(method, path string, body interface{}) *httptest.ResponseRecorder {
		t.Helper()
		payload, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		instance.Handler.ServeHTTP(res, req)
		return res
	}
	registration := map[string]string{
		"username": "route_pending", "password": "rahasia123", "display_name": "Pelapor",
		"email": "route@example.test", "phone": "081234567890", "university_id": universities[0].ID,
	}
	registered := call(http.MethodPost, "/api/auth/register", registration)
	if registered.Code != http.StatusCreated {
		t.Fatalf("register route: %d %s", registered.Code, registered.Body.String())
	}
	if login := call(http.MethodPost, "/api/auth/login", map[string]string{"username": "route_pending", "password": "rahasia123"}); login.Code != http.StatusForbidden {
		t.Fatalf("pending login route: %d %s", login.Code, login.Body.String())
	}
	if resend := call(http.MethodPost, "/api/auth/verification/send", map[string]string{"username": "route_pending"}); resend.Code != http.StatusOK {
		t.Fatalf("resend route: %d %s", resend.Code, resend.Body.String())
	}
	if verify := call(http.MethodGet, "/api/auth/verify-email?token=invalid", nil); verify.Code != http.StatusBadRequest {
		t.Fatalf("verify route: %d %s", verify.Code, verify.Body.String())
	}
}
