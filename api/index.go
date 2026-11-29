package handler

import (
	"encoding/json"
	"log"
	"net/http"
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
			log.Printf("[VERCEL ERROR] Inisialisasi aplikasi gagal (%T)", initErr)
		}
	})
	return application, initErr
}

// Handler adalah fungsi entrypoint resmi yang dipanggil oleh Vercel Serverless Function.
// Di Vercel, r.URL.Path sudah berisi path asli dari klien secara otomatis
// (misalnya "/" atau "/api/directory") — tidak perlu dimanipulasi.
func Handler(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Print("[PANIC RECOVERED]")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "message": "Layanan belum dapat memproses permintaan. Silakan coba kembali."})
		}
	}()

	a, err := getApp()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "message": "Layanan belum dapat dimulai. Silakan coba kembali."})
		return
	}

	a.Handler.ServeHTTP(w, r)
}
