package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"ruangaman/internal/cloudinary"
	"ruangaman/internal/database"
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

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, "Gagal memproses form", http.StatusBadRequest)
		return
	}

	file, fileHeader, err := r.FormFile("evidence_file")
	if err != nil {
		http.Error(w, "File tidak ditemukan", http.StatusBadRequest)
		return
	}
	defer file.Close()

	fileBytes, _ := io.ReadAll(file)
	if len(fileBytes) == 0 {
		http.Error(w, "File kosong", http.StatusBadRequest)
		return
	}

	hashSHA256 := security.ComputeSHA256(fileBytes)
	upRes, err := h.cloudinary.UploadFile(fileBytes, fileHeader.Filename)
	if err != nil {
		http.Error(w, "Gagal mengamankan bukti: "+err.Error(), http.StatusInternalServerError)
		return
	}

	vaultKey := security.GenerateID("vk")

	ef := models.EvidenceFile{
		ID:                 security.GenerateID("evd"),
		VaultOwnerKey:      vaultKey,
		FileName:           fileHeader.Filename,
		FileURL:            upRes.SecureURL,
		CloudinaryPublicID: upRes.PublicID,
		MimeType:           http.DetectContentType(fileBytes[:512]),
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
