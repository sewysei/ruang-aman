package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"

	"ruangaman/internal/config"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

type Store struct {
	db     *sql.DB
	cfg    *config.Config
	mu     sync.RWMutex
	memory *inMemoryFallback
}

var (
	ErrRegionNotFound                        = errors.New("wilayah tidak ditemukan")
	ErrUniversityAlreadyExists               = errors.New("universitas sudah terdaftar")
	ErrUniversityApplicationNotFound         = errors.New("pengajuan universitas tidak ditemukan")
	ErrUniversityApplicationReviewed         = errors.New("pengajuan universitas sudah ditinjau")
	ErrUniversityApplicationDocumentNotFound = errors.New("dokumen pengajuan universitas tidak ditemukan")
	ErrUniversityApplicantIneligible         = errors.New("pemohon tidak lagi memenuhi syarat")
	ErrUniversityApplicationPending          = errors.New("pemohon masih memiliki pengajuan yang sedang ditinjau")
	ErrUniversityApplicationDuplicate        = errors.New("universitas sudah memiliki pengajuan yang sedang ditinjau")
	ErrUsernameAlreadyExists                 = errors.New("username sudah digunakan")
	ErrUniversityNotFound                    = errors.New("universitas tidak ditemukan")
	ErrUniversityAdminAlreadyAssigned        = errors.New("universitas sudah memiliki admin aktif")
	ErrUniversityAdminNotFound               = errors.New("admin universitas tidak ditemukan")
	ErrUniversityAdminReplacementRequired    = errors.New("admin aktif harus diganti sebelum dinonaktifkan")
	ErrUserNotEligibleForUniversityAdmin     = errors.New("akun tidak dapat ditetapkan sebagai admin universitas")
	ErrReportNotFound                        = errors.New("laporan tidak ditemukan")
	ErrReportUniversityAlreadySet            = errors.New("universitas laporan sudah ditetapkan")
	ErrCampusLocationNotFound                = errors.New("lokasi kejadian tidak ditemukan")
	ErrHelpDirectoryItemNotFound             = errors.New("layanan bantuan tidak ditemukan")
	ErrHelpDirectoryCategoryExists           = errors.New("kategori direktori bantuan sudah ada")
	ErrHelpDirectoryCategoryInUse            = errors.New("kategori direktori bantuan masih dipakai oleh layanan bantuan")
	ErrHelpDirectoryCategoryNotFound         = errors.New("kategori direktori bantuan tidak ditemukan")
	ErrIncidentCategoryExists                = errors.New("kategori pelaporan sudah ada")
	ErrIncidentCategoryInUse                 = errors.New("kategori pelaporan masih dipakai oleh laporan kasus")
	ErrIncidentCategoryNotFound              = errors.New("kategori pelaporan tidak ditemukan")
	ErrArticleCategoryExists                 = errors.New("kategori artikel sudah ada")
	ErrArticleCategoryInUse                  = errors.New("kategori artikel masih dipakai")
)

func isUniqueConstraintError(err error, constraint string) bool {
	var postgresErr *pq.Error
	return errors.As(err, &postgresErr) && postgresErr.Code == "23505" && postgresErr.Constraint == constraint
}

// inMemoryFallback digunakan hanya jika Neon DB gagal terhubung (misalnya saat pengembangan awal)
type inMemoryFallback struct {
	Reports                 map[string]models.Report
	Users                   map[string]models.User
	EmailVerificationTokens map[string]emailVerificationToken
	Provinces               map[string]models.Province
	Cities                  map[string]models.AdministrativeCity
	Universities            map[string]models.University
	Applications            map[string]models.UniversityApplication
	AuditLogs               []models.AuditLog
	Directory               []models.HelpDirectoryItem
	DirectoryCategories     map[string]models.HelpDirectoryCategory
	IncidentCategories      map[string]models.IncidentCategory
	Locations               map[string]models.CampusLocation
	Articles                map[string]models.Article
	Categories              map[string]models.ArticleCategory
	InternalNotes           map[string][]models.InternalNote
	ChatMessages            map[string][]models.ChatMessage
	EvidenceFiles           map[string][]models.EvidenceFile
	OrphanFiles             []models.OrphanFile
}

func NewStore(cfg *config.Config) (*Store, error) {
	s := &Store{
		cfg: cfg,
		memory: &inMemoryFallback{
			Reports:                 make(map[string]models.Report),
			Users:                   make(map[string]models.User),
			EmailVerificationTokens: make(map[string]emailVerificationToken),
			Provinces:               make(map[string]models.Province),
			Cities:                  make(map[string]models.AdministrativeCity),
			Universities:            make(map[string]models.University),
			Applications:            make(map[string]models.UniversityApplication),
			AuditLogs:               make([]models.AuditLog, 0),
			Directory:               make([]models.HelpDirectoryItem, 0),
			DirectoryCategories:     make(map[string]models.HelpDirectoryCategory),
			IncidentCategories:      make(map[string]models.IncidentCategory),
			Locations:               make(map[string]models.CampusLocation),
			Articles:                make(map[string]models.Article),
			Categories:              make(map[string]models.ArticleCategory),
			InternalNotes:           make(map[string][]models.InternalNote),
			ChatMessages:            make(map[string][]models.ChatMessage),
			EvidenceFiles:           make(map[string][]models.EvidenceFile),
			OrphanFiles:             make([]models.OrphanFile, 0),
		},
	}

	if cfg.DatabaseURL == "" {
		log.Println("[PERINGATAN] DATABASE_URL tidak dikonfigurasi. Menggunakan penyimpanan in-memory (data akan hilang saat server restart).")
		if err := s.seedInMemory(); err != nil {
			return nil, err
		}
		return s, nil
	}

	db, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("gagal membuka koneksi database: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(10 * time.Minute)

	pingCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		log.Printf("[ERROR] Gagal menghubungi database Postgres: %v. Beralih ke penyimpanan In-Memory.", err)
		if err := s.seedInMemory(); err != nil {
			return nil, err
		}
		return s, nil
	}

	s.db = db
	log.Println("Berhasil terhubung ke database Postgres.")
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("gagal menjalankan migrasi skema database: %w", err)
	}
	if err := s.seedDatabaseRegions(); err != nil {
		return nil, fmt.Errorf("gagal mengisi data wilayah: %w", err)
	}
	s.seedDatabase()
	s.seedArticles()

	return s, nil
}

func (s *Store) migrate() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id VARCHAR(50) PRIMARY KEY,
			username VARCHAR(50) UNIQUE NOT NULL,
			display_name VARCHAR(100) NOT NULL,
			email VARCHAR(100),
			phone VARCHAR(20),
			password_hash TEXT NOT NULL,
			role VARCHAR(20) NOT NULL,
			unit VARCHAR(100),
			university_id VARCHAR(50),
			is_active BOOLEAN DEFAULT TRUE,
			email_verified BOOLEAN NOT NULL DEFAULT TRUE,
			disguised_notification BOOLEAN DEFAULT FALSE,
			history_lock_pin_set BOOLEAN DEFAULT FALSE,
			created_at_iso VARCHAR(50) NOT NULL
		);`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS university_id VARCHAR(50);`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified BOOLEAN NOT NULL DEFAULT TRUE;`,
		`CREATE TABLE IF NOT EXISTS email_verification_tokens (
			user_id VARCHAR(50) PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			token_hash VARCHAR(64) NOT NULL UNIQUE,
			expires_at TIMESTAMPTZ NOT NULL
		);`,
		`DROP INDEX IF EXISTS idx_users_one_active_university_admin;`,
		`CREATE TABLE IF NOT EXISTS provinces (
			id VARCHAR(2) PRIMARY KEY,
			name VARCHAR(100) NOT NULL UNIQUE
		);`,
		`CREATE TABLE IF NOT EXISTS cities (
			id VARCHAR(4) PRIMARY KEY,
			province_id VARCHAR(2) NOT NULL REFERENCES provinces(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			name VARCHAR(150) NOT NULL,
			city_type VARCHAR(12) NOT NULL CHECK (city_type IN ('kabupaten', 'kota')),
			UNIQUE (id, province_id),
			UNIQUE (province_id, name)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_cities_province_id ON cities (province_id, id);`,
		`CREATE TABLE IF NOT EXISTS universities (
			id VARCHAR(50) PRIMARY KEY,
			name VARCHAR(180) NOT NULL,
			city_id VARCHAR(4),
			province_id VARCHAR(2),
			is_active BOOLEAN NOT NULL DEFAULT TRUE,
			created_at_iso VARCHAR(50) NOT NULL,
			CONSTRAINT universities_location_pair CHECK ((city_id IS NULL) = (province_id IS NULL)),
			CONSTRAINT universities_city_province_fkey FOREIGN KEY (city_id, province_id)
				REFERENCES cities(id, province_id) ON UPDATE CASCADE ON DELETE RESTRICT
		);`,
		`ALTER TABLE universities ADD COLUMN IF NOT EXISTS city_id VARCHAR(4);`,
		`ALTER TABLE universities ADD COLUMN IF NOT EXISTS province_id VARCHAR(2);`,
		`ALTER TABLE universities ADD COLUMN IF NOT EXISTS email_domain VARCHAR(253) NOT NULL DEFAULT '';`,
		`ALTER TABLE universities DROP COLUMN IF EXISTS city;`,
		`ALTER TABLE universities DROP COLUMN IF EXISTS province;`,
		`DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'universities_location_pair') THEN
				ALTER TABLE universities ADD CONSTRAINT universities_location_pair
					CHECK ((city_id IS NULL) = (province_id IS NULL));
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'universities_city_province_fkey') THEN
				ALTER TABLE universities ADD CONSTRAINT universities_city_province_fkey
					FOREIGN KEY (city_id, province_id) REFERENCES cities(id, province_id)
					ON UPDATE CASCADE ON DELETE RESTRICT;
			END IF;
		END $$;`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_universities_name_lower ON universities (LOWER(name));`,
		`CREATE TABLE IF NOT EXISTS university_applications (
			id VARCHAR(50) PRIMARY KEY,
			applicant_user_id VARCHAR(50) NOT NULL REFERENCES users(id),
			university_name VARCHAR(180) NOT NULL,
			city VARCHAR(100),
			province VARCHAR(100),
			contact_name VARCHAR(100) NOT NULL,
			contact_email VARCHAR(100),
			contact_phone VARCHAR(30),
			reason TEXT NOT NULL,
			status VARCHAR(20) NOT NULL,
			review_note TEXT,
			university_id VARCHAR(50),
			city_id VARCHAR(4),
			province_id VARCHAR(2),
			document_file_name VARCHAR(255),
			document_mime_type VARCHAR(100),
			document_sha256 VARCHAR(64),
			authorization_document BYTEA,
			notification_status VARCHAR(20) NOT NULL DEFAULT 'not_sent',
			created_at_iso VARCHAR(50) NOT NULL,
			reviewed_at_iso VARCHAR(50)
		);`,
		`ALTER TABLE university_applications ADD COLUMN IF NOT EXISTS city_id VARCHAR(4);`,
		`ALTER TABLE university_applications ADD COLUMN IF NOT EXISTS province_id VARCHAR(2);`,
		`ALTER TABLE university_applications ADD COLUMN IF NOT EXISTS email_domain VARCHAR(253) NOT NULL DEFAULT '';`,
		`DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'university_applications_location_pair') THEN
				ALTER TABLE university_applications ADD CONSTRAINT university_applications_location_pair
					CHECK ((city_id IS NULL) = (province_id IS NULL));
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'university_applications_city_province_fkey') THEN
				ALTER TABLE university_applications ADD CONSTRAINT university_applications_city_province_fkey
					FOREIGN KEY (city_id, province_id) REFERENCES cities(id, province_id)
					ON UPDATE CASCADE ON DELETE RESTRICT;
			END IF;
		END $$;`,
		`ALTER TABLE university_applications ADD COLUMN IF NOT EXISTS document_file_name VARCHAR(255);`,
		`ALTER TABLE university_applications ADD COLUMN IF NOT EXISTS document_mime_type VARCHAR(100);`,
		`ALTER TABLE university_applications ADD COLUMN IF NOT EXISTS document_sha256 VARCHAR(64);`,
		`ALTER TABLE university_applications ADD COLUMN IF NOT EXISTS authorization_document BYTEA;`,
		`ALTER TABLE university_applications ADD COLUMN IF NOT EXISTS notification_status VARCHAR(20) NOT NULL DEFAULT 'not_sent';`,
		`ALTER TABLE universities ADD COLUMN IF NOT EXISTS latitude DOUBLE PRECISION DEFAULT 0;`,
		`ALTER TABLE universities ADD COLUMN IF NOT EXISTS longitude DOUBLE PRECISION DEFAULT 0;`,
		`ALTER TABLE universities ADD COLUMN IF NOT EXISTS radius DOUBLE PRECISION DEFAULT 0;`,
		`ALTER TABLE university_applications ADD COLUMN IF NOT EXISTS latitude DOUBLE PRECISION DEFAULT 0;`,
		`ALTER TABLE university_applications ADD COLUMN IF NOT EXISTS longitude DOUBLE PRECISION DEFAULT 0;`,
		`ALTER TABLE university_applications ADD COLUMN IF NOT EXISTS radius DOUBLE PRECISION DEFAULT 0;`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_university_applications_pending_user ON university_applications (applicant_user_id) WHERE status = 'pending';`,
		`CREATE TABLE IF NOT EXISTS reports (
			id VARCHAR(50) PRIMARY KEY,
			case_code VARCHAR(20) UNIQUE NOT NULL,
			university_id VARCHAR(50),
			pin_hash TEXT NOT NULL,
			reporter_type VARCHAR(20) NOT NULL,
			witness_relation VARCHAR(50),
			privacy_mode VARCHAR(30) NOT NULL,
			reporter_account_hash TEXT,
			contact_name VARCHAR(100),
			contact_channel VARCHAR(100),
			incident_category VARCHAR(100) NOT NULL,
			incident_time_range VARCHAR(100),
			time_of_day_band VARCHAR(20),
			campus_area VARCHAR(100),
			location_detail TEXT,
			perpetrator_relation VARCHAR(100),
			description TEXT NOT NULL,
			chronology_narrative TEXT,
			support_needs JSONB,
			immediate_threat BOOLEAN,
			power_imbalance BOOLEAN,
			repeat_abuse BOOLEAN,
			vulnerable_victim BOOLEAN,
			risk_score INT,
			priority_level VARCHAR(30),
			status VARCHAR(30) NOT NULL,
			verification_status VARCHAR(50),
			external_consent BOOLEAN,
			consent_scope VARCHAR(100),
			created_at_iso VARCHAR(50) NOT NULL,
			updated_at_iso VARCHAR(50) NOT NULL
		);`,
		`ALTER TABLE reports ADD COLUMN IF NOT EXISTS university_id VARCHAR(50);`,
		`ALTER TABLE reports ADD COLUMN IF NOT EXISTS location_id VARCHAR(50);`,
		`CREATE INDEX IF NOT EXISTS idx_reports_location_id ON reports (location_id);`,
		`CREATE TABLE IF NOT EXISTS campus_locations (
			id VARCHAR(50) PRIMARY KEY,
			university_id VARCHAR(50) NOT NULL REFERENCES universities(id) ON DELETE CASCADE,
			name VARCHAR(200) NOT NULL,
			latitude DOUBLE PRECISION DEFAULT 0,
			longitude DOUBLE PRECISION DEFAULT 0,
			radius DOUBLE PRECISION DEFAULT 0,
			description TEXT DEFAULT '',
			created_at_iso VARCHAR(50) NOT NULL
		);`,
		`ALTER TABLE campus_locations ADD COLUMN IF NOT EXISTS radius DOUBLE PRECISION DEFAULT 0;`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS location_id VARCHAR(50);`,
		`CREATE INDEX IF NOT EXISTS idx_users_location_id ON users (location_id);`,
		`CREATE INDEX IF NOT EXISTS idx_campus_locations_university_id ON campus_locations (university_id);`,
		`CREATE TABLE IF NOT EXISTS evidence_files (
			id VARCHAR(50) PRIMARY KEY,
			case_code VARCHAR(20),
			vault_owner_key TEXT,
			file_name TEXT NOT NULL,
			file_url TEXT NOT NULL,
			cloudinary_public_id TEXT,
			mime_type VARCHAR(50),
			file_size BIGINT,
			sha256_hash VARCHAR(64) NOT NULL,
			uploaded_at_iso VARCHAR(50) NOT NULL,
			is_client_encrypted BOOLEAN DEFAULT FALSE,
			encryption_iv TEXT,
			description TEXT,
			storage_provider VARCHAR(50)
		);`,
		`CREATE TABLE IF NOT EXISTS status_histories (
			id VARCHAR(50) PRIMARY KEY,
			case_code VARCHAR(20) REFERENCES reports(case_code) ON DELETE CASCADE,
			status VARCHAR(30) NOT NULL,
			public_note TEXT,
			updated_by VARCHAR(100),
			updated_at_iso VARCHAR(50) NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS chat_messages (
			id VARCHAR(50) PRIMARY KEY,
			case_code VARCHAR(20) REFERENCES reports(case_code) ON DELETE CASCADE,
			sender_role VARCHAR(20) NOT NULL,
			sender_alias VARCHAR(50),
			message TEXT NOT NULL,
			attachment_url TEXT DEFAULT '',
			attachment_name VARCHAR(255) DEFAULT '',
			attachment_mime_type VARCHAR(100) DEFAULT '',
			attachment_size BIGINT DEFAULT 0,
			attachment_sha256 VARCHAR(128) DEFAULT '',
			storage_provider VARCHAR(50) DEFAULT '',
			disguised_title VARCHAR(100),
			created_at_iso VARCHAR(50) NOT NULL
		);`,
		`ALTER TABLE chat_messages ADD COLUMN IF NOT EXISTS attachment_url TEXT DEFAULT '';`,
		`ALTER TABLE chat_messages ADD COLUMN IF NOT EXISTS attachment_name VARCHAR(255) DEFAULT '';`,
		`ALTER TABLE chat_messages ADD COLUMN IF NOT EXISTS attachment_mime_type VARCHAR(100) DEFAULT '';`,
		`ALTER TABLE chat_messages ADD COLUMN IF NOT EXISTS attachment_size BIGINT DEFAULT 0;`,
		`ALTER TABLE chat_messages ADD COLUMN IF NOT EXISTS attachment_sha256 VARCHAR(128) DEFAULT '';`,
		`ALTER TABLE chat_messages ADD COLUMN IF NOT EXISTS storage_provider VARCHAR(50) DEFAULT '';`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			id VARCHAR(50) PRIMARY KEY,
			actor_id VARCHAR(50),
			actor_name VARCHAR(100),
			actor_role VARCHAR(20),
			action VARCHAR(100),
			target_case_code VARCHAR(20),
			details TEXT,
			prev_hash TEXT,
			integrity_hash TEXT NOT NULL,
			created_at_iso VARCHAR(50) NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS help_directory (
			id VARCHAR(50) PRIMARY KEY,
			university_id VARCHAR(50) REFERENCES universities(id) ON DELETE CASCADE,
			name VARCHAR(100) NOT NULL,
			category VARCHAR(50),
			city_or_unit VARCHAR(100),
			phone VARCHAR(20),
			whatsapp VARCHAR(20),
			service_hour VARCHAR(50),
			description TEXT,
			is_emergency BOOLEAN DEFAULT FALSE
		);`,
		`ALTER TABLE help_directory ADD COLUMN IF NOT EXISTS university_id VARCHAR(50);`,
		`ALTER TABLE help_directory ADD COLUMN IF NOT EXISTS service_days VARCHAR(100);`,
		`ALTER TABLE help_directory ADD COLUMN IF NOT EXISTS service_start_time VARCHAR(10);`,
		`ALTER TABLE help_directory ADD COLUMN IF NOT EXISTS service_end_time VARCHAR(10);`,
		`ALTER TABLE help_directory ADD COLUMN IF NOT EXISTS service_schedule JSONB;`,
		`DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'help_directory_university_id_fkey') THEN
				ALTER TABLE help_directory ADD CONSTRAINT help_directory_university_id_fkey
					FOREIGN KEY (university_id) REFERENCES universities(id) ON DELETE CASCADE;
			END IF;
		END $$;`,
		`CREATE INDEX IF NOT EXISTS idx_help_directory_university_id ON help_directory (university_id);`,
		`CREATE TABLE IF NOT EXISTS internal_notes (
			id VARCHAR(50) PRIMARY KEY,
			case_code VARCHAR(20) REFERENCES reports(case_code) ON DELETE CASCADE,
			author_name VARCHAR(100) NOT NULL,
			note TEXT NOT NULL,
			verification_flag VARCHAR(50),
			created_at_iso VARCHAR(50) NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS articles (
			id VARCHAR(50) PRIMARY KEY,
			category VARCHAR(100) NOT NULL,
			title VARCHAR(180) NOT NULL,
			short_description TEXT NOT NULL,
			content TEXT NOT NULL,
			thumbnail_url TEXT,
			read_time_minutes INT NOT NULL DEFAULT 1,
			created_at_iso VARCHAR(50) NOT NULL,
			updated_at_iso VARCHAR(50) NOT NULL
		);`,
		`ALTER TABLE articles ADD COLUMN IF NOT EXISTS thumbnail_url TEXT;`,
		`UPDATE articles SET thumbnail_url = '' WHERE thumbnail_url IS NULL;`,
		`CREATE TABLE IF NOT EXISTS article_categories (
			name VARCHAR(100) PRIMARY KEY
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_article_categories_name_lower ON article_categories (LOWER(name));`,
		`INSERT INTO article_categories (name)
			SELECT DISTINCT ON (LOWER(category)) category FROM articles WHERE category <> '' ORDER BY LOWER(category), category
			ON CONFLICT DO NOTHING;`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS history_lock_pin_hash TEXT;`,
		`ALTER TABLE chat_messages ADD COLUMN IF NOT EXISTS is_read BOOLEAN DEFAULT FALSE;`,
		`ALTER TABLE chat_messages ADD COLUMN IF NOT EXISTS read_at_iso VARCHAR(50) DEFAULT '';`,
		`CREATE INDEX IF NOT EXISTS idx_reports_university_location ON reports (university_id, location_id);`,
		`CREATE TABLE IF NOT EXISTS orphan_files (
			id VARCHAR(64) PRIMARY KEY,
			storage_provider VARCHAR(50),
			cloudinary_public_id VARCHAR(255) NOT NULL,
			reason VARCHAR(255),
			created_at_iso VARCHAR(50) NOT NULL,
			status VARCHAR(50) NOT NULL DEFAULT 'pending'
		);`,
		`CREATE TABLE IF NOT EXISTS help_directory_categories (
			id VARCHAR(50) PRIMARY KEY,
			university_id VARCHAR(50) DEFAULT '',
			name VARCHAR(100) NOT NULL,
			created_at_iso VARCHAR(50) NOT NULL
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_help_dir_cat_univ_name ON help_directory_categories (COALESCE(university_id, ''), LOWER(name));`,
		`INSERT INTO help_directory_categories (id, university_id, name, created_at_iso) VALUES
			('cat_default_satgas', '', 'Satgas PPKS', NOW()::text),
			('cat_default_konselor', '', 'Konselor & Psikolog', NOW()::text),
			('cat_default_lbh', '', 'Bantuan Hukum (LBH)', NOW()::text),
			('cat_default_hotline', '', 'Hotline Darurat', NOW()::text),
			('cat_default_medis', '', 'Layanan Medis', NOW()::text),
			('cat_default_rumah_aman', '', 'Rumah Aman', NOW()::text)
		ON CONFLICT DO NOTHING;`,
		`CREATE TABLE IF NOT EXISTS incident_categories (
			id VARCHAR(50) PRIMARY KEY,
			name VARCHAR(100) NOT NULL UNIQUE,
			description TEXT DEFAULT '',
			created_at_iso VARCHAR(50) NOT NULL
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_incident_categories_name_lower ON incident_categories (LOWER(name));`,
		`INSERT INTO incident_categories (id, name, description, created_at_iso) VALUES
			('inc_cat_fisik', 'Pelecehan Seksual Fisik', 'Tindakan pelecehan atau kontak fisik seksual tanpa persetujuan.', NOW()::text),
			('inc_cat_kbgo', 'Kekerasan Berbasis Siber (KBGO)', 'Kekerasan berbasis gender atau pelecehan yang difasilitasi teknologi digital/daring.', NOW()::text),
			('inc_cat_verbal', 'Pelecehan Verbal di Kampus', 'Komentar bernuansa seksual, lelucon seksis, catcalling, atau ujaran yang merendahkan.', NOW()::text),
			('inc_cat_intimidasi', 'Pemaksaan / Intimidasi', 'Pemaksaan hubungan, manipulasi kekuasaan, ancaman akademik, atau pemerasan emosional.', NOW()::text)
		ON CONFLICT DO NOTHING;`,
	}

	for _, q := range queries {
		if _, err := s.db.Exec(q); err != nil {
			if isUniqueConstraintError(err, "users_username_key") {
				return ErrUsernameAlreadyExists
			}
			if isUniqueConstraintError(err, "idx_users_one_active_university_admin") {
				return ErrUniversityAdminAlreadyAssigned
			}
			return err
		}
	}
	return nil
}

