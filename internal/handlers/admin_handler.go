package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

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

// GetUsers mengambil data personil/admin (Manajemen Akun).
// Nilai path setelah /users dapat berupa user ID untuk detail satu akun
// atau university ID untuk mempertahankan filter daftar berdasarkan universitas.
func (h *AdminHandler) GetUsers(w http.ResponseWriter, r *http.Request) {
	pathID := strings.TrimSpace(r.PathValue("id"))
	if pathID != "" {
		if user, err := h.store.GetUserByID(pathID); err == nil {
			user.PasswordHash = ""
			user.HistoryLockPINHash = ""
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": user})
			return
		}
	}

	universityID := pathID
	users, err := h.store.GetAllUsers()
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Daftar pengguna belum dapat dimuat. Silakan coba kembali.")
		return
	}
	if universityID != "" {
		if _, err := h.store.GetUniversityByID(universityID, false); err != nil {
			writeAdminError(w, http.StatusNotFound, "Universitas yang dipilih tidak ditemukan.")
			return
		}
		filtered := make([]models.User, 0)
		for _, user := range users {
			if user.UniversityID == universityID {
				filtered = append(filtered, user)
			}
		}
		users = filtered
	}
	params := parsePagination(r)
	pageItems, total, totalPages := paginateSlice(users, params)
	response := paginationFields(params, total, totalPages)
	response["success"] = true
	response["data"] = pageItems
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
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
	case models.RoleAdmin:
		return true
	default:
		return false
	}
}

// CreateUser menambahkan akun pengguna baru oleh Super Admin.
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
		writeAdminError(w, http.StatusBadRequest, "Peran pengguna belum sesuai. Silakan pilih pelapor, saksi, Satgas, admin, atau Super Admin.")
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
		IsActive:     req.Role != models.RoleAdmin || req.UniversityID != "",
	}

	if err := h.store.CreateUser(newUser); err != nil {
		if errors.Is(err, database.ErrUniversityAdminAlreadyAssigned) {
			writeAdminError(w, http.StatusConflict, "Universitas tersebut sudah memiliki 2 admin aktif. Nonaktifkan salah satu admin terlebih dahulu untuk menambahkan akun baru.")
			return
		}
		if errors.Is(err, database.ErrUsernameAlreadyExists) {
			writeAdminError(w, http.StatusConflict, "Username sudah digunakan, silakan gunakan username lain.")
			return
		}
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

func (h *AdminHandler) SetUniversityAdmin(w http.ResponseWriter, r *http.Request) {
	universityID := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		UserID string `json:"user_id"`
	}
	if universityID == "" || json.NewDecoder(r.Body).Decode(&req) != nil || strings.TrimSpace(req.UserID) == "" {
		writeAdminError(w, http.StatusBadRequest, "Pilih akun admin untuk universitas ini.")
		return
	}
	if err := h.store.AssignUniversityAdmin(strings.TrimSpace(req.UserID), universityID); err != nil {
		switch {
		case errors.Is(err, database.ErrUniversityNotFound):
			writeAdminError(w, http.StatusNotFound, "Universitas belum tersedia.")
		case errors.Is(err, database.ErrUserNotEligibleForUniversityAdmin):
			writeAdminError(w, http.StatusBadRequest, "Akun yang dipilih belum dapat ditetapkan sebagai admin universitas.")
		case errors.Is(err, database.ErrUniversityAdminAlreadyAssigned):
			writeAdminError(w, http.StatusConflict, "Universitas tersebut sudah memiliki 2 admin aktif. Nonaktifkan salah satu admin terlebih dahulu.")
		case errors.Is(err, database.ErrUsernameAlreadyExists):
			writeAdminError(w, http.StatusConflict, "Akun tersebut tidak dapat ditetapkan sebagai admin.")
		default:
			writeAdminError(w, http.StatusInternalServerError, "Penetapan admin belum dapat diselesaikan. Silakan coba kembali.")
		}
		return
	}
	if claims := middleware.GetClaims(r); claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "SET_UNIVERSITY_ADMIN", "",
			"Menetapkan admin untuk universitas "+universityID)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true, "message": "Admin universitas berhasil ditetapkan.",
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

