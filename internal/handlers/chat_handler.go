package handlers

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"ruangaman/internal/cloudinary"
	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

type ChatHandler struct {
	store           *database.Store
	accountHashSalt string
	limiter         *security.CasePINRateLimiter
	cloudinary      *cloudinary.Service
}

func NewChatHandler(store *database.Store, accountHashSalt string, cld *cloudinary.Service) *ChatHandler {
	return &ChatHandler{
		store:           store,
		accountHashSalt: accountHashSalt,
		limiter:         security.NewCasePINRateLimiter(),
		cloudinary:      cld,
	}
}

func writeChatError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"message": message,
	})
}

// ChatAuth menangani otorisasi chat melalui JWT pemilik laporan, JWT Satgas, atau PIN kasus.
func (h *ChatHandler) verifyChatAuth(r *http.Request, caseCode, pin string) (bool, string, string) {
	caseCode = strings.ToUpper(strings.TrimSpace(caseCode))
	pin = strings.TrimSpace(pin)
	if caseCode == "" {
		return false, "", ""
	}

	claims := middleware.GetClaims(r)
	report, err := h.store.GetReportByCaseCode(caseCode)
	if err != nil {
		return false, "", ""
	}
	if claims != nil && claims.Role == models.RoleSuperAdmin {
		return true, "satgas", claims.DisplayName
	}
	if claims != nil && claims.Role == models.RoleSatgas {
		user, err := h.store.GetUserByID(claims.UserID)
		if err != nil || !user.IsActive || user.Role != models.RoleSatgas || user.UniversityID == "" || user.UniversityID != report.UniversityID {
			return false, "", ""
		}
		if _, err := h.store.GetUniversityByID(user.UniversityID, true); err != nil {
			return false, "", ""
		}
		return true, "satgas", claims.DisplayName
	}
	if claims != nil && (claims.Role == models.RolePelapor || claims.Role == models.RoleSaksi) {
		accountHash := security.HashAccountForProtectedReport(claims.UserID, h.accountHashSalt)
		if report.ReporterAccountHash != "" && report.ReporterAccountHash == accountHash {
			return true, "pelapor", claims.DisplayName
		}
	}

	if pin != "" {
		if !h.limiter.Allow(caseCode) {
			return false, "", ""
		}
		if security.VerifyPIN(pin, report.PINHash) {
			h.limiter.Reset(caseCode)
			return true, "pelapor", "Pelapor"
		}
	}
	return false, "", ""
}

func (h *ChatHandler) GetMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeChatError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan.")
		return
	}

	caseCode := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("case_code")))
	pin := strings.TrimSpace(r.URL.Query().Get("pin"))

	authorized, _, _ := h.verifyChatAuth(r, caseCode, pin)
	if !authorized {
		writeChatError(w, http.StatusUnauthorized, "Akses chat tidak dapat diverifikasi. Silakan periksa Kode Kasus dan PIN atau sesi login Anda.")
		return
	}

	msgs, err := h.store.GetChatMessages(caseCode)
	if err != nil {
		writeChatError(w, http.StatusInternalServerError, "Gagal mengambil pesan. Silakan coba kembali.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": msgs})
}

func firstChatAttachmentFile(r *http.Request) (multipart.File, *multipart.FileHeader, error) {
	for _, field := range []string{"attachment", "file", "evidence_file"} {
		file, header, err := r.FormFile(field)
		if err == nil {
			return file, header, nil
		}
	}
	return nil, nil, http.ErrMissingFile
}

func detectChatMimeType(fileBytes []byte, header *multipart.FileHeader) string {
	sample := fileBytes
	if len(sample) > 512 {
		sample = sample[:512]
	}
	detected := http.DetectContentType(sample)
	if detected == "application/octet-stream" && header != nil {
		if ct := strings.TrimSpace(header.Header.Get("Content-Type")); ct != "" {
			return ct
		}
	}
	return detected
}

