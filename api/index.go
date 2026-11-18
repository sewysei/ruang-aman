package handler

import (
	"log"
	"net/http"
	"strings"
	"sync"

	"ruangaman/internal/app"
)

var (
	application *app.App
	initOnce    sync.Once
	initErr     error
)

func getApp() (*app.App, error) {
	initOnce.Do(func() {
		application, initErr = app.New()
		if initErr != nil {
			log.Printf("[VERCEL ERROR] Inisialisasi aplikasi gagal: %v\n", initErr)
		}
	})
	return application, initErr
}

// Handler adalah fungsi entrypoint resmi yang dipanggil oleh Vercel Serverless Function
func Handler(w http.ResponseWriter, r *http.Request) {
	a, err := getApp()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"success":false,"message":"Inisialisasi server gagal: ` + err.Error() + `"}`))
		return
	}

	// Normalisasi path jika Vercel me-rewrite URL melalui header proxy
	if matchedPath := r.Header.Get("x-matched-path"); matchedPath != "" {
		r.URL.Path = matchedPath
	} else if forwardUri := r.Header.Get("x-forwarded-uri"); forwardUri != "" {
		// Bersihkan query string jika ada pada URI
		if idx := strings.Index(forwardUri, "?"); idx != -1 {
			r.URL.Path = forwardUri[:idx]
		} else {
			r.URL.Path = forwardUri
		}
	}

	a.Handler.ServeHTTP(w, r)
}
