package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

type SatgasHandler struct {
	store *database.Store
}

func NewSatgasHandler(store *database.Store) *SatgasHandler {
	return &SatgasHandler{store: store}
}

// GetReports mengambil semua daftar kasus masuk.
func (h *SatgasHandler) GetReports(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	priority := r.URL.Query().Get("priority")
	category := r.URL.Query().Get("category")

	reports, err := h.store.GetAllReports(status, priority, category)
	if err != nil {
		http.Error(w, "Gagal memuat laporan", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": reports})
}

// GetReportDetail mengambil rincian 1 kasus berserta catatan internal rahasia.
func (h *SatgasHandler) GetReportDetail(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 5 {
		http.Error(w, "Kode kasus tidak valid", http.StatusBadRequest)
		return
	}
	caseCode := parts[4]

	report, err := h.store.GetReportByCaseCode(caseCode)
	if err != nil {
		http.Error(w, "Laporan tidak ditemukan", http.StatusNotFound)
		return
	}

	notes, _ := h.store.GetInternalNotes(caseCode)
	report.InternalNotes = notes

	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "VIEW_CASE_DETAIL", caseCode, "Melihat rincian kasus")
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": report})
}

// UpdateStatus memperbarui status pengerjaan laporan
func (h *SatgasHandler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CaseCode           string `json:"case_code"`
		Status             string `json:"status"`
		PublicNote         string `json:"public_note"`
		VerificationStatus string `json:"verification_status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Format invalid", http.StatusBadRequest)
		return
	}

	claims := middleware.GetClaims(r)
	if err := h.store.UpdateReportStatus(req.CaseCode, req.Status, req.PublicNote, claims.DisplayName, req.VerificationStatus); err != nil {
		http.Error(w, "Gagal memperbarui status", http.StatusInternalServerError)
		return
	}

	h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "UPDATE_STATUS", req.CaseCode, req.Status)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Status berhasil diperbarui"})
}

// AddNote menambah log rahasia ke dalam laporan
func (h *SatgasHandler) AddNote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CaseCode         string `json:"case_code"`
		Note             string `json:"note"`
		VerificationFlag string `json:"verification_flag"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Format invalid", http.StatusBadRequest)
		return
	}

	claims := middleware.GetClaims(r)

	note := &models.InternalNote{
		ID:               security.GenerateID("not"),
		CaseCode:         req.CaseCode,
		AuthorName:       claims.DisplayName,
		Note:             req.Note,
		VerificationFlag: req.VerificationFlag,
		CreatedAtISO:     time.Now().UTC().Format(time.RFC3339),
	}

	if err := h.store.AddInternalNote(note); err != nil {
		http.Error(w, "Gagal menambahkan catatan", http.StatusInternalServerError)
		return
	}

	h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "ADD_INTERNAL_NOTE", req.CaseCode, "Menambahkan catatan investigasi internal")

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Catatan rahasia ditambahkan."})
}