func (h *ChatHandler) SendMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeChatError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan.")
		return
	}

	var (
		caseCode string
		pin      string
		message  string
		msg      = &models.ChatMessage{}
	)

	contentType := r.Header.Get("Content-Type")
	if strings.HasPrefix(contentType, "multipart/form-data") {
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			writeChatError(w, http.StatusBadRequest, "Berkas atau formulir pesan belum dapat diproses (maksimal 10 MB).")
			return
		}
		caseCode = strings.ToUpper(strings.TrimSpace(r.FormValue("case_code")))
		pin = strings.TrimSpace(r.FormValue("pin"))
		message = strings.TrimSpace(r.FormValue("message"))

		authorized, role, alias := h.verifyChatAuth(r, caseCode, pin)
		if !authorized {
			writeChatError(w, http.StatusUnauthorized, "Akses chat tidak dapat diverifikasi. Silakan periksa Kode Kasus dan PIN atau sesi login Anda.")
			return
		}
		msg.SenderRole = role
		msg.SenderAlias = alias

		file, fileHeader, err := firstChatAttachmentFile(r)
		if err == nil {
			defer file.Close()
			if h.cloudinary == nil {
				writeChatError(w, http.StatusInternalServerError, "Layanan unggah lampiran belum siap. Silakan coba kembali.")
				return
			}
			fileBytes, readErr := io.ReadAll(io.LimitReader(file, (10<<20)+1))
			if readErr != nil || len(fileBytes) == 0 {
				writeChatError(w, http.StatusBadRequest, "Berkas lampiran kosong atau tidak dapat dibaca.")
				return
			}
			if len(fileBytes) > 10<<20 {
				writeChatError(w, http.StatusBadRequest, "Ukuran berkas lampiran melebihi batas 10 MB.")
				return
			}

			upRes, upErr := h.cloudinary.UploadFile(fileBytes, fileHeader.Filename)
			if upErr != nil {
				writeChatError(w, http.StatusInternalServerError, "Lampiran belum dapat diunggah saat ini. Silakan coba kembali.")
				return
			}

			msg.AttachmentURL = upRes.SecureURL
			msg.AttachmentName = fileHeader.Filename
			msg.AttachmentMimeType = detectChatMimeType(fileBytes, fileHeader)
			msg.AttachmentSize = upRes.Bytes
			msg.AttachmentSHA256 = security.ComputeSHA256(fileBytes)
			msg.StorageProvider = upRes.StorageProvider
		} else if vaultKey := strings.TrimSpace(r.FormValue("vault_key")); vaultKey != "" {
			if ef, vErr := h.store.GetEvidenceByVaultKey(vaultKey); vErr == nil {
				msg.AttachmentURL = ef.FileURL
				msg.AttachmentName = ef.FileName
				msg.AttachmentMimeType = ef.MimeType
				msg.AttachmentSize = ef.FileSize
				msg.AttachmentSHA256 = ef.SHA256Hash
				msg.StorageProvider = ef.StorageProvider
			}
		}
	} else {
		var req struct {
			CaseCode           string `json:"case_code"`
			PIN                string `json:"pin"`
			Message            string `json:"message"`
			VaultKey           string `json:"vault_key"`
			AttachmentURL      string `json:"attachment_url"`
			AttachmentName     string `json:"attachment_name"`
			AttachmentMimeType string `json:"attachment_mime_type"`
			AttachmentSize     int64  `json:"attachment_size"`
			AttachmentSHA256   string `json:"attachment_sha256"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeChatError(w, http.StatusBadRequest, "Format pesan belum dapat dibaca. Silakan periksa kembali.")
			return
		}
		caseCode = strings.ToUpper(strings.TrimSpace(req.CaseCode))
		pin = strings.TrimSpace(req.PIN)
		message = strings.TrimSpace(req.Message)

		authorized, role, alias := h.verifyChatAuth(r, caseCode, pin)
		if !authorized {
			writeChatError(w, http.StatusUnauthorized, "Akses chat tidak dapat diverifikasi. Silakan periksa Kode Kasus dan PIN atau sesi login Anda.")
			return
		}
		msg.SenderRole = role
		msg.SenderAlias = alias
		msg.AttachmentURL = strings.TrimSpace(req.AttachmentURL)
		msg.AttachmentName = strings.TrimSpace(req.AttachmentName)
		msg.AttachmentMimeType = strings.TrimSpace(req.AttachmentMimeType)
		msg.AttachmentSize = req.AttachmentSize
		msg.AttachmentSHA256 = strings.TrimSpace(req.AttachmentSHA256)

		if msg.AttachmentURL == "" && strings.TrimSpace(req.VaultKey) != "" {
			if ef, err := h.store.GetEvidenceByVaultKey(req.VaultKey); err == nil {
				msg.AttachmentURL = ef.FileURL
				msg.AttachmentName = ef.FileName
				msg.AttachmentMimeType = ef.MimeType
				msg.AttachmentSize = ef.FileSize
				msg.AttachmentSHA256 = ef.SHA256Hash
				msg.StorageProvider = ef.StorageProvider
			}
		}
	}

	if message == "" && msg.AttachmentURL == "" {
		writeChatError(w, http.StatusBadRequest, "Pesan atau lampiran masih kosong. Silakan tulis pesan atau pilih berkas yang ingin dikirim.")
		return
	}

	msg.ID = security.GenerateID("msg")
	msg.CaseCode = caseCode
	msg.Message = message

	if err := h.store.SaveChatMessage(msg); err != nil {
		writeChatError(w, http.StatusInternalServerError, "Pesan belum dapat dikirim saat ini. Silakan coba kembali.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": msg})
}
