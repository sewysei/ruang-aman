# Ruang Aman API — Dokumentasi Integrasi Frontend

Dokumen ini adalah referensi integrasi frontend untuk Backend REST API Ruang Aman.
Response di bawah mengikuti implementasi handler saat ini, bukan hanya daftar endpoint
di spesifikasi atau Postman.

## 1. Konfigurasi Dasar

| Environment | Base URL |
|---|---|
| Lokal | `http://localhost:5000` |
| Vercel | `https://ruang-aman-backend.vercel.app` |

Semua endpoint mengembalikan `Content-Type: application/json` pada response sukses.
Untuk endpoint yang menggunakan `http.Error`, response error saat ini berupa teks
`text/plain`; frontend sebaiknya menampilkan `message` jika tersedia dan menyediakan
fallback ke body teks.

### Header

```http
Authorization: Bearer <JWT>
Content-Type: application/json
```

`Authorization` opsional pada endpoint publik dan pelaporan. JWT berlaku selama 48 jam.
Frontend tidak perlu mengirim `Content-Type` sendiri untuk `FormData`; browser akan
menambahkan boundary multipart secara otomatis.

API juga menerima preflight `OPTIONS` dan mengizinkan metode `GET, POST, PUT, DELETE,
OPTIONS`. Response chat memiliki header `X-Analytics-Isolated: true`.

## 2. Status Route

### Route aktif pada router saat ini

| Method | Path | Akses |
|---|---|---|
| GET | `/` | Publik |
| GET | `/api/directory` | Publik |
| POST | `/api/auth/register` | Publik |
| POST | `/api/auth/login` | Publik |
| POST | `/api/reports/create` | Publik atau JWT |
| POST | `/api/reports/track` | Kode kasus + PIN |
| GET | `/api/reports/my-reports` | JWT pengguna |
| GET | `/api/articles` | Publik |
| GET | `/api/articles/{id}` | Publik |
| GET | `/api/public/education` | Publik |
| POST | `/api/vault/upload` | Publik |
| GET | `/api/chat/messages` | Kode kasus + PIN atau JWT Satgas |
| POST | `/api/chat/send` | Kode kasus + PIN atau JWT Satgas |
| GET | `/api/satgas/reports` | JWT `satgas` atau `super_admin` |
| GET | `/api/satgas/reports/{case_code}` | JWT `satgas` atau `super_admin` |
| POST | `/api/satgas/reports/update-status` | JWT `satgas` atau `super_admin` |
| POST | `/api/satgas/reports/notes` | JWT `satgas` atau `super_admin` |
| GET | `/api/admin/users` | JWT `super_admin` |
| POST | `/api/admin/users/toggle` | JWT `super_admin` |
| GET | `/api/admin/stats` | JWT `super_admin` |
| POST | `/api/admin/articles` | JWT `super_admin` |
| PUT | `/api/admin/articles/{id}` | JWT `super_admin` |
| DELETE | `/api/admin/articles/{id}` | JWT `super_admin` |
| POST | `/api/admin/directory` | JWT `super_admin` |
| PUT | `/api/admin/directory/{id}` | JWT `super_admin` |
| DELETE | `/api/admin/directory/{id}` | JWT `super_admin` |
| GET | `/uploads/{file}` | Publik, hanya fallback storage lokal |

### Status handler

Seluruh handler yang tersedia pada daftar endpoint aktif di atas sudah didaftarkan
ke router.

### Endpoint tambahan yang telah aktif

`/api/reports/delete` dan `/api/public/heatmap` telah terdaftar pada router.
`/api/public/education` menggunakan daftar artikel edukasi dari tabel `articles`.

## 3. Format Error dan Status HTTP

| Status | Arti umum |
|---:|---|
| 200 | Request berhasil |
| 201 | Resource berhasil dibuat |
| 400 | Body/form tidak valid atau field wajib tidak tersedia |
| 401 | Kredensial, PIN, JWT, atau akses chat tidak valid |
| 403 | Akun tidak aktif atau role tidak memiliki izin |
| 404 | Resource/route tidak ditemukan |
| 409 | Username sudah digunakan |
| 429 | Terlalu banyak percobaan PIN |
| 500 | Kesalahan server/storage |

Contoh error terstruktur:

```json
{
  "success": false,
  "message": "Silakan login terlebih dahulu untuk mengakses riwayat laporan Anda."
}
```

## 4. Health Check

### `GET /`

Response `200`:

