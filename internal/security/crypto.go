package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

const caseCodeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// GenerateCaseCode menghasilkan kode kasus unik ramah baca seperti RA-7K2M-9QX4
func GenerateCaseCode() (string, error) {
	part1, err := randomChars(4)
	if err != nil {
		return "", err
	}
	part2, err := randomChars(4)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("RA-%s-%s", part1, part2), nil
}

// GenerateRandomPIN menghasilkan PIN 6 digit acak jika pelapor meminta generator otomatis
func GenerateRandomPIN() (string, error) {
	const digits = "0123456789"
	var sb strings.Builder
	for i := 0; i < 6; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(digits))))
		if err != nil {
			return "", err
		}
		sb.WriteByte(digits[n.Int64()])
	}
	return sb.String(), nil
}

func GenerateID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(b))
}

func randomChars(length int) (string, error) {
	var sb strings.Builder
	max := big.NewInt(int64(len(caseCodeAlphabet)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		sb.WriteByte(caseCodeAlphabet[n.Int64()])
	}
	return sb.String(), nil
}

// HashPINArgon2id meng-hash PIN Kode Kasus menggunakan Argon2id
func HashPINArgon2id(pin string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	timeCost := uint32(2)
	memory := uint32(64 * 1024)
	threads := uint8(2)
	keyLen := uint32(32)

	hash := argon2.IDKey([]byte(pin), salt, timeCost, memory, threads, keyLen)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)

	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", memory, timeCost, threads, b64Salt, b64Hash), nil
}

// VerifyPIN memverifikasi PIN terhadap hash Argon2id atau bcrypt
func VerifyPIN(pin, encodedHash string) bool {
	pin = strings.TrimSpace(pin)
	if strings.HasPrefix(encodedHash, "$argon2id$") {
		parts := strings.Split(encodedHash, "$")
		if len(parts) != 6 {
			return false
		}
		var memory, timeCost uint32
		var threads uint8
		_, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeCost, &threads)
		if err != nil {
			return false
		}
		salt, err := base64.RawStdEncoding.DecodeString(parts[4])
		if err != nil {
			return false
		}
		expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
		if err != nil {
			return false
		}
		computed := argon2.IDKey([]byte(pin), salt, timeCost, memory, threads, uint32(len(expectedHash)))
		return subtle.ConstantTimeCompare(computed, expectedHash) == 1
	}

	err := bcrypt.CompareHashAndPassword([]byte(encodedHash), []byte(pin))
	return err == nil
}

// HashPasswordBcrypt meng-hash password akun menggunakan bcrypt
func HashPasswordBcrypt(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	return string(bytes), err
}

func VerifyPassword(password, hash string) bool {
	return VerifyPIN(password, hash)
}

// ComputeSHA256 menghitung hash kriptografis SHA-256 untuk integritas berkas bukti
func ComputeSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// HashAccountForProtectedReport membuat pengenal satu arah (HMAC-SHA256)
// agar pengguna login dapat melihat laporannya di "Riwayat Laporan Saya"
// tanpa pernah mengekspos ID akun asli kepada Satgas jika memilih Anonim Terlindung.
func HashAccountForProtectedReport(userID, salt string) string {
	mac := hmac.New(sha256.New, []byte(salt))
	mac.Write([]byte("protected_report_owner:" + userID))
	return hex.EncodeToString(mac.Sum(nil))
}