// ToggleUser mengaktifkan / menonaktifkan akun satgas atau admin universitas
func (h *AdminHandler) ToggleUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID string `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAdminError(w, http.StatusBadRequest, "Permintaan perubahan akun belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	user, err := h.store.GetUserByID(strings.TrimSpace(req.UserID))
	if err != nil {
		writeAdminError(w, http.StatusNotFound, "Akun yang dipilih tidak ditemukan.")
		return
	}
	if user.Role == models.RoleSuperAdmin {
		writeAdminError(w, http.StatusBadRequest, "Akun Super Admin tidak dapat dinonaktifkan melalui endpoint ini.")
		return
	}

	isActive, err := h.store.ToggleUserActive(req.UserID)
	if err != nil {
		switch {
		case errors.Is(err, database.ErrUniversityAdminReplacementRequired):
			writeAdminError(w, http.StatusConflict, "Universitas harus memiliki minimal 1 admin aktif. Tambahkan admin baru terlebih dahulu sebelum menonaktifkan akun ini.")
		case errors.Is(err, database.ErrUniversityAdminAlreadyAssigned):
			writeAdminError(w, http.StatusConflict, "Universitas tersebut sudah memiliki 2 admin aktif. Nonaktifkan salah satu admin terlebih dahulu sebelum mengaktifkan akun ini.")
		default:
			writeAdminError(w, http.StatusInternalServerError, "Status akun belum dapat diperbarui. Silakan coba kembali.")
		}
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

// GetStats mengambil statistik global dan statistik per universitas untuk Super Admin.
func (h *AdminHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	globalStats, err := h.store.GetAdminStats()
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Statistik belum dapat dimuat. Silakan coba kembali.")
		return
	}
	universities, err := h.store.ListUniversities(false)
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Daftar universitas untuk statistik belum dapat dimuat. Silakan coba kembali.")
		return
	}

	perUniversity := make([]map[string]interface{}, 0, len(universities))
	for _, university := range universities {
		stats, err := h.store.GetUniversityStats(university.ID)
		if err != nil {
			writeAdminError(w, http.StatusInternalServerError, "Statistik salah satu universitas belum dapat dimuat. Silakan coba kembali.")
			return
		}
		perUniversity = append(perUniversity, map[string]interface{}{
			"university_id": university.ID,
			"university": map[string]interface{}{
				"id":        university.ID,
				"name":      university.Name,
				"is_active": university.IsActive,
				"city":      university.City,
				"province":  university.Province,
			},
			"stats": stats,
		})
	}

	responseData := make(map[string]interface{}, len(globalStats)+1)
	for key, value := range globalStats {
		responseData[key] = value
	}
	responseData["per_university"] = perUniversity

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    responseData,
	})
}

// GetUniversityStats mengambil statistik yang dibatasi pada universitas admin.
func (h *AdminHandler) GetUniversityStats(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	stats, err := h.store.GetUniversityStats(admin.UniversityID)
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Statistik universitas belum dapat dimuat. Silakan coba kembali.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":       true,
		"university_id": admin.UniversityID,
		"data":          stats,
	})
}

func (h *AdminHandler) requireUniversityAdmin(w http.ResponseWriter, r *http.Request) (*models.User, bool) {
	claims := middleware.GetClaims(r)
	if claims == nil {
		writeAdminError(w, http.StatusUnauthorized, "Sesi tidak ditemukan. Silakan masuk kembali.")
		return nil, false
	}
	user, err := h.store.GetUserByID(claims.UserID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeAdminError(w, http.StatusServiceUnavailable, "Layanan sedang mengalami kendala. Silakan coba kembali.")
		return nil, false
	}
	if err != nil || !user.IsActive || user.Role != models.RoleAdmin || user.UniversityID == "" {
		writeAdminError(w, http.StatusForbidden, "Akun ini belum memiliki akses admin universitas yang aktif.")
		return nil, false
	}
	if _, err := h.store.GetUniversityByID(user.UniversityID, true); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			writeAdminError(w, http.StatusServiceUnavailable, "Layanan sedang mengalami kendala. Silakan coba kembali.")
			return nil, false
		}
		writeAdminError(w, http.StatusForbidden, "Universitas akun ini belum aktif.")
		return nil, false
	}
	return user, true
}

// GetUniversity mengembalikan data profil universitas milik admin yang sedang terautentikasi.
// Jika parameter {id} pada URL diberikan (/api/admin/universities/{id}), sistem memvalidasi bahwa
// ID tersebut sesuai dengan afiliasi universitas admin di JWT untuk mencegah akses lintas universitas.
func (h *AdminHandler) GetUniversity(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}

	targetID := strings.TrimSpace(r.PathValue("id"))
	if targetID != "" && targetID != admin.UniversityID {
		writeAdminError(w, http.StatusForbidden, "Admin universitas hanya berhak mengakses informasi universitasnya sendiri.")
		return
	}

	university, err := h.store.GetUniversityByID(admin.UniversityID, false)
	if err != nil {
		writeAdminError(w, http.StatusNotFound, "Data universitas tidak ditemukan.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    university,
	})
}

// GetUniversityUsers mengembalikan akun yang terafiliasi pada universitas admin.
func (h *AdminHandler) GetUniversityUsers(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	users, err := h.store.GetAllUsers()
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Daftar pengguna universitas belum dapat dimuat. Silakan coba kembali.")
		return
	}
	filtered := make([]models.User, 0)
	for _, user := range users {
		if user.UniversityID == admin.UniversityID {
			filtered = append(filtered, user)
		}
	}
	params := parsePagination(r)
	pageItems, total, totalPages := paginateSlice(filtered, params)
	response := paginationFields(params, total, totalPages)
	response["success"] = true
	response["data"] = pageItems
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func (h *AdminHandler) GetUniversitySatgas(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	users, err := h.store.GetSatgasForUniversity(admin.UniversityID)
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Daftar Satgas belum dapat dimuat. Silakan coba kembali.")
		return
	}
	locations, err := h.store.GetCampusLocations(admin.UniversityID)
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Daftar lokasi Satgas belum dapat dimuat. Silakan coba kembali.")
		return
	}
	names := make(map[string]string, len(locations))
	for _, location := range locations {
		names[location.ID] = location.Name
	}
	data := make([]struct {
		models.User
		LocationName string `json:"location_name"`
	}, 0, len(users))
	for _, user := range users {
		data = append(data, struct {
			models.User
			LocationName string `json:"location_name"`
		}{user, names[user.LocationID]})
	}
	params := parsePagination(r)
	pageItems, total, totalPages := paginateSlice(data, params)
	response := paginationFields(params, total, totalPages)
	response["success"] = true
	response["data"] = pageItems
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func (h *AdminHandler) CreateUniversitySatgas(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	var req struct {
		Username     string `json:"username"`
		Password     string `json:"password"`
		DisplayName  string `json:"display_name"`
		Email        string `json:"email"`
		Phone        string `json:"phone"`
		LocationID   string `json:"location_id"`
		UniversityID string `json:"university_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAdminError(w, http.StatusBadRequest, "Data Satgas belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	req.Password = strings.TrimSpace(req.Password)
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	req.Email = strings.TrimSpace(req.Email)
	req.Phone = strings.TrimSpace(req.Phone)
	req.LocationID = strings.TrimSpace(req.LocationID)
	if req.UniversityID != "" && req.UniversityID != admin.UniversityID {
		writeAdminError(w, http.StatusForbidden, "Akun admin hanya dapat mengelola Satgas di universitasnya sendiri.")
		return
	}
	if len(req.Username) < 3 || len(req.Password) < 6 {
		writeAdminError(w, http.StatusBadRequest, "Username minimal 3 karakter dan kata sandi minimal 6 karakter.")
		return
	}
	if req.LocationID == "" {
		writeAdminError(w, http.StatusBadRequest, "Pilih lokasi penugasan Satgas dari lokasi yang tersedia di universitas ini.")
		return
	}
	location, err := h.store.GetCampusLocationByID(req.LocationID)
	if err != nil {
		writeAdminError(w, http.StatusBadRequest, "Lokasi penugasan belum tersedia. Silakan pilih lokasi dari daftar universitas ini.")
		return
	}
	if location.UniversityID != admin.UniversityID {
		writeAdminError(w, http.StatusForbidden, "Lokasi penugasan hanya dapat dipilih dari universitas admin.")
		return
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Username
	}
	passwordHash, err := security.HashPasswordBcrypt(req.Password)
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Kata sandi belum dapat diamankan. Silakan coba kembali.")
		return
	}
	user := &models.User{
		ID: security.GenerateID("usr"), Username: req.Username, DisplayName: req.DisplayName,
		Email: req.Email, Phone: req.Phone, PasswordHash: passwordHash, Role: models.RoleSatgas,
		LocationID: req.LocationID, UniversityID: admin.UniversityID, IsActive: true,
	}
	if err := h.store.CreateUser(user); err != nil {
		if errors.Is(err, database.ErrUsernameAlreadyExists) {
			writeAdminError(w, http.StatusConflict, "Username sudah digunakan. Silakan pilih username lain.")
			return
		}
		writeAdminError(w, http.StatusInternalServerError, "Akun Satgas belum dapat ditambahkan. Silakan coba kembali.")
		return
	}
	claims := middleware.GetClaims(r)
	h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "CREATE_UNIVERSITY_SATGAS", "",
		"Menambahkan akun Satgas untuk universitas "+admin.UniversityID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true, "message": "Akun Satgas berhasil ditambahkan.", "data": user,
	})
}

