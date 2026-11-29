package handlers

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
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
	location := &models.CampusLocation{
		UniversityID: universities[0].ID,
		Name:         "Gedung Konseling",
		Radius:       100,
	}
	if err := store.CreateCampusLocation(location); err != nil {
		t.Fatal(err)
	}
	token, err := security.GenerateJWT(admin.ID, admin.Username, admin.DisplayName, admin.Role, cfg.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	authenticated := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(NewAdminHandler(store).CreateUniversitySatgas)))

	request := httptest.NewRequest(http.MethodPost, "/api/admin/satgas", strings.NewReader(
		`{"username":"campus_satgas","password":"password123","display_name":"Campus Satgas","location_id":"`+location.ID+`"}`,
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
	if result.Data.Role != models.RoleSatgas || result.Data.UniversityID != admin.UniversityID || result.Data.LocationID != location.ID {
		t.Fatalf("expected Satgas to inherit admin's university and location, got %+v", result.Data)
	}

	list := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(NewAdminHandler(store).GetUniversitySatgas)))
	listRequest := httptest.NewRequest(http.MethodGet, "/api/admin/satgas", nil)
	listRequest.Header.Set("Authorization", "Bearer "+token)
	listResponse := httptest.NewRecorder()
	list.ServeHTTP(listResponse, listRequest)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, listResponse.Code, listResponse.Body.String())
	}
	var listed struct {
		Data []struct {
			models.User
			LocationName string `json:"location_name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(listResponse.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, satgas := range listed.Data {
		if satgas.ID == result.Data.ID {
			found = true
			if satgas.LocationID != location.ID || satgas.LocationName != location.Name {
				t.Fatalf("expected Satgas with own campus location name, got %+v", satgas)
			}
		} else if satgas.UniversityID != admin.UniversityID || satgas.LocationName != "" {
			t.Fatalf("unexpected cross-campus or unassigned location name: %+v", satgas)
		}
	}
	if !found {
		t.Fatalf("created Satgas not listed: %+v", listed.Data)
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

func TestUniversityAdminAssignmentAndToggleRules(t *testing.T) {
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
	third := &models.User{Username: "third_admin_test", DisplayName: "Third Admin", Role: models.RoleAdmin}
	for _, admin := range []*models.User{first, second, third} {
		if err := store.CreateUser(admin); err != nil {
			t.Fatal(err)
		}
	}
	// 1. Assign admin pertama -> berhasil (1 admin aktif)
	if err := store.AssignUniversityAdmin(first.ID, university[0].ID); err != nil {
		t.Fatal(err)
	}
	// 2. Assign admin kedua -> berhasil (2 admin aktif)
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
	if !firstStored.IsActive || !secondStored.IsActive {
		t.Fatalf("expected both admins to be active, got first=%v second=%v", firstStored.IsActive, secondStored.IsActive)
	}

	// 3. Assign admin ketiga saat sudah ada 2 admin aktif -> harus ditolak
	if err := store.AssignUniversityAdmin(third.ID, university[0].ID); err == nil {
		t.Fatal("expected third admin assignment to fail when 2 admins are already active")
	}

	// 4. Menonaktifkan salah satu admin saat ada 2 admin aktif -> harus berhasil (tersisa 1 admin)
	activeStatus, err := store.ToggleUserActive(first.ID)
	if err != nil || activeStatus != false {
		t.Fatalf("expected deactivation of first admin to succeed when 2 admins exist, got %v: %v", activeStatus, err)
	}

	// 5. Menonaktifkan admin yang tersisa saat cuma ada 1 admin aktif -> harus ditolak
	activeStatus, err = store.ToggleUserActive(second.ID)
	if err == nil {
		t.Fatalf("expected deactivation of the only active admin to fail, got status=%v", activeStatus)
	}

	// 6. Mengaktifkan kembali admin pertama -> harus berhasil (kembali 2 admin aktif)
	activeStatus, err = store.ToggleUserActive(first.ID)
	if err != nil || activeStatus != true {
		t.Fatalf("expected reactivation of first admin to succeed, got %v: %v", activeStatus, err)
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

func TestAdminGetUniversityProfile(t *testing.T) {
	cfg := &config.Config{JWTSecret: "test-secret-univ-admin"}
	store, err := database.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}

	uniA := &models.University{Name: "Universitas Alpha", IsActive: true}
	if err := store.CreateUniversity(uniA); err != nil {
		t.Fatal(err)
	}
	uniB := &models.University{Name: "Universitas Beta", IsActive: true}
	if err := store.CreateUniversity(uniB); err != nil {
		t.Fatal(err)
	}

	adminA := &models.User{
		Username: "admin_alpha", DisplayName: "Admin Alpha",
		Role: models.RoleAdmin, UniversityID: uniA.ID, IsActive: true,
	}
	if err := store.CreateUser(adminA); err != nil {
		t.Fatal(err)
	}
	tokenA, _ := security.GenerateJWT(adminA.ID, adminA.Username, adminA.DisplayName, adminA.Role, cfg.JWTSecret, 24*time.Hour)

	adminHandler := NewAdminHandler(store)
	secured := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(adminHandler.GetUniversity)))

	// 1. Admin A akses via GET /api/admin/universities/{id} dengan ID universitasnya sendiri -> 200 OK
	reqA := httptest.NewRequest(http.MethodGet, "/api/admin/universities/"+uniA.ID, nil)
	reqA.SetPathValue("id", uniA.ID)
	reqA.Header.Set("Authorization", "Bearer "+tokenA)
	recA := httptest.NewRecorder()
	secured.ServeHTTP(recA, reqA)
	if recA.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", recA.Code, recA.Body.String())
	}
	var resA struct {
		Success bool              `json:"success"`
		Data    models.University `json:"data"`
	}
	json.NewDecoder(recA.Body).Decode(&resA)
	if resA.Data.ID != uniA.ID || resA.Data.Name != uniA.Name {
		t.Fatalf("expected university data %s, got %+v", uniA.Name, resA.Data)
	}

	// 2. Admin A akses via GET /api/admin/university (tanpa ID) -> 200 OK
	reqNoID := httptest.NewRequest(http.MethodGet, "/api/admin/university", nil)
	reqNoID.Header.Set("Authorization", "Bearer "+tokenA)
	recNoID := httptest.NewRecorder()
	secured.ServeHTTP(recNoID, reqNoID)
	if recNoID.Code != http.StatusOK {
		t.Fatalf("expected 200 OK without ID, got %d: %s", recNoID.Code, recNoID.Body.String())
	}

	// 3. Admin A mencoba akses universitas lain (uniB) -> 403 Forbidden
	reqCross := httptest.NewRequest(http.MethodGet, "/api/admin/universities/"+uniB.ID, nil)
	reqCross.SetPathValue("id", uniB.ID)
	reqCross.Header.Set("Authorization", "Bearer "+tokenA)
	recCross := httptest.NewRecorder()
	secured.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for cross-university access, got %d: %s", recCross.Code, recCross.Body.String())
	}

	// 4. Pengguna tanpa token -> 401 Unauthorized
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/admin/universities/"+uniA.ID, nil)
	reqUnauth.SetPathValue("id", uniA.ID)
	recUnauth := httptest.NewRecorder()
	secured.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", recUnauth.Code)
	}
}

func TestCreateApplicationWithCoordinatesAndRadius(t *testing.T) {
	cfg := &config.Config{JWTSecret: "test-secret-univ-app"}
	store, err := database.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}

	handler := NewUniversityHandler(store, cfg)

	createReq := func(lat, lon, radius string) *http.Request {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		w.WriteField("university_name", "Universitas Geospasial")
		w.WriteField("admin_username", "admin_geo")
		w.WriteField("admin_password", "rahasia123")
		w.WriteField("admin_name", "Admin Geo")
		w.WriteField("admin_email", "admin.geo@kampus.ac.id")
		w.WriteField("reason", "Pengajuan universitas dengan koordinat")
		if lat != "" {
			w.WriteField("latitude", lat)
		}
		if lon != "" {
			w.WriteField("longitude", lon)
		}
		if radius != "" {
			w.WriteField("radius", radius)
		}
		part, _ := w.CreateFormFile("authorization_document", "doc.pdf")
		part.Write([]byte("%PDF-1.4\n%dummy pdf content\n%%EOF"))
		w.Close()

		req := httptest.NewRequest(http.MethodPost, "/api/universities/applications", &b)
		req.Header.Set("Content-Type", w.FormDataContentType())
		return req
	}

	// 1. Invalid latitude (bukan angka)
	req := createReq("invalid_lat", "106.8456", "5000")
	rec := httptest.NewRecorder()
	handler.CreateApplication(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for invalid latitude, got %d", rec.Code)
	}

	// 2. Invalid longitude (di luar range)
	req = createReq("-6.2088", "250", "5000")
	rec = httptest.NewRecorder()
	handler.CreateApplication(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for out of range longitude, got %d", rec.Code)
	}

	// 3. Invalid radius (angka negatif)
	req = createReq("-6.2088", "106.8456", "-100")
	rec = httptest.NewRecorder()
	handler.CreateApplication(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for negative radius, got %d", rec.Code)
	}

	// 4. Valid latitude, longitude, and radius (all numbers)
	req = createReq("-6.2088", "106.8456", "5000")
	rec = httptest.NewRecorder()
	handler.CreateApplication(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for valid application, got %d: %s", rec.Code, rec.Body.String())
	}

	var res struct {
		Success bool                         `json:"success"`
		Data    models.UniversityApplication `json:"data"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if res.Data.Latitude != -6.2088 || res.Data.Longitude != 106.8456 || res.Data.Radius != 5000 {
		t.Fatalf("expected coordinates (-6.2088, 106.8456, 5000), got (%f, %f, %f)",
			res.Data.Latitude, res.Data.Longitude, res.Data.Radius)
	}

	// 5. Test ReviewApplication (approve) mewariskan latitude, longitude, dan radius ke University
	app, err := store.ReviewUniversityApplication(res.Data.ID, "approve", "Disetujui otomatis")
	if err != nil {
		t.Fatalf("failed to review application: %v", err)
	}
	uni, err := store.GetUniversityByID(app.UniversityID, true)
	if err != nil {
		t.Fatalf("failed to get created university: %v", err)
	}
	if uni.Latitude != -6.2088 || uni.Longitude != 106.8456 || uni.Radius != 5000 {
		t.Fatalf("expected university coordinates (-6.2088, 106.8456, 5000), got (%f, %f, %f)",
			uni.Latitude, uni.Longitude, uni.Radius)
	}
}

func TestGetDirectoryItemEndpoints(t *testing.T) {
	cfg := &config.Config{JWTSecret: "directory-item-test-secret"}
	store, err := database.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}

	universities, err := store.ListUniversities(true)
	if err != nil || len(universities) == 0 {
		t.Fatalf("expected seeded university, got %d: %v", len(universities), err)
	}
	univ1 := universities[0]

	univ2 := &models.University{Name: "Second Univ For Directory"}
	if err := store.CreateUniversity(univ2); err != nil {
		t.Fatal(err)
	}

	// Buat item direktori untuk univ1
	item1 := &models.HelpDirectoryItem{
		UniversityID:     univ1.ID,
		Name:             "Satgas PPKS Univ 1",
		Category:         "Satgas PPKS",
		CityOrUnit:       "Gedung Rektorat Lt. 2",
		Phone:            "0811111111",
		Whatsapp:         "0811111111",
		ServiceHour:      "08:00 - 16:00",
		ServiceDays:      "Senin - Jumat",
		ServiceStartTime: "08:00",
		ServiceEndTime:   "16:00",
		Description:      "Layanan Satgas Kampus 1",
		IsEmergency:      true,
	}
	if err := store.CreateHelpDirectoryItem(item1); err != nil {
		t.Fatal(err)
	}

	// 1. Super Admin: GET /api/superadmin/directory/{id}
	superAdmin := &models.User{
		Username:    "superadmin_dir",
		DisplayName: "Super Admin",
		Role:        models.RoleSuperAdmin,
		IsActive:    true,
	}
	if err := store.CreateUser(superAdmin); err != nil {
		t.Fatal(err)
	}
	superToken, err := security.GenerateJWT(superAdmin.ID, superAdmin.Username, superAdmin.DisplayName, superAdmin.Role, cfg.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	adminHandler := NewAdminHandler(store)

	req := httptest.NewRequest(http.MethodGet, "/api/superadmin/directory/"+item1.ID, nil)
	req.SetPathValue("id", item1.ID)
	req.Header.Set("Authorization", "Bearer "+superToken)
	rec := httptest.NewRecorder()
	adminHandler.GetDirectoryItem(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from GetDirectoryItem, got %d: %s", rec.Code, rec.Body.String())
	}
	var superRes struct {
		Success bool                     `json:"success"`
		Data    models.HelpDirectoryItem `json:"data"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&superRes); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if superRes.Data.ID != item1.ID || superRes.Data.Name != item1.Name {
		t.Fatalf("expected item1 data, got %#v", superRes.Data)
	}

	// 2. Super Admin: GET with non-existent ID -> 404
	reqNonExistent := httptest.NewRequest(http.MethodGet, "/api/superadmin/directory/invalid_id", nil)
	reqNonExistent.SetPathValue("id", "invalid_id")
	reqNonExistent.Header.Set("Authorization", "Bearer "+superToken)
	recNonExistent := httptest.NewRecorder()
	adminHandler.GetDirectoryItem(recNonExistent, reqNonExistent)
	if recNonExistent.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found for non-existent item, got %d", recNonExistent.Code)
	}

	// 3. Admin Univ 1: GET /api/admin/directory/{id} (Own university item -> 200)
	admin1 := &models.User{
		Username:     "admin_univ1_dir",
		DisplayName:  "Admin Kampus 1",
		Role:         models.RoleAdmin,
		UniversityID: univ1.ID,
		IsActive:     true,
	}
	if err := store.CreateUser(admin1); err != nil {
		t.Fatal(err)
	}
	token1, err := security.GenerateJWT(admin1.ID, admin1.Username, admin1.DisplayName, admin1.Role, cfg.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	reqAdmin1 := httptest.NewRequest(http.MethodGet, "/api/admin/directory/"+item1.ID, nil)
	reqAdmin1.SetPathValue("id", item1.ID)
	reqAdmin1.Header.Set("Authorization", "Bearer "+token1)
	recAdmin1 := httptest.NewRecorder()
	authAdmin1 := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(adminHandler.GetUniversityDirectoryItem)))
	authAdmin1.ServeHTTP(recAdmin1, reqAdmin1)
	if recAdmin1.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for own university directory, got %d: %s", recAdmin1.Code, recAdmin1.Body.String())
	}

	// 4. Admin Univ 2: GET /api/admin/directory/{id} (Other university item -> 404 isolated)
	admin2 := &models.User{
		Username:     "admin_univ2_dir",
		DisplayName:  "Admin Kampus 2",
		Role:         models.RoleAdmin,
		UniversityID: univ2.ID,
		IsActive:     true,
	}
	if err := store.CreateUser(admin2); err != nil {
		t.Fatal(err)
	}
	token2, err := security.GenerateJWT(admin2.ID, admin2.Username, admin2.DisplayName, admin2.Role, cfg.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	reqAdmin2 := httptest.NewRequest(http.MethodGet, "/api/admin/directory/"+item1.ID, nil)
	reqAdmin2.SetPathValue("id", item1.ID)
	reqAdmin2.Header.Set("Authorization", "Bearer "+token2)
	recAdmin2 := httptest.NewRecorder()
	authAdmin2 := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(adminHandler.GetUniversityDirectoryItem)))
	authAdmin2.ServeHTTP(recAdmin2, reqAdmin2)
	if recAdmin2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found for cross-university directory access, got %d: %s", recAdmin2.Code, recAdmin2.Body.String())
	}
}

func TestDirectoryCategoriesCRUD(t *testing.T) {
	cfg := &config.Config{JWTSecret: "category-test-secret"}
	store, err := database.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}

	universities, err := store.ListUniversities(true)
	if err != nil || len(universities) == 0 {
		t.Fatalf("expected seeded university, got %d: %v", len(universities), err)
	}
	univ1 := universities[0]

	univ2 := &models.University{Name: "Second Univ For Categories"}
	if err := store.CreateUniversity(univ2); err != nil {
		t.Fatal(err)
	}

	superAdmin := &models.User{
		Username:    "superadmin_cat",
		DisplayName: "Super Admin",
		Role:        models.RoleSuperAdmin,
		IsActive:    true,
	}
	if err := store.CreateUser(superAdmin); err != nil {
		t.Fatal(err)
	}
	superToken, _ := security.GenerateJWT(superAdmin.ID, superAdmin.Username, superAdmin.DisplayName, superAdmin.Role, cfg.JWTSecret, time.Hour)

	admin1 := &models.User{
		Username:     "admin_cat_1",
		DisplayName:  "Admin Kampus 1",
		Role:         models.RoleAdmin,
		UniversityID: univ1.ID,
		IsActive:     true,
	}
	if err := store.CreateUser(admin1); err != nil {
		t.Fatal(err)
	}
	token1, _ := security.GenerateJWT(admin1.ID, admin1.Username, admin1.DisplayName, admin1.Role, cfg.JWTSecret, time.Hour)

	admin2 := &models.User{
		Username:     "admin_cat_2",
		DisplayName:  "Admin Kampus 2",
		Role:         models.RoleAdmin,
		UniversityID: univ2.ID,
		IsActive:     true,
	}
	if err := store.CreateUser(admin2); err != nil {
		t.Fatal(err)
	}
	token2, _ := security.GenerateJWT(admin2.ID, admin2.Username, admin2.DisplayName, admin2.Role, cfg.JWTSecret, time.Hour)

	adminHandler := NewAdminHandler(store)

	// 1. Super Admin Create Global Category
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/superadmin/directory-categories", strings.NewReader(`{"name":"Pusat Bantuan Krisis"}`))
	reqCreate.Header.Set("Authorization", "Bearer "+superToken)
	recCreate := httptest.NewRecorder()
	adminHandler.CreateSuperAdminDirectoryCategory(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from superadmin create category, got %d: %s", recCreate.Code, recCreate.Body.String())
	}
	var catRes struct {
		Success bool                         `json:"success"`
		Data    models.HelpDirectoryCategory `json:"data"`
	}
	_ = json.NewDecoder(recCreate.Body).Decode(&catRes)
	globalCatID := catRes.Data.ID

	// 2. Admin 1 List Categories (Mendapatkan kategori default global + yang baru dibuat)
	reqList1 := httptest.NewRequest(http.MethodGet, "/api/admin/directory-categories", nil)
	reqList1.Header.Set("Authorization", "Bearer "+token1)
	recList1 := httptest.NewRecorder()
	authList1 := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(adminHandler.ListUniversityDirectoryCategories)))
	authList1.ServeHTTP(recList1, reqList1)
	if recList1.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from admin list categories, got %d: %s", recList1.Code, recList1.Body.String())
	}
	var listRes1 struct {
		Data []models.HelpDirectoryCategory `json:"data"`
	}
	_ = json.NewDecoder(recList1.Body).Decode(&listRes1)
	foundGlobal := false
	for _, c := range listRes1.Data {
		if c.ID == globalCatID {
			foundGlobal = true
			break
		}
	}
	if !foundGlobal {
		t.Fatalf("expected admin 1 to see global category %s", globalCatID)
	}

	// 3. Admin 1 Create Campus Custom Category
	reqCreateUniv := httptest.NewRequest(http.MethodPost, "/api/admin/directory-categories", strings.NewReader(`{"name":"Peer Support Univ 1"}`))
	reqCreateUniv.Header.Set("Authorization", "Bearer "+token1)
	recCreateUniv := httptest.NewRecorder()
	authCreateUniv := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(adminHandler.CreateUniversityDirectoryCategory)))
	authCreateUniv.ServeHTTP(recCreateUniv, reqCreateUniv)
	if recCreateUniv.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from admin 1 create category, got %d: %s", recCreateUniv.Code, recCreateUniv.Body.String())
	}
	var univ1CatRes struct {
		Data models.HelpDirectoryCategory `json:"data"`
	}
	_ = json.NewDecoder(recCreateUniv.Body).Decode(&univ1CatRes)
	univ1CatID := univ1CatRes.Data.ID

	// 4. Admin 2 List Categories -> TIDAK boleh melihat kategori kampus univ 1
	reqList2 := httptest.NewRequest(http.MethodGet, "/api/admin/directory-categories", nil)
	reqList2.Header.Set("Authorization", "Bearer "+token2)
	recList2 := httptest.NewRecorder()
	authList2 := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(adminHandler.ListUniversityDirectoryCategories)))
	authList2.ServeHTTP(recList2, reqList2)
	if recList2.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from admin 2 list categories, got %d: %s", recList2.Code, recList2.Body.String())
	}
	var listRes2 struct {
		Data []models.HelpDirectoryCategory `json:"data"`
	}
	_ = json.NewDecoder(recList2.Body).Decode(&listRes2)
	for _, c := range listRes2.Data {
		if c.ID == univ1CatID {
			t.Fatalf("admin 2 should not see univ 1 custom category: %s", univ1CatID)
		}
	}

	// 5. Admin 2 Try to Update or Delete Admin 1's Category -> 404
	reqUpdateForbidden := httptest.NewRequest(http.MethodPut, "/api/admin/directory-categories/"+univ1CatID, strings.NewReader(`{"name":"Hacked Name"}`))
	reqUpdateForbidden.SetPathValue("id", univ1CatID)
	reqUpdateForbidden.Header.Set("Authorization", "Bearer "+token2)
	recUpdateForbidden := httptest.NewRecorder()
	authUpdateForbidden := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(adminHandler.UpdateUniversityDirectoryCategory)))
	authUpdateForbidden.ServeHTTP(recUpdateForbidden, reqUpdateForbidden)
	if recUpdateForbidden.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found when admin 2 tries to update admin 1 category, got %d", recUpdateForbidden.Code)
	}

	// 6. Admin 1 Update Own Category -> 200
	reqUpdateOwn := httptest.NewRequest(http.MethodPut, "/api/admin/directory-categories/"+univ1CatID, strings.NewReader(`{"name":"Konseling Sebaya Univ 1"}`))
	reqUpdateOwn.SetPathValue("id", univ1CatID)
	reqUpdateOwn.Header.Set("Authorization", "Bearer "+token1)
	recUpdateOwn := httptest.NewRecorder()
	authUpdateOwn := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(adminHandler.UpdateUniversityDirectoryCategory)))
	authUpdateOwn.ServeHTTP(recUpdateOwn, reqUpdateOwn)
	if recUpdateOwn.Code != http.StatusOK {
		t.Fatalf("expected 200 OK when admin 1 updates own category, got %d: %s", recUpdateOwn.Code, recUpdateOwn.Body.String())
	}

	// 7. Delete Category
	reqDelete := httptest.NewRequest(http.MethodDelete, "/api/admin/directory-categories/"+univ1CatID, nil)
	reqDelete.SetPathValue("id", univ1CatID)
	reqDelete.Header.Set("Authorization", "Bearer "+token1)
	recDelete := httptest.NewRecorder()
	authDelete := middleware.OptionalAuthMiddleware(cfg.JWTSecret,
		middleware.RequireRole(models.RoleAdmin)(http.HandlerFunc(adminHandler.DeleteUniversityDirectoryCategory)))
	authDelete.ServeHTTP(recDelete, reqDelete)
	if recDelete.Code != http.StatusOK {
		t.Fatalf("expected 200 OK when admin 1 deletes own category, got %d: %s", recDelete.Code, recDelete.Body.String())
	}
}

func TestIncidentCategoriesCRUD(t *testing.T) {
	cfg := &config.Config{JWTSecret: "incident-cat-test-secret"}
	store, err := database.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}

	superAdmin := &models.User{
		Username:    "superadmin_inc",
		DisplayName: "Super Admin",
		Role:        models.RoleSuperAdmin,
		IsActive:    true,
	}
	if err := store.CreateUser(superAdmin); err != nil {
		t.Fatal(err)
	}
	superToken, _ := security.GenerateJWT(superAdmin.ID, superAdmin.Username, superAdmin.DisplayName, superAdmin.Role, cfg.JWTSecret, time.Hour)

	adminHandler := NewAdminHandler(store)
	publicHandler := NewPublicHandler(store)

	// 1. Public Read Incident Categories (Semua kategori default tersedia)
	reqPublic := httptest.NewRequest(http.MethodGet, "/api/incident-categories", nil)
	recPublic := httptest.NewRecorder()
	publicHandler.GetIncidentCategories(recPublic, reqPublic)
	if recPublic.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from public get incident categories, got %d: %s", recPublic.Code, recPublic.Body.String())
	}
	var publicRes struct {
		Success bool                      `json:"success"`
		Data    []models.IncidentCategory `json:"data"`
	}
	_ = json.NewDecoder(recPublic.Body).Decode(&publicRes)
	if len(publicRes.Data) < 4 {
		t.Fatalf("expected at least 4 seeded incident categories, got %d", len(publicRes.Data))
	}

	// 2. Super Admin Create Incident Category
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/superadmin/incident-categories", strings.NewReader(`{"name":"Eksploitasi Seksual","description":"Penyalahgunaan wewenang untuk keuntungan seksual."}`))
	reqCreate.Header.Set("Authorization", "Bearer "+superToken)
	recCreate := httptest.NewRecorder()
	adminHandler.CreateIncidentCategory(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from create incident category, got %d: %s", recCreate.Code, recCreate.Body.String())
	}
	var createRes struct {
		Data models.IncidentCategory `json:"data"`
	}
	_ = json.NewDecoder(recCreate.Body).Decode(&createRes)
	newID := createRes.Data.ID

	// 3. Super Admin Get by ID
	reqGet := httptest.NewRequest(http.MethodGet, "/api/superadmin/incident-categories/"+newID, nil)
	reqGet.SetPathValue("id", newID)
	reqGet.Header.Set("Authorization", "Bearer "+superToken)
	recGet := httptest.NewRecorder()
	adminHandler.GetIncidentCategory(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from get incident category by id, got %d: %s", recGet.Code, recGet.Body.String())
	}

	// 4. Super Admin Update Incident Category
	reqUpdate := httptest.NewRequest(http.MethodPut, "/api/superadmin/incident-categories/"+newID, strings.NewReader(`{"name":"Eksploitasi Seksual & Pemerasan","description":"Deskripsi baru."}`))
	reqUpdate.SetPathValue("id", newID)
	reqUpdate.Header.Set("Authorization", "Bearer "+superToken)
	recUpdate := httptest.NewRecorder()
	adminHandler.UpdateIncidentCategory(recUpdate, reqUpdate)
	if recUpdate.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from update incident category, got %d: %s", recUpdate.Code, recUpdate.Body.String())
	}

	// 5. Super Admin Delete Incident Category
	reqDelete := httptest.NewRequest(http.MethodDelete, "/api/superadmin/incident-categories/"+newID, nil)
	reqDelete.SetPathValue("id", newID)
	reqDelete.Header.Set("Authorization", "Bearer "+superToken)
	recDelete := httptest.NewRecorder()
	adminHandler.DeleteIncidentCategory(recDelete, reqDelete)
	if recDelete.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from delete incident category, got %d: %s", recDelete.Code, recDelete.Body.String())
	}
}
