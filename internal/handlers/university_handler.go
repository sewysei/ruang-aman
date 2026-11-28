package handlers

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"path/filepath"
	"strconv"
	"strings"

	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/email"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

const maxUniversityDocumentSize = 10 << 20

func validCampusEmailDomain(domain string) bool {
	if domain == "" {
		return true
	}
	if len(domain) > 253 {
		return false
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return false
			}
		}
	}
	return true
}

type UniversityHandler struct {
	store *database.Store
	email *email.Service
}

func NewUniversityHandler(store *database.Store, cfg *config.Config) *UniversityHandler {
	return &UniversityHandler{store: store, email: email.NewService(cfg)}
}

func writeUniversityResponse(w http.ResponseWriter, status int, payload map[string]interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *UniversityHandler) resolveLocation(provinceID, cityID string) (string, string, int, string) {
	provinceID = strings.TrimSpace(provinceID)
	cityID = strings.TrimSpace(cityID)
	if provinceID == "" && cityID == "" {
		return "", "", http.StatusOK, ""
	}
	if provinceID == "" || cityID == "" {
		return "", "", http.StatusBadRequest, "Pilih provinsi dan kabupaten/kota bersama-sama, atau lewati keduanya."
	}
	province, err := h.store.GetProvinceByID(provinceID)
	if err != nil {
		if errors.Is(err, database.ErrRegionNotFound) || errors.Is(err, sql.ErrNoRows) {
			return "", "", http.StatusBadRequest, "Provinsi belum tersedia. Silakan pilih dari daftar wilayah."
		}
		return "", "", http.StatusInternalServerError, "Data wilayah belum dapat diperiksa. Silakan coba kembali."
	}
	city, err := h.store.GetCityByID(cityID)
	if err != nil {
		if errors.Is(err, database.ErrRegionNotFound) || errors.Is(err, sql.ErrNoRows) {
			return "", "", http.StatusBadRequest, "Kabupaten/kota belum tersedia. Silakan pilih dari daftar wilayah."
		}
		return "", "", http.StatusInternalServerError, "Data wilayah belum dapat diperiksa. Silakan coba kembali."
	}
	if city.ProvinceID != province.ID {
		return "", "", http.StatusBadRequest, "Kabupaten/kota tersebut bukan bagian dari provinsi yang dipilih. Silakan pilih kembali."
	}
	return city.Name, province.Name, http.StatusOK, ""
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
	params := parsePagination(r)
	pageItems, total, totalPages := paginateSlice(universities, params)
	response := paginationFields(params, total, totalPages)
	response["success"] = true
	response["data"] = pageItems
	writeUniversityResponse(w, http.StatusOK, response)
}

