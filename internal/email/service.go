package email

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	mail "github.com/wneessen/go-mail"

	"ruangaman/internal/config"
)

type Service struct {
	cfg *config.Config
}

// SendVerificationLink mengirim tautan aktivasi akun tanpa data laporan atau identitas kasus.
func (s *Service) SendVerificationLink(recipient, name, link string) error {
	if s.cfg.SMTPHost == "" || s.cfg.SMTPUsername == "" || s.cfg.SMTPPassword == "" ||
		s.cfg.SMTPFromEmail == "" || s.cfg.SMTPFromName == "" {
		return fmt.Errorf("konfigurasi SMTP belum lengkap")
	}
	port, err := strconv.Atoi(s.cfg.SMTPPort)
	if err != nil {
		return fmt.Errorf("SMTP_PORT tidak valid: %w", err)
	}
	message := mail.NewMsg()
	if err := message.FromFormat(s.cfg.SMTPFromName, s.cfg.SMTPFromEmail); err != nil {
		return err
	}
	if err := message.To(recipient); err != nil {
		return err
	}
	message.Subject("Verifikasi email akun Ruang Aman")
	message.SetBodyString(mail.TypeTextHTML, verificationEmailHTML(name, link))
	client, err := mail.NewClient(s.cfg.SMTPHost, mail.WithPort(port), mail.WithTLSPolicy(mail.TLSMandatory),
		mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover), mail.WithUsername(s.cfg.SMTPUsername), mail.WithPassword(s.cfg.SMTPPassword))
	if err != nil {
		return err
	}
	return client.DialAndSend(message)
}

func verificationEmailHTML(name, link string) string {
	escapedName := html.EscapeString(name)
	escapedLink := html.EscapeString(link)
	return fmt.Sprintf(`<!doctype html>
<html lang="id">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"></head>
<body style="margin:0;padding:24px;background:#f4f7f6;font-family:Arial,sans-serif;color:#24343a;">
  <div style="max-width:560px;margin:0 auto;padding:32px;background:#ffffff;border-radius:12px;">
    <h1 style="font-size:22px;margin:0 0 24px;">Verifikasi email Ruang Aman</h1>
    <p>Halo %s,</p>
    <p>Terima kasih sudah mendaftar di Ruang Aman. Untuk mengaktifkan login akun, silakan verifikasi email Anda dalam 30 menit.</p>
    <p style="margin:30px 0;"><a href="%s" style="display:inline-block;padding:14px 24px;border-radius:8px;background:#176b62;color:#ffffff;text-decoration:none;font-weight:bold;">Verifikasi Email</a></p>
    <p>Jika tombol tidak terbuka, <a href="%s" style="color:#176b62;">klik di sini</a>.</p>
    <p style="font-size:14px;color:#5a6c70;">Jika Anda tidak mendaftar, abaikan email ini. Anda tetap dapat membuat laporan tanpa akun.</p>
    <p>Salam,<br>Tim Ruang Aman</p>
  </div>
</body>
</html>`, escapedName, escapedLink, escapedLink)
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
		body += "\nAkun admin kampus Anda kini dapat digunakan untuk login sebagai Admin.\n"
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

// SendDisguisedNotification mengirimkan notifikasi netral tanpa konten sensitif untuk melindungi privasi korban
func (s *Service) SendDisguisedNotification(recipient, caseCode, title, detail string) error {
	if s.cfg.SMTPHost == "" || s.cfg.SMTPUsername == "" || s.cfg.SMTPPassword == "" ||
		s.cfg.SMTPFromEmail == "" || s.cfg.SMTPFromName == "" {
		return fmt.Errorf("konfigurasi SMTP belum lengkap")
	}
	port, err := strconv.Atoi(s.cfg.SMTPPort)
	if err != nil {
		return fmt.Errorf("SMTP_PORT tidak valid: %w", err)
	}

	subject := strings.TrimSpace(title)
	if subject == "" {
		subject = fmt.Sprintf("Pembaruan Informasi Layanan Administrasi Kampus (Ref: %s)", caseCode)
	}

	body := fmt.Sprintf(
		"Halo,\n\nTerdapat pembaruan informasi administrasi kampus terkait tiket layanan nomor referensi %s.\n",
		caseCode,
	)
	if strings.TrimSpace(detail) != "" {
		body += fmt.Sprintf("\nInformasi: %s\n", strings.TrimSpace(detail))
	}
	body += "\nSilakan periksa portal layanan kampus untuk informasi lebih lanjut.\n\nSalam,\nTim Layanan Kampus"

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
	return client.DialAndSend(message)
}
