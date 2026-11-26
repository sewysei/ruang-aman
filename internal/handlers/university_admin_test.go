package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

func TestPublicDirectoryIsolatedByUniversity(t *testing.T) {
	cfg := &config.Config{}
	store, err := database.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	universities, err := store.ListUniversities(true)
	if err != nil || len(universities) == 0 {
		t.Fatalf("expected seeded university, got %d: %v", len(universities), err)
	}
	otherUniversity := &models.University{Name: "Directory Test University"}
	if err := store.CreateUniversity(otherUniversity); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateHelpDirectoryItem(&models.HelpDirectoryItem{
		UniversityID: otherUniversity.ID, Name: "Campus-only counseling",
		Category: "Counseling", Phone: "021000001",
	}); err != nil {
		t.Fatal(err)
	}

	handler := NewPublicHandler(store)
	request := httptest.NewRequest(http.MethodGet, "/api/directory?university_id="+otherUniversity.ID, nil)
	response := httptest.NewRecorder()
	handler.GetDirectory(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, response.Code, response.Body.String())
	}
	var result struct {
		Data []models.HelpDirectoryItem `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Data) != 1 || result.Data[0].UniversityID != otherUniversity.ID {
		t.Fatalf("expected only the selected university's directory, got %#v", result.Data)
	}
	if strings.Contains(response.Body.String(), "SAPA 129") {
		t.Fatal("directory from another university leaked into the response")
	}

	missingUniversity := httptest.NewRecorder()
	handler.GetDirectory(missingUniversity, httptest.NewRequest(http.MethodGet, "/api/directory", nil))
	if missingUniversity.Code != http.StatusBadRequest {
		t.Fatalf("expected missing university status %d, got %d", http.StatusBadRequest, missingUniversity.Code)
	}
}

func TestUniversityAdminCannotUpdateAnotherUniversitiesDirectory(t *testing.T) {
	cfg := &config.Config{JWTSecret: "admin-test-secret"}
	store, err := database.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	universities, err := store.ListUniversities(true)
	if err != nil || len(universities) == 0 {
		t.Fatalf("expected seeded university, got %d: %v", len(universities), err)
	}
	otherUniversity := &models.University{Name: "Other Admin Test University"}
	if err := store.CreateUniversity(otherUniversity); err != nil {
		t.Fatal(err)
	}
	admin := &models.User{
		Username: "test_university_admin", DisplayName: "Campus Admin",
		Role: models.RoleAdmin, UniversityID: universities[0].ID, IsActive: true,
	}
	if err := store.CreateUser(admin); err != nil {
		t.Fatal(err)
	}
	item := &models.HelpDirectoryItem{
		UniversityID: otherUniversity.ID, Name: "Other campus service",
		Category: "Counseling", Phone: "021000002",
	}
	if err := store.CreateHelpDirectoryItem(item); err != nil {
		t.Fatal(err)
	}
	token, err := security.GenerateJWT(admin.ID, admin.Username, admin.DisplayName, admin.Role, cfg.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPut, "/api/admin/directory/"+item.ID, strings.NewReader(
		`{"name":"Changed service","category":"Counseling","phone":"021000003"}`,
	))
	request.SetPathValue("id", item.ID)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	authenticated := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(NewAdminHandler(store).UpdateUniversityDirectoryItem)))
	authenticated.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected cross-university update to be hidden with status %d, got %d: %s",
			http.StatusNotFound, response.Code, response.Body.String())
	}

	otherDirectory, err := store.GetHelpDirectoryForUniversity(otherUniversity.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(otherDirectory) != 1 || otherDirectory[0].Name != "Other campus service" {
		t.Fatalf("cross-university update changed the directory: %#v", otherDirectory)
	}
}

func TestUniversityAdminCreatesSatgasOnlyForOwnUniversity(t *testing.T) {
	cfg := &config.Config{JWTSecret: "admin-test-secret"}
	store, err := database.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	universities, err := store.ListUniversities(true)
	if err != nil || len(universities) == 0 {
		t.Fatalf("expected seeded university, got %d: %v", len(universities), err)
	}
	otherUniversity := &models.University{Name: "Other Satgas Test University"}
	if err := store.CreateUniversity(otherUniversity); err != nil {
		t.Fatal(err)
	}
	admin := &models.User{
		Username: "satgas_creator_admin", DisplayName: "Campus Admin",
		Role: models.RoleAdmin, UniversityID: universities[0].ID, IsActive: true,
	}
	if err := store.CreateUser(admin); err != nil {
		t.Fatal(err)
	}
	token, err := security.GenerateJWT(admin.ID, admin.Username, admin.DisplayName, admin.Role, cfg.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	authenticated := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(NewAdminHandler(store).CreateUniversitySatgas)))

	request := httptest.NewRequest(http.MethodPost, "/api/admin/satgas", strings.NewReader(
		`{"username":"campus_satgas","password":"password123","display_name":"Campus Satgas"}`,
	))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	authenticated.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, response.Code, response.Body.String())
	}
	var result struct {
		Data models.User `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Data.Role != models.RoleSatgas || result.Data.UniversityID != admin.UniversityID {
		t.Fatalf("expected Satgas to inherit admin's university, got %+v", result.Data)
	}

	crossUniversityRequest := httptest.NewRequest(http.MethodPost, "/api/admin/satgas", strings.NewReader(
		`{"username":"other_campus_satgas","password":"password123","university_id":"`+otherUniversity.ID+`"}`,
	))
	crossUniversityRequest.Header.Set("Authorization", "Bearer "+token)
	crossUniversityResponse := httptest.NewRecorder()
	authenticated.ServeHTTP(crossUniversityResponse, crossUniversityRequest)
	if crossUniversityResponse.Code != http.StatusForbidden {
		t.Fatalf("expected cross-university creation to be forbidden, got %d: %s",
			crossUniversityResponse.Code, crossUniversityResponse.Body.String())
	}
}

