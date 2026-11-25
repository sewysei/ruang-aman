package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ruangaman/internal/database"
)

type RegionHandler struct {
	store *database.Store
}

func NewRegionHandler(store *database.Store) *RegionHandler {
	return &RegionHandler{store: store}
}

func writeRegionResponse(w http.ResponseWriter, status int, payload map[string]interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *RegionHandler) GetProvinces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeRegionResponse(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"success": false, "message": "Metode permintaan belum didukung.",
		})
		return
	}
	provinces, err := h.store.ListProvinces()
	if err != nil {
		writeRegionResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Daftar provinsi belum dapat dimuat. Silakan coba kembali.",
		})
		return
	}
	writeRegionResponse(w, http.StatusOK, map[string]interface{}{"success": true, "data": provinces})
}

func (h *RegionHandler) GetCities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeRegionResponse(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"success": false, "message": "Metode permintaan belum didukung.",
		})
		return
	}
	provinceID := strings.TrimSpace(r.URL.Query().Get("province_id"))
	if provinceID != "" {
		if _, err := h.store.GetProvinceByID(provinceID); err != nil {
			if !errors.Is(err, database.ErrRegionNotFound) && !errors.Is(err, sql.ErrNoRows) {
				writeRegionResponse(w, http.StatusInternalServerError, map[string]interface{}{
					"success": false, "message": "Provinsi belum dapat diperiksa. Silakan coba kembali.",
				})
				return
			}
			writeRegionResponse(w, http.StatusNotFound, map[string]interface{}{
				"success": false, "message": "Provinsi tidak ditemukan. Silakan pilih provinsi dari daftar yang tersedia.",
			})
			return
		}
	}
	cities, err := h.store.ListCities(provinceID)
	if err != nil {
		writeRegionResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Daftar kabupaten/kota belum dapat dimuat. Silakan coba kembali.",
		})
		return
	}
	writeRegionResponse(w, http.StatusOK, map[string]interface{}{"success": true, "data": cities})
}