func (s *Store) seedDatabase() {
	var count int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if count == 0 {
		hash1, _ := security.HashPasswordBcrypt("satgas123")
		hash2, _ := security.HashPasswordBcrypt("admin123")
		now := time.Now().UTC().Format(time.RFC3339)
		universityID := security.GenerateID("uni")
		_, _ = s.db.Exec(`INSERT INTO universities (id, name, city_id, province_id, is_active, created_at_iso)
			VALUES ($1, $2, $3, $4, $5, $6)`, universityID, "Kampus Demo Ruang Aman", "3171", "31", true, now)

		_, _ = s.db.Exec(`INSERT INTO users (id, username, display_name, role, password_hash, university_id, created_at_iso)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, security.GenerateID("usr"), "satgas_pusat", "Satgas PPKS Kampus", models.RoleSatgas, hash1, universityID, now)
		_, _ = s.db.Exec(`INSERT INTO users (id, username, display_name, role, password_hash, created_at_iso)
			VALUES ($1, $2, $3, $4, $5, $6)`, security.GenerateID("usr"), "superadmin", "Rektorat / Super Admin", models.RoleSuperAdmin, hash2, now)

		_, _ = s.db.Exec(`INSERT INTO help_directory (id, university_id, name, category, phone, is_emergency)
			VALUES ($1, $2, $3, $4, $5, $6)`, security.GenerateID("dir"), universityID, "SAPA 129 (Sahabat Perempuan dan Anak)", "Hotline Darurat", "129", true)
		_, _ = s.db.Exec(`INSERT INTO help_directory (id, university_id, name, category, phone, whatsapp, description, is_emergency)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, security.GenerateID("dir"), universityID, "Konseling Satgas PPKS Kampus", "Satgas PPKS", "021-123456", "081234567890", "Layanan pendampingan psikologis gratis", false)
	}
}

func (s *Store) seedInMemory() error {
	if err := s.seedMemoryRegions(); err != nil {
		return fmt.Errorf("gagal memuat data wilayah: %w", err)
	}
	hash1, _ := security.HashPasswordBcrypt("satgas123")
	hash2, _ := security.HashPasswordBcrypt("admin123")
	now := time.Now().UTC().Format(time.RFC3339)
	universityID := security.GenerateID("uni")
	s.memory.Universities[universityID] = models.University{
		ID: universityID, Name: "Kampus Demo Ruang Aman", CityID: "3171", ProvinceID: "31",
		City: s.memory.Cities["3171"].Name, Province: s.memory.Provinces["31"].Name,
		IsActive: true, CreatedAt: now,
	}
	s.memory.Users["satgas_pusat"] = models.User{
		ID:            security.GenerateID("usr"),
		Username:      "satgas_pusat",
		DisplayName:   "Satgas PPKS Kampus",
		Role:          models.RoleSatgas,
		UniversityID:  universityID,
		PasswordHash:  hash1,
		IsActive:      true,
		EmailVerified: true,
		CreatedAt:     now,
	}
	s.memory.Users["superadmin"] = models.User{
		ID:            security.GenerateID("usr"),
		Username:      "superadmin",
		DisplayName:   "Rektorat / Super Admin",
		Role:          models.RoleSuperAdmin,
		PasswordHash:  hash2,
		IsActive:      true,
		EmailVerified: true,
		CreatedAt:     now,
	}
	s.memory.Directory = append(s.memory.Directory, models.HelpDirectoryItem{
		ID:           security.GenerateID("dir"),
		UniversityID: universityID,
		Name:         "SAPA 129",
		Category:     "Hotline Darurat",
		Phone:        "129",
		IsEmergency:  true,
	})
	defaultCategories := []string{"Satgas PPKS", "Konselor & Psikolog", "Bantuan Hukum (LBH)", "Hotline Darurat", "Layanan Medis", "Rumah Aman"}
	for _, catName := range defaultCategories {
		catID := security.GenerateID("cat")
		s.memory.DirectoryCategories[catID] = models.HelpDirectoryCategory{
			ID:           catID,
			UniversityID: "",
			Name:         catName,
			CreatedAtISO: now,
		}
	}
	defaultIncidentCategories := []struct {
		Name string
		Desc string
	}{
		{"Pelecehan Seksual Fisik", "Tindakan pelecehan atau kontak fisik seksual tanpa persetujuan."},
		{"Kekerasan Berbasis Siber (KBGO)", "Kekerasan berbasis gender atau pelecehan yang difasilitasi teknologi digital/daring."},
		{"Pelecehan Verbal di Kampus", "Komentar bernuansa seksual, lelucon seksis, catcalling, atau ujaran yang merendahkan."},
		{"Pemaksaan / Intimidasi", "Pemaksaan hubungan, manipulasi kekuasaan, ancaman akademik, atau pemerasan emosional."},
	}
	for _, inc := range defaultIncidentCategories {
		incID := security.GenerateID("inc")
		s.memory.IncidentCategories[incID] = models.IncidentCategory{
			ID:           incID,
			Name:         inc.Name,
			Description:  inc.Desc,
			CreatedAtISO: now,
		}
	}
	s.seedArticles()
	return nil
}

func (s *Store) seedArticles() {
	articles := []models.Article{
		{ID: security.GenerateID("art"), Category: "Hak dan Perlindungan", Title: "Kamu berhak didengar tanpa dihukimi", ShortDescription: "Memahami hak dasar ketika mencari bantuan atau menyampaikan laporan.", Content: "Setiap korban dan saksi berhak didengar, dihormati, dan memperoleh perlindungan yang aman. Kamu boleh memutuskan langkah apa yang paling nyaman bagi diri sendiri. Jika belum siap membuat laporan formal, kamu tetap dapat menyimpan bukti secara mandiri atau menghubungi pendamping.", ReadTimeMinutes: 6},
		{ID: security.GenerateID("art"), Category: "Keamanan Digital", Title: "Menjaga bukti digital dengan lebih teratur", ShortDescription: "Langkah praktis menyimpan tangkapan layar dan dokumen penting.", Content: "Simpan bukti dalam bentuk salinan asli, catat waktu dan sumbernya, serta hindari mengubah isi berkas jika memungkinkan. Gunakan penyimpanan yang aman dan jangan membagikannya kepada pihak yang tidak diperlukan. Brankas bukti di Ruang Aman dapat digunakan sebelum membuat laporan formal.", ReadTimeMinutes: 8},
		{ID: security.GenerateID("art"), Category: "Cara Mendukung Korban", Title: "Menjadi teman yang hadir dan mendukung", ShortDescription: "Kalimat yang membantu, hal yang sebaiknya dihindari, dan cara menghangatkan pilihan.", Content: "Dengarkan tanpa memotong, yakinkan bahwa keputusan pelaku bukan salah korban, dan tanyakan bentuk bantuan yang diinginkan. Hindari menjamin kerahasiaan mutlak atau memaksa korban untuk melapor. Jika aman, bantu korban menghubungi Satgas atau layanan pendamping.", ReadTimeMinutes: 5},
		{ID: security.GenerateID("art"), Category: "Mengenal Kekerasan Seksual", Title: "Apa yang dimaksud dengan kekerasan seksual?", ShortDescription: "Memahami ragam perilaku dan pentingnya persetujuan yang bebas.", Content: "Kekerasan seksual mencakup berbagai tindakan seksual tanpa persetujuan, termasuk komentar, sentuhan, pemaksaan, eksploitasi, dan ancaman. Persetujuan harus diberikan secara sukarela, jelas, spesifik, dan dapat ditarik kapan saja. Diam atau tidak melawan tidak berarti menyetujui.", ReadTimeMinutes: 7},
		{ID: security.GenerateID("art"), Category: "Proses Pelaporan", Title: "Alur pelaporan yang aman dan bertahap", ShortDescription: "Gambaran umum proses mulai dari menerima bantuan hingga tindak lanjut.", Content: "Proses pelaporan dapat dimulai secara anonim atau teridentifikasi sesuai pilihanmu. Setelah laporan diterima, Satgas melakukan verifikasi dan peninjauan secara empatik. Kamu dapat melihat status melalui kode kasus dan PIN tanpa membuka identitasmu kepada publik.", ReadTimeMinutes: 6},
		{ID: security.GenerateID("art"), Category: "Hak dan Perlindungan", Title: "Hakmu mendapatkan pendampingan", ShortDescription: "Informasi tentang pendampingan psikologis dan perlindungan selama proses.", Content: "Korban berhak meminta pendamping, informasi mengenai proses penanganan, serta perlindungan dari intimidasi atau pembalasan. Jika proses terasa terlalu berat, kamu dapat meminta jeda atau bantuan tambahan tanpa kehilangan hak atas perlindungan.", ReadTimeMinutes: 5},
		{ID: security.GenerateID("art"), Category: "Keamanan Digital", Title: "Mengenali risiko akun dan tautan mencurigakan", ShortDescription: "Tips menjaga akun agar tidak memberikan informasi pribadi kepada pihak tidak dikenal.", Content: "Periksa alamat tautan, aktifkan autentikasi dua langkah, dan gunakan kata sandi yang unik. Jangan membagikan kode verifikasi atau PIN kasus kepada orang lain. Keluar dari akun pada perangkat bersama dan laporkan aktivitas mencurigakan.", ReadTimeMinutes: 4},
		{ID: security.GenerateID("art"), Category: "Cara Mendukung Korban", Title: "Berkomunikasi tanpa mengulang trauma", ShortDescription: "Cara menanyakan pengalaman dengan bahasa yang aman dan tidak memaksa.", Content: "Gunakan pertanyaan terbuka dan beri pilihan untuk tidak menjawab. Jangan meminta korban mengulang detail secara berlebihan. Katakan bahwa kamu percaya pada pengalaman mereka dan bahwa mereka tidak sendirian dalam mencari dukungan.", ReadTimeMinutes: 5},
		{ID: security.GenerateID("art"), Category: "Proses Pelaporan", Title: "Menyiapkan informasi sebelum berkonsultasi", ShortDescription: "Catatan ringan yang dapat membantu proses konsultasi berlangsung lebih terarah.", Content: "Kamu dapat menyiapkan kronologi singkat, waktu kejadian, lokasi umum, dan kebutuhan pendampingan. Informasi ini bersifat pilihan; jangan memaksakan diri mengingat detail jika belum siap. Tim pendamping dapat membantu menentukan langkah berikutnya.", ReadTimeMinutes: 7},
		{ID: security.GenerateID("art"), Category: "Mengenal Kekerasan Seksual", Title: "Perbedaan persetujuan dan kerelaan", ShortDescription: "Mengapa persetujuan harus aktif, sukarela, dan dapat dicabut.", Content: "Kerelaan tidak selalu berarti persetujuan. Seseorang dapat diam, takut, tertekan, atau tidak mampu mengambil keputusan. Persetujuan hanya sah jika diberikan dengan bebas dan jelas, serta dapat dicabut pada setiap tahap tanpa konsekuensi.", ReadTimeMinutes: 6},
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.memory.Articles) == 0 {
			for i := range articles {
				articles[i].CreatedAtISO = now
				articles[i].UpdatedAtISO = now
				s.memory.Articles[articles[i].ID] = articles[i]
				s.memory.Categories[strings.ToLower(articles[i].Category)] = models.ArticleCategory{Name: articles[i].Category}
			}
		}
		return
	}
	var count int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM articles").Scan(&count)
	if count > 0 {
		return
	}
	for i := range articles {
		articles[i].CreatedAtISO = now
		articles[i].UpdatedAtISO = now
		_, _ = s.db.Exec(`INSERT INTO article_categories (name) VALUES ($1) ON CONFLICT DO NOTHING`, articles[i].Category)
		_, _ = s.db.Exec(`INSERT INTO articles (id, category, title, short_description, content, thumbnail_url, read_time_minutes, created_at_iso, updated_at_iso)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			articles[i].ID, articles[i].Category, articles[i].Title, articles[i].ShortDescription,
			articles[i].Content, articles[i].Thumbnail, articles[i].ReadTimeMinutes, articles[i].CreatedAtISO, articles[i].UpdatedAtISO)
	}
}

func (s *Store) ListArticleCategories() ([]models.ArticleCategory, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		categories := make([]models.ArticleCategory, 0, len(s.memory.Categories))
		for _, category := range s.memory.Categories {
			categories = append(categories, category)
		}
		sort.Slice(categories, func(i, j int) bool { return strings.ToLower(categories[i].Name) < strings.ToLower(categories[j].Name) })
		return categories, nil
	}
	rows, err := s.db.Query(`SELECT name FROM article_categories ORDER BY LOWER(name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	categories := make([]models.ArticleCategory, 0)
	for rows.Next() {
		var category models.ArticleCategory
		if err := rows.Scan(&category.Name); err != nil {
			return nil, err
		}
		categories = append(categories, category)
	}
	return categories, rows.Err()
}

func (s *Store) GetArticleCategory(name string) (*models.ArticleCategory, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		category, ok := s.memory.Categories[strings.ToLower(name)]
		if !ok {
			return nil, sql.ErrNoRows
		}
		return &category, nil
	}
	category := &models.ArticleCategory{}
	if err := s.db.QueryRow(`SELECT name FROM article_categories WHERE LOWER(name) = LOWER($1)`, name).Scan(&category.Name); err != nil {
		return nil, err
	}
	return category, nil
}

func (s *Store) CreateArticleCategory(name string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		key := strings.ToLower(name)
		if _, exists := s.memory.Categories[key]; exists {
			return ErrArticleCategoryExists
		}
		s.memory.Categories[key] = models.ArticleCategory{Name: name}
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO article_categories (name) VALUES ($1)`, name)
	if isUniqueConstraintError(err, "article_categories_pkey") || isUniqueConstraintError(err, "idx_article_categories_name_lower") {
		return ErrArticleCategoryExists
	}
	return err
}

func (s *Store) RenameArticleCategory(oldName, newName string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		oldKey, newKey := strings.ToLower(oldName), strings.ToLower(newName)
		if _, exists := s.memory.Categories[oldKey]; !exists {
			return sql.ErrNoRows
		}
		if _, exists := s.memory.Categories[newKey]; exists && oldKey != newKey {
			return ErrArticleCategoryExists
		}
		delete(s.memory.Categories, oldKey)
		s.memory.Categories[newKey] = models.ArticleCategory{Name: newName}
		for id, article := range s.memory.Articles {
			if strings.EqualFold(article.Category, oldName) {
				article.Category = newName
				s.memory.Articles[id] = article
			}
		}
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE article_categories SET name=$1 WHERE LOWER(name)=LOWER($2)`, newName, oldName)
	if isUniqueConstraintError(err, "article_categories_pkey") || isUniqueConstraintError(err, "idx_article_categories_name_lower") {
		return ErrArticleCategoryExists
	}
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.Exec(`UPDATE articles SET category=$1 WHERE LOWER(category)=LOWER($2)`, newName, oldName); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteArticleCategory(name string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		key := strings.ToLower(name)
		if _, exists := s.memory.Categories[key]; !exists {
			return sql.ErrNoRows
		}
		for _, article := range s.memory.Articles {
			if strings.EqualFold(article.Category, name) {
				return ErrArticleCategoryInUse
			}
		}
		delete(s.memory.Categories, key)
		return nil
	}
	result, err := s.db.Exec(`DELETE FROM article_categories WHERE LOWER(name)=LOWER($1)
		AND NOT EXISTS (SELECT 1 FROM articles WHERE LOWER(category)=LOWER($1))`, name)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	if _, err := s.GetArticleCategory(name); err != nil {
		return err
	}
	return ErrArticleCategoryInUse
}

