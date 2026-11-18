package cloudinary

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"ruangaman/internal/config"
	"ruangaman/internal/security"
)

type UploadResult struct {
	SecureURL       string `json:"secure_url"`
	PublicID        string `json:"public_id"`
	Format          string `json:"format"`
	ResourceType    string `json:"resource_type"`
	Bytes           int64  `json:"bytes"`
	StorageProvider string `json:"storage_provider"`
}

type Service struct {
	cfg        *config.Config
	httpClient *http.Client
}

func NewService(cfg *config.Config) *Service {
	return &Service{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 45 * time.Second,
		},
	}
}

func (s *Service) IsConfigured() bool {
	return s.cfg.HasCloudinary()
}

// UploadFile mengunggah berkas foto/bukti ke Cloudinary dan mengembalikan URL (secure_url)
// untuk disimpan di database PostgreSQL (Neon).
func (s *Service) UploadFile(fileData []byte, originalFilename string) (*UploadResult, error) {
	if len(fileData) == 0 {
		return nil, errors.New("berkas kosong tidak dapat diunggah")
	}

	// Sanitasi nama berkas
	safeName := sanitizeFileName(originalFilename)

	// Jika kredensial Cloudinary sudah dikonfigurasi di .env, unggah langsung ke Cloudinary
	if s.cfg.HasCloudinary() {
		return s.uploadToCloudinary(fileData, safeName)
	}

	// Fallback aman lokal apabila kredensial Cloudinary di .env belum diisi saat pengujian awal
	return s.uploadToLocalFallback(fileData, safeName)
}

func (s *Service) uploadToCloudinary(fileData []byte, filename string) (*UploadResult, error) {
	endpoint := fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/auto/upload", s.cfg.CloudinaryCloudName)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	// Tambahkan file binary ke multipart form
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return nil, fmt.Errorf("gagal menyiapkan form unggahan: %w", err)
	}
	if _, err := io.Copy(part, bytes.NewReader(fileData)); err != nil {
		return nil, fmt.Errorf("gagal menyalin berkas: %w", err)
	}

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	params := map[string]string{
		"folder":    s.cfg.CloudinaryFolder,
		"timestamp": timestamp,
	}

	if s.cfg.CloudinaryPreset != "" {
		params["upload_preset"] = s.cfg.CloudinaryPreset
	}

	// Jika API Key & API Secret tersedia, gunakan Signed Upload Cloudinary (SHA-1 signature)
	if s.cfg.CloudinaryAPIKey != "" && s.cfg.CloudinaryAPISecret != "" {
		signature := generateCloudinarySignature(params, s.cfg.CloudinaryAPISecret)
		_ = writer.WriteField("api_key", s.cfg.CloudinaryAPIKey)
		_ = writer.WriteField("timestamp", timestamp)
		_ = writer.WriteField("folder", s.cfg.CloudinaryFolder)
		if s.cfg.CloudinaryPreset != "" {
			_ = writer.WriteField("upload_preset", s.cfg.CloudinaryPreset)
		}
		_ = writer.WriteField("signature", signature)
	} else if s.cfg.CloudinaryPreset != "" {
		// Unsigned upload dengan upload_preset
		_ = writer.WriteField("upload_preset", s.cfg.CloudinaryPreset)
		_ = writer.WriteField("folder", s.cfg.CloudinaryFolder)
	} else {
		return nil, errors.New("konfigurasi Cloudinary belum lengkap (butuhkan API_KEY+API_SECRET atau UPLOAD_PRESET)")
	}

	if err := writer.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gagal menghubungi server Cloudinary: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errResp struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(respBytes, &errResp)
		if errResp.Error.Message != "" {
			return nil, fmt.Errorf("Cloudinary menolak unggahan: %s", errResp.Error.Message)
		}
		return nil, fmt.Errorf("Cloudinary mengembalikan status %d", resp.StatusCode)
	}

	var cldResp struct {
		SecureURL    string `json:"secure_url"`
		URL          string `json:"url"`
		PublicID     string `json:"public_id"`
		Format       string `json:"format"`
		ResourceType string `json:"resource_type"`
		Bytes        int64  `json:"bytes"`
	}
	if err := json.Unmarshal(respBytes, &cldResp); err != nil {
		return nil, fmt.Errorf("gagal membaca respons Cloudinary: %w", err)
	}

	finalURL := cldResp.SecureURL
	if finalURL == "" {
		finalURL = cldResp.URL
	}

	return &UploadResult{
		SecureURL:       finalURL,
		PublicID:        cldResp.PublicID,
		Format:          cldResp.Format,
		ResourceType:    cldResp.ResourceType,
		Bytes:           cldResp.Bytes,
		StorageProvider: "cloudinary",
	}, nil
}

// DeleteFile menghapus berkas dari Cloudinary ketika korban menggunakan Hak Hapus (Right to Erasure)
func (s *Service) DeleteFile(publicID string) error {
	if publicID == "" {
		return nil
	}

	// Jika berkas tersimpan di fallback lokal
	if strings.HasPrefix(publicID, "local_") {
		localPath := filepath.Join("uploads", strings.TrimPrefix(publicID, "local_"))
		_ = os.Remove(localPath)
		return nil
	}

	if !s.cfg.HasCloudinary() || s.cfg.CloudinaryAPIKey == "" || s.cfg.CloudinaryAPISecret == "" {
		return nil
	}

	endpoint := fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/image/destroy", s.cfg.CloudinaryCloudName)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	params := map[string]string{
		"public_id": publicID,
		"timestamp": timestamp,
	}
	signature := generateCloudinarySignature(params, s.cfg.CloudinaryAPISecret)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("public_id", publicID)
	_ = writer.WriteField("api_key", s.cfg.CloudinaryAPIKey)
	_ = writer.WriteField("timestamp", timestamp)
	_ = writer.WriteField("signature", signature)
	_ = writer.Close()

	req, err := http.NewRequest(http.MethodPost, endpoint, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func (s *Service) uploadToLocalFallback(fileData []byte, filename string) (*UploadResult, error) {
	_ = os.MkdirAll("uploads", 0755)
	ext := filepath.Ext(filename)
	if ext == "" {
		ext = ".bin"
	}
	storedName := fmt.Sprintf("%s%s", security.GenerateID("evd"), ext)
	destPath := filepath.Join("uploads", storedName)
	if err := os.WriteFile(destPath, fileData, 0644); err != nil {
		return nil, err
	}

	return &UploadResult{
		SecureURL:       "/uploads/" + storedName,
		PublicID:        "local_" + storedName,
		Format:          strings.TrimPrefix(ext, "."),
		ResourceType:    "auto",
		Bytes:           int64(len(fileData)),
		StorageProvider: "cloudinary_fallback_local",
	}, nil
}

func generateCloudinarySignature(params map[string]string, apiSecret string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, fmt.Sprintf("%s=%s", k, params[k]))
	}
	toSign := strings.Join(pairs, "&") + apiSecret
	hash := sha1.Sum([]byte(toSign))
	return hex.EncodeToString(hash[:])
}

func sanitizeFileName(name string) string {
	base := filepath.Base(name)
	var sb strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			sb.WriteRune(r)
		} else {
			sb.WriteRune('_')
		}
	}
	res := sb.String()
	if res == "" || res == "." {
		return "bukti_ruang_aman.bin"
	}
	return res
}
