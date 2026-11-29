package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"ruangaman/internal/cloudinary"
	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

type VaultHandler struct {
	store      *database.Store
	cloudinary *cloudinary.Service
}

func NewVaultHandler(store *database.Store, cld *cloudinary.Service) *VaultHandler {
	return &VaultHandler{store: store, cloudinary: cld}
}

// UploadPreReportEvidence mengamankan bukti korban sebelum laporan berani dibuat
// Sistem mengembalikan Vault Token (PIN Sementara)
func (h *VaultHandler) UploadPreReportEvidence(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			http.Error(w, "Ukuran formulir melebihi 10 MB. Silakan pilih berkas yang lebih kecil.", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Formulir belum dapat diproses. Silakan periksa kembali berkas yang dipilih.", http.StatusBadRequest)
		return
	}

	file, fileHeader, err := r.FormFile("evidence_file")
	if err != nil {
		http.Error(w, "File tidak ditemukan", http.StatusBadRequest)
		return
	}
	defer file.Close()

	fileBytes, readErr := io.ReadAll(io.LimitReader(file, (10<<20)+1))
	if readErr != nil || len(fileBytes) > 10<<20 {
		http.Error(w, "Berkas bukti belum dapat dibaca atau melebihi 10 MB. Silakan pilih berkas yang lebih kecil.", http.StatusBadRequest)
		return
	}
	if len(fileBytes) == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Berkas bukti yang diunggah kosong. Harap pilih berkas bukti yang valid.",
		})
		return
	}

	mimeType, vErr := security.ValidateEvidenceFile(fileBytes, fileHeader.Filename)
	if vErr != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": vErr.Error(),
		})
		return
	}

	hashSHA256 := security.ComputeSHA256(fileBytes)
	upRes, err := h.cloudinary.UploadFile(fileBytes, fileHeader.Filename)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Gagal mengamankan bukti: " + err.Error(),
		})
		return
	}

	vaultKey := security.GenerateID("vk")

	ef := models.EvidenceFile{
		ID:                 security.GenerateID("evd"),
		VaultOwnerKey:      vaultKey,
		FileName:           fileHeader.Filename,
		FileURL:            upRes.SecureURL,
		CloudinaryPublicID: upRes.PublicID,
		MimeType:           mimeType,
		FileSize:           upRes.Bytes,
		SHA256Hash:         hashSHA256,
		UploadedAtISO:      time.Now().UTC().Format(time.RFC3339),
		StorageProvider:    upRes.StorageProvider,
	}

	if err := h.store.SaveEvidenceFile(&ef); err != nil {
		http.Error(w, "Gagal menyimpan metadata bukti", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":   true,
		"vault_key": vaultKey,
		"file_id":   ef.ID,
		"message":   "Bukti digital Anda (Pra-Lapor) berhasil diamankan dan dienkripsi.",
	})
}

// GetPreReportEvidence mengambil metadata dan URL bukti yang masih berada di brankas pra-lapor.
// vault_key berfungsi sebagai kredensial akses dan tidak disimpan di response JSON.
func (h *VaultHandler) GetPreReportEvidence(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	vaultKey := strings.TrimSpace(r.PathValue("vault_key"))
	if vaultKey == "" {
		writeVaultJSONError(w, http.StatusBadRequest, "Kunci brankas masih diperlukan agar bukti dapat diambil.")
		return
	}
	evidence, err := h.store.GetEvidenceByVaultKey(vaultKey)
	if err != nil {
		writeVaultJSONError(w, http.StatusNotFound, "Bukti pra-lapor tidak ditemukan atau sudah terhubung ke laporan.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"data":    evidence,
	})
}

func writeVaultJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"message": message,
	})
}

// PurgeUnclaimedVault membersihkan berkas bukti pra-lapor yang sudah berumur > 14 hari tanpa kode kasus
func (h *VaultHandler) PurgeUnclaimedVault(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	cronSecret := strings.TrimSpace(os.Getenv("CRON_SECRET"))
	if cronSecret == "ruangaman_cron_secret_2026" {
		cronSecret = ""
	}
	providedSecret := strings.TrimSpace(r.Header.Get("X-Cron-Secret"))
	if providedSecret == "" {
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(authHeader, "Bearer ") {
			providedSecret = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		}
	}

	isSuperAdmin := false
	if claims := middleware.GetClaims(r); claims != nil && claims.Role == models.RoleSuperAdmin {
		isSuperAdmin = true
	}

	if !isSuperAdmin && (cronSecret == "" || subtle.ConstantTimeCompare([]byte(providedSecret), []byte(cronSecret)) != 1) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Akses ditolak: otorisasi cron tidak valid.",
		})
		return
	}

	maxAgeDays := 14
	if dStr := r.URL.Query().Get("days"); dStr != "" {
		if d, err := strconv.Atoi(dStr); err == nil && d > 0 {
			maxAgeDays = d
		}
	}

	purged, err := h.store.PurgeUnclaimedVaultFiles(maxAgeDays)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Gagal membersihkan brankas: " + err.Error(),
		})
		return
	}

	// Hapus berkas dari Cloudinary jika ada public ID
	for _, f := range purged {
		if f.CloudinaryPublicID != "" && h.cloudinary != nil {
			_ = h.cloudinary.DeleteFile(f.CloudinaryPublicID)
		}
	}

	// Bersihkan juga orphan files dari laporan yang sempat gagal terhapus
	var purgedOrphanCount int
	orphanFiles, oErr := h.store.GetPendingOrphanFiles()
	if oErr == nil && len(orphanFiles) > 0 {
		var purgedIDs []string
		for _, of := range orphanFiles {
			if of.CloudinaryPublicID != "" && h.cloudinary != nil {
				if cErr := h.cloudinary.DeleteFile(of.CloudinaryPublicID); cErr == nil {
					purgedIDs = append(purgedIDs, of.ID)
					purgedOrphanCount++
				}
			}
		}
		if len(purgedIDs) > 0 {
			_ = h.store.MarkOrphanFilesPurged(purgedIDs)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":             true,
		"purged_count":        len(purged),
		"purged_orphan_count": purgedOrphanCount,
		"max_age_days":        maxAgeDays,
		"message":             fmt.Sprintf("%d berkas pra-lapor dan %d berkas orphan berhasil dibersihkan dari penyimpanan.", len(purged), purgedOrphanCount),
	})
}
