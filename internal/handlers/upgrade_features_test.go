package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ruangaman/internal/app"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

// TestEvidenceFileValidationMIME memastikan berkas berbahaya (.exe, .html, .svg, .sh) ditolak
// dan berkas bukti yang sah (JPG, PNG, PDF) diterima
func TestEvidenceFileValidationMIME(t *testing.T) {
	appInstance, err := app.New()
	if err != nil {
		t.Fatalf("Gagal inisialisasi app: %v", err)
	}

	// 1. Unggah berkas .exe berbahaya ke vault -> harus ditolak 400
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	part, _ := w.CreateFormFile("evidence_file", "malware.exe")
	part.Write([]byte("MZ\x90\x00\x03\x00\x00\x00This is an executable payload"))
	w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/vault/upload", &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("Ekspektasi 400 Bad Request untuk berkas .exe, didapat: %d", rec.Code)
	}

	// 2. Unggah berkas .svg berbahaya -> harus ditolak 400 (mencegah XSS)
	b.Reset()
	w = multipart.NewWriter(&b)
	part, _ = w.CreateFormFile("evidence_file", "xss.svg")
	part.Write([]byte("<svg onload=alert(1)></svg>"))
	w.Close()

	req = httptest.NewRequest(http.MethodPost, "/api/vault/upload", &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("Ekspektasi 400 Bad Request untuk berkas .svg, didapat: %d", rec.Code)
	}

	// 3. Unggah berkas PDF sah -> harus diterima 200
	b.Reset()
	w = multipart.NewWriter(&b)
	part, _ = w.CreateFormFile("evidence_file", "bukti_dokumen.pdf")
	part.Write([]byte("%PDF-1.4\n%Test Document Content\n%%EOF"))
	w.Close()

	req = httptest.NewRequest(http.MethodPost, "/api/vault/upload", &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK untuk berkas PDF yang sah, didapat: %d body: %s", rec.Code, rec.Body.String())
	}
	var res map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&res)
	if res["vault_key"] == nil || res["vault_key"] == "" {
		t.Fatalf("Ekspektasi vault_key dihasilkan, didapat: %v", res)
	}
}

// TestMultiVaultKeyClaiming menguji klaim banyak kunci brankas (vault_keys) sekaligus saat membuat laporan
func TestMultiVaultKeyClaiming(t *testing.T) {
	appInstance, err := app.New()
	if err != nil {
		t.Fatalf("Gagal inisialisasi app: %v", err)
	}

	uniID := security.GenerateID("uni")
	appInstance.Store.CreateUniversity(&models.University{
		ID:       uniID,
		Name:     "Universitas Uji Klaim",
		IsActive: true,
	})

	// Unggah 2 berkas bukti pra-lapor untuk mendapatkan 2 vault_key berbeda
	uploadVaultFile := func(filename string, content []byte) string {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		part, _ := w.CreateFormFile("evidence_file", filename)
		part.Write(content)
		w.Close()

		req := httptest.NewRequest(http.MethodPost, "/api/vault/upload", &b)
		req.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		appInstance.Handler.ServeHTTP(rec, req)

		var res map[string]interface{}
		json.NewDecoder(rec.Body).Decode(&res)
		return fmt.Sprintf("%v", res["vault_key"])
	}

	vk1 := uploadVaultFile("foto1.png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDRtest1"))
	vk2 := uploadVaultFile("foto2.png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDRtest2"))

	if vk1 == "" || vk2 == "" {
		t.Fatalf("Gagal mendapatkan vault_key: vk1=%s vk2=%s", vk1, vk2)
	}

	// Buat laporan dengan menyertakan kedua vault_keys dalam format pemisah koma
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	w.WriteField("university_id", uniID)
	w.WriteField("incident_category", "Pelecehan Fisik")
	w.WriteField("incident_time_range", "2026-11-20")
	w.WriteField("campus_area", "Gedung A")
	w.WriteField("description", "Uji laporan dengan multi vault key")
	w.WriteField("vault_keys", fmt.Sprintf("%s,%s", vk1, vk2))
	w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/reports/create", &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK pada pembuatan laporan, didapat: %d body: %s", rec.Code, rec.Body.String())
	}

	var repRes map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&repRes)
	caseCode := fmt.Sprintf("%v", repRes["case_code"])

	report, err := appInstance.Store.GetReportByCaseCode(caseCode)
	if err != nil {
		t.Fatalf("Laporan tidak ditemukan di database: %v", err)
	}

	if len(report.EvidenceFiles) < 2 {
		t.Fatalf("Ekspektasi minimal 2 berkas bukti terhubung ke laporan, didapat: %d", len(report.EvidenceFiles))
	}
}