func (s *Store) GetArticles(category string) ([]models.Article, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		res := make([]models.Article, 0)
		for _, article := range s.memory.Articles {
			if category != "" && !strings.EqualFold(article.Category, category) {
				continue
			}
			res = append(res, article)
		}
		sort.Slice(res, func(i, j int) bool { return res[i].CreatedAtISO > res[j].CreatedAtISO })
		return res, nil
	}
	query := `SELECT id, category, title, short_description, content, COALESCE(thumbnail_url, ''), COALESCE(read_time_minutes, 1), COALESCE(created_at_iso, ''), COALESCE(updated_at_iso, '') FROM articles`
	var args []interface{}
	if strings.TrimSpace(category) != "" {
		query += ` WHERE LOWER(category) = LOWER($1)`
		args = append(args, strings.TrimSpace(category))
	}
	query += ` ORDER BY created_at_iso DESC`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := make([]models.Article, 0)
	for rows.Next() {
		var article models.Article
		var thumbnail sql.NullString
		if err := rows.Scan(&article.ID, &article.Category, &article.Title, &article.ShortDescription,
			&article.Content, &thumbnail, &article.ReadTimeMinutes, &article.CreatedAtISO, &article.UpdatedAtISO); err != nil {
			return nil, err
		}
		article.Thumbnail = thumbnail.String
		res = append(res, article)
	}
	return res, rows.Err()
}

func (s *Store) GetArticle(id string) (*models.Article, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		article, ok := s.memory.Articles[id]
		if !ok {
			return nil, sql.ErrNoRows
		}
		return &article, nil
	}
	var article models.Article
	var thumbnail sql.NullString
	err := s.db.QueryRow(`SELECT id, category, title, short_description, content, COALESCE(thumbnail_url, ''), COALESCE(read_time_minutes, 1), COALESCE(created_at_iso, ''), COALESCE(updated_at_iso, '')
		FROM articles WHERE id = $1`, id).
		Scan(&article.ID, &article.Category, &article.Title, &article.ShortDescription,
			&article.Content, &thumbnail, &article.ReadTimeMinutes, &article.CreatedAtISO, &article.UpdatedAtISO)
	if err != nil {
		return nil, err
	}
	article.Thumbnail = thumbnail.String
	return &article, nil
}

func (s *Store) CreateArticle(article *models.Article) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if article.ID == "" {
		article.ID = security.GenerateID("art")
	}
	article.CreatedAtISO = now
	article.UpdatedAtISO = now
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.memory.Articles[article.ID] = *article
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO articles (id, category, title, short_description, content, thumbnail_url, read_time_minutes, created_at_iso, updated_at_iso)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		article.ID, article.Category, article.Title, article.ShortDescription,
		article.Content, article.Thumbnail, article.ReadTimeMinutes, article.CreatedAtISO, article.UpdatedAtISO)
	return err
}

func (s *Store) UpdateArticle(article *models.Article) error {
	article.UpdatedAtISO = time.Now().UTC().Format(time.RFC3339)
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		existing, ok := s.memory.Articles[article.ID]
		if !ok {
			return sql.ErrNoRows
		}
		article.CreatedAtISO = existing.CreatedAtISO
		s.memory.Articles[article.ID] = *article
		return nil
	}
	result, err := s.db.Exec(`UPDATE articles SET category=$1, title=$2, short_description=$3, content=$4,
		thumbnail_url=$5, read_time_minutes=$6, updated_at_iso=$7 WHERE id=$8`,
		article.Category, article.Title, article.ShortDescription, article.Content,
		article.Thumbnail, article.ReadTimeMinutes, article.UpdatedAtISO, article.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) DeleteArticle(id string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, ok := s.memory.Articles[id]; !ok {
			return sql.ErrNoRows
		}
		delete(s.memory.Articles, id)
		return nil
	}
	result, err := s.db.Exec(`DELETE FROM articles WHERE id=$1`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// GetUserByUsername mendapatkan data pengguna
func (s *Store) GetUserByUsername(username string) (*models.User, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		u, ok := s.memory.Users[username]
		if !ok {
			return nil, sql.ErrNoRows
		}
		return &u, nil
	}

	u := &models.User{}
	var email, phone, unit, locationID, universityID sql.NullString
	err := s.db.QueryRow(`SELECT id, username, display_name, email, phone, password_hash, role, unit, location_id, university_id, is_active, email_verified, disguised_notification, history_lock_pin_set, COALESCE(history_lock_pin_hash, ''), created_at_iso FROM users WHERE username = $1`, username).
		Scan(&u.ID, &u.Username, &u.DisplayName, &email, &phone, &u.PasswordHash, &u.Role, &unit, &locationID, &universityID, &u.IsActive, &u.EmailVerified, &u.DisguisedNotification, &u.HistoryLockPINSet, &u.HistoryLockPINHash, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	u.Email = email.String
	u.Phone = phone.String
	u.Unit = unit.String
	u.LocationID = locationID.String
	u.UniversityID = universityID.String
	return u, nil
}

func (s *Store) GetUserByID(userID string) (*models.User, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for _, user := range s.memory.Users {
			if user.ID == userID {
				return &user, nil
			}
		}
		return nil, sql.ErrNoRows
	}

	u := &models.User{}
	var email, phone, unit, locationID, universityID sql.NullString
	err := s.db.QueryRow(`SELECT id, username, display_name, email, phone, password_hash, role, unit, location_id, university_id, is_active, email_verified, disguised_notification, history_lock_pin_set, COALESCE(history_lock_pin_hash, ''), created_at_iso FROM users WHERE id = $1`, userID).
		Scan(&u.ID, &u.Username, &u.DisplayName, &email, &phone, &u.PasswordHash, &u.Role, &unit, &locationID, &universityID, &u.IsActive, &u.EmailVerified, &u.DisguisedNotification, &u.HistoryLockPINSet, &u.HistoryLockPINHash, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	u.Email = email.String
	u.Phone = phone.String
	u.Unit = unit.String
	u.LocationID = locationID.String
	u.UniversityID = universityID.String
	return u, nil
}

func (s *Store) ListUniversities(activeOnly bool) ([]models.University, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		var result []models.University
		for _, university := range s.memory.Universities {
			if activeOnly && !university.IsActive {
				continue
			}
			result = append(result, university)
		}
		sort.Slice(result, func(i, j int) bool {
			return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
		})
		return result, nil
	}

	query := `SELECT u.id, u.name, u.city_id, u.province_id, c.name, p.name, u.is_active, u.created_at_iso,
		COALESCE(u.latitude, 0), COALESCE(u.longitude, 0), COALESCE(u.radius, 0), u.email_domain
		FROM universities u
		LEFT JOIN cities c ON c.id = u.city_id AND c.province_id = u.province_id
		LEFT JOIN provinces p ON p.id = u.province_id`
	if activeOnly {
		query += ` WHERE u.is_active = TRUE`
	}
	query += ` ORDER BY LOWER(u.name)`
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []models.University
	for rows.Next() {
		var university models.University
		var cityID, provinceID, city, province sql.NullString
		if err := rows.Scan(&university.ID, &university.Name, &cityID, &provinceID, &city, &province,
			&university.IsActive, &university.CreatedAt,
			&university.Latitude, &university.Longitude, &university.Radius, &university.EmailDomain); err != nil {
			return nil, err
		}
		university.CityID = cityID.String
		university.ProvinceID = provinceID.String
		university.City = city.String
		university.Province = province.String
		result = append(result, university)
	}
	return result, rows.Err()
}

func (s *Store) GetUniversityByID(id string, activeOnly bool) (*models.University, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		university, ok := s.memory.Universities[id]
		if !ok || (activeOnly && !university.IsActive) {
			return nil, sql.ErrNoRows
		}
		return &university, nil
	}

	university := &models.University{}
	var cityID, provinceID, city, province sql.NullString
	query := `SELECT u.id, u.name, u.city_id, u.province_id, c.name, p.name, u.is_active, u.created_at_iso,
		COALESCE(u.latitude, 0), COALESCE(u.longitude, 0), COALESCE(u.radius, 0), u.email_domain
		FROM universities u
		LEFT JOIN cities c ON c.id = u.city_id AND c.province_id = u.province_id
		LEFT JOIN provinces p ON p.id = u.province_id
		WHERE u.id = $1`
	if activeOnly {
		query += ` AND u.is_active = TRUE`
	}
	err := s.db.QueryRow(query, id).Scan(
		&university.ID, &university.Name, &cityID, &provinceID, &city, &province,
		&university.IsActive, &university.CreatedAt,
		&university.Latitude, &university.Longitude, &university.Radius, &university.EmailDomain,
	)
	if err != nil {
		return nil, err
	}
	university.CityID = cityID.String
	university.ProvinceID = provinceID.String
	university.City = city.String
	university.Province = province.String
	return university, nil
}

func (s *Store) CreateUniversity(university *models.University) error {
	if university.ID == "" {
		university.ID = security.GenerateID("uni")
	}
	university.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	university.IsActive = true
	if (university.CityID == "") != (university.ProvinceID == "") {
		return fmt.Errorf("city_id and province_id must be provided together")
	}
	if university.CityID != "" {
		city, err := s.GetCityByID(university.CityID)
		if err != nil || city.ProvinceID != university.ProvinceID {
			return ErrRegionNotFound
		}
		province, err := s.GetProvinceByID(university.ProvinceID)
		if err != nil {
			return ErrRegionNotFound
		}
		university.City = city.Name
		university.Province = province.Name
	}
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, existing := range s.memory.Universities {
			if strings.EqualFold(strings.TrimSpace(existing.Name), strings.TrimSpace(university.Name)) {
				return ErrUniversityAlreadyExists
			}
		}
		s.memory.Universities[university.ID] = *university
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO universities (id, name, city_id, province_id, is_active, created_at_iso, latitude, longitude, radius, email_domain)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		university.ID, university.Name, nullableString(university.CityID), nullableString(university.ProvinceID),
		university.IsActive, university.CreatedAt, university.Latitude, university.Longitude, university.Radius, university.EmailDomain)
	if isUniqueConstraintError(err, "idx_universities_name_lower") {
		return ErrUniversityAlreadyExists
	}
	return err
}

func (s *Store) CreateUniversityWithAdmin(university *models.University, adminUserID string) error {
	if strings.TrimSpace(adminUserID) == "" {
		return ErrUserNotEligibleForUniversityAdmin
	}
	if university.ID == "" {
		university.ID = security.GenerateID("uni")
	}
	university.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	university.IsActive = true
	if (university.CityID == "") != (university.ProvinceID == "") {
		return fmt.Errorf("city_id and province_id must be provided together")
	}
	if university.CityID != "" {
		city, err := s.GetCityByID(university.CityID)
		if err != nil || city.ProvinceID != university.ProvinceID {
			return ErrRegionNotFound
		}
		province, err := s.GetProvinceByID(university.ProvinceID)
		if err != nil {
			return ErrRegionNotFound
		}
		university.City = city.Name
		university.Province = province.Name
	}
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, existing := range s.memory.Universities {
			if strings.EqualFold(strings.TrimSpace(existing.Name), strings.TrimSpace(university.Name)) {
				return ErrUniversityAlreadyExists
			}
		}
		var adminUsername string
		var admin models.User
		for username, user := range s.memory.Users {
			if user.ID == adminUserID {
				adminUsername, admin = username, user
				break
			}
		}
		if adminUsername == "" || admin.Role != models.RoleAdmin ||
			(admin.UniversityID != "" && admin.UniversityID != university.ID) {
			return ErrUserNotEligibleForUniversityAdmin
		}
		s.memory.Universities[university.ID] = *university
		admin.UniversityID = university.ID
		admin.IsActive = true
		s.memory.Users[adminUsername] = admin
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var adminRole string
	var currentUniversityID sql.NullString
	err = tx.QueryRow(`SELECT role, university_id FROM users WHERE id = $1 FOR UPDATE`, adminUserID).
		Scan(&adminRole, &currentUniversityID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (adminRole != models.RoleAdmin ||
		(currentUniversityID.Valid && currentUniversityID.String != "" && currentUniversityID.String != university.ID))) {
		return ErrUserNotEligibleForUniversityAdmin
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO universities (id, name, city_id, province_id, is_active, created_at_iso, latitude, longitude, radius, email_domain)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		university.ID, university.Name, nullableString(university.CityID), nullableString(university.ProvinceID),
		university.IsActive, university.CreatedAt, university.Latitude, university.Longitude, university.Radius, university.EmailDomain)
	if isUniqueConstraintError(err, "idx_universities_name_lower") {
		return ErrUniversityAlreadyExists
	}
	if err != nil {
		return err
	}
	result, err := tx.Exec(`UPDATE users SET university_id = $1, is_active = TRUE
		WHERE id = $2 AND role = $3 AND (university_id IS NULL OR university_id = '')`,
		university.ID, adminUserID, models.RoleAdmin)
	if err != nil {
		if isUniqueConstraintError(err, "idx_users_one_active_university_admin") {
			return ErrUniversityAdminAlreadyAssigned
		}
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrUserNotEligibleForUniversityAdmin
	}
	return tx.Commit()
}

func (s *Store) AssignUniversityAdmin(userID, universityID string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		university, exists := s.memory.Universities[universityID]
		if !exists || !university.IsActive {
			return ErrUniversityNotFound
		}
		adminUsername := ""
		var admin models.User
		for username, user := range s.memory.Users {
			if user.ID == userID {
				adminUsername, admin = username, user
				break
			}
		}
		if adminUsername == "" || admin.Role != models.RoleAdmin ||
			(admin.UniversityID != "" && admin.UniversityID != universityID) {
			return ErrUserNotEligibleForUniversityAdmin
		}

		if admin.UniversityID == universityID && admin.IsActive {
			return nil
		}

		activeAdminCount := 0
		for _, user := range s.memory.Users {
			if user.Role == models.RoleAdmin && user.UniversityID == universityID && user.IsActive && user.ID != userID {
				activeAdminCount++
			}
		}
		if activeAdminCount >= 2 {
			return ErrUniversityAdminAlreadyAssigned
		}

		admin.UniversityID = universityID
		admin.IsActive = true
		s.memory.Users[adminUsername] = admin
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var active bool
	if err := tx.QueryRow(`SELECT is_active FROM universities WHERE id = $1 FOR UPDATE`, universityID).Scan(&active); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUniversityNotFound
		}
		return err
	}
	if !active {
		return ErrUniversityNotFound
	}
	var role string
	var currentUniversityID sql.NullString
	var currentIsActive bool
	err = tx.QueryRow(`SELECT role, university_id, is_active FROM users WHERE id = $1 FOR UPDATE`, userID).
		Scan(&role, &currentUniversityID, &currentIsActive)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (role != models.RoleAdmin ||
		(currentUniversityID.Valid && currentUniversityID.String != "" && currentUniversityID.String != universityID))) {
		return ErrUserNotEligibleForUniversityAdmin
	}
	if err != nil {
		return err
	}

	if currentUniversityID.Valid && currentUniversityID.String == universityID && currentIsActive {
		return nil
	}

	var activeAdminCount int
	err = tx.QueryRow(`SELECT COUNT(*) FROM users WHERE role = $1 AND university_id = $2 AND is_active = TRUE AND id <> $3`,
		models.RoleAdmin, universityID, userID).Scan(&activeAdminCount)
	if err != nil {
		return err
	}
	if activeAdminCount >= 2 {
		return ErrUniversityAdminAlreadyAssigned
	}

	result, err := tx.Exec(`UPDATE users SET university_id = $1, is_active = TRUE
		WHERE id = $2 AND role = $3`,
		universityID, userID, models.RoleAdmin)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrUserNotEligibleForUniversityAdmin
	}
	return tx.Commit()
}

