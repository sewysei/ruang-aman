# SPESIFIKASI PROYEK & STATUS IMPLEMENTASI: RUANG AMAN (BACKEND API)
> Platform Pelaporan, Pendampingan, dan Dokumentasi Aman untuk Penanganan Kasus Kekerasan Seksual di Lingkungan Kampus / Institusi Pendidikan.

---

## 1. Ringkasan & Ruang Lingkup (Scope)
Repositori ini dikhususkan untuk pengembangan **Backend REST API Server (Go)** dari platform **Ruang Aman**. Backend ini bertindak sebagai pusat layanan data, keamanan kriptografis, alur verifikasi kasus, triase risiko otomatis, dan privasi tingkat tinggi yang melayani klien antarmuka pengguna (Frontend Web / PWA) sebagai konsumsi API terpisah.

### Prinsip Fundamental Arsitektur Backend:
1. **Trauma-Informed & Non-Victim Blaming**: Respons error dan notifikasi backend dirancang empatik dan tidak menghakimi.
2. **Zero-Knowledge Privacy & Zero IP Logging**: Sistem backend sama sekali tidak mencatat alamat IP, User-Agent, atau sidik jari jaringan pelapor pada rute anonim (`ZeroIPAndPrivacyMiddleware`).
3. **Kriptografi & Integritas Bukti**: Hashing PIN dengan Argon2id / bcrypt, cap waktu ISO 8601 UTC, hash berkas SHA-256, rantai hash audit tamper-proof, dan enkripsi HMAC pengenal akun anonim.
4. **Privasi Agregat (*k-anonymity*)**: Peta panas kampus hanya menampilkan statistik agregat jika memenuhi ambang batas minimum (minimal 5 laporan) agar identitas korban tidak dapat diidentifikasi secara spasial.

---

## 2. Matriks Status Implementasi Endpoint Backend API

Status audit terkini per **18 November 2026**:

| Modul / Fitur | Endpoint & Metode HTTP | Status Backend | Keterangan & Catatan Teknis |
| :--- | :--- | :---: | :--- |
| **Health Check** | `GET /` | ✅ Selesai | Cek status server & uptime. |
| **Registrasi Akun (Opsional)** | `POST /api/auth/register` | ✅ Selesai | Pendaftaran akun pelapor/saksi sukarela (zero barrier). |
| **Login Pengguna / Satgas** | `POST /api/auth/login` | ✅ Selesai | Otentikasi JWT (pelapor, satgas, super_admin). |
| **Buat Laporan Baru** | `POST /api/reports/create` | ✅ Selesai | Menerima form multipart: narasi, kategori, bukti, kalkulasi triase skor otomatis. |
| **Pelacakan Status Kasus** | `POST /api/reports/track` | ✅ Selesai | Cek progres status real-time via Kode Kasus + PIN dengan anti brute-force rate limiter. |
| **Riwayat Laporan Saya** | `GET /api/reports/my-reports` | ✅ Selesai | Daftar laporan milik akun login via HMAC hash terenkripsi tanpa membuka identitas. |
| **Direktori Bantuan** | `GET /api/directory` | ✅ Selesai | Daftar kontak Satgas, konselor psikologis, LBH, dan hotline darurat. |
| **Panel Satgas: Daftar Laporan** | `GET /api/satgas/reports` | ✅ Selesai | Menampilkan daftar laporan dengan filter status, kategori, dan prioritas urgensi (JWT Satgas). |
| **Panel Satgas: Detail Kasus** | `GET /api/satgas/reports/{case_code}` | ✅ Selesai | Mengambil detail lengkap kasus untuk penanganan Satgas (JWT Satgas). |
| **Panel Satgas: Update Status** | `POST /api/satgas/reports/update-status` | ✅ Selesai | Mengubah status penanganan (`Diterima`, `Ditinjau`, `Dalam Pendampingan`, `Selesai`) + catatan publik. |
| **Panel Satgas: Catatan Internal** | `POST /api/satgas/reports/notes` | ✅ Selesai | Menambahkan catatan verifikasi rahasia yang hanya bisa dibaca oleh Satgas. |
| **Panel Super Admin: Manajemen Akun** | `GET /api/admin/users`, `POST /api/admin/users/toggle` | ✅ Selesai | Daftar akun Satgas & pengaktifan/penonaktifan anggota Satgas (JWT Super Admin). |
| **Panel Super Admin: Statistik Agregat** | `GET /api/admin/stats` | ✅ Selesai | Statistik metrik kampus tanpa memuat data pribadi. |
| **Panel Super Admin: Manajemen Layanan Bantuan** | `POST/PUT/DELETE /api/admin/directory/{id}` | ✅ Selesai | Menambah, memperbarui, dan menghapus layanan pada direktori bantuan (JWT Super Admin). |
| **Chat Kasus: Baca Pesan** | `GET /api/chat/messages` | ✅ Selesai | Mengambil riwayat pesan obrolan rahasia berdasarkan Kode Kasus + PIN (pelapor) atau JWT (Satgas). |
| **Chat Kasus: Kirim Pesan** | `POST /api/chat/send` | ✅ Selesai | Mengirim pesan dua arah terisolasi dari analitik pihak ketiga. |
| **Brankas Bukti Digital Mandiri** | `POST /api/vault/upload` | ✅ Selesai | Unggah berkas bukti pra-lapor (menghasilkan vault token untuk klaim saat lapor resmi). |
| **Peta Panas Anonim (Heatmap)** | `GET /api/public/heatmap` | ✅ Selesai | Agregasi lokasi rawan kampus dengan aturan *k-anonymity* (ambang minimum >= 5 laporan). |
| **Hak Hapus / Tarik Laporan** | `DELETE /api/reports/delete` | ✅ Selesai | Memberikan kendali penuh kepada pelapor untuk menghapus laporan beserta seluruh bukti & riwayat. |
| **Edukasi Hak & Alur Publik** | `GET /api/public/education` | ✅ Selesai | Menyajikan materi panduan hak korban, ragam kekerasan, dan alur SOP kampus. |
| **Artikel Edukasi & Manajemen Konten** | `GET /api/articles`, `GET /api/articles/{id}`, `POST/PUT/DELETE /api/admin/articles/{id}` | ✅ Selesai | Daftar artikel publik berfilter kategori dan CRUD artikel khusus Super Admin. Sepuluh artikel dummy tersedia saat inisialisasi. |

