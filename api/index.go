package handler

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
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

// resolvePath mengekstrak path asli yang dikirimkan oleh klien (browser / Postman)
// menghindari masalah rewrite internal Vercel yang mengubah path menjadi '/api/index.go'
func resolvePath(r *http.Request) string {
	// 1. Cek header Vercel untuk URI asli
	if fwd := r.Header.Get("x-forwarded-uri"); fwd != "" {
		if idx := strings.Index(fwd, "?"); idx != -1 {
			return fwd[:idx]
		}
		return fwd
	}

	if invoke := r.Header.Get("x-invoke-path"); invoke != "" {
		return invoke
	}

	// 2. Ambil dari RequestURI jika bukan berkas biner/skrip internal
	if r.RequestURI != "" && !strings.Contains(r.RequestURI, "index.go") {
		if parsed, err := url.ParseRequestURI(r.RequestURI); err == nil && parsed.Path != "" {
			return parsed.Path
		}
	}

	// 3. Fallback ke URL.Path jika bersih
	if r.URL != nil && r.URL.Path != "" && !strings.Contains(r.URL.Path, "index.go") {
		return r.URL.Path
	}

	return "/"
}

// Handler adalah fungsi entrypoint resmi yang dipanggil oleh Vercel Serverless Function
func Handler(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[PANIC RECOVERED]: %v\n", rec)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(fmt.Sprintf(`{"success":false,"message":"Internal Server Error: %v"}`, rec)))
		}
	}()

	a, err := getApp()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"success":false,"message":"Inisialisasi server gagal: ` + err.Error() + `"}`))
		return
	}

	// Set URL Path yang bersih agar dikenali oleh Router Go
	targetPath := resolvePath(r)
	r.URL.Path = targetPath

	a.Handler.ServeHTTP(w, r)
}
