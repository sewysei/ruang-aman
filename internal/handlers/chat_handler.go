package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"

	"ruangaman/internal/cloudinary"
	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

type ChatHub struct {
	mu          sync.RWMutex
	subscribers map[string]map[chan models.ChatMessage]struct{}
}

func newChatHub() *ChatHub {
	return &ChatHub{
		subscribers: make(map[string]map[chan models.ChatMessage]struct{}),
	}
}

func (h *ChatHub) Subscribe(caseCode string) chan models.ChatMessage {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan models.ChatMessage, 10)
	if _, ok := h.subscribers[caseCode]; !ok {
		h.subscribers[caseCode] = make(map[chan models.ChatMessage]struct{})
	}
	h.subscribers[caseCode][ch] = struct{}{}
	return ch
}

func (h *ChatHub) Unsubscribe(caseCode string, ch chan models.ChatMessage) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if subs, ok := h.subscribers[caseCode]; ok {
		delete(subs, ch)
		close(ch)
		if len(subs) == 0 {
			delete(h.subscribers, caseCode)
		}
	}
}

func (h *ChatHub) Broadcast(caseCode string, msg models.ChatMessage) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if subs, ok := h.subscribers[caseCode]; ok {
		for ch := range subs {
			select {
			case ch <- msg:
			default:
			}
		}
	}
}

type ChatHandler struct {
	store           *database.Store
	accountHashSalt string
	limiter         *security.CasePINRateLimiter
	cloudinary      *cloudinary.Service
	hub             *ChatHub
}

