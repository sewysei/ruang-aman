package models

// Peran Pengguna (RBAC)
const (
	RolePelapor    = "pelapor"
	RoleSaksi      = "saksi"
	RoleSatgas     = "satgas"
	RoleAdmin      = "admin"
	RoleSuperAdmin = "super_admin"
)

// Status Penanganan Kasus
const (
	StatusDiterima          = "Diterima"
	StatusDitinjau          = "Ditinjau"
	StatusDalamPendampingan = "Dalam Pendampingan"
	StatusSelesai           = "Selesai"
)

// Mode Privasi Pelaporan
const (
	PrivacyAnonim           = "anonim"            // Tamu anonim murni (0 data pribadi, 0 IP)
	PrivacyAnonimTerlindung = "anonim_terlindung" // Login akun tapi identitas di-hash & disembunyikan dari Satgas
	PrivacyTeridentifikasi  = "teridentifikasi"   // Pelapor berbagi kontak sukarela untuk dihubungi Satgas
)

type User struct {
	ID                        string `json:"id"`
	Username                  string `json:"username"`
	DisplayName               string `json:"display_name"`
	Email                     string `json:"email,omitempty"`
	Phone                     string `json:"phone,omitempty"`
	PasswordHash              string `json:"-"`
	Role                      string `json:"role"` // pelapor, saksi, satgas, admin, super_admin
	Unit                      string `json:"unit,omitempty"`
	LocationID                string `json:"location_id,omitempty"`
	UniversityID              string `json:"university_id,omitempty"`
	IsActive                  bool   `json:"is_active"`
	EmailVerified             bool   `json:"email_verified"`
	RequiresEmailVerification bool   `json:"-"`
	DisguisedNotification     bool   `json:"disguised_notification"`
	HistoryLockPINSet         bool   `json:"history_lock_pin_set"`
	HistoryLockPINHash        string `json:"-"`
	CreatedAt                 string `json:"created_at"`
}

type Province struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type AdministrativeCity struct {
	ID         string `json:"id"`
	ProvinceID string `json:"province_id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
}

// EvidenceFile menyimpan URL foto/berkas yang diunggah ke Cloudinary beserta bukti integritas SHA-256
type University struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	EmailDomain string  `json:"email_domain,omitempty"`
	CityID      string  `json:"city_id,omitempty"`
	ProvinceID  string  `json:"province_id,omitempty"`
	City        string  `json:"city,omitempty"`
	Province    string  `json:"province,omitempty"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Radius      float64 `json:"radius"`
	IsActive    bool    `json:"is_active"`
	CreatedAt   string  `json:"created_at"`
}

type UniversityApplication struct {
	ID                    string  `json:"id"`
	ApplicantUserID       string  `json:"applicant_user_id"`
	UniversityName        string  `json:"university_name"`
	EmailDomain           string  `json:"email_domain,omitempty"`
	CityID                string  `json:"city_id,omitempty"`
	ProvinceID            string  `json:"province_id,omitempty"`
	City                  string  `json:"city,omitempty"`
	Province              string  `json:"province,omitempty"`
	ContactName           string  `json:"contact_name"`
	ContactEmail          string  `json:"contact_email,omitempty"`
	ContactPhone          string  `json:"contact_phone,omitempty"`
	Reason                string  `json:"reason"`
	Status                string  `json:"status"`
	ReviewNote            string  `json:"review_note,omitempty"`
	UniversityID          string  `json:"university_id,omitempty"`
	Latitude              float64 `json:"latitude"`
	Longitude             float64 `json:"longitude"`
	Radius                float64 `json:"radius"`
	DocumentFileName      string  `json:"document_file_name,omitempty"`
	DocumentMimeType      string  `json:"document_mime_type,omitempty"`
	DocumentSHA256        string  `json:"document_sha256,omitempty"`
	NotificationStatus    string  `json:"notification_status"`
	CreatedAt             string  `json:"created_at"`
	ReviewedAt            string  `json:"reviewed_at,omitempty"`
	AuthorizationDocument []byte  `json:"-"`
}

type EvidenceFile struct {
	ID                 string `json:"id"`
	CaseCode           string `json:"case_code,omitempty"`
	VaultOwnerKey      string `json:"-"` // Hash pemilik brankas (akun atau token brankas lokal)
	FileName           string `json:"file_name"`
	FileURL            string `json:"file_url"` // URL Cloudinary yang disimpan di database
	CloudinaryPublicID string `json:"cloudinary_public_id,omitempty"`
	MimeType           string `json:"mime_type"`
	FileSize           int64  `json:"file_size"`
	SHA256Hash         string `json:"sha256_hash"`
	UploadedAtISO      string `json:"uploaded_at_iso"` // ISO 8601 UTC Timestamp
	IsClientEncrypted  bool   `json:"is_client_encrypted"`
	EncryptionIV       string `json:"encryption_iv,omitempty"`
	Description        string `json:"description,omitempty"`
	StorageProvider    string `json:"storage_provider"` // "cloudinary" atau "local_fallback"
}

