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

func (h *SatgasHandler) accessibleReport(w http.ResponseWriter, r *http.Request, caseCode string) (*models.Report, bool) {
	report, err := h.store.GetReportByCaseCode(caseCode)
	if err != nil {
		http.Error(w, "Laporan tidak ditemukan.", http.StatusNotFound)
		return nil, false
	}
	claims := middleware.GetClaims(r)
	if claims == nil {
		http.Error(w, "Silakan login untuk melanjutkan.", http.StatusUnauthorized)
		return nil, false
	}
	if claims.Role == models.RoleSuperAdmin {
		return report, true
	}
	if claims.Role != models.RoleSatgas {
		http.Error(w, "Akun ini belum memiliki akses penanganan laporan.", http.StatusForbidden)
		return nil, false
	}
	user, err := h.store.GetUserByID(claims.UserID)
	if err != nil || !user.IsActive || user.Role != models.RoleSatgas || user.UniversityID == "" {
		http.Error(w, "Akun Satgas belum terhubung ke universitas aktif.", http.StatusForbidden)
		return nil, false
	}
	if _, err := h.store.GetUniversityByID(user.UniversityID, true); err != nil {
		http.Error(w, "Afiliasi universitas Satgas belum aktif.", http.StatusForbidden)
		return nil, false
	}
	if report.UniversityID != user.UniversityID {
		http.Error(w, "Laporan ini berada di luar cakupan universitas afiliasi Anda.", http.StatusForbidden)
		return nil, false
	}
	return report, true
}

// GetReports mengambil semua daftar kasus masuk.
func (h *SatgasHandler) GetReports(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	priority := r.URL.Query().Get("priority")
	category := r.URL.Query().Get("category")

	universityID := ""
	if claims := middleware.GetClaims(r); claims != nil && claims.Role == models.RoleSatgas {
		user, err := h.store.GetUserByID(claims.UserID)
		if err != nil || !user.IsActive || user.Role != models.RoleSatgas || user.UniversityID == "" {
			http.Error(w, "Akun Satgas belum terhubung ke universitas aktif.", http.StatusForbidden)
			return
		}
		if _, err := h.store.GetUniversityByID(user.UniversityID, true); err != nil {
			http.Error(w, "Afiliasi universitas Satgas belum aktif.", http.StatusForbidden)
			return
		}
		universityID = user.UniversityID
	}
	reports, err := h.store.GetAllReports(status, priority, category, universityID)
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

	report, ok := h.accessibleReport(w, r, caseCode)
	if !ok {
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
	req.CaseCode = strings.ToUpper(strings.TrimSpace(req.CaseCode))
	if req.CaseCode == "" {
		http.Error(w, "Kode Kasus masih diperlukan untuk memperbarui status.", http.StatusBadRequest)
		return
	}
	if _, ok := h.accessibleReport(w, r, req.CaseCode); !ok {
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
	req.CaseCode = strings.ToUpper(strings.TrimSpace(req.CaseCode))
	if req.CaseCode == "" {
		http.Error(w, "Kode Kasus masih diperlukan untuk menambahkan catatan.", http.StatusBadRequest)
		return
	}
	if _, ok := h.accessibleReport(w, r, req.CaseCode); !ok {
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
