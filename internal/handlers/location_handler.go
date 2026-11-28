package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
)

type LocationHandler struct {
	store *database.Store
}

func NewLocationHandler(store *database.Store) *LocationHandler {
	return &LocationHandler{store: store}
}

func writeLocationError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"message": message,
	})
}

func validateCampusLocation(loc *models.CampusLocation) string {
	loc.Name = strings.TrimSpace(loc.Name)
	loc.Description = strings.TrimSpace(loc.Description)
	if loc.Name == "" {
		return "Nama lokasi kejadian masih perlu dilengkapi."
	}
	if loc.Radius < 0 {
		return "Radius lokasi kejadian tidak boleh kurang dari 0."
	}
	return ""
}

func (h *LocationHandler) requireUniversityAdmin(w http.ResponseWriter, r *http.Request) (*models.User, bool) {
	claims := middleware.GetClaims(r)
	if claims == nil {
		writeLocationError(w, http.StatusUnauthorized, "Silakan masuk dengan akun admin universitas terlebih dahulu.")
		return nil, false
	}
	user, err := h.store.GetUserByID(claims.UserID)
	if err != nil || user.Role != models.RoleAdmin || !user.IsActive || user.UniversityID == "" {
		writeLocationError(w, http.StatusForbidden, "Akun admin belum terhubung ke universitas aktif.")
		return nil, false
	}
	return user, true
}

// GetPublicLocations mengembalikan daftar lokasi kejadian resmi untuk universitas yang dipilih.
func (h *LocationHandler) GetPublicLocations(w http.ResponseWriter, r *http.Request) {
	universityID := strings.TrimSpace(r.URL.Query().Get("university_id"))
	if universityID == "" {
		writeLocationError(w, http.StatusBadRequest, "Pilih universitas terlebih dahulu agar daftar lokasi kejadian dapat ditampilkan.")
		return
	}
	if _, err := h.store.GetUniversityByID(universityID, true); err != nil {
		writeLocationError(w, http.StatusNotFound, "Universitas yang dipilih belum tersedia.")
		return
	}
	locations, err := h.store.GetCampusLocations(universityID)
	if err != nil {
		writeLocationError(w, http.StatusInternalServerError, "Daftar lokasi kejadian belum dapat dimuat. Silakan coba kembali.")
		return
	}
	params := parsePagination(r)
	pageItems, total, totalPages := paginateSlice(locations, params)
	response := paginationFields(params, total, totalPages)
	response["success"] = true
	response["data"] = pageItems
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

// GetUniversityLocations mengembalikan seluruh lokasi kejadian milik universitas admin.
func (h *LocationHandler) GetUniversityLocations(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	locations, err := h.store.GetCampusLocations(admin.UniversityID)
	if err != nil {
		writeLocationError(w, http.StatusInternalServerError, "Daftar lokasi kejadian belum dapat dimuat. Silakan coba kembali.")
		return
	}
	params := parsePagination(r)
	pageItems, total, totalPages := paginateSlice(locations, params)
	response := paginationFields(params, total, totalPages)
	response["success"] = true
	response["data"] = pageItems
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

// GetUniversityLocation mengembalikan detail satu lokasi kejadian milik universitas admin.
func (h *LocationHandler) GetUniversityLocation(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeLocationError(w, http.StatusBadRequest, "ID lokasi kejadian masih diperlukan.")
		return
	}
	location, err := h.store.GetCampusLocationByID(id)
	if err != nil || location.UniversityID != admin.UniversityID {
		writeLocationError(w, http.StatusNotFound, "Lokasi kejadian di universitas ini tidak ditemukan.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    location,
	})
}

// CreateUniversityLocation menambahkan lokasi kejadian baru untuk universitas admin.
func (h *LocationHandler) CreateUniversityLocation(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	var loc models.CampusLocation
	if err := json.NewDecoder(r.Body).Decode(&loc); err != nil {
		writeLocationError(w, http.StatusBadRequest, "Data lokasi kejadian belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	if loc.UniversityID != "" && strings.TrimSpace(loc.UniversityID) != admin.UniversityID {
		writeLocationError(w, http.StatusForbidden, "Lokasi kejadian hanya dapat ditambahkan untuk universitas akun admin.")
		return
	}
	loc.UniversityID = admin.UniversityID
	university, err := h.store.GetUniversityByID(admin.UniversityID, true)
	if err != nil {
		writeLocationError(w, http.StatusForbidden, "Universitas admin belum tersedia atau belum aktif.")
		return
	}
	if msg := validateCampusLocation(&loc); msg != "" {
		writeLocationError(w, http.StatusBadRequest, msg)
		return
	}
	if loc.Radius >= university.Radius {
		writeLocationError(w, http.StatusBadRequest, "Radius lokasi kejadian harus lebih kecil dari radius universitas.")
		return
	}
	if err := h.store.CreateCampusLocation(&loc); err != nil {
		writeLocationError(w, http.StatusInternalServerError, "Lokasi kejadian belum dapat ditambahkan. Silakan coba kembali.")
		return
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "CREATE_CAMPUS_LOCATION", "",
			"Menambahkan lokasi kejadian "+loc.Name+" di universitas "+admin.UniversityID)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Lokasi kejadian berhasil ditambahkan.",
		"data":    loc,
	})
}

