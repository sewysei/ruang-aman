package handlers

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/email"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

type AuthHandler struct {
	store              *database.Store
	cfg                *config.Config
	verificationSender interface {
		SendVerificationLink(recipient, name, link string) error
	}
}

func NewAuthHandler(store *database.Store, cfg *config.Config) *AuthHandler {
	return &AuthHandler{store: store, cfg: cfg, verificationSender: email.NewService(cfg)}
}

func (h *AuthHandler) sendVerificationLink(user *models.User) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	if err := h.store.IssueEmailVerification(user.ID, hex.EncodeToString(hash[:]), time.Now().UTC().Add(30*time.Minute)); err != nil {
		return err
	}
	link := strings.TrimRight(h.cfg.PublicAPIBaseURL, "/") + "/api/auth/verify-email?token=" + url.QueryEscape(token)
	return h.verificationSender.SendVerificationLink(user.Email, user.DisplayName, link)
}

func writeAuthError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"message": message,
	})
}

// Register menangani pendaftaran akun pengguna baru (Pelapor / Saksi / Pengguna Kampus)
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan. Silakan gunakan POST.")
		return
	}

	var req struct {
		Username     string `json:"username"`
		Password     string `json:"password"`
		DisplayName  string `json:"display_name"`
		Email        string `json:"email"`
		Phone        string `json:"phone"`
		UniversityID string `json:"university_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "Format permintaan tidak valid. Silakan kirimkan data JSON yang sesuai.")
		return
	}

	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	req.Password = strings.TrimSpace(req.Password)
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Phone = strings.TrimSpace(req.Phone)
	req.UniversityID = strings.TrimSpace(req.UniversityID)

	if req.Username == "" {
		writeAuthError(w, http.StatusBadRequest, "Username wajib diisi.")
		return
	}
	if len(req.Username) < 3 {
		writeAuthError(w, http.StatusBadRequest, "Username minimal 3 karakter.")
		return
	}
	if len(req.Username) > 50 {
		writeAuthError(w, http.StatusBadRequest, "Username maksimal 50 karakter.")
		return
	}

	if req.Password == "" {
		writeAuthError(w, http.StatusBadRequest, "Kata sandi (password) wajib diisi.")
		return
	}
	if len(req.Password) < 6 {
		writeAuthError(w, http.StatusBadRequest, "Kata sandi minimal 6 karakter.")
		return
	}
	if len(req.Password) > 72 {
		writeAuthError(w, http.StatusBadRequest, "Kata sandi maksimal 72 karakter.")
		return
	}

	if req.DisplayName == "" {
		writeAuthError(w, http.StatusBadRequest, "Nama tampilan (display_name) wajib diisi.")
		return
	}
	if len(req.DisplayName) > 100 {
		writeAuthError(w, http.StatusBadRequest, "Nama tampilan maksimal 100 karakter.")
		return
	}

	if req.Email == "" {
		writeAuthError(w, http.StatusBadRequest, "Alamat email wajib diisi.")
		return
	}
	if len(req.Email) > 100 {
		writeAuthError(w, http.StatusBadRequest, "Alamat email maksimal 100 karakter.")
		return
	}
	parsedEmail, err := mail.ParseAddress(req.Email)
	if err != nil || parsedEmail.Address != req.Email || !strings.Contains(req.Email, "@") || !strings.Contains(req.Email, ".") {
		writeAuthError(w, http.StatusBadRequest, "Format alamat email belum sesuai. Silakan periksa kembali.")
		return
	}

	if req.Phone == "" {
		writeAuthError(w, http.StatusBadRequest, "Nomor telepon/kontak wajib diisi.")
		return
	}
	if len(req.Phone) < 8 || len(req.Phone) > 20 {
		writeAuthError(w, http.StatusBadRequest, "Nomor telepon harus antara 8 hingga 20 karakter.")
		return
	}

	if req.UniversityID == "" {
		writeAuthError(w, http.StatusBadRequest, "Pilih universitas terlebih dahulu.")
		return
	}
	university, err := h.store.GetUniversityByID(req.UniversityID, true)
	if errors.Is(err, sql.ErrNoRows) {
		writeAuthError(w, http.StatusBadRequest, "Universitas belum tersedia. Silakan pilih dari daftar universitas aktif.")
		return
	}
	if err != nil {
		writeAuthError(w, http.StatusServiceUnavailable, "Universitas belum dapat diperiksa. Silakan coba kembali.")
		return
	}
	emailDomain := req.Email[strings.LastIndexByte(req.Email, '@')+1:]
	if university.EmailDomain != "" && (!validCampusEmailDomain(emailDomain) ||
		(emailDomain != university.EmailDomain && !strings.HasSuffix(emailDomain, "."+university.EmailDomain))) {
		writeAuthError(w, http.StatusBadRequest, "Email perlu menggunakan domain kampus "+university.EmailDomain+" atau subdomainnya untuk mendaftar di universitas ini. Silakan periksa kembali.")
		return
	}

	// Cek ketersediaan username
	if _, err := h.store.GetUserByUsername(req.Username); err == nil {
		writeAuthError(w, http.StatusConflict, "Username sudah digunakan, silakan gunakan username lain.")
		return
	}

	// Hash password menggunakan bcrypt
	pwHash, err := security.HashPasswordBcrypt(req.Password)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "Gagal memproses keamanan kata sandi. Silakan coba kembali.")
		return
	}

	newUser := &models.User{
		ID:                        security.GenerateID("usr"),
		Username:                  req.Username,
		DisplayName:               req.DisplayName,
		Email:                     req.Email,
		Phone:                     req.Phone,
		PasswordHash:              pwHash,
		Role:                      models.RolePelapor,
		UniversityID:              req.UniversityID,
		IsActive:                  true,
		RequiresEmailVerification: true,
	}

	if err := h.store.CreateUser(newUser); err != nil {
		writeAuthError(w, http.StatusInternalServerError, "Akun belum dapat disimpan. Silakan coba kembali.")
		return
	}

	mailErr := h.sendVerificationLink(newUser)

	h.store.AppendAuditLog(newUser.ID, newUser.DisplayName, newUser.Role, "REGISTER", "", "Pendaftaran akun baru")

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	message := "Pendaftaran diterima. Silakan buka tautan verifikasi yang dikirim ke email Anda dalam 30 menit sebelum login."
	if mailErr != nil {
		message = "Akun tersimpan, tetapi tautan verifikasi belum dapat dikirim. Silakan coba kirim ulang melalui endpoint verifikasi email. Anda tetap dapat melapor tanpa login."
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":                 true,
		"message":                 message,
		"email_verified":          false,
		"verification_email_sent": mailErr == nil,
		"user": map[string]interface{}{
			"id":            newUser.ID,
			"username":      newUser.Username,
			"display_name":  newUser.DisplayName,
			"role":          newUser.Role,
			"email":         newUser.Email,
			"phone":         newUser.Phone,
			"university_id": newUser.UniversityID,
		},
	})
}

// SendVerificationEmail mengirim ulang tautan untuk akun pelapor/saksi yang belum terverifikasi.
func (h *AuthHandler) SendVerificationEmail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "Silakan gunakan POST untuk meminta tautan verifikasi.")
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Username) == "" {
		writeAuthError(w, http.StatusBadRequest, "Isi username akun agar kami dapat membantu mengirim tautan verifikasi.")
		return
	}
	user, err := h.store.GetUserByUsername(strings.ToLower(strings.TrimSpace(req.Username)))
	if err == nil && user.IsActive && !user.EmailVerified && user.Email != "" &&
		(user.Role == models.RolePelapor || user.Role == models.RoleSaksi) {
		_ = h.sendVerificationLink(user)
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeAuthError(w, http.StatusServiceUnavailable, "Permintaan belum dapat diproses. Silakan coba kembali.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Jika akun membutuhkan verifikasi, tautan baru akan dikirim ke email yang terdaftar dan berlaku selama 30 menit.",
	})
}

// VerifyEmail menggunakan tautan satu kali untuk mengubah status verifikasi akun.
func (h *AuthHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAuthError(w, http.StatusMethodNotAllowed, "Silakan buka tautan verifikasi yang dikirim melalui email.")
		return
	}
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if len(token) != 43 {
		writeAuthError(w, http.StatusBadRequest, "Tautan verifikasi tidak valid. Silakan minta tautan baru.")
		return
	}
	hash := sha256.Sum256([]byte(token))
	err := h.store.VerifyEmail(hex.EncodeToString(hash[:]), time.Now().UTC())
	if err != nil {
		switch {
		case errors.Is(err, database.ErrEmailVerificationExpired):
			writeAuthError(w, http.StatusGone, "Tautan verifikasi sudah kedaluwarsa. Silakan minta tautan baru.")
		case errors.Is(err, database.ErrEmailVerificationInvalid):
			writeAuthError(w, http.StatusBadRequest, "Tautan verifikasi tidak valid atau sudah digunakan. Silakan minta tautan baru bila diperlukan.")
		default:
			writeAuthError(w, http.StatusServiceUnavailable, "Verifikasi belum dapat diselesaikan. Silakan coba kembali.")
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":        true,
		"message":        "Email berhasil diverifikasi. Anda kini dapat login ke akun Ruang Aman.",
		"email_verified": true,
	})
}

// Login menangani autentikasi akun pengguna atau satgas
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAuthError(w, http.StatusMethodNotAllowed, "Silakan gunakan POST untuk login.")
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "Format permintaan belum sesuai. Silakan periksa kembali.")
		return
	}

	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	user, err := h.store.GetUserByUsername(req.Username)
	if err != nil || !security.VerifyPassword(req.Password, user.PasswordHash) {
		writeAuthError(w, http.StatusUnauthorized, "Username atau kata sandi belum sesuai. Silakan coba kembali.")
		return
	}
	if !user.IsActive {
		writeAuthError(w, http.StatusForbidden, "Akun saat ini belum aktif. Silakan hubungi pengelola jika memerlukan bantuan.")
		return
	}
	if !user.EmailVerified {
		writeAuthError(w, http.StatusForbidden, "Email akun belum diverifikasi. Silakan buka tautan yang dikirim ke email Anda atau minta tautan baru. Anda tetap dapat melapor tanpa login.")
		return
	}

	token, err := security.GenerateJWT(user.ID, user.Username, user.DisplayName, user.Role, h.cfg.JWTSecret, 48*time.Hour)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "Sesi belum dapat dibuat. Silakan coba kembali.")
		return
	}

	h.store.AppendAuditLog(user.ID, user.DisplayName, user.Role, "LOGIN", "", "Pengguna berhasil masuk")

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"token":   token,
		"user": map[string]interface{}{
			"id":            user.ID,
			"username":      user.Username,
			"display_name":  user.DisplayName,
			"role":          user.Role,
			"university_id": user.UniversityID,
		},
	})
}

func (h *AuthHandler) UpdateUniversity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "Metode belum didukung. Silakan gunakan PUT untuk memperbarui universitas akun.", http.StatusMethodNotAllowed)
		return
	}
	claims := middleware.GetClaims(r)
	if claims == nil {
		http.Error(w, "Silakan login untuk memilih universitas akun.", http.StatusUnauthorized)
		return
	}
	user, err := h.store.GetUserByID(claims.UserID)
	if err != nil {
		http.Error(w, "Akun belum dapat ditemukan. Silakan login kembali.", http.StatusUnauthorized)
		return
	}
	if !user.IsActive {
		http.Error(w, "Akun sedang tidak aktif. Silakan hubungi pengelola jika Anda membutuhkan bantuan.", http.StatusForbidden)
		return
	}
	if user.Role != models.RolePelapor && user.Role != models.RoleSaksi {
		http.Error(w, "Pilihan universitas akun tersedia untuk akun pelapor atau saksi.", http.StatusForbidden)
		return
	}
	var req struct {
		UniversityID string `json:"university_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Data universitas belum dapat dibaca. Silakan periksa kembali.", http.StatusBadRequest)
		return
	}
	req.UniversityID = strings.TrimSpace(req.UniversityID)
	university, err := h.store.GetUniversityByID(req.UniversityID, true)
	if err != nil {
		http.Error(w, "Universitas belum tersedia. Silakan pilih dari daftar universitas aktif.", http.StatusBadRequest)
		return
	}
	if err := h.store.SetUserUniversity(user.ID, university.ID); err != nil {
		http.Error(w, "Pilihan universitas belum dapat disimpan. Silakan coba kembali.", http.StatusInternalServerError)
		return
	}
	user.UniversityID = university.ID
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true, "message": "Universitas akun berhasil diperbarui.",
		"university_id": user.UniversityID,
	})
}