type OrphanFile struct {
	ID                 string `json:"id"`
	StorageProvider    string `json:"storage_provider"`
	CloudinaryPublicID string `json:"cloudinary_public_id"`
	Reason             string `json:"reason"`
	CreatedAtISO       string `json:"created_at_iso"`
	Status             string `json:"status"` // "pending", "purged"
}

type StatusHistoryItem struct {
	ID           string `json:"id"`
	CaseCode     string `json:"case_code"`
	Status       string `json:"status"`
	PublicNote   string `json:"public_note"`
	UpdatedBy    string `json:"updated_by"`
	UpdatedAtISO string `json:"updated_at_iso"`
}

type InternalNote struct {
	ID               string `json:"id"`
	CaseCode         string `json:"case_code"`
	AuthorName       string `json:"author_name"`
	Note             string `json:"note"`
	VerificationFlag string `json:"verification_flag"`
	CreatedAtISO     string `json:"created_at_iso"`
}

type ChatMessage struct {
	ID                 string `json:"id"`
	CaseCode           string `json:"case_code"`
	SenderRole         string `json:"sender_role"` // "pelapor" atau "satgas"
	SenderAlias        string `json:"sender_alias"`
	Message            string `json:"message"`
	AttachmentURL      string `json:"attachment_url,omitempty"`
	AttachmentName     string `json:"attachment_name,omitempty"`
	AttachmentMimeType string `json:"attachment_mime_type,omitempty"`
	AttachmentSize     int64  `json:"attachment_size,omitempty"`
	AttachmentSHA256   string `json:"attachment_sha256,omitempty"`
	StorageProvider    string `json:"storage_provider,omitempty"`
	DisguisedTitle     string `json:"disguised_title"` // Notifikasi netral tersamar
	IsRead             bool   `json:"is_read"`
	ReadAtISO          string `json:"read_at_iso,omitempty"`
	CreatedAtISO       string `json:"created_at_iso"`
}

type Report struct {
	ID                  string              `json:"id"`
	CaseCode            string              `json:"case_code"`
	UniversityID        string              `json:"university_id"`
	LocationID          string              `json:"location_id,omitempty"`
	PINHash             string              `json:"-"`
	ReporterType        string              `json:"reporter_type"` // "korban" atau "saksi"
	WitnessRelation     string              `json:"witness_relation,omitempty"`
	PrivacyMode         string              `json:"privacy_mode"` // "anonim", "anonim_terlindung", "teridentifikasi"
	ReporterAccountHash string              `json:"-"`            // Hash satu arah untuk fitur "Riwayat Laporan Saya" tanpa membuka identitas ke Satgas
	ContactName         string              `json:"contact_name,omitempty"`
	ContactChannel      string              `json:"contact_channel,omitempty"`
	IncidentCategory    string              `json:"incident_category"`
	IncidentTimeRange   string              `json:"incident_time_range"`
	TimeOfDayBand       string              `json:"time_of_day_band"` // Pagi, Siang, Sore, Malam
	CampusArea          string              `json:"campus_area"`
	LocationDetail      string              `json:"location_detail,omitempty"`
	PerpetratorRelation string              `json:"perpetrator_relation,omitempty"`
	Description         string              `json:"description"`
	ChronologyNarrative string              `json:"chronology_narrative,omitempty"`
	SupportNeeds        []string            `json:"support_needs"`
	ImmediateThreat     bool                `json:"immediate_threat"`
	PowerImbalance      bool                `json:"power_imbalance"`
	RepeatAbuse         bool                `json:"repeat_abuse"`
	VulnerableVictim    bool                `json:"vulnerable_victim"`
	RiskScore           int                 `json:"risk_score"`
	PriorityLevel       string              `json:"priority_level"` // "Darurat / Kritis", "Tinggi", "Sedang", "Standar"
	Status              string              `json:"status"`
	VerificationStatus  string              `json:"verification_status"` // "Menunggu Verifikasi", "Terverifikasi Prioritas", "Dalam Klarifikasi Empatik", "Indikasi Spam/Tidak Valid"
	ExternalConsent     bool                `json:"external_consent"`    // Gerbang Persetujuan Eksplisit Korban
	ConsentScope        string              `json:"consent_scope"`       // "Hanya Internal Satgas", "Satgas & Konselor Psikologis", "Pendampingan Hukum Eksternal"
	EvidenceFiles       []EvidenceFile      `json:"evidence_files"`
	StatusHistory       []StatusHistoryItem `json:"status_history"`
	InternalNotes       []InternalNote      `json:"internal_notes,omitempty"`
	CreatedAtISO        string              `json:"created_at_iso"`
	UpdatedAtISO        string              `json:"updated_at_iso"`
}