```json
{
  "status": "OK",
  "message": "Ruang Aman API (Zero-Knowledge Privacy Active) berjalan normal.",
  "version": "1.0.0"
}
```

## 5. Direktori Bantuan

### `GET /api/directory`

Response `200`:

```json
{
  "success": true,
  "data": [
    {
      "id": "dir_123",
      "name": "Satgas PPKS",
      "category": "Satgas PPKS",
      "city_or_unit": "Kampus Utama",
      "phone": "021000000",
      "whatsapp": "628120000000",
      "service_hour": "24 jam",
      "description": "Layanan pendampingan",
      "is_emergency": false
    }
  ]
}
```

## 6. Autentikasi

### `POST /api/auth/register`

Request JSON:

```json
{
  "username": "pelapor_aman",
  "password": "rahasia123",
  "display_name": "Mawar (Samaran)",
  "email": "mawar@example.com",
  "phone": "081234567890"
}
```

`username` minimal 3 karakter dan `password` minimal 6 karakter. `display_name`
default ke username jika dikosongkan. Registrasi otomatis menghasilkan JWT.

Response `201`:

```json
{
  "success": true,
  "message": "Pendaftaran akun Ruang Aman berhasil.",
  "token": "<jwt>",
  "user": {
    "id": "usr_123",
    "username": "pelapor_aman",
    "display_name": "Mawar (Samaran)",
    "role": "pelapor",
    "email": "mawar@example.com",
    "phone": "081234567890"
  }
}
```

Error khusus: `400` body/validasi, `409` username telah digunakan.

### `POST /api/auth/login`

Request JSON:

```json
{
  "username": "pelapor_aman",
  "password": "rahasia123"
}
```

Response `200`:

```json
{
  "success": true,
  "token": "<jwt>",
  "user": {
    "id": "usr_123",
    "username": "pelapor_aman",
    "display_name": "Mawar (Samaran)",
    "role": "pelapor"
  }
}
```

Error: `401` kredensial tidak valid, `403` akun dinonaktifkan.

Role yang digunakan: `pelapor`, `saksi`, `satgas`, `super_admin`.

## 7. Pelaporan dan Pelacakan Kasus

### `POST /api/reports/create`

Gunakan `multipart/form-data`. Endpoint ini tidak memerlukan login. Jika JWT dikirim,
laporan dapat muncul pada riwayat akun melalui hash akun satu arah.

| Field | Tipe | Keterangan |
|---|---|---|
| `reporter_type` | text | `korban` atau `saksi`; default `korban` |
| `witness_relation` | text | Relasi saksi dengan korban, opsional |
| `privacy_mode` | text | `anonim`, `anonim_terlindung`, atau `teridentifikasi`; default `anonim` |
| `contact_name` | text | Kontak sukarela, opsional |
| `contact_channel` | text | Kanal kontak, opsional |
| `incident_category` | text | Kategori kejadian |
| `incident_time_range` | text | Waktu/rentang kejadian |
| `campus_area` | text | Area kampus |
| `location_detail` | text | Detail lokasi, opsional |
| `perpetrator_relation` | text | Relasi dengan pelaku, opsional |
| `description` | text | Narasi kejadian |
| `immediate_threat` | text | `"true"` atau `"false"` |
| `power_imbalance` | text | `"true"` atau `"false"` |
| `external_consent` | text | `"true"` atau `"false"` |
| `evidence_files` | file[] | Bukti opsional; total form maksimal 10 MB |
| `vault_key` | text | Token opsional dari `/api/vault/upload` untuk mengaitkan bukti pra-lapor |

Response `200`:

```json
{
  "success": true,
  "case_code": "RA-AB12-CD34",
  "pin": "123456",
  "message": "Laporan berhasil diamankan. Harap simpan Kode Kasus dan PIN di tempat yang aman."
}
```

`case_code` dan `pin` hanya dikembalikan saat laporan dibuat. Frontend wajib meminta
pengguna menyimpannya secara aman. Jangan mencatat PIN ke analytics atau log frontend.

### `POST /api/reports/track`

Request JSON:

```json
{
  "case_code": "RA-AB12-CD34",
  "pin": "123456"
}
```

Response `200`:

```json
{
  "success": true,
  "case_code": "RA-AB12-CD34",
  "status": "Diterima",
  "priority_level": "Sedang",
  "status_history": [],
  "evidence_count": 1
}
```

Error: `400` body tidak valid, `401` PIN salah, `404` kasus tidak ditemukan,
`429` terlalu banyak percobaan. Rate limiter di-reset setelah PIN benar.