func (h *AdminHandler) UpdateUniversitySatgas(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	userID := strings.TrimSpace(r.PathValue("id"))
	existing, err := h.store.GetUserByID(userID)
	if err != nil || existing.Role != models.RoleSatgas || existing.UniversityID != admin.UniversityID {
		writeAdminError(w, http.StatusNotFound, "Akun Satgas di universitas ini tidak ditemukan.")
		return
	}
	var req struct {
		DisplayName  string `json:"display_name"`
		Email        string `json:"email"`
		Phone        string `json:"phone"`
		LocationID   string `json:"location_id"`
		UniversityID string `json:"university_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAdminError(w, http.StatusBadRequest, "Perubahan data Satgas belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	if req.UniversityID != "" && strings.TrimSpace(req.UniversityID) != admin.UniversityID {
		writeAdminError(w, http.StatusForbidden, "Afiliasi Satgas tidak dapat dipindahkan ke universitas lain.")
		return
	}
	if value := strings.TrimSpace(req.DisplayName); value != "" {
		existing.DisplayName = value
	}
	if value := strings.TrimSpace(req.Email); value != "" {
		existing.Email = value
	}
	if value := strings.TrimSpace(req.Phone); value != "" {
		existing.Phone = value
	}
	if value := strings.TrimSpace(req.LocationID); value != "" {
		location, locationErr := h.store.GetCampusLocationByID(value)
		if locationErr != nil {
			writeAdminError(w, http.StatusBadRequest, "Lokasi penugasan belum tersedia. Silakan pilih lokasi dari daftar universitas ini.")
			return
		}
		if location.UniversityID != admin.UniversityID {
			writeAdminError(w, http.StatusForbidden, "Lokasi penugasan hanya dapat dipilih dari universitas admin.")
			return
		}
		existing.LocationID = value
	}
	if err := h.store.UpdateSatgasForUniversity(existing, admin.UniversityID); err != nil {
		writeAdminError(w, http.StatusNotFound, "Akun Satgas di universitas ini tidak ditemukan.")
		return
	}
	claims := middleware.GetClaims(r)
	h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "UPDATE_UNIVERSITY_SATGAS", "",
		"Memperbarui akun Satgas di universitas "+admin.UniversityID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true, "message": "Data Satgas berhasil diperbarui.", "data": existing,
	})
}

func (h *AdminHandler) ToggleUniversitySatgas(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	userID := strings.TrimSpace(r.PathValue("id"))
	isActive, err := h.store.ToggleSatgasForUniversity(userID, admin.UniversityID)
	if err != nil {
		writeAdminError(w, http.StatusNotFound, "Akun Satgas di universitas ini tidak ditemukan.")
		return
	}
	claims := middleware.GetClaims(r)
	status := "dinonaktifkan"
	if isActive {
		status = "diaktifkan"
	}
	h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "TOGGLE_UNIVERSITY_SATGAS", "",
		"Akun Satgas "+status+" di universitas "+admin.UniversityID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "is_active": isActive})
}

func (h *AdminHandler) GetSuperAdminDirectory(w http.ResponseWriter, r *http.Request) {
	universityID := strings.TrimSpace(r.URL.Query().Get("university_id"))
	if universityID == "" {
		universityID = strings.TrimSpace(r.PathValue("university_id"))
	}
	if universityID != "" {
		if _, err := h.store.GetUniversityByID(universityID, false); err != nil {
			writeDirectoryError(w, http.StatusNotFound, "Universitas yang dipilih tidak ditemukan.")
			return
		}
	}
	var (
		items []models.HelpDirectoryItem
		err   error
	)
	if universityID == "" {
		items, err = h.store.GetHelpDirectoryFiltered("", "")
	} else {
		items, err = h.store.GetHelpDirectoryForUniversity(universityID, "", "")
	}
	if err != nil {
		writeDirectoryError(w, http.StatusInternalServerError, "Direktori bantuan belum dapat dimuat. Silakan coba kembali.")
		return
	}
	params := parsePagination(r)
	pageItems, total, totalPages := paginateSlice(items, params)
	response := paginationFields(params, total, totalPages)
	response["success"] = true
	response["data"] = pageItems
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

// GetDirectoryItem mengembalikan detail satu item direktori bantuan untuk Super Admin.
func (h *AdminHandler) GetDirectoryItem(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeDirectoryError(w, http.StatusBadRequest, "ID layanan masih diperlukan.")
		return
	}
	item, err := h.store.GetHelpDirectoryItemByID(id)
	if err != nil {
		writeDirectoryError(w, http.StatusNotFound, "Layanan bantuan tidak ditemukan.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": item})
}

var directoryWeekdays = map[string]int{
	"Senin":  1,
	"Selasa": 2,
	"Rabu":   3,
	"Kamis":  4,
	"Jumat":  5,
	"Sabtu":  6,
	"Minggu": 7,
}

func validateDirectoryDays(days string) bool {
	// Mendukung satu hari, beberapa hari ("Senin, Rabu"), serta rentang
	// ("Senin-Jumat") agar pilihan dropdown frontend tetap fleksibel.
	days = strings.ReplaceAll(days, "–", "-")
	for _, part := range strings.Split(days, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return false
		}
		bounds := strings.Split(part, "-")
		if len(bounds) > 2 {
			return false
		}
		start := strings.TrimSpace(bounds[0])
		startDay, ok := directoryWeekdays[start]
		if !ok {
			return false
		}
		if len(bounds) == 2 {
			endDay, ok := directoryWeekdays[strings.TrimSpace(bounds[1])]
			if !ok || endDay < startDay {
				return false
			}
		}
	}
	return true
}

func validateDirectoryTime(value string) bool {
	parsed, err := time.Parse("15:04", value)
	return err == nil && parsed.Format("15:04") == value
}

func validateDirectorySchedule(schedule map[string]models.DailyServiceSchedule) bool {
	if len(schedule) == 0 {
		return false
	}
	for day, hours := range schedule {
		if _, ok := directoryWeekdays[day]; !ok ||
			!validateDirectoryTime(hours.StartTime) || !validateDirectoryTime(hours.EndTime) ||
			hours.StartTime >= hours.EndTime {
			return false
		}
	}
	return true
}

func directoryDaysFromSchedule(schedule map[string]models.DailyServiceSchedule) string {
	days := make([]string, 0, len(schedule))
	for day := range schedule {
		days = append(days, day)
	}
	sort.Slice(days, func(i, j int) bool { return directoryWeekdays[days[i]] < directoryWeekdays[days[j]] })
	return strings.Join(days, ", ")
}

func validateDirectoryItem(item *models.HelpDirectoryItem) string {
	item.Name = strings.TrimSpace(item.Name)
	item.Category = strings.TrimSpace(item.Category)
	item.CityOrUnit = strings.TrimSpace(item.CityOrUnit)
	item.Phone = strings.TrimSpace(item.Phone)
	item.Whatsapp = strings.TrimSpace(item.Whatsapp)
	item.ServiceHour = strings.TrimSpace(item.ServiceHour)
	item.ServiceDays = strings.TrimSpace(item.ServiceDays)
	item.ServiceStartTime = strings.TrimSpace(item.ServiceStartTime)
	item.ServiceEndTime = strings.TrimSpace(item.ServiceEndTime)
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
	if len(item.ServiceSchedule) > 0 {
		if !validateDirectorySchedule(item.ServiceSchedule) {
			return "Jadwal per hari harus berisi hari yang valid serta jam mulai dan selesai dengan format HH:MM."
		}
		if item.ServiceDays == "" {
			item.ServiceDays = directoryDaysFromSchedule(item.ServiceSchedule)
		}
	} else if (item.ServiceDays != "" || item.ServiceStartTime != "" || item.ServiceEndTime != "") &&
		(item.ServiceDays == "" || item.ServiceStartTime == "" || item.ServiceEndTime == "") {
		return "Hari, jam mulai, dan jam selesai layanan perlu diisi bersama-sama."
	}
	if len(item.ServiceSchedule) == 0 && item.ServiceDays != "" {
		if !validateDirectoryDays(item.ServiceDays) {
			return "Hari layanan harus menggunakan Senin sampai Minggu, satu atau beberapa hari yang valid."
		}
		if !validateDirectoryTime(item.ServiceStartTime) || !validateDirectoryTime(item.ServiceEndTime) {
			return "Jam mulai dan jam selesai harus menggunakan format HH:MM, misalnya 09:00."
		}
		if item.ServiceStartTime >= item.ServiceEndTime {
			return "Jam selesai perlu lebih lambat daripada jam mulai."
		}
		// service_hour dipertahankan untuk kompatibilitas data lama.
		item.ServiceHour = item.ServiceStartTime + " - " + item.ServiceEndTime
	}
	if len(item.Name) > 100 || len(item.Category) > 50 || len(item.CityOrUnit) > 100 ||
		len(item.Phone) > 20 || len(item.Whatsapp) > 20 || len(item.ServiceHour) > 50 || len(item.ServiceDays) > 100 ||
		len(item.ServiceStartTime) > 10 || len(item.ServiceEndTime) > 10 {
		return "Beberapa informasi layanan terlalu panjang. Silakan periksa kembali batas karakter setiap isian."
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
	item.UniversityID = strings.TrimSpace(item.UniversityID)
	if item.UniversityID == "" {
		writeDirectoryError(w, http.StatusBadRequest, "Pilih universitas untuk direktori bantuan ini.")
		return
	}
	if _, err := h.store.GetUniversityByID(item.UniversityID, true); err != nil {
		writeDirectoryError(w, http.StatusBadRequest, "Universitas belum tersedia. Silakan pilih universitas aktif.")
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
	item.UniversityID = strings.TrimSpace(item.UniversityID)
	if item.UniversityID == "" {
		existingItems, err := h.store.GetHelpDirectory()
		if err != nil {
			writeDirectoryError(w, http.StatusInternalServerError, "Direktori bantuan belum dapat diperiksa. Silakan coba kembali.")
			return
		}
		for _, existing := range existingItems {
			if existing.ID == id {
				item.UniversityID = existing.UniversityID
				break
			}
		}
	}
	if item.UniversityID == "" {
		writeDirectoryError(w, http.StatusBadRequest, "Pilih universitas untuk direktori bantuan ini.")
		return
	}
	if _, err := h.store.GetUniversityByID(item.UniversityID, true); err != nil {
		writeDirectoryError(w, http.StatusBadRequest, "Universitas belum tersedia. Silakan pilih universitas aktif.")
		return
	}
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
	items, err := h.store.GetHelpDirectory()
	if err != nil {
		writeDirectoryError(w, http.StatusInternalServerError, "Direktori bantuan belum dapat diperiksa. Silakan coba kembali.")
		return
	}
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

func (h *AdminHandler) CreateUniversityDirectoryItem(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	var item models.HelpDirectoryItem
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		writeDirectoryError(w, http.StatusBadRequest, "Data layanan belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	if item.UniversityID != "" && strings.TrimSpace(item.UniversityID) != admin.UniversityID {
		writeDirectoryError(w, http.StatusForbidden, "Direktori hanya dapat ditambahkan untuk universitas akun admin.")
		return
	}
	item.UniversityID = admin.UniversityID
	if message := validateDirectoryItem(&item); message != "" {
		writeDirectoryError(w, http.StatusBadRequest, message)
		return
	}
	if err := h.store.CreateHelpDirectoryItem(&item); err != nil {
		log.Printf("create university directory item failed for university %s: %v", admin.UniversityID, err)
		writeDirectoryError(w, http.StatusInternalServerError, "Layanan belum dapat ditambahkan. Silakan coba kembali.")
		return
	}
	claims := middleware.GetClaims(r)
	h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "CREATE_DIRECTORY_ITEM", "",
		"Menambahkan layanan bantuan di universitas "+admin.UniversityID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true, "message": "Layanan bantuan berhasil ditambahkan.", "data": item,
	})
}

func (h *AdminHandler) UpdateUniversityDirectoryItem(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	var item models.HelpDirectoryItem
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		writeDirectoryError(w, http.StatusBadRequest, "Perubahan layanan belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	if item.UniversityID != "" && strings.TrimSpace(item.UniversityID) != admin.UniversityID {
		writeDirectoryError(w, http.StatusForbidden, "Direktori tidak dapat dipindahkan ke universitas lain oleh admin kampus.")
		return
	}
	item.ID = strings.TrimSpace(r.PathValue("id"))
	if message := validateDirectoryItem(&item); message != "" {
		writeDirectoryError(w, http.StatusBadRequest, message)
		return
	}
	if err := h.store.UpdateHelpDirectoryItemForUniversity(&item, admin.UniversityID); err != nil {
		writeDirectoryError(w, http.StatusNotFound, "Direktori bantuan di universitas ini tidak ditemukan.")
		return
	}
	claims := middleware.GetClaims(r)
	h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "UPDATE_DIRECTORY_ITEM", "",
		"Memperbarui layanan bantuan di universitas "+admin.UniversityID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true, "message": "Layanan bantuan berhasil diperbarui.", "data": item,
	})
}

func (h *AdminHandler) DeleteUniversityDirectoryItem(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeDirectoryError(w, http.StatusBadRequest, "ID layanan masih diperlukan.")
		return
	}
	items, err := h.store.GetHelpDirectoryForUniversity(admin.UniversityID, "", "")
	if err != nil {
		writeDirectoryError(w, http.StatusInternalServerError, "Direktori bantuan belum dapat diperiksa. Silakan coba kembali.")
		return
	}
	title := id
	for _, item := range items {
		if item.ID == id {
			title = item.Name
			break
		}
	}
	if err := h.store.DeleteHelpDirectoryItemForUniversity(id, admin.UniversityID); err != nil {
		writeDirectoryError(w, http.StatusNotFound, "Direktori bantuan di universitas ini tidak ditemukan.")
		return
	}
	claims := middleware.GetClaims(r)
	h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "DELETE_DIRECTORY_ITEM", "",
		"Menghapus layanan "+title+" dari universitas "+admin.UniversityID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true, "message": "Layanan bantuan berhasil dihapus.",
	})
}

// GetUniversityDirectoryItem mengembalikan detail satu layanan bantuan milik universitas admin.
func (h *AdminHandler) GetUniversityDirectoryItem(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeDirectoryError(w, http.StatusBadRequest, "ID layanan masih diperlukan.")
		return
	}
	item, err := h.store.GetHelpDirectoryItemByID(id)
	if err != nil || item.UniversityID != admin.UniversityID {
		writeDirectoryError(w, http.StatusNotFound, "Direktori bantuan di universitas ini tidak ditemukan.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    item,
	})
}

// VerifyAuditIntegrity memverifikasi keutuhan rantai hash audit log (tamper-proof)
func (h *AdminHandler) VerifyAuditIntegrity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAdminError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan.")
		return
	}

	valid, total, brokenID, err := h.store.VerifyAuditIntegrity()
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, "Gagal memverifikasi keutuhan rantai audit: "+err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if !valid {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success":       true,
			"valid":         false,
			"total_records": total,
			"broken_at_id":  brokenID,
			"message":       fmt.Sprintf("Peringatan: Rantai hash audit log terputus atau telah dimodifikasi pada entri ID '%s'.", brokenID),
		})
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":       true,
		"valid":         true,
		"total_records": total,
		"message":       "Seluruh rantai audit log valid dan utuh (tamper-proof). Tidak ada baris yang terputus atau dimodifikasi.",
	})
}

func readDirectoryCategoryName(r *http.Request) (string, error) {
	var input struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1024)).Decode(&input); err != nil {
		return "", err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 100 || strings.ContainsAny(name, "/?#") {
		return "", errors.New("invalid category name")
	}
	return name, nil
}

// --- Super Admin Directory Category Endpoints ---

// ListSuperAdminDirectoryCategories mengembalikan semua kategori direktori (global + seluruh universitas).
// Query param ?university_id= dapat digunakan untuk memfilter.
func (h *AdminHandler) ListSuperAdminDirectoryCategories(w http.ResponseWriter, r *http.Request) {
	universityID := strings.TrimSpace(r.URL.Query().Get("university_id"))
	categories, err := h.store.ListHelpDirectoryCategories(universityID)
	if err != nil {
		writeDirectoryError(w, http.StatusInternalServerError, "Daftar kategori direktori belum dapat dimuat. Silakan coba kembali.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": categories})
}

// GetSuperAdminDirectoryCategory mengambil satu kategori direktori berdasarkan ID.
func (h *AdminHandler) GetSuperAdminDirectoryCategory(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	cat, err := h.store.GetHelpDirectoryCategoryByID(id)
	if err != nil {
		writeDirectoryError(w, http.StatusNotFound, "Kategori direktori bantuan tidak ditemukan.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": cat})
}

// CreateSuperAdminDirectoryCategory membuat kategori direktori bantuan (dapat ditentukan university_id-nya atau dibiarkan kosong untuk global).
func (h *AdminHandler) CreateSuperAdminDirectoryCategory(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name         string `json:"name"`
		UniversityID string `json:"university_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1024)).Decode(&input); err != nil {
		writeDirectoryError(w, http.StatusBadRequest, "Data kategori belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 100 || strings.ContainsAny(name, "/?#") {
		writeDirectoryError(w, http.StatusBadRequest, "Nama kategori perlu diisi (maksimal 100 karakter, tanpa /, ? atau #).")
		return
	}
	univID := strings.TrimSpace(input.UniversityID)
	if univID != "" {
		if _, err := h.store.GetUniversityByID(univID, false); err != nil {
			writeDirectoryError(w, http.StatusNotFound, "Universitas yang dipilih tidak ditemukan.")
			return
		}
	}

	cat := &models.HelpDirectoryCategory{
		Name:         name,
		UniversityID: univID,
	}
	if err := h.store.CreateHelpDirectoryCategory(cat); err != nil {
		if errors.Is(err, database.ErrHelpDirectoryCategoryExists) {
			writeDirectoryError(w, http.StatusConflict, "Kategori direktori dengan nama tersebut sudah tersedia.")
			return
		}
		writeDirectoryError(w, http.StatusInternalServerError, "Kategori direktori belum dapat disimpan. Silakan coba kembali.")
		return
	}

	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "CREATE_DIRECTORY_CATEGORY", "", "Menambahkan kategori direktori: "+name)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": cat})
}

