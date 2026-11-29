package config

import (
	"errors"
	"net/url"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port                string
	DatabaseURL         string
	CloudinaryCloudName string
	CloudinaryAPIKey    string
	CloudinaryAPISecret string
	CloudinaryPreset    string
	CloudinaryFolder    string
	JWTSecret           string
	AccountHashSalt     string
	SMTPHost            string
	SMTPPort            string
	SMTPUsername        string
	SMTPPassword        string
	SMTPFromEmail       string
	SMTPFromName        string
	PublicAPIBaseURL    string
}

func Load() *Config {
	_ = godotenv.Load()

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}

	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))

	cloudName := strings.TrimSpace(os.Getenv("CLOUDINARY_CLOUD_NAME"))
	apiKey := strings.TrimSpace(os.Getenv("CLOUDINARY_API_KEY"))
	apiSecret := strings.TrimSpace(os.Getenv("CLOUDINARY_API_SECRET"))
	preset := strings.TrimSpace(os.Getenv("CLOUDINARY_UPLOAD_PRESET"))
	folder := strings.TrimSpace(os.Getenv("CLOUDINARY_FOLDER"))
	if folder == "" {
		folder = "ruang_aman_evidence"
	}

	// Parse CLOUDINARY_URL if provided (format: cloudinary://api_key:api_secret@cloud_name)
	if cldURL := strings.TrimSpace(os.Getenv("CLOUDINARY_URL")); cldURL != "" {
		if parsed, err := url.Parse(cldURL); err == nil {
			if cloudName == "" && parsed.Host != "" {
				cloudName = parsed.Host
			}
			if parsed.User != nil {
				if apiKey == "" {
					apiKey = parsed.User.Username()
				}
				if secret, ok := parsed.User.Password(); ok && apiSecret == "" {
					apiSecret = secret
				}
			}
		}
	}

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))

	salt := strings.TrimSpace(os.Getenv("ACCOUNT_HASH_SALT"))

	smtpPort := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	if smtpPort == "" {
		smtpPort = "587"
	}

	return &Config{
		Port:                port,
		DatabaseURL:         dbURL,
		CloudinaryCloudName: cloudName,
		CloudinaryAPIKey:    apiKey,
		CloudinaryAPISecret: apiSecret,
		CloudinaryPreset:    preset,
		CloudinaryFolder:    folder,
		JWTSecret:           jwtSecret,
		AccountHashSalt:     salt,
		SMTPHost:            strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:            smtpPort,
		SMTPUsername:        strings.TrimSpace(os.Getenv("SMTP_USERNAME")),
		SMTPPassword:        os.Getenv("SMTP_PASSWORD"),
		SMTPFromEmail:       strings.TrimSpace(os.Getenv("SMTP_FROM_EMAIL")),
		SMTPFromName:        strings.TrimSpace(os.Getenv("SMTP_FROM_NAME")),
		PublicAPIBaseURL:    verificationBaseURL(port),
	}
}

func (c *Config) Validate() error {
	if strings.TrimSpace(c.JWTSecret) == "" {
		return errors.New("JWT_SECRET harus dikonfigurasi")
	}
	if c.JWTSecret == "ruang-aman-default-secret-key-change-in-production-2026" || c.JWTSecret == "ruang-aman-zero-knowledge-jwt-secret-key-2026-change-in-prod" {
		return errors.New("JWT_SECRET harus diganti dengan secret pribadi")
	}
	if strings.TrimSpace(c.AccountHashSalt) == "" {
		return errors.New("ACCOUNT_HASH_SALT harus dikonfigurasi")
	}
	if c.AccountHashSalt == "ruang-aman-protected-anon-salt-2026" || c.AccountHashSalt == "ruang-aman-protected-anonymous-account-salt-2026" {
		return errors.New("ACCOUNT_HASH_SALT harus diganti dengan secret pribadi")
	}
	return nil
}

func verificationBaseURL(port string) string {
	if configured := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_API_BASE_URL")), "/"); configured != "" {
		return configured
	}
	if host := strings.TrimSpace(os.Getenv("VERCEL_URL")); host != "" {
		return "https://" + host
	}
	return "http://localhost:" + port
}

func (c *Config) HasCloudinary() bool {
	return c.CloudinaryCloudName != "" && ((c.CloudinaryAPIKey != "" && c.CloudinaryAPISecret != "") || c.CloudinaryPreset != "")
}
