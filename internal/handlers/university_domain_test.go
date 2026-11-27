package handlers

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/models"
)

func TestCampusEmailDomainApplicationAndRegistration(t *testing.T) {
	store, err := database.NewStore(&config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{JWTSecret: "domain-test-secret"}
	universities := NewUniversityHandler(store, cfg)
	auth := NewAuthHandler(store, cfg)

	apply := func(domain string) *httptest.ResponseRecorder {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for key, value := range map[string]string{
			"university_name": "Universitas Domain Test", "email_domain": domain,
			"admin_username": "admin_domain_test", "admin_password": "rahasia123",
			"admin_name": "Admin Test", "admin_email": "admin@example.com",
			"reason": "Mengajukan pendaftaran kampus",
		} {
			if err := form.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
		file, err := form.CreateFormFile("authorization_document", "persetujuan.pdf")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte("%PDF-1.4\ncontoh dokumen\n%%EOF")); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/universities/applications", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		res := httptest.NewRecorder()
		universities.CreateApplication(res, req)
		return res
	}
	for _, invalid := range []string{"https://ubaya.ac.id", "@ubaya.ac.id", "ubaya.ac.id.evil@site.com", "ubaya..ac.id", "-ubaya.ac.id", "ubaya.ac.id/other"} {
		if res := apply(invalid); res.Code != http.StatusBadRequest {
			t.Fatalf("domain %q should be rejected: %d %s", invalid, res.Code, res.Body.String())
		}
	}
	created := apply("  UBAYA.AC.ID  ")
	if created.Code != http.StatusCreated {
		t.Fatalf("application: %d %s", created.Code, created.Body.String())
	}
	var application struct {
		Data models.UniversityApplication `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &application); err != nil || application.Data.EmailDomain != "ubaya.ac.id" {
		t.Fatalf("application domain: %+v %v", application, err)
	}
	stored, err := store.GetUniversityApplication(application.Data.ID)
	if err != nil || stored.EmailDomain != "ubaya.ac.id" {
		t.Fatalf("stored application domain: %+v %v", stored, err)
	}
	approved, err := store.ReviewUniversityApplication(application.Data.ID, "approve", "Disetujui")
	if err != nil {
		t.Fatal(err)
	}
	university, err := store.GetUniversityByID(approved.UniversityID, true)
	if err != nil || university.EmailDomain != "ubaya.ac.id" {
		t.Fatalf("approved university domain: %+v %v", university, err)
	}

	register := func(username, email, universityID string) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]string{
			"username": username, "password": "rahasia123", "display_name": "Pelapor Test",
			"email": email, "phone": "081234567890", "university_id": universityID,
		})
		if err != nil {
			t.Fatal(err)
		}
		res := httptest.NewRecorder()
		auth.Register(res, httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(body)))
		return res
	}
	for _, email := range []string{
		"nama@example.com", "nama@ubaya.ac.id.evil.com", "nama@student.ubaya.ac.id.evil.com",
		"nama@fakeubaya.ac.id", "nama@ubaya-ac.id", "nama@.ubaya.ac.id", "nama@bad..ubaya.ac.id",
	} {
		if res := register("pelapor_domain", email, university.ID); res.Code != http.StatusBadRequest {
			t.Fatalf("email %q should be rejected: %d %s", email, res.Code, res.Body.String())
		}
	}
	for i, email := range []string{"Nama@UBAYA.AC.ID", "nama@student.ubaya.ac.id", "nama@postgrad.student.ubaya.ac.id"} {
		if res := register("pelapor_domain_"+string(rune('a'+i)), email, university.ID); res.Code != http.StatusCreated {
			t.Fatalf("matching email %q: %d %s", email, res.Code, res.Body.String())
		}
	}
	openUniversity := &models.University{Name: "Universitas Tanpa Domain"}
	if err := store.CreateUniversity(openUniversity); err != nil {
		t.Fatal(err)
	}
	if res := register("pelapor_umum", "nama@example.com", openUniversity.ID); res.Code != http.StatusCreated {
		t.Fatalf("university without domain must allow general email: %d %s", res.Code, res.Body.String())
	}
	if res := register("pelapor_tamu", "nama@example.com", ""); res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "Pilih universitas") {
		t.Fatalf("existing university requirement changed: %d %s", res.Code, res.Body.String())
	}
}