// ComputeAuditIntegrityHash menghitung rantai hash untuk log audit tamper-proof
func ComputeAuditIntegrityHash(prevHash, actorID, action, targetCase, details, createdAt string) string {
	payload := fmt.Sprintf("%s|%s|%s|%s|%s|%s", prevHash, actorID, action, targetCase, details, createdAt)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

// CalculateTriageScore menghitung skor risiko objektif dan tingkat prioritas otomatis
func CalculateTriageScore(category string, immediateThreat, powerImbalance, repeatAbuse, vulnerableVictim bool) (int, string) {
	score := 15 // Skor dasar setiap laporan

	catLower := strings.ToLower(category)
	if strings.Contains(catLower, "fisik") || strings.Contains(catLower, "pemerkosaan") || strings.Contains(catLower, "penculikan") {
		score += 20
	} else if strings.Contains(catLower, "daring") || strings.Contains(catLower, "kbgo") || strings.Contains(catLower, "pemerasan") {
		score += 15
	} else {
		score += 10
	}

	if immediateThreat {
		score += 35
	}
	if powerImbalance {
		score += 20
	}
	if repeatAbuse {
		score += 15
	}
	if vulnerableVictim {
		score += 15
	}

	if score > 100 {
		score = 100
	}

	var priority string
	switch {
	case immediateThreat || score >= 75:
		priority = "Darurat / Kritis"
	case score >= 55:
		priority = "Tinggi"
	case score >= 35:
		priority = "Sedang"
	default:
		priority = "Standar"
	}

	return score, priority
}

// JWT Claims & Signing
type JWTClaims struct {
	UserID      string `json:"sub"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	Exp         int64  `json:"exp"`
}

func GenerateJWT(userID, username, displayName, role, secret string, ttl time.Duration) (string, error) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claims := JWTClaims{
		UserID:      userID,
		Username:    username,
		DisplayName: displayName,
		Role:        role,
		Exp:         time.Now().Add(ttl).Unix(),
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(claimsJSON)
	signingInput := header + "." + payload

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	return signingInput + "." + sig, nil
}

func VerifyJWT(tokenStr, secret string) (*JWTClaims, error) {
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return nil, errors.New("format token tidak valid")
	}
	signingInput := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	if subtle.ConstantTimeCompare([]byte(parts[2]), []byte(expectedSig)) != 1 {
		return nil, errors.New("tanda tangan token tidak sah")
	}

	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var claims JWTClaims
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return nil, err
	}
	if time.Now().Unix() > claims.Exp {
		return nil, errors.New("sesi telah berakhir, silakan masuk kembali")
	}
	return &claims, nil
}

// CasePINRateLimiter mencegah brute-force pada Kode Kasus + PIN tanpa mencatat IP pelapor.
// Mendukung Upstash Redis REST API untuk lingkungan serverless (Vercel) dan fallback in-memory lokal.
type CasePINRateLimiter struct {
	mu           sync.Mutex
	attempts     map[string][]time.Time
	upstashURL   string
	upstashToken string
	httpClient   *http.Client
}

func NewCasePINRateLimiter() *CasePINRateLimiter {
	return &CasePINRateLimiter{
		attempts:     make(map[string][]time.Time),
		upstashURL:   strings.TrimRight(os.Getenv("UPSTASH_REDIS_REST_URL"), "/"),
		upstashToken: os.Getenv("UPSTASH_REDIS_REST_TOKEN"),
		httpClient:   &http.Client{Timeout: 3 * time.Second},
	}
}

func (r *CasePINRateLimiter) Allow(caseCode string) bool {
	key := "rl_case:" + strings.ToUpper(strings.TrimSpace(caseCode))

	// Jika Upstash Redis dikonfigurasi, gunakan Redis terdistribusi
	if r.upstashURL != "" && r.upstashToken != "" {
		if allowed, ok := r.allowUpstash(key); ok {
			return allowed
		}
	}

	// Fallback ke penyimpanan memori lokal
	r.mu.Lock()
	defer r.mu.Unlock()

	rawKey := strings.ToUpper(strings.TrimSpace(caseCode))
	now := time.Now()
	windowStart := now.Add(-5 * time.Minute)

	history := r.attempts[rawKey]
	var valid []time.Time
	for _, t := range history {
		if t.After(windowStart) {
			valid = append(valid, t)
		}
	}

	if len(valid) >= 8 {
		r.attempts[rawKey] = valid
		return false
	}

	valid = append(valid, now)
	r.attempts[rawKey] = valid
	return true
}

func (r *CasePINRateLimiter) allowUpstash(key string) (bool, bool) {
	// Endpoint pipeline Upstash: INCR dan EXPIRE jika baru
	reqURL := fmt.Sprintf("%s/incr/%s", r.upstashURL, key)
	req, err := http.NewRequest(http.MethodPost, reqURL, nil)
	if err != nil {
		return true, false
	}
	req.Header.Set("Authorization", "Bearer "+r.upstashToken)

	resp, err := r.httpClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		return true, false // Fallback ke memori jika jaringan bermasalah
	}
	defer resp.Body.Close()

	var result struct {
		Result int `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return true, false
	}

	// Jika ini percobaan pertama, atur TTL 300 detik (5 menit)
	if result.Result == 1 {
		expURL := fmt.Sprintf("%s/expire/%s/300", r.upstashURL, key)
		if expReq, err := http.NewRequest(http.MethodPost, expURL, nil); err == nil {
			expReq.Header.Set("Authorization", "Bearer "+r.upstashToken)
			if expResp, err := r.httpClient.Do(expReq); err == nil {
				_ = expResp.Body.Close()
			}
		}
	}

	return result.Result <= 8, true
}

func (r *CasePINRateLimiter) Reset(caseCode string) {
	rawKey := strings.ToUpper(strings.TrimSpace(caseCode))
	key := "rl_case:" + rawKey

	if r.upstashURL != "" && r.upstashToken != "" {
		delURL := fmt.Sprintf("%s/del/%s", r.upstashURL, key)
		if req, err := http.NewRequest(http.MethodPost, delURL, nil); err == nil {
			req.Header.Set("Authorization", "Bearer "+r.upstashToken)
			if resp, err := r.httpClient.Do(req); err == nil {
				_ = resp.Body.Close()
			}
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.attempts, rawKey)
}