// UpdateUniversityLocation memperbarui lokasi kejadian milik universitas admin.
func (h *LocationHandler) UpdateUniversityLocation(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeLocationError(w, http.StatusBadRequest, "ID lokasi kejadian masih diperlukan.")
		return
	}
	var loc models.CampusLocation
	if err := json.NewDecoder(r.Body).Decode(&loc); err != nil {
		writeLocationError(w, http.StatusBadRequest, "Perubahan lokasi kejadian belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	if loc.UniversityID != "" && strings.TrimSpace(loc.UniversityID) != admin.UniversityID {
		writeLocationError(w, http.StatusForbidden, "Lokasi kejadian tidak dapat dipindahkan ke universitas lain oleh admin kampus.")
		return
	}
	loc.ID = id
	university, err := h.store.GetUniversityByID(admin.UniversityID, true)
	if err != nil {
		writeLocationError(w, http.StatusForbidden, "Universitas admin belum tersedia atau belum aktif.")
		return
	}
	if msg := validateCampusLocation(&loc); msg != "" {
		writeLocationError(w, http.StatusBadRequest, msg)
		return
	}
	if loc.Radius >= university.Radius {
		writeLocationError(w, http.StatusBadRequest, "Radius lokasi kejadian harus lebih kecil dari radius universitas.")
		return
	}
	if err := h.store.UpdateCampusLocationForUniversity(&loc, admin.UniversityID); err != nil {
		writeLocationError(w, http.StatusNotFound, "Lokasi kejadian di universitas ini tidak ditemukan.")
		return
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "UPDATE_CAMPUS_LOCATION", "",
			"Memperbarui lokasi kejadian "+loc.Name+" di universitas "+admin.UniversityID)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Lokasi kejadian berhasil diperbarui.",
		"data":    loc,
	})
}

// DeleteUniversityLocation menghapus lokasi kejadian milik universitas admin.
func (h *LocationHandler) DeleteUniversityLocation(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeLocationError(w, http.StatusBadRequest, "ID lokasi kejadian masih diperlukan.")
		return
	}
	existing, err := h.store.GetCampusLocationByID(id)
	if err != nil || existing.UniversityID != admin.UniversityID {
		writeLocationError(w, http.StatusNotFound, "Lokasi kejadian di universitas ini tidak ditemukan.")
		return
	}
	if err := h.store.DeleteCampusLocationForUniversity(id, admin.UniversityID); err != nil {
		writeLocationError(w, http.StatusNotFound, "Lokasi kejadian di universitas ini tidak ditemukan.")
		return
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "DELETE_CAMPUS_LOCATION", "",
			"Menghapus lokasi kejadian "+existing.Name+" dari universitas "+admin.UniversityID)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Lokasi kejadian berhasil dihapus.",
	})
}

// GetSuperAdminLocations mengembalikan daftar lokasi kejadian (filter university_id opsional).
func (h *LocationHandler) GetSuperAdminLocations(w http.ResponseWriter, r *http.Request) {
	universityID := strings.TrimSpace(r.URL.Query().Get("university_id"))
	if universityID != "" {
		if _, err := h.store.GetUniversityByID(universityID, false); err != nil {
			writeLocationError(w, http.StatusNotFound, "Universitas yang dipilih tidak ditemukan.")
			return
		}
	}
	locations, err := h.store.GetCampusLocations(universityID)
	if err != nil {
		writeLocationError(w, http.StatusInternalServerError, "Daftar lokasi kejadian belum dapat dimuat. Silakan coba kembali.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    locations,
	})
}

