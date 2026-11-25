package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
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

func writeAdminError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"message": message,
	})
}

func isValidUserRole(role string) bool {
	switch role {
	case models.RolePelapor, models.RoleSaksi, models.RoleSatgas, models.RoleSuperAdmin:
		return true
	default:
		return false
	}
}

// CreateUser menambahkan akun pengguna baru (Satgas, Super Admin, Pelapor, atau Saksi) oleh Super Admin.
func (h *AdminHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username     string `json:"username"`
		Password     string `json:"password"`
		DisplayName  string `json:"display_name"`
		Role         string `json:"role"`
		Email        string `json:"email"`
		Phone        string `json:"phone"`
		Unit         string `json:"unit"`
		UniversityID string `json:"university_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAdminError(w, http.StatusBadRequest, "Data pengguna belum dapat dibaca. Silakan periksa kembali.")
		return
	}

	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	req.Password = strings.TrimSpace(req.Password)
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	req.Role = strings.ToLower(strings.TrimSpace(req.Role))
	req.Email = strings.TrimSpace(req.Email)
	req.Phone = strings.TrimSpace(req.Phone)
	req.Unit = strings.TrimSpace(req.Unit)
	req.UniversityID = strings.TrimSpace(req.UniversityID)

	if !isValidUserRole(req.Role) {
		writeAdminError(w, http.StatusBadRequest, "Peran pengguna tidak valid. Pilih pelapor, saksi, satgas, atau super_admin.")
		return
	}
	if len(req.Username) < 3 {
		writeAdminError(w, http.StatusBadRequest, "Username minimal 3 karakter.")
		return
	}
	if len(req.Password) < 6 {
		writeAdminError(w, http.StatusBadRequest, "Kata sandi awal minimal 6 karakter.")
		return
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Username
	}
	if req.Role == models.RoleSatgas && req.UniversityID == "" {
		writeAdminError(w, http.StatusBadRequest, "Pilih universitas afiliasi untuk akun Satgas.")
		return
	}
	if req.UniversityID != "" {
		if _, err := h.store.GetUniversityByID(req.UniversityID, true); err != nil {
			writeAdminError(w, http.StatusBadRequest, "Universitas belum tersedia. Silakan pilih universitas aktif.")
			return
		}
	}

	if _, err := h.store.GetUserByUsername(req.Username); err == nil {
		writeAdminError(w, http.StatusConflict, "Username sudah digunakan, silakan gunakan username lain.")
		return
	}

	pwHash, err := security.HashPasswordBcrypt(req.Password)
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Gagal memproses keamanan kata sandi.")
		return
	}

	newUser := &models.User{
		ID:           security.GenerateID("usr"),
		Username:     req.Username,
		DisplayName:  req.DisplayName,
		Email:        req.Email,
		Phone:        req.Phone,
		PasswordHash: pwHash,
		Role:         req.Role,
		Unit:         req.Unit,
		UniversityID: req.UniversityID,
		IsActive:     true,
	}

	if err := h.store.CreateUser(newUser); err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Pengguna baru belum dapat disimpan. Silakan coba kembali.")
		return
	}

	if claims := middleware.GetClaims(r); claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "CREATE_USER", "", "Menambahkan akun "+newUser.Username+" ("+newUser.Role+")")
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Pengguna baru berhasil ditambahkan.",
		"data":    newUser,
	})
}

func (h *AdminHandler) SetSatgasUniversity(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.PathValue("id"))
	if userID == "" {
		writeAdminError(w, http.StatusBadRequest, "ID akun Satgas masih diperlukan.")
		return
	}
	var req struct {
		UniversityID string `json:"university_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAdminError(w, http.StatusBadRequest, "Pilihan universitas belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	req.UniversityID = strings.TrimSpace(req.UniversityID)
	user, err := h.store.GetUserByID(userID)
	if err != nil {
		writeAdminError(w, http.StatusNotFound, "Akun yang akan diperbarui tidak ditemukan.")
		return
	}
	if user.Role != models.RoleSatgas {
		writeAdminError(w, http.StatusBadRequest, "Afiliasi universitas hanya dapat diatur untuk akun Satgas.")
		return
	}
	university, err := h.store.GetUniversityByID(req.UniversityID, true)
	if err != nil {
		writeAdminError(w, http.StatusBadRequest, "Universitas belum tersedia. Silakan pilih universitas aktif.")
		return
	}
	if err := h.store.SetUserUniversity(userID, university.ID); err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Afiliasi Satgas belum dapat diperbarui. Silakan coba kembali.")
		return
	}
	if claims := middleware.GetClaims(r); claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "SET_SATGAS_UNIVERSITY", "", "Mengatur afiliasi universitas untuk akun "+userID)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true, "university_id": university.ID,
	})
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
