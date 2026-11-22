package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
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
	Reports       map[string]models.Report
	Users         map[string]models.User
	AuditLogs     []models.AuditLog
	Directory     []models.HelpDirectoryItem
	InternalNotes map[string][]models.InternalNote
	ChatMessages  map[string][]models.ChatMessage
	EvidenceFiles map[string][]models.EvidenceFile
}

func NewStore(cfg *config.Config) (*Store, error) {
	s := &Store{
		cfg: cfg,
		memory: &inMemoryFallback{
			Reports:       make(map[string]models.Report),
			Users:         make(map[string]models.User),
			AuditLogs:     make([]models.AuditLog, 0),
			Directory:     make([]models.HelpDirectoryItem, 0),
			InternalNotes: make(map[string][]models.InternalNote),
			ChatMessages:  make(map[string][]models.ChatMessage),
			EvidenceFiles: make(map[string][]models.EvidenceFile),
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
		`CREATE TABLE IF NOT EXISTS internal_notes (
			id VARCHAR(50) PRIMARY KEY,
			case_code VARCHAR(20) REFERENCES reports(case_code) ON DELETE CASCADE,
			author_name VARCHAR(100) NOT NULL,
			note TEXT NOT NULL,
			verification_flag VARCHAR(50),
			created_at_iso VARCHAR(50) NOT NULL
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
	var email, phone, unit sql.NullString
	err := s.db.QueryRow(`SELECT id, username, display_name, email, phone, password_hash, role, unit, is_active, disguised_notification, history_lock_pin_set, created_at_iso FROM users WHERE username = $1`, username).
		Scan(&u.ID, &u.Username, &u.DisplayName, &email, &phone, &u.PasswordHash, &u.Role, &unit, &u.IsActive, &u.DisguisedNotification, &u.HistoryLockPINSet, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	u.Email = email.String
	u.Phone = phone.String
	u.Unit = unit.String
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
	var witnessRel, acctHash, contactName, contactChan, timeBand, campusArea, locDetail, perpRel, chronNarrative, verStatus, consentScope sql.NullString
	err := s.db.QueryRow(`SELECT id, case_code, pin_hash, reporter_type, witness_relation, privacy_mode, reporter_account_hash,
		contact_name, contact_channel, incident_category, incident_time_range, time_of_day_band, campus_area, location_detail,
		perpetrator_relation, description, chronology_narrative, support_needs, immediate_threat, power_imbalance,
		repeat_abuse, vulnerable_victim, risk_score, priority_level, status, verification_status, external_consent, consent_scope, created_at_iso, updated_at_iso
		FROM reports WHERE case_code = $1`, caseCode).
		Scan(&r.ID, &r.CaseCode, &r.PINHash, &r.ReporterType, &witnessRel, &r.PrivacyMode, &acctHash,
			&contactName, &contactChan, &r.IncidentCategory, &r.IncidentTimeRange, &timeBand, &campusArea, &locDetail,
			&perpRel, &r.Description, &chronNarrative, &needsBytes, &r.ImmediateThreat, &r.PowerImbalance,
			&r.RepeatAbuse, &r.VulnerableVictim, &r.RiskScore, &r.PriorityLevel, &r.Status, &verStatus, &r.ExternalConsent, &consentScope, &r.CreatedAtISO, &r.UpdatedAtISO)

	if err != nil {
		return nil, err
	}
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
	if c.ID == "" {
		c.ID = security.GenerateID("msg")
	}
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.memory.ChatMessages[c.CaseCode] = append(s.memory.ChatMessages[c.CaseCode], *c)
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO chat_messages (id, case_code, sender_role, sender_alias, message, disguised_title, created_at_iso) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		c.ID, c.CaseCode, c.SenderRole, c.SenderAlias, c.Message, c.DisguisedTitle, c.CreatedAtISO)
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
	return s.GetHelpDirectoryFiltered("", "")
}

func (s *Store) GetHelpDirectoryFiltered(category, city string) ([]models.HelpDirectoryItem, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		var res []models.HelpDirectoryItem
		for _, d := range s.memory.Directory {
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

	query := `SELECT id, name, category, city_or_unit, phone, whatsapp, service_hour, description, is_emergency FROM help_directory WHERE 1=1`
	var args []interface{}
	idx := 1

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
		var cityUnit, wa, sh, desc sql.NullString
		if err := rows.Scan(&h.ID, &h.Name, &h.Category, &cityUnit, &h.Phone, &wa, &sh, &desc, &h.IsEmergency); err == nil {
			h.CityOrUnit = cityUnit.String
			h.Whatsapp = wa.String
			h.ServiceHour = sh.String
			h.Description = desc.String
			res = append(res, h)
		}
	}
	return res, nil
}

// GetAllReports mengembalikan seluruh laporan untuk Admin Satgas / Super Admin dengan filter opsional
func (s *Store) GetAllReports(status, priority, category string) ([]models.Report, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		var res []models.Report
		for _, r := range s.memory.Reports {
			if status != "" && !strings.EqualFold(r.Status, status) {
				continue
			}
			if priority != "" && !strings.EqualFold(r.PriorityLevel, priority) {
				continue
			}
			if category != "" && !strings.EqualFold(r.IncidentCategory, category) {
				continue
			}
			res = append(res, r)
		}
		return res, nil
	}

	query := `SELECT id, case_code, reporter_type, witness_relation, privacy_mode,
		contact_name, contact_channel, incident_category, incident_time_range, time_of_day_band, campus_area, location_detail,
		perpetrator_relation, description, immediate_threat, power_imbalance, repeat_abuse, vulnerable_victim,
		risk_score, priority_level, status, verification_status, external_consent, consent_scope, created_at_iso, updated_at_iso
		FROM reports WHERE 1=1`
	var args []interface{}
	idx := 1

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
		var contactName, contactChannel, witnessRel, timeBand, locDetail, perpRel, verStatus, consentScope sql.NullString
		err := rows.Scan(&r.ID, &r.CaseCode, &r.ReporterType, &witnessRel, &r.PrivacyMode,
			&contactName, &contactChannel, &r.IncidentCategory, &r.IncidentTimeRange, &timeBand, &r.CampusArea, &locDetail,
			&perpRel, &r.Description, &r.ImmediateThreat, &r.PowerImbalance, &r.RepeatAbuse, &r.VulnerableVictim,
			&r.RiskScore, &r.PriorityLevel, &r.Status, &verStatus, &r.ExternalConsent, &consentScope, &r.CreatedAtISO, &r.UpdatedAtISO)
		if err == nil {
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

	rows, err := s.db.Query(`SELECT id, username, display_name, email, phone, role, unit, is_active, created_at_iso FROM users ORDER BY created_at_iso DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []models.User
	for rows.Next() {
		var u models.User
		var email, phone, unit sql.NullString
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &email, &phone, &u.Role, &unit, &u.IsActive, &u.CreatedAt); err == nil {
			u.Email = email.String
			u.Phone = phone.String
			u.Unit = unit.String
			res = append(res, u)
		}
	}
	return res, nil
}

// ToggleUserActive mengubah status aktif anggota Satgas
func (s *Store) ToggleUserActive(userID string) (bool, error) {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		for uname, u := range s.memory.Users {
			if u.ID == userID {
				u.IsActive = !u.IsActive
				s.memory.Users[uname] = u
				return u.IsActive, nil
			}
		}
		return false, errors.New("pengguna tidak ditemukan")
	}

	var newStatus bool
	err := s.db.QueryRow(`UPDATE users SET is_active = NOT is_active WHERE id = $1 RETURNING is_active`, userID).Scan(&newStatus)
	return newStatus, err
}

