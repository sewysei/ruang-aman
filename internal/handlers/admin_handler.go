package handlers

import (
	"encoding/json"
	"net/http"

	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
)

type AdminHandler struct {
	store *database.Store
}

func NewAdminHandler(store *database.Store) *AdminHandler {
	return &AdminHandler{store: store}
}

// GetUsers Mengambil data personil/admin satgas (Manajemen Akun)
func (h *AdminHandler) GetUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.store.GetAllUsers()
	if err != nil {
		http.Error(w, "Gagal mengambil data", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": users})
}

// ToggleUser mengaktifkan / menonaktifkan akun satgas
func (h *AdminHandler) ToggleUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID string `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid data", http.StatusBadRequest)
		return
	}

	isActive, err := h.store.ToggleUserActive(req.UserID)
	if err != nil {
		http.Error(w, "Gagal mengubah status", http.StatusInternalServerError)
		return
	}

	claims := middleware.GetClaims(r)
	statusStr := "dinonaktifkan"
	if isActive {
		statusStr = "diaktifkan"
	}
	h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "TOGGLE_USER_STATUS", "", "Akun "+req.UserID+" "+statusStr)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "is_active": isActive})
}

// GetStats mengambil laporan analitik universitas agregat
func (h *AdminHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.store.GetAdminStats()
	if err != nil {
		http.Error(w, "Gagal mengambil statistik", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": stats})
}
