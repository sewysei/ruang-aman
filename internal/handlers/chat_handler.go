package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

type ChatHandler struct {
	store           *database.Store
	accountHashSalt string
	limiter         *security.CasePINRateLimiter
}

func NewChatHandler(store *database.Store, accountHashSalt string) *ChatHandler {
	return &ChatHandler{
		store:           store,
		accountHashSalt: accountHashSalt,
		limiter:         security.NewCasePINRateLimiter(),
	}
}

// ChatAuth menangani otorisasi chat melalui JWT pemilik laporan, JWT Satgas, atau PIN kasus.
func (h *ChatHandler) verifyChatAuth(r *http.Request, caseCode, pin string) (bool, string, string) {
	caseCode = strings.ToUpper(strings.TrimSpace(caseCode))
	pin = strings.TrimSpace(pin)
	if caseCode == "" {
		return false, "", ""
	}

	claims := middleware.GetClaims(r)
	if claims != nil && (claims.Role == models.RoleSatgas || claims.Role == models.RoleSuperAdmin) {
		return true, "satgas", claims.DisplayName
	}

	report, err := h.store.GetReportByCaseCode(caseCode)
	if err != nil {
		return false, "", ""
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
	caseCode := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("case_code")))
	pin := strings.TrimSpace(r.URL.Query().Get("pin"))

	authorized, _, _ := h.verifyChatAuth(r, caseCode, pin)
	if !authorized {
		http.Error(w, "Akses chat ditolak", http.StatusUnauthorized)
		return
	}

	msgs, err := h.store.GetChatMessages(caseCode)
	if err != nil {
		http.Error(w, "Gagal mengambil pesan", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": msgs})
}

func (h *ChatHandler) SendMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CaseCode string `json:"case_code"`
		PIN      string `json:"pin"`
		Message  string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid data", http.StatusBadRequest)
		return
	}
	req.CaseCode = strings.ToUpper(strings.TrimSpace(req.CaseCode))
	req.PIN = strings.TrimSpace(req.PIN)

	authorized, role, alias := h.verifyChatAuth(r, req.CaseCode, req.PIN)
	if !authorized {
		http.Error(w, "Akses chat ditolak", http.StatusUnauthorized)
		return
	}

	msg := &models.ChatMessage{
		ID:          security.GenerateID("msg"),
		CaseCode:    req.CaseCode,
		SenderRole:  role,
		SenderAlias: alias,
		Message:     req.Message,
	}

	if err := h.store.SaveChatMessage(msg); err != nil {
		http.Error(w, "Gagal mengirim pesan", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": msg})
}