func (s *Store) SetUserUniversity(userID, universityID string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for username, user := range s.memory.Users {
			if user.ID == userID {
				user.UniversityID = universityID
				s.memory.Users[username] = user
				return nil
			}
		}
		return sql.ErrNoRows
	}
	result, err := s.db.Exec(`UPDATE users SET university_id = $1 WHERE id = $2`, universityID, userID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) SetReportUniversityIfUnset(caseCode, universityID string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		report, ok := s.memory.Reports[caseCode]
		if !ok {
			return ErrReportNotFound
		}
		if report.UniversityID != "" {
			return ErrReportUniversityAlreadySet
		}
		report.UniversityID = universityID
		s.memory.Reports[caseCode] = report
		return nil
	}
	result, err := s.db.Exec(`UPDATE reports SET university_id = $1 WHERE case_code = $2 AND (university_id IS NULL OR university_id = '')`,
		universityID, caseCode)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	var exists bool
	if err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM reports WHERE case_code = $1)`, caseCode).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrReportNotFound
	}
	return ErrReportUniversityAlreadySet
}

func (s *Store) CreateUniversityApplication(application *models.UniversityApplication, applicant *models.User) error {
	application.Status = "pending"
	application.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	application.NotificationStatus = "not_sent"
	application.ApplicantUserID = applicant.ID
	applicant.CreatedAt = application.CreatedAt
	if applicant.ID == "" {
		applicant.ID = security.GenerateID("usr")
	}
	applicant.Role = models.RoleAdmin
	applicant.IsActive = false
	applicant.EmailVerified = true
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, exists := s.memory.Users[applicant.Username]; exists {
			return ErrUsernameAlreadyExists
		}
		for _, existing := range s.memory.Universities {
			if strings.EqualFold(strings.TrimSpace(existing.Name), strings.TrimSpace(application.UniversityName)) {
				return ErrUniversityAlreadyExists
			}
		}
		for _, existing := range s.memory.Applications {
			if existing.Status == "pending" && strings.EqualFold(strings.TrimSpace(existing.UniversityName), strings.TrimSpace(application.UniversityName)) {
				return ErrUniversityApplicationDuplicate
			}
		}
		for _, existing := range s.memory.Applications {
			if existing.ApplicantUserID == application.ApplicantUserID && existing.Status == "pending" {
				return ErrUniversityApplicationPending
			}
		}
		s.memory.Users[applicant.Username] = *applicant
		s.memory.Applications[application.ID] = *application
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var advisoryLock interface{}
	if err := tx.QueryRow(`SELECT pg_advisory_xact_lock(hashtext(LOWER($1))::bigint)`,
		strings.TrimSpace(application.UniversityName)).Scan(&advisoryLock); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM universities WHERE LOWER(name) = LOWER($1))`, application.UniversityName).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrUniversityAlreadyExists
	}
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM university_applications
		WHERE status = 'pending' AND LOWER(university_name) = LOWER($1))`, application.UniversityName).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrUniversityApplicationDuplicate
	}

	_, err = tx.Exec(`INSERT INTO users (
		id, username, display_name, email, phone, password_hash, role, unit, location_id, university_id, is_active, disguised_notification, history_lock_pin_set, created_at_iso
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		applicant.ID, applicant.Username, applicant.DisplayName, applicant.Email, applicant.Phone, applicant.PasswordHash,
		applicant.Role, applicant.Unit, applicant.LocationID, applicant.UniversityID, applicant.IsActive, applicant.DisguisedNotification,
		applicant.HistoryLockPINSet, applicant.CreatedAt)
	if isUniqueConstraintError(err, "users_username_key") {
		return ErrUsernameAlreadyExists
	}
	if err != nil {
		return err
	}

	_, err = tx.Exec(`INSERT INTO university_applications (
		id, applicant_user_id, university_name, city, province, city_id, province_id, contact_name, contact_email, contact_phone,
		reason, status, review_note, university_id, document_file_name, document_mime_type, document_sha256,
		authorization_document, notification_status, created_at_iso, reviewed_at_iso, latitude, longitude, radius, email_domain
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25)`,
		application.ID, application.ApplicantUserID, application.UniversityName, application.City, application.Province,
		nullableString(application.CityID), nullableString(application.ProvinceID),
		application.ContactName, application.ContactEmail, application.ContactPhone, application.Reason, application.Status,
		application.ReviewNote, application.UniversityID, application.DocumentFileName, application.DocumentMimeType,
		application.DocumentSHA256, application.AuthorizationDocument, application.NotificationStatus, application.CreatedAt, application.ReviewedAt,
		application.Latitude, application.Longitude, application.Radius, application.EmailDomain)
	if isUniqueConstraintError(err, "idx_university_applications_pending_user") {
		return ErrUniversityApplicationPending
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetUniversityApplications() ([]models.UniversityApplication, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		result := make([]models.UniversityApplication, 0, len(s.memory.Applications))
		for _, application := range s.memory.Applications {
			result = append(result, application)
		}
		sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt > result[j].CreatedAt })
		return result, nil
	}
	rows, err := s.db.Query(`SELECT id, applicant_user_id, university_name, city, province, city_id, province_id,
		contact_name, contact_email, contact_phone,
		reason, status, review_note, university_id, document_file_name, document_mime_type, document_sha256,
		notification_status, created_at_iso, reviewed_at_iso,
		COALESCE(latitude, 0), COALESCE(longitude, 0), COALESCE(radius, 0), email_domain
		FROM university_applications ORDER BY created_at_iso DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []models.UniversityApplication
	for rows.Next() {
		var application models.UniversityApplication
		var city, province, cityID, provinceID, email, phone, note, universityID, fileName, mimeType, documentHash, reviewedAt sql.NullString
		if err := rows.Scan(&application.ID, &application.ApplicantUserID, &application.UniversityName, &city, &province,
			&cityID, &provinceID,
			&application.ContactName, &email, &phone, &application.Reason, &application.Status, &note, &universityID,
			&fileName, &mimeType, &documentHash, &application.NotificationStatus, &application.CreatedAt, &reviewedAt,
			&application.Latitude, &application.Longitude, &application.Radius, &application.EmailDomain); err != nil {
			return nil, err
		}
		application.City = city.String
		application.Province = province.String
		application.CityID = cityID.String
		application.ProvinceID = provinceID.String
		application.ContactEmail = email.String
		application.ContactPhone = phone.String
		application.ReviewNote = note.String
		application.UniversityID = universityID.String
		application.DocumentFileName = fileName.String
		application.DocumentMimeType = mimeType.String
		application.DocumentSHA256 = documentHash.String
		application.ReviewedAt = reviewedAt.String
		result = append(result, application)
	}
	return result, rows.Err()
}

func (s *Store) GetUniversityApplication(id string) (*models.UniversityApplication, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		application, ok := s.memory.Applications[id]
		if !ok {
			return nil, ErrUniversityApplicationNotFound
		}
		return &application, nil
	}

	application := &models.UniversityApplication{}
	var city, province, cityID, provinceID, email, phone, note, universityID, fileName, mimeType, documentHash, reviewedAt sql.NullString
	err := s.db.QueryRow(`SELECT id, applicant_user_id, university_name, city, province, city_id, province_id,
		contact_name, contact_email, contact_phone,
		reason, status, review_note, university_id, document_file_name, document_mime_type, document_sha256,
		notification_status, created_at_iso, reviewed_at_iso,
		COALESCE(latitude, 0), COALESCE(longitude, 0), COALESCE(radius, 0), email_domain
		FROM university_applications WHERE id = $1`, id).Scan(
		&application.ID, &application.ApplicantUserID, &application.UniversityName, &city, &province,
		&cityID, &provinceID,
		&application.ContactName, &email, &phone, &application.Reason, &application.Status, &note, &universityID,
		&fileName, &mimeType, &documentHash, &application.NotificationStatus, &application.CreatedAt, &reviewedAt,
		&application.Latitude, &application.Longitude, &application.Radius, &application.EmailDomain,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUniversityApplicationNotFound
	}
	if err != nil {
		return nil, err
	}
	application.City = city.String
	application.Province = province.String
	application.CityID = cityID.String
	application.ProvinceID = provinceID.String
	application.ContactEmail = email.String
	application.ContactPhone = phone.String
	application.ReviewNote = note.String
	application.UniversityID = universityID.String
	application.DocumentFileName = fileName.String
	application.DocumentMimeType = mimeType.String
	application.DocumentSHA256 = documentHash.String
	application.ReviewedAt = reviewedAt.String
	return application, nil
}

func (s *Store) GetUniversityApplicationDocument(id string) (string, string, []byte, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		application, ok := s.memory.Applications[id]
		if !ok {
			return "", "", nil, ErrUniversityApplicationNotFound
		}
		if len(application.AuthorizationDocument) == 0 {
			return "", "", nil, ErrUniversityApplicationDocumentNotFound
		}
		return application.DocumentFileName, application.DocumentMimeType, append([]byte(nil), application.AuthorizationDocument...), nil
	}

	var fileName, mimeType sql.NullString
	var document []byte
	err := s.db.QueryRow(`SELECT document_file_name, document_mime_type, authorization_document
		FROM university_applications WHERE id = $1`, id).Scan(&fileName, &mimeType, &document)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, ErrUniversityApplicationNotFound
	}
	if err != nil {
		return "", "", nil, err
	}
	if len(document) == 0 {
		return "", "", nil, ErrUniversityApplicationDocumentNotFound
	}
	return fileName.String, mimeType.String, document, nil
}

func (s *Store) SetUniversityApplicationNotificationStatus(id, status string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		application, ok := s.memory.Applications[id]
		if !ok {
			return ErrUniversityApplicationNotFound
		}
		if application.Status == "pending" {
			return ErrUniversityApplicationReviewed
		}
		application.NotificationStatus = status
		s.memory.Applications[id] = application
		return nil
	}
	result, err := s.db.Exec(`UPDATE university_applications SET notification_status = $1
		WHERE id = $2 AND status IN ('approved', 'rejected')`, status, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrUniversityApplicationNotFound
	}
	return nil
}

func (s *Store) ReviewUniversityApplication(id, decision, reviewNote string) (*models.UniversityApplication, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		application, ok := s.memory.Applications[id]
		if !ok {
			return nil, ErrUniversityApplicationNotFound
		}
		if application.Status != "pending" {
			return nil, ErrUniversityApplicationReviewed
		}
		if decision == "approve" {
			for _, existing := range s.memory.Universities {
				if strings.EqualFold(strings.TrimSpace(existing.Name), strings.TrimSpace(application.UniversityName)) {
					return nil, ErrUniversityAlreadyExists
				}
			}
			var applicantName string
			var applicant models.User
			foundApplicant := false
			for username, user := range s.memory.Users {
				if user.ID == application.ApplicantUserID {
					eligiblePendingAdmin := !user.IsActive && (user.Role == models.RoleAdmin || user.Role == models.RoleSatgas)
					eligibleLegacyApplicant := user.IsActive && (user.Role == models.RolePelapor || user.Role == models.RoleSaksi)
					if !eligiblePendingAdmin && !eligibleLegacyApplicant {
						return nil, ErrUniversityApplicantIneligible
					}
					applicantName = username
					applicant = user
					foundApplicant = true
					break
				}
			}
			if !foundApplicant {
				return nil, ErrUniversityApplicantIneligible
			}
			university := models.University{
				ID: security.GenerateID("uni"), Name: application.UniversityName,
				CityID: application.CityID, ProvinceID: application.ProvinceID,
				City: application.City, Province: application.Province,
				EmailDomain: application.EmailDomain,
				Latitude:    application.Latitude, Longitude: application.Longitude, Radius: application.Radius,
				IsActive: true, CreatedAt: now,
			}
			s.memory.Universities[university.ID] = university
			applicant.Role = models.RoleAdmin
			applicant.UniversityID = university.ID
			applicant.IsActive = true
			s.memory.Users[applicantName] = applicant
			application.UniversityID = university.ID
			application.Status = "approved"
		} else {
			application.Status = "rejected"
		}
		application.ReviewNote = reviewNote
		application.ReviewedAt = now
		application.NotificationStatus = "pending"
		s.memory.Applications[id] = application
		return &application, nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	application := &models.UniversityApplication{}
	var city, province, cityID, provinceID, email, phone, note, universityID, fileName, mimeType, documentHash, reviewedAt sql.NullString
	err = tx.QueryRow(`SELECT id, applicant_user_id, university_name, city, province, city_id, province_id,
		contact_name, contact_email, contact_phone,
		reason, status, review_note, university_id, document_file_name, document_mime_type, document_sha256,
		notification_status, created_at_iso, reviewed_at_iso,
		COALESCE(latitude, 0), COALESCE(longitude, 0), COALESCE(radius, 0), email_domain FROM university_applications
		WHERE id = $1 FOR UPDATE`, id).
		Scan(&application.ID, &application.ApplicantUserID, &application.UniversityName, &city, &province,
			&cityID, &provinceID,
			&application.ContactName, &email, &phone, &application.Reason, &application.Status, &note, &universityID,
			&fileName, &mimeType, &documentHash, &application.NotificationStatus, &application.CreatedAt, &reviewedAt,
			&application.Latitude, &application.Longitude, &application.Radius, &application.EmailDomain)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUniversityApplicationNotFound
		}
		return nil, err
	}
	if application.Status != "pending" {
		return nil, ErrUniversityApplicationReviewed
	}
	if decision == "approve" {
		newUniversity := &models.University{
			ID: security.GenerateID("uni"), Name: application.UniversityName,
			CityID: cityID.String, ProvinceID: provinceID.String,
			City: city.String, Province: province.String,
			EmailDomain: application.EmailDomain,
			Latitude:    application.Latitude, Longitude: application.Longitude, Radius: application.Radius,
			IsActive: true, CreatedAt: now,
		}
		_, err = tx.Exec(`INSERT INTO universities (id, name, city_id, province_id, is_active, created_at_iso, latitude, longitude, radius, email_domain)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			newUniversity.ID, newUniversity.Name, nullableString(newUniversity.CityID), nullableString(newUniversity.ProvinceID),
			newUniversity.IsActive, newUniversity.CreatedAt, newUniversity.Latitude, newUniversity.Longitude, newUniversity.Radius, newUniversity.EmailDomain)
		if err != nil {
			if isUniqueConstraintError(err, "idx_universities_name_lower") {
				return nil, ErrUniversityAlreadyExists
			}
			return nil, err
		}
		result, updateErr := tx.Exec(`UPDATE users SET role = $1, university_id = $2, is_active = TRUE
			WHERE id = $3 AND ((is_active = FALSE AND role IN ('admin', 'satgas')) OR (is_active = TRUE AND role IN ('pelapor', 'saksi')))`,
			models.RoleAdmin, newUniversity.ID, application.ApplicantUserID)
		if updateErr != nil {
			return nil, updateErr
		}
		affected, affectedErr := result.RowsAffected()
		if affectedErr != nil {
			return nil, affectedErr
		}
		if affected == 0 {
			return nil, ErrUniversityApplicantIneligible
		}
		application.UniversityID = newUniversity.ID
		application.Status = "approved"
	} else {
		application.Status = "rejected"
	}
	application.City = city.String
	application.Province = province.String
	application.CityID = cityID.String
	application.ProvinceID = provinceID.String
	application.ContactEmail = email.String
	application.ContactPhone = phone.String
	application.DocumentFileName = fileName.String
	application.DocumentMimeType = mimeType.String
	application.DocumentSHA256 = documentHash.String
	application.ReviewNote = reviewNote
	application.ReviewedAt = now
	application.NotificationStatus = "pending"
	_, err = tx.Exec(`UPDATE university_applications SET status = $1, review_note = $2, university_id = $3,
		notification_status = $4, reviewed_at_iso = $5 WHERE id = $6`,
		application.Status, reviewNote, application.UniversityID, application.NotificationStatus, now, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return application, nil
}

// CreateUser mendaftarkan pengguna baru ke database atau in-memory fallback
func (s *Store) CreateUser(u *models.User) error {
	u.EmailVerified = !u.RequiresEmailVerification
	u.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	if u.ID == "" {
		u.ID = security.GenerateID("usr")
	}
	if u.Role == "" {
		u.Role = models.RolePelapor
	}
	if u.Role != models.RoleAdmin {
		u.IsActive = true
	}

	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, exists := s.memory.Users[u.Username]; exists {
			return ErrUsernameAlreadyExists
		}
		if u.Role == models.RoleAdmin && u.IsActive && u.UniversityID != "" {
			activeAdminCount := 0
			for _, existing := range s.memory.Users {
				if existing.Role == models.RoleAdmin && existing.IsActive && existing.UniversityID == u.UniversityID {
					activeAdminCount++
				}
			}
			if activeAdminCount >= 2 {
				return ErrUniversityAdminAlreadyAssigned
			}
		}
		s.memory.Users[u.Username] = *u
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if u.Role == models.RoleAdmin && u.IsActive && u.UniversityID != "" {
		var activeAdminCount int
		err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE role = $1 AND university_id = $2 AND is_active = TRUE`,
			models.RoleAdmin, u.UniversityID).Scan(&activeAdminCount)
		if err != nil {
			return err
		}
		if activeAdminCount >= 2 {
			return ErrUniversityAdminAlreadyAssigned
		}
	}

	_, err = tx.Exec(`INSERT INTO users (
		id, username, display_name, email, phone, password_hash, role, unit, location_id, university_id, is_active, email_verified, disguised_notification, history_lock_pin_set, created_at_iso
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		u.ID, u.Username, u.DisplayName, u.Email, u.Phone, u.PasswordHash, u.Role, u.Unit, u.LocationID, u.UniversityID, u.IsActive, u.EmailVerified, u.DisguisedNotification, u.HistoryLockPINSet, u.CreatedAt)
	if err != nil {
		if isUniqueConstraintError(err, "users_username_key") {
			return ErrUsernameAlreadyExists
		}
		return err
	}

	return tx.Commit()
}

// CreateReport menyimpan laporan baru dan mengembalikan objek lengkap dengan EvidenceFiles & StatusHistory
func (s *Store) CreateReport(r *models.Report) error {
	r.CreatedAtISO = time.Now().UTC().Format(time.RFC3339)
	r.UpdatedAtISO = r.CreatedAtISO
	r.Status = models.StatusDiterima

	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.memory.Reports[r.CaseCode] = *r
		return nil
	}

	needsJSON, _ := json.Marshal(r.SupportNeeds)

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}

	_, err = tx.Exec(`INSERT INTO reports (
		id, case_code, university_id, location_id, pin_hash, reporter_type, witness_relation, privacy_mode, reporter_account_hash,
		contact_name, contact_channel, incident_category, incident_time_range, time_of_day_band, campus_area, location_detail,
		perpetrator_relation, description, chronology_narrative, support_needs, immediate_threat, power_imbalance,
		repeat_abuse, vulnerable_victim, risk_score, priority_level, status, verification_status, external_consent, consent_scope, created_at_iso, updated_at_iso
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32)`,
		r.ID, r.CaseCode, r.UniversityID, r.LocationID, r.PINHash, r.ReporterType, r.WitnessRelation, r.PrivacyMode, r.ReporterAccountHash,
		r.ContactName, r.ContactChannel, r.IncidentCategory, r.IncidentTimeRange, r.TimeOfDayBand, r.CampusArea, r.LocationDetail,
		r.PerpetratorRelation, r.Description, r.ChronologyNarrative, needsJSON, r.ImmediateThreat, r.PowerImbalance,
		r.RepeatAbuse, r.VulnerableVictim, r.RiskScore, r.PriorityLevel, r.Status, r.VerificationStatus, r.ExternalConsent, r.ConsentScope, r.CreatedAtISO, r.UpdatedAtISO)

	if err != nil {
		tx.Rollback()
		return err
	}

	shID := security.GenerateID("hst")
	_, err = tx.Exec(`INSERT INTO status_histories (id, case_code, status, public_note, updated_by, updated_at_iso) VALUES ($1,$2,$3,$4,$5,$6)`,
		shID, r.CaseCode, r.Status, "Laporan telah masuk ke sistem aman dan menunggu peninjauan Satgas.", "Sistem Otomatis", r.CreatedAtISO)
	if err != nil {
		tx.Rollback()
		return err
	}

	// Update EvidenceFiles dari vault / temporary ke case_code ini
	for _, ef := range r.EvidenceFiles {
		_, err = tx.Exec(`UPDATE evidence_files SET case_code = $1, vault_owner_key = '' WHERE id = $2`, r.CaseCode, ef.ID)
		if err != nil {
			tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) SaveEvidenceFile(ef *models.EvidenceFile) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		key := ef.CaseCode
		if key == "" {
			key = ef.VaultOwnerKey
		}
		s.memory.EvidenceFiles[key] = append(s.memory.EvidenceFiles[key], *ef)
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO evidence_files (id, case_code, vault_owner_key, file_name, file_url, cloudinary_public_id, mime_type, file_size, sha256_hash, uploaded_at_iso, is_client_encrypted, encryption_iv, description, storage_provider)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		ef.ID, ef.CaseCode, ef.VaultOwnerKey, ef.FileName, ef.FileURL, ef.CloudinaryPublicID, ef.MimeType, ef.FileSize, ef.SHA256Hash, ef.UploadedAtISO, ef.IsClientEncrypted, ef.EncryptionIV, ef.Description, ef.StorageProvider)
	return err
}

