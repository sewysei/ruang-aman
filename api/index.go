package handler

import (
	"fmt"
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
			log.Printf("[VERCEL ERROR] Inisialisasi aplikasi gagal: %v\n", initErr)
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
		w.Write([]byte(`{"success":false,"message":"` + err.Error() + `"}`))
		return
	}

	a.Handler.ServeHTTP(w, r)
}
