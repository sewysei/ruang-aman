package handlers

import (
	"encoding/json"
	"net/http"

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

	dirs, err := h.store.GetHelpDirectory()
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
