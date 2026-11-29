package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
)

type PublicHandler struct {
	store *database.Store
}

func NewPublicHandler(store *database.Store) *PublicHandler {
	return &PublicHandler{store: store}
}

// GetDirectory mengembalikan daftar layanan bantuan darurat untuk dirender oleh Frontend
func (h *PublicHandler) GetDirectory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Metode tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}

	universityID := strings.TrimSpace(r.URL.Query().Get("university_id"))
	if universityID == "" {
		writeDirectoryError(w, http.StatusBadRequest, "Pilih universitas agar direktori bantuan yang sesuai dapat ditampilkan.")
		return
	}
	if _, err := h.store.GetUniversityByID(universityID, true); err != nil {
		writeDirectoryError(w, http.StatusNotFound, "Universitas yang dipilih belum tersedia.")
		return
	}
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	dirs, err := h.store.GetHelpDirectoryForUniversity(universityID, category, city)
	if err != nil {
		writeDirectoryError(w, http.StatusInternalServerError, "Direktori bantuan belum dapat dimuat. Silakan coba kembali.")
		return
	}

	params := parsePagination(r)
	pageItems, total, totalPages := paginateSlice(dirs, params)
	response := paginationFields(params, total, totalPages)
	response["success"] = true
	response["data"] = pageItems
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// HealthCheck mengembalikan status server API
func (h *PublicHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":  "OK",
		"message": "Ruang Aman API (Zero-Knowledge Privacy Active) berjalan normal.",
		"version": "1.0.0",
	})
}

// GetHeatmap mengembalikan agregasi lokasi yang memenuhi ambang k-anonymity.
func (h *PublicHandler) GetHeatmap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Metode tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}

	claims := middleware.GetClaims(r)
	if claims == nil {
		writeDirectoryError(w, http.StatusUnauthorized, "Silakan login untuk melihat peta panas kampus.")
		return
	}
	user, err := h.store.GetUserByID(claims.UserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeDirectoryError(w, http.StatusUnauthorized, "Sesi Anda tidak lagi tersedia. Silakan login kembali.")
		} else {
			writeDirectoryError(w, http.StatusServiceUnavailable, "Data akun belum dapat diperiksa. Silakan coba kembali.")
		}
		return
	}
	if !user.IsActive || user.Role != claims.Role {
		writeDirectoryError(w, http.StatusForbidden, "Akses peta panas belum tersedia untuk akun ini. Silakan hubungi administrator bila memerlukan bantuan.")
		return
	}

	requestedUniversityID := strings.TrimSpace(r.URL.Query().Get("university_id"))
	universityID := requestedUniversityID
	if user.Role == models.RoleSuperAdmin {
		if universityID == "" {
			writeDirectoryError(w, http.StatusBadRequest, "Pilih universitas terlebih dahulu untuk melihat peta panas.")
			return
		}
	} else {
		universityID = strings.TrimSpace(user.UniversityID)
		if universityID == "" {
			writeDirectoryError(w, http.StatusForbidden, "Afiliasi universitas akun Anda belum tersedia. Silakan pilih universitas pada profil atau hubungi administrator.")
			return
		}
		if requestedUniversityID != "" && requestedUniversityID != universityID {
			writeDirectoryError(w, http.StatusForbidden, "Peta panas hanya dapat ditampilkan untuk universitas yang terhubung dengan akun Anda.")
			return
		}
	}
	if _, err := h.store.GetUniversityByID(universityID, user.Role != models.RoleSuperAdmin); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeDirectoryError(w, http.StatusNotFound, "Universitas yang dipilih belum tersedia.")
		} else {
			writeDirectoryError(w, http.StatusServiceUnavailable, "Universitas belum dapat diperiksa. Silakan coba kembali.")
		}
		return
	}

	kThreshold := 5
	if raw := strings.TrimSpace(r.URL.Query().Get("k")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 5 {
			kThreshold = parsed
		}
	}

	data, err := h.store.GetHeatmapData(kThreshold, universityID)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Data peta panas belum dapat ditampilkan. Silakan coba kembali.",
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    data,
	})
}

// GetIncidentCategories mengembalikan daftar kategori pelaporan untuk dropdown publik/pelapor/admin.
func (h *PublicHandler) GetIncidentCategories(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Metode tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}
	categories, err := h.store.ListIncidentCategories()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Daftar kategori pelaporan belum dapat dimuat. Silakan coba kembali.",
		})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    categories,
	})
}
