package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

type AuthHandler struct {
	store *database.Store
	cfg   *config.Config
}

func NewAuthHandler(store *database.Store, cfg *config.Config) *AuthHandler {
	return &AuthHandler{store: store, cfg: cfg}
}

// Register menangani pendaftaran akun pengguna baru (Pelapor / Saksi / Pengguna Kampus)
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Metode tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Username     string `json:"username"`
		Password     string `json:"password"`
		DisplayName  string `json:"display_name"`
		Email        string `json:"email"`
		Phone        string `json:"phone"`
		UniversityID string `json:"university_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Format permintaan tidak valid", http.StatusBadRequest)
		return
	}

	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	req.Password = strings.TrimSpace(req.Password)
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	req.Email = strings.TrimSpace(req.Email)
	req.Phone = strings.TrimSpace(req.Phone)
	req.UniversityID = strings.TrimSpace(req.UniversityID)

	if req.Username == "" || len(req.Username) < 3 {
		http.Error(w, "Username minimal 3 karakter", http.StatusBadRequest)
		return
	}
	if req.Password == "" || len(req.Password) < 6 {
		http.Error(w, "Password minimal 6 karakter", http.StatusBadRequest)
		return
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Username
	}
	if req.UniversityID != "" {
		if _, err := h.store.GetUniversityByID(req.UniversityID, true); err != nil {
			http.Error(w, "Universitas belum tersedia. Silakan pilih dari daftar universitas aktif.", http.StatusBadRequest)
			return
		}
	}

	// Cek ketersediaan username
	if _, err := h.store.GetUserByUsername(req.Username); err == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Username sudah digunakan, silakan gunakan username lain.",
		})
		return
	}

	// Hash password menggunakan bcrypt
	pwHash, err := security.HashPasswordBcrypt(req.Password)
	if err != nil {
		http.Error(w, "Gagal memproses keamanan kata sandi", http.StatusInternalServerError)
		return
	}

	newUser := &models.User{
		ID:           security.GenerateID("usr"),
		Username:     req.Username,
		DisplayName:  req.DisplayName,
		Email:        req.Email,
		Phone:        req.Phone,
		PasswordHash: pwHash,
		Role:         models.RolePelapor,
		UniversityID: req.UniversityID,
		IsActive:     true,
	}

	if err := h.store.CreateUser(newUser); err != nil {
		http.Error(w, "Gagal menyimpan akun pengguna: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Buat token JWT otomatis agar pengguna langsung login setelah registrasi
	token, err := security.GenerateJWT(newUser.ID, newUser.Username, newUser.DisplayName, newUser.Role, h.cfg.JWTSecret, 48*time.Hour)
	if err != nil {
		http.Error(w, "Akun berhasil dibuat namun gagal menghasilkan sesi login", http.StatusInternalServerError)
		return
	}

	h.store.AppendAuditLog(newUser.ID, newUser.DisplayName, newUser.Role, "REGISTER", "", "Pendaftaran akun baru")

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Pendaftaran akun Ruang Aman berhasil.",
		"token":   token,
		"user": map[string]interface{}{
			"id":            newUser.ID,
			"username":      newUser.Username,
			"display_name":  newUser.DisplayName,
			"role":          newUser.Role,
			"email":         newUser.Email,
			"phone":         newUser.Phone,
			"university_id": newUser.UniversityID,
		},
	})
}

// Login menangani autentikasi akun pengguna atau satgas
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Metode tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Format permintaan tidak valid", http.StatusBadRequest)
		return
	}

	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	user, err := h.store.GetUserByUsername(req.Username)
	if err != nil || !security.VerifyPassword(req.Password, user.PasswordHash) {
		http.Error(w, "Kredensial tidak valid", http.StatusUnauthorized)
		return
	}
	if !user.IsActive {
		http.Error(w, "Akun dinonaktifkan", http.StatusForbidden)
		return
	}

	token, err := security.GenerateJWT(user.ID, user.Username, user.DisplayName, user.Role, h.cfg.JWTSecret, 48*time.Hour)
	if err != nil {
		http.Error(w, "Gagal membuat sesi", http.StatusInternalServerError)
		return
	}

	h.store.AppendAuditLog(user.ID, user.DisplayName, user.Role, "LOGIN", "", "Pengguna berhasil masuk")

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"token":   token,
		"user": map[string]interface{}{
			"id":            user.ID,
			"username":      user.Username,
			"display_name":  user.DisplayName,
			"role":          user.Role,
			"university_id": user.UniversityID,
		},
	})
}

func (h *AuthHandler) UpdateUniversity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "Metode belum didukung. Silakan gunakan PUT untuk memperbarui universitas akun.", http.StatusMethodNotAllowed)
		return
	}
	claims := middleware.GetClaims(r)
	if claims == nil {
		http.Error(w, "Silakan login untuk memilih universitas akun.", http.StatusUnauthorized)
		return
	}
	user, err := h.store.GetUserByID(claims.UserID)
	if err != nil {
		http.Error(w, "Akun belum dapat ditemukan. Silakan login kembali.", http.StatusUnauthorized)
		return
	}
	if !user.IsActive {
		http.Error(w, "Akun sedang tidak aktif. Silakan hubungi pengelola jika Anda membutuhkan bantuan.", http.StatusForbidden)
		return
	}
	if user.Role != models.RolePelapor && user.Role != models.RoleSaksi {
		http.Error(w, "Pilihan universitas akun tersedia untuk akun pelapor atau saksi.", http.StatusForbidden)
		return
	}
	var req struct {
		UniversityID string `json:"university_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Data universitas belum dapat dibaca. Silakan periksa kembali.", http.StatusBadRequest)
		return
	}
	req.UniversityID = strings.TrimSpace(req.UniversityID)
	university, err := h.store.GetUniversityByID(req.UniversityID, true)
	if err != nil {
		http.Error(w, "Universitas belum tersedia. Silakan pilih dari daftar universitas aktif.", http.StatusBadRequest)
		return
	}
	if err := h.store.SetUserUniversity(user.ID, university.ID); err != nil {
		http.Error(w, "Pilihan universitas belum dapat disimpan. Silakan coba kembali.", http.StatusInternalServerError)
		return
	}
	user.UniversityID = university.ID
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true, "message": "Universitas akun berhasil diperbarui.",
		"university_id": user.UniversityID,
	})
}