// TestHistoryLockAndUnlockFlow menguji pengaktifan PIN kunci riwayat dan pembukaan kunci riwayat laporan
func TestHistoryLockAndUnlockFlow(t *testing.T) {
	appInstance, err := app.New()
	if err != nil {
		t.Fatalf("Gagal inisialisasi app: %v", err)
	}

	uniID := security.GenerateID("uni")
	appInstance.Store.CreateUniversity(&models.University{
		ID:       uniID,
		Name:     "Universitas Privasi",
		IsActive: true,
	})

	userID := security.GenerateID("usr")
	pwdHash, _ := security.HashPasswordBcrypt("password123")
	user := &models.User{
		ID:           userID,
		Username:     "korban_privasi",
		DisplayName:  "Korban Peduli Privasi",
		PasswordHash: pwdHash,
		Role:         models.RolePelapor,
		UniversityID: uniID,
		IsActive:     true,
	}
	appInstance.Store.CreateUser(user)

	token, _ := security.GenerateJWT(user.ID, user.Username, user.DisplayName, user.Role, appInstance.Config.JWTSecret, 48*time.Hour)

	// 1. Buat 1 laporan menggunakan akun ini
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	w.WriteField("university_id", uniID)
	w.WriteField("incident_category", "Pelecehan Fisik")
	w.WriteField("incident_time_range", "2026-11-25")
	w.WriteField("campus_area", "Perpustakaan")
	w.WriteField("description", "Kasus terproteksi akun")
	w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/reports/create", &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Gagal membuat laporan akun: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Akses my-reports sebelum mengaktifkan history lock -> harus sukses 200
	req = httptest.NewRequest(http.MethodGet, "/api/reports/my-reports", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK sebelum lock, didapat: %d", rec.Code)
	}

	// 3. Pasang PIN Kunci Riwayat: 5432
	lockBody, _ := json.Marshal(map[string]string{
		"pin": "5432",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/auth/profile/history-lock", bytes.NewReader(lockBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK pasang PIN Kunci Riwayat, didapat: %d body: %s", rec.Code, rec.Body.String())
	}

	// 4. Akses my-reports kembali tanpa PIN -> harus terkunci HTTP 423
	req = httptest.NewRequest(http.MethodGet, "/api/reports/my-reports", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusLocked {
		t.Fatalf("Ekspektasi 423 Locked setelah lock aktif, didapat: %d body: %s", rec.Code, rec.Body.String())
	}

	// 5. Buka kunci via POST /api/reports/my-reports/unlock dengan PIN salah -> 400 Bad Request
	unlockWrong, _ := json.Marshal(map[string]string{
		"pin": "9999",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/reports/my-reports/unlock", bytes.NewReader(unlockWrong))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("Ekspektasi 400 Bad Request untuk PIN salah, didapat: %d", rec.Code)
	}

	// 6. Buka kunci via POST /api/reports/my-reports/unlock dengan PIN benar -> 200 OK
	unlockRight, _ := json.Marshal(map[string]string{
		"pin": "5432",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/reports/my-reports/unlock", bytes.NewReader(unlockRight))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK untuk PIN benar, didapat: %d body: %s", rec.Code, rec.Body.String())
	}

	// 7. Akses via GET /api/reports/my-reports dengan header X-History-Lock-PIN -> 200 OK
	req = httptest.NewRequest(http.MethodGet, "/api/reports/my-reports", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-History-Lock-PIN", "5432")
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK dengan header X-History-Lock-PIN, didapat: %d body: %s", rec.Code, rec.Body.String())
	}
}

// TestAuditIntegrityVerifier menguji endpoint validasi integritas rantai hash tamper-proof
func TestAuditIntegrityVerifier(t *testing.T) {
	appInstance, err := app.New()
	if err != nil {
		t.Fatalf("Gagal inisialisasi app: %v", err)
	}

	superadminUser, err := appInstance.Store.GetUserByUsername("superadmin")
	if err != nil {
		t.Fatalf("Gagal mengambil akun superadmin: %v", err)
	}

	superadminToken, _ := security.GenerateJWT(superadminUser.ID, superadminUser.Username, superadminUser.DisplayName, superadminUser.Role, appInstance.Config.JWTSecret, 48*time.Hour)

	// Tambahkan beberapa audit log
	appInstance.Store.AppendAuditLog(superadminUser.ID, superadminUser.DisplayName, superadminUser.Role, "CREATE_USER", "", "Membuat akun satgas")
	appInstance.Store.AppendAuditLog(superadminUser.ID, superadminUser.DisplayName, superadminUser.Role, "UPDATE_SETTING", "", "Mengubah threshold k-anonymity")

	// Panggil GET /api/superadmin/audit/verify
	req := httptest.NewRequest(http.MethodGet, "/api/superadmin/audit/verify", nil)
	req.Header.Set("Authorization", "Bearer "+superadminToken)
	rec := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK verifikasi audit, didapat: %d body: %s", rec.Code, rec.Body.String())
	}

	var res map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&res)
	if res["valid"] != true {
		t.Fatalf("Ekspektasi valid=true pada rantai audit yang sah, didapat: %v", res)
	}
}

