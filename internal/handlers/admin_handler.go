package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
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

func validateDirectoryItem(item *models.HelpDirectoryItem) string {
	item.Name = strings.TrimSpace(item.Name)
	item.Category = strings.TrimSpace(item.Category)
	item.CityOrUnit = strings.TrimSpace(item.CityOrUnit)
	item.Phone = strings.TrimSpace(item.Phone)
	item.Whatsapp = strings.TrimSpace(item.Whatsapp)
	item.ServiceHour = strings.TrimSpace(item.ServiceHour)
	item.Description = strings.TrimSpace(item.Description)
	if item.Name == "" {
		return "Nama layanan masih perlu dilengkapi."
	}
	if item.Category == "" {
		return "Jenis layanan masih perlu dipilih."
	}
	if item.Phone == "" && item.Whatsapp == "" {
		return "Tambahkan nomor telepon atau WhatsApp agar layanan dapat dihubungi."
	}
	return ""
}

func writeDirectoryError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"message": message,
	})
}

func (h *AdminHandler) CreateDirectoryItem(w http.ResponseWriter, r *http.Request) {
	var item models.HelpDirectoryItem
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		writeDirectoryError(w, http.StatusBadRequest, "Data layanan belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	if message := validateDirectoryItem(&item); message != "" {
		writeDirectoryError(w, http.StatusBadRequest, message)
		return
	}
	if err := h.store.CreateHelpDirectoryItem(&item); err != nil {
		writeDirectoryError(w, http.StatusInternalServerError, "Layanan belum dapat ditambahkan. Silakan coba kembali.")
		return
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "CREATE_DIRECTORY_ITEM", "", "Menambahkan layanan: "+item.Name)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Layanan bantuan berhasil ditambahkan.",
		"data":    item,
	})
}

func (h *AdminHandler) UpdateDirectoryItem(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var item models.HelpDirectoryItem
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		writeDirectoryError(w, http.StatusBadRequest, "Perubahan layanan belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	if message := validateDirectoryItem(&item); message != "" {
		writeDirectoryError(w, http.StatusBadRequest, message)
		return
	}
	item.ID = id
	if err := h.store.UpdateHelpDirectoryItem(&item); err != nil {
		writeDirectoryError(w, http.StatusNotFound, "Layanan bantuan yang akan diperbarui tidak ditemukan.")
		return
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "UPDATE_DIRECTORY_ITEM", "", "Memperbarui layanan: "+item.Name)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Layanan bantuan berhasil diperbarui.",
		"data":    item,
	})
}

func (h *AdminHandler) DeleteDirectoryItem(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if strings.TrimSpace(id) == "" {
		writeDirectoryError(w, http.StatusBadRequest, "ID layanan masih diperlukan.")
		return
	}
	items, _ := h.store.GetHelpDirectory()
	title := id
	for _, item := range items {
		if item.ID == id {
			title = item.Name
			break
		}
	}
	if err := h.store.DeleteHelpDirectoryItem(id); err != nil {
		writeDirectoryError(w, http.StatusNotFound, "Layanan bantuan yang akan dihapus tidak ditemukan.")
		return
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "DELETE_DIRECTORY_ITEM", "", "Menghapus layanan: "+title)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Layanan bantuan berhasil dihapus.",
	})
}
