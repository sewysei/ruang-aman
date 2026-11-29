package handlers

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/models"
)

type verificationMailRecorder struct{ links []string }

func (m *verificationMailRecorder) SendVerificationLink(_, _, link string) error {
	m.links = append(m.links, link)
	return nil
}

func TestEmailVerificationControlsLoginAndExpires(t *testing.T) {
	store, err := database.NewStore(&config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	university := &models.University{Name: "Universitas Verifikasi", IsActive: true}
	if err := store.CreateUniversity(university); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWTSecret: "verification-test-secret", PublicAPIBaseURL: "https://api.example.test"}
	h := NewAuthHandler(store, cfg)
	mail := &verificationMailRecorder{}
	h.verificationSender = mail

	request := func(method, path string, body interface{}, handler http.HandlerFunc) *httptest.ResponseRecorder {
		t.Helper()
		var input []byte
		if body != nil {
			input, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(input))
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}
	credentials := map[string]string{"username": "pelapor_verifikasi", "password": "rahasia123"}
	registration := map[string]string{
		"username": credentials["username"], "password": credentials["password"],
		"display_name": "Pelapor", "email": "pelapor@example.test", "phone": "081234567890",
		"university_id": university.ID,
	}
	registered := request(http.MethodPost, "/api/auth/register", registration, h.Register)
	if registered.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", registered.Code, registered.Body.String())
	}
	var registrationResult struct {
		Token                 string `json:"token"`
		EmailVerified         bool   `json:"email_verified"`
		VerificationEmailSent bool   `json:"verification_email_sent"`
	}
	if err := json.Unmarshal(registered.Body.Bytes(), &registrationResult); err != nil {
		t.Fatal(err)
	}
	if registrationResult.Token != "" || registrationResult.EmailVerified || !registrationResult.VerificationEmailSent || len(mail.links) != 1 {
		t.Fatalf("registration must send verification without JWT: %+v links=%d", registrationResult, len(mail.links))
	}
	if login := request(http.MethodPost, "/api/auth/login", credentials, h.Login); login.Code != http.StatusForbidden {
		t.Fatalf("unverified login: %d %s", login.Code, login.Body.String())
	}
	firstLink := mail.links[0]
	if sent := request(http.MethodPost, "/api/auth/verification/send", map[string]string{"username": credentials["username"]}, h.SendVerificationEmail); sent.Code != http.StatusOK || len(mail.links) != 2 {
		t.Fatalf("resend: %d links=%d", sent.Code, len(mail.links))
	}
	if old := request(http.MethodGet, firstLink, nil, h.VerifyEmail); old.Code != http.StatusBadRequest {
		t.Fatalf("old link should be invalid after resend: %d", old.Code)
	}
	verified := request(http.MethodGet, mail.links[1], nil, h.VerifyEmail)
	if verified.Code != http.StatusSeeOther || verified.Header().Get("Location") != verifiedLoginURL {
		t.Fatalf("verify: %d %s", verified.Code, verified.Body.String())
	}
	user, err := store.GetUserByUsername(credentials["username"])
	if err != nil || !user.EmailVerified {
		t.Fatalf("email status: %+v %v", user, err)
	}
	if reused := request(http.MethodGet, mail.links[1], nil, h.VerifyEmail); reused.Code != http.StatusBadRequest {
		t.Fatalf("verification link must be single use: %d", reused.Code)
	}
	if login := request(http.MethodPost, "/api/auth/login", credentials, h.Login); login.Code != http.StatusOK {
		t.Fatalf("verified login: %d %s", login.Code, login.Body.String())
	}

	// Token yang telah melewati 30 menit tidak boleh mengaktifkan akun.
	other := &models.User{Username: "pending_other", DisplayName: "Other", Email: "other@example.test",
		Role: models.RolePelapor, RequiresEmailVerification: true}
	if err := store.CreateUser(other); err != nil {
		t.Fatal(err)
	}
	expiredToken := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	hash := sha256.Sum256([]byte(expiredToken))
	if err := store.IssueEmailVerification(other.ID, hex.EncodeToString(hash[:]), time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	expired := request(http.MethodGet, "/api/auth/verify-email?token="+expiredToken, nil, h.VerifyEmail)
	if expired.Code != http.StatusGone {
		t.Fatalf("expected expiry status 410, got %d: %s", expired.Code, expired.Body.String())
	}
	if latest, err := store.GetUserByID(other.ID); err != nil || latest.EmailVerified {
		t.Fatalf("expired token changed status: %+v %v", latest, err)
	}

	parsed, err := url.Parse(mail.links[1])
	if err != nil || parsed.Host != "api.example.test" || parsed.Query().Get("token") == "" {
		t.Fatalf("verification link: %s %v", mail.links[1], err)
	}
}