// CreateSuperAdminLocation menambahkan lokasi kejadian untuk universitas aktif tertentu.
func (h *LocationHandler) CreateSuperAdminLocation(w http.ResponseWriter, r *http.Request) {
	var loc models.CampusLocation
	if err := json.NewDecoder(r.Body).Decode(&loc); err != nil {
		writeLocationError(w, http.StatusBadRequest, "Data lokasi kejadian belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	loc.UniversityID = strings.TrimSpace(loc.UniversityID)
	if loc.UniversityID == "" {
		writeLocationError(w, http.StatusBadRequest, "Pilih universitas untuk lokasi kejadian ini.")
		return
	}
	if _, err := h.store.GetUniversityByID(loc.UniversityID, true); err != nil {
		writeLocationError(w, http.StatusBadRequest, "Universitas belum tersedia. Silakan pilih universitas aktif.")
		return
	}
	if msg := validateCampusLocation(&loc); msg != "" {
		writeLocationError(w, http.StatusBadRequest, msg)
		return
	}
	if err := h.store.CreateCampusLocation(&loc); err != nil {
		writeLocationError(w, http.StatusInternalServerError, "Lokasi kejadian belum dapat ditambahkan. Silakan coba kembali.")
		return
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "CREATE_CAMPUS_LOCATION", "",
			"Menambahkan lokasi kejadian: "+loc.Name)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Lokasi kejadian berhasil ditambahkan.",
		"data":    loc,
	})
}

// UpdateSuperAdminLocation memperbarui lokasi kejadian lintas universitas.
func (h *LocationHandler) UpdateSuperAdminLocation(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeLocationError(w, http.StatusBadRequest, "ID lokasi kejadian masih diperlukan.")
		return
	}
	existing, err := h.store.GetCampusLocationByID(id)
	if err != nil {
		writeLocationError(w, http.StatusNotFound, "Lokasi kejadian yang akan diperbarui tidak ditemukan.")
		return
	}
	var loc models.CampusLocation
	if err := json.NewDecoder(r.Body).Decode(&loc); err != nil {
		writeLocationError(w, http.StatusBadRequest, "Perubahan lokasi kejadian belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	if msg := validateCampusLocation(&loc); msg != "" {
		writeLocationError(w, http.StatusBadRequest, msg)
		return
	}
	loc.ID = id
	loc.UniversityID = strings.TrimSpace(loc.UniversityID)
	if loc.UniversityID == "" {
		loc.UniversityID = existing.UniversityID
	}
	if _, err := h.store.GetUniversityByID(loc.UniversityID, true); err != nil {
		writeLocationError(w, http.StatusBadRequest, "Universitas belum tersedia. Silakan pilih universitas aktif.")
		return
	}
	if err := h.store.UpdateCampusLocation(&loc); err != nil {
		writeLocationError(w, http.StatusNotFound, "Lokasi kejadian yang akan diperbarui tidak ditemukan.")
		return
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "UPDATE_CAMPUS_LOCATION", "",
			"Memperbarui lokasi kejadian: "+loc.Name)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Lokasi kejadian berhasil diperbarui.",
		"data":    loc,
	})
}

// DeleteSuperAdminLocation menghapus lokasi kejadian lintas universitas.
func (h *LocationHandler) DeleteSuperAdminLocation(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeLocationError(w, http.StatusBadRequest, "ID lokasi kejadian masih diperlukan.")
		return
	}
	existing, err := h.store.GetCampusLocationByID(id)
	if err != nil {
		writeLocationError(w, http.StatusNotFound, "Lokasi kejadian yang akan dihapus tidak ditemukan.")
		return
	}
	if err := h.store.DeleteCampusLocation(id); err != nil {
		writeLocationError(w, http.StatusNotFound, "Lokasi kejadian yang akan dihapus tidak ditemukan.")
		return
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "DELETE_CAMPUS_LOCATION", "",
			"Menghapus lokasi kejadian: "+existing.Name)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Lokasi kejadian berhasil dihapus.",
	})
}
