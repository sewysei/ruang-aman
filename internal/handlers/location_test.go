package handlers_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"ruangaman/internal/app"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

func createLocationTestUser(t *testing.T, application *app.App, username, password, role, universityID string) *models.User {
	t.Helper()
	hash, err := security.HashPasswordBcrypt(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	u := &models.User{
		Username:     username,
		DisplayName:  username,
		Role:         role,
		UniversityID: universityID,
		PasswordHash: hash,
		IsActive:     true,
	}
	if err := application.Store.CreateUser(u); err != nil {
		t.Fatalf("create user %s: %v", username, err)
	}
	return u
}

func loginLocationTestUser(t *testing.T, application *app.App, username, password string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{
		"username": username,
		"password": password,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed (%d): %s", username, rec.Code, rec.Body.String())
	}
	var resp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Token == "" {
		t.Fatalf("invalid login token response for %s: %s", username, rec.Body.String())
	}
	return resp.Token
}

func TestCampusLocationCRUDAndHeatmap(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", "test-secret-location-suite")

	application, err := app.New()
	if err != nil {
		t.Fatalf("gagal inisialisasi app: %v", err)
	}

	// Setup 2 universitas dan masing-masing admin
	uniA := &models.University{Name: "Universitas Lokasi A", IsActive: true, Radius: 10000}
	if err := application.Store.CreateUniversity(uniA); err != nil {
		t.Fatalf("gagal membuat uniA: %v", err)
	}
	uniB := &models.University{Name: "Universitas Lokasi B", IsActive: true, Radius: 10000}
	if err := application.Store.CreateUniversity(uniB); err != nil {
		t.Fatalf("gagal membuat uniB: %v", err)
	}

	adminA := createLocationTestUser(t, application, "admin_loc_a", "password123", models.RoleAdmin, uniA.ID)
	adminB := createLocationTestUser(t, application, "admin_loc_b", "password123", models.RoleAdmin, uniB.ID)
	superAdminToken := loginLocationTestUser(t, application, "superadmin", "admin123")
	adminAToken := loginLocationTestUser(t, application, adminA.Username, "password123")
	adminBToken := loginLocationTestUser(t, application, adminB.Username, "password123")
	satgasA := createLocationTestUser(t, application, "satgas_loc_a", "password123", models.RoleSatgas, uniA.ID)
	userA := createLocationTestUser(t, application, "user_loc_a", "password123", models.RolePelapor, uniA.ID)
	userWithoutUniversity := createLocationTestUser(t, application, "user_loc_no_uni", "password123", models.RolePelapor, "")
	satgasAToken := loginLocationTestUser(t, application, satgasA.Username, "password123")
	userAToken := loginLocationTestUser(t, application, userA.Username, "password123")
	userWithoutUniversityToken := loginLocationTestUser(t, application, userWithoutUniversity.Username, "password123")

	// 1. Public GET /api/locations tanpa university_id -> 400
	req := httptest.NewRequest(http.MethodGet, "/api/locations", nil)
	rec := httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 without university_id, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Admin A membuat lokasi di kampusnya
	createBody, _ := json.Marshal(map[string]interface{}{
		"name":        "Parkir Timur Gedung B",
		"latitude":    -6.891234,
		"longitude":   107.610567,
		"radius":      1000,
		"description": "Dekat pos satpam",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/locations", bytes.NewReader(createBody))
	req.Header.Set("Authorization", "Bearer "+adminAToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating location for admin A, got %d: %s", rec.Code, rec.Body.String())
	}
	var createdResp struct {
		Success bool                  `json:"success"`
		Data    models.CampusLocation `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createdResp); err != nil {
		t.Fatalf("decode create location response: %v", err)
	}
	locA := createdResp.Data
	if locA.ID == "" || locA.UniversityID != uniA.ID {
		t.Fatalf("unexpected created location: %+v", locA)
	}

	// 3. Admin A dapat mengambil detail lokasi milik universitasnya.
	req = httptest.NewRequest(http.MethodGet, "/api/admin/locations/"+locA.ID, nil)
	req.Header.Set("Authorization", "Bearer "+adminAToken)
	rec = httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 getting location detail, got %d: %s", rec.Code, rec.Body.String())
	}
	var locationDetailResp struct {
		Success bool                  `json:"success"`
		Data    models.CampusLocation `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &locationDetailResp); err != nil {
		t.Fatalf("decode location detail response: %v", err)
	}
	if !locationDetailResp.Success || locationDetailResp.Data.ID != locA.ID {
		t.Fatalf("unexpected location detail: %+v", locationDetailResp)
	}

	// Admin B tidak boleh membaca, mengubah, atau menghapus lokasi milik Admin A.
	req = httptest.NewRequest(http.MethodGet, "/api/admin/locations/"+locA.ID, nil)
	req.Header.Set("Authorization", "Bearer "+adminBToken)
	rec = httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when admin B gets uni A location, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Admin B tidak boleh mengubah atau menghapus lokasi milik Admin A
	updateBody, _ := json.Marshal(map[string]interface{}{
		"name": "Diubah Admin B",
	})
	req = httptest.NewRequest(http.MethodPut, "/api/admin/locations/"+locA.ID, bytes.NewReader(updateBody))
	req.Header.Set("Authorization", "Bearer "+adminBToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when admin B updates uni A location, got %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/admin/locations/"+locA.ID, nil)
	req.Header.Set("Authorization", "Bearer "+adminBToken)
	rec = httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when admin B deletes uni A location, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Admin B membuat lokasi untuk universitasnya. Super Admin hanya melihatnya
	// melalui endpoint detail universitas.
	adminBCreateBody, _ := json.Marshal(map[string]interface{}{
		"name":      "Perpustakaan Pusat B",
		"latitude":  -6.9001,
		"longitude": 107.6112,
		"radius":    500,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/admin/locations", bytes.NewReader(adminBCreateBody))
	req.Header.Set("Authorization", "Bearer "+adminBToken)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for admin B create location, got %d: %s", rec.Code, rec.Body.String())
	}
	var adminBCreatedResp struct {
		Data models.CampusLocation `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminBCreatedResp)
	locB := adminBCreatedResp.Data

	req = httptest.NewRequest(http.MethodGet, "/api/superadmin/universities/"+uniB.ID, nil)
	req.Header.Set("Authorization", "Bearer "+superAdminToken)
	rec = httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for superadmin university detail, got %d: %s", rec.Code, rec.Body.String())
	}
	var detailResp struct {
		Data struct {
			University models.University       `json:"university"`
			Locations  []models.CampusLocation `json:"locations"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detailResp); err != nil {
		t.Fatalf("decode superadmin university detail: %v", err)
	}
	if detailResp.Data.University.ID != uniB.ID || len(detailResp.Data.Locations) != 1 || detailResp.Data.Locations[0].ID != locB.ID {
		t.Fatalf("unexpected superadmin university detail: %+v", detailResp.Data)
	}

	// Public GET /api/locations?university_id=uniA hanya mengembalikan locA
	req = httptest.NewRequest(http.MethodGet, "/api/locations?university_id="+uniA.ID, nil)
	rec = httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 public locations, got %d: %s", rec.Code, rec.Body.String())
	}
	var pubLocResp struct {
		Success bool                    `json:"success"`
		Data    []models.CampusLocation `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pubLocResp)
	if len(pubLocResp.Data) != 1 || pubLocResp.Data[0].ID != locA.ID {
		t.Fatalf("expected only locA for uniA, got %+v", pubLocResp.Data)
	}

	// 5. Pelapor menolak location_id milik universitas lain
	submitReport := func(uniID, locID, timeBand string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("university_id", uniID)
		if locID != "" {
			_ = w.WriteField("location_id", locID)
		}
		if timeBand != "" {
			_ = w.WriteField("time_of_day_band", timeBand)
		}
		_ = w.WriteField("incident_category", "Pelecehan Verbal")
		_ = w.WriteField("description", "Kejadian di area kampus.")
		_ = w.Close()

		r := httptest.NewRequest(http.MethodPost, "/api/reports/create", &buf)
		r.Header.Set("Content-Type", w.FormDataContentType())
		rr := httptest.NewRecorder()
		application.Handler.ServeHTTP(rr, r)
		return rr
	}

	badReport := submitReport(uniA.ID, locB.ID, "Malam")
	if badReport.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when using locB for uniA report, got %d: %s", badReport.Code, badReport.Body.String())
	}

	// Buat 5 laporan pada locA (uniA) dan 1 laporan pada locB (uniB)
	for _, band := range []string{"Malam", "Sore", "Pagi", "Malam", "Sore"} {
		okReport := submitReport(uniA.ID, locA.ID, band)
		if okReport.Code != http.StatusOK {
			t.Fatalf("expected 200 creating report with locA, got %d: %s", okReport.Code, okReport.Body.String())
		}
	}
	okReportB := submitReport(uniB.ID, locB.ID, "Pagi")
	if okReportB.Code != http.StatusOK {
		t.Fatalf("expected 200 creating report with locB, got %d: %s", okReportB.Code, okReportB.Body.String())
	}

	// 6. Permintaan k=2 tetap memakai ambang minimum 5; locA tampil, locB tidak ikut.
	req = httptest.NewRequest(http.MethodGet, "/api/admin/heatmap?university_id="+uniA.ID+"&k=2", nil)
	req.Header.Set("Authorization", "Bearer "+adminAToken)
	rec = httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 heatmap, got %d: %s", rec.Code, rec.Body.String())
	}
	var hmResp struct {
		Success bool                   `json:"success"`
		Data    models.HeatmapResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &hmResp); err != nil {
		t.Fatalf("decode heatmap: %v", err)
	}
	if hmResp.Data.TotalReports != 5 || hmResp.Data.KAnonymityThreshold != 5 || len(hmResp.Data.VisibleAreas) != 1 {
		t.Fatalf("unexpected heatmap for uniA k=2: %+v", hmResp.Data)
	}
	pt := hmResp.Data.VisibleAreas[0]
	if pt.CampusArea != locA.Name || pt.LocationID != locA.ID || pt.ReportCount != 5 {
		t.Fatalf("unexpected heatmap point: %+v", pt)
	}
	if pt.TimeDistribution["Malam"] != 2 || pt.TimeDistribution["Sore"] != 2 || pt.TimeDistribution["Pagi"] != 1 {
		t.Fatalf("unexpected time distribution: %+v", pt.TimeDistribution)
	}

	// Ambang yang lebih tinggi tetap dapat menyamarkan locA.
	req = httptest.NewRequest(http.MethodGet, "/api/admin/heatmap?university_id="+uniA.ID+"&k=6", nil)
	req.Header.Set("Authorization", "Bearer "+adminAToken)
	rec = httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 heatmap k=6, got %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &hmResp)
	if len(hmResp.Data.VisibleAreas) != 0 || hmResp.Data.MaskedAreasCount != 1 || hmResp.Data.MaskedReportsTotal != 5 {
		t.Fatalf("expected masked area for k=6, got %+v", hmResp.Data)
	}

	// Satu laporan di kampus lain tidak boleh terlihat walau klien meminta k=1.
	req = httptest.NewRequest(http.MethodGet, "/api/superadmin/heatmap?university_id="+uniB.ID+"&k=1", nil)
	req.Header.Set("Authorization", "Bearer "+superAdminToken)
	rec = httptest.NewRecorder()
	application.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 heatmap k=1, got %d: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &hmResp); err != nil {
		t.Fatalf("decode heatmap k=1: %v", err)
	}
	if hmResp.Data.KAnonymityThreshold != 5 || len(hmResp.Data.VisibleAreas) != 0 || hmResp.Data.MaskedReportsTotal != 1 {
		t.Fatalf("single report must remain masked for k=1: %+v", hmResp.Data)
	}

	// Akses selalu memerlukan login; setiap peran hanya melihat kampusnya.
	for _, tc := range []struct {
		name, route, token, universityID string
		wantStatus                       int
		wantReports                      int
	}{
		{"guest", "/api/user/heatmap", "", uniA.ID, http.StatusUnauthorized, 0},
		{"former public route", "/api/public/heatmap", userAToken, uniA.ID, http.StatusNotFound, 0},
		{"user affiliated", "/api/user/heatmap", userAToken, "", http.StatusOK, 5},
		{"satgas affiliated", "/api/satgas/heatmap", satgasAToken, "", http.StatusOK, 5},
		{"admin affiliated", "/api/admin/heatmap", adminAToken, "", http.StatusOK, 5},
		{"other campus rejected", "/api/admin/heatmap", adminBToken, uniA.ID, http.StatusForbidden, 0},
		{"user other campus rejected", "/api/user/heatmap", userAToken, uniB.ID, http.StatusForbidden, 0},
		{"user without affiliation", "/api/user/heatmap", userWithoutUniversityToken, "", http.StatusForbidden, 0},
		{"user cannot access admin route", "/api/admin/heatmap", userAToken, "", http.StatusForbidden, 0},
		{"admin cannot access satgas route", "/api/satgas/heatmap", adminAToken, "", http.StatusForbidden, 0},
		{"satgas cannot access superadmin route", "/api/superadmin/heatmap", satgasAToken, uniA.ID, http.StatusForbidden, 0},
		{"superadmin must select campus", "/api/superadmin/heatmap", superAdminToken, "", http.StatusBadRequest, 0},
		{"superadmin campus B", "/api/superadmin/heatmap", superAdminToken, uniB.ID, http.StatusOK, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := tc.route + "?k=2"
			if tc.universityID != "" {
				path += "&university_id=" + tc.universityID
			}
			request := httptest.NewRequest(http.MethodGet, path, nil)
			if tc.token != "" {
				request.Header.Set("Authorization", "Bearer "+tc.token)
			}
			response := httptest.NewRecorder()
			application.Handler.ServeHTTP(response, request)
			if response.Code != tc.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tc.wantStatus, response.Code, response.Body.String())
			}
			if tc.wantStatus == http.StatusOK {
				var result struct {
					Data models.HeatmapResponse `json:"data"`
				}
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if result.Data.TotalReports != tc.wantReports {
					t.Fatalf("expected %d reports, got %d", tc.wantReports, result.Data.TotalReports)
				}
			}
		})
	}
}