// AuditLog mencatat setiap akses & aksi Admin Satgas / Super Admin secara append-only (tamper-proof)
type AuditLog struct {
	ID             string `json:"id"`
	ActorID        string `json:"actor_id"`
	ActorName      string `json:"actor_name"`
	ActorRole      string `json:"actor_role"`
	Action         string `json:"action"`
	TargetCaseCode string `json:"target_case_code,omitempty"`
	Details        string `json:"details"`
	PrevHash       string `json:"prev_hash"`
	IntegrityHash  string `json:"integrity_hash"`
	CreatedAtISO   string `json:"created_at_iso"`
}

type DailyServiceSchedule struct {
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
}

type HelpDirectoryItem struct {
	ID               string                          `json:"id"`
	UniversityID     string                          `json:"university_id"`
	Name             string                          `json:"name"`
	Category         string                          `json:"category"` // "Satgas PPKS", "Konselor & Psikolog", "Bantuan Hukum (LBH)", "Hotline Darurat"
	CityOrUnit       string                          `json:"city_or_unit"`
	Phone            string                          `json:"phone"`
	Whatsapp         string                          `json:"whatsapp,omitempty"`
	ServiceHour      string                          `json:"service_hour,omitempty"`
	ServiceDays      string                          `json:"service_days,omitempty"`
	ServiceStartTime string                          `json:"service_start_time,omitempty"`
	ServiceEndTime   string                          `json:"service_end_time,omitempty"`
	ServiceSchedule  map[string]DailyServiceSchedule `json:"service_schedule,omitempty"`
	Description      string                          `json:"description"`
	IsEmergency      bool                            `json:"is_emergency"`
}

type HelpDirectoryCategory struct {
	ID           string `json:"id"`
	UniversityID string `json:"university_id"` // Kosong/null untuk kategori global, atau terikat ke university_id tertentu
	Name         string `json:"name"`
	CreatedAtISO string `json:"created_at_iso,omitempty"`
}

type IncidentCategory struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	CreatedAtISO string `json:"created_at_iso,omitempty"`
}

type ArticleCategory struct {
	Name string `json:"name"`
}

type Article struct {
	ID               string `json:"id"`
	Category         string `json:"category"`
	Title            string `json:"title"`
	ShortDescription string `json:"short_description"`
	Content          string `json:"content"`
	Thumbnail        string `json:"thumbnail,omitempty"`
	ReadTimeMinutes  int    `json:"read_time_minutes"`
	CreatedAtISO     string `json:"created_at_iso"`
	UpdatedAtISO     string `json:"updated_at_iso"`
}

type SystemSettings struct {
	InstitutionName      string `json:"institution_name"`
	RetentionDays        int    `json:"retention_days"`
	KAnonymityThreshold  int    `json:"k_anonymity_threshold"`
	AutoPurgeCompleted   bool   `json:"auto_purge_completed"`
	EmergencyHotline     string `json:"emergency_hotline"`
	DefaultDisguiseTitle string `json:"default_disguise_title"`
	UpdatedAtISO         string `json:"updated_at_iso"`
}

type CampusLocation struct {
	ID           string  `json:"id"`
	UniversityID string  `json:"university_id"`
	Name         string  `json:"name"`
	Latitude     float64 `json:"latitude,omitempty"`
	Longitude    float64 `json:"longitude,omitempty"`
	Radius       float64 `json:"radius"`
	Description  string  `json:"description,omitempty"`
	CreatedAtISO string  `json:"created_at_iso,omitempty"`
}

type HeatmapPoint struct {
	LocationID       string         `json:"location_id,omitempty"`
	CampusArea       string         `json:"campus_area"`
	ReportCount      int            `json:"report_count"`
	MeetsKAnonymity  bool           `json:"meets_k_anonymity"`
	TimeDistribution map[string]int `json:"time_distribution,omitempty"`
	RiskLevel        string         `json:"risk_level"`
	Latitude         float64        `json:"latitude,omitempty"`
	Longitude        float64        `json:"longitude,omitempty"`
	LatitudeOffset   float64        `json:"lat_offset"`
	LongitudeOffset  float64        `json:"lng_offset"`
}

type HeatmapResponse struct {
	KAnonymityThreshold int            `json:"k_anonymity_threshold"`
	TotalReports        int            `json:"total_reports"`
	VisibleAreas        []HeatmapPoint `json:"visible_areas"`
	MaskedAreasCount    int            `json:"masked_areas_count"`
	MaskedReportsTotal  int            `json:"masked_reports_total"`
	PrivacyNotice       string         `json:"privacy_notice"`
}
