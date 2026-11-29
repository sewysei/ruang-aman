package app

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"ruangaman/internal/cloudinary"
	"ruangaman/internal/config"
	"ruangaman/internal/database"
	"ruangaman/internal/email"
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
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	store, err := database.NewStore(cfg)
	if err != nil {
		return nil, err
	}

	cldService := cloudinary.NewService(cfg)
	if cldService.IsConfigured() {
		log.Println("[INFO] Layanan Cloudinary Storage AKTIF.")
	} else {
		log.Println("[INFO] Cloudinary belum dikonfigurasi. Fallback penyimpanan lokal / in-memory aktif.")
		if os.Getenv("VERCEL") != "" || os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
			log.Println("[PERINGATAN KRITIS] Sistem berjalan di lingkungan serverless namun Cloudinary belum dikonfigurasi! Berkas unggahan lokal di ./uploads bersifat sementara dan akan hilang.")
		}
	}

	// Daftarkan callback verifikasi akun aktif untuk seluruh middleware RequireRole
	middleware.SetUserActiveChecker(func(userID string) (bool, error) {
		u, err := store.GetUserByID(userID)
		if err != nil {
			return false, err
		}
		return u.IsActive, nil
	})

	emailService := email.NewService(cfg)
	authHandler := handlers.NewAuthHandler(store, cfg)
	reportHandler := handlers.NewReportHandler(store, cfg, cldService)
	publicHandler := handlers.NewPublicHandler(store)
	vaultHandler := handlers.NewVaultHandler(store, cldService)
	chatHandler := handlers.NewChatHandler(store, cfg.AccountHashSalt, cldService)
	satgasHandler := handlers.NewSatgasHandler(store, emailService)
	adminHandler := handlers.NewAdminHandler(store)
	articleHandler := handlers.NewArticleHandler(store, cldService)
	regionHandler := handlers.NewRegionHandler(store)
	universityHandler := handlers.NewUniversityHandler(store, cfg)
	locationHandler := handlers.NewLocationHandler(store)

	mux := http.NewServeMux()

	// 1. Root & Health Check Endpoint
	mux.HandleFunc("/", publicHandler.HealthCheck)

	// 2. API Endpoints
	mux.HandleFunc("/api/directory", publicHandler.GetDirectory) // GET: Direktori Kontak Bantuan
	mux.HandleFunc("GET /api/locations", locationHandler.GetPublicLocations)
	mux.HandleFunc("GET /api/provinces", regionHandler.GetProvinces)
	mux.HandleFunc("GET /api/cities", regionHandler.GetCities)
	mux.HandleFunc("GET /api/universities", universityHandler.GetUniversities)
	mux.HandleFunc("GET /api/universities/applications/template", universityHandler.GetApplicationTemplate)
	mux.HandleFunc("POST /api/universities/applications", universityHandler.CreateApplication)
	mux.HandleFunc("/api/reports/create", reportHandler.CreateReport)   // POST: Buat Laporan Baru (Tamu/Login)
	mux.HandleFunc("POST /api/public/track", reportHandler.TrackStatus) // POST: Pelacakan publik dengan Kode Kasus + PIN
	mux.HandleFunc("POST /api/user/track",
		middleware.RequireRole("pelapor", "saksi")(reportHandler.TrackUserStatus))
	mux.HandleFunc("GET /api/user/my-reports/info",
		middleware.RequireRole("pelapor", "saksi")(reportHandler.GetMyReportsInfo))
	mux.HandleFunc("/api/reports/my-reports", reportHandler.GetMyReports)                // GET: Riwayat Seluruh Laporan Milik Akun Login
	mux.HandleFunc("POST /api/reports/my-reports/unlock", reportHandler.UnlockMyReports) // POST: Buka Kunci Riwayat dengan PIN
	mux.HandleFunc("DELETE /api/reports/delete", reportHandler.DeleteReport)
	mux.HandleFunc("/api/auth/register", authHandler.Register) // POST: Registrasi Akun Pelapor Baru (Opsional)
	mux.HandleFunc("/api/auth/login", authHandler.Login)       // POST: Login Pengguna / Satgas / Admin
	mux.HandleFunc("POST /api/auth/verification/send", authHandler.SendVerificationEmail)
	mux.HandleFunc("GET /api/auth/verify-email", authHandler.VerifyEmail)
	mux.HandleFunc("POST /api/auth/profile/history-lock",
		middleware.RequireRole("pelapor", "saksi", "satgas", "admin", "super_admin")(authHandler.SetHistoryLock))
	mux.HandleFunc("PUT /api/auth/university",
		middleware.RequireRole("pelapor", "saksi")(authHandler.UpdateUniversity))
	mux.HandleFunc("POST /api/vault/upload", vaultHandler.UploadPreReportEvidence)
	mux.HandleFunc("GET /api/vault/{vault_key}", vaultHandler.GetPreReportEvidence)
	mux.HandleFunc("/api/chat/messages", chatHandler.GetMessages)
	mux.HandleFunc("/api/chat/send", chatHandler.SendMessage)
	mux.HandleFunc("POST /api/chat/read", chatHandler.MarkAsRead)
	mux.HandleFunc("GET /api/chat/stream", chatHandler.StreamMessages)
	mux.HandleFunc("GET /api/articles", articleHandler.GetArticles)
	mux.HandleFunc("GET /api/articles/{id}", articleHandler.GetArticle)
	mux.HandleFunc("GET /api/public/education", articleHandler.GetArticles)
	mux.HandleFunc("GET /api/public/heatmap", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "Peta panas tersedia melalui jalur sesuai peran akun Anda. Silakan gunakan jalur tersebut setelah login.",
		})
	})
	mux.HandleFunc("GET /api/user/heatmap",
		middleware.RequireRole("pelapor", "saksi")(publicHandler.GetHeatmap))
	mux.HandleFunc("GET /api/satgas/heatmap",
		middleware.RequireRole("satgas")(publicHandler.GetHeatmap))
	mux.HandleFunc("GET /api/admin/heatmap",
		middleware.RequireRole("admin")(publicHandler.GetHeatmap))
	mux.HandleFunc("GET /api/superadmin/heatmap",
		middleware.RequireRole("super_admin")(publicHandler.GetHeatmap))
	mux.HandleFunc("GET /api/incident-categories", publicHandler.GetIncidentCategories)

	// Panel Satgas: statistik dan laporan hanya untuk Satgas.
	mux.HandleFunc("GET /api/satgas/stats",
		middleware.RequireRole("satgas")(satgasHandler.GetStats))
	// Panel laporan Satgas dapat diakses Satgas atau Super Admin.
	mux.HandleFunc("GET /api/satgas/reports",
		middleware.RequireRole("satgas", "super_admin")(satgasHandler.GetReports))
	mux.HandleFunc("GET /api/satgas/reports/export",
		middleware.RequireRole("satgas", "super_admin")(satgasHandler.ExportReportsCSV))
	mux.HandleFunc("GET /api/satgas/reports/{case_code}",
		middleware.RequireRole("satgas", "super_admin")(satgasHandler.GetReportDetail))
	mux.HandleFunc("POST /api/satgas/reports/update-status",
		middleware.RequireRole("satgas", "super_admin")(satgasHandler.UpdateStatus))
	mux.HandleFunc("POST /api/satgas/reports/notes",
		middleware.RequireRole("satgas", "super_admin")(satgasHandler.AddNote))

	// Panel Super Admin: hanya dapat diakses oleh Super Admin.
	mux.HandleFunc("GET /api/superadmin/audit/verify",
		middleware.RequireRole("super_admin")(adminHandler.VerifyAuditIntegrity))
	mux.HandleFunc("GET /api/superadmin/users",
		middleware.RequireRole("super_admin")(adminHandler.GetUsers))
	mux.HandleFunc("GET /api/superadmin/users/{id}",
		middleware.RequireRole("super_admin")(adminHandler.GetUsers))
	mux.HandleFunc("POST /api/superadmin/users",
		middleware.RequireRole("super_admin")(adminHandler.CreateUser))
	mux.HandleFunc("POST /api/superadmin/users/toggle",
		middleware.RequireRole("super_admin")(adminHandler.ToggleUser))
	mux.HandleFunc("GET /api/superadmin/stats",
		middleware.RequireRole("super_admin")(adminHandler.GetStats))
	mux.HandleFunc("GET /api/superadmin/universities",
		middleware.RequireRole("super_admin")(universityHandler.GetAdminUniversities))
	mux.HandleFunc("GET /api/superadmin/universities/{id}",
		middleware.RequireRole("super_admin")(universityHandler.GetSuperAdminUniversityDetail))
	mux.HandleFunc("POST /api/superadmin/universities",
		middleware.RequireRole("super_admin")(universityHandler.CreateUniversity))
	mux.HandleFunc("PUT /api/superadmin/universities/{id}/admin",
		middleware.RequireRole("super_admin")(adminHandler.SetUniversityAdmin))
	mux.HandleFunc("GET /api/superadmin/university-applications",
		middleware.RequireRole("super_admin")(universityHandler.GetApplications))
	mux.HandleFunc("GET /api/superadmin/university-applications/{id}",
		middleware.RequireRole("super_admin")(universityHandler.GetApplication))
	mux.HandleFunc("POST /api/superadmin/university-applications/{id}/review",
		middleware.RequireRole("super_admin")(universityHandler.ReviewApplication))
	mux.HandleFunc("GET /api/superadmin/university-applications/{id}/document",
		middleware.RequireRole("super_admin")(universityHandler.GetApplicationDocument))
	mux.HandleFunc("POST /api/superadmin/university-applications/{id}/notify",
		middleware.RequireRole("super_admin")(universityHandler.NotifyApplication))
	mux.HandleFunc("PUT /api/superadmin/reports/{case_code}/university",
		middleware.RequireRole("super_admin")(universityHandler.AssignLegacyReport))
	mux.HandleFunc("PUT /api/superadmin/users/{id}/university",
		middleware.RequireRole("super_admin")(adminHandler.SetSatgasUniversity))
	mux.HandleFunc("GET /api/superadmin/directory",
		middleware.RequireRole("super_admin")(adminHandler.GetSuperAdminDirectory))
	mux.HandleFunc("GET /api/superadmin/directory/{id}",
		middleware.RequireRole("super_admin")(adminHandler.GetDirectoryItem))
	mux.HandleFunc("POST /api/superadmin/directory",
		middleware.RequireRole("super_admin")(adminHandler.CreateDirectoryItem))
	mux.HandleFunc("PUT /api/superadmin/directory/{id}",
		middleware.RequireRole("super_admin")(adminHandler.UpdateDirectoryItem))
	mux.HandleFunc("DELETE /api/superadmin/directory/{id}",
		middleware.RequireRole("super_admin")(adminHandler.DeleteDirectoryItem))
	mux.HandleFunc("GET /api/superadmin/directory-categories",
		middleware.RequireRole("super_admin")(adminHandler.ListSuperAdminDirectoryCategories))
	mux.HandleFunc("GET /api/superadmin/directory-categories/{id}",
		middleware.RequireRole("super_admin")(adminHandler.GetSuperAdminDirectoryCategory))
	mux.HandleFunc("POST /api/superadmin/directory-categories",
		middleware.RequireRole("super_admin")(adminHandler.CreateSuperAdminDirectoryCategory))
	mux.HandleFunc("PUT /api/superadmin/directory-categories/{id}",
		middleware.RequireRole("super_admin")(adminHandler.UpdateSuperAdminDirectoryCategory))
	mux.HandleFunc("DELETE /api/superadmin/directory-categories/{id}",
		middleware.RequireRole("super_admin")(adminHandler.DeleteSuperAdminDirectoryCategory))

	mux.HandleFunc("GET /api/superadmin/incident-categories",
		middleware.RequireRole("super_admin")(adminHandler.ListIncidentCategories))
	mux.HandleFunc("GET /api/superadmin/incident-categories/{id}",
		middleware.RequireRole("super_admin")(adminHandler.GetIncidentCategory))
	mux.HandleFunc("POST /api/superadmin/incident-categories",
		middleware.RequireRole("super_admin")(adminHandler.CreateIncidentCategory))
	mux.HandleFunc("PUT /api/superadmin/incident-categories/{id}",
		middleware.RequireRole("super_admin")(adminHandler.UpdateIncidentCategory))
	mux.HandleFunc("DELETE /api/superadmin/incident-categories/{id}",
		middleware.RequireRole("super_admin")(adminHandler.DeleteIncidentCategory))

	mux.HandleFunc("GET /api/superadmin/article-categories",
		middleware.RequireRole("super_admin")(articleHandler.ListCategories))
	mux.HandleFunc("GET /api/superadmin/article-categories/{name}",
		middleware.RequireRole("super_admin")(articleHandler.GetCategory))
	mux.HandleFunc("POST /api/superadmin/article-categories",
		middleware.RequireRole("super_admin")(articleHandler.CreateCategory))
	mux.HandleFunc("PUT /api/superadmin/article-categories/{name}",
		middleware.RequireRole("super_admin")(articleHandler.UpdateCategory))
	mux.HandleFunc("DELETE /api/superadmin/article-categories/{name}",
		middleware.RequireRole("super_admin")(articleHandler.DeleteCategory))
	mux.HandleFunc("GET /api/superadmin/articles/{id}",
		middleware.RequireRole("super_admin")(articleHandler.GetArticle))
	mux.HandleFunc("POST /api/superadmin/articles",
		middleware.RequireRole("super_admin")(articleHandler.CreateArticle))
	mux.HandleFunc("PUT /api/superadmin/articles/{id}",
		middleware.RequireRole("super_admin")(articleHandler.UpdateArticle))
	mux.HandleFunc("DELETE /api/superadmin/articles/{id}",
		middleware.RequireRole("super_admin")(articleHandler.DeleteArticle))

	// Panel Admin Universitas: setiap operasi dibatasi pada university_id akun admin.
	mux.HandleFunc("GET /api/admin/university",
		middleware.RequireRole("admin")(adminHandler.GetUniversity))
	mux.HandleFunc("GET /api/admin/stats",
		middleware.RequireRole("admin")(adminHandler.GetUniversityStats))
	mux.HandleFunc("GET /api/admin/universities/{id}",
		middleware.RequireRole("admin")(adminHandler.GetUniversity))
	mux.HandleFunc("GET /api/admin/users",
		middleware.RequireRole("admin")(adminHandler.GetUniversityUsers))
	mux.HandleFunc("GET /api/admin/satgas",
		middleware.RequireRole("admin")(adminHandler.GetUniversitySatgas))
	mux.HandleFunc("POST /api/admin/satgas",
		middleware.RequireRole("admin")(adminHandler.CreateUniversitySatgas))
	mux.HandleFunc("PUT /api/admin/satgas/{id}",
		middleware.RequireRole("admin")(adminHandler.UpdateUniversitySatgas))
	mux.HandleFunc("POST /api/admin/satgas/{id}/toggle",
		middleware.RequireRole("admin")(adminHandler.ToggleUniversitySatgas))
	mux.HandleFunc("GET /api/admin/directory/{id}",
		middleware.RequireRole("admin")(adminHandler.GetUniversityDirectoryItem))
	mux.HandleFunc("POST /api/admin/directory",
		middleware.RequireRole("admin")(adminHandler.CreateUniversityDirectoryItem))
	mux.HandleFunc("PUT /api/admin/directory/{id}",
		middleware.RequireRole("admin")(adminHandler.UpdateUniversityDirectoryItem))
	mux.HandleFunc("DELETE /api/admin/directory/{id}",
		middleware.RequireRole("admin")(adminHandler.DeleteUniversityDirectoryItem))
	mux.HandleFunc("GET /api/admin/directory-categories",
		middleware.RequireRole("admin")(adminHandler.ListUniversityDirectoryCategories))
	mux.HandleFunc("GET /api/admin/directory-categories/{id}",
		middleware.RequireRole("admin")(adminHandler.GetUniversityDirectoryCategory))
	mux.HandleFunc("POST /api/admin/directory-categories",
		middleware.RequireRole("admin")(adminHandler.CreateUniversityDirectoryCategory))
	mux.HandleFunc("PUT /api/admin/directory-categories/{id}",
		middleware.RequireRole("admin")(adminHandler.UpdateUniversityDirectoryCategory))
	mux.HandleFunc("DELETE /api/admin/directory-categories/{id}",
		middleware.RequireRole("admin")(adminHandler.DeleteUniversityDirectoryCategory))
	mux.HandleFunc("GET /api/admin/locations",
		middleware.RequireRole("admin")(locationHandler.GetUniversityLocations))
	mux.HandleFunc("GET /api/admin/locations/{id}",
		middleware.RequireRole("admin")(locationHandler.GetUniversityLocation))
	mux.HandleFunc("POST /api/admin/locations",
		middleware.RequireRole("admin")(locationHandler.CreateUniversityLocation))
	mux.HandleFunc("PUT /api/admin/locations/{id}",
		middleware.RequireRole("admin")(locationHandler.UpdateUniversityLocation))
	mux.HandleFunc("DELETE /api/admin/locations/{id}",
		middleware.RequireRole("admin")(locationHandler.DeleteUniversityLocation))

	// Endpoint Cron Internal Pembersihan Bukti Pra-Lapor Kedaluwarsa
	mux.HandleFunc("GET /api/internal/cron/purge-vault", vaultHandler.PurgeUnclaimedVault)
	mux.HandleFunc("POST /api/internal/cron/purge-vault", vaultHandler.PurgeUnclaimedVault)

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
