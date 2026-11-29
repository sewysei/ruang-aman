package handlers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ruangaman/internal/app"
	"ruangaman/internal/models"
)

func TestRegisterRequiredValidations(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", "test-secret-auth-suite")
	t.Setenv("SMTP_HOST", "")

	application, err := app.New()
	if err != nil {
		t.Fatalf("gagal inisialisasi app: %v", err)
	}

	// Buat universitas aktif untuk pengujian
	uni := &models.University{Name: "Universitas Registrasi Test", IsActive: true}
	if err := application.Store.CreateUniversity(uni); err != nil {
		t.Fatalf("gagal membuat universitas: %v", err)
	}

	type registerTestCase struct {
		name           string
		body           map[string]interface{}
		expectedStatus int
		expectedMsg    string
	}

	cases := []registerTestCase{
		{
			name: "Username kosong",
			body: map[string]interface{}{
				"username":      "",
				"password":      "rahasia123",
				"display_name":  "Mawar",
				"email":         "mawar@example.com",
				"phone":         "081234567890",
				"university_id": uni.ID,
			},
			expectedStatus: http.StatusBadRequest,
			expectedMsg:    "Username wajib diisi.",
		},
		{
			name: "Username kurang dari 3 karakter",
			body: map[string]interface{}{
				"username":      "ab",
				"password":      "rahasia123",
				"display_name":  "Mawar",
				"email":         "mawar@example.com",
				"phone":         "081234567890",
				"university_id": uni.ID,
			},
			expectedStatus: http.StatusBadRequest,
			expectedMsg:    "Username minimal 3 karakter.",
		},
		{
			name: "Password kosong",
			body: map[string]interface{}{
				"username":      "mawar_aman",
				"password":      "",
				"display_name":  "Mawar",
				"email":         "mawar@example.com",
				"phone":         "081234567890",
				"university_id": uni.ID,
			},
			expectedStatus: http.StatusBadRequest,
			expectedMsg:    "Kata sandi (password) wajib diisi.",
		},
		{
			name: "Password kurang dari 6 karakter",
			body: map[string]interface{}{
				"username":      "mawar_aman",
				"password":      "12345",
				"display_name":  "Mawar",
				"email":         "mawar@example.com",
				"phone":         "081234567890",
				"university_id": uni.ID,
			},
			expectedStatus: http.StatusBadRequest,
			expectedMsg:    "Kata sandi minimal 6 karakter.",
		},
		{
			name: "Display name kosong",
			body: map[string]interface{}{
				"username":      "mawar_aman",
				"password":      "rahasia123",
				"display_name":  "",
				"email":         "mawar@example.com",
				"phone":         "081234567890",
				"university_id": uni.ID,
			},
			expectedStatus: http.StatusBadRequest,
			expectedMsg:    "Nama tampilan (display_name) wajib diisi.",
		},
		{
			name: "Email kosong",
			body: map[string]interface{}{
				"username":      "mawar_aman",
				"password":      "rahasia123",
				"display_name":  "Mawar",
				"email":         "",
				"phone":         "081234567890",
				"university_id": uni.ID,
			},
			expectedStatus: http.StatusBadRequest,
			expectedMsg:    "Alamat email wajib diisi.",
		},
		{
			name: "Format email tidak valid",
			body: map[string]interface{}{
				"username":      "mawar_aman",
				"password":      "rahasia123",
				"display_name":  "Mawar",
				"email":         "bukan-email",
				"phone":         "081234567890",
				"university_id": uni.ID,
			},
			expectedStatus: http.StatusBadRequest,
			expectedMsg:    "Format alamat email belum sesuai. Silakan periksa kembali.",
		},
		{
			name: "Phone kosong",
			body: map[string]interface{}{
				"username":      "mawar_aman",
				"password":      "rahasia123",
				"display_name":  "Mawar",
				"email":         "mawar@example.com",
				"phone":         "",
				"university_id": uni.ID,
			},
			expectedStatus: http.StatusBadRequest,
			expectedMsg:    "Nomor telepon/kontak wajib diisi.",
		},
		{
			name: "Phone kurang dari 8 karakter",
			body: map[string]interface{}{
				"username":      "mawar_aman",
				"password":      "rahasia123",
				"display_name":  "Mawar",
				"email":         "mawar@example.com",
				"phone":         "0812",
				"university_id": uni.ID,
			},
			expectedStatus: http.StatusBadRequest,
			expectedMsg:    "Nomor telepon harus antara 8 hingga 20 karakter.",
		},
		{
			name: "University ID kosong",
			body: map[string]interface{}{
				"username":      "mawar_aman",
				"password":      "rahasia123",
				"display_name":  "Mawar",
				"email":         "mawar@example.com",
				"phone":         "081234567890",
				"university_id": "",
			},
			expectedStatus: http.StatusBadRequest,
			expectedMsg:    "Pilih universitas terlebih dahulu.",
		},
		{
			name: "University ID tidak dikenal",
			body: map[string]interface{}{
				"username":      "mawar_aman",
				"password":      "rahasia123",
				"display_name":  "Mawar",
				"email":         "mawar@example.com",
				"phone":         "081234567890",
				"university_id": "uni_unknown",
			},
			expectedStatus: http.StatusBadRequest,
			expectedMsg:    "Universitas belum tersedia. Silakan pilih dari daftar universitas aktif.",
		},
		{
			name: "Berhasil registrasi lengkap",
			body: map[string]interface{}{
				"username":      "mawar_sukses",
				"password":      "rahasia123",
				"display_name":  "Mawar Harum",
				"email":         "mawar.harum@example.com",
				"phone":         "081234567890",
				"university_id": uni.ID,
			},
			expectedStatus: http.StatusCreated,
			expectedMsg:    "Akun tersimpan, tetapi tautan verifikasi belum dapat dikirim. Silakan coba kirim ulang melalui endpoint verifikasi email. Anda tetap dapat melapor tanpa login.",
		},
		{
			name: "Username duplikat",
			body: map[string]interface{}{
				"username":      "mawar_sukses",
				"password":      "rahasia123",
				"display_name":  "Mawar Harum",
				"email":         "mawar.harum2@example.com",
				"phone":         "081234567890",
				"university_id": uni.ID,
			},
			expectedStatus: http.StatusConflict,
			expectedMsg:    "Username sudah digunakan, silakan gunakan username lain.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			jsonBytes, _ := json.Marshal(tc.body)
			req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(jsonBytes))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			application.Handler.ServeHTTP(rec, req)

			if rec.Code != tc.expectedStatus {
				t.Fatalf("expected status %d, got %d. Body: %s", tc.expectedStatus, rec.Code, rec.Body.String())
			}

			var resp struct {
				Success bool   `json:"success"`
				Message string `json:"message"`
				Token   string `json:"token"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &resp)
			if tc.expectedMsg != "" && resp.Message != tc.expectedMsg {
				t.Fatalf("expected message %q, got %q", tc.expectedMsg, resp.Message)
			}
			if tc.expectedStatus == http.StatusCreated && resp.Token != "" {
				t.Fatalf("registration must not create a login token")
			}
		})
	}
}