// UpdateSuperAdminDirectoryCategory mengubah nama kategori direktori.
func (h *AdminHandler) UpdateSuperAdminDirectoryCategory(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	name, err := readDirectoryCategoryName(r)
	if err != nil {
		writeDirectoryError(w, http.StatusBadRequest, "Nama kategori perlu diisi (maksimal 100 karakter, tanpa /, ? atau #).")
		return
	}

	cat, err := h.store.UpdateHelpDirectoryCategory(id, name, "", true)
	if err != nil {
		switch {
		case errors.Is(err, database.ErrHelpDirectoryCategoryNotFound):
			writeDirectoryError(w, http.StatusNotFound, "Kategori direktori bantuan tidak ditemukan.")
		case errors.Is(err, database.ErrHelpDirectoryCategoryExists):
			writeDirectoryError(w, http.StatusConflict, "Kategori direktori dengan nama tersebut sudah tersedia.")
		default:
			writeDirectoryError(w, http.StatusInternalServerError, "Kategori direktori belum dapat diperbarui. Silakan coba kembali.")
		}
		return
	}

	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "UPDATE_DIRECTORY_CATEGORY", "", "Memperbarui kategori direktori menjadi: "+name)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": cat})
}

// DeleteSuperAdminDirectoryCategory menghapus kategori direktori jika belum dipakai oleh layanan direktori.
func (h *AdminHandler) DeleteSuperAdminDirectoryCategory(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := h.store.DeleteHelpDirectoryCategory(id, "", true); err != nil {
		switch {
		case errors.Is(err, database.ErrHelpDirectoryCategoryNotFound):
			writeDirectoryError(w, http.StatusNotFound, "Kategori direktori bantuan tidak ditemukan.")
		case errors.Is(err, database.ErrHelpDirectoryCategoryInUse):
			writeDirectoryError(w, http.StatusConflict, "Kategori masih digunakan oleh layanan bantuan. Pindahkan atau ubah layanan bantuan terlebih dahulu.")
		default:
			writeDirectoryError(w, http.StatusInternalServerError, "Kategori direktori belum dapat dihapus. Silakan coba kembali.")
		}
		return
	}

	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "DELETE_DIRECTORY_CATEGORY", "", "Menghapus kategori direktori ID: "+id)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Kategori direktori bantuan berhasil dihapus."})
}