### `GET /api/reports/my-reports`

Wajib menggunakan JWT:

```http
Authorization: Bearer <jwt>
```

Response `200`:

```json
{
  "success": true,
  "count": 1,
  "data": [
    {
      "id": "rpt_123",
      "case_code": "RA-AB12-CD34",
      "reporter_type": "korban",
      "privacy_mode": "anonim_terlindung",
      "incident_category": "Pelecehan Fisik",
      "description": "Narasi laporan",
      "risk_score": 40,
      "priority_level": "Sedang",
      "status": "Diterima",
      "evidence_files": [],
      "status_history": [],
      "created_at_iso": "2026-11-20T05:00:00Z",
      "updated_at_iso": "2026-11-20T05:00:00Z"
    }
  ]
}
```

Error `401` jika JWT tidak tersedia/valid.

## 8. Bentuk Data Bersama

### `Report`

Field yang mungkin dikembalikan: `id`, `case_code`, `reporter_type`,
`witness_relation`, `privacy_mode`, `contact_name`, `contact_channel`,
`incident_category`, `incident_time_range`, `time_of_day_band`, `campus_area`,
`location_detail`, `perpetrator_relation`, `description`, `chronology_narrative`,
`support_needs`, `immediate_threat`, `power_imbalance`, `repeat_abuse`,
`vulnerable_victim`, `risk_score`, `priority_level`, `status`,
`verification_status`, `external_consent`, `consent_scope`, `evidence_files`,
`status_history`, `created_at_iso`, dan `updated_at_iso`.

`pin_hash`/`reporter_account_hash` tidak pernah dikembalikan.

Status kasus: `Diterima`, `Ditinjau`, `Dalam Pendampingan`, `Selesai`.
Prioritas: `Darurat / Kritis`, `Tinggi`, `Sedang`, `Standar`.

### `EvidenceFile`

```json
{
  "id": "evd_123",
  "case_code": "RA-AB12-CD34",
  "file_name": "bukti.jpg",
  "file_url": "https://...",
  "cloudinary_public_id": "...",
  "mime_type": "image/jpeg",
  "file_size": 1024,
  "sha256_hash": "...",
  "uploaded_at_iso": "2026-11-20T05:00:00Z",
  "is_client_encrypted": false,
  "encryption_iv": "...",
  "description": "...",
  "storage_provider": "cloudinary"
}
```

## 9. Endpoint Handler yang Belum Aktif di Router

Kontrak berikut berlaku untuk implementasi handler saat ini, tetapi endpoint akan
`404` sampai didaftarkan pada router. Endpoint yang menggunakan JWT harus menerapkan
otorisasi role `satgas`/`super_admin` atau `super_admin` sesuai kebutuhan produk.

### `DELETE /api/reports/delete`

Request JSON:

```json
{ "case_code": "RA-AB12-CD34", "pin": "123456" }
```

Handler memverifikasi Kode Kasus dan PIN, kemudian menghapus laporan, status,
pesan chat, catatan internal, serta metadata dan berkas bukti terkait.

### `POST /api/vault/upload`

`multipart/form-data` dengan field file `evidence_file`.

Response handler `200`:

```json
{
  "success": true,
  "vault_key": "vk_123",
  "file_id": "evd_123",
  "message": "Bukti digital Anda (Pra-Lapor) berhasil diamankan dan dienkripsi."
}
```

### `GET /api/chat/messages?case_code={case_code}&pin={pin}`

Pelapor menggunakan `case_code` + `pin`; Satgas menggunakan JWT. Response handler:

```json
{
  "success": true,
  "data": [
    {
      "id": "msg_123",
      "case_code": "RA-AB12-CD34",
      "sender_role": "pelapor",
      "sender_alias": "Pelapor",
      "message": "Mohon informasi perkembangan.",
      "disguised_title": "",
      "created_at_iso": "2026-11-20T05:00:00Z"
    }
  ]
}
```

### `POST /api/chat/send`

Request JSON:

```json
{
  "case_code": "RA-AB12-CD34",
  "pin": "123456",
  "message": "Mohon informasi perkembangan."
}
```

`pin` dapat dikosongkan saat JWT Satgas/Super Admin digunakan. Response `200`:

```json
{
  "success": true,
  "data": {
    "id": "msg_123",
    "case_code": "RA-AB12-CD34",
    "sender_role": "pelapor",
    "sender_alias": "Pelapor",
    "message": "Mohon informasi perkembangan.",
    "created_at_iso": "2026-11-20T05:00:00Z"
  }
}
```

