package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"ruangaman/internal/database"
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

	category := strings.TrimSpace(r.URL.Query().Get("category"))
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	dirs, err := h.store.GetHelpDirectoryFiltered(category, city)
	if err != nil {
		http.Error(w, "Gagal mengambil direktori bantuan", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    dirs,
	})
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

	kThreshold := 5
	if raw := strings.TrimSpace(r.URL.Query().Get("k")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			kThreshold = parsed
		}
	}

	data, err := h.store.GetHeatmapData(kThreshold)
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