// TestSatgasPaginationAndExportCSV menguji paginasi laporan dan ekspor rekapitulasi CSV
func TestSatgasPaginationAndExportCSV(t *testing.T) {
	appInstance, err := app.New()
	if err != nil {
		t.Fatalf("Gagal inisialisasi app: %v", err)
	}

	uniID := security.GenerateID("uni")
	appInstance.Store.CreateUniversity(&models.University{
		ID:       uniID,
		Name:     "Universitas Ekspor",
		IsActive: true,
	})

	satgasUser := &models.User{
		ID:           security.GenerateID("usr"),
		Username:     "satgas_ekspor",
		DisplayName:  "Satgas Ekspor",
		Role:         models.RoleSatgas,
		UniversityID: uniID,
		IsActive:     true,
	}
	appInstance.Store.CreateUser(satgasUser)
	satgasToken, _ := security.GenerateJWT(satgasUser.ID, satgasUser.Username, satgasUser.DisplayName, satgasUser.Role, appInstance.Config.JWTSecret, 48*time.Hour)

	// Buat 3 laporan
	createRep := func(cat, desc string) {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		w.WriteField("university_id", uniID)
		w.WriteField("incident_category", cat)
		w.WriteField("incident_time_range", "2026-11-25")
		w.WriteField("campus_area", "Area Kampus")
		w.WriteField("description", desc)
		w.Close()

		req := httptest.NewRequest(http.MethodPost, "/api/reports/create", &b)
		req.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		appInstance.Handler.ServeHTTP(rec, req)
	}

	createRep("Pelecehan Fisik", "Kejadian pertama di halte")
	createRep("Pelecehan Verbal", "Kejadian kedua di kantin")
	createRep("Kekerasan Berbasis Siber", "Kejadian ketiga di media sosial")

	// 1. Paginasi: limit=2 page=1
	req := httptest.NewRequest(http.MethodGet, "/api/satgas/reports?page=1&limit=2", nil)
	req.Header.Set("Authorization", "Bearer "+satgasToken)
	rec := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK paginasi satgas, didapat: %d body: %s", rec.Code, rec.Body.String())
	}
	var pageRes map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&pageRes)
	if fmt.Sprintf("%v", pageRes["count"]) != "2" || fmt.Sprintf("%v", pageRes["total_items"]) != "3" {
		t.Fatalf("Ekspektasi count=2 dan total_items=3, didapat: %v", pageRes)
	}

	// 2. Pencarian: search="kantin"
	req = httptest.NewRequest(http.MethodGet, "/api/satgas/reports?search=kantin", nil)
	req.Header.Set("Authorization", "Bearer "+satgasToken)
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	var searchRes map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&searchRes)
	if fmt.Sprintf("%v", searchRes["count"]) != "1" {
		t.Fatalf("Ekspektasi count=1 untuk pencarian 'kantin', didapat: %v", searchRes)
	}

	// 3. Ekspor CSV: GET /api/satgas/reports/export
	req = httptest.NewRequest(http.MethodGet, "/api/satgas/reports/export", nil)
	req.Header.Set("Authorization", "Bearer "+satgasToken)
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK ekspor CSV, didapat: %d body: %s", rec.Code, rec.Body.String())
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("Ekspektasi Content-Type text/csv, didapat: %s", ct)
	}
	csvBody := rec.Body.String()
	if !strings.Contains(csvBody, "Kode Kasus") || !strings.Contains(csvBody, "Pelecehan Fisik") {
		t.Fatalf("Format CSV tidak sesuai: %s", csvBody)
	}
}