func (h *UniversityHandler) CreateApplication(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeUniversityResponse(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"success": false, "message": "Metode permintaan belum didukung.",
		})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUniversityDocumentSize+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Formulir atau ukuran dokumen belum dapat diproses. Pastikan dokumen tidak lebih dari 10 MB.",
		})
		return
	}
	defer r.MultipartForm.RemoveAll()
	universityName := strings.TrimSpace(r.FormValue("university_name"))
	emailDomain := strings.ToLower(strings.TrimSpace(r.FormValue("email_domain")))
	if !validCampusEmailDomain(emailDomain) {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Domain email kampus belum sesuai. Gunakan format seperti ubaya.ac.id, atau lewati isian ini.",
		})
		return
	}
	cityID := strings.TrimSpace(r.FormValue("city_id"))
	provinceID := strings.TrimSpace(r.FormValue("province_id"))
	if cityID == "" && provinceID == "" &&
		(strings.TrimSpace(r.FormValue("city")) != "" || strings.TrimSpace(r.FormValue("province")) != "") {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Pilih provinsi dan kabupaten/kota dari daftar wilayah, atau lewati keduanya.",
		})
		return
	}
	city, province, locationStatus, locationMessage := h.resolveLocation(provinceID, cityID)
	if locationStatus != http.StatusOK {
		writeUniversityResponse(w, locationStatus, map[string]interface{}{"success": false, "message": locationMessage})
		return
	}

	var latitude, longitude, radius float64
	latStr := strings.TrimSpace(r.FormValue("latitude"))
	lonStr := strings.TrimSpace(r.FormValue("longitude"))
	radiusStr := strings.TrimSpace(r.FormValue("radius"))

	if latStr != "" {
		val, err := strconv.ParseFloat(latStr, 64)
		if err != nil || val < -90 || val > 90 {
			writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
				"success": false, "message": "Latitude harus berupa angka valid antara -90 dan 90.",
			})
			return
		}
		latitude = val
	}
	if lonStr != "" {
		val, err := strconv.ParseFloat(lonStr, 64)
		if err != nil || val < -180 || val > 180 {
			writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
				"success": false, "message": "Longitude harus berupa angka valid antara -180 dan 180.",
			})
			return
		}
		longitude = val
	}
	if (latStr != "" && lonStr == "") || (latStr == "" && lonStr != "") {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Latitude dan longitude harus diisi bersamaan.",
		})
		return
	}
	if radiusStr != "" {
		val, err := strconv.ParseFloat(radiusStr, 64)
		if err != nil || val < 0 {
			writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
				"success": false, "message": "Radius harus berupa angka valid (minimal 0).",
			})
			return
		}
		radius = val
	}

	username := strings.ToLower(strings.TrimSpace(r.FormValue("admin_username")))
	password := r.FormValue("admin_password")
	adminName := strings.TrimSpace(r.FormValue("admin_name"))
	adminEmail := strings.ToLower(strings.TrimSpace(r.FormValue("admin_email")))
	adminPhone := strings.TrimSpace(r.FormValue("admin_phone"))
	reason := strings.TrimSpace(r.FormValue("reason"))
	if universityName == "" || username == "" || adminName == "" || adminEmail == "" || reason == "" {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Nama universitas, informasi akun admin kampus, email, dan alasan pengajuan masih perlu dilengkapi.",
		})
		return
	}
	if len(universityName) > 180 || len(city) > 100 || len(province) > 100 ||
		len(username) < 3 || len(username) > 50 || len(adminName) > 100 ||
		len(adminEmail) > 100 || len(adminPhone) > 30 || len(reason) > 5000 {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Beberapa informasi terlalu panjang. Silakan periksa kembali batas karakter setiap isian.",
		})
		return
	}
	if len(password) < 6 || len(password) > 72 {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Kata sandi admin kampus perlu berisi 6 hingga 72 byte agar dapat diamankan.",
		})
		return
	}
	parsedEmail, err := mail.ParseAddress(adminEmail)
	if err != nil || parsedEmail.Address != adminEmail {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Alamat email admin kampus belum dapat dikenali. Silakan periksa kembali.",
		})
		return
	}
	if _, err := h.store.GetUserByUsername(username); err == nil {
		writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
			"success": false, "message": "Username tersebut sudah digunakan. Silakan pilih username lain.",
		})
		return
	} else if !errors.Is(err, sql.ErrNoRows) {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Ketersediaan username belum dapat diperiksa. Silakan coba kembali.",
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
		if strings.EqualFold(strings.TrimSpace(university.Name), universityName) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Universitas tersebut sudah terdaftar. Silakan pilih universitas yang tersedia.",
			})
			return
		}
	}

	documentFile, header, err := r.FormFile("authorization_document")
	if err != nil {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Dokumen bertanda tangan masih diperlukan. Silakan unggah PDF, JPEG, atau PNG.",
		})
		return
	}
	defer documentFile.Close()
	if header.Size > maxUniversityDocumentSize {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Ukuran dokumen melebihi 10 MB. Silakan unggah berkas yang lebih kecil.",
		})
		return
	}
	document, err := io.ReadAll(io.LimitReader(documentFile, maxUniversityDocumentSize+1))
	if err != nil {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Dokumen belum dapat dibaca. Silakan periksa berkas lalu coba kembali.",
		})
		return
	}
	if len(document) == 0 || len(document) > maxUniversityDocumentSize {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Dokumen harus berukuran lebih dari 0 dan tidak melebihi 10 MB.",
		})
		return
	}
	contentType, ok := validateUniversityDocument(document)
	if !ok {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Format dokumen belum didukung. Silakan unggah dokumen PDF, JPEG, atau PNG.",
		})
		return
	}
	filename := filepath.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	if filename == "." || filename == "" || len(filename) > 255 {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Nama berkas dokumen belum dapat digunakan. Silakan pilih kembali berkasnya.",
		})
		return
	}

	passwordHash, err := security.HashPasswordBcrypt(password)
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Kata sandi belum dapat diamankan. Silakan coba kembali.",
		})
		return
	}
	applicant := &models.User{
		ID: security.GenerateID("usr"), Username: username, DisplayName: adminName,
		Email: adminEmail, Phone: adminPhone, PasswordHash: passwordHash,
		Role: models.RoleAdmin, IsActive: false,
	}
	documentHash := sha256.Sum256(document)
	application := &models.UniversityApplication{
		ID: security.GenerateID("una"), ApplicantUserID: applicant.ID, UniversityName: universityName,
		EmailDomain: emailDomain, CityID: cityID, ProvinceID: provinceID, City: city, Province: province,
		ContactName: adminName, ContactEmail: adminEmail,
		ContactPhone: adminPhone, Reason: reason, DocumentFileName: filename,
		DocumentMimeType: contentType, AuthorizationDocument: document,
		DocumentSHA256: hex.EncodeToString(documentHash[:]),
		Latitude:       latitude,
		Longitude:      longitude,
		Radius:         radius,
	}
	if err := h.store.CreateUniversityApplication(application, applicant); err != nil {
		if errors.Is(err, database.ErrUniversityApplicationPending) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Pengajuan akun ini masih ditinjau. Silakan tunggu kabar sebelum mengirim pengajuan baru.",
			})
			return
		}
		if errors.Is(err, database.ErrUniversityApplicationDuplicate) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Pengajuan untuk universitas tersebut masih ditinjau.",
			})
			return
		}
		if errors.Is(err, database.ErrUniversityAlreadyExists) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Universitas tersebut sudah terdaftar. Silakan pilih universitas yang tersedia.",
			})
			return
		}
		if errors.Is(err, database.ErrUsernameAlreadyExists) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Username tersebut sudah digunakan. Silakan pilih username lain.",
			})
			return
		}
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Pengajuan belum dapat disimpan. Silakan coba kembali.",
		})
		return
	}
	writeUniversityResponse(w, http.StatusCreated, map[string]interface{}{
		"success": true, "message": "Pengajuan universitas telah diterima untuk ditinjau. Akun admin kampus baru dapat digunakan setelah disetujui.",
		"data": application,
	})
}

