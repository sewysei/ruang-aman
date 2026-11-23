# Ruang Aman (Safe Space) - Backend API

Backend REST API Server untuk platform **Ruang Aman**: Sistem Pelaporan, Pendampingan, dan Dokumentasi Aman untuk Penanganan Kasus Kekerasan Seksual di Lingkungan Kampus / Institusi Pendidikan.

> **Catatan Cakupan (Scope)**: Repositori ini berfokus khusus pada pengembangan **Backend REST API (Go)**. Antarmuka pengguna (Frontend UI / Web / PWA) merupakan aplikasi klien terpisah yang mengonsumsi endpoint dari API ini.

---

## 📌 Dokumentasi & Aturan Proyek
- 📖 **Spesifikasi Teknis & Matriks Status Backend API**: [PROJECT_SPEC.md](file:///e:/Sekul/Kuliah/RuangAman/PROJECT_SPEC.md)
- 🤖 **Instruksi Khusus AI Assistant & Coding Guidelines**: [GEMINI.md](file:///e:/Sekul/Kuliah/RuangAman/GEMINI.md) / [AGENTS.md](file:///e:/Sekul/Kuliah/RuangAman/AGENTS.md)
- 📬 **Koleksi Postman API**: [postman_collection.json](file:///e:/Sekul/Kuliah/RuangAman/postman_collection.json)

---

## 📊 Matriks Status Implementasi Endpoint Backend API

### 1. Manajemen Pengguna dan Peran (RBAC)
- [x] **Akses Pelapor / Korban**: Endpoint `/api/reports/create`, `/api/reports/track`, `/api/reports/my-reports`, `/api/auth/register`, `/api/auth/login`.
- [x] **Pelaporan Saksi / Pendamping**: Backend mendukung `reporter_type: witness` & `witness_relation`.
- [x] **Model & Autentikasi Admin Satgas & Super Admin**: Hashing bcrypt/Argon2id, JWT Auth, peran RBAC (`pelapor`, `saksi`, `satgas`, `super_admin`).
- [x] **Endpoint Panel Satgas**: `GET /api/satgas/reports` (filter status & prioritas), `GET /api/satgas/reports/{case_code}`, `POST /api/satgas/reports/update-status`, `POST /api/satgas/reports/notes`.
- [x] **Endpoint Panel Super Admin**: `GET /api/admin/users`, `POST /api/admin/users/toggle`, `GET /api/admin/stats` (statistik agregat).
- [x] **Manajemen Direktori Layanan**: `POST /api/admin/directory`, `PUT /api/admin/directory/{id}`, `DELETE /api/admin/directory/{id}` khusus Super Admin.

### 2. Fitur Inti (MVP Backend)
- [x] **Mode Lapor Anonim vs Teridentifikasi**: Penanganan `privacy_mode` (`anonim`, `anonim_terlindung`, `teridentifikasi`).
- [x] **Generator Kode Kasus (`RA-XXXX-XXXX`) & PIN Rahasia**: Hashing Argon2id / bcrypt dengan rate limiter anti brute-force.
- [x] **Formulir Laporan Terpandu**: Endpoint multipart `/api/reports/create` (kategori, waktu, lokasi, relasi pelaku, narasi, bukti).
- [x] **Pelacakan Status Real-Time**: Endpoint `/api/reports/track` via Kode Kasus + PIN rahasia.
- [x] **Autentikasi Akun Fleksibel (Zero Barrier)**: Register & login bersifat opsional; pelaporan anonim tidak mewajibkan akun.
- [x] **Dasbor Riwayat Laporan Saya**: Endpoint `/api/reports/my-reports` berbasis hash HMAC akun.
- [x] **Direktori Bantuan**: Endpoint `/api/directory` (kontak Satgas, psikolog, hotline darurat).
- [x] **Chat Aman Dua Arah Kasus**: Endpoint `GET /api/chat/messages` dan `POST /api/chat/send` berbasis Kode Kasus + PIN / JWT Satgas.
- [x] **Endpoint Edukasi Publik**: `GET /api/public/education` (panduan hak korban, ragam kekerasan, dan SOP kampus).
- [x] **Artikel Edukasi**: `GET /api/articles` dan `GET /api/articles/{id}` untuk materi publik; `POST/PUT/DELETE /api/admin/articles/{id}` khusus Super Admin. Tersedia 10 artikel dummy dan dapat difilter dengan `?category=`.

### 3. Inovasi & Keamanan Data
- [x] **Hash Kriptografis SHA-256 & Cap Waktu ISO 8601 UTC**: Validasi integritas setiap berkas bukti di backend.
- [x] **Penyimpanan Berkas Bukti**: Integrasi Cloudinary Storage dengan fallback penyimpanan lokal.
- [x] **Penilai Risiko & Triase Otomatis**: Algoritma `security.CalculateTriageScore` otomatis menghitung bobot urgensi kasus.
- [x] **Dukungan Metadata Enkripsi Klien**: Penyimpanan flag `is_client_encrypted` & `encryption_iv` berkas bukti.
- [x] **Brankas Bukti Digital Mandiri (Pra-Lapor)**: Endpoint `POST /api/vault/upload` untuk menyimpan bukti sebelum pelaporan resmi.
- [x] **Peta Panas Anonim (Heatmap)**: Endpoint `GET /api/public/heatmap` agregasi area rawan dengan *k-anonymity* (min. 5 laporan).
- [x] **Hak Hapus & Penarikan Laporan**: Endpoint `DELETE /api/reports/delete` oleh pelapor (Kode Kasus + PIN).

### 4. Keamanan, Privasi, & Infrastruktur
- [x] **Minimasi Data (Zero IP Logging)**: Middleware `ZeroIPAndPrivacyMiddleware` otomatis menghapus IP, User-Agent, dan header pelacak.
- [x] **Kriptografi & Storage**: TLS, Object Storage Cloudinary, Argon2id, bcrypt, JWT, anti-caching header.
- [x] **Log Audit Akses Admin (Tamper-proof)**: Pencatatan append-only audit trail dengan rantai hash kriptografis (`AppendAuditLog`).
- [x] **Gerbang Persetujuan Eksplisit Korban**: Validasi field `external_consent` & `consent_scope` di backend.
- [x] **Isolasi Analitik Chat**: Header keamanan khusus chat (`X-Analytics-Isolated: true`, CSP ketat).
- [x] **Dual-Mode Deployment**: Dukungan server mandiri lokal (Port 5000 / auto-fallback) dan Vercel Serverless Function (`api/index.go`).

---

## 🚀 Cara Menjalankan Backend API

### 1. Lokal (Local Development)
```bash
# Pastikan konfigurasi .env sudah sesuai
go run main.go
# Server berjalan di http://localhost:5000
```

### 2. Deployment Vercel Serverless
Backend dikonfigurasi melalui `vercel.json` dan entrypoint `api/index.go`.
```bash
git push origin main
```
Live URL: `https://ruang-aman-backend.vercel.app`