// TestChatReadReceiptsAndPurgeVault menguji penanda status terbaca pada chat dan cron purge brankas
func TestChatReadReceiptsAndPurgeVault(t *testing.T) {
	appInstance, err := app.New()
	if err != nil {
		t.Fatalf("Gagal inisialisasi app: %v", err)
	}

	uniID := security.GenerateID("uni")
	appInstance.Store.CreateUniversity(&models.University{
		ID:       uniID,
		Name:     "Universitas Chat",
		IsActive: true,
	})

	// 1. Buat laporan anonim
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	w.WriteField("university_id", uniID)
	w.WriteField("incident_category", "Pelecehan Fisik")
	w.WriteField("incident_time_range", "2026-11-26")
	w.WriteField("campus_area", "Gedung Olahraga")
	w.WriteField("description", "Uji chat read receipt")
	w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/reports/create", &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	var repRes map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&repRes)
	caseCode := fmt.Sprintf("%v", repRes["case_code"])
	pin := fmt.Sprintf("%v", repRes["pin"])

	// 2. Pelapor kirim chat
	chatBody, _ := json.Marshal(map[string]string{
		"case_code": caseCode,
		"pin":       pin,
		"message":   "Halo Satgas, apakah laporan saya sudah diterima?",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/chat/send", bytes.NewReader(chatBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Gagal mengirim chat pelapor: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Satgas membuka chat -> GetMessages harus menandai pesan pelapor sebagai terbaca
	satgasUser := &models.User{
		ID:           security.GenerateID("usr"),
		Username:     "satgas_chat",
		DisplayName:  "Satgas Chat",
		Role:         models.RoleSatgas,
		UniversityID: uniID,
		IsActive:     true,
	}
	appInstance.Store.CreateUser(satgasUser)
	satgasToken, _ := security.GenerateJWT(satgasUser.ID, satgasUser.Username, satgasUser.DisplayName, satgasUser.Role, appInstance.Config.JWTSecret, 48*time.Hour)

	req = httptest.NewRequest(http.MethodGet, "/api/chat/messages?case_code="+caseCode, nil)
	req.Header.Set("Authorization", "Bearer "+satgasToken)
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	// Ambil kembali pesan untuk memeriksa kolom is_read
	msgs, _ := appInstance.Store.GetChatMessages(caseCode)
	if len(msgs) == 0 || !msgs[0].IsRead {
		t.Fatalf("Ekspektasi pesan pelapor ditandai is_read=true setelah dibaca Satgas")
	}

	// 4. Uji Purge Unclaimed Vault via Super Admin
	superadminToken, _ := security.GenerateJWT("sa-1", "superadmin", "Super Admin", models.RoleSuperAdmin, appInstance.Config.JWTSecret, 48*time.Hour)
	req = httptest.NewRequest(http.MethodPost, "/api/internal/cron/purge-vault?days=0", nil)
	req.Header.Set("Authorization", "Bearer "+superadminToken)
	rec = httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK purge vault cron, didapat: %d body: %s", rec.Code, rec.Body.String())
	}
	var purgeRes map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&purgeRes)
	if purgeRes["success"] != true {
		t.Fatalf("Ekspektasi success=true pada purge-vault, didapat: %v", purgeRes)
	}
}