// --- Super Admin Incident Category (Kategori Pelaporan Kasus) Endpoints ---

func writeIncidentCategoryError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"message": message,
	})
}

// ListIncidentCategories mengembalikan seluruh kategori pelaporan (Super Admin).
func (h *AdminHandler) ListIncidentCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := h.store.ListIncidentCategories()
	if err != nil {
		writeIncidentCategoryError(w, http.StatusInternalServerError, "Daftar kategori pelaporan belum dapat dimuat. Silakan coba kembali.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": categories})
}

// GetIncidentCategory mengambil detail satu kategori pelaporan berdasarkan ID.
func (h *AdminHandler) GetIncidentCategory(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	cat, err := h.store.GetIncidentCategoryByID(id)
	if err != nil {
		writeIncidentCategoryError(w, http.StatusNotFound, "Kategori pelaporan tidak ditemukan.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": cat})
}

// CreateIncidentCategory membuat kategori pelaporan baru (Super Admin).
func (h *AdminHandler) CreateIncidentCategory(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 2048)).Decode(&input); err != nil {
		writeIncidentCategoryError(w, http.StatusBadRequest, "Data kategori pelaporan belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 100 || strings.ContainsAny(name, "/?#") {
		writeIncidentCategoryError(w, http.StatusBadRequest, "Nama kategori pelaporan perlu diisi (maksimal 100 karakter, tanpa /, ? atau #).")
		return
	}

	cat := &models.IncidentCategory{
		Name:        name,
		Description: strings.TrimSpace(input.Description),
	}
	if err := h.store.CreateIncidentCategory(cat); err != nil {
		if errors.Is(err, database.ErrIncidentCategoryExists) {
			writeIncidentCategoryError(w, http.StatusConflict, "Kategori pelaporan dengan nama tersebut sudah tersedia.")
			return
		}
		writeIncidentCategoryError(w, http.StatusInternalServerError, "Kategori pelaporan belum dapat disimpan. Silakan coba kembali.")
		return
	}

	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "CREATE_INCIDENT_CATEGORY", "", "Menambahkan kategori pelaporan: "+name)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": cat})
}

