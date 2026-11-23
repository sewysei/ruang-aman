package main

import (
	"fmt"
	"log"
	"net"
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

	targetPort := application.Config.Port
	listener, activePort, err := bindListener(targetPort)
	if err != nil {
		log.Fatalf("Gagal membuka port jaringan: %v", err)
	}

	srv := &http.Server{
		Handler:      application.Handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 45 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	fmt.Println(" Server lokal aktif di : http://localhost:" + activePort)
	fmt.Println(" Siap menerima request (Postman / Browser / Frontend)")
	fmt.Println("-----------------------------------------------------")
	fmt.Println(" Endpoint Tersedia:")
	fmt.Println("  [GET]  http://localhost:" + activePort + "/              (Health Check)")
	fmt.Println("  [GET]  http://localhost:" + activePort + "/api/directory  (Daftar Kontak Bantuan)")
	fmt.Println("  [GET]  http://localhost:" + activePort + "/api/articles   (Daftar Artikel Edukasi)")
	fmt.Println("  [POST] http://localhost:" + activePort + "/api/auth/register (Daftar Akun Pelapor Baru)")
	fmt.Println("  [POST] http://localhost:" + activePort + "/api/auth/login     (Login Akun/Satgas)")
	fmt.Println("  [POST] http://localhost:" + activePort + "/api/reports/create (Buat Laporan Baru)")
	fmt.Println("  [POST] http://localhost:" + activePort + "/api/reports/track  (Cek Status Laporan)")
	fmt.Println("  [GET]  http://localhost:" + activePort + "/api/reports/my-reports (Riwayat Laporan Saya)")
	fmt.Println("=====================================================")

	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server gagal berjalan: %v", err)
	}
}

// bindListener mencoba mengikat port yang diminta, dan jika ditolak oleh Windows (karena Hyper-V/NAT reserve),
// otomatis mencoba port alternatif yang aman (5000, 8888, 9000, 3000)
func bindListener(preferredPort string) (net.Listener, string, error) {
	candidatePorts := []string{preferredPort, "5000", "8888", "9000", "4000", "3000"}

	for _, port := range candidatePorts {
		l, err := net.Listen("tcp", ":"+port)
		if err == nil {
			if port != preferredPort {
				fmt.Printf("[INFO] Port %s dibatasi oleh Windows. Otomatis beralih ke port bebas: %s\n", preferredPort, port)
			}
			return l, port, nil
		}
	}

	return nil, "", fmt.Errorf("tidak dapat menemukan port yang tersedia pada kandidat: %v", candidatePorts)
}
