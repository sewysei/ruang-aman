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
	vaultHandler := handlers.NewVaultHandler(store, cldService)
	chatHandler := handlers.NewChatHandler(store, cfg.AccountHashSalt, cldService)
	satgasHandler := handlers.NewSatgasHandler(store)
	adminHandler := handlers.NewAdminHandler(store)
	articleHandler := handlers.NewArticleHandler(store)
	regionHandler := handlers.NewRegionHandler(store)
	universityHandler := handlers.NewUniversityHandler(store, cfg)

	mux := http.NewServeMux()

	// 1. Root & Health Check Endpoint
	mux.HandleFunc("/", publicHandler.HealthCheck)

	// 2. API Endpoints
	mux.HandleFunc("/api/directory", publicHandler.GetDirectory) // GET: Direktori Kontak Bantuan
	mux.HandleFunc("GET /api/provinces", regionHandler.GetProvinces)
	mux.HandleFunc("GET /api/cities", regionHandler.GetCities)
	mux.HandleFunc("GET /api/universities", universityHandler.GetUniversities)
	mux.HandleFunc("GET /api/universities/applications/template", universityHandler.GetApplicationTemplate)
	mux.HandleFunc("POST /api/universities/applications", universityHandler.CreateApplication)
	mux.HandleFunc("/api/reports/create", reportHandler.CreateReport)     // POST: Buat Laporan Baru (Tamu/Login)
	mux.HandleFunc("/api/reports/track", reportHandler.TrackStatus)       // POST: Cek Status Laporan via Kode Kasus + PIN
	mux.HandleFunc("/api/reports/my-reports", reportHandler.GetMyReports) // GET: Riwayat Seluruh Laporan Milik Akun Login
	mux.HandleFunc("DELETE /api/reports/delete", reportHandler.DeleteReport)
	mux.HandleFunc("/api/auth/register", authHandler.Register) // POST: Registrasi Akun Pelapor Baru (Opsional)
	mux.HandleFunc("/api/auth/login", authHandler.Login)       // POST: Login Pengguna / Satgas
	mux.HandleFunc("PUT /api/auth/university",
		middleware.RequireRole("pelapor", "saksi")(authHandler.UpdateUniversity))
	mux.HandleFunc("/api/vault/upload", vaultHandler.UploadPreReportEvidence)
	mux.HandleFunc("/api/chat/messages", chatHandler.GetMessages)
	mux.HandleFunc("/api/chat/send", chatHandler.SendMessage)
	mux.HandleFunc("GET /api/articles", articleHandler.GetArticles)
	mux.HandleFunc("GET /api/articles/{id}", articleHandler.GetArticle)
	mux.HandleFunc("GET /api/public/education", articleHandler.GetArticles)
	mux.HandleFunc("GET /api/public/heatmap", publicHandler.GetHeatmap)

	// Panel Satgas: hanya dapat diakses oleh Satgas atau Super Admin.
	mux.HandleFunc("GET /api/satgas/reports",
		middleware.RequireRole("satgas", "super_admin")(satgasHandler.GetReports))
	mux.HandleFunc("GET /api/satgas/reports/{case_code}",
		middleware.RequireRole("satgas", "super_admin")(satgasHandler.GetReportDetail))
	mux.HandleFunc("POST /api/satgas/reports/update-status",
		middleware.RequireRole("satgas", "super_admin")(satgasHandler.UpdateStatus))
	mux.HandleFunc("POST /api/satgas/reports/notes",
		middleware.RequireRole("satgas", "super_admin")(satgasHandler.AddNote))

	// Panel Super Admin: hanya dapat diakses oleh Super Admin.
	mux.HandleFunc("GET /api/admin/users",
		middleware.RequireRole("super_admin")(adminHandler.GetUsers))
	mux.HandleFunc("POST /api/admin/users",
		middleware.RequireRole("super_admin")(adminHandler.CreateUser))
	mux.HandleFunc("POST /api/admin/users/toggle",
		middleware.RequireRole("super_admin")(adminHandler.ToggleUser))
	mux.HandleFunc("GET /api/admin/stats",
		middleware.RequireRole("super_admin")(adminHandler.GetStats))
	mux.HandleFunc("GET /api/admin/universities",
		middleware.RequireRole("super_admin")(universityHandler.GetAdminUniversities))
	mux.HandleFunc("POST /api/admin/universities",
		middleware.RequireRole("super_admin")(universityHandler.CreateUniversity))
	mux.HandleFunc("GET /api/admin/university-applications",
		middleware.RequireRole("super_admin")(universityHandler.GetApplications))
	mux.HandleFunc("POST /api/admin/university-applications/{id}/review",
		middleware.RequireRole("super_admin")(universityHandler.ReviewApplication))
	mux.HandleFunc("GET /api/admin/university-applications/{id}/document",
		middleware.RequireRole("super_admin")(universityHandler.GetApplicationDocument))
	mux.HandleFunc("POST /api/admin/university-applications/{id}/notify",
		middleware.RequireRole("super_admin")(universityHandler.NotifyApplication))
	mux.HandleFunc("PUT /api/admin/reports/{case_code}/university",
		middleware.RequireRole("super_admin")(universityHandler.AssignLegacyReport))
	mux.HandleFunc("PUT /api/admin/users/{id}/university",
		middleware.RequireRole("super_admin")(adminHandler.SetSatgasUniversity))
	mux.HandleFunc("POST /api/admin/directory",
		middleware.RequireRole("super_admin")(adminHandler.CreateDirectoryItem))
	mux.HandleFunc("PUT /api/admin/directory/{id}",
		middleware.RequireRole("super_admin")(adminHandler.UpdateDirectoryItem))
	mux.HandleFunc("DELETE /api/admin/directory/{id}",
		middleware.RequireRole("super_admin")(adminHandler.DeleteDirectoryItem))
	mux.HandleFunc("POST /api/admin/articles",
		middleware.RequireRole("super_admin")(articleHandler.CreateArticle))
	mux.HandleFunc("PUT /api/admin/articles/{id}",
		middleware.RequireRole("super_admin")(articleHandler.UpdateArticle))
	mux.HandleFunc("DELETE /api/admin/articles/{id}",
		middleware.RequireRole("super_admin")(articleHandler.DeleteArticle))

	// Fallback baca berkas upload jika disimpan di lokal
	mux.Handle("/uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir("./uploads"))))

	// Rantai Middleware untuk seluruh aplikasi: CORS -> Zero-IP / Privacy -> JWT Auth
	secureHandler := middleware.CORSMiddleware(
		middleware.ZeroIPAndPrivacyMiddleware(
			middleware.OptionalAuthMiddleware(cfg.JWTSecret, mux),
		),
	)

	return &App{
		Config:  cfg,
		Store:   store,
		Handler: secureHandler,
	}, nil
}