// UpdateIncidentCategory mengubah nama dan deskripsi kategori pelaporan (Super Admin).
func (h *AdminHandler) UpdateIncidentCategory(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	var input struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 2048)).Decode(&input); err != nil {
		writeIncidentCategoryError(w, http.StatusBadRequest, "Data kategori pelaporan belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 100 || strings.ContainsAny(name, "/?#") {
		writeIncidentCategoryError(w, http.StatusBadRequest, "Nama kategori pelaporan perlu diisi (maksimal 100 karakter, tanpa /, ? atau #).")
		return
	}

	cat, err := h.store.UpdateIncidentCategory(id, name, strings.TrimSpace(input.Description))
	if err != nil {
		switch {
		case errors.Is(err, database.ErrIncidentCategoryNotFound):
			writeIncidentCategoryError(w, http.StatusNotFound, "Kategori pelaporan tidak ditemukan.")
		case errors.Is(err, database.ErrIncidentCategoryExists):
			writeIncidentCategoryError(w, http.StatusConflict, "Kategori pelaporan dengan nama tersebut sudah tersedia.")
		default:
			writeIncidentCategoryError(w, http.StatusInternalServerError, "Kategori pelaporan belum dapat diperbarui. Silakan coba kembali.")
		}
		return
	}

	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "UPDATE_INCIDENT_CATEGORY", "", "Memperbarui kategori pelaporan menjadi: "+name)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": cat})
}