// TestChatSSEStreamingAndOrphanFilesCleanup menguji transport SSE real-time dan mekanisme pembersihan berkas orphan
func TestChatSSEStreamingAndOrphanFilesCleanup(t *testing.T) {
	t.Setenv("CRON_SECRET", "test-cron-secret")
	appInstance, err := app.New()
	if err != nil {
		t.Fatalf("Gagal inisialisasi app: %v", err)
	}

	uniID := "uni-stream-test"
	appInstance.Store.CreateUniversity(&models.University{
		ID:   uniID,
		Name: "Universitas Streaming SSE",
	})

	// 1. Buat laporan
	var createBody bytes.Buffer
	w := multipart.NewWriter(&createBody)
	w.WriteField("university_id", uniID)
	w.WriteField("incident_category", "Pelecehan Fisik")
	w.WriteField("incident_time_range", "Bulan ini")
	w.WriteField("campus_area", "Kantin")
	w.WriteField("description", "Uji coba real-time streaming SSE chat.")
	w.WriteField("privacy_mode", "anonim")
	w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/reports/create", &createBody)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	var repRes struct {
		Success  bool   `json:"success"`
		CaseCode string `json:"case_code"`
		PIN      string `json:"pin"`
	}
	json.NewDecoder(rec.Body).Decode(&repRes)
	caseCode := repRes.CaseCode
	pin := repRes.PIN

	// 2. Uji otorisasi SSE tanpa PIN/token -> harus 401
	streamReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/chat/stream?case_code=%s", caseCode), nil)
	streamRec := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(streamRec, streamReq)
	if streamRec.Code != http.StatusUnauthorized {
		t.Fatalf("Ekspektasi 401 Unauthorized untuk SSE tanpa auth, didapat: %d", streamRec.Code)
	}

	// 3. Uji koneksi SSE dengan PIN yang valid
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	streamReq = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/chat/stream?case_code=%s&pin=%s", caseCode, pin), nil).WithContext(ctx)
	streamRec = httptest.NewRecorder()

	go func() {
		appInstance.Handler.ServeHTTP(streamRec, streamReq)
	}()

	// Tunggu sebentar agar SSE tersambung
	time.Sleep(100 * time.Millisecond)

	// Kirim pesan chat dari pihak lain (Satgas)
	chatBody, _ := json.Marshal(map[string]string{
		"case_code": caseCode,
		"pin":       pin,
		"message":   "Pesan real-time via SSE!",
	})
	sendReq := httptest.NewRequest(http.MethodPost, "/api/chat/send", bytes.NewReader(chatBody))
	sendReq.Header.Set("Content-Type", "application/json")
	sendRec := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(sendRec, sendReq)
	if sendRec.Code != http.StatusOK {
		t.Fatalf("Gagal mengirim pesan chat: %d", sendRec.Code)
	}

	// Tunggu pemrosesan broadcast
	time.Sleep(200 * time.Millisecond)
	cancel() // batalkan konteks SSE stream

	streamOutput := streamRec.Body.String()
	if !strings.Contains(streamOutput, "event: connected") {
		t.Fatalf("Ekspektasi SSE menyertakan event: connected, didapat: %s", streamOutput)
	}
	if !strings.Contains(streamOutput, "Pesan real-time via SSE!") {
		t.Fatalf("Ekspektasi SSE menyertakan payload pesan broadcast, didapat: %s", streamOutput)
	}

	// 4. Uji Orphan File recording dan purge
	err = appInstance.Store.RecordOrphanFile("pub_orphan_test", "cloudinary", "report_deletion_failed")
	if err != nil {
		t.Fatalf("Gagal mencatat orphan file: %v", err)
	}

	orphans, err := appInstance.Store.GetPendingOrphanFiles()
	if err != nil || len(orphans) == 0 {
		t.Fatalf("Ekspektasi ada pending orphan file, didapat: %v", orphans)
	}

	// Jalankan cron purge vault dengan X-Cron-Secret
	cronReq := httptest.NewRequest(http.MethodPost, "/api/internal/cron/purge-vault", nil)
	cronReq.Header.Set("X-Cron-Secret", "test-cron-secret")
	cronRec := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(cronRec, cronReq)

	if cronRec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK untuk purge vault cron via X-Cron-Secret, didapat: %d", cronRec.Code)
	}
}

