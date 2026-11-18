package app

import (
	"log"
	"net/http"

	"ruangaman/internal/cloudinary"
	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/handlers"
	"ruangaman/internal/middleware"
)

type App struct {
	Config  *config.Config
	Store   *database.Store
	Handler http.Handler
}

// New menginisialisasi seluruh komponen aplikasi Ruang Aman (Database, Cloudinary, Handlers, Router)
// Fungsi ini digunakan baik saat dijalankan secara lokal (main.go) maupun di Vercel Serverless (api/index.go).
func New() (*App, error) {
	cfg := config.Load()

	store, err := database.NewStore(cfg)
	if err != nil {
		return nil, err
	}

	cldService := cloudinary.NewService(cfg)
	if cldService.IsConfigured() {
		log.Println("[INFO] Layanan Cloudinary Storage AKTIF.")
	} else {
		log.Println("[INFO] Cloudinary belum dikonfigurasi. Fallback penyimpanan lokal / in-memory aktif.")
	}

	authHandler := handlers.NewAuthHandler(store, cfg)
	reportHandler := handlers.NewReportHandler(store, cfg, cldService)
	publicHandler := handlers.NewPublicHandler(store)

	mux := http.NewServeMux()

	// 1. Root & Health Check Endpoint
	mux.HandleFunc("/", publicHandler.HealthCheck)

	// 2. Sub-Router API Endpoints
	apiMux := http.NewServeMux()
	apiMux.HandleFunc("/api/directory", publicHandler.GetDirectory)          // GET: Direktori Kontak Bantuan
	apiMux.HandleFunc("/api/reports/create", reportHandler.CreateReport)     // POST: Buat Laporan Baru (Tamu/Login)
	apiMux.HandleFunc("/api/reports/track", reportHandler.TrackStatus)       // POST: Cek Status Laporan via Kode Kasus + PIN
	apiMux.HandleFunc("/api/reports/my-reports", reportHandler.GetMyReports) // GET: Riwayat Seluruh Laporan Milik Akun Login
	apiMux.HandleFunc("/api/auth/register", authHandler.Register)            // POST: Registrasi Akun Pelapor Baru (Opsional)
	apiMux.HandleFunc("/api/auth/login", authHandler.Login)                  // POST: Login Pengguna / Satgas

	// Fallback baca berkas upload jika disimpan di lokal
	apiMux.Handle("/uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir("./uploads"))))

	// Rantai Middleware: CORS -> Zero-IP / Privacy -> JWT Auth
	secureAPIHandler := middleware.CORSMiddleware(
		middleware.ZeroIPAndPrivacyMiddleware(
			middleware.OptionalAuthMiddleware(cfg.JWTSecret, apiMux),
		),
	)

	mux.Handle("/api/", secureAPIHandler)
	mux.Handle("/uploads/", secureAPIHandler)

	return &App{
		Config:  cfg,
		Store:   store,
		Handler: mux,
	}, nil
}