func (s *Store) GetReportByCaseCode(caseCode string) (*models.Report, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		r, ok := s.memory.Reports[caseCode]
		if !ok {
			return nil, errors.New("laporan tidak ditemukan")
		}
		return &r, nil
	}

	var r models.Report
	var needsBytes []byte
	var locationID, witnessRel, acctHash, contactName, contactChan, timeBand, campusArea, locDetail, perpRel, chronNarrative, verStatus, consentScope sql.NullString
	err := s.db.QueryRow(`SELECT id, case_code, university_id, location_id, pin_hash, reporter_type, witness_relation, privacy_mode, reporter_account_hash,
		contact_name, contact_channel, incident_category, incident_time_range, time_of_day_band, campus_area, location_detail,
		perpetrator_relation, description, chronology_narrative, support_needs, immediate_threat, power_imbalance,
		repeat_abuse, vulnerable_victim, risk_score, priority_level, status, verification_status, external_consent, consent_scope, created_at_iso, updated_at_iso
		FROM reports WHERE case_code = $1`, caseCode).
		Scan(&r.ID, &r.CaseCode, &r.UniversityID, &locationID, &r.PINHash, &r.ReporterType, &witnessRel, &r.PrivacyMode, &acctHash,
			&contactName, &contactChan, &r.IncidentCategory, &r.IncidentTimeRange, &timeBand, &campusArea, &locDetail,
			&perpRel, &r.Description, &chronNarrative, &needsBytes, &r.ImmediateThreat, &r.PowerImbalance,
			&r.RepeatAbuse, &r.VulnerableVictim, &r.RiskScore, &r.PriorityLevel, &r.Status, &verStatus, &r.ExternalConsent, &consentScope, &r.CreatedAtISO, &r.UpdatedAtISO)

	if err != nil {
		return nil, err
	}
	r.LocationID = locationID.String
	r.WitnessRelation = witnessRel.String
	r.ReporterAccountHash = acctHash.String
	r.ContactName = contactName.String
	r.ContactChannel = contactChan.String
	r.TimeOfDayBand = timeBand.String
	r.CampusArea = campusArea.String
	r.LocationDetail = locDetail.String
	r.PerpetratorRelation = perpRel.String
	r.ChronologyNarrative = chronNarrative.String
	r.VerificationStatus = verStatus.String
	r.ConsentScope = consentScope.String
	if len(needsBytes) > 0 {
		_ = json.Unmarshal(needsBytes, &r.SupportNeeds)
	}

	// Fetch history
	rows, _ := s.db.Query(`SELECT id, case_code, status, public_note, updated_by, updated_at_iso FROM status_histories WHERE case_code = $1 ORDER BY updated_at_iso ASC`, caseCode)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var h models.StatusHistoryItem
			_ = rows.Scan(&h.ID, &h.CaseCode, &h.Status, &h.PublicNote, &h.UpdatedBy, &h.UpdatedAtISO)
			r.StatusHistory = append(r.StatusHistory, h)
		}
	}

	// Fetch Evidences
	evRows, _ := s.db.Query(`SELECT id, case_code, file_name, file_url, cloudinary_public_id, mime_type, file_size, sha256_hash, uploaded_at_iso, is_client_encrypted, encryption_iv, description, storage_provider FROM evidence_files WHERE case_code = $1`, caseCode)
	if evRows != nil {
		defer evRows.Close()
		for evRows.Next() {
			var ef models.EvidenceFile
			_ = evRows.Scan(&ef.ID, &ef.CaseCode, &ef.FileName, &ef.FileURL, &ef.CloudinaryPublicID, &ef.MimeType, &ef.FileSize, &ef.SHA256Hash, &ef.UploadedAtISO, &ef.IsClientEncrypted, &ef.EncryptionIV, &ef.Description, &ef.StorageProvider)
			r.EvidenceFiles = append(r.EvidenceFiles, ef)
		}
	}

	// Fetch Internal Notes
	noteRows, _ := s.db.Query(`SELECT id, case_code, author_name, note, verification_flag, created_at_iso FROM internal_notes WHERE case_code = $1 ORDER BY created_at_iso ASC`, caseCode)
	if noteRows != nil {
		defer noteRows.Close()
		for noteRows.Next() {
			var n models.InternalNote
			var flag sql.NullString
			if noteRows.Scan(&n.ID, &n.CaseCode, &n.AuthorName, &n.Note, &flag, &n.CreatedAtISO) == nil {
				n.VerificationFlag = flag.String
				r.InternalNotes = append(r.InternalNotes, n)
			}
		}
	}

	return &r, nil
}

func (s *Store) GetReportsByAccountHash(accountHash string) ([]models.Report, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		var res []models.Report
		for _, r := range s.memory.Reports {
			if r.ReporterAccountHash == accountHash {
				res = append(res, r)
			}
		}
		return res, nil
	}

	rows, err := s.db.Query(`SELECT case_code FROM reports WHERE reporter_account_hash = $1 ORDER BY created_at_iso DESC`, accountHash)
	if err != nil {
		return nil, err
	}
	var caseCodes []string
	for rows.Next() {
		var caseCode string
		if err := rows.Scan(&caseCode); err != nil {
			rows.Close()
			return nil, err
		}
		caseCodes = append(caseCodes, caseCode)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	// Gunakan loader laporan lengkap agar PostgreSQL dan in-memory mengembalikan
	// field yang sama, termasuk status history, bukti, dan metadata laporan.
	res := make([]models.Report, 0, len(caseCodes))
	for _, caseCode := range caseCodes {
		report, err := s.GetReportByCaseCode(caseCode)
		if err != nil {
			return nil, err
		}
		res = append(res, *report)
	}
	return res, nil
}

func (s *Store) SaveChatMessage(c *models.ChatMessage) error {
	c.CreatedAtISO = time.Now().UTC().Format(time.RFC3339)
	if c.ID == "" {
		c.ID = security.GenerateID("msg")
	}
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.memory.ChatMessages[c.CaseCode] = append(s.memory.ChatMessages[c.CaseCode], *c)
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO chat_messages (
		id, case_code, sender_role, sender_alias, message,
		attachment_url, attachment_name, attachment_mime_type, attachment_size, attachment_sha256, storage_provider,
		disguised_title, is_read, read_at_iso, created_at_iso
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		c.ID, c.CaseCode, c.SenderRole, c.SenderAlias, c.Message,
		c.AttachmentURL, c.AttachmentName, c.AttachmentMimeType, c.AttachmentSize, c.AttachmentSHA256, c.StorageProvider,
		c.DisguisedTitle, c.IsRead, c.ReadAtISO, c.CreatedAtISO)
	return err
}

func (s *Store) GetChatMessages(caseCode string) ([]models.ChatMessage, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		msgs := s.memory.ChatMessages[caseCode]
		if msgs == nil {
			return []models.ChatMessage{}, nil
		}
		return msgs, nil
	}
	rows, err := s.db.Query(`SELECT id, case_code, sender_role, sender_alias, message,
		COALESCE(attachment_url, ''), COALESCE(attachment_name, ''), COALESCE(attachment_mime_type, ''),
		COALESCE(attachment_size, 0), COALESCE(attachment_sha256, ''), COALESCE(storage_provider, ''),
		COALESCE(disguised_title, ''), COALESCE(is_read, FALSE), COALESCE(read_at_iso, ''), created_at_iso
		FROM chat_messages WHERE case_code = $1 ORDER BY created_at_iso ASC`, caseCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []models.ChatMessage{}
	for rows.Next() {
		var c models.ChatMessage
		if err := rows.Scan(
			&c.ID, &c.CaseCode, &c.SenderRole, &c.SenderAlias, &c.Message,
			&c.AttachmentURL, &c.AttachmentName, &c.AttachmentMimeType, &c.AttachmentSize, &c.AttachmentSHA256, &c.StorageProvider,
			&c.DisguisedTitle, &c.IsRead, &c.ReadAtISO, &c.CreatedAtISO,
		); err == nil {
			res = append(res, c)
		}
	}
	return res, nil
}

// MarkChatMessagesRead menandai pesan dari pihak lawan bicara sebagai terbaca
func (s *Store) MarkChatMessagesRead(caseCode, readerRole string) (int, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		msgs := s.memory.ChatMessages[caseCode]
		count := 0
		for i := range msgs {
			if msgs[i].SenderRole != readerRole && !msgs[i].IsRead {
				msgs[i].IsRead = true
				msgs[i].ReadAtISO = now
				count++
			}
		}
		s.memory.ChatMessages[caseCode] = msgs
		return count, nil
	}
	res, err := s.db.Exec(`UPDATE chat_messages SET is_read = TRUE, read_at_iso = $1 WHERE case_code = $2 AND sender_role != $3 AND is_read = FALSE`, now, caseCode, readerRole)
	if err != nil {
		return 0, err
	}
	rows, _ := res.RowsAffected()
	return int(rows), nil
}

// SetHistoryLockPIN mengatur PIN kunci riwayat laporan untuk akun pengguna
func (s *Store) SetHistoryLockPIN(userID, pinHash string, enabled bool) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for k, u := range s.memory.Users {
			if u.ID == userID {
				u.HistoryLockPINSet = enabled
				u.HistoryLockPINHash = pinHash
				s.memory.Users[k] = u
				return nil
			}
		}
		return sql.ErrNoRows
	}
	_, err := s.db.Exec(`UPDATE users SET history_lock_pin_set = $1, history_lock_pin_hash = $2 WHERE id = $3`, enabled, pinHash, userID)
	return err
}

// VerifyHistoryLockPIN memverifikasi PIN kunci riwayat akun pengguna
func (s *Store) VerifyHistoryLockPIN(userID, pin string) (bool, error) {
	u, err := s.GetUserByID(userID)
	if err != nil {
		return false, err
	}
	if !u.HistoryLockPINSet || u.HistoryLockPINHash == "" {
		return true, nil
	}
	return security.VerifyPIN(pin, u.HistoryLockPINHash), nil
}

// GetEvidenceByVaultKey mengambil metadata bukti berdasarkan vault_key (pra-lapor atau brankas).
func (s *Store) GetEvidenceByVaultKey(vaultKey string) (*models.EvidenceFile, error) {
	vaultKey = strings.TrimSpace(vaultKey)
	if vaultKey == "" {
		return nil, errors.New("vault_key kosong")
	}
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for _, files := range s.memory.EvidenceFiles {
			for _, ef := range files {
				if ef.VaultOwnerKey == vaultKey {
					copyEf := ef
					return &copyEf, nil
				}
			}
		}
		return nil, errors.New("bukti brankas tidak ditemukan")
	}
	var ef models.EvidenceFile
	err := s.db.QueryRow(`SELECT id, COALESCE(case_code, ''), file_name, file_url, COALESCE(cloudinary_public_id, ''),
		COALESCE(mime_type, ''), COALESCE(file_size, 0), sha256_hash, uploaded_at_iso,
		COALESCE(is_client_encrypted, FALSE), COALESCE(encryption_iv, ''), COALESCE(description, ''), COALESCE(storage_provider, '')
		FROM evidence_files WHERE vault_owner_key = $1 ORDER BY uploaded_at_iso DESC LIMIT 1`, vaultKey).
		Scan(&ef.ID, &ef.CaseCode, &ef.FileName, &ef.FileURL, &ef.CloudinaryPublicID,
			&ef.MimeType, &ef.FileSize, &ef.SHA256Hash, &ef.UploadedAtISO, &ef.IsClientEncrypted,
			&ef.EncryptionIV, &ef.Description, &ef.StorageProvider)
	if err != nil {
		return nil, err
	}
	return &ef, nil
}

// GetEvidenceByCaseCode mengambil seluruh bukti yang sudah terhubung ke laporan.
func (s *Store) GetEvidenceByCaseCode(caseCode string) ([]models.EvidenceFile, error) {
	caseCode = strings.TrimSpace(caseCode)
	if caseCode == "" {
		return []models.EvidenceFile{}, nil
	}
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		files := append([]models.EvidenceFile(nil), s.memory.EvidenceFiles[caseCode]...)
		return files, nil
	}
	rows, err := s.db.Query(`SELECT id, case_code, file_name, file_url, cloudinary_public_id, mime_type,
		file_size, sha256_hash, uploaded_at_iso, is_client_encrypted, encryption_iv, description, storage_provider
		FROM evidence_files WHERE case_code = $1 ORDER BY uploaded_at_iso ASC`, caseCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := make([]models.EvidenceFile, 0)
	for rows.Next() {
		var ef models.EvidenceFile
		if err := rows.Scan(&ef.ID, &ef.CaseCode, &ef.FileName, &ef.FileURL, &ef.CloudinaryPublicID,
			&ef.MimeType, &ef.FileSize, &ef.SHA256Hash, &ef.UploadedAtISO, &ef.IsClientEncrypted,
			&ef.EncryptionIV, &ef.Description, &ef.StorageProvider); err != nil {
			return nil, err
		}
		files = append(files, ef)
	}
	return files, rows.Err()
}

func (s *Store) AppendAuditLog(actorID, actorName, actorRole, action, targetCase, details string) {
	now := time.Now().UTC().Format(time.RFC3339)
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		prevHash := "GENESIS_HASH"
		if len(s.memory.AuditLogs) > 0 {
			prevHash = s.memory.AuditLogs[len(s.memory.AuditLogs)-1].IntegrityHash
		}
		hash := security.ComputeAuditIntegrityHash(prevHash, actorID, action, targetCase, details, now)
		s.memory.AuditLogs = append(s.memory.AuditLogs, models.AuditLog{
			ID:             security.GenerateID("adt"),
			ActorID:        actorID,
			ActorName:      actorName,
			ActorRole:      actorRole,
			Action:         action,
			TargetCaseCode: targetCase,
			Details:        details,
			PrevHash:       prevHash,
			IntegrityHash:  hash,
			CreatedAtISO:   now,
		})
		return
	}

	var prevHash string
	_ = s.db.QueryRow(`SELECT integrity_hash FROM audit_logs ORDER BY created_at_iso DESC, id DESC LIMIT 1`).Scan(&prevHash)
	if prevHash == "" {
		prevHash = "GENESIS_HASH"
	}

	hash := security.ComputeAuditIntegrityHash(prevHash, actorID, action, targetCase, details, now)
	_, _ = s.db.Exec(`INSERT INTO audit_logs (id, actor_id, actor_name, actor_role, action, target_case_code, details, prev_hash, integrity_hash, created_at_iso) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		security.GenerateID("adt"), actorID, actorName, actorRole, action, targetCase, details, prevHash, hash, now)
}

// VerifyAuditIntegrity memverifikasi keutuhan seluruh rantai hash audit log (tamper-proof)
func (s *Store) VerifyAuditIntegrity() (bool, int, string, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		logs := s.memory.AuditLogs
		if len(logs) == 0 {
			return true, 0, "", nil
		}
		prevHash := "GENESIS_HASH"
		for _, log := range logs {
			if log.PrevHash != prevHash {
				return false, len(logs), log.ID, nil
			}
			expected := security.ComputeAuditIntegrityHash(prevHash, log.ActorID, log.Action, log.TargetCaseCode, log.Details, log.CreatedAtISO)
			if log.IntegrityHash != expected {
				return false, len(logs), log.ID, nil
			}
			prevHash = log.IntegrityHash
		}
		return true, len(logs), "", nil
	}

	rows, err := s.db.Query(`SELECT id, actor_id, action, target_case_code, details, prev_hash, integrity_hash, created_at_iso FROM audit_logs ORDER BY created_at_iso ASC, id ASC`)
	if err != nil {
		return false, 0, "", err
	}
	defer rows.Close()

	total := 0
	prevHash := "GENESIS_HASH"
	for rows.Next() {
		total++
		var id, actorID, action, details, pHash, iHash, createdAt string
		var targetCase sql.NullString
		if err := rows.Scan(&id, &actorID, &action, &targetCase, &details, &pHash, &iHash, &createdAt); err != nil {
			return false, total, id, err
		}
		if pHash != prevHash {
			return false, total, id, nil
		}
		expected := security.ComputeAuditIntegrityHash(prevHash, actorID, action, targetCase.String, details, createdAt)
		if iHash != expected {
			return false, total, id, nil
		}
		prevHash = iHash
	}
	return true, total, "", nil
}

// PurgeUnclaimedVaultFiles membersihkan berkas bukti pra-lapor yang sudah kedaluwarsa (> 14 hari) dan belum terikat kasus
func (s *Store) PurgeUnclaimedVaultFiles(maxAgeDays int) ([]models.EvidenceFile, error) {
	if maxAgeDays <= 0 {
		maxAgeDays = 14
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -maxAgeDays).Format(time.RFC3339)

	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		var purged []models.EvidenceFile
		for key, files := range s.memory.EvidenceFiles {
			var remaining []models.EvidenceFile
			for _, f := range files {
				if f.CaseCode == "" && f.UploadedAtISO < cutoff {
					purged = append(purged, f)
				} else {
					remaining = append(remaining, f)
				}
			}
			if len(remaining) == 0 {
				delete(s.memory.EvidenceFiles, key)
			} else {
				s.memory.EvidenceFiles[key] = remaining
			}
		}
		return purged, nil
	}

	rows, err := s.db.Query(`SELECT id, file_name, file_url, cloudinary_public_id, mime_type, file_size, sha256_hash, storage_provider FROM evidence_files WHERE (case_code IS NULL OR case_code = '') AND vault_owner_key != '' AND uploaded_at_iso < $1`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var purged []models.EvidenceFile
	for rows.Next() {
		var ef models.EvidenceFile
		if err := rows.Scan(&ef.ID, &ef.FileName, &ef.FileURL, &ef.CloudinaryPublicID, &ef.MimeType, &ef.FileSize, &ef.SHA256Hash, &ef.StorageProvider); err == nil {
			purged = append(purged, ef)
		}
	}

	_, _ = s.db.Exec(`DELETE FROM evidence_files WHERE (case_code IS NULL OR case_code = '') AND vault_owner_key != '' AND uploaded_at_iso < $1`, cutoff)
	return purged, nil
}

func (s *Store) RecordOrphanFile(publicID, storageProvider, reason string) error {
	id := security.GenerateID("orph")
	now := time.Now().UTC().Format(time.RFC3339)
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.memory.OrphanFiles = append(s.memory.OrphanFiles, models.OrphanFile{
			ID:                 id,
			StorageProvider:    storageProvider,
			CloudinaryPublicID: publicID,
			Reason:             reason,
			CreatedAtISO:       now,
			Status:             "pending",
		})
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO orphan_files (id, storage_provider, cloudinary_public_id, reason, created_at_iso, status) VALUES ($1, $2, $3, $4, $5, 'pending')`,
		id, storageProvider, publicID, reason, now)
	return err
}