func validateUniversityDocument(document []byte) (string, bool) {
	detected := http.DetectContentType(document)
	switch {
	case strings.HasPrefix(detected, "application/pdf") && len(document) >= 5 && string(document[:5]) == "%PDF-":
		return "application/pdf", true
	case strings.HasPrefix(detected, "image/jpeg") && len(document) >= 3 &&
		document[0] == 0xff && document[1] == 0xd8 && document[2] == 0xff:
		return "image/jpeg", true
	case strings.HasPrefix(detected, "image/png") && len(document) >= 8 &&
		string(document[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png", true
	default:
		return "", false
	}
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

// GetSuperAdminUniversityDetail mengembalikan profil universitas beserta lokasi
// kejadian yang dikelola admin universitas tersebut.
func (h *UniversityHandler) GetSuperAdminUniversityDetail(w http.ResponseWriter, r *http.Request) {
	universityID := strings.TrimSpace(r.PathValue("id"))
	if universityID == "" {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "ID universitas masih diperlukan.",
		})
		return
	}

	university, err := h.store.GetUniversityByID(universityID, false)
	if err != nil {
		writeUniversityResponse(w, http.StatusNotFound, map[string]interface{}{
			"success": false, "message": "Universitas yang dipilih tidak ditemukan.",
		})
		return
	}
	locations, err := h.store.GetCampusLocations(universityID)
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Lokasi kejadian universitas belum dapat dimuat. Silakan coba kembali.",
		})
		return
	}
	users, err := h.store.GetAllUsers()
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Data pengelola universitas belum dapat dimuat. Silakan coba kembali.",
		})
		return
	}
	admins := make([]models.User, 0, 1)
	for _, user := range users {
		if user.UniversityID == universityID && user.Role == models.RoleAdmin {
			admins = append(admins, user)
		}
	}

	writeUniversityResponse(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"data": map[string]interface{}{
			"university": university,
			"admins":     admins,
			"locations":  locations,
		},
	})
}