// DeleteIncidentCategory menghapus kategori pelaporan jika belum dipakai oleh laporan apapun (Super Admin).
func (h *AdminHandler) DeleteIncidentCategory(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := h.store.DeleteIncidentCategory(id); err != nil {
		switch {
		case errors.Is(err, database.ErrIncidentCategoryNotFound):
			writeIncidentCategoryError(w, http.StatusNotFound, "Kategori pelaporan tidak ditemukan.")
		case errors.Is(err, database.ErrIncidentCategoryInUse):
			writeIncidentCategoryError(w, http.StatusConflict, "Kategori pelaporan masih digunakan oleh laporan kasus. Tidak dapat dihapus.")
		default:
			writeIncidentCategoryError(w, http.StatusInternalServerError, "Kategori pelaporan belum dapat dihapus. Silakan coba kembali.")
		}
		return
	}

	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "DELETE_INCIDENT_CATEGORY", "", "Menghapus kategori pelaporan ID: "+id)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Kategori pelaporan berhasil dihapus."})
}

// --- Admin Universitas Directory Category Endpoints ---

// ListUniversityDirectoryCategories mengembalikan kategori global + kategori milik universitas admin.
func (h *AdminHandler) ListUniversityDirectoryCategories(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	categories, err := h.store.ListHelpDirectoryCategories(admin.UniversityID)
	if err != nil {
		writeDirectoryError(w, http.StatusInternalServerError, "Daftar kategori direktori belum dapat dimuat. Silakan coba kembali.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": categories})
}