func (s *Store) GetPendingOrphanFiles() ([]models.OrphanFile, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		var res []models.OrphanFile
		for _, of := range s.memory.OrphanFiles {
			if of.Status == "pending" {
				res = append(res, of)
			}
		}
		return res, nil
	}
	rows, err := s.db.Query(`SELECT id, storage_provider, cloudinary_public_id, reason, created_at_iso, status FROM orphan_files WHERE status = 'pending' ORDER BY created_at_iso ASC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []models.OrphanFile
	for rows.Next() {
		var of models.OrphanFile
		if err := rows.Scan(&of.ID, &of.StorageProvider, &of.CloudinaryPublicID, &of.Reason, &of.CreatedAtISO, &of.Status); err == nil {
			res = append(res, of)
		}
	}
	return res, nil
}

func (s *Store) MarkOrphanFilesPurged(ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := range s.memory.OrphanFiles {
			for _, id := range ids {
				if s.memory.OrphanFiles[i].ID == id {
					s.memory.OrphanFiles[i].Status = "purged"
				}
			}
		}
		return nil
	}
	for _, id := range ids {
		_, _ = s.db.Exec(`UPDATE orphan_files SET status = 'purged' WHERE id = $1`, id)
	}
	return nil
}

func (s *Store) GetHelpDirectory() ([]models.HelpDirectoryItem, error) {
	return s.getHelpDirectory("", "", "")
}

func (s *Store) GetHelpDirectoryFiltered(category, city string) ([]models.HelpDirectoryItem, error) {
	return s.getHelpDirectory("", category, city)
}

func (s *Store) GetHelpDirectoryForUniversity(universityID, category, city string) ([]models.HelpDirectoryItem, error) {
	return s.getHelpDirectory(universityID, category, city)
}

func (s *Store) getHelpDirectory(universityID, category, city string) ([]models.HelpDirectoryItem, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		var res []models.HelpDirectoryItem
		for _, d := range s.memory.Directory {
			if universityID != "" && d.UniversityID != universityID {
				continue
			}
			if category != "" && !strings.EqualFold(d.Category, category) {
				continue
			}
			if city != "" && !strings.Contains(strings.ToLower(d.CityOrUnit), strings.ToLower(city)) {
				continue
			}
			res = append(res, d)
		}
		return res, nil
	}

	query := `SELECT id, university_id, name, category, city_or_unit, phone, whatsapp, service_hour, service_days, service_start_time, service_end_time, service_schedule, description, is_emergency FROM help_directory WHERE 1=1`
	var args []interface{}
	idx := 1

	if universityID != "" {
		query += fmt.Sprintf(" AND university_id = $%d", idx)
		args = append(args, universityID)
		idx++
	}
	if category != "" {
		query += fmt.Sprintf(" AND LOWER(category) = LOWER($%d)", idx)
		args = append(args, category)
		idx++
	}
	if city != "" {
		query += fmt.Sprintf(" AND LOWER(city_or_unit) LIKE LOWER($%d)", idx)
		args = append(args, "%"+city+"%")
		idx++
	}

	query += ` ORDER BY is_emergency DESC, name ASC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []models.HelpDirectoryItem
	for rows.Next() {
		var h models.HelpDirectoryItem
		var universityID, cityUnit, wa, sh, days, startTime, endTime, schedule, desc sql.NullString
		if err := rows.Scan(&h.ID, &universityID, &h.Name, &h.Category, &cityUnit, &h.Phone, &wa, &sh, &days, &startTime, &endTime, &schedule, &desc, &h.IsEmergency); err != nil {
			return nil, err
		}
		h.UniversityID = universityID.String
		h.CityOrUnit = cityUnit.String
		h.Whatsapp = wa.String
		h.ServiceHour = sh.String
		h.ServiceDays = days.String
		h.ServiceStartTime = startTime.String
		h.ServiceEndTime = endTime.String
		if schedule.Valid && schedule.String != "" {
			if err := json.Unmarshal([]byte(schedule.String), &h.ServiceSchedule); err != nil {
				return nil, err
			}
		}
		h.Description = desc.String
		res = append(res, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return res, nil
}

// GetHelpDirectoryItemByID mengambil satu item direktori bantuan berdasarkan ID.
func (s *Store) GetHelpDirectoryItemByID(id string) (*models.HelpDirectoryItem, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for _, item := range s.memory.Directory {
			if item.ID == id {
				cp := item
				return &cp, nil
			}
		}
		return nil, ErrHelpDirectoryItemNotFound
	}

	var h models.HelpDirectoryItem
	var universityID, cityUnit, wa, sh, days, startTime, endTime, schedule, desc sql.NullString
	err := s.db.QueryRow(`SELECT id, university_id, name, category, city_or_unit, phone, whatsapp, service_hour, service_days, service_start_time, service_end_time, service_schedule, description, is_emergency
		FROM help_directory WHERE id = $1`, id).
		Scan(&h.ID, &universityID, &h.Name, &h.Category, &cityUnit, &h.Phone, &wa, &sh, &days, &startTime, &endTime, &schedule, &desc, &h.IsEmergency)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrHelpDirectoryItemNotFound
		}
		return nil, err
	}
	h.UniversityID = universityID.String
	h.CityOrUnit = cityUnit.String
	h.Whatsapp = wa.String
	h.ServiceHour = sh.String
	h.ServiceDays = days.String
	h.ServiceStartTime = startTime.String
	h.ServiceEndTime = endTime.String
	if schedule.Valid && schedule.String != "" {
		if err := json.Unmarshal([]byte(schedule.String), &h.ServiceSchedule); err != nil {
			return nil, err
		}
	}
	h.Description = desc.String
	return &h, nil
}

func (s *Store) CreateHelpDirectoryItem(item *models.HelpDirectoryItem) error {
	if item.UniversityID == "" {
		return ErrUniversityNotFound
	}
	if item.ID == "" {
		item.ID = security.GenerateID("dir")
	}
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.memory.Directory = append(s.memory.Directory, *item)
		return nil
	}
	schedule, err := json.Marshal(item.ServiceSchedule)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO help_directory
		(id, university_id, name, category, city_or_unit, phone, whatsapp, service_hour, service_days, service_start_time, service_end_time, service_schedule, description, is_emergency)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		item.ID, item.UniversityID, item.Name, item.Category, item.CityOrUnit, item.Phone,
		item.Whatsapp, item.ServiceHour, item.ServiceDays, item.ServiceStartTime, item.ServiceEndTime, schedule, item.Description, item.IsEmergency)
	return err
}

func (s *Store) UpdateHelpDirectoryItem(item *models.HelpDirectoryItem) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := range s.memory.Directory {
			if s.memory.Directory[i].ID == item.ID {
				s.memory.Directory[i] = *item
				return nil
			}
		}
		return sql.ErrNoRows
	}
	schedule, err := json.Marshal(item.ServiceSchedule)
	if err != nil {
		return err
	}
	result, err := s.db.Exec(`UPDATE help_directory SET
		university_id=$1, name=$2, category=$3, city_or_unit=$4, phone=$5, whatsapp=$6,
		service_hour=$7, service_days=$8, service_start_time=$9, service_end_time=$10, service_schedule=$11, description=$12, is_emergency=$13 WHERE id=$14`,
		item.UniversityID, item.Name, item.Category, item.CityOrUnit, item.Phone, item.Whatsapp,
		item.ServiceHour, item.ServiceDays, item.ServiceStartTime, item.ServiceEndTime, schedule, item.Description, item.IsEmergency, item.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) UpdateHelpDirectoryItemForUniversity(item *models.HelpDirectoryItem, universityID string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := range s.memory.Directory {
			if s.memory.Directory[i].ID == item.ID && s.memory.Directory[i].UniversityID == universityID {
				item.UniversityID = universityID
				s.memory.Directory[i] = *item
				return nil
			}
		}
		return sql.ErrNoRows
	}
	schedule, err := json.Marshal(item.ServiceSchedule)
	if err != nil {
		return err
	}
	result, err := s.db.Exec(`UPDATE help_directory SET
		name=$1, category=$2, city_or_unit=$3, phone=$4, whatsapp=$5,
		service_hour=$6, service_days=$7, service_start_time=$8, service_end_time=$9, service_schedule=$10, description=$11, is_emergency=$12
		WHERE id=$13 AND university_id=$14`,
		item.Name, item.Category, item.CityOrUnit, item.Phone, item.Whatsapp,
		item.ServiceHour, item.ServiceDays, item.ServiceStartTime, item.ServiceEndTime, schedule, item.Description, item.IsEmergency, item.ID, universityID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	item.UniversityID = universityID
	return nil
}

func (s *Store) DeleteHelpDirectoryItem(id string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := range s.memory.Directory {
			if s.memory.Directory[i].ID == id {
				s.memory.Directory = append(s.memory.Directory[:i], s.memory.Directory[i+1:]...)
				return nil
			}
		}
		return sql.ErrNoRows
	}
	result, err := s.db.Exec(`DELETE FROM help_directory WHERE id=$1`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) DeleteHelpDirectoryItemForUniversity(id, universityID string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := range s.memory.Directory {
			if s.memory.Directory[i].ID == id && s.memory.Directory[i].UniversityID == universityID {
				s.memory.Directory = append(s.memory.Directory[:i], s.memory.Directory[i+1:]...)
				return nil
			}
		}
		return sql.ErrNoRows
	}
	result, err := s.db.Exec(`DELETE FROM help_directory WHERE id=$1 AND university_id=$2`, id, universityID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ListHelpDirectoryCategories mengembalikan daftar kategori direktori.
// Jika universityID diisi, mengembalikan kategori global (university_id = ”) + kategori kampus tersebut.
// Jika universityID kosong, mengembalikan seluruh kategori (untuk Super Admin).
func (s *Store) ListHelpDirectoryCategories(universityID string) ([]models.HelpDirectoryCategory, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		res := make([]models.HelpDirectoryCategory, 0)
		for _, cat := range s.memory.DirectoryCategories {
			if universityID != "" {
				if cat.UniversityID == "" || cat.UniversityID == universityID {
					res = append(res, cat)
				}
			} else {
				res = append(res, cat)
			}
		}
		sort.Slice(res, func(i, j int) bool {
			return strings.ToLower(res[i].Name) < strings.ToLower(res[j].Name)
		})
		return res, nil
	}

	var (
		rows *sql.Rows
		err  error
	)
	if universityID != "" {
		rows, err = s.db.Query(`SELECT id, COALESCE(university_id, ''), name, created_at_iso
			FROM help_directory_categories
			WHERE university_id = '' OR university_id = $1
			ORDER BY LOWER(name)`, universityID)
	} else {
		rows, err = s.db.Query(`SELECT id, COALESCE(university_id, ''), name, created_at_iso
			FROM help_directory_categories
			ORDER BY LOWER(name)`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make([]models.HelpDirectoryCategory, 0)
	for rows.Next() {
		var cat models.HelpDirectoryCategory
		if err := rows.Scan(&cat.ID, &cat.UniversityID, &cat.Name, &cat.CreatedAtISO); err != nil {
			return nil, err
		}
		res = append(res, cat)
	}
	return res, rows.Err()
}

// GetHelpDirectoryCategoryByID mengambil satu kategori berdasarkan ID.
func (s *Store) GetHelpDirectoryCategoryByID(id string) (*models.HelpDirectoryCategory, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for _, cat := range s.memory.DirectoryCategories {
			if cat.ID == id {
				cp := cat
				return &cp, nil
			}
		}
		return nil, ErrHelpDirectoryCategoryNotFound
	}

	var cat models.HelpDirectoryCategory
	err := s.db.QueryRow(`SELECT id, COALESCE(university_id, ''), name, created_at_iso
		FROM help_directory_categories WHERE id = $1`, id).
		Scan(&cat.ID, &cat.UniversityID, &cat.Name, &cat.CreatedAtISO)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrHelpDirectoryCategoryNotFound
		}
		return nil, err
	}
	return &cat, nil
}

// CreateHelpDirectoryCategory membuat kategori direktori bantuan baru.
func (s *Store) CreateHelpDirectoryCategory(cat *models.HelpDirectoryCategory) error {
	cat.Name = strings.TrimSpace(cat.Name)
	if cat.ID == "" {
		cat.ID = security.GenerateID("cat")
	}
	if cat.CreatedAtISO == "" {
		cat.CreatedAtISO = time.Now().UTC().Format(time.RFC3339)
	}

	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, c := range s.memory.DirectoryCategories {
			if c.UniversityID == cat.UniversityID && strings.EqualFold(c.Name, cat.Name) {
				return ErrHelpDirectoryCategoryExists
			}
		}
		s.memory.DirectoryCategories[cat.ID] = *cat
		return nil
	}

	_, err := s.db.Exec(`INSERT INTO help_directory_categories (id, university_id, name, created_at_iso)
		VALUES ($1, $2, $3, $4)`, cat.ID, cat.UniversityID, cat.Name, cat.CreatedAtISO)
	if err != nil {
		if isUniqueConstraintError(err, "idx_help_dir_cat_univ_name") || isUniqueConstraintError(err, "help_directory_categories_pkey") {
			return ErrHelpDirectoryCategoryExists
		}
		return err
	}
	return nil
}

// UpdateHelpDirectoryCategory mengubah nama kategori direktori dan memperbarui item direktori yang menggunakannya.
func (s *Store) UpdateHelpDirectoryCategory(id, newName string, allowedUniversityID string, isSuperAdmin bool) (*models.HelpDirectoryCategory, error) {
	newName = strings.TrimSpace(newName)

	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		cat, exists := s.memory.DirectoryCategories[id]
		if !exists {
			return nil, ErrHelpDirectoryCategoryNotFound
		}
		if !isSuperAdmin && cat.UniversityID != allowedUniversityID {
			return nil, ErrHelpDirectoryCategoryNotFound
		}
		for _, c := range s.memory.DirectoryCategories {
			if c.ID != id && c.UniversityID == cat.UniversityID && strings.EqualFold(c.Name, newName) {
				return nil, ErrHelpDirectoryCategoryExists
			}
		}
		oldName := cat.Name
		cat.Name = newName
		s.memory.DirectoryCategories[id] = cat
		// Cascading update ke item direktori
		for i := range s.memory.Directory {
			if strings.EqualFold(s.memory.Directory[i].Category, oldName) {
				if cat.UniversityID == "" || s.memory.Directory[i].UniversityID == cat.UniversityID {
					s.memory.Directory[i].Category = newName
				}
			}
		}
		return &cat, nil
	}

	cat, err := s.GetHelpDirectoryCategoryByID(id)
	if err != nil {
		return nil, err
	}
	if !isSuperAdmin && cat.UniversityID != allowedUniversityID {
		return nil, ErrHelpDirectoryCategoryNotFound
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`UPDATE help_directory_categories SET name = $1 WHERE id = $2`, newName, id)
	if err != nil {
		if isUniqueConstraintError(err, "idx_help_dir_cat_univ_name") {
			return nil, ErrHelpDirectoryCategoryExists
		}
		return nil, err
	}

	// Update items yang memakai kategori ini
	if cat.UniversityID == "" {
		_, err = tx.Exec(`UPDATE help_directory SET category = $1 WHERE LOWER(category) = LOWER($2)`, newName, cat.Name)
	} else {
		_, err = tx.Exec(`UPDATE help_directory SET category = $1 WHERE LOWER(category) = LOWER($2) AND university_id = $3`, newName, cat.Name, cat.UniversityID)
	}
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	cat.Name = newName
	return cat, nil
}

// DeleteHelpDirectoryCategory menghapus kategori direktori jika belum dipakai oleh entri layanan bantuan.
func (s *Store) DeleteHelpDirectoryCategory(id string, allowedUniversityID string, isSuperAdmin bool) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		cat, exists := s.memory.DirectoryCategories[id]
		if !exists {
			return ErrHelpDirectoryCategoryNotFound
		}
		if !isSuperAdmin && cat.UniversityID != allowedUniversityID {
			return ErrHelpDirectoryCategoryNotFound
		}
		// Cek apakah dipakai
		for _, item := range s.memory.Directory {
			if strings.EqualFold(item.Category, cat.Name) {
				if cat.UniversityID == "" || item.UniversityID == cat.UniversityID {
					return ErrHelpDirectoryCategoryInUse
				}
			}
		}
		delete(s.memory.DirectoryCategories, id)
		return nil
	}

	cat, err := s.GetHelpDirectoryCategoryByID(id)
	if err != nil {
		return err
	}
	if !isSuperAdmin && cat.UniversityID != allowedUniversityID {
		return ErrHelpDirectoryCategoryNotFound
	}

	// Cek apakah sedang digunakan
	var inUse bool
	if cat.UniversityID == "" {
		_ = s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM help_directory WHERE LOWER(category) = LOWER($1))`, cat.Name).Scan(&inUse)
	} else {
		_ = s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM help_directory WHERE LOWER(category) = LOWER($1) AND university_id = $2)`, cat.Name, cat.UniversityID).Scan(&inUse)
	}
	if inUse {
		return ErrHelpDirectoryCategoryInUse
	}

	_, err = s.db.Exec(`DELETE FROM help_directory_categories WHERE id = $1`, id)
	return err
}

// ListIncidentCategories mengembalikan seluruh kategori pelaporan kasus.
func (s *Store) ListIncidentCategories() ([]models.IncidentCategory, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		res := make([]models.IncidentCategory, 0, len(s.memory.IncidentCategories))
		for _, cat := range s.memory.IncidentCategories {
			res = append(res, cat)
		}
		sort.Slice(res, func(i, j int) bool {
			return strings.ToLower(res[i].Name) < strings.ToLower(res[j].Name)
		})
		return res, nil
	}

	rows, err := s.db.Query(`SELECT id, name, COALESCE(description, ''), created_at_iso
		FROM incident_categories ORDER BY LOWER(name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make([]models.IncidentCategory, 0)
	for rows.Next() {
		var cat models.IncidentCategory
		if err := rows.Scan(&cat.ID, &cat.Name, &cat.Description, &cat.CreatedAtISO); err != nil {
			return nil, err
		}
		res = append(res, cat)
	}
	return res, rows.Err()
}

// GetIncidentCategoryByID mengambil detail satu kategori pelaporan berdasarkan ID.
func (s *Store) GetIncidentCategoryByID(id string) (*models.IncidentCategory, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for _, cat := range s.memory.IncidentCategories {
			if cat.ID == id {
				cp := cat
				return &cp, nil
			}
		}
		return nil, ErrIncidentCategoryNotFound
	}

	var cat models.IncidentCategory
	err := s.db.QueryRow(`SELECT id, name, COALESCE(description, ''), created_at_iso
		FROM incident_categories WHERE id = $1`, id).
		Scan(&cat.ID, &cat.Name, &cat.Description, &cat.CreatedAtISO)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrIncidentCategoryNotFound
		}
		return nil, err
	}
	return &cat, nil
}

// CreateIncidentCategory menambahkan kategori pelaporan baru (Super Admin).
func (s *Store) CreateIncidentCategory(cat *models.IncidentCategory) error {
	cat.Name = strings.TrimSpace(cat.Name)
	cat.Description = strings.TrimSpace(cat.Description)
	if cat.ID == "" {
		cat.ID = security.GenerateID("inc")
	}
	if cat.CreatedAtISO == "" {
		cat.CreatedAtISO = time.Now().UTC().Format(time.RFC3339)
	}

	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, c := range s.memory.IncidentCategories {
			if strings.EqualFold(c.Name, cat.Name) {
				return ErrIncidentCategoryExists
			}
		}
		s.memory.IncidentCategories[cat.ID] = *cat
		return nil
	}

	_, err := s.db.Exec(`INSERT INTO incident_categories (id, name, description, created_at_iso)
		VALUES ($1, $2, $3, $4)`, cat.ID, cat.Name, cat.Description, cat.CreatedAtISO)
	if err != nil {
		if isUniqueConstraintError(err, "incident_categories_name_key") || isUniqueConstraintError(err, "idx_incident_categories_name_lower") || isUniqueConstraintError(err, "incident_categories_pkey") {
			return ErrIncidentCategoryExists
		}
		return err
	}
	return nil
}

// UpdateIncidentCategory memperbarui nama dan deskripsi kategori pelaporan serta meng-update laporan kasus terkait.
func (s *Store) UpdateIncidentCategory(id, newName, newDesc string) (*models.IncidentCategory, error) {
	newName = strings.TrimSpace(newName)
	newDesc = strings.TrimSpace(newDesc)

	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		cat, exists := s.memory.IncidentCategories[id]
		if !exists {
			return nil, ErrIncidentCategoryNotFound
		}
		for _, c := range s.memory.IncidentCategories {
			if c.ID != id && strings.EqualFold(c.Name, newName) {
				return nil, ErrIncidentCategoryExists
			}
		}
		oldName := cat.Name
		cat.Name = newName
		if newDesc != "" {
			cat.Description = newDesc
		}
		s.memory.IncidentCategories[id] = cat
		// Cascading update ke laporan
		for code, report := range s.memory.Reports {
			if strings.EqualFold(report.IncidentCategory, oldName) {
				report.IncidentCategory = newName
				s.memory.Reports[code] = report
			}
		}
		return &cat, nil
	}

	cat, err := s.GetIncidentCategoryByID(id)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if newDesc != "" {
		_, err = tx.Exec(`UPDATE incident_categories SET name = $1, description = $2 WHERE id = $3`, newName, newDesc, id)
	} else {
		_, err = tx.Exec(`UPDATE incident_categories SET name = $1 WHERE id = $2`, newName, id)
	}
	if err != nil {
		if isUniqueConstraintError(err, "incident_categories_name_key") || isUniqueConstraintError(err, "idx_incident_categories_name_lower") {
			return nil, ErrIncidentCategoryExists
		}
		return nil, err
	}

	// Update laporan yang memakai kategori ini
	_, err = tx.Exec(`UPDATE reports SET incident_category = $1 WHERE LOWER(incident_category) = LOWER($2)`, newName, cat.Name)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	cat.Name = newName
	if newDesc != "" {
		cat.Description = newDesc
	}
	return cat, nil
}

// DeleteIncidentCategory menghapus kategori pelaporan jika belum dipakai oleh laporan apapun.
func (s *Store) DeleteIncidentCategory(id string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		cat, exists := s.memory.IncidentCategories[id]
		if !exists {
			return ErrIncidentCategoryNotFound
		}
		for _, r := range s.memory.Reports {
			if strings.EqualFold(r.IncidentCategory, cat.Name) {
				return ErrIncidentCategoryInUse
			}
		}
		delete(s.memory.IncidentCategories, id)
		return nil
	}

	cat, err := s.GetIncidentCategoryByID(id)
	if err != nil {
		return err
	}

	var inUse bool
	_ = s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM reports WHERE LOWER(incident_category) = LOWER($1))`, cat.Name).Scan(&inUse)
	if inUse {
		return ErrIncidentCategoryInUse
	}

	_, err = s.db.Exec(`DELETE FROM incident_categories WHERE id = $1`, id)
	return err
}

