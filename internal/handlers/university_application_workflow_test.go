package handlers

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/models"
)

func TestPublicUniversityApplicationCreatesInactiveSatgasAccount(t *testing.T) {
	store, err := database.NewStore(&config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewUniversityHandler(store, &config.Config{})
	body, contentType := universityApplicationForm(t, "%PDF-1.4\nSigned authorization\n")
	request := httptest.NewRequest(http.MethodPost, "/api/universities/applications", body)
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()

	handler.CreateApplication(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, response.Code, response.Body.String())
	}

	var payload struct {
		Success bool `json:"success"`
		Data    struct {
			ID                 string `json:"id"`
			ApplicantUserID    string `json:"applicant_user_id"`
			NotificationStatus string `json:"notification_status"`
			DocumentSHA256     string `json:"document_sha256"`
			AuthorizationDoc   []byte `json:"authorization_document"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Success || payload.Data.ID == "" || payload.Data.NotificationStatus != "not_sent" {
		t.Fatalf("unexpected application response: %+v", payload)
	}
	if len(payload.Data.AuthorizationDoc) != 0 {
		t.Fatal("document bytes must not be included in the application response")
	}

	applicant, err := store.GetUserByUsername("campus_admin")
	if err != nil {
		t.Fatal(err)
	}
	if applicant.IsActive || applicant.Role != models.RoleSatgas {
		t.Fatalf("new campus admin must be an inactive Satgas account: %+v", applicant)
	}
	application, err := store.GetUniversityApplication(payload.Data.ID)
	if err != nil {
		t.Fatal(err)
	}
	if application.ApplicantUserID != applicant.ID || application.DocumentFileName != "authorization.pdf" ||
		application.DocumentMimeType != "application/pdf" || len(application.AuthorizationDocument) == 0 ||
		application.DocumentSHA256 == "" {
		t.Fatalf("application is missing linked account or private document metadata: %+v", application)
	}

	reviewRequest := httptest.NewRequest(http.MethodPost, "/api/admin/university-applications/"+application.ID+"/review",
		bytes.NewBufferString(`{"decision":"approve"}`))
	reviewRequest.SetPathValue("id", application.ID)
	reviewResponse := httptest.NewRecorder()
	handler.ReviewApplication(reviewResponse, reviewRequest)
	if reviewResponse.Code != http.StatusOK {
		t.Fatalf("expected review status %d, got %d: %s", http.StatusOK, reviewResponse.Code, reviewResponse.Body.String())
	}
	approved, err := store.GetUniversityApplication(application.ID)
	if err != nil {
		t.Fatal(err)
	}
	if approved.NotificationStatus != "failed" {
		t.Fatalf("missing SMTP configuration must be reported as a failed notification: %q", approved.NotificationStatus)
	}
	applicant, err = store.GetUserByUsername("campus_admin")
	if err != nil {
		t.Fatal(err)
	}
	if !applicant.IsActive || applicant.Role != models.RoleSatgas || applicant.UniversityID != approved.UniversityID {
		t.Fatalf("approved campus admin must be active and affiliated: %+v", applicant)
	}
}

func TestPublicUniversityApplicationRejectsUnsupportedDocument(t *testing.T) {
	store, err := database.NewStore(&config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewUniversityHandler(store, &config.Config{})
	body, contentType := universityApplicationForm(t, "not a signed PDF")
	request := httptest.NewRequest(http.MethodPost, "/api/universities/applications", body)
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()

	handler.CreateApplication(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, response.Code, response.Body.String())
	}
	if _, err := store.GetUserByUsername("campus_admin"); err == nil {
		t.Fatal("an invalid document must not create the admin account")
	}
}

func TestPublicUniversityApplicationDocumentSizeLimit(t *testing.T) {
	tests := []struct {
		name       string
		size       int
		wantStatus int
	}{
		{name: "maximum accepted size", size: maxUniversityDocumentSize, wantStatus: http.StatusCreated},
		{name: "one byte over maximum", size: maxUniversityDocumentSize + 1, wantStatus: http.StatusBadRequest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, err := database.NewStore(&config.Config{})
			if err != nil {
				t.Fatal(err)
			}
			document := make([]byte, test.size)
			copy(document, []byte("%PDF-1.4\n"))
			body, contentType := universityApplicationForm(t, string(document))
			request := httptest.NewRequest(http.MethodPost, "/api/universities/applications", body)
			request.Header.Set("Content-Type", contentType)
			response := httptest.NewRecorder()

			NewUniversityHandler(store, &config.Config{}).CreateApplication(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("expected status %d, got %d: %s", test.wantStatus, response.Code, response.Body.String())
			}
		})
	}
}

func TestUniversityApplicationTemplateIsDocxArchive(t *testing.T) {
	document, err := buildUniversityApplicationTemplate()
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(document), int64(len(document)))
	if err != nil {
		t.Fatalf("template is not a valid DOCX archive: %v", err)
	}
	for _, expected := range []string{"[Content_Types].xml", "_rels/.rels", "word/document.xml"} {
		found := false
		for _, file := range reader.File {
			if file.Name == expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("DOCX archive is missing %q", expected)
		}
	}
}

func universityApplicationForm(t *testing.T, document string) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fields := map[string]string{
		"university_name": "Universitas Contoh Baru",
		"city":            "Bandung",
		"province":        "Jawa Barat",
		"admin_username":  "campus_admin",
		"admin_password":  "password-sementara",
		"admin_name":      "Admin Kampus",
		"admin_email":     "admin@kampus.example",
		"reason":          "Pengajuan untuk membuka layanan pendampingan kampus.",
	}
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatal(err)
		}
	}
	file, err := writer.CreateFormFile("authorization_document", "authorization.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(document)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, writer.FormDataContentType()
}
