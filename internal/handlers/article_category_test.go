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

func TestArticleCategoryCRUD(t *testing.T) {
	cfg := &config.Config{JWTSecret: "article-category-test"}
	store, err := database.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	admin := &models.User{Username: "categories_admin", DisplayName: "Admin", Role: models.RoleSuperAdmin, IsActive: true}
	if err := store.CreateUser(admin); err != nil {
		t.Fatal(err)
	}
	token, err := security.GenerateJWT(admin.ID, admin.Username, admin.DisplayName, admin.Role, cfg.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	articleHandler := NewArticleHandler(store, nil)
	secured := func(handler http.HandlerFunc) http.Handler {
		return middleware.OptionalAuthMiddleware(cfg.JWTSecret, middleware.RequireRole(models.RoleSuperAdmin)(handler))
	}
	call := func(method, path, body string, handler http.HandlerFunc) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, strings.ReplaceAll(path, " ", "%20"), strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if strings.Contains(path, "/article-categories/") {
			req.SetPathValue("name", strings.TrimPrefix(path, "/api/superadmin/article-categories/"))
		}
		res := httptest.NewRecorder()
		secured(handler).ServeHTTP(res, req)
		return res
	}
	const base = "/api/superadmin/article-categories"
	if got := call("POST", base, `{"name":"  Kategori Baru  "}`, articleHandler.CreateCategory); got.Code != http.StatusCreated || !strings.Contains(got.Body.String(), `"name":"Kategori Baru"`) {
		t.Fatalf("create: %d %s", got.Code, got.Body.String())
	}
	if got := call("POST", base, `{"name":"kategori baru"}`, articleHandler.CreateCategory); got.Code != http.StatusConflict {
		t.Fatalf("duplicate: %d %s", got.Code, got.Body.String())
	}
	articleBody := `{"category":"Kategori Baru","title":"Contoh","short_description":"Ringkas","content":"Isi","read_time_minutes":1}`
	if got := call("POST", "/api/superadmin/articles", strings.Replace(articleBody, "Kategori Baru", "Tidak Ada", 1), articleHandler.CreateArticle); got.Code != http.StatusBadRequest {
		t.Fatalf("unknown category for article: %d %s", got.Code, got.Body.String())
	}
	if got := call("POST", "/api/superadmin/articles", articleBody, articleHandler.CreateArticle); got.Code != http.StatusCreated {
		t.Fatalf("registered category for article: %d %s", got.Code, got.Body.String())
	}
	if got := call("GET", base, "", articleHandler.ListCategories); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"name":"Kategori Baru"`) {
		t.Fatalf("list: %d %s", got.Code, got.Body.String())
	}
	if got := call("GET", base+"/kategori baru", "", articleHandler.GetCategory); got.Code != http.StatusOK {
		t.Fatalf("get: %d %s", got.Code, got.Body.String())
	}
	article := &models.Article{Category: "Kategori Baru", Title: "Contoh", ShortDescription: "Ringkas", Content: "Isi", ReadTimeMinutes: 1}
	if err := store.CreateArticle(article); err != nil {
		t.Fatal(err)
	}
	if got := call("DELETE", base+"/Kategori Baru", "", articleHandler.DeleteCategory); got.Code != http.StatusConflict {
		t.Fatalf("delete in use: %d %s", got.Code, got.Body.String())
	}
	if got := call("PUT", base+"/Kategori Baru", `{"name":"Nama Baru"}`, articleHandler.UpdateCategory); got.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", got.Code, got.Body.String())
	}
	updated, err := store.GetArticle(article.ID)
	if err != nil || updated.Category != "Nama Baru" {
		t.Fatalf("article category after rename: %+v %v", updated, err)
	}
	if got := call("POST", base, `{"name":"Belum Ada"}`, articleHandler.CreateCategory); got.Code != http.StatusCreated {
		t.Fatalf("create empty category: %d %s", got.Code, got.Body.String())
	}
	if got := call("DELETE", base+"/Belum Ada", "", articleHandler.DeleteCategory); got.Code != http.StatusOK {
		t.Fatalf("delete unused category: %d %s", got.Code, got.Body.String())
	}
	if got := call("GET", base+"/Belum Ada", "", articleHandler.GetCategory); got.Code != http.StatusNotFound {
		t.Fatalf("get deleted category: %d %s", got.Code, got.Body.String())
	}
	if got := call("POST", base, `{"name":""}`, articleHandler.CreateCategory); got.Code != http.StatusBadRequest {
		t.Fatalf("invalid name: %d %s", got.Code, got.Body.String())
	}
	wrongRole, err := security.GenerateJWT(admin.ID, admin.Username, admin.DisplayName, models.RoleAdmin, cfg.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", base, nil)
	req.Header.Set("Authorization", "Bearer "+wrongRole)
	res := httptest.NewRecorder()
	secured(articleHandler.ListCategories).ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("wrong role: %d %s", res.Code, res.Body.String())
	}
	var payload struct {
		Data []models.ArticleCategory `json:"data"`
	}
	if err := json.Unmarshal(call("GET", base, "", articleHandler.ListCategories).Body.Bytes(), &payload); err != nil || len(payload.Data) == 0 {
		t.Fatalf("invalid list response: %+v %v", payload, err)
	}
}
