package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

func TestRoleNamespacesEnforceUniversityAdminAndSuperAdmin(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", "role-namespace-test-secret")

	instance, err := New()
	if err != nil {
		t.Fatal(err)
	}
	universities, err := instance.Store.ListUniversities(true)
	if err != nil || len(universities) == 0 {
		t.Fatalf("expected seeded university, got %d: %v", len(universities), err)
	}
	admin := &models.User{
		Username: "namespace_admin", DisplayName: "Campus Admin",
		Role: models.RoleAdmin, UniversityID: universities[0].ID, IsActive: true,
	}
	if err := instance.Store.CreateUser(admin); err != nil {
		t.Fatal(err)
	}
	superAdmin := &models.User{
		Username: "namespace_superadmin", DisplayName: "Super Admin",
		Role: models.RoleSuperAdmin, IsActive: true,
	}
	if err := instance.Store.CreateUser(superAdmin); err != nil {
		t.Fatal(err)
	}
	adminToken, err := security.GenerateJWT(admin.ID, admin.Username, admin.DisplayName, admin.Role, instance.Config.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	superAdminToken, err := security.GenerateJWT(superAdmin.ID, superAdmin.Username, superAdmin.DisplayName, superAdmin.Role, instance.Config.JWTSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		path       string
		token      string
		statusCode int
	}{
		{name: "admin can access campus satgas", path: "/api/admin/satgas", token: adminToken, statusCode: http.StatusOK},
		{name: "admin cannot access superadmin", path: "/api/superadmin/users", token: adminToken, statusCode: http.StatusForbidden},
		{name: "superadmin can access superadmin namespace", path: "/api/superadmin/users", token: superAdminToken, statusCode: http.StatusOK},
		{name: "superadmin cannot access admin namespace", path: "/api/admin/satgas", token: superAdminToken, statusCode: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			request.Header.Set("Authorization", "Bearer "+test.token)
			response := httptest.NewRecorder()
			instance.Handler.ServeHTTP(response, request)
			if response.Code != test.statusCode {
				t.Fatalf("expected status %d, got %d: %s", test.statusCode, response.Code, response.Body.String())
			}
		})
	}
}