func TestUniversityAdminAssignmentKeepsOneActiveAdmin(t *testing.T) {
	store, err := database.NewStore(&config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	university, err := store.ListUniversities(true)
	if err != nil || len(university) == 0 {
		t.Fatalf("expected seeded university, got %d: %v", len(university), err)
	}
	first := &models.User{Username: "first_admin_test", DisplayName: "First Admin", Role: models.RoleAdmin}
	second := &models.User{Username: "second_admin_test", DisplayName: "Second Admin", Role: models.RoleAdmin}
	for _, admin := range []*models.User{first, second} {
		if err := store.CreateUser(admin); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.AssignUniversityAdmin(first.ID, university[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := store.AssignUniversityAdmin(second.ID, university[0].ID); err != nil {
		t.Fatal(err)
	}
	firstStored, err := store.GetUserByID(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	secondStored, err := store.GetUserByID(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if firstStored.IsActive || !secondStored.IsActive || secondStored.UniversityID != university[0].ID {
		t.Fatalf("expected replacement admin to be active and previous admin inactive: first=%+v second=%+v",
			firstStored, secondStored)
	}
}

func TestUniversityApplicationDocumentDownload(t *testing.T) {
	cfg := &config.Config{JWTSecret: "test-doc-secret"}
	store, err := database.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	superAdmin := &models.User{
		Username: "doc_superadmin", DisplayName: "Super Admin",
		Role: models.RoleSuperAdmin, IsActive: true,
	}
	if err := store.CreateUser(superAdmin); err != nil {
		t.Fatal(err)
	}
	token, err := security.GenerateJWT(superAdmin.ID, superAdmin.Username, superAdmin.DisplayName, superAdmin.Role, cfg.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	pdfContent := []byte("%PDF-1.4 test document content")
	app := &models.UniversityApplication{
		ID:                    "una_test_doc_1",
		UniversityName:        "Test Univ Document",
		DocumentFileName:      "surat-rekomendasi.pdf",
		DocumentMimeType:      "application/pdf",
		AuthorizationDocument: pdfContent,
		Status:                "pending",
	}
	applicant := &models.User{
		Username: "applicant_doc", DisplayName: "Applicant",
		Role: models.RoleAdmin, IsActive: false,
	}
	if err := store.CreateUniversityApplication(app, applicant); err != nil {
		t.Fatal(err)
	}

	handler := NewUniversityHandler(store, cfg)
	secured := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleSuperAdmin)(http.HandlerFunc(handler.GetApplicationDocument)))

	// 1. Download via Bearer Header
	reqHeader := httptest.NewRequest(http.MethodGet, "/api/superadmin/university-applications/"+app.ID+"/document", nil)
	reqHeader.SetPathValue("id", app.ID)
	reqHeader.Header.Set("Authorization", "Bearer "+token)
	resHeader := httptest.NewRecorder()
	secured.ServeHTTP(resHeader, reqHeader)
	if resHeader.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resHeader.Code, resHeader.Body.String())
	}
	if resHeader.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("expected Content-Type application/pdf, got %s", resHeader.Header().Get("Content-Type"))
	}
	if string(resHeader.Body.Bytes()) != string(pdfContent) {
		t.Fatalf("expected body %s, got %s", string(pdfContent), resHeader.Body.String())
	}

	// 2. Download via Query Parameter (?token=)
	reqQuery := httptest.NewRequest(http.MethodGet, "/api/superadmin/university-applications/"+app.ID+"/document?token="+token, nil)
	reqQuery.SetPathValue("id", app.ID)
	resQuery := httptest.NewRecorder()
	secured.ServeHTTP(resQuery, reqQuery)
	if resQuery.Code != http.StatusOK {
		t.Fatalf("expected status 200 for query token, got %d: %s", resQuery.Code, resQuery.Body.String())
	}
	if string(resQuery.Body.Bytes()) != string(pdfContent) {
		t.Fatalf("expected body %s, got %s", string(pdfContent), resQuery.Body.String())
	}

	// 3. Download without Token (returns 401 Unauthorized JSON)
	reqNoAuth := httptest.NewRequest(http.MethodGet, "/api/superadmin/university-applications/"+app.ID+"/document", nil)
	reqNoAuth.SetPathValue("id", app.ID)
	resNoAuth := httptest.NewRecorder()
	secured.ServeHTTP(resNoAuth, reqNoAuth)
	if resNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401 for unauthenticated request, got %d", resNoAuth.Code)
	}
}
