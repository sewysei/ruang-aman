package middleware

import "net/http"

// CORSMiddleware menangani header Cross-Origin Resource Sharing
// agar API dapat diakses oleh aplikasi frontend yang terpisah (Beda Port / Domain).
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Dalam lingkungan produksi, ganti "*" dengan URL domain frontend yang sah (misal: "https://frontend-ruangaman.com")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")

		// Jika request adalah preflight OPTIONS (biasanya dikirim otomatis oleh browser via fetch/axios),
		// kembalikan status OK langsung.
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}