func NewChatHandler(store *database.Store, accountHashSalt string, cld *cloudinary.Service) *ChatHandler {
	return &ChatHandler{
		store:           store,
		accountHashSalt: accountHashSalt,
		limiter:         security.NewCasePINRateLimiter(),
		cloudinary:      cld,
		hub:             newChatHub(),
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

	authorized, role, _ := h.verifyChatAuth(r, caseCode, pin)
	if !authorized {
		writeChatError(w, http.StatusUnauthorized, "Akses chat tidak dapat diverifikasi. Silakan periksa Kode Kasus dan PIN atau sesi login Anda.")
		return
	}

	msgs, err := h.store.GetChatMessages(caseCode)
	if err != nil {
		writeChatError(w, http.StatusInternalServerError, "Gagal mengambil pesan. Silakan coba kembali.")
		return
	}

	// Tandai otomatis pesan dari lawan bicara sebagai terbaca
	_, _ = h.store.MarkChatMessagesRead(caseCode, role)

	params := parsePagination(r)
	pageItems, total, totalPages := paginateSlice(msgs, params)
	response := paginationFields(params, total, totalPages)
	response["success"] = true
	response["data"] = pageItems
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// MarkAsRead menandai pesan-pesan dalam kasus sebagai terbaca secara eksplisit
func (h *ChatHandler) MarkAsRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeChatError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan.")
		return
	}

	var req struct {
		CaseCode string `json:"case_code"`
		PIN      string `json:"pin"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	caseCode := strings.ToUpper(strings.TrimSpace(req.CaseCode))
	pin := strings.TrimSpace(req.PIN)

	authorized, role, _ := h.verifyChatAuth(r, caseCode, pin)
	if !authorized {
		writeChatError(w, http.StatusUnauthorized, "Akses chat tidak dapat diverifikasi.")
		return
	}

	count, err := h.store.MarkChatMessagesRead(caseCode, role)
	if err != nil {
		writeChatError(w, http.StatusInternalServerError, "Gagal memperbarui status terbaca.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":      true,
		"marked_count": count,
		"message":      "Pesan berhasil ditandai sebagai terbaca.",
	})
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

			mimeType, vErr := security.ValidateEvidenceFile(fileBytes, fileHeader.Filename)
			if vErr != nil {
				writeChatError(w, http.StatusBadRequest, vErr.Error())
				return
			}

			upRes, upErr := h.cloudinary.UploadFile(fileBytes, fileHeader.Filename)
			if upErr != nil {
				writeChatError(w, http.StatusInternalServerError, "Lampiran belum dapat diunggah saat ini. Silakan coba kembali.")
				return
			}

			msg.AttachmentURL = upRes.SecureURL
			msg.AttachmentName = fileHeader.Filename
			msg.AttachmentMimeType = mimeType
			msg.AttachmentSize = upRes.Bytes
			msg.AttachmentSHA256 = security.ComputeSHA256(fileBytes)
			msg.StorageProvider = upRes.StorageProvider
		} else {
			vaultKeys := security.ExtractVaultKeys(r.FormValue("vault_key"), r.FormValue("vault_keys"))
			for _, vk := range vaultKeys {
				claimed, _ := h.store.ClaimVaultFiles(vk, caseCode)
				if msg.AttachmentURL == "" && len(claimed) > 0 {
					msg.AttachmentURL = claimed[0].FileURL
					msg.AttachmentName = claimed[0].FileName
					msg.AttachmentMimeType = claimed[0].MimeType
					msg.AttachmentSize = claimed[0].FileSize
					msg.AttachmentSHA256 = claimed[0].SHA256Hash
					msg.StorageProvider = claimed[0].StorageProvider
				} else if msg.AttachmentURL == "" {
					if ef, vErr := h.store.GetEvidenceByVaultKey(vk); vErr == nil {
						msg.AttachmentURL = ef.FileURL
						msg.AttachmentName = ef.FileName
						msg.AttachmentMimeType = ef.MimeType
						msg.AttachmentSize = ef.FileSize
						msg.AttachmentSHA256 = ef.SHA256Hash
						msg.StorageProvider = ef.StorageProvider
					}
				}
			}
		}
	} else {
		var req struct {
			CaseCode           string      `json:"case_code"`
			PIN                string      `json:"pin"`
			Message            string      `json:"message"`
			VaultKey           string      `json:"vault_key"`
			VaultKeys          interface{} `json:"vault_keys"`
			AttachmentURL      string      `json:"attachment_url"`
			AttachmentName     string      `json:"attachment_name"`
			AttachmentMimeType string      `json:"attachment_mime_type"`
			AttachmentSize     int64       `json:"attachment_size"`
			AttachmentSHA256   string      `json:"attachment_sha256"`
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

		var allVaultKeys []string
		if strings.TrimSpace(req.VaultKey) != "" {
			allVaultKeys = append(allVaultKeys, strings.TrimSpace(req.VaultKey))
		}
		if req.VaultKeys != nil {
			switch v := req.VaultKeys.(type) {
			case string:
				allVaultKeys = append(allVaultKeys, security.ExtractVaultKeys("", v)...)
			case []interface{}:
				for _, item := range v {
					if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
						allVaultKeys = append(allVaultKeys, strings.TrimSpace(s))
					}
				}
			}
		}

		for _, vk := range allVaultKeys {
			claimed, _ := h.store.ClaimVaultFiles(vk, caseCode)
			if msg.AttachmentURL == "" && len(claimed) > 0 {
				msg.AttachmentURL = claimed[0].FileURL
				msg.AttachmentName = claimed[0].FileName
				msg.AttachmentMimeType = claimed[0].MimeType
				msg.AttachmentSize = claimed[0].FileSize
				msg.AttachmentSHA256 = claimed[0].SHA256Hash
				msg.StorageProvider = claimed[0].StorageProvider
			} else if msg.AttachmentURL == "" {
				if ef, err := h.store.GetEvidenceByVaultKey(vk); err == nil {
					msg.AttachmentURL = ef.FileURL
					msg.AttachmentName = ef.FileName
					msg.AttachmentMimeType = ef.MimeType
					msg.AttachmentSize = ef.FileSize
					msg.AttachmentSHA256 = ef.SHA256Hash
					msg.StorageProvider = ef.StorageProvider
				}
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

	h.hub.Broadcast(msg.CaseCode, *msg)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": msg})
}

// StreamMessages menyediakan transport Server-Sent Events (SSE) untuk pesan chat real-time
func (h *ChatHandler) StreamMessages(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeChatError(w, http.StatusInternalServerError, "Streaming SSE tidak didukung oleh lingkungan server ini.")
		return
	}

	caseCode := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("case_code")))
	pin := strings.TrimSpace(r.URL.Query().Get("pin"))

	authorized, _, _ := h.verifyChatAuth(r, caseCode, pin)
	if !authorized {
		writeChatError(w, http.StatusUnauthorized, "Akses chat tidak dapat diverifikasi. Silakan periksa Kode Kasus dan PIN atau sesi login Anda.")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	fmt.Fprintf(w, "event: connected\ndata: {\"status\":\"connected\",\"case_code\":\"%s\"}\n\n", caseCode)
	flusher.Flush()

	msgChan := h.hub.Subscribe(caseCode)
	defer h.hub.Unsubscribe(caseCode, msgChan)

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-msgChan:
			if !ok {
				return
			}
			data, err := json.Marshal(msg)
			if err == nil {
				fmt.Fprintf(w, "event: message\ndata: %s\n\n", string(data))
				flusher.Flush()
			}
		case <-ticker.C:
			fmt.Fprintf(w, ": keep-alive\n\n")
			flusher.Flush()
		}
	}
}