func (h *UniversityHandler) CreateUniversity(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string  `json:"name"`
		CityID      string  `json:"city_id"`
		ProvinceID  string  `json:"province_id"`
		City        string  `json:"city"`
		Province    string  `json:"province"`
		AdminUserID string  `json:"admin_user_id"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
		Radius      float64 `json:"radius"`
		EmailDomain string  `json:"email_domain"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Data universitas belum dapat dibaca. Silakan periksa kembali.",
		})
		return
	}
	university := models.University{
		Name: strings.TrimSpace(req.Name), CityID: strings.TrimSpace(req.CityID),
		ProvinceID:  strings.TrimSpace(req.ProvinceID),
		EmailDomain: strings.ToLower(strings.TrimSpace(req.EmailDomain)),
		Latitude:    req.Latitude, Longitude: req.Longitude, Radius: req.Radius,
	}
	if !validCampusEmailDomain(university.EmailDomain) {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Domain email kampus belum sesuai. Gunakan format seperti ubaya.ac.id, atau lewati isian ini.",
		})
		return
	}
	if university.CityID == "" && university.ProvinceID == "" &&
		(strings.TrimSpace(req.City) != "" || strings.TrimSpace(req.Province) != "") {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Pilih provinsi dan kabupaten/kota dari daftar wilayah, atau lewati keduanya.",
		})
		return
	}
	city, province, locationStatus, locationMessage := h.resolveLocation(university.ProvinceID, university.CityID)
	if locationStatus != http.StatusOK {
		writeUniversityResponse(w, locationStatus, map[string]interface{}{"success": false, "message": locationMessage})
		return
	}
	university.City = city
	university.Province = province
	if university.Name == "" {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Nama universitas masih perlu dilengkapi.",
		})
		return
	}
	adminUserID := strings.TrimSpace(req.AdminUserID)
	if adminUserID == "" {
		writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success": false, "message": "Pilih akun admin untuk universitas ini sebelum membuatnya.",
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
	if err := h.store.CreateUniversityWithAdmin(&university, adminUserID); err != nil {
		if errors.Is(err, database.ErrUniversityAlreadyExists) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Universitas tersebut sudah terdaftar.",
			})
			return
		}
		if errors.Is(err, database.ErrUserNotEligibleForUniversityAdmin) {
			writeUniversityResponse(w, http.StatusBadRequest, map[string]interface{}{
				"success": false, "message": "Akun admin yang dipilih belum siap atau sudah terikat pada universitas lain.",
			})
			return
		}
		if errors.Is(err, database.ErrUniversityAdminAlreadyAssigned) {
			writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
				"success": false, "message": "Akun admin yang dipilih sudah ditetapkan pada universitas lain.",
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
	params := parsePagination(r)
	pageItems, total, totalPages := paginateSlice(applications, params)
	response := paginationFields(params, total, totalPages)
	response["success"] = true
	response["data"] = pageItems
	writeUniversityResponse(w, http.StatusOK, response)
}

func (h *UniversityHandler) GetApplication(w http.ResponseWriter, r *http.Request) {
	application, err := h.store.GetUniversityApplication(r.PathValue("id"))
	if err != nil {
		status := http.StatusInternalServerError
		message := "Pengajuan universitas belum dapat dimuat. Silakan coba kembali."
		if errors.Is(err, database.ErrUniversityApplicationNotFound) {
			status = http.StatusNotFound
			message = "Pengajuan universitas tidak ditemukan."
		}
		writeUniversityResponse(w, status, map[string]interface{}{"success": false, "message": message})
		return
	}
	writeUniversityResponse(w, http.StatusOK, map[string]interface{}{"success": true, "data": application})
}

func (h *UniversityHandler) ReviewApplication(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeUniversityResponse(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"success": false, "message": "Metode permintaan belum didukung.",
		})
		return
	}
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
			message = "Akun pemohon tidak lagi memenuhi syarat untuk menjadi admin universitas. Periksa status akun sebelum meninjau permohonan."
		}
		writeUniversityResponse(w, status, map[string]interface{}{"success": false, "message": message})
		return
	}
	if claims := middleware.GetClaims(r); claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "REVIEW_UNIVERSITY_APPLICATION", "", "Meninjau pengajuan "+application.ID+": "+application.Status)
	}
	sent, err := h.sendApplicationNotification(application)
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false,
			"message": "Keputusan pengajuan telah tersimpan, tetapi status email belum dapat diperbarui. Silakan periksa status notifikasi sebelum mencoba kembali.",
			"data":    application,
		})
		return
	}
	message := "Pengajuan telah ditolak."
	if application.Status == "approved" {
		message = "Universitas disetujui dan akun admin kampus telah diaktifkan sebagai Satgas."
	}
	if sent {
		message += " Email pemberitahuan telah dikirim."
	} else {
		message += " Email belum dapat dikirim; Super Admin dapat mencoba kembali melalui endpoint notifikasi."
	}
	application.NotificationStatus = "sent"
	if !sent {
		application.NotificationStatus = "failed"
	}
	writeUniversityResponse(w, http.StatusOK, map[string]interface{}{
		"success": true, "message": message, "data": application,
	})
}