// GetUniversityDirectoryCategory mengambil satu kategori milik universitas admin atau kategori global.
func (h *AdminHandler) GetUniversityDirectoryCategory(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	cat, err := h.store.GetHelpDirectoryCategoryByID(id)
	if err != nil || (cat.UniversityID != "" && cat.UniversityID != admin.UniversityID) {
		writeDirectoryError(w, http.StatusNotFound, "Kategori direktori bantuan tidak ditemukan.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": cat})
}

// CreateUniversityDirectoryCategory membuat kategori baru khusus universitas admin.
func (h *AdminHandler) CreateUniversityDirectoryCategory(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	name, err := readDirectoryCategoryName(r)
	if err != nil {
		writeDirectoryError(w, http.StatusBadRequest, "Nama kategori perlu diisi (maksimal 100 karakter, tanpa /, ? atau #).")
		return
	}

	cat := &models.HelpDirectoryCategory{
		Name:         name,
		UniversityID: admin.UniversityID,
	}
	if err := h.store.CreateHelpDirectoryCategory(cat); err != nil {
		if errors.Is(err, database.ErrHelpDirectoryCategoryExists) {
			writeDirectoryError(w, http.StatusConflict, "Kategori direktori dengan nama tersebut sudah tersedia di kampus Anda.")
			return
		}
		writeDirectoryError(w, http.StatusInternalServerError, "Kategori direktori belum dapat disimpan. Silakan coba kembali.")
		return
	}

	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "CREATE_DIRECTORY_CATEGORY", "", "Menambahkan kategori direktori di kampus: "+name)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": cat})
}

// UpdateUniversityDirectoryCategory mengubah kategori direktori milik universitas admin.
func (h *AdminHandler) UpdateUniversityDirectoryCategory(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	name, err := readDirectoryCategoryName(r)
	if err != nil {
		writeDirectoryError(w, http.StatusBadRequest, "Nama kategori perlu diisi (maksimal 100 karakter, tanpa /, ? atau #).")
		return
	}

	cat, err := h.store.UpdateHelpDirectoryCategory(id, name, admin.UniversityID, false)
	if err != nil {
		switch {
		case errors.Is(err, database.ErrHelpDirectoryCategoryNotFound):
			writeDirectoryError(w, http.StatusNotFound, "Kategori direktori bantuan tidak ditemukan atau tidak dapat diubah.")
		case errors.Is(err, database.ErrHelpDirectoryCategoryExists):
			writeDirectoryError(w, http.StatusConflict, "Kategori direktori dengan nama tersebut sudah tersedia di kampus Anda.")
		default:
			writeDirectoryError(w, http.StatusInternalServerError, "Kategori direktori belum dapat diperbarui. Silakan coba kembali.")
		}
		return
	}

	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "UPDATE_DIRECTORY_CATEGORY", "", "Memperbarui kategori direktori kampus menjadi: "+name)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": cat})
}

// DeleteUniversityDirectoryCategory menghapus kategori direktori milik universitas admin.
func (h *AdminHandler) DeleteUniversityDirectoryCategory(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireUniversityAdmin(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if err := h.store.DeleteHelpDirectoryCategory(id, admin.UniversityID, false); err != nil {
		switch {
		case errors.Is(err, database.ErrHelpDirectoryCategoryNotFound):
			writeDirectoryError(w, http.StatusNotFound, "Kategori direktori bantuan tidak ditemukan atau tidak dapat dihapus.")
		case errors.Is(err, database.ErrHelpDirectoryCategoryInUse):
			writeDirectoryError(w, http.StatusConflict, "Kategori masih digunakan oleh layanan bantuan. Pindahkan atau ubah layanan bantuan terlebih dahulu.")
		default:
			writeDirectoryError(w, http.StatusInternalServerError, "Kategori direktori belum dapat dihapus. Silakan coba kembali.")
		}
		return
	}

	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "DELETE_DIRECTORY_CATEGORY", "", "Menghapus kategori direktori kampus ID: "+id)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Kategori direktori bantuan berhasil dihapus."})
}