### `GET /api/public/heatmap`

Kontrak data yang disiapkan:

```json
{
  "k_anonymity_threshold": 5,
  "total_reports": 10,
  "visible_areas": [
    {
      "campus_area": "Gedung B",
      "report_count": 5,
      "meets_k_anonymity": true,
      "time_distribution": { "Malam": 3 },
      "risk_level": "Tinggi",
      "lat_offset": 0.001,
      "lng_offset": -0.001
    }
  ],
  "masked_areas_count": 1,
  "masked_reports_total": 2,
  "privacy_notice": "..."
}
```

### `GET /api/public/education`

Endpoint ini mengembalikan daftar artikel edukasi yang sama dengan
`GET /api/articles`. Tambahkan `?category=...` untuk memfilter kategori.

### Artikel Edukasi

`GET /api/articles` mengembalikan seluruh artikel dan mendukung filter
`?category=Keamanan%20Digital`. `GET /api/articles/{id}` mengembalikan satu artikel.

Super Admin dapat mengelola artikel dengan endpoint:

```http
POST   /api/admin/articles
PUT    /api/admin/articles/{id}
DELETE /api/admin/articles/{id}
```

Contoh body `POST` dan `PUT`:

```json
{
  "category": "Hak dan Perlindungan",
  "title": "Judul artikel",
  "short_description": "Ringkasan singkat untuk kartu artikel.",
  "content": "Isi lengkap materi edukasi.",
  "read_time_minutes": 6
}
```

### Endpoint Satgas

Semua endpoint berikut memerlukan `Authorization: Bearer <jwt>` dan idealnya role
`satgas` atau `super_admin`.

#### `GET /api/satgas/reports?status={status}&priority={priority}&category={category}`

Semua query bersifat opsional. Response:

```json
{ "success": true, "data": [ /* Report[] */ ] }
```

#### `GET /api/satgas/reports/{case_code}`

Response:

```json
{ "success": true, "data": { /* Report + internal_notes */ } }
```

`internal_notes` berisi `id`, `case_code`, `author_name`, `note`,
`verification_flag`, dan `created_at_iso`.

#### `POST /api/satgas/reports/update-status`

Request:

```json
{
  "case_code": "RA-AB12-CD34",
  "status": "Ditinjau",
  "verification_status": "Menunggu Verifikasi",
  "public_note": "Satgas sedang mendalami informasi laporan ini."
}
```

Response:

```json
{ "success": true, "message": "Status berhasil diperbarui" }
```

#### `POST /api/satgas/reports/notes`

Request:

```json
{
  "case_code": "RA-AB12-CD34",
  "note": "Catatan verifikasi internal.",
  "verification_flag": "VALID"
}
```

Response:

```json
{ "success": true, "message": "Catatan rahasia ditambahkan." }
```

### Endpoint Super Admin

Endpoint berikut memerlukan JWT role `super_admin`.

#### `GET /api/admin/users`

Response:

```json
{ "success": true, "data": [ /* User[] tanpa password_hash */ ] }
```

Field user: `id`, `username`, `display_name`, `email`, `phone`, `role`, `unit`,
`is_active`, `disguised_notification`, `history_lock_pin_set`, `created_at`.

#### `POST /api/admin/users/toggle`

Request:

```json
{ "user_id": "usr_123" }
```

Response:

```json
{ "success": true, "is_active": false }
```

#### `GET /api/admin/stats`

Response:

```json
{
  "success": true,
  "data": {
    "total_reports": 10,
    "status_distribution": { "Diterima": 4 },
    "priority_distribution": { "Sedang": 5 },
    "category_distribution": { "Pelecehan Fisik": 3 },
    "immediate_threat_count": 2,
    "total_satgas_users": 3
  }
}
```

## 10. Alur Integrasi yang Disarankan

1. Tampilkan `GET /api/directory` pada halaman bantuan.
2. Sediakan pelaporan anonim tanpa memaksa register.
3. Kirim `FormData` ke `/api/reports/create`.
4. Tampilkan dan minta pengguna menyimpan `case_code` dan `pin`.
5. Gunakan `/api/reports/track` untuk halaman pelacakan.
6. Untuk akun login, simpan JWT secara aman dan gunakan `/api/reports/my-reports`.
7. Jangan kirim PIN, narasi, atau data laporan ke analytics pihak ketiga.
8. Perlakukan endpoint pada bagian 9 sebagai belum tersedia sampai router backend
   mengaktifkannya.
