package handlers

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

func TestAuthenticatedReportAppearsInMyReports(t *testing.T) {
	cfg := &config.Config{JWTSecret: "test-jwt-secret", AccountHashSalt: "test-account-hash-salt"}
	store, err := database.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	user := &models.User{Username: "report_owner", DisplayName: "Report Owner", Role: models.RolePelapor}
	if err := store.CreateUser(user); err != nil {
		t.Fatal(err)
	}
	university := &models.University{Name: "Report History Test University"}
	if err := store.CreateUniversity(university); err != nil {
		t.Fatal(err)
	}
	token, err := security.GenerateJWT(user.ID, user.Username, user.DisplayName, user.Role, cfg.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	handler := NewReportHandler(store, cfg, nil)
	body, contentType := reportForm(t, university.ID)
	createRequest := httptest.NewRequest(http.MethodPost, "/api/reports/create", body)
	createRequest.Header.Set("Content-Type", contentType)
	createRequest.Header.Set("Authorization", "Bearer "+token)
	createResponse := httptest.NewRecorder()
	middleware.OptionalAuthMiddleware(cfg.JWTSecret, http.HandlerFunc(handler.CreateReport)).ServeHTTP(createResponse, createRequest)
	if createResponse.Code != http.StatusOK {
		t.Fatalf("expected report creation status %d, got %d: %s", http.StatusOK, createResponse.Code, createResponse.Body.String())
	}

	historyRequest := httptest.NewRequest(http.MethodGet, "/api/reports/my-reports", nil)
	historyRequest.Header.Set("Authorization", "Bearer "+token)
	historyResponse := httptest.NewRecorder()
	middleware.OptionalAuthMiddleware(cfg.JWTSecret, http.HandlerFunc(handler.GetMyReports)).ServeHTTP(historyResponse, historyRequest)
	if historyResponse.Code != http.StatusOK {
		t.Fatalf("expected history status %d, got %d: %s", http.StatusOK, historyResponse.Code, historyResponse.Body.String())
	}
	var result struct {
		Count int             `json:"count"`
		Data  []models.Report `json:"data"`
	}
	if err := json.Unmarshal(historyResponse.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Count != 1 || len(result.Data) != 1 {
		t.Fatalf("expected the new report in history, got count=%d data=%d", result.Count, len(result.Data))
	}
}

func TestCreateReportRejectsInvalidBearerInsteadOfSavingAnonymously(t *testing.T) {
	store, err := database.NewStore(&config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewReportHandler(store, &config.Config{}, nil)
	request := httptest.NewRequest(http.MethodPost, "/api/reports/create", nil)
	request.Header.Set("Authorization", "Bearer expired-or-invalid")
	response := httptest.NewRecorder()

	handler.CreateReport(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d: %s", http.StatusUnauthorized, response.Code, response.Body.String())
	}
}

func reportForm(t *testing.T, universityID string) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("university_id", universityID); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, writer.FormDataContentType()
}
