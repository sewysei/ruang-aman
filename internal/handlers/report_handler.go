package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"ruangaman/internal/cloudinary"
	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

type ReportHandler struct {
	store      *database.Store
	cfg        *config.Config
	cloudinary *cloudinary.Service
	limiter    *security.CasePINRateLimiter
}

func NewReportHandler(store *database.Store, cfg *config.Config, cld *cloudinary.Service) *ReportHandler {
	return &ReportHandler{
		store:      store,
		cfg:        cfg,
		cloudinary: cld,
		limiter:    security.NewCasePINRateLimiter(),
	}
}

// CreateReport menangani pengiriman laporan baru (Tamu/Anonim/Login)
func (h *ReportHandler) CreateReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	// 1. Parsing Form Data
	if err := r.ParseMultipartForm(10 << 20); err != nil { // Max 10MB
		http.Error(w, "Gagal memproses form", http.StatusBadRequest)
		return
	}

	// 2. Generate Case Code & PIN
	caseCode, err := security.GenerateCaseCode()
	if err != nil {
		http.Error(w, "Gagal membuat kode kasus", http.StatusInternalServerError)
		return
	}
	pin, _ := security.GenerateRandomPIN()
	pinHash, _ := security.HashPINArgon2id(pin)

	// 3. Map Data ke Model Report
	report := &models.Report{
		ID:                  security.GenerateID("rpt"),
		CaseCode:            caseCode,
		PINHash:             pinHash,
		ReporterType:        r.FormValue("reporter_type"),
		WitnessRelation:     r.FormValue("witness_relation"),
		PrivacyMode:         r.FormValue("privacy_mode"),
		ContactName:         r.FormValue("contact_name"),
		ContactChannel:      r.FormValue("contact_channel"),
		IncidentCategory:    r.FormValue("incident_category"),
		IncidentTimeRange:   r.FormValue("incident_time_range"),
		CampusArea:          r.FormValue("campus_area"),
		LocationDetail:      r.FormValue("location_detail"),
		PerpetratorRelation: r.FormValue("perpetrator_relation"),
		Description:         r.FormValue("description"),
		ImmediateThreat:     r.FormValue("immediate_threat") == "true",
		PowerImbalance:      r.FormValue("power_imbalance") == "true",
		ExternalConsent:     r.FormValue("external_consent") == "true",
	}

	if report.PrivacyMode == "" {
		report.PrivacyMode = models.PrivacyAnonim
	}
	if report.ReporterType == "" {
		report.ReporterType = "korban"
	}

	// Tangani "Riwayat Laporan Saya" jika pengguna login
	if claims := middleware.GetClaims(r); claims != nil {
		report.ReporterAccountHash = security.HashAccountForProtectedReport(claims.UserID, h.cfg.AccountHashSalt)
	}

	// 4. Hitung Triage Score Otomatis
	score, priority := security.CalculateTriageScore(report.IncidentCategory, report.ImmediateThreat, report.PowerImbalance, false, false)
	report.RiskScore = score
	report.PriorityLevel = priority
	report.Status = models.StatusDiterima

	// 5. Tangani Upload Bukti jika ada
	files := r.MultipartForm.File["evidence_files"]
	for _, fileHeader := range files {
		f, err := fileHeader.Open()
		if err != nil {
			continue
		}
		fileBytes, _ := io.ReadAll(f)
		f.Close()

		if len(fileBytes) == 0 {
			continue
		}

		hashSHA256 := security.ComputeSHA256(fileBytes)
		upRes, err := h.cloudinary.UploadFile(fileBytes, fileHeader.Filename)
		if err == nil {
			ef := models.EvidenceFile{
				ID:                 security.GenerateID("evd"),
				CaseCode:           caseCode,
				FileName:           fileHeader.Filename,
				FileURL:            upRes.SecureURL,
				CloudinaryPublicID: upRes.PublicID,
				MimeType:           http.DetectContentType(fileBytes[:512]),
				FileSize:           upRes.Bytes,
				SHA256Hash:         hashSHA256,
				UploadedAtISO:      time.Now().UTC().Format(time.RFC3339),
				StorageProvider:    upRes.StorageProvider,
			}
			report.EvidenceFiles = append(report.EvidenceFiles, ef)
			h.store.SaveEvidenceFile(&ef)
		}
	}

	// 6. Simpan Laporan
	if err := h.store.CreateReport(report); err != nil {
		http.Error(w, "Gagal menyimpan laporan", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":   true,
		"case_code": caseCode,
		"pin":       pin, // Hanya dikembalikan sekali saat pembuatan
		"message":   "Laporan berhasil diamankan. Harap simpan Kode Kasus dan PIN di tempat yang aman.",
	})
}

// TrackStatus digunakan pelapor anonim (atau login) untuk melacak status dan masuk ke chat via Kode Kasus + PIN
func (h *ReportHandler) TrackStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		CaseCode string `json:"case_code"`
		PIN      string `json:"pin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Format invalid", http.StatusBadRequest)
		return
	}

	req.CaseCode = strings.ToUpper(strings.TrimSpace(req.CaseCode))

	if !h.limiter.Allow(req.CaseCode) {
		http.Error(w, "Terlalu banyak percobaan, coba lagi nanti.", http.StatusTooManyRequests)
		return
	}

	report, err := h.store.GetReportByCaseCode(req.CaseCode)
	if err != nil {
		http.Error(w, "Laporan tidak ditemukan", http.StatusNotFound)
		return
	}

	if !security.VerifyPIN(req.PIN, report.PINHash) {
		http.Error(w, "PIN salah", http.StatusUnauthorized)
		return
	}

	h.limiter.Reset(req.CaseCode)

	// Kembalikan token sesi kasus sementara untuk pelapor anonim (opsional, bisa juga merender halaman langsung)
	// Di sini kita kembalikan JSON data pelacakan
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":        true,
		"case_code":      report.CaseCode,
		"status":         report.Status,
		"priority_level": report.PriorityLevel, // opsional disembunyikan dari pelapor
		"status_history": report.StatusHistory,
		"evidence_count": len(report.EvidenceFiles),
	})
}

// GetMyReports mengembalikan seluruh riwayat laporan milik pengguna yang sedang login
func (h *ReportHandler) GetMyReports(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	claims := middleware.GetClaims(r)
	if claims == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Silakan login terlebih dahulu untuk mengakses riwayat laporan Anda.",
		})
		return
	}

	accountHash := security.HashAccountForProtectedReport(claims.UserID, h.cfg.AccountHashSalt)
	reports, err := h.store.GetReportsByAccountHash(accountHash)
	if err != nil {
		http.Error(w, "Gagal mengambil riwayat laporan", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"count":   len(reports),
		"data":    reports,
	})
}
