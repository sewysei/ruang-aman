package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/security"
)

type AuthHandler struct {
	store *database.Store
	cfg   *config.Config
}

func NewAuthHandler(store *database.Store, cfg *config.Config) *AuthHandler {
	return &AuthHandler{store: store, cfg: cfg}
}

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
		"token": token,
		"user": map[string]interface{}{
			"id":           user.ID,
			"username":     user.Username,
			"display_name": user.DisplayName,
			"role":         user.Role,
		},
	})
}
