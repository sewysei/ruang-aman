# Spesifikasi dan Status Implementasi Ruang Aman

Status audit: **23 November 2026**

Ruang Aman adalah backend REST API Go untuk pelaporan, pendampingan, dokumentasi bukti, triase risiko, chat terikat kasus, dan manajemen penanganan kekerasan seksual di kampus.

## Ruang Lingkup

- Backend REST API Go; bukan aplikasi frontend.
- Pelaporan mendukung mode anonim, anonim terlindung, dan teridentifikasi.
- Registrasi dan login bersifat opsional; pelaporan tetap dapat dilakukan oleh tamu.
- Data pribadi pelapor diminimalkan, terutama pada mode anonim.
- Bukti digital memiliki integritas SHA-256 dan metadata waktu UTC ISO 8601.
- Tindakan administratif dicatat dalam audit trail berantai hash.

## Matriks Endpoint

| Modul | Metode dan Endpoint | Status | Akses dan catatan |
|---|---|---|---|
| Health Check | `GET /` | Selesai | Status server dan versi. |
| Direktori Bantuan | `GET /api/directory?category=&city=` | Selesai | Filter kategori/kota opsional. |
| Registrasi | `POST /api/auth/register` | Selesai | Opsional; menghasilkan JWT. |
| Login | `POST /api/auth/login` | Selesai | Mendukung role pelapor, saksi, satgas, super_admin. |
| Buat Laporan | `POST /api/reports/create` | Selesai | `multipart/form-data`; meliputi laporan, bukti, vault key, dan triase. |
| Pelacakan | `POST /api/reports/track` | Selesai | Membutuhkan kode kasus dan PIN; anti brute-force. |
| Riwayat Saya | `GET /api/reports/my-reports` | Selesai | JWT; daftar berdasarkan pengenal akun HMAC. |
| Hapus Laporan | `DELETE /api/reports/delete` | Selesai | Membutuhkan kode kasus dan PIN; menghapus laporan serta relasinya. |
| Brankas Bukti | `POST /api/vault/upload` | Selesai | Unggah bukti pra-lapor dan menghasilkan vault token. |
| Chat - Baca | `GET /api/chat/messages` | Selesai | JWT pemilik laporan atau kode kasus+PIN untuk pelapor; JWT Satgas untuk petugas. |
| Chat - Kirim | `POST /api/chat/send` | Selesai | JWT pemilik laporan atau kode kasus+PIN untuk pelapor; JWT Satgas untuk petugas. Mendukung teks JSON, `vault_key`, dan lampiran `multipart/form-data` ke Cloudinary. |
| Artikel Publik | `GET /api/articles?category=` | Selesai | Daftar artikel, filter kategori opsional. |
| Detail Artikel | `GET /api/articles/{id}` | Selesai | Detail artikel publik. |
| Edukasi Publik | `GET /api/public/education?category=` | Selesai | Mengembalikan daftar artikel edukasi. |
| Peta Panas | `GET /api/public/heatmap?k=5` | Selesai | Hanya area yang memenuhi ambang k-anonymity ditampilkan. |
| Satgas - Daftar | `GET /api/satgas/reports?status=&priority=&category=` | Selesai | JWT `satgas` atau `super_admin`. |
| Satgas - Detail | `GET /api/satgas/reports/{case_code}` | Selesai | JWT `satgas` atau `super_admin`. |
| Satgas - Status | `POST /api/satgas/reports/update-status` | Selesai | Perbarui status dan catatan publik. |
| Satgas - Catatan | `POST /api/satgas/reports/notes` | Selesai | Catatan internal rahasia. |
| Admin - Pengguna | `GET /api/admin/users` | Selesai | Daftar akun; JWT `super_admin`. |
| Admin - Buat Pengguna | `POST /api/admin/users` | Selesai | Tambah akun Satgas/Super Admin/Pelapor/Saksi; JWT `super_admin`. |
| Admin - Toggle Pengguna | `POST /api/admin/users/toggle` | Selesai | Aktif/nonaktif akun; JWT `super_admin`. |
| Admin - Statistik | `GET /api/admin/stats` | Selesai | Statistik agregat tanpa data pribadi. |
| Admin - Buat Direktori | `POST /api/admin/directory` | Selesai | JWT `super_admin`. |
| Admin - Ubah Direktori | `PUT /api/admin/directory/{id}` | Selesai | JWT `super_admin`. |
| Admin - Hapus Direktori | `DELETE /api/admin/directory/{id}` | Selesai | JWT `super_admin`. |
| Admin - Buat Artikel | `POST /api/admin/articles` | Selesai | JWT `super_admin`. |
| Admin - Ubah Artikel | `PUT /api/admin/articles/{id}` | Selesai | JWT `super_admin`. |
| Admin - Hapus Artikel | `DELETE /api/admin/articles/{id}` | Selesai | JWT `super_admin`. |
| Berkas Lokal | `GET /uploads/{file}` | Selesai | Fallback HTTP untuk berkas yang tersimpan lokal. |

## Spesifikasi Teknis

### Format dan Privasi

- Kode kasus menggunakan format `RA-XXXX-XXXX`.
- PIN dibuat acak, hanya dikembalikan saat laporan dibuat, dan disimpan sebagai hash.
- Bukti dihitung `SHA-256` serta dicatat timestamp `uploaded_at_iso` dalam format UTC.
- Berkas mendukung penyimpanan Cloudinary dan fallback penyimpanan lokal/in-memory.
- Mode lapor anonim tidak boleh mencatat IP, User-Agent, atau sidik jari browser.
- Chat tidak boleh mengirim data kasus ke analitik pihak ketiga.

### RBAC

- `pelapor`: akses riwayat akun dan laporan teridentifikasi milik akun.
- `saksi`: dapat membuat laporan dengan relasi saksi.
- `satgas`: akses `/api/satgas/*`.
- `super_admin`: akses `/api/satgas/*` dan seluruh `/api/admin/*`.

Token menggunakan header `Authorization: Bearer <jwt>`, masa berlaku 48 jam.

### Triase Otomatis

Skor triase berkisar 0-100:

| Kondisi | Prioritas |
|---|---|
| Skor >= 75 atau ancaman segera | `Darurat / Kritis` |
| Skor 55-74 | `Tinggi` |
| Skor 35-54 | `Sedang` |
| Skor < 35 | `Standar` |

### Integritas Audit

Setiap tindakan administratif dicatat pada audit trail dengan rantai hash:

```text
SHA256(prev_hash | actor_id | action | target_case_code | details | created_at_iso)
```

## Deployment

- Jalankan lokal menggunakan `main.go` dan `internal/app/app.go`.
- Jalankan serverless melalui `api/index.go`.
- Konfigurasi CORS mendukung `GET, POST, PUT, DELETE, OPTIONS`.
- Middleware global menerapkan CORS, perlindungan privasi, dan autentikasi opsional.
