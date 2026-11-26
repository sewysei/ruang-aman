package security

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

// ExtractVaultKeys mengurai satu atau banyak vault_key baik format string biasa,
// pemisah koma ("vk_1,vk_2"), maupun format JSON array ('["vk_1", "vk_2"]')
func ExtractVaultKeys(singleKey, rawKeys string) []string {
	keyMap := make(map[string]bool)
	var result []string

	addKey := func(k string) {
		trimmed := strings.TrimSpace(k)
		if trimmed != "" && !keyMap[trimmed] {
			keyMap[trimmed] = true
			result = append(result, trimmed)
		}
	}

	if singleKey != "" {
		addKey(singleKey)
	}

	raw := strings.TrimSpace(rawKeys)
	if raw != "" {
		if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") {
			var arr []string
			if err := json.Unmarshal([]byte(raw), &arr); err == nil {
				for _, k := range arr {
					addKey(k)
				}
			}
		}
		// Juga coba split koma jika bukan json array valid atau json parse menghasilkan kosong
		parts := strings.Split(raw, ",")
		for _, p := range parts {
			addKey(p)
		}
	}

	return result
}

// Daftar ekstensi yang mutlak dilarang demi keamanan sistem dan proteksi XSS/RCE
var blockedExtensions = map[string]bool{
	".exe":  true,
	".bat":  true,
	".cmd":  true,
	".sh":   true,
	".php":  true,
	".html": true,
	".htm":  true,
	".svg":  true, // Dilarang karena rentan SVG XSS payload
	".js":   true,
	".mjs":  true,
	".vbs":  true,
	".ps1":  true,
	".scr":  true,
	".jar":  true,
	".com":  true,
	".pif":  true,
	".dll":  true,
	".cgi":  true,
	".pl":   true,
	".py":   true,
	".jsp":  true,
}

// Daftar MIME type yang diizinkan untuk bukti digital kekerasan seksual
var allowedMIMETypes = map[string]bool{
	"image/jpeg":        true,
	"image/png":         true,
	"image/webp":        true,
	"application/pdf":   true,
	"audio/mpeg":        true,
	"audio/mp3":         true,
	"audio/mp4":         true,
	"audio/wav":         true,
	"audio/x-wav":       true,
	"audio/ogg":         true,
	"audio/aac":         true,
	"video/mp4":         true,
	"video/webm":        true,
	"video/quicktime":   true,
}

// ValidateEvidenceFile memeriksa keamanan berkas bukti digital menggunakan verifikasi
// ekstensi nama berkas dan pencocokan magic bytes / MIME type
func ValidateEvidenceFile(data []byte, filename string) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("berkas bukti kosong dan belum dapat diproses")
	}

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	if blockedExtensions[ext] {
		return "", fmt.Errorf("format berkas '%s' ditolak demi keamanan sistem. Silakan unggah bukti berupa foto (JPG/PNG/WEBP), dokumen PDF, atau rekaman audio/video yang aman", ext)
	}

	// Deteksi MIME type standar
	sniffLen := 512
	if len(data) < sniffLen {
		sniffLen = len(data)
	}
	detectedMIME := http.DetectContentType(data[:sniffLen])

	// Ekstraksi MIME type sebelum parameter opsional (mis. "text/plain; charset=utf-8")
	baseMIME := strings.ToLower(strings.TrimSpace(strings.Split(detectedMIME, ";")[0]))

	// Verifikasi Magic Bytes untuk format yang sering disalahartikan oleh DetectContentType
	if matchedMIME, ok := verifyMagicBytes(data, ext); ok {
		baseMIME = matchedMIME
	}

	if !allowedMIMETypes[baseMIME] {
		// Toleransi untuk audio/video yang terdeteksi sebagai application/octet-stream jika ekstensinya sah
		if baseMIME == "application/octet-stream" {
			switch ext {
			case ".mp3", ".wav", ".m4a", ".ogg", ".aac":
				return "audio/" + strings.TrimPrefix(ext, "."), nil
			case ".mp4", ".webm", ".mov":
				return "video/" + strings.TrimPrefix(ext, "."), nil
			case ".pdf":
				if bytes.HasPrefix(data, []byte("%PDF-")) {
					return "application/pdf", nil
				}
			}
		}
		return "", fmt.Errorf("tipe berkas '%s' (ekstensi %s) belum didukung. Harap gunakan foto (JPG, PNG, WEBP), dokumen PDF, atau rekaman audio/video yang sah", baseMIME, ext)
	}

	return baseMIME, nil
}

// verifyMagicBytes memeriksa header biner berkas bukti
func verifyMagicBytes(data []byte, ext string) (string, bool) {
	if len(data) < 4 {
		return "", false
	}

	// PDF: %PDF-
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		return "application/pdf", true
	}
	// PNG: \x89PNG\r\n\x1a\n
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return "image/png", true
	}
	// JPEG: \xFF\xD8\xFF
	if bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}) {
		return "image/jpeg", true
	}
	// WebP: RIFF....WEBP
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return "image/webp", true
	}
	// MP4 / MOV: ....ftyp
	if len(data) >= 8 && bytes.Equal(data[4:8], []byte("ftyp")) {
		if ext == ".mov" {
			return "video/quicktime", true
		}
		return "video/mp4", true
	}
	// WAV: RIFF....WAVE
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WAVE")) {
		return "audio/wav", true
	}
	// OGG: OggS
	if bytes.HasPrefix(data, []byte("OggS")) {
		return "audio/ogg", true
	}
	// MP3 with ID3: ID3
	if bytes.HasPrefix(data, []byte("ID3")) {
		return "audio/mpeg", true
	}
	// WebM: 1A 45 DF A3
	if bytes.HasPrefix(data, []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		return "video/webm", true
	}

	return "", false
}
