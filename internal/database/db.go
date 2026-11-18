package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	_ "github.com/lib/pq"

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

// inMemoryFallback digunakan hanya jika Neon DB gagal terhubung (misalnya saat pengembangan awal)
type inMemoryFallback struct {
	Reports   map[string]models.Report
	Users     map[string]models.User
	AuditLogs []models.AuditLog
	Directory []models.HelpDirectoryItem
}

func NewStore(cfg *config.Config) (*Store, error) {
	s := &Store{
		cfg: cfg,
		memory: &inMemoryFallback{
			Reports:   make(map[string]models.Report),
			Users:     make(map[string]models.User),
			AuditLogs: make([]models.AuditLog, 0),
			Directory: make([]models.HelpDirectoryItem, 0),
		},
	}

	if cfg.DatabaseURL == "" {
		log.Println("[PERINGATAN] DATABASE_URL tidak dikonfigurasi. Menggunakan penyimpanan in-memory (data akan hilang saat server restart).")
		s.seedInMemory()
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
		s.seedInMemory()
		return s, nil
	}

	s.db = db
	log.Println("Berhasil terhubung ke database Postgres.")
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("gagal menjalankan migrasi skema database: %w", err)
	}
	s.seedDatabase()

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
			is_active BOOLEAN DEFAULT TRUE,
			disguised_notification BOOLEAN DEFAULT FALSE,
			history_lock_pin_set BOOLEAN DEFAULT FALSE,
			created_at_iso VARCHAR(50) NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS reports (
			id VARCHAR(50) PRIMARY KEY,
			case_code VARCHAR(20) UNIQUE NOT NULL,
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
			disguised_title VARCHAR(100),
			created_at_iso VARCHAR(50) NOT NULL
		);`,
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
			name VARCHAR(100) NOT NULL,
			category VARCHAR(50),
			city_or_unit VARCHAR(100),
			phone VARCHAR(20),
			whatsapp VARCHAR(20),
			service_hour VARCHAR(50),
			description TEXT,
			is_emergency BOOLEAN DEFAULT FALSE
		);`,
	}

	for _, q := range queries {
		if _, err := s.db.Exec(q); err != nil {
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

		_, _ = s.db.Exec(`INSERT INTO users (id, username, display_name, role, password_hash, created_at_iso)
			VALUES ($1, $2, $3, $4, $5, $6)`, security.GenerateID("usr"), "satgas_pusat", "Satgas PPKS Kampus", models.RoleSatgas, hash1, now)
		_, _ = s.db.Exec(`INSERT INTO users (id, username, display_name, role, password_hash, created_at_iso)
			VALUES ($1, $2, $3, $4, $5, $6)`, security.GenerateID("usr"), "superadmin", "Rektorat / Super Admin", models.RoleSuperAdmin, hash2, now)

		_, _ = s.db.Exec(`INSERT INTO help_directory (id, name, category, phone, is_emergency)
			VALUES ($1, $2, $3, $4, $5)`, security.GenerateID("dir"), "SAPA 129 (Sahabat Perempuan dan Anak)", "Hotline Darurat", "129", true)
		_, _ = s.db.Exec(`INSERT INTO help_directory (id, name, category, phone, whatsapp, description, is_emergency)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, security.GenerateID("dir"), "Konseling Satgas PPKS Kampus", "Satgas PPKS", "021-123456", "081234567890", "Layanan pendampingan psikologis gratis", false)
	}
}

func (s *Store) seedInMemory() {
	hash1, _ := security.HashPasswordBcrypt("satgas123")
	hash2, _ := security.HashPasswordBcrypt("admin123")
	now := time.Now().UTC().Format(time.RFC3339)
	s.memory.Users["satgas_pusat"] = models.User{
		ID:           security.GenerateID("usr"),
		Username:     "satgas_pusat",
		DisplayName:  "Satgas PPKS Kampus",
		Role:         models.RoleSatgas,
		PasswordHash: hash1,
		IsActive:     true,
		CreatedAt:    now,
	}
	s.memory.Users["superadmin"] = models.User{
		ID:           security.GenerateID("usr"),
		Username:     "superadmin",
		DisplayName:  "Rektorat / Super Admin",
		Role:         models.RoleSuperAdmin,
		PasswordHash: hash2,
		IsActive:     true,
		CreatedAt:    now,
	}
	s.memory.Directory = append(s.memory.Directory, models.HelpDirectoryItem{
		ID:          security.GenerateID("dir"),
		Name:        "SAPA 129",
		Category:    "Hotline Darurat",
		Phone:       "129",
		IsEmergency: true,
	})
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
	err := s.db.QueryRow(`SELECT id, username, display_name, email, phone, password_hash, role, unit, is_active, disguised_notification, history_lock_pin_set, created_at_iso FROM users WHERE username = $1`, username).
		Scan(&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.Phone, &u.PasswordHash, &u.Role, &u.Unit, &u.IsActive, &u.DisguisedNotification, &u.HistoryLockPINSet, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// CreateUser mendaftarkan pengguna baru ke database atau in-memory fallback
func (s *Store) CreateUser(u *models.User) error {
	u.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	if u.ID == "" {
		u.ID = security.GenerateID("usr")
	}
	if u.Role == "" {
		u.Role = models.RolePelapor
	}
	u.IsActive = true

	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, exists := s.memory.Users[u.Username]; exists {
			return errors.New("username sudah digunakan")
		}
		s.memory.Users[u.Username] = *u
		return nil
	}

	_, err := s.db.Exec(`INSERT INTO users (
		id, username, display_name, email, phone, password_hash, role, unit, is_active, disguised_notification, history_lock_pin_set, created_at_iso
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		u.ID, u.Username, u.DisplayName, u.Email, u.Phone, u.PasswordHash, u.Role, u.Unit, u.IsActive, u.DisguisedNotification, u.HistoryLockPINSet, u.CreatedAt)

	return err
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
		id, case_code, pin_hash, reporter_type, witness_relation, privacy_mode, reporter_account_hash,
		contact_name, contact_channel, incident_category, incident_time_range, time_of_day_band, campus_area, location_detail,
		perpetrator_relation, description, chronology_narrative, support_needs, immediate_threat, power_imbalance,
		repeat_abuse, vulnerable_victim, risk_score, priority_level, status, verification_status, external_consent, consent_scope, created_at_iso, updated_at_iso
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30)`,
		r.ID, r.CaseCode, r.PINHash, r.ReporterType, r.WitnessRelation, r.PrivacyMode, r.ReporterAccountHash,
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
		// Abaikan untuk memori sementara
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
	err := s.db.QueryRow(`SELECT id, case_code, pin_hash, reporter_type, witness_relation, privacy_mode, reporter_account_hash,
		contact_name, contact_channel, incident_category, incident_time_range, time_of_day_band, campus_area, location_detail,
		perpetrator_relation, description, chronology_narrative, support_needs, immediate_threat, power_imbalance,
		repeat_abuse, vulnerable_victim, risk_score, priority_level, status, verification_status, external_consent, consent_scope, created_at_iso, updated_at_iso
		FROM reports WHERE case_code = $1`, caseCode).
		Scan(&r.ID, &r.CaseCode, &r.PINHash, &r.ReporterType, &r.WitnessRelation, &r.PrivacyMode, &r.ReporterAccountHash,
			&r.ContactName, &r.ContactChannel, &r.IncidentCategory, &r.IncidentTimeRange, &r.TimeOfDayBand, &r.CampusArea, &r.LocationDetail,
			&r.PerpetratorRelation, &r.Description, &r.ChronologyNarrative, &needsBytes, &r.ImmediateThreat, &r.PowerImbalance,
			&r.RepeatAbuse, &r.VulnerableVictim, &r.RiskScore, &r.PriorityLevel, &r.Status, &r.VerificationStatus, &r.ExternalConsent, &r.ConsentScope, &r.CreatedAtISO, &r.UpdatedAtISO)

	if err != nil {
		return nil, err
	}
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

	rows, err := s.db.Query(`SELECT id, case_code, incident_category, campus_area, status, created_at_iso FROM reports WHERE reporter_account_hash = $1 ORDER BY created_at_iso DESC`, accountHash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []models.Report
	for rows.Next() {
		var r models.Report
		if err := rows.Scan(&r.ID, &r.CaseCode, &r.IncidentCategory, &r.CampusArea, &r.Status, &r.CreatedAtISO); err == nil {
			res = append(res, r)
		}
	}
	return res, nil
}

func (s *Store) SaveChatMessage(c *models.ChatMessage) error {
	c.CreatedAtISO = time.Now().UTC().Format(time.RFC3339)
	if s.db == nil {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO chat_messages (id, case_code, sender_role, sender_alias, message, disguised_title, created_at_iso) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		c.ID, c.CaseCode, c.SenderRole, c.SenderAlias, c.Message, c.DisguisedTitle, c.CreatedAtISO)
	return err
}

func (s *Store) GetChatMessages(caseCode string) ([]models.ChatMessage, error) {
	if s.db == nil {
		return []models.ChatMessage{}, nil
	}
	rows, err := s.db.Query(`SELECT id, case_code, sender_role, sender_alias, message, disguised_title, created_at_iso FROM chat_messages WHERE case_code = $1 ORDER BY created_at_iso ASC`, caseCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []models.ChatMessage
	for rows.Next() {
		var c models.ChatMessage
		if err := rows.Scan(&c.ID, &c.CaseCode, &c.SenderRole, &c.SenderAlias, &c.Message, &c.DisguisedTitle, &c.CreatedAtISO); err == nil {
			res = append(res, c)
		}
	}
	return res, nil
}

func (s *Store) AppendAuditLog(actorID, actorName, actorRole, action, targetCase, details string) {
	if s.db == nil {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	var prevHash string
	_ = s.db.QueryRow(`SELECT integrity_hash FROM audit_logs ORDER BY created_at_iso DESC LIMIT 1`).Scan(&prevHash)
	if prevHash == "" {
		prevHash = "GENESIS_HASH"
	}

	hash := security.ComputeAuditIntegrityHash(prevHash, actorID, action, targetCase, details, now)
	_, _ = s.db.Exec(`INSERT INTO audit_logs (id, actor_id, actor_name, actor_role, action, target_case_code, details, prev_hash, integrity_hash, created_at_iso) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		security.GenerateID("adt"), actorID, actorName, actorRole, action, targetCase, details, prevHash, hash, now)
}

func (s *Store) GetHelpDirectory() ([]models.HelpDirectoryItem, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		return s.memory.Directory, nil
	}
	rows, err := s.db.Query(`SELECT id, name, category, city_or_unit, phone, whatsapp, service_hour, description, is_emergency FROM help_directory ORDER BY is_emergency DESC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []models.HelpDirectoryItem
	for rows.Next() {
		var h models.HelpDirectoryItem
		// Scan ...
		var city, wa, sh, desc sql.NullString
		if err := rows.Scan(&h.ID, &h.Name, &h.Category, &city, &h.Phone, &wa, &sh, &desc, &h.IsEmergency); err == nil {
			h.CityOrUnit = city.String
			h.Whatsapp = wa.String
			h.ServiceHour = sh.String
			h.Description = desc.String
			res = append(res, h)
		}
	}
	return res, nil
}