// SetHistoryLock mengatur atau menghapus PIN Kunci Riwayat (History Lock) untuk privasi pelapor
func (h *AuthHandler) SetHistoryLock(w http.ResponseWriter, r *http.Request) {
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
			"message": "Silakan login untuk mengatur kunci riwayat.",
		})
		return
	}

	var req struct {
		Action     string `json:"action"` // "set" atau "remove"
		PIN        string `json:"pin"`
		CurrentPIN string `json:"current_pin,omitempty"`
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

	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "remove" {
		user, err := h.store.GetUserByID(claims.UserID)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": "Akun tidak ditemukan.",
			})
			return
		}
		if user.HistoryLockPINSet && user.HistoryLockPINHash != "" {
			if !security.VerifyPIN(strings.TrimSpace(req.CurrentPIN), user.HistoryLockPINHash) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]interface{}{
					"success": false,
					"message": "PIN saat ini tidak cocok. Kunci riwayat belum dapat dihapus.",
				})
				return
			}
		}
		_ = h.store.SetHistoryLockPIN(claims.UserID, "", false)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success":              true,
			"message":              "Kunci riwayat pelaporan berhasil dinonaktifkan.",
			"history_lock_pin_set": false,
		})
		return
	}

	pin := strings.TrimSpace(req.PIN)
	if len(pin) < 4 || len(pin) > 6 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "PIN Kunci Riwayat harus terdiri dari 4 hingga 6 digit angka.",
		})
		return
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": "PIN Kunci Riwayat hanya boleh berisi angka.",
			})
			return
		}
	}

	pinHash, err := security.HashPINArgon2id(pin)
	if err != nil {
		pinHash, _ = security.HashPasswordBcrypt(pin)
	}

	if err := h.store.SetHistoryLockPIN(claims.UserID, pinHash, true); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Gagal menyimpan PIN Kunci Riwayat. Silakan coba kembali.",
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":              true,
		"message":              "PIN Kunci Riwayat berhasil diaktifkan. Riwayat laporan Anda kini terlindungi sandi kedua.",
		"history_lock_pin_set": true,
	})
}
