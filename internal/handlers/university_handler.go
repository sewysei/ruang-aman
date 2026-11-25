package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

type UniversityHandler struct {
	store *database.Store
}

func NewUniversityHandler(store *database.Store) *UniversityHandler {
	return &UniversityHandler{store: store}
}

func writeUniversityResponse(w http.ResponseWriter, status int, payload map[string]interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *UniversityHandler) GetUniversities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeUniversityResponse(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"success": false, "message": "Metode permintaan belum didukung.",
		})
		return
	}
	universities, err := h.store.ListUniversities(true)
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Daftar universitas belum dapat dimuat. Silakan coba kembali.",
		})
		return
	}
	writeUniversityResponse(w, http.StatusOK, map[string]interface{}{"success": true, "data": universities})
}

func (h *UniversityHandler) CreateApplication(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeUniversityResponse(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"success": false, "message": "Metode permintaan belum didukung.",
		})
		return
	}
	claims := middleware.GetClaims(r)
	if claims == nil {
		writeUniversityResponse(w, http.StatusUnauthorized, map[string]interface{}{
			"success": false, "message": "Silakan login untuk mengajukan penambahan universitas.",
		})
		return
	}

	var req struct {
		Name         string `json:"name"`
		City         string `json:"city"`
		Province     string `json:"province"`
		ContactName  string `json:"contact_name"`
		ContactEmail string `json:"contact_email"`
		ContactPhone string `json:"contact_phone"`
		Reason       string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Data pengajuan belum dapat dibaca. Silakan periksa kembali.",
		})
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.City = strings.TrimSpace(req.City)
	req.Province = strings.TrimSpace(req.Province)
	req.ContactName = strings.TrimSpace(req.ContactName)
	req.ContactEmail = strings.TrimSpace(req.ContactEmail)
	req.ContactPhone = strings.TrimSpace(req.ContactPhone)
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Name == "" || req.ContactName == "" || req.Reason == "" {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Nama universitas, nama pemohon, dan alasan pengajuan masih perlu dilengkapi.",
		})
		return
	}
	if user, err := h.store.GetUserByID(claims.UserID); err != nil || !user.IsActive || (user.Role != models.RolePelapor && user.Role != models.RoleSaksi) {
		writeUniversityResponse(w, http.StatusForbidden, map[string]interface{}{
			"success": false, "message": "Akun ini belum dapat mengajukan universitas. Silakan gunakan akun pelapor atau saksi.",
		})
		return
	}

	all, err := h.store.ListUniversities(false)
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Data universitas belum dapat diperiksa. Silakan coba kembali.",
		})
		return
	}
	for _, university := range all {
		if strings.EqualFold(strings.TrimSpace(university.Name), req.Name) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Universitas tersebut sudah terdaftar. Silakan pilih universitas yang tersedia.",
			})
			return
		}
	}

	applications, err := h.store.GetUniversityApplications()
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Status pengajuan belum dapat diperiksa. Silakan coba kembali.",
		})
		return
	}
	for _, application := range applications {
		if application.ApplicantUserID == claims.UserID && application.Status == "pending" {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Pengajuan Anda masih ditinjau. Anda dapat menunggu kabar sebelum mengirim pengajuan baru.",
			})
			return
		}
	}

	application := &models.UniversityApplication{
		ID: security.GenerateID("una"), ApplicantUserID: claims.UserID, UniversityName: req.Name,
		City: req.City, Province: req.Province, ContactName: req.ContactName, ContactEmail: req.ContactEmail,
		ContactPhone: req.ContactPhone, Reason: req.Reason,
	}
	if err := h.store.CreateUniversityApplication(application); err != nil {
		if errors.Is(err, database.ErrUniversityApplicationPending) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Pengajuan Anda masih ditinjau. Anda dapat menunggu kabar sebelum mengirim pengajuan baru.",
			})
			return
		}
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Pengajuan belum dapat disimpan. Silakan coba kembali.",
		})
		return
	}
	h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "SUBMIT_UNIVERSITY_APPLICATION", "", "Mengajukan universitas "+application.ID)
	writeUniversityResponse(w, http.StatusCreated, map[string]interface{}{
		"success": true, "message": "Pengajuan universitas telah diterima untuk ditinjau.",
		"data": application,
	})
}

func (h *UniversityHandler) GetAdminUniversities(w http.ResponseWriter, r *http.Request) {
	universities, err := h.store.ListUniversities(false)
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Daftar universitas belum dapat dimuat. Silakan coba kembali.",
		})
		return
	}
	writeUniversityResponse(w, http.StatusOK, map[string]interface{}{"success": true, "data": universities})
}