func TestExportReportsCSVWithFilters(t *testing.T) {
	appInstance, err := app.New()
	if err != nil {
		t.Fatalf("Gagal inisialisasi app: %v", err)
	}

	uniID := "uni-export-test"
	appInstance.Store.CreateUniversity(&models.University{
		ID:   uniID,
		Name: "Universitas Export CSV Test",
	})

	satgasUser := &models.User{
		ID:           "satgas-csv-user",
		Username:     "satgas_csv",
		DisplayName:  "Satgas CSV",
		Role:         models.RoleSatgas,
		UniversityID: uniID,
		IsActive:     true,
	}
	appInstance.Store.CreateUser(satgasUser)
	token, _ := security.GenerateJWT(satgasUser.ID, satgasUser.Username, satgasUser.DisplayName, satgasUser.Role, appInstance.Config.JWTSecret, time.Hour)

	// Buat 2 laporan dengan status dan priority berbeda
	r1 := &models.Report{
		ID:               "rep-csv-1",
		CaseCode:         "RA-CSV-0001",
		UniversityID:     uniID,
		IncidentCategory: "KBGO",
		PriorityLevel:    "Tinggi",
		Status:           "Ditinjau",
		Description:      "Kasus KBGO prioritas tinggi",
		CreatedAtISO:     "2026-10-21T13:08:00Z",
		UpdatedAtISO:     "2026-10-21T13:08:00Z",
	}
	r2 := &models.Report{
		ID:               "rep-csv-2",
		CaseCode:         "RA-CSV-0002",
		UniversityID:     uniID,
		IncidentCategory: "Pelecehan Seksual Fisik",
		PriorityLevel:    "Sedang",
		Status:           "Diterima",
		Description:      "Kasus fisik prioritas sedang",
		CreatedAtISO:     "2026-10-22T10:00:00Z",
		UpdatedAtISO:     "2026-10-22T10:00:00Z",
	}
	appInstance.Store.CreateReport(r1)
	appInstance.Store.CreateReport(r2)

	// 1. Export dengan filter priority=Tinggi
	req := httptest.NewRequest(http.MethodGet, "/api/satgas/reports/export?priority=Tinggi", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Ekspektasi 200 OK untuk ekspor CSV, didapat: %d", rec.Code)
	}
	csvBody := rec.Body.String()
	if !strings.Contains(csvBody, "RA-CSV-0001") {
		t.Fatalf("Ekspektasi CSV memuat RA-CSV-0001 (priority Tinggi), didapat:\n%s", csvBody)
	}
	if strings.Contains(csvBody, "RA-CSV-0002") {
		t.Fatalf("Ekspektasi CSV TIDAK memuat RA-CSV-0002 (priority Sedang), didapat:\n%s", csvBody)
	}

	// 2. Export dengan filter category=KBGO
	reqCat := httptest.NewRequest(http.MethodGet, "/api/satgas/reports/export?category=KBGO", nil)
	reqCat.Header.Set("Authorization", "Bearer "+token)
	recCat := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(recCat, reqCat)

	if !strings.Contains(recCat.Body.String(), "RA-CSV-0001") || strings.Contains(recCat.Body.String(), "RA-CSV-0002") {
		t.Fatalf("Ekspektasi filter category=KBGO hanya memuat RA-CSV-0001")
	}

	// 3. Export dengan filter search
	reqSearch := httptest.NewRequest(http.MethodGet, "/api/satgas/reports/export?search=fisik", nil)
	reqSearch.Header.Set("Authorization", "Bearer "+token)
	recSearch := httptest.NewRecorder()
	appInstance.Handler.ServeHTTP(recSearch, reqSearch)

	if strings.Contains(recSearch.Body.String(), "RA-CSV-0001") || !strings.Contains(recSearch.Body.String(), "RA-CSV-0002") {
		t.Fatalf("Ekspektasi filter search=fisik hanya memuat RA-CSV-0002")
	}
}
