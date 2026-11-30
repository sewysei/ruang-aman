package handlers

import (
	"encoding/json"
	"errors"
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
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			http.Error(w, "Ukuran formulir melebihi 10 MB. Silakan kurangi ukuran berkas atau kirim laporan tanpa lampiran terlebih dahulu.", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Formulir belum dapat diproses. Silakan periksa kembali data yang dikirim.", http.StatusBadRequest)
		return
	}

	// Pilihan anonim eksplisit tidak memakai identitas akun, meski klien masih
	// mengirim token login yang tersimpan. Universitas tetap dipilih dari form.
	claims := middleware.GetClaims(r)
	if strings.TrimSpace(r.FormValue("privacy_mode")) == models.PrivacyAnonim {
		claims = nil
	} else if strings.TrimSpace(r.Header.Get("Authorization")) != "" && claims == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Sesi login belum dapat diverifikasi. Silakan login kembali atau pilih pelaporan anonim.",
		})
		return
	}

	universityID := strings.TrimSpace(r.FormValue("university_id"))
	if claims != nil {
		user, err := h.store.GetUserByID(claims.UserID)
		if err != nil {
			http.Error(w, "Sesi akun belum dapat diverifikasi. Silakan login kembali atau lanjutkan sebagai tamu.", http.StatusUnauthorized)
			return
		}
		if user.UniversityID != "" {
			if universityID != "" && universityID != user.UniversityID {
				http.Error(w, "Laporan menggunakan universitas yang terhubung ke akun Anda.", http.StatusBadRequest)
				return
			}
			universityID = user.UniversityID
		}
	}
	university, err := h.store.GetUniversityByID(universityID, true)
	if err != nil {
		http.Error(w, "Silakan pilih universitas aktif sebelum mengirim laporan.", http.StatusBadRequest)
		return
	}

	locationID := strings.TrimSpace(r.FormValue("location_id"))
	campusArea := strings.TrimSpace(r.FormValue("campus_area"))
	if locationID != "" {
		loc, err := h.store.GetCampusLocationByID(locationID)
		if err != nil || loc.UniversityID != university.ID {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": "Lokasi kejadian yang dipilih tidak tersedia untuk universitas ini. Silakan pilih kembali atau lewati jika tidak yakin.",
			})
			return
		}
		if campusArea == "" {
			campusArea = loc.Name
		}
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
		UniversityID:        university.ID,
		LocationID:          locationID,
		PINHash:             pinHash,
		ReporterType:        r.FormValue("reporter_type"),
		WitnessRelation:     r.FormValue("witness_relation"),
		PrivacyMode:         r.FormValue("privacy_mode"),
		ContactName:         r.FormValue("contact_name"),
		ContactChannel:      r.FormValue("contact_channel"),
		IncidentCategory:    r.FormValue("incident_category"),
		IncidentTimeRange:   r.FormValue("incident_time_range"),
		TimeOfDayBand:       r.FormValue("time_of_day_band"),
		CampusArea:          campusArea,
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
	if claims != nil {
		report.ReporterAccountHash = security.HashAccountForProtectedReport(claims.UserID, h.cfg.AccountHashSalt)
	}

	// 4. Hitung Triage Score Otomatis
	score, priority := security.CalculateTriageScore(report.IncidentCategory, report.ImmediateThreat, report.PowerImbalance, false, false)
	report.RiskScore = score
	report.PriorityLevel = priority
	report.Status = models.StatusDiterima

	// 5. Tangani Upload Bukti jika ada (dukung banyak vault_keys sekaligus)
	vaultKeys := security.ExtractVaultKeys(r.FormValue("vault_key"), r.FormValue("vault_keys"))
	for _, vk := range vaultKeys {
		vaultFiles, err := h.store.ClaimVaultFiles(vk, caseCode)
		if err == nil {
			report.EvidenceFiles = append(report.EvidenceFiles, vaultFiles...)
		}
	}

	files := r.MultipartForm.File["evidence_files"]
	for _, fileHeader := range files {
		f, err := fileHeader.Open()
		if err != nil {
			continue
		}
		fileBytes, readErr := io.ReadAll(io.LimitReader(f, (10<<20)+1))
		f.Close()
		if readErr != nil || len(fileBytes) > 10<<20 {
			http.Error(w, "Berkas bukti belum dapat dibaca atau melebihi 10 MB. Silakan coba berkas yang lebih kecil atau kirim laporan tanpa lampiran terlebih dahulu.", http.StatusBadRequest)
			return
		}

		if len(fileBytes) == 0 {
			continue
		}

		mimeType, vErr := security.ValidateEvidenceFile(fileBytes, fileHeader.Filename)
		if vErr != nil {
			// Lewati berkas berbahaya / tidak didukung demi keamanan sistem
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
				MimeType:           mimeType,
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

// DeleteReport menghapus laporan dan bukti setelah Kode Kasus serta PIN diverifikasi.
func (h *ReportHandler) DeleteReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Metode tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		CaseCode string `json:"case_code"`
		PIN      string `json:"pin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Data permintaan belum dapat dibaca. Silakan periksa kembali.",
		})
		return
	}

	req.CaseCode = strings.ToUpper(strings.TrimSpace(req.CaseCode))
	req.PIN = strings.TrimSpace(req.PIN)
	if req.CaseCode == "" || req.PIN == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Kode Kasus dan PIN diperlukan untuk melanjutkan.",
		})
		return
	}

	if !h.limiter.Allow(req.CaseCode) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Terlalu banyak percobaan. Silakan coba kembali setelah beberapa saat.",
		})
		return
	}

	report, err := h.store.GetReportByCaseCode(req.CaseCode)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Laporan tidak ditemukan. Kamu tetap aman dan dapat memeriksa kembali data yang dimiliki.",
		})
		return
	}
	if !security.VerifyPIN(req.PIN, report.PINHash) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "PIN belum sesuai. Silakan coba lagi dengan aman.",
		})
		return
	}

	h.limiter.Reset(req.CaseCode)
	for _, evidence := range report.EvidenceFiles {
		if evidence.CloudinaryPublicID != "" && h.cloudinary != nil {
			if err := h.cloudinary.DeleteFile(evidence.CloudinaryPublicID); err != nil {
				_ = h.store.RecordOrphanFile(evidence.CloudinaryPublicID, evidence.StorageProvider, "report_deletion_failed")
			}
		}
	}

	if err := h.store.DeleteReport(req.CaseCode); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Laporan belum dapat dihapus. Silakan coba kembali.",
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Laporan beserta riwayat dan bukti terkait telah dihapus.",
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
		// TrackStatus memakai kredensial kasus (case_code + PIN), bukan JWT akun.
		// Gunakan 400 agar interceptor JWT di client tidak menghapus sesi login user.
		http.Error(w, "PIN salah", http.StatusBadRequest)
		return
	}

	h.limiter.Reset(req.CaseCode)

	// Kembalikan token sesi kasus sementara untuk pelapor anonim (opsional, bisa juga merender halaman langsung)
	// Di sini kita kembalikan JSON data pelacakan
	w.Header().Set("Content-Type", "application/json")
	writeTrackStatusResponse(w, report)
}

func writeTrackStatusResponse(w http.ResponseWriter, report *models.Report) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":        true,
		"case_code":      report.CaseCode,
		"status":         report.Status,
		"priority_level": report.PriorityLevel,
		"status_history": report.StatusHistory,
		"evidence_count": len(report.EvidenceFiles),
		"evidence_files": report.EvidenceFiles,
	})
}

// TrackUserStatus melacak laporan milik akun login tanpa memerlukan PIN kasus.
func (h *ReportHandler) TrackUserStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	claims := middleware.GetClaims(r)
	if claims == nil {
		return
	}
	var req struct {
		CaseCode string `json:"case_code"`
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
	accountHash := security.HashAccountForProtectedReport(claims.UserID, h.cfg.AccountHashSalt)
	if report.ReporterAccountHash == "" || report.ReporterAccountHash != accountHash {
		http.Error(w, "Laporan tidak terhubung dengan akun ini.", http.StatusForbidden)
		return
	}
	h.limiter.Reset(req.CaseCode)
	writeTrackStatusResponse(w, report)
}

// GetMyReportsInfo mengembalikan metadata riwayat akun tanpa membuka isi laporan.
func (h *ReportHandler) GetMyReportsInfo(w http.ResponseWriter, r *http.Request) {
	claims := middleware.GetClaims(r)
	if claims == nil {
		return
	}
	user, err := h.store.GetUserByID(claims.UserID)
	if err != nil || !user.IsActive {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "message": "Akun Anda saat ini tidak aktif atau tidak ditemukan."})
		return
	}
	var university interface{}
	if user.UniversityID != "" {
		university, _ = h.store.GetUniversityByID(user.UniversityID, false)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":              true,
		"university":           university,
		"university_id":        user.UniversityID,
		"history_locked":       user.HistoryLockPINSet,
		"history_lock_pin_set": user.HistoryLockPINSet,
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

	user, err := h.store.GetUserByID(claims.UserID)
	if err != nil || !user.IsActive {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Akun Anda saat ini dinonaktifkan atau tidak ditemukan.",
		})
		return
	}

	// Cek apakah akun memiliki proteksi Kunci Riwayat (History Lock)
	if user.HistoryLockPINSet {
		providedPIN := strings.TrimSpace(r.Header.Get("X-History-Lock-PIN"))
		if providedPIN == "" {
			providedPIN = strings.TrimSpace(r.URL.Query().Get("pin"))
		}
		if providedPIN == "" {
			providedPIN = strings.TrimSpace(r.URL.Query().Get("history_lock_pin"))
		}

		if providedPIN == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusLocked) // HTTP 423 Locked
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success":        false,
				"history_locked": true,
				"message":        "Riwayat laporan terlindungi oleh Kunci Riwayat. Silakan masukkan PIN melalui endpoint /api/reports/my-reports/unlock atau sertakan header X-History-Lock-PIN.",
			})
			return
		}

		valid, _ := h.store.VerifyHistoryLockPIN(claims.UserID, providedPIN)
		if !valid {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": "PIN Kunci Riwayat tidak cocok. Silakan periksa kembali.",
			})
			return
		}
	}

	accountHash := security.HashAccountForProtectedReport(claims.UserID, h.cfg.AccountHashSalt)
	reports, err := h.store.GetReportsByAccountHash(accountHash)
	if err != nil {
		http.Error(w, "Gagal mengambil riwayat laporan", http.StatusInternalServerError)
		return
	}
	for i := range reports {
		reports[i].InternalNotes = nil
	}

	params := parsePagination(r)
	pageItems, total, totalPages := paginateSlice(reports, params)
	response := paginationFields(params, total, totalPages)
	response["success"] = true
	response["count"] = len(pageItems)
	response["data"] = pageItems
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// UnlockMyReports membuka kunci riwayat laporan menggunakan verifikasi PIN
func (h *ReportHandler) UnlockMyReports(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	claims := middleware.GetClaims(r)
	if claims == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Silakan login terlebih dahulu untuk membuka kunci riwayat.",
		})
		return
	}

	user, err := h.store.GetUserByID(claims.UserID)
	if err != nil || !user.IsActive {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Akun Anda saat ini dinonaktifkan atau tidak ditemukan.",
		})
		return
	}

	var req struct {
		PIN            string `json:"pin"`
		HistoryLockPIN string `json:"history_lock_pin"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	pin := strings.TrimSpace(req.PIN)
	if pin == "" {
		pin = strings.TrimSpace(req.HistoryLockPIN)
	}

	if user.HistoryLockPINSet {
		valid, _ := h.store.VerifyHistoryLockPIN(claims.UserID, pin)
		if !valid {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": "PIN Kunci Riwayat salah. Silakan periksa kembali.",
			})
			return
		}
	}

	accountHash := security.HashAccountForProtectedReport(claims.UserID, h.cfg.AccountHashSalt)
	reports, err := h.store.GetReportsByAccountHash(accountHash)
	if err != nil {
		http.Error(w, "Gagal mengambil riwayat laporan", http.StatusInternalServerError)
		return
	}
	for i := range reports {
		reports[i].InternalNotes = nil
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":  true,
		"unlocked": true,
		"count":    len(reports),
		"data":     reports,
		"message":  "Riwayat laporan berhasil dibuka.",
	})
}
