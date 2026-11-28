package handlers

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ruangaman/internal/database"
	"ruangaman/internal/email"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

type SatgasHandler struct {
	store *database.Store
	email *email.Service
}

func NewSatgasHandler(store *database.Store, emailService ...*email.Service) *SatgasHandler {
	h := &SatgasHandler{store: store}
	if len(emailService) > 0 {
		h.email = emailService[0]
	}
	return h
}

// GetStats mengambil statistik hanya untuk universitas afiliasi Satgas.
func (h *SatgasHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	claims := middleware.GetClaims(r)
	if claims == nil {
		http.Error(w, "Silakan login untuk melihat statistik universitas Anda.", http.StatusUnauthorized)
		return
	}
	user, err := h.store.GetUserByID(claims.UserID)
	if err != nil || !user.IsActive || user.Role != models.RoleSatgas || user.UniversityID == "" {
		http.Error(w, "Akun Satgas belum terhubung ke universitas aktif.", http.StatusForbidden)
		return
	}
	if _, err := h.store.GetUniversityByID(user.UniversityID, true); err != nil {
		http.Error(w, "Afiliasi universitas Satgas belum aktif.", http.StatusForbidden)
		return
	}

	stats, err := h.store.GetUniversityStats(user.UniversityID)
	if err != nil {
		http.Error(w, "Statistik universitas belum dapat dimuat. Silakan coba kembali.", http.StatusInternalServerError)
		return
	}
	delete(stats, "total_satgas_users")

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":       true,
		"university_id": user.UniversityID,
		"data":          stats,
	})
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

// GetReports mengambil semua daftar kasus masuk dengan dukungan filter, paginasi, dan pencarian.
func (h *SatgasHandler) GetReports(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	priority := r.URL.Query().Get("priority")
	category := r.URL.Query().Get("category")
	search := r.URL.Query().Get("search")
	pageStr := r.URL.Query().Get("page")
	limitStr := r.URL.Query().Get("limit")

	page := 1
	if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
		page = p
	}
	limit := 20
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
		limit = l
	}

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

	var reports []models.Report
	var total int
	var err error
	if pageStr != "" || limitStr != "" || search != "" {
		reports, total, err = h.store.GetReportsPaginated(status, priority, category, universityID, search, page, limit)
	} else {
		reports, err = h.store.GetAllReports(status, priority, category, universityID)
		total = len(reports)
	}
	if err != nil {
		http.Error(w, "Gagal memuat laporan", http.StatusInternalServerError)
		return
	}

	totalPages := 1
	if limit > 0 && total > 0 {
		totalPages = (total + limit - 1) / limit
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":      true,
		"count":        len(reports),
		"total_items":  total,
		"total_pages":  totalPages,
		"current_page": page,
		"limit":        limit,
		"data":         reports,
	})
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
	rep, ok := h.accessibleReport(w, r, req.CaseCode)
	if !ok {
		return
	}

	claims := middleware.GetClaims(r)
	if err := h.store.UpdateReportStatus(req.CaseCode, req.Status, req.PublicNote, claims.DisplayName, req.VerificationStatus); err != nil {
		http.Error(w, "Gagal memperbarui status", http.StatusInternalServerError)
		return
	}

	h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "UPDATE_STATUS", req.CaseCode, req.Status)

	// Notifikasi Tersamar (Disguised Notification) jika pelapor mencantumkan kontak email
	if h.email != nil && rep != nil {
		recipientEmail := ""
		if rep.ContactChannel == "email" && strings.Contains(rep.ContactName, "@") {
			recipientEmail = rep.ContactName
		}
		if recipientEmail != "" {
			go func(to, code, st, note string) {
				detail := fmt.Sprintf("Tahapan pembaruan layanan: %s.", st)
				if note != "" {
					detail += " " + note
				}
				_ = h.email.SendDisguisedNotification(to, code, "", detail)
			}(recipientEmail, req.CaseCode, req.Status, req.PublicNote)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Status berhasil diperbarui"})
}

// ExportReportsCSV mengekspor rekapitulasi kepatuhan tahunan (Permendikbudristek No. 30/2021)
// dengan menyamarkan seluruh identitas pelapor dan narasi personal demi privasi
func (h *SatgasHandler) ExportReportsCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	universityID := ""
	if claims := middleware.GetClaims(r); claims != nil && claims.Role == models.RoleSatgas {
		user, err := h.store.GetUserByID(claims.UserID)
		if err != nil || !user.IsActive || user.Role != models.RoleSatgas || user.UniversityID == "" {
			http.Error(w, "Akun Satgas belum terhubung ke universitas aktif.", http.StatusForbidden)
			return
		}
		universityID = user.UniversityID
	} else if claims != nil && claims.Role == models.RoleSuperAdmin {
		universityID = r.URL.Query().Get("university_id")
	}

	yearFilter := strings.TrimSpace(r.URL.Query().Get("year"))

	reports, err := h.store.GetAllReports("", "", "", universityID)
	if err != nil {
		http.Error(w, "Gagal memuat data laporan", http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("rekapitulasi_satgas_%s.csv", time.Now().Format("20060102"))
	if yearFilter != "" {
		filename = fmt.Sprintf("rekapitulasi_satgas_%s_%s.csv", yearFilter, time.Now().Format("20060102"))
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))

	writer := csv.NewWriter(w)
	defer writer.Flush()

	// Header CSV tanpa identitas pelapor (Zero PII)
	_ = writer.Write([]string{
		"Kode Kasus",
		"ID Universitas",
		"Kategori Kejadian",
		"Rentang Waktu Kejadian",
		"Bagian Hari",
		"Wilayah Kampus",
		"Hubungan Terduga Pelaku",
		"Skor Risiko",
		"Tingkat Prioritas",
		"Status Penanganan",
		"Status Verifikasi",
		"Kebutuhan Bantuan",
		"Jumlah Berkas Bukti",
		"Tanggal Masuk (UTC)",
		"Terakhir Diperbarui (UTC)",
	})

	for _, rep := range reports {
		if yearFilter != "" && !strings.HasPrefix(rep.CreatedAtISO, yearFilter) {
			continue
		}
		supportNeedsStr := strings.Join(rep.SupportNeeds, "; ")
		_ = writer.Write([]string{
			rep.CaseCode,
			rep.UniversityID,
			rep.IncidentCategory,
			rep.IncidentTimeRange,
			rep.TimeOfDayBand,
			rep.CampusArea,
			rep.PerpetratorRelation,
			strconv.Itoa(rep.RiskScore),
			rep.PriorityLevel,
			rep.Status,
			rep.VerificationStatus,
			supportNeedsStr,
			strconv.Itoa(len(rep.EvidenceFiles)),
			rep.CreatedAtISO,
			rep.UpdatedAtISO,
		})
	}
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