func (h *UniversityHandler) CreateUniversity(w http.ResponseWriter, r *http.Request) {
	var university models.University
	if err := json.NewDecoder(r.Body).Decode(&university); err != nil {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Data universitas belum dapat dibaca. Silakan periksa kembali.",
		})
		return
	}
	university.Name = strings.TrimSpace(university.Name)
	university.City = strings.TrimSpace(university.City)
	university.Province = strings.TrimSpace(university.Province)
	if university.Name == "" {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Nama universitas masih perlu dilengkapi.",
		})
		return
	}
	existing, err := h.store.ListUniversities(false)
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Data universitas belum dapat diperiksa. Silakan coba kembali.",
		})
		return
	}
	for _, item := range existing {
		if strings.EqualFold(strings.TrimSpace(item.Name), university.Name) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Universitas tersebut sudah terdaftar.",
			})
			return
		}
	}
	if err := h.store.CreateUniversity(&university); err != nil {
		if errors.Is(err, database.ErrUniversityAlreadyExists) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Universitas tersebut sudah terdaftar.",
			})
			return
		}
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Universitas belum dapat ditambahkan. Silakan coba kembali.",
		})
		return
	}
	if claims := middleware.GetClaims(r); claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "CREATE_UNIVERSITY", "", "Menambahkan universitas "+university.ID)
	}
	writeUniversityResponse(w, http.StatusCreated, map[string]interface{}{
		"success": true, "message": "Universitas berhasil ditambahkan.", "data": university,
	})
}

func (h *UniversityHandler) GetApplications(w http.ResponseWriter, r *http.Request) {
	applications, err := h.store.GetUniversityApplications()
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Pengajuan universitas belum dapat dimuat. Silakan coba kembali.",
		})
		return
	}
	writeUniversityResponse(w, http.StatusOK, map[string]interface{}{"success": true, "data": applications})
}

func (h *UniversityHandler) ReviewApplication(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Decision   string `json:"decision"`
		ReviewNote string `json:"review_note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Data peninjauan belum dapat dibaca. Silakan periksa kembali.",
		})
		return
	}
	req.Decision = strings.ToLower(strings.TrimSpace(req.Decision))
	req.ReviewNote = strings.TrimSpace(req.ReviewNote)
	if req.Decision != "approve" && req.Decision != "reject" {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Pilih persetujuan atau penolakan untuk melanjutkan.",
		})
		return
	}
	application, err := h.store.ReviewUniversityApplication(r.PathValue("id"), req.Decision, req.ReviewNote)
	if err != nil {
		status := http.StatusInternalServerError
		message := "Pengajuan belum dapat ditinjau. Silakan coba kembali."
		if errors.Is(err, database.ErrUniversityApplicationNotFound) {
			status = http.StatusNotFound
			message = "Pengajuan universitas tidak ditemukan."
		} else if errors.Is(err, database.ErrUniversityAlreadyExists) || errors.Is(err, database.ErrUniversityApplicationReviewed) {
			status = http.StatusConflict
			message = "Pengajuan sudah ditinjau atau universitas telah terdaftar."
		} else if errors.Is(err, database.ErrUniversityApplicantIneligible) {
			status = http.StatusConflict
			message = "Akun pemohon tidak lagi dapat menerima penetapan Satgas. Periksa status akun sebelum meninjau permohonan."
		}
		writeUniversityResponse(w, status, map[string]interface{}{"success": false, "message": message})
		return
	}
	if claims := middleware.GetClaims(r); claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "REVIEW_UNIVERSITY_APPLICATION", "", "Meninjau pengajuan "+application.ID+": "+application.Status)
	}
	message := "Pengajuan telah ditolak."
	if req.Decision == "approve" {
		message = "Universitas disetujui dan akun pemohon telah menjadi Satgas. Pemohon perlu login kembali untuk memperbarui sesi."
	}
	writeUniversityResponse(w, http.StatusOK, map[string]interface{}{
		"success": true, "message": message, "data": application,
	})
}

func (h *UniversityHandler) AssignLegacyReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UniversityID string `json:"university_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Pilihan universitas belum dapat dibaca. Silakan periksa kembali.",
		})
		return
	}
	req.UniversityID = strings.TrimSpace(req.UniversityID)
	university, err := h.store.GetUniversityByID(req.UniversityID, true)
	if err != nil {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Universitas belum tersedia. Silakan pilih universitas aktif.",
		})
		return
	}
	caseCode := strings.ToUpper(strings.TrimSpace(r.PathValue("case_code")))
	if caseCode == "" {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Kode Kasus masih diperlukan untuk menautkan laporan lama.",
		})
		return
	}
	if err := h.store.SetReportUniversityIfUnset(caseCode, university.ID); err != nil {
		if errors.Is(err, database.ErrReportNotFound) {
			writeUniversityResponse(w, http.StatusNotFound, map[string]interface{}{
				"success": false, "message": "Laporan yang akan ditautkan tidak ditemukan.",
			})
			return
		}
		if errors.Is(err, database.ErrReportUniversityAlreadySet) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Laporan ini sudah terhubung ke universitas dan tidak dapat dipindahkan melalui proses migrasi.",
			})
			return
		}
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Laporan belum dapat ditautkan. Silakan coba kembali.",
		})
		return
	}
	if claims := middleware.GetClaims(r); claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "ASSIGN_LEGACY_REPORT_UNIVERSITY", caseCode, "Menautkan laporan lama ke "+university.ID)
	}
	writeUniversityResponse(w, http.StatusOK, map[string]interface{}{
		"success": true, "message": "Laporan lama berhasil ditautkan ke universitas.",
		"case_code": caseCode, "university_id": university.ID,
	})
}