// GetAdminStats menghitung statistik metrik agregat kampus tanpa memuat data pribadi (Zero PII)
func (s *Store) GetAdminStats() (map[string]interface{}, error) {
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
		total := len(s.memory.Reports)
		stats["total_reports"] = total
		stMap := make(map[string]int)
		prMap := make(map[string]int)
		catMap := make(map[string]int)
		threatCount := 0

		for _, r := range s.memory.Reports {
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
			if u.Role == models.RoleSatgas || u.Role == models.RoleSuperAdmin {
				satgasCount++
			}
		}
		stats["total_satgas_users"] = satgasCount
		return stats, nil
	}

	var total int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM reports`).Scan(&total)
	stats["total_reports"] = total

	var threatCount int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM reports WHERE immediate_threat = true`).Scan(&threatCount)
	stats["immediate_threat_count"] = threatCount

	var satgasCount int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role IN ('satgas', 'super_admin') AND is_active = true`).Scan(&satgasCount)
	stats["total_satgas_users"] = satgasCount

	// Status distribution
	stMap := make(map[string]int)
	if rows, err := s.db.Query(`SELECT status, COUNT(*) FROM reports GROUP BY status`); err == nil {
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
	if rows, err := s.db.Query(`SELECT priority_level, COUNT(*) FROM reports GROUP BY priority_level`); err == nil {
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
	if rows, err := s.db.Query(`SELECT incident_category, COUNT(*) FROM reports GROUP BY incident_category`); err == nil {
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

// GetHeatmapData mengagregasi data lokasi rawan dengan ambang batas privasi k-anonymity
func (s *Store) GetHeatmapData(kThreshold int) (*models.HeatmapResponse, error) {
	if kThreshold <= 0 {
		kThreshold = 5
	}

	resp := &models.HeatmapResponse{
		KAnonymityThreshold: kThreshold,
		VisibleAreas:        make([]models.HeatmapPoint, 0),
		PrivacyNotice:       fmt.Sprintf("Sesuai prinsip privasi k-anonymity, hanya area kampus dengan minimal %d laporan yang ditampilkan secara agregat. Laporan di area lainnya disamarkan ke dalam agregat umum untuk mencegah identifikasi korban.", kThreshold),
	}

	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		areaCount := make(map[string]int)
		for _, r := range s.memory.Reports {
			area := strings.TrimSpace(r.CampusArea)
			if area == "" {
				area = "Area Kampus Umum"
			}
			areaCount[area]++
			resp.TotalReports++
		}

		for area, count := range areaCount {
			if count >= kThreshold {
				resp.VisibleAreas = append(resp.VisibleAreas, models.HeatmapPoint{
					CampusArea:      area,
					ReportCount:     count,
					MeetsKAnonymity: true,
					RiskLevel:       computeAreaRiskLevel(count),
				})
			} else {
				resp.MaskedAreasCount++
				resp.MaskedReportsTotal += count
			}
		}
		return resp, nil
	}

	rows, err := s.db.Query(`SELECT COALESCE(NULLIF(TRIM(campus_area), ''), 'Area Kampus Umum') as area, COUNT(*) as cnt FROM reports GROUP BY area ORDER BY cnt DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var area string
		var count int
		if err := rows.Scan(&area, &count); err == nil {
			resp.TotalReports += count
			if count >= kThreshold {
				resp.VisibleAreas = append(resp.VisibleAreas, models.HeatmapPoint{
					CampusArea:      area,
					ReportCount:     count,
					MeetsKAnonymity: true,
					RiskLevel:       computeAreaRiskLevel(count),
				})
			} else {
				resp.MaskedAreasCount++
				resp.MaskedReportsTotal += count
			}
		}
	}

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
