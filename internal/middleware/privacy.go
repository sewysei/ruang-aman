package middleware

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ruangaman/internal/security"
)

type contextKey string

const UserClaimsKey contextKey = "user_claims"

// ZeroIPAndPrivacyMiddleware menghapus seluruh metadata jaringan (IP, User-Agent, Referer)
// agar server sama sekali tidak mencatat identitas perangkat pelapor sesuai prinsip Zero-Knowledge.
func ZeroIPAndPrivacyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Strip header pelacak jaringan & peramban
		r.RemoteAddr = "0.0.0.0:0"
		r.Header.Del("X-Forwarded-For")
		r.Header.Del("X-Real-IP")
		r.Header.Del("CF-Connecting-IP")
		r.Header.Del("True-Client-IP")
		r.Header.Del("Forwarded")
		r.Header.Del("X-Client-IP")
		r.Header.Del("User-Agent")

		// Header keamanan dan anti-cache untuk privasi darurat (Quick Exit safety)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "interest-cohort=()")

		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, private")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("X-Privacy-Policy", "Zero-IP-Logging-Active")
		}

		// Isolasi khusus untuk endpoint chat aman terikat kasus
		if strings.Contains(r.URL.Path, "/chat") {
			w.Header().Set("X-Analytics-Isolated", "true")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; script-src 'self'; tracker-src 'none'")
		}

		next.ServeHTTP(w, r)
	})
}

// OptionalAuthMiddleware membaca token JWT jika tersedia (via header Authorization atau query parameter token) tanpa menghalangi pengguna Tamu/Anonim
func OptionalAuthMiddleware(jwtSecret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(authHeader, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		} else if qToken := strings.TrimSpace(r.URL.Query().Get("token")); qToken != "" {
			token = qToken
		}
		if token != "" {
			if claims, err := security.VerifyJWT(token, jwtSecret); err == nil {
				ctx := context.WithValue(r.Context(), UserClaimsKey, claims)
				r = r.WithContext(ctx)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func GetClaims(r *http.Request) *security.JWTClaims {
	if val := r.Context().Value(UserClaimsKey); val != nil {
		if claims, ok := val.(*security.JWTClaims); ok {
			return claims
		}
	}
	return nil
}

var userActiveChecker func(userID string) (bool, error)

// SetUserActiveChecker mendaftarkan fungsi verifikasi keaktifan akun pengguna
func SetUserActiveChecker(checker func(userID string) (bool, error)) {
	userActiveChecker = checker
}

// RequireRole membatasi akses handler hanya untuk pengguna login dengan peran (RBAC) tertentu
func RequireRole(allowedRoles ...string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			claims := GetClaims(r)
			if claims == nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]interface{}{
					"success": false,
					"message": "Sesi tidak ditemukan atau telah berakhir. Harap login terlebih dahulu.",
				})
				return
			}

			if userActiveChecker != nil {
				active, err := userActiveChecker(claims.UserID)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusServiceUnavailable)
					_ = json.NewEncoder(w).Encode(map[string]interface{}{
						"success": false,
						"message": "Layanan sedang mengalami kendala. Silakan coba kembali.",
					})
					return
				}
				if err != nil || !active {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					json.NewEncoder(w).Encode(map[string]interface{}{
						"success": false,
						"message": "Akun Anda saat ini dinonaktifkan atau tidak ditemukan. Harap hubungi administrator.",
					})
					return
				}
			}

			hasRole := false
			for _, role := range allowedRoles {
				if claims.Role == role {
					hasRole = true
					break
				}
			}

			if !hasRole {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]interface{}{
					"success": false,
					"message": "Akses ditolak: peran Anda tidak memiliki hak untuk melakukan tindakan ini.",
				})
				return
			}

			next.ServeHTTP(w, r)
		}
	}
}