// GetCampusLocations mengembalikan daftar lokasi kejadian kampus (opsional difilter berdasarkan university_id).
func (s *Store) GetCampusLocations(universityID string) ([]models.CampusLocation, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		res := make([]models.CampusLocation, 0)
		for _, loc := range s.memory.Locations {
			if universityID != "" && loc.UniversityID != universityID {
				continue
			}
			res = append(res, loc)
		}
		sort.Slice(res, func(i, j int) bool {
			return strings.ToLower(res[i].Name) < strings.ToLower(res[j].Name)
		})
		return res, nil
	}

	query := `SELECT id, university_id, name, latitude, longitude, COALESCE(radius, 0), description, created_at_iso FROM campus_locations`
	var args []interface{}
	if universityID != "" {
		query += ` WHERE university_id = $1`
		args = append(args, universityID)
	}
	query += ` ORDER BY name ASC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make([]models.CampusLocation, 0)
	for rows.Next() {
		var loc models.CampusLocation
		var desc sql.NullString
		if err := rows.Scan(&loc.ID, &loc.UniversityID, &loc.Name, &loc.Latitude, &loc.Longitude, &loc.Radius, &desc, &loc.CreatedAtISO); err != nil {
			return nil, err
		}
		loc.Description = desc.String
		res = append(res, loc)
	}
	return res, rows.Err()
}

// GetCampusLocationByID mengambil satu lokasi kejadian berdasarkan ID.
func (s *Store) GetCampusLocationByID(id string) (*models.CampusLocation, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		loc, ok := s.memory.Locations[id]
		if !ok {
			return nil, ErrCampusLocationNotFound
		}
		return &loc, nil
	}

	var loc models.CampusLocation
	var desc sql.NullString
	err := s.db.QueryRow(`SELECT id, university_id, name, latitude, longitude, COALESCE(radius, 0), description, created_at_iso FROM campus_locations WHERE id = $1`, id).
		Scan(&loc.ID, &loc.UniversityID, &loc.Name, &loc.Latitude, &loc.Longitude, &loc.Radius, &desc, &loc.CreatedAtISO)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrCampusLocationNotFound
		}
		return nil, err
	}
	loc.Description = desc.String
	return &loc, nil
}

// CreateCampusLocation menambahkan titik lokasi kejadian kampus baru.
func (s *Store) CreateCampusLocation(loc *models.CampusLocation) error {
	if loc.UniversityID == "" {
		return ErrUniversityNotFound
	}
	if loc.ID == "" {
		loc.ID = security.GenerateID("loc")
	}
	if loc.CreatedAtISO == "" {
		loc.CreatedAtISO = time.Now().UTC().Format(time.RFC3339)
	}
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.memory.Locations[loc.ID] = *loc
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO campus_locations (id, university_id, name, latitude, longitude, radius, description, created_at_iso)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		loc.ID, loc.UniversityID, loc.Name, loc.Latitude, loc.Longitude, loc.Radius, loc.Description, loc.CreatedAtISO)
	return err
}

// UpdateCampusLocation memperbarui lokasi kejadian kampus (Super Admin).
func (s *Store) UpdateCampusLocation(loc *models.CampusLocation) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		existing, ok := s.memory.Locations[loc.ID]
		if !ok {
			return ErrCampusLocationNotFound
		}
		if loc.CreatedAtISO == "" {
			loc.CreatedAtISO = existing.CreatedAtISO
		}
		s.memory.Locations[loc.ID] = *loc
		return nil
	}
	result, err := s.db.Exec(`UPDATE campus_locations SET university_id=$1, name=$2, latitude=$3, longitude=$4, radius=$5, description=$6 WHERE id=$7`,
		loc.UniversityID, loc.Name, loc.Latitude, loc.Longitude, loc.Radius, loc.Description, loc.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrCampusLocationNotFound
	}
	return nil
}

// UpdateCampusLocationForUniversity memperbarui lokasi kejadian milik universitas tertentu (Admin Universitas).
func (s *Store) UpdateCampusLocationForUniversity(loc *models.CampusLocation, universityID string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		existing, ok := s.memory.Locations[loc.ID]
		if !ok || existing.UniversityID != universityID {
			return ErrCampusLocationNotFound
		}
		loc.UniversityID = universityID
		if loc.CreatedAtISO == "" {
			loc.CreatedAtISO = existing.CreatedAtISO
		}
		s.memory.Locations[loc.ID] = *loc
		return nil
	}
	result, err := s.db.Exec(`UPDATE campus_locations SET name=$1, latitude=$2, longitude=$3, radius=$4, description=$5 WHERE id=$6 AND university_id=$7`,
		loc.Name, loc.Latitude, loc.Longitude, loc.Radius, loc.Description, loc.ID, universityID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrCampusLocationNotFound
	}
	loc.UniversityID = universityID
	return nil
}

// DeleteCampusLocation menghapus lokasi kejadian kampus (Super Admin).
func (s *Store) DeleteCampusLocation(id string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, ok := s.memory.Locations[id]; !ok {
			return ErrCampusLocationNotFound
		}
		delete(s.memory.Locations, id)
		return nil
	}
	result, err := s.db.Exec(`DELETE FROM campus_locations WHERE id=$1`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrCampusLocationNotFound
	}
	return nil
}

// DeleteCampusLocationForUniversity menghapus lokasi kejadian milik universitas tertentu (Admin Universitas).
func (s *Store) DeleteCampusLocationForUniversity(id, universityID string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		existing, ok := s.memory.Locations[id]
		if !ok || existing.UniversityID != universityID {
			return ErrCampusLocationNotFound
		}
		delete(s.memory.Locations, id)
		return nil
	}
	result, err := s.db.Exec(`DELETE FROM campus_locations WHERE id=$1 AND university_id=$2`, id, universityID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrCampusLocationNotFound
	}
	return nil
}

// GetAllReports mengembalikan seluruh laporan untuk Admin Satgas / Super Admin dengan filter opsional
func (s *Store) GetAllReports(status, priority, category, universityID, search string) ([]models.Report, error) {
	searchLower := strings.ToLower(strings.TrimSpace(search))
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		var res []models.Report
		for _, r := range s.memory.Reports {
			if universityID != "" && r.UniversityID != universityID {
				continue
			}
			if status != "" && !strings.EqualFold(r.Status, status) {
				continue
			}
			if priority != "" && !strings.EqualFold(r.PriorityLevel, priority) {
				continue
			}
			if category != "" && !strings.EqualFold(r.IncidentCategory, category) {
				continue
			}
			if searchLower != "" {
				matchesCode := strings.Contains(strings.ToLower(r.CaseCode), searchLower)
				matchesDesc := strings.Contains(strings.ToLower(r.Description), searchLower)
				matchesCat := strings.Contains(strings.ToLower(r.IncidentCategory), searchLower)
				if !matchesCode && !matchesDesc && !matchesCat {
					continue
				}
			}
			res = append(res, r)
		}
		return res, nil
	}

	query := `SELECT id, case_code, university_id, location_id, reporter_type, witness_relation, privacy_mode,
		contact_name, contact_channel, incident_category, incident_time_range, time_of_day_band, campus_area, location_detail,
		perpetrator_relation, description, immediate_threat, power_imbalance, repeat_abuse, vulnerable_victim,
		risk_score, priority_level, status, verification_status, external_consent, consent_scope, created_at_iso, updated_at_iso
		FROM reports WHERE 1=1`
	var args []interface{}
	idx := 1
	if universityID != "" {
		query += fmt.Sprintf(" AND university_id = $%d", idx)
		args = append(args, universityID)
		idx++
	}

	if status != "" {
		query += fmt.Sprintf(" AND LOWER(status) = LOWER($%d)", idx)
		args = append(args, status)
		idx++
	}
	if priority != "" {
		query += fmt.Sprintf(" AND LOWER(priority_level) = LOWER($%d)", idx)
		args = append(args, priority)
		idx++
	}
	if category != "" {
		query += fmt.Sprintf(" AND LOWER(incident_category) = LOWER($%d)", idx)
		args = append(args, category)
		idx++
	}
	if searchLower != "" {
		query += fmt.Sprintf(" AND (case_code ILIKE $%d OR description ILIKE $%d OR incident_category ILIKE $%d)", idx, idx, idx)
		args = append(args, "%"+searchLower+"%")
		idx++
	}

	query += ` ORDER BY
		CASE
			WHEN priority_level = 'Darurat / Kritis' THEN 1
			WHEN priority_level = 'Tinggi' THEN 2
			WHEN priority_level = 'Sedang' THEN 3
			ELSE 4
		END, created_at_iso DESC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []models.Report
	for rows.Next() {
		var r models.Report
		var locationID, contactName, contactChannel, witnessRel, timeBand, locDetail, perpRel, verStatus, consentScope sql.NullString
		err := rows.Scan(&r.ID, &r.CaseCode, &r.UniversityID, &locationID, &r.ReporterType, &witnessRel, &r.PrivacyMode,
			&contactName, &contactChannel, &r.IncidentCategory, &r.IncidentTimeRange, &timeBand, &r.CampusArea, &locDetail,
			&perpRel, &r.Description, &r.ImmediateThreat, &r.PowerImbalance, &r.RepeatAbuse, &r.VulnerableVictim,
			&r.RiskScore, &r.PriorityLevel, &r.Status, &verStatus, &r.ExternalConsent, &consentScope, &r.CreatedAtISO, &r.UpdatedAtISO)
		if err == nil {
			r.LocationID = locationID.String
			r.WitnessRelation = witnessRel.String
			r.ContactName = contactName.String
			r.ContactChannel = contactChannel.String
			r.TimeOfDayBand = timeBand.String
			r.LocationDetail = locDetail.String
			r.PerpetratorRelation = perpRel.String
			r.VerificationStatus = verStatus.String
			r.ConsentScope = consentScope.String
			res = append(res, r)
		}
	}
	return res, nil
}

// GetReportsPaginated mengembalikan laporan dengan dukungan paginasi dan pencarian kata kunci
func (s *Store) GetReportsPaginated(status, priority, category, universityID, search string, page, limit int) ([]models.Report, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		var filtered []models.Report
		searchLower := strings.ToLower(strings.TrimSpace(search))
		for _, r := range s.memory.Reports {
			if universityID != "" && r.UniversityID != universityID {
				continue
			}
			if status != "" && !strings.EqualFold(r.Status, status) {
				continue
			}
			if priority != "" && !strings.EqualFold(r.PriorityLevel, priority) {
				continue
			}
			if category != "" && !strings.EqualFold(r.IncidentCategory, category) {
				continue
			}
			if searchLower != "" {
				matchesCode := strings.Contains(strings.ToLower(r.CaseCode), searchLower)
				matchesDesc := strings.Contains(strings.ToLower(r.Description), searchLower)
				matchesCat := strings.Contains(strings.ToLower(r.IncidentCategory), searchLower)
				if !matchesCode && !matchesDesc && !matchesCat {
					continue
				}
			}
			filtered = append(filtered, r)
		}

		total := len(filtered)
		offset := (page - 1) * limit
		if offset >= total {
			return []models.Report{}, total, nil
		}
		end := offset + limit
		if end > total {
			end = total
		}
		return filtered[offset:end], total, nil
	}

	whereClause := " WHERE 1=1"
	var args []interface{}
	idx := 1
	if universityID != "" {
		whereClause += fmt.Sprintf(" AND university_id = $%d", idx)
		args = append(args, universityID)
		idx++
	}
	if status != "" {
		whereClause += fmt.Sprintf(" AND LOWER(status) = LOWER($%d)", idx)
		args = append(args, status)
		idx++
	}
	if priority != "" {
		whereClause += fmt.Sprintf(" AND LOWER(priority_level) = LOWER($%d)", idx)
		args = append(args, priority)
		idx++
	}
	if category != "" {
		whereClause += fmt.Sprintf(" AND LOWER(incident_category) = LOWER($%d)", idx)
		args = append(args, category)
		idx++
	}
	if searchStr := strings.TrimSpace(search); searchStr != "" {
		pattern := "%" + searchStr + "%"
		whereClause += fmt.Sprintf(" AND (case_code ILIKE $%d OR description ILIKE $%d OR incident_category ILIKE $%d)", idx, idx, idx)
		args = append(args, pattern)
		idx++
	}

	// Hitung total item
	countQuery := "SELECT COUNT(*) FROM reports" + whereClause
	var total int
	if err := s.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `SELECT id, case_code, university_id, location_id, reporter_type, witness_relation, privacy_mode,
		contact_name, contact_channel, incident_category, incident_time_range, time_of_day_band, campus_area, location_detail,
		perpetrator_relation, description, immediate_threat, power_imbalance, repeat_abuse, vulnerable_victim,
		risk_score, priority_level, status, verification_status, external_consent, consent_scope, created_at_iso, updated_at_iso
		FROM reports` + whereClause + ` ORDER BY
		CASE
			WHEN priority_level = 'Darurat / Kritis' THEN 1
			WHEN priority_level = 'Tinggi' THEN 2
			WHEN priority_level = 'Sedang' THEN 3
			ELSE 4
		END, created_at_iso DESC`

	offset := (page - 1) * limit
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", idx, idx+1)
	args = append(args, limit, offset)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var res []models.Report
	for rows.Next() {
		var r models.Report
		var locationID, contactName, contactChannel, witnessRel, timeBand, locDetail, perpRel, verStatus, consentScope sql.NullString
		err := rows.Scan(&r.ID, &r.CaseCode, &r.UniversityID, &locationID, &r.ReporterType, &witnessRel, &r.PrivacyMode,
			&contactName, &contactChannel, &r.IncidentCategory, &r.IncidentTimeRange, &timeBand, &r.CampusArea, &locDetail,
			&perpRel, &r.Description, &r.ImmediateThreat, &r.PowerImbalance, &r.RepeatAbuse, &r.VulnerableVictim,
			&r.RiskScore, &r.PriorityLevel, &r.Status, &verStatus, &r.ExternalConsent, &consentScope, &r.CreatedAtISO, &r.UpdatedAtISO)
		if err == nil {
			r.LocationID = locationID.String
			r.WitnessRelation = witnessRel.String
			r.ContactName = contactName.String
			r.ContactChannel = contactChannel.String
			r.TimeOfDayBand = timeBand.String
			r.LocationDetail = locDetail.String
			r.PerpetratorRelation = perpRel.String
			r.VerificationStatus = verStatus.String
			r.ConsentScope = consentScope.String
			res = append(res, r)
		}
	}
	return res, total, nil
}