func (h *UniversityHandler) GetApplicationDocument(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeUniversityResponse(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"success": false, "message": "Metode permintaan belum didukung.",
		})
		return
	}
	filename, contentType, document, err := h.store.GetUniversityApplicationDocument(r.PathValue("id"))
	if err != nil {
		status := http.StatusInternalServerError
		message := "Dokumen belum dapat dimuat. Silakan coba kembali."
		if errors.Is(err, database.ErrUniversityApplicationNotFound) {
			status = http.StatusNotFound
			message = "Pengajuan atau dokumennya tidak ditemukan."
		} else if errors.Is(err, database.ErrUniversityApplicationDocumentNotFound) {
			status = http.StatusNotFound
			message = "Dokumen bertanda tangan tidak tersedia pada pengajuan ini."
		}
		writeUniversityResponse(w, status, map[string]interface{}{"success": false, "message": message})
		return
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
	if disposition == "" {
		disposition = `attachment; filename="document"`
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	if claims := middleware.GetClaims(r); claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role,
			"DOWNLOAD_UNIVERSITY_APPLICATION_DOCUMENT", "",
			"Mengunduh dokumen pengajuan universitas "+r.PathValue("id"))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(document)
}

func (h *UniversityHandler) NotifyApplication(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeUniversityResponse(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"success": false, "message": "Metode permintaan belum didukung.",
		})
		return
	}
	application, err := h.store.GetUniversityApplication(r.PathValue("id"))
	if err != nil {
		status := http.StatusInternalServerError
		message := "Status pengajuan belum dapat dimuat. Silakan coba kembali."
		if errors.Is(err, database.ErrUniversityApplicationNotFound) {
			status = http.StatusNotFound
			message = "Pengajuan universitas tidak ditemukan."
		}
		writeUniversityResponse(w, status, map[string]interface{}{"success": false, "message": message})
		return
	}
	if application.Status == "pending" {
		writeUniversityResponse(w, http.StatusConflict, map[string]interface{}{
			"success": false, "message": "Email pemberitahuan dapat dikirim setelah pengajuan ditinjau.",
		})
		return
	}
	if application.NotificationStatus == "sent" {
		writeUniversityResponse(w, http.StatusOK, map[string]interface{}{
			"success": true, "message": "Email pemberitahuan untuk keputusan ini sudah dikirim.", "data": application,
		})
		return
	}
	if err := h.store.SetUniversityApplicationNotificationStatus(application.ID, "pending"); err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Status pengiriman email belum dapat diperbarui. Silakan coba kembali.",
		})
		return
	}
	sent, err := h.sendApplicationNotification(application)
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Email belum dapat dikirim dan statusnya belum dapat disimpan. Silakan coba kembali.",
		})
		return
	}
	if claims := middleware.GetClaims(r); claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role,
			"RETRY_UNIVERSITY_APPLICATION_NOTIFICATION", "",
			"Mencoba mengirim email status pengajuan "+application.ID+": "+application.NotificationStatus)
	}
	application.NotificationStatus = "failed"
	message := "Email belum dapat dikirim. Silakan periksa konfigurasi email lalu coba kembali."
	if sent {
		application.NotificationStatus = "sent"
		message = "Email pemberitahuan berhasil dikirim."
	}
	writeUniversityResponse(w, http.StatusOK, map[string]interface{}{
		"success": true, "message": message, "data": application,
	})
}

func (h *UniversityHandler) sendApplicationNotification(application *models.UniversityApplication) (bool, error) {
	err := h.email.SendApplicationStatus(
		application.ContactEmail, application.ContactName, application.UniversityName,
		application.Status, application.ReviewNote,
	)
	status := "sent"
	if err != nil {
		status = "failed"
	}
	if saveErr := h.store.SetUniversityApplicationNotificationStatus(application.ID, status); saveErr != nil {
		return false, saveErr
	}
	application.NotificationStatus = status
	return err == nil, nil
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
