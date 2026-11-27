package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

func TestSuperAdminApplicationAndArticleDetail(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", "superadmin-detail-secret")
	instance, err := New()
	if err != nil {
		t.Fatal(err)
	}
	admin := &models.User{Username: "detail_superadmin", Role: models.RoleSuperAdmin, IsActive: true}
	if err := instance.Store.CreateUser(admin); err != nil {
		t.Fatal(err)
	}
	campusAdmin := &models.User{ID: "usr_detail_admin", Username: "detail_admin", Role: models.RoleAdmin, IsActive: false}
	otherUser := &models.User{Username: "detail_reporter", Role: models.RolePelapor, IsActive: true}
	if err := instance.Store.CreateUser(otherUser); err != nil {
		t.Fatal(err)
	}
	token, err := security.GenerateJWT(admin.ID, admin.Username, admin.DisplayName, admin.Role, instance.Config.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	wrongRoleToken, err := security.GenerateJWT(otherUser.ID, otherUser.Username, otherUser.DisplayName, otherUser.Role, instance.Config.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	application := &models.UniversityApplication{ID: "una_detail_test", UniversityName: "Universitas Detail Test", ContactName: "Admin", ContactEmail: "admin@example.com", Reason: "Pengujian", AuthorizationDocument: []byte("privat"), DocumentFileName: "privat.pdf", DocumentMimeType: "application/pdf"}
	if err := instance.Store.CreateUniversityApplication(application, campusAdmin); err != nil {
		t.Fatal(err)
	}
	article := &models.Article{Category: "Keamanan Digital", Title: "Artikel Detail", ShortDescription: "Ringkas", Content: "Isi", ReadTimeMinutes: 1}
	if err := instance.Store.CreateArticle(article); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path    string
		id      string
		missing string
	}{
		{"/api/superadmin/university-applications/", application.ID, "una_tidak_ada"},
		{"/api/superadmin/articles/", article.ID, "art_tidak_ada"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			request := func(id, bearer string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodGet, tc.path+id, nil)
				if bearer != "" {
					req.Header.Set("Authorization", "Bearer "+bearer)
				}
				res := httptest.NewRecorder()
				instance.Handler.ServeHTTP(res, req)
				return res
			}
			res := request(tc.id, token)
			if res.Code != http.StatusOK {
				t.Fatalf("detail: expected 200, got %d: %s", res.Code, res.Body.String())
			}
			var payload struct {
				Success bool `json:"success"`
				Data    struct {
					ID string `json:"id"`
				} `json:"data"`
			}
			if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil || !payload.Success || payload.Data.ID != tc.id {
				t.Fatalf("unexpected detail response: %+v %v", payload, err)
			}
			if tc.id == application.ID && (strings.Contains(res.Body.String(), "authorization_document") || strings.Contains(res.Body.String(), "cHJpdmF0") || !strings.Contains(res.Body.String(), "privat.pdf")) {
				t.Fatalf("application detail must include document metadata but not document bytes: %s", res.Body.String())
			}
			if res := request(tc.missing, token); res.Code != http.StatusNotFound {
				t.Fatalf("missing detail: expected 404, got %d: %s", res.Code, res.Body.String())
			}
			if res := request(tc.id, wrongRoleToken); res.Code != http.StatusForbidden {
				t.Fatalf("wrong role: expected 403, got %d: %s", res.Code, res.Body.String())
			}
			if res := request(tc.id, ""); res.Code != http.StatusUnauthorized {
				t.Fatalf("no token: expected 401, got %d: %s", res.Code, res.Body.String())
			}
		})
	}
}