---

## 3. Spesifikasi Teknis Endpoint Backend

### 3.1. Autentikasi & RBAC
- **Peran (Roles)**:
  - `pelapor`: Korban kekerasan seksual yang melapor sukarela.
  - `saksi`: Pihak ketiga / pendamping yang melapor atas nama korban.
  - `satgas`: Anggota Satuan Tugas PPKS penanganan kasus kampus.
  - `super_admin`: Administrator sistem / Rektorat untuk monitoring kebijakan dan akun Satgas.
- **Header Keamanan**:
  - `Authorization: Bearer <jwt_token>` (opsional untuk rute publik/lapor, wajib untuk rute `/api/satgas/*` dan `/api/admin/*`).

### 3.2. Penilai Risiko & Triase Otomatis (`security.CalculateTriageScore`)
Backend secara otomatis menghitung skor urgensi kasus (0-100) dan menentukan level prioritas:
- Skor >= 75 atau `immediate_threat == true`: **"Darurat / Kritis"** (dinaikkan ke antrean teratas Satgas).
- Skor 55 - 74: **"Tinggi"**.
- Skor 35 - 54: **"Sedang"**.
- Skor < 35: **"Standar"**.

### 3.3. Integritas Bukti & Penyimpanan Berkas
- Setiap bukti yang diterima via multipart diproses ke Cloudinary Storage (atau fallback folder lokal).
- Dihitung `sha256_hash` dari payload berkas dan dicatat `uploaded_at_iso` (ISO 8601 UTC).
- Field `is_client_encrypted` dan `encryption_iv` didukung di database untuk berkas yang dienkripsi browser.

### 3.4. Log Audit Anti-Manipulasi (Tamper-Proof Audit Trail)
Setiap tindakan administratif Satgas dan Super Admin dicatat dalam tabel `audit_logs` dengan rantai hash SHA-256 (`ComputeAuditIntegrityHash`):
```text
integrity_hash = SHA256(prev_hash | actor_id | action | target_case_code | details | created_at_iso)
```

---

## 4. Status Penyelesaian Backend (100% Selesai)
Seluruh paket handler telah selesai diimplementasikan:
1. ✅ **Paket Handler Satgas (`internal/handlers/satgas_handler.go`)**
2. ✅ **Paket Handler Admin (`internal/handlers/admin_handler.go`)**
3. ✅ **Paket Handler Chat Kasus (`internal/handlers/chat_handler.go`)**
4. ✅ **Paket Handler Brankas Bukti (`internal/handlers/vault_handler.go`)**
5. ✅ **Peta Panas & Fitur Publik (`internal/handlers/public_handler.go`)**