// UpdateReportStatus memperbarui tahapan penanganan kasus dan mencatat riwayat tindakan
func (s *Store) UpdateReportStatus(caseCode, newStatus, publicNote, updatedBy, verificationStatus string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		r, ok := s.memory.Reports[caseCode]
		if !ok {
			return errors.New("laporan tidak ditemukan")
		}
		if newStatus != "" {
			r.Status = newStatus
		}
		if verificationStatus != "" {
			r.VerificationStatus = verificationStatus
		}
		r.UpdatedAtISO = now
		r.StatusHistory = append(r.StatusHistory, models.StatusHistoryItem{
			ID:           security.GenerateID("hst"),
			CaseCode:     caseCode,
			Status:       r.Status,
			PublicNote:   publicNote,
			UpdatedBy:    updatedBy,
			UpdatedAtISO: now,
		})
		s.memory.Reports[caseCode] = r
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if verificationStatus != "" && newStatus != "" {
		_, err = tx.Exec(`UPDATE reports SET status = $1, verification_status = $2, updated_at_iso = $3 WHERE case_code = $4`,
			newStatus, verificationStatus, now, caseCode)
	} else if newStatus != "" {
		_, err = tx.Exec(`UPDATE reports SET status = $1, updated_at_iso = $2 WHERE case_code = $3`,
			newStatus, now, caseCode)
	} else if verificationStatus != "" {
		_, err = tx.Exec(`UPDATE reports SET verification_status = $1, updated_at_iso = $2 WHERE case_code = $3`,
			verificationStatus, now, caseCode)
	}
	if err != nil {
		return err
	}

	if newStatus != "" || publicNote != "" {
		shID := security.GenerateID("hst")
		currentStatus := newStatus
		if currentStatus == "" {
			_ = tx.QueryRow(`SELECT status FROM reports WHERE case_code = $1`, caseCode).Scan(&currentStatus)
		}
		_, err = tx.Exec(`INSERT INTO status_histories (id, case_code, status, public_note, updated_by, updated_at_iso) VALUES ($1,$2,$3,$4,$5,$6)`,
			shID, caseCode, currentStatus, publicNote, updatedBy, now)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// AddInternalNote menambahkan catatan rahasia internal Satgas
func (s *Store) AddInternalNote(note *models.InternalNote) error {
	note.CreatedAtISO = time.Now().UTC().Format(time.RFC3339)
	if note.ID == "" {
		note.ID = security.GenerateID("not")
	}
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.memory.InternalNotes[note.CaseCode] = append(s.memory.InternalNotes[note.CaseCode], *note)
		if note.VerificationFlag != "" {
			if r, ok := s.memory.Reports[note.CaseCode]; ok {
				r.VerificationStatus = note.VerificationFlag
				r.UpdatedAtISO = note.CreatedAtISO
				s.memory.Reports[note.CaseCode] = r
			}
		}
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`INSERT INTO internal_notes (id, case_code, author_name, note, verification_flag, created_at_iso) VALUES ($1,$2,$3,$4,$5,$6)`,
		note.ID, note.CaseCode, note.AuthorName, note.Note, note.VerificationFlag, note.CreatedAtISO)
	if err != nil {
		return err
	}

	if note.VerificationFlag != "" {
		_, err = tx.Exec(`UPDATE reports SET verification_status = $1, updated_at_iso = $2 WHERE case_code = $3`,
			note.VerificationFlag, note.CreatedAtISO, note.CaseCode)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetInternalNotes mengambil daftar catatan internal kasus
func (s *Store) GetInternalNotes(caseCode string) ([]models.InternalNote, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		notes := s.memory.InternalNotes[caseCode]
		if notes == nil {
			return []models.InternalNote{}, nil
		}
		return notes, nil
	}

	rows, err := s.db.Query(`SELECT id, case_code, author_name, note, verification_flag, created_at_iso FROM internal_notes WHERE case_code = $1 ORDER BY created_at_iso ASC`, caseCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []models.InternalNote
	for rows.Next() {
		var n models.InternalNote
		var flag sql.NullString
		if err := rows.Scan(&n.ID, &n.CaseCode, &n.AuthorName, &n.Note, &flag, &n.CreatedAtISO); err == nil {
			n.VerificationFlag = flag.String
			res = append(res, n)
		}
	}
	return res, nil
}

// GetAllUsers mengembalikan seluruh akun pengguna untuk panel Super Admin
func (s *Store) GetAllUsers() ([]models.User, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		var res []models.User
		for _, u := range s.memory.Users {
			uClean := u
			uClean.PasswordHash = ""
			res = append(res, uClean)
		}
		return res, nil
	}

	rows, err := s.db.Query(`SELECT id, username, display_name, email, phone, role, unit, location_id, university_id, is_active, disguised_notification, history_lock_pin_set, created_at_iso FROM users ORDER BY created_at_iso DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []models.User
	for rows.Next() {
		var u models.User
		var email, phone, unit, locationID, universityID sql.NullString
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &email, &phone, &u.Role, &unit, &locationID, &universityID,
			&u.IsActive, &u.DisguisedNotification, &u.HistoryLockPINSet, &u.CreatedAt); err == nil {
			u.Email = email.String
			u.Phone = phone.String
			u.Unit = unit.String
			u.LocationID = locationID.String
			u.UniversityID = universityID.String
			res = append(res, u)
		}
	}
	return res, nil
}

func (s *Store) GetSatgasForUniversity(universityID string) ([]models.User, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		var result []models.User
		for _, user := range s.memory.Users {
			if user.Role != models.RoleSatgas || user.UniversityID != universityID {
				continue
			}
			user.PasswordHash = ""
			result = append(result, user)
		}
		return result, nil
	}

	rows, err := s.db.Query(`SELECT id, username, display_name, email, phone, role, unit, location_id, university_id, is_active, disguised_notification, history_lock_pin_set, created_at_iso
		FROM users WHERE role = $1 AND university_id = $2 ORDER BY created_at_iso DESC`,
		models.RoleSatgas, universityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []models.User
	for rows.Next() {
		var user models.User
		var email, phone, unit, locationID, dbUniversityID sql.NullString
		if err := rows.Scan(&user.ID, &user.Username, &user.DisplayName, &email, &phone, &user.Role,
			&unit, &locationID, &dbUniversityID, &user.IsActive, &user.DisguisedNotification, &user.HistoryLockPINSet, &user.CreatedAt); err != nil {
			return nil, err
		}
		user.Email = email.String
		user.Phone = phone.String
		user.Unit = unit.String
		user.LocationID = locationID.String
		user.UniversityID = dbUniversityID.String
		result = append(result, user)
	}
	return result, rows.Err()
}

func (s *Store) UpdateSatgasForUniversity(user *models.User, universityID string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for username, existing := range s.memory.Users {
			if existing.ID == user.ID && existing.Role == models.RoleSatgas && existing.UniversityID == universityID {
				existing.DisplayName = user.DisplayName
				existing.Email = user.Email
				existing.Phone = user.Phone
				existing.Unit = user.Unit
				existing.LocationID = user.LocationID
				s.memory.Users[username] = existing
				return nil
			}
		}
		return sql.ErrNoRows
	}
	result, err := s.db.Exec(`UPDATE users SET display_name=$1, email=$2, phone=$3, unit=$4, location_id=$5
		WHERE id=$6 AND role=$7 AND university_id=$8`,
		user.DisplayName, nullableString(user.Email), nullableString(user.Phone), nullableString(user.Unit), nullableString(user.LocationID),
		user.ID, models.RoleSatgas, universityID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	user.UniversityID = universityID
	user.Role = models.RoleSatgas
	return nil
}

func (s *Store) ToggleSatgasForUniversity(userID, universityID string) (bool, error) {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for username, user := range s.memory.Users {
			if user.ID == userID && user.Role == models.RoleSatgas && user.UniversityID == universityID {
				user.IsActive = !user.IsActive
				s.memory.Users[username] = user
				return user.IsActive, nil
			}
		}
		return false, sql.ErrNoRows
	}
	var isActive bool
	err := s.db.QueryRow(`UPDATE users SET is_active = NOT is_active
		WHERE id=$1 AND role=$2 AND university_id=$3 RETURNING is_active`,
		userID, models.RoleSatgas, universityID).Scan(&isActive)
	return isActive, err
}

// ToggleUserActive mengubah status aktif pengguna (Satgas atau Admin Universitas)
func (s *Store) ToggleUserActive(userID string) (bool, error) {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for uname, u := range s.memory.Users {
			if u.ID == userID {
				if u.Role == models.RoleAdmin {
					activeAdminCount := 0
					for _, other := range s.memory.Users {
						if other.Role == models.RoleAdmin && other.UniversityID == u.UniversityID && other.IsActive {
							activeAdminCount++
						}
					}
					if u.IsActive {
						// Jika sedang aktif dan ingin dinonaktifkan: minimal harus ada 1 admin aktif yang tersisa
						if activeAdminCount <= 1 {
							return false, ErrUniversityAdminReplacementRequired
						}
					} else {
						// Jika sedang nonaktif dan ingin diaktifkan kembali: maksimal 2 admin aktif
						if activeAdminCount >= 2 {
							return false, ErrUniversityAdminAlreadyAssigned
						}
					}
				}
				u.IsActive = !u.IsActive
				s.memory.Users[uname] = u
				return u.IsActive, nil
			}
		}
		return false, errors.New("pengguna tidak ditemukan")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var role string
	var isActive bool
	var universityID sql.NullString
	err = tx.QueryRow(`SELECT role, is_active, university_id FROM users WHERE id = $1 FOR UPDATE`, userID).
		Scan(&role, &isActive, &universityID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, errors.New("pengguna tidak ditemukan")
		}
		return false, err
	}

	if role == models.RoleAdmin {
		univID := ""
		if universityID.Valid {
			univID = universityID.String
		}
		var activeAdminCount int
		err = tx.QueryRow(`SELECT COUNT(*) FROM users WHERE role = $1 AND university_id = $2 AND is_active = TRUE`,
			models.RoleAdmin, univID).Scan(&activeAdminCount)
		if err != nil {
			return false, err
		}

		if isActive {
			// Ingin dinonaktifkan: minimal harus ada 1 admin aktif yang tetap ada
			if activeAdminCount <= 1 {
				return false, ErrUniversityAdminReplacementRequired
			}
		} else {
			// Ingin diaktifkan kembali: maksimal 2 admin aktif
			if activeAdminCount >= 2 {
				return false, ErrUniversityAdminAlreadyAssigned
			}
		}
	}

	newStatus := !isActive
	_, err = tx.Exec(`UPDATE users SET is_active = $1 WHERE id = $2`, newStatus, userID)
	if err != nil {
		return false, err
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}
	return newStatus, nil
}

// GetAdminStats menghitung statistik global untuk Super Admin tanpa memuat data pribadi (Zero PII).
func (s *Store) GetAdminStats() (map[string]interface{}, error) {
	return s.getStatsByUniversity("")
}

// GetUniversityStats menghitung statistik hanya untuk universitas tertentu.
func (s *Store) GetUniversityStats(universityID string) (map[string]interface{}, error) {
	return s.getStatsByUniversity(universityID)
}

func (s *Store) getStatsByUniversity(universityID string) (map[string]interface{}, error) {
	stats := map[string]interface{}{
		"total_reports":          0,
		"status_distribution":    map[string]int{},
		"priority_distribution":  map[string]int{},
		"category_distribution":  map[string]int{},
		"immediate_threat_count": 0,
		"total_satgas_users":     0,
	}

	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		total := 0
		for _, report := range s.memory.Reports {
			if universityID == "" || report.UniversityID == universityID {
				total++
			}
		}
		stats["total_reports"] = total
		stMap := make(map[string]int)
		prMap := make(map[string]int)
		catMap := make(map[string]int)
		threatCount := 0

		for _, r := range s.memory.Reports {
			if universityID != "" && r.UniversityID != universityID {
				continue
			}
			stMap[r.Status]++
			prMap[r.PriorityLevel]++
			catMap[r.IncidentCategory]++
			if r.ImmediateThreat {
				threatCount++
			}
		}
		stats["status_distribution"] = stMap
		stats["priority_distribution"] = prMap
		stats["category_distribution"] = catMap
		stats["immediate_threat_count"] = threatCount

		satgasCount := 0
		for _, u := range s.memory.Users {
			if universityID == "" {
				if u.Role == models.RoleSatgas || u.Role == models.RoleSuperAdmin {
					satgasCount++
				}
				continue
			}
			if u.Role == models.RoleSatgas && u.IsActive && u.UniversityID == universityID {
				satgasCount++
			}
		}
		stats["total_satgas_users"] = satgasCount
		return stats, nil
	}

	var total int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM reports WHERE ($1 = '' OR university_id = $1)`, universityID).Scan(&total)
	stats["total_reports"] = total

	var threatCount int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM reports WHERE immediate_threat = true AND ($1 = '' OR university_id = $1)`, universityID).Scan(&threatCount)
	stats["immediate_threat_count"] = threatCount

	var satgasCount int
	if universityID == "" {
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role IN ('satgas', 'super_admin') AND is_active = true`).Scan(&satgasCount)
	} else {
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'satgas' AND university_id = $1 AND is_active = true`, universityID).Scan(&satgasCount)
	}
	stats["total_satgas_users"] = satgasCount

	// Status distribution
	stMap := make(map[string]int)
	if rows, err := s.db.Query(`SELECT status, COUNT(*) FROM reports WHERE ($1 = '' OR university_id = $1) GROUP BY status`, universityID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var st string
			var c int
			if rows.Scan(&st, &c) == nil {
				stMap[st] = c
			}
		}
	}
	stats["status_distribution"] = stMap

	// Priority distribution
	prMap := make(map[string]int)
	if rows, err := s.db.Query(`SELECT priority_level, COUNT(*) FROM reports WHERE ($1 = '' OR university_id = $1) GROUP BY priority_level`, universityID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var pr string
			var c int
			if rows.Scan(&pr, &c) == nil {
				prMap[pr] = c
			}
		}
	}
	stats["priority_distribution"] = prMap

	// Category distribution
	catMap := make(map[string]int)
	if rows, err := s.db.Query(`SELECT incident_category, COUNT(*) FROM reports WHERE ($1 = '' OR university_id = $1) GROUP BY incident_category`, universityID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var cat string
			var c int
			if rows.Scan(&cat, &c) == nil {
				catMap[cat] = c
			}
		}
	}
	stats["category_distribution"] = catMap

	return stats, nil
}

// DeleteReport menghapus laporan beserta seluruh bukti dan riwayatnya (Hak Hapus Korban)
func (s *Store) DeleteReport(caseCode string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, ok := s.memory.Reports[caseCode]; !ok {
			return errors.New("laporan tidak ditemukan")
		}
		delete(s.memory.Reports, caseCode)
		delete(s.memory.InternalNotes, caseCode)
		delete(s.memory.ChatMessages, caseCode)
		delete(s.memory.EvidenceFiles, caseCode)
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, _ = tx.Exec(`DELETE FROM evidence_files WHERE case_code = $1`, caseCode)
	_, _ = tx.Exec(`DELETE FROM internal_notes WHERE case_code = $1`, caseCode)
	_, _ = tx.Exec(`DELETE FROM chat_messages WHERE case_code = $1`, caseCode)
	_, _ = tx.Exec(`DELETE FROM status_histories WHERE case_code = $1`, caseCode)

	res, err := tx.Exec(`DELETE FROM reports WHERE case_code = $1`, caseCode)
	if err != nil {
		return err
	}
	rowsAffected, _ := res.RowsAffected()
	if rowsAffected == 0 {
		return errors.New("laporan tidak ditemukan")
	}

	return tx.Commit()
}

type heatmapGroup struct {
	locationID string
	areaName   string
	latitude   float64
	longitude  float64
	count      int
	timeDist   map[string]int
}

// computeMicroOffset menghasilkan penyesuaian koordinat mikro deterministik agar titik persis tidak terekspos.
func computeMicroOffset(key string) (float64, float64) {
	var h1, h2 uint32 = 2166136261, 16777619
	for i := 0; i < len(key); i++ {
		h1 = (h1 ^ uint32(key[i])) * 16777619
		h2 = (h2 + uint32(key[i])) * 2654435761
	}
	latOff := float64(int(h1%31)-15) * 0.0001 // [-0.0015, +0.0015]
	lngOff := float64(int(h2%31)-15) * 0.0001
	return latOff, lngOff
}

// GetHeatmapData mengagregasi data lokasi rawan dengan ambang batas privasi k-anonymity berdasarkan location_id dan fallback campus_area.
func (s *Store) GetHeatmapData(kThreshold int, universityID string) (*models.HeatmapResponse, error) {
	if kThreshold <= 0 {
		kThreshold = 5
	}

	resp := &models.HeatmapResponse{
		KAnonymityThreshold: kThreshold,
		VisibleAreas:        make([]models.HeatmapPoint, 0),
		PrivacyNotice:       fmt.Sprintf("Sesuai prinsip privasi k-anonymity, hanya area kampus dengan minimal %d laporan yang ditampilkan secara agregat. Laporan di area lainnya disamarkan ke dalam agregat umum untuk mencegah identifikasi korban.", kThreshold),
	}

	groups := make(map[string]*heatmapGroup)

	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for _, r := range s.memory.Reports {
			if universityID != "" && r.UniversityID != universityID {
				continue
			}
			var key, areaName, locID string
			var lat, lng float64
			if r.LocationID != "" {
				if loc, ok := s.memory.Locations[r.LocationID]; ok {
					key = "loc:" + loc.ID
					locID = loc.ID
					areaName = loc.Name
					lat = loc.Latitude
					lng = loc.Longitude
				}
			}
			if key == "" {
				areaName = strings.TrimSpace(r.CampusArea)
				if areaName == "" {
					areaName = "Area Kampus Umum"
				}
				key = "area:" + strings.ToLower(areaName)
			}
			g, exists := groups[key]
			if !exists {
				g = &heatmapGroup{
					locationID: locID,
					areaName:   areaName,
					latitude:   lat,
					longitude:  lng,
					timeDist:   make(map[string]int),
				}
				groups[key] = g
			}
			g.count++
			if band := strings.TrimSpace(r.TimeOfDayBand); band != "" {
				g.timeDist[band]++
			}
			resp.TotalReports++
		}
	} else {
		query := `SELECT
			COALESCE(r.location_id, ''),
			COALESCE(NULLIF(TRIM(cl.name), ''), NULLIF(TRIM(r.campus_area), ''), 'Area Kampus Umum') AS area_name,
			COALESCE(cl.latitude, 0),
			COALESCE(cl.longitude, 0),
			COALESCE(NULLIF(TRIM(r.time_of_day_band), ''), ''),
			COUNT(*) AS cnt
		FROM reports r
		LEFT JOIN campus_locations cl ON r.location_id = cl.id`
		var args []interface{}
		if universityID != "" {
			query += ` WHERE r.university_id = $1`
			args = append(args, universityID)
		}
		query += ` GROUP BY COALESCE(r.location_id, ''), area_name, COALESCE(cl.latitude, 0), COALESCE(cl.longitude, 0), COALESCE(NULLIF(TRIM(r.time_of_day_band), ''), '')`

		rows, err := s.db.Query(query, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		for rows.Next() {
			var locID, areaName, band string
			var lat, lng float64
			var count int
			if err := rows.Scan(&locID, &areaName, &lat, &lng, &band, &count); err != nil {
				return nil, err
			}
			key := "area:" + strings.ToLower(areaName)
			if locID != "" {
				key = "loc:" + locID
			}
			g, exists := groups[key]
			if !exists {
				g = &heatmapGroup{
					locationID: locID,
					areaName:   areaName,
					latitude:   lat,
					longitude:  lng,
					timeDist:   make(map[string]int),
				}
				groups[key] = g
			}
			g.count += count
			if band != "" {
				g.timeDist[band] += count
			}
			resp.TotalReports += count
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	for key, g := range groups {
		if g.count >= kThreshold {
			latOff, lngOff := computeMicroOffset(key)
			var timeDist map[string]int
			if len(g.timeDist) > 0 {
				timeDist = g.timeDist
			}
			resp.VisibleAreas = append(resp.VisibleAreas, models.HeatmapPoint{
				LocationID:       g.locationID,
				CampusArea:       g.areaName,
				ReportCount:      g.count,
				MeetsKAnonymity:  true,
				TimeDistribution: timeDist,
				RiskLevel:        computeAreaRiskLevel(g.count),
				Latitude:         g.latitude,
				Longitude:        g.longitude,
				LatitudeOffset:   latOff,
				LongitudeOffset:  lngOff,
			})
		} else {
			resp.MaskedAreasCount++
			resp.MaskedReportsTotal += g.count
		}
	}

	sort.Slice(resp.VisibleAreas, func(i, j int) bool {
		if resp.VisibleAreas[i].ReportCount != resp.VisibleAreas[j].ReportCount {
			return resp.VisibleAreas[i].ReportCount > resp.VisibleAreas[j].ReportCount
		}
		return strings.ToLower(resp.VisibleAreas[i].CampusArea) < strings.ToLower(resp.VisibleAreas[j].CampusArea)
	})

	return resp, nil
}

func computeAreaRiskLevel(count int) string {
	if count >= 15 {
		return "Kritis / Rawan Tinggi"
	} else if count >= 10 {
		return "Tinggi"
	} else if count >= 5 {
		return "Sedang"
	}
	return "Rendah"
}

// ClaimVaultFiles menghubungkan berkas bukti pra-lapor ke kode kasus yang baru diterbitkan
func (s *Store) ClaimVaultFiles(vaultKey, caseCode string) ([]models.EvidenceFile, error) {
	if vaultKey == "" {
		return nil, nil
	}

	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		files := s.memory.EvidenceFiles[vaultKey]
		for i := range files {
			files[i].CaseCode = caseCode
			files[i].VaultOwnerKey = ""
		}
		s.memory.EvidenceFiles[caseCode] = append(s.memory.EvidenceFiles[caseCode], files...)
		delete(s.memory.EvidenceFiles, vaultKey)
		return files, nil
	}

	_, err := s.db.Exec(`UPDATE evidence_files SET case_code = $1, vault_owner_key = '' WHERE vault_owner_key = $2`, caseCode, vaultKey)
	if err != nil {
		return nil, err
	}

	rows, err := s.db.Query(`SELECT id, case_code, file_name, file_url, cloudinary_public_id, mime_type, file_size, sha256_hash, uploaded_at_iso, is_client_encrypted, encryption_iv, description, storage_provider FROM evidence_files WHERE case_code = $1`, caseCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []models.EvidenceFile
	for rows.Next() {
		var ef models.EvidenceFile
		if err := rows.Scan(&ef.ID, &ef.CaseCode, &ef.FileName, &ef.FileURL, &ef.CloudinaryPublicID, &ef.MimeType, &ef.FileSize, &ef.SHA256Hash, &ef.UploadedAtISO, &ef.IsClientEncrypted, &ef.EncryptionIV, &ef.Description, &ef.StorageProvider); err == nil {
			res = append(res, ef)
		}
	}
	return res, nil
}
