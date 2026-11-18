package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"ruangaman/internal/app"
)

func main() {
	fmt.Println("=====================================================")
	fmt.Println("   RUANG AMAN (SAFE SPACE) - BACKEND API SERVER     ")
	fmt.Println("=====================================================")

	application, err := app.New()
	if err != nil {
		log.Fatalf("Kesalahan inisialisasi aplikasi: %v", err)
	}

	port := application.Config.Port
	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      application.Handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 45 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	fmt.Println(" Server lokal aktif di : http://localhost:" + port)
	fmt.Println(" Siap menerima request (Postman / Browser / Frontend)")
	fmt.Println("-----------------------------------------------------")
	fmt.Println(" Endpoint Tersedia:")
	fmt.Println("  [GET]  http://localhost:" + port + "/              (Health Check)")
	fmt.Println("  [GET]  http://localhost:" + port + "/api/directory  (Daftar Kontak Bantuan)")
	fmt.Println("  [POST] http://localhost:" + port + "/api/reports/create (Buat Laporan Baru)")
	fmt.Println("  [POST] http://localhost:" + port + "/api/reports/track  (Cek Status Laporan)")
	fmt.Println("  [POST] http://localhost:" + port + "/api/auth/login     (Login Akun/Satgas)")
	fmt.Println("=====================================================")

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server gagal berjalan: %v", err)
	}
}
