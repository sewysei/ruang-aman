package email

import (
	"fmt"
	"strconv"
	"strings"

	mail "github.com/wneessen/go-mail"

	"ruangaman/internal/config"
)

type Service struct {
	cfg *config.Config
}

func NewService(cfg *config.Config) *Service {
	return &Service{cfg: cfg}
}

func (s *Service) SendApplicationStatus(recipient, name, university, status, reviewNote string) error {
	if s.cfg.SMTPHost == "" || s.cfg.SMTPUsername == "" || s.cfg.SMTPPassword == "" ||
		s.cfg.SMTPFromEmail == "" || s.cfg.SMTPFromName == "" {
		return fmt.Errorf("konfigurasi SMTP belum lengkap")
	}
	port, err := strconv.Atoi(s.cfg.SMTPPort)
	if err != nil {
		return fmt.Errorf("SMTP_PORT tidak valid: %w", err)
	}

	subject := "Pembaruan pengajuan universitas Ruang Aman"
	result := "belum dapat disetujui saat ini"
	if status == "approved" {
		result = "telah disetujui"
	}
	body := fmt.Sprintf(
		"Halo %s,\n\nTerima kasih telah mengajukan %s ke Ruang Aman. Pengajuan universitas Anda %s.\n",
		name, university, result,
	)
	if strings.TrimSpace(reviewNote) != "" {
		body += "\nCatatan dari peninjau: " + strings.TrimSpace(reviewNote) + "\n"
	}
	if status == "approved" {
		body += "\nAkun admin kampus Anda kini dapat digunakan untuk login sebagai Satgas.\n"
	} else {
		body += "\nAkun admin kampus tetap tidak aktif. Anda dapat menghubungi pengelola Ruang Aman jika memerlukan informasi lebih lanjut.\n"
	}
	body += "\nSalam,\nTim Ruang Aman"

	message := mail.NewMsg()
	if err := message.FromFormat(s.cfg.SMTPFromName, s.cfg.SMTPFromEmail); err != nil {
		return fmt.Errorf("alamat pengirim email tidak valid: %w", err)
	}
	if err := message.To(recipient); err != nil {
		return fmt.Errorf("alamat penerima email tidak valid: %w", err)
	}
	message.Subject(subject)
	message.SetBodyString(mail.TypeTextPlain, body)

	client, err := mail.NewClient(
		s.cfg.SMTPHost,
		mail.WithPort(port),
		mail.WithTLSPolicy(mail.TLSMandatory),
		mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover),
		mail.WithUsername(s.cfg.SMTPUsername),
		mail.WithPassword(s.cfg.SMTPPassword),
	)
	if err != nil {
		return fmt.Errorf("konfigurasi klien SMTP tidak valid: %w", err)
	}
	if err := client.DialAndSend(message); err != nil {
		return fmt.Errorf("pengiriman email status gagal: %w", err)
	}
	return nil
}
