# Dokumentasi Integrasi API Ruang Aman

Dokumen ini mengikuti router Go yang aktif pada `internal/app/app.go`.

## Konfigurasi Dasar

| Environment | Base URL |
|---|---|
| Lokal | `http://localhost:<port>` |
| Vercel | `https://ruang-aman-backend.vercel.app` |

### Header

```http
Authorization: Bearer <jwt>
Content-Type: application/json
```

- `Authorization` opsional untuk laporan publik. Jika dikirim, JWT harus valid; token invalid/expired akan ditolak agar laporan tidak tersimpan sebagai anonim tanpa disadari.
- JWT berlaku 48 jam.
- Untuk `multipart/form-data`, browser harus membentuk header dan boundary secara otomatis.
- CORS mengizinkan `GET, POST, PUT, DELETE, OPTIONS`.
- Middleware privasi menghapus konteks pelacak pada alur anonim.
- Endpoint chat menambahkan header isolasi analitik.

## Ringkasan Endpoint Aktif

| Metode | Endpoint | Akses |
|---|---|---|
| GET | `/` | Publik |
| GET | `/api/directory?university_id=&category=&city=&page=&limit=` | Publik; `university_id` wajib; pagination |
| GET | `/api/locations?university_id=&page=&limit=` | Publik; lokasi kejadian kampus (`university_id` wajib); pagination |
| GET | `/api/provinces` | Publik; semua provinsi |
| GET | `/api/cities?province_id=` | Publik; kabupaten/kota, dapat difilter berdasarkan provinsi |
| GET | `/api/universities?page=&limit=` | Publik; daftar universitas aktif; pagination |
| GET | `/api/universities/applications/template` | Publik; template DOCX |
| POST | `/api/universities/applications` | Publik; data kampus + akun admin + dokumen bertanda tangan |
| POST | `/api/auth/register` | Publik; membuat akun belum terverifikasi tanpa JWT |
| POST | `/api/auth/verification/send` | Publik; kirim ulang tautan verifikasi 30 menit |
| GET | `/api/auth/verify-email?token=` | Publik; aktivasi email sekali pakai lalu redirect ke halaman login |
| POST | `/api/auth/login` | Publik; akun baru wajib verifikasi email |
| POST | `/api/auth/profile/history-lock` | JWT pengguna; atur / hapus PIN kunci riwayat |
| PUT | `/api/auth/university` | JWT pelapor/saksi |
| POST | `/api/reports/create` | Publik atau JWT; dukungan `location_id` & multi `vault_keys` |
| POST | `/api/public/track` | Publik; kode kasus + PIN |
| POST | `/api/user/track` | JWT pelapor/saksi; tracking laporan milik akun tanpa PIN kasus |
| GET | `/api/reports/my-reports?page=&limit=` | JWT; daftar laporan akun; pagination; terproteksi HTTP 423 jika kunci riwayat aktif |
| GET | `/api/user/my-reports/info` | JWT pelapor/saksi; universitas dan status kunci riwayat |
| POST | `/api/reports/my-reports/unlock` | JWT; buka kunci riwayat laporan via PIN |
| DELETE | `/api/reports/delete` | Kode kasus + PIN |
| POST | `/api/vault/upload` | Publik; simpan bukti pra-lapor dan kembalikan `vault_key` |
| GET | `/api/vault/{vault_key}` | Pemegang `vault_key`; ambil metadata dan URL bukti pra-lapor |
| GET | `/api/chat/messages?case_code=&page=&limit=` | JWT pemilik laporan atau kode kasus+PIN; JWT Satgas; pagination dan otomatis menandai `is_read` |
| POST | `/api/chat/send` | JWT pemilik laporan atau kode kasus+PIN; JWT Satgas; multi `vault_keys` & notifikasi tersamar |
| POST | `/api/chat/read` | Kode kasus+PIN atau JWT; tandai pesan terbaca |
| GET | `/api/chat/stream?case_code=&pin=` | Kode kasus+PIN atau JWT; streaming pesan chat Server-Sent Events (SSE) real-time |
| GET | `/api/articles?category=&page=&limit=` | Publik; pagination |
| GET | `/api/articles/{id}` | Publik |
| GET | `/api/public/education?category=&page=&limit=` | Publik; pagination |
| GET | `/api/user/heatmap?k=5` | JWT pelapor/saksi; universitas afiliasi akun |
| GET | `/api/satgas/heatmap?k=5` | JWT Satgas; universitas afiliasi akun |
| GET | `/api/admin/heatmap?k=5` | JWT admin; universitas afiliasi akun |
| GET | `/api/superadmin/heatmap?university_id=&k=5` | JWT Super Admin; `university_id` wajib |
| GET | `/api/satgas/stats` | JWT `satgas`; statistik universitas afiliasi tanpa `total_satgas_users` |
| GET | `/api/satgas/reports?page=&limit=&search=` | JWT `satgas` atau `super_admin`; pagination, filter, pencarian, & metadata paginasi |
| GET | `/api/satgas/reports/export?year=` | JWT `satgas` atau `super_admin`; unduh CSV agregat kasus tanpa PII |
| GET | `/api/satgas/reports/{case_code}` | JWT `satgas` atau `super_admin` |
| POST | `/api/satgas/reports/update-status` | JWT `satgas` atau `super_admin`; memicu notifikasi tersamar ke email pelapor |
| POST | `/api/satgas/reports/notes` | JWT `satgas` atau `super_admin` |
| GET | `/api/superadmin/audit/verify` | JWT `super_admin`; periksa integritas rantai hash audit log (tamper-proof) |
| GET/POST | `/api/internal/cron/purge-vault?days=14` | Vercel Cron: Bearer `CRON_SECRET` pada GET; manual: `X-Cron-Secret` atau JWT `super_admin` |
| GET | `/api/superadmin/users?page=&limit=` | JWT `super_admin`; seluruh pengguna; pagination |
| GET | `/api/superadmin/users/{id}?page=&limit=` | JWT `super_admin`; detail user berdasarkan ID atau daftar user berdasarkan university ID; pagination untuk daftar |
| POST | `/api/superadmin/users` | JWT `super_admin` |
| POST | `/api/superadmin/users/toggle` | JWT `super_admin` |
| GET | `/api/superadmin/stats` | JWT `super_admin`; global dan statistik per universitas |
| GET | `/api/superadmin/universities` | JWT `super_admin` |
| GET | `/api/superadmin/universities/{id}` | JWT `super_admin`; detail profil, admin, dan lokasi universitas |
| POST | `/api/superadmin/universities` | JWT `super_admin`; `admin_user_id` wajib |
| PUT | `/api/superadmin/universities/{id}/admin` | JWT `super_admin`; menetapkan/mengganti admin |
| GET | `/api/superadmin/university-applications?page=&limit=` | JWT `super_admin`; pagination |
| GET | `/api/superadmin/university-applications/{id}` | JWT `super_admin`; detail pengajuan tanpa isi dokumen |
| POST | `/api/superadmin/university-applications/{id}/review` | JWT `super_admin` |
| GET | `/api/superadmin/university-applications/{id}/document` | JWT `super_admin`; dokumen privat |
| POST | `/api/superadmin/university-applications/{id}/notify` | JWT `super_admin`; kirim ulang email status |
| PUT | `/api/superadmin/users/{id}/university` | JWT `super_admin`; khusus akun Satgas |
| PUT | `/api/superadmin/reports/{case_code}/university` | JWT `super_admin`; hanya laporan lama tanpa universitas |
| GET | `/api/superadmin/directory?university_id=&page=&limit=` | JWT `super_admin`; seluruh direktori; pagination |
| GET | `/api/superadmin/directory/{id}` | JWT `super_admin`; detail layanan bantuan berdasarkan ID |
| POST | `/api/superadmin/directory` | JWT `super_admin` |
| PUT | `/api/superadmin/directory/{id}` | JWT `super_admin` |
| DELETE | `/api/superadmin/directory/{id}` | JWT `super_admin` |

| GET/POST | `/api/superadmin/article-categories` | JWT `super_admin`; daftar/buat kategori |
| GET/PUT/DELETE | `/api/superadmin/article-categories/{name}` | JWT `super_admin`; detail/ganti nama/hapus kategori |
| GET | `/api/superadmin/articles/{id}` | JWT `super_admin`; detail artikel berdasarkan ID |
| POST | `/api/superadmin/articles` | JWT `super_admin`; kategori wajib terdaftar, `multipart/form-data` dengan file `thumbnail` opsional |
| PUT | `/api/superadmin/articles/{id}` | JWT `super_admin`; `multipart/form-data` dengan file `thumbnail` opsional |
| DELETE | `/api/superadmin/articles/{id}` | JWT `super_admin` |
| GET | `/api/admin/university` | JWT `admin`; profil universitas sendiri |
| GET | `/api/admin/users?page=&limit=` | JWT `admin`; pengguna universitas admin; pagination |
| GET | `/api/admin/stats` | JWT `admin`; statistik universitas sendiri |
| GET | `/api/admin/universities/{id}` | JWT `admin`; profil universitas sendiri berdasarkan ID |
| GET | `/api/admin/satgas?page=&limit=` | JWT `admin`; daftar Satgas universitas; pagination |
| POST | `/api/admin/satgas` | JWT `admin`; tambah Satgas universitas sendiri |
| PUT | `/api/admin/satgas/{id}` | JWT `admin`; ubah Satgas universitas sendiri |
| POST | `/api/admin/satgas/{id}/toggle` | JWT `admin`; aktif/nonaktif Satgas universitas sendiri |
| GET | `/api/admin/directory/{id}` | JWT `admin`; detail direktori universitas sendiri |
| POST | `/api/admin/directory` | JWT `admin`; tambah direktori universitas sendiri |
| PUT | `/api/admin/directory/{id}` | JWT `admin`; ubah direktori universitas sendiri |
| DELETE | `/api/admin/directory/{id}` | JWT `admin`; hapus direktori universitas sendiri |
| GET | `/api/admin/locations?page=&limit=` | JWT `admin`; lokasi kejadian universitas sendiri; pagination |
| GET | `/api/admin/locations/{id}` | JWT `admin`; detail lokasi universitas sendiri |
| POST | `/api/admin/locations` | JWT `admin`; tambah lokasi kejadian universitas sendiri |
| PUT | `/api/admin/locations/{id}` | JWT `admin`; ubah lokasi kejadian universitas sendiri |
| DELETE | `/api/admin/locations/{id}` | JWT `admin`; hapus lokasi kejadian universitas sendiri |
| GET | `/uploads/{file}` | Publik untuk fallback lokal |

## Role dan Afiliasi Universitas

- `super_admin` mengelola semua universitas melalui `/api/superadmin/*` dan dapat menetapkan atau mengganti admin aktif serta mengelola lokasi kejadian seluruh kampus.
- `admin` terikat pada satu `university_id` dan hanya dapat mengelola Satgas, direktori bantuan, serta master lokasi kejadian di universitas tersebut melalui `/api/admin/*`. Cakupan diambil dari akun yang tervalidasi; ID universitas lain ditolak.
- Setiap universitas baru dibuat bersama akun admin aktif. Persetujuan pengajuan universitas mengaktifkan pemohon sebagai admin. Universitas lama yang belum mempunyai admin perlu ditetapkan oleh Super Admin.
- Admin kampus dapat menonaktifkan Satgas untuk mengurangi akses tanpa menghapus akun atau riwayat penanganan. Role `admin` tidak memberikan akses penanganan laporan seperti role `satgas`.
- Master lokasi kejadian kampus dikelola per universitas oleh admin kampus. Saat melapor, pelapor memilih titik lokasi resmi (`location_id`) yang menjadi acuan akurat pembentukan peta panas agregat (heatmap).

## Format Status dan Error

| Status | Arti |
|---:|---|
| 200 | Berhasil |
| 201 | Resource berhasil dibuat |
| 400 | JSON/form tidak valid, field wajib tidak lengkap, PIN pelacakan kasus tidak cocok, atau PIN Kunci Riwayat salah |
| 401 | JWT atau kredensial autentikasi akun tidak valid |
| 403 | Akun dinonaktifkan atau role tidak berwenang |
| 404 | Resource tidak ditemukan |
| 409 | Username sudah digunakan |
| 429 | Terlalu banyak percobaan PIN |
| 500 | Kesalahan server atau penyimpanan |

Contoh error:

```json
{
  "success": false,
  "message": "Silakan login terlebih dahulu untuk mengakses riwayat laporan Anda."
}
```

Sebagian endpoint lama menggunakan `text/plain` melalui `http.Error`. Frontend sebaiknya membaca `message` ketika tersedia dan menampilkan body sebagai fallback.

## Health Check

### `GET /`

```json
{
  "status": "OK",
  "message": "Ruang Aman API (Zero-Knowledge Privacy Active) berjalan normal.",
  "version": "1.0.0"
}
```

## Direktori Bantuan

### `GET /api/directory`

`university_id` wajib; `category` dan `city` opsional:

```text
GET /api/directory?university_id=uni_123&category=&city=
```

Response:

```json
{
  "success": true,
  "data": [
    {
      "id": "dir_123",
      "university_id": "uni_123",
      "name": "Satgas PPKS",
      "category": "Satgas PPKS",
      "city_or_unit": "Kampus Utama",
      "phone": "021000000",
      "whatsapp": "628120000000",
      "service_days": "Senin-Jumat",
      "service_start_time": "08:00",
      "service_end_time": "16:00",
      "description": "Layanan pendampingan",
      "is_emergency": false
    }
  ]
}
```

Response hanya berisi layanan dari universitas aktif yang dipilih. Entri direktori lama tanpa `university_id` tidak tampil pada endpoint publik; Super Admin dapat menetapkan kampusnya dengan memperbarui entri.

Admin universitas mengelola direktori sendiri melalui `POST /api/admin/directory`, `PUT /api/admin/directory/{id}`, dan `DELETE /api/admin/directory/{id}`. Backend mengambil `university_id` dari akun admin dan menolak perubahan lintas universitas.

Super Admin dapat melihat seluruh direktori melalui `GET /api/superadmin/directory` atau direktori satu universitas melalui `GET /api/superadmin/directory/{university_id}`. Tidak ada query parameter `university_id`; gunakan path parameter. Pembuatan atau perubahan entri oleh Super Admin harus menyertakan `university_id`.

## Master Lokasi Kejadian Kampus

Admin setiap universitas dapat mengelola titik-titik lokasi kejadian kampus (misalnya gedung perkuliahan, area parkir, perpustakaan, asrama, kantin) untuk universitasnya masing-masing. Pelapor memilih lokasi kejadian dari daftar resmi ini saat membuat laporan, yang nantinya menjadi acuan penghitungan titik pada peta panas (heatmap).

### `GET /api/locations`

Endpoint publik untuk mendapatkan daftar lokasi kejadian resmi pada universitas yang dipilih. Parameter `university_id` wajib disertakan.

```text
GET /api/locations?university_id=uni_123
```

Response:

```json
{
  "success": true,
  "data": [
    {
      "id": "loc_123",
      "university_id": "uni_123",
      "name": "Area Parkir Timur Gedung B",
      "latitude": -6.891234,
      "longitude": 107.610567,
      "description": "Area parkir dekat pos satpam motor",
      "created_at_iso": "2026-11-20T05:00:00Z"
    }
  ]
}
```

Frontend formulir pelaporan menggunakan data ini sebagai opsi dropdown / pilihan lokasi kejadian agar data lokasi konsisten dan terstandarisasi.

## Wilayah Administratif Indonesia

Database menyediakan 38 provinsi dan 514 wilayah tingkat kabupaten/kota (416 kabupaten dan 98 kota). ID adalah kode wilayah administratif berbentuk string; gunakan sebagai nilai relasi, bukan nama wilayah.

### `GET /api/provinces`

Mengembalikan daftar provinsi:

```json
{
  "success": true,
  "data": [
    { "id": "32", "name": "Jawa Barat" }
  ]
}
```

### `GET /api/cities`

Mengembalikan semua kabupaten/kota. Gunakan `province_id` untuk mengisi daftar wilayah setelah provinsi dipilih:

```text
GET /api/cities?province_id=32
```

Query `province_id` opsional; tanpa filter endpoint mengembalikan semua 514 wilayah. Setiap item memuat kode dan provinsinya:

```json
{
  "success": true,
  "data": [
    {
      "id": "3273",
      "province_id": "32",
      "name": "Kota Bandung",
      "type": "kota"
    }
  ]
}
```

`type` bernilai `kabupaten` atau `kota`. ID provinsi tidak dikenal menghasilkan `404`.

## Universitas dan Pengajuan Kampus

### `GET /api/universities`

Mengembalikan hanya universitas aktif yang telah disetujui. Jika lokasi diatur, `city_id` dan `province_id` berisi kode wilayah dan `city`/`province` berisi nama untuk ditampilkan. `email_domain` muncul jika universitas menetapkan domain email bagi pendaftar akun (contoh `ubaya.ac.id`).

```json
{
  "success": true,
  "data": [
    {
      "id": "uni_123",
      "name": "Universitas Contoh",
      "city_id": "3273",
      "province_id": "32",
      "city": "Kota Bandung",
      "province": "Jawa Barat"
    }
  ]
}
```

### Memilih universitas pada akun

`POST /api/auth/register` mewajibkan pemilihan `university_id` dari daftar universitas aktif. Akun yang sudah ada dapat memperbarui pilihan melalui `PUT /api/auth/university` dengan JWT dan body:

```json
{ "university_id": "uni_123" }
```

Pilihan ini tersedia untuk akun `pelapor` dan `saksi`. Pilihan universitas tidak memberikan akses Satgas.

### `GET /api/universities/applications/template`

Publik. Mengunduh berkas DOCX `template-pengajuan-universitas.docx` yang memuat bagian identitas universitas, nama/jabatan pihak berwenang, pernyataan persetujuan, tanggal, tanda tangan, dan stempel.

### `POST /api/universities/applications`

Endpoint publik. Unduh template DOCX, isi informasi institusi, minta tanda tangan pihak berwenang, lalu scan/foto sebagai PDF, JPEG, atau PNG. Kirim `multipart/form-data`:

| Field | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `university_name` | text | Ya | Nama universitas |
| `email_domain` | text | Tidak | Domain dasar kampus tanpa `@` (contoh `ubaya.ac.id`); jika diisi, email pelapor saat registrasi dapat memakai domain tersebut atau subdomain seperti `student.ubaya.ac.id`. Kosong berarti email umum tetap diterima. |
| `province_id` | text | Tidak | ID dari `GET /api/provinces` |
| `city_id` | text | Tidak | ID dari `GET /api/cities?province_id=...`; harus berada dalam provinsi yang dipilih |
| `admin_username` | text | Ya | Username akun admin kampus, minimal 3 karakter |
| `admin_password` | text | Ya | Kata sandi, minimal 6 karakter; disimpan dalam hash bcrypt |
| `admin_name` | text | Ya | Nama pemegang akun |
| `admin_email` | text | Ya | Email akun dan tujuan notifikasi status |
| `admin_phone` | text | Tidak | Nomor kontak |
| `latitude` | number | Tidak | Titik koordinat lintang kampus (-90 s/d 90) |
| `longitude` | number | Tidak | Titik koordinat bujur kampus (-180 s/d 180) |
| `radius` | number | Tidak | Radius area jangkauan kampus (angka positif/meter) |
| `reason` | text | Ya | Alasan pengajuan |
| `authorization_document` | file | Ya | Dokumen bertanda tangan; PDF/JPEG/PNG, maksimal 10 MB |

`201 Created` mengembalikan pengajuan berstatus `pending`; akun dibuat nonaktif sehingga belum dapat login. Universitas belum muncul pada `GET /api/universities` sebelum persetujuan.
Jika lokasi disertakan, kirim `province_id` dan `city_id` bersama-sama. Keduanya boleh dilewati; nama wilayah tidak diterima sebagai pengganti ID.

### Endpoint Super Admin Universitas

- `GET /api/superadmin/universities`: daftar universitas, termasuk yang belum aktif.
- `POST /api/superadmin/universities`: menambah universitas langsung, dengan body `{"name":"Universitas Contoh","province_id":"32","city_id":"3273","admin_user_id":"usr_123","email_domain":"ubaya.ac.id"}`. `admin_user_id` wajib; `email_domain` opsional; ID lokasi dapat dilewati bersama-sama.
- `PUT /api/superadmin/universities/{id}/admin`: menetapkan/mengganti admin, dengan body `{"user_id":"usr_123"}`. Akun harus memiliki role `admin`; admin lama dinonaktifkan saat penggantian.
- `GET /api/superadmin/university-applications`: daftar permohonan.
- `GET /api/superadmin/university-applications/{id}`: satu pengajuan berdasarkan ID. `200` menghasilkan `{"success":true,"data":{...}}` dengan metadata, termasuk `email_domain` jika diisi; isi `authorization_document` tidak dikembalikan. `404` jika tidak ditemukan. Gunakan endpoint `/document` untuk mengambil berkas privat.
- `POST /api/superadmin/university-applications/{id}/review`: body `{"decision":"approve"}` atau `{"decision":"reject","review_note":"..."}`.
- `GET /api/superadmin/university-applications/{id}/document`: mengunduh dokumen bertanda tangan; hanya Super Admin. Dapat diakses dengan header `Authorization: Bearer <jwt>` atau query parameter `?token=<jwt>`. Jika menggunakan `fetch`/`axios` di frontend, pastikan mengecek status response dan menggunakan tipe data `blob`.
- `POST /api/superadmin/university-applications/{id}/notify`: mengirim ulang email keputusan jika notifikasi otomatis sebelumnya gagal.
- `PUT /api/superadmin/users/{id}/university`: menetapkan universitas aktif bagi akun Satgas lama, dengan body `{"university_id":"uni_123"}`.
- `PUT /api/superadmin/reports/{case_code}/university`: menautkan laporan lama yang belum memiliki universitas, dengan body `{"university_id":"uni_123"}`. Endpoint ini menolak laporan yang sudah tertaut agar tidak memindahkan penanganan kasus.

Permohonan tidak langsung menambah opsi universitas atau mengaktifkan akun admin. Super Admin meninjau permohonan dan dokumen. Jika disetujui, universitas dibuat dan akun admin kampus diaktifkan dengan role `admin` serta afiliasi universitas tersebut. Email keputusan dikirim ke `admin_email`; penolakan juga dikirimkan dan akun tetap nonaktif.

Konfigurasi SMTP server:

```text
SMTP_HOST, SMTP_PORT, SMTP_USERNAME, SMTP_PASSWORD, SMTP_FROM_EMAIL, SMTP_FROM_NAME
```

Semua variabel harus diatur agar notifikasi dapat dikirim. Jika pengiriman gagal setelah keputusan tersimpan, response akan menyatakan status email gagal dan Super Admin dapat mencoba kembali melalui endpoint `notify`.

Pengguna dengan role `satgas` wajib memiliki afiliasi universitas. Saat Super Admin membuat akun Satgas melalui `POST /api/superadmin/users`, sertakan `university_id`.

## Autentikasi

### `POST /api/auth/register`

Semua field pada body request bersifat **wajib (required)**:

```json
{
  "username": "pelapor_aman",
  "password": "rahasia123",
  "display_name": "Mawar (Samaran)",
  "email": "mawar@example.com",
  "phone": "081234567890",
  "university_id": "uni_123"
}
```

- `username` (wajib): minimal 3 karakter, maksimal 50 karakter.
- `password` (wajib): minimal 6 karakter, maksimal 72 karakter.
- `display_name` (wajib): nama panggilan/samaran yang nyaman bagi pelapor/saksi, maksimal 100 karakter.
- `email` (wajib): format alamat email valid, maksimal 100 karakter. Jika universitas memiliki `email_domain`, domain email harus sama atau subdomainnya (tanpa membedakan huruf besar/kecil), misalnya `nama@ubaya.ac.id` atau `nama@student.ubaya.ac.id`. Email `nama@ubaya.ac.id.evil.com` dan `nama@fakeubaya.ac.id` ditolak. Jika `email_domain` kosong, email umum diterima. Kegagalan validasi menghasilkan `400`.
- `phone` (wajib): nomor kontak aktif (8 hingga 20 karakter).
- `university_id` (wajib): ID universitas aktif dari `GET /api/universities`.
- Pendaftaran menghasilkan `201 Created` tanpa JWT. Akun baru berstatus `email_verified: false`; tautan verifikasi email berlaku 30 menit. Jika SMTP belum dapat mengirim, respons tetap `201` dengan `verification_email_sent: false`; akun tetap tersimpan dan pengguna dapat meminta tautan ulang.

Response `201`:

```json
{
  "success": true,
  "message": "Pendaftaran diterima. Silakan buka tautan verifikasi yang dikirim ke email Anda dalam 30 menit sebelum login.",
  "email_verified": false,
  "verification_email_sent": true,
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

Error khusus: `409` untuk username sudah digunakan.

### `POST /api/auth/verification/send`

Kirim body `{"username":"pelapor_aman"}` untuk meminta tautan verifikasi baru. Respons `200` bersifat umum agar status akun tidak terungkap. Tautan baru membatalkan tautan sebelumnya. Tautan dikirim hanya untuk akun pelapor/saksi aktif yang belum terverifikasi.

### `GET /api/auth/verify-email?token=<token>`

Tautan dalam email membuka endpoint ini dan mengubah `email_verified` menjadi `true`. Token acak disimpan sebagai hash, hanya berlaku satu kali selama 30 menit. Setelah berhasil, server mengembalikan `303 See Other` dengan header `Location: https://ruang-aman-project.vercel.app/login`. Token tidak disertakan dalam URL tujuan. Respons `400` berarti token tidak valid atau telah dipakai; `410` berarti kedaluwarsa.

### `POST /api/auth/login`

Login akun baru ditolak dengan `403` selama email belum terverifikasi. Setelah verifikasi, login menghasilkan JWT seperti contoh berikut. Pelaporan tanpa akun tetap dapat dilakukan.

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
    "phone": "081234567890",
    "role": "pelapor"
  }
}
```

Role yang tersedia: `pelapor`, `saksi`, `satgas`, `admin`, `super_admin`.

## Pelaporan

### `POST /api/reports/create`

Gunakan `multipart/form-data`. Login bersifat opsional. Field `university_id` diperlukan untuk tamu; untuk akun dengan universitas terpilih, server memakai afiliasi akun dan menolak ID yang berbeda. Akun tanpa afiliasi dapat mengirim ID universitas aktif yang dipilih.

| Field | Tipe | Keterangan |
|---|---|---|
| `reporter_type` | text | `korban` atau `saksi`; default `korban` |
| `university_id` | text | ID universitas aktif; wajib untuk tamu atau akun tanpa afiliasi |
| `location_id` | text | ID lokasi kejadian kampus (dari `GET /api/locations`). Digunakan sebagai acuan agregasi peta panas (heatmap). |
| `witness_relation` | text | Relasi saksi, opsional |
| `privacy_mode` | text | `anonim`, `anonim_terlindung`, atau `teridentifikasi` |
| `contact_name` | text | Opsional |
| `contact_channel` | text | Opsional |
| `incident_category` | text | Wajib |
| `incident_time_range` | text | Waktu/rentang kejadian |
| `campus_area` | text | Area kampus (otomatis terisi bila `location_id` dipilih, atau diisi manual jika belum terdaftar) |
| `location_detail` | text | Detail spesifik lokasi, opsional |
| `perpetrator_relation` | text | Relasi dengan pelaku |
| `description` | text | Narasi kejadian |
| `immediate_threat` | text | `true` atau `false` |
| `power_imbalance` | text | `true` atau `false` |
| `external_consent` | text | Persetujuan external consent |
| `evidence_files` | file[] | Maksimal total form 10 MB |
| `vault_key` | text | Token dari `/api/vault/upload` |

Response `200`:

```json
{
  "success": true,
  "case_code": "RA-AB12-CD34",
  "pin": "123456",
  "message": "Laporan berhasil diamankan. Harap simpan Kode Kasus dan PIN di tempat yang aman."
}
```

`case_code` dan `pin` hanya dikembalikan saat laporan dibuat. Jangan mengirim PIN ke analytics atau menyimpannya di log.

### `POST /api/public/track`

Publik. Pelacakan menggunakan `case_code` dan PIN laporan.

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
  "evidence_count": 1,
  "evidence_files": [
    {
      "id": "evd_123",
      "case_code": "RA-AB12-CD34",
      "file_name": "bukti.jpg",
      "file_url": "https://res.cloudinary.com/example/image/upload/bukti.jpg",
      "mime_type": "image/jpeg",
      "file_size": 245678,
      "sha256_hash": "...",
      "uploaded_at_iso": "2026-11-20T05:00:00Z",
      "storage_provider": "cloudinary"
    }
  ]
}
```

PIN salah memberi `400`, kasus tidak ditemukan memberi `404`, percobaan berlebih memberi `429`.

### `POST /api/user/track`

Wajib JWT role `pelapor` atau `saksi`. Body hanya membutuhkan `case_code`; laporan harus dibuat saat login dengan akun yang sama.

```json
{
  "case_code": "RA-AB12-CD34"
}
```

### `GET /api/user/my-reports/info`

Wajib JWT. Mengembalikan universitas akun serta status apakah riwayat laporan sedang terkunci, tanpa membuka isi laporan.

```json
{
  "success": true,
  "university_id": "uni_123",
  "university": {},
  "history_locked": false,
  "history_lock_pin_set": false
}
```

### `GET /api/reports/my-reports`

Wajib JWT.
Endpoint ini hanya menampilkan laporan yang dibuat dengan JWT dari akun yang sama. Laporan tamu tidak menyimpan pengenal akun dan tidak dapat ditambahkan ke riwayat hanya dengan login setelah laporan dibuat.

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
      "risk_score": 40,
      "priority_level": "Sedang",
      "status": "Diterima",
      "evidence_files": [
        {
          "id": "evd_123",
          "case_code": "RA-AB12-CD34",
          "file_name": "bukti.jpg",
          "file_url": "https://res.cloudinary.com/example/image/upload/bukti.jpg",
          "mime_type": "image/jpeg",
          "file_size": 245678,
          "sha256_hash": "...",
          "uploaded_at_iso": "2026-11-20T05:00:00Z",
          "storage_provider": "cloudinary"
        }
      ],
      "status_history": [],
      "created_at_iso": "2026-11-20T05:00:00Z",
      "updated_at_iso": "2026-11-20T05:00:00Z"
    }
  ]
}
```

### `DELETE /api/reports/delete`

```json
{
  "case_code": "RA-AB12-CD34",
  "pin": "123456"
}
```

Berhasil menghapus laporan, bukti, riwayat status, pesan chat, catatan internal, dan data relasi terkait.

## Brankas Bukti Pra-Lapor

### `POST /api/vault/upload`

Kirim `multipart/form-data` dengan field file `evidence_file`.

Response `200`:

```json
{
  "success": true,
  "vault_key": "vk_123",
  "file_id": "evd_123",
  "message": "Bukti digital Anda (Pra-Lapor) berhasil diamankan."
}
```

Gunakan `vault_key` pada `POST /api/reports/create` agar bukti dikaitkan ke laporan resmi.

### `GET /api/vault/{vault_key}`

Mengambil metadata dan URL bukti yang masih berada di brankas pra-lapor. `vault_key` berfungsi sebagai kredensial akses. Setelah bukti diklaim oleh laporan atau dihapus karena retensi, endpoint mengembalikan `404 Not Found`.

Response:

```json
{
  "success": true,
  "data": {
    "id": "evd_123",
    "file_name": "bukti.jpg",
    "file_url": "https://res.cloudinary.com/example/image/upload/bukti.jpg",
    "mime_type": "image/jpeg",
    "file_size": 245678,
    "sha256_hash": "...",
    "uploaded_at_iso": "2026-11-20T05:00:00Z",
    "storage_provider": "cloudinary"
  }
}
```

Jangan mencatat atau mengirimkan `vault_key` ke analytics karena key tersebut dapat digunakan untuk mengakses bukti pra-lapor.

## Chat Kasus

### `GET /api/chat/messages`

Pelapor yang membuat laporan saat login dapat menggunakan JWT miliknya. `case_code` tetap wajib; PIN tidak diperlukan untuk laporan yang terhubung ke akunnya.

```http
Authorization: Bearer <jwt>
```

Pelapor anonim:

```text
?case_code=RA-AB12-CD34&pin=123456
```

Satgas/Super Admin menggunakan header JWT dan menyertakan `case_code`.

Response:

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

Pelapor yang membuat laporan saat login dapat mengirim menggunakan JWT miliknya. `case_code` tetap wajib; PIN tidak diperlukan untuk laporan yang terhubung ke akunnya. Satgas/Super Admin juga dapat mengirim dengan JWT.

Mendukung **JSON** maupun **`multipart/form-data`** (maksimal 10 MB) untuk mengirim lampiran yang langsung diunggah ke Cloudinary (atau fallback lokal `/uploads/...`) dan mengembalikan `attachment_url` agar dapat di-preview di UI:

1. **JSON (`application/json`)** — pesan teks biasa atau menyertakan `vault_key` / `attachment_url`:

```json
{
  "case_code": "RA-AB12-CD34",
  "pin": "123456",
  "message": "Mohon informasi perkembangan.",
  "vault_key": "vk_opsional"
}
```

2. **Multipart (`multipart/form-data`)** — kirim `case_code`, `pin` (jika anonim), `message` (opsional jika ada file), dan berkas pada field `attachment` (atau `file` / `evidence_file`).

Response `200 OK` dan item pada `GET /api/chat/messages` menyertakan field opsional berikut jika ada lampiran:
`attachment_url`, `attachment_name`, `attachment_mime_type`, `attachment_size`, `attachment_sha256`, `storage_provider`.

## Edukasi dan Artikel

### `GET /api/articles`

Query opsional `?category=Keamanan%20Digital`.

### `GET /api/articles/{id}`

Mengembalikan satu artikel.

### `GET /api/public/education`

Mengembalikan daftar artikel edukasi. Mendukung filter `?category=...`.

### `POST /api/superadmin/articles`

Menerima `multipart/form-data`. Field teks:

| Field | Tipe | Wajib |
|---|---|---:|
| `category` | text | Ya |
| `title` | text | Ya |
| `short_description` | text | Ya |
| `content` | text | Ya |
| `read_time_minutes` | number | Ya, minimal 1 |
| `thumbnail` | file | Tidak |

`thumbnail` harus berupa gambar JPG, PNG, atau WEBP dengan ukuran maksimal 5 MB. File diunggah ke Cloudinary dan URL hasilnya disimpan pada field `thumbnail` artikel.

Contoh response `201 Created`:

```json
{
  "success": true,
  "message": "Artikel berhasil ditambahkan.",
  "data": {
    "id": "art_123",
    "category": "Hak dan Perlindungan",
    "title": "Judul artikel",
    "short_description": "Ringkasan singkat.",
    "content": "Isi lengkap materi edukasi.",
    "thumbnail": "https://res.cloudinary.com/example/image/upload/v123/ruang_aman_evidence/thumb.jpg",
    "read_time_minutes": 6,
    "created_at_iso": "2026-11-27T00:00:00Z",
    "updated_at_iso": "2026-11-27T00:00:00Z"
  }
}
```

### `PUT /api/superadmin/articles/{id}`

Menggunakan field multipart yang sama. Jika `thumbnail` tidak dikirim, thumbnail sebelumnya dipertahankan. Jika file baru dikirim, URL thumbnail diganti dengan URL Cloudinary yang baru. Body JSON lama tetap dapat digunakan untuk perubahan artikel tanpa upload file.

### `DELETE /api/superadmin/articles/{id}`

Menghapus artikel publik. Mengembalikan `success: true`.

## Peta Panas

### `GET /api/user/heatmap`, `/api/satgas/heatmap`, `/api/admin/heatmap`, `/api/superadmin/heatmap`

Data peta panas dihitung berdasarkan frekuensi laporan pada titik lokasi kejadian yang dipilih oleh pelapor (`location_id`) pada saat melapor.

Endpoint memerlukan header `Authorization: Bearer <token>` dan jalur yang sesuai dengan peran. Pelapor/saksi, Satgas, dan admin memakai `university_id` afiliasi akun; parameter `university_id` boleh dihilangkan, tetapi jika dikirim harus sama dengan afiliasi. Super Admin wajib mengirim `university_id` untuk memilih satu universitas. Tamu mendapat HTTP 401; peran yang salah, permintaan lintas universitas, atau akun tanpa afiliasi mendapat HTTP 403; Super Admin tanpa pilihan universitas mendapat HTTP 400. Jalur lama `/api/public/heatmap` mengembalikan HTTP 404.

Query parameters:
- `university_id`: wajib untuk Super Admin; opsional untuk peran lain dan harus sesuai dengan afiliasi akun jika diberikan.
- `k` (opsional): ambang batas k-anonymity (minimum dan default `5`; nilai lebih kecil memakai `5`).

Contoh request:

```text
GET /api/superadmin/heatmap?university_id=uni_123&k=5
Authorization: Bearer <token>
```

Response:

```json
{
  "success": true,
  "data": {
    "k_anonymity_threshold": 5,
    "total_reports": 10,
    "visible_areas": [
      {
        "campus_area": "Area Parkir Timur Gedung B",
        "report_count": 6,
        "meets_k_anonymity": true,
        "time_distribution": {
          "Malam": 4,
          "Sore": 2
        },
        "risk_level": "Sedang",
        "lat_offset": 0.0012,
        "lng_offset": -0.0008
      }
    ],
    "masked_areas_count": 1,
    "masked_reports_total": 4,
    "privacy_notice": "Sesuai prinsip privasi k-anonymity, hanya area kampus dengan minimal 5 laporan yang ditampilkan secara agregat. Laporan di area lainnya disamarkan ke dalam agregat umum untuk mencegah identifikasi korban."
  }
}
```

Titik koordinat pada `visible_areas` diberi penyesuaian acak mikro (`lat_offset`, `lng_offset`) agar tidak mengekspos koordinat persis kejadian demi perlindungan keamanan korban, sementara visualisasi peta panas tetap informatif. Area dengan jumlah laporan di bawah ambang $k$ tidak menampilkan nama atau koordinat secara individual, melainkan diagregasikan ke `masked_areas_count` dan `masked_reports_total`.

## Endpoint Satgas

Endpoint statistik memerlukan JWT role `satgas`. Endpoint laporan memerlukan JWT dengan role `satgas` atau `super_admin`. Satgas hanya dapat melihat, membaca, memperbarui, dan memberi catatan pada laporan yang universitasnya sama dengan `university_id` akun Satgas. Super Admin tetap memiliki akses lintas universitas.

### `GET /api/satgas/stats`

Mengembalikan statistik laporan untuk universitas yang terafiliasi dengan akun Satgas. Cakupan universitas ditentukan dari akun/JWT dan tidak dapat diubah melalui query parameter atau request body. Respons endpoint ini tidak menyertakan field `total_satgas_users`.

Contoh respons:

```json
{
  "success": true,
  "university_id": "uni_123",
  "data": {
    "total_reports": 2,
    "status_distribution": {
      "Diterima": 1,
      "Selesai": 1
    },
    "priority_distribution": {},
    "category_distribution": {},
    "immediate_threat_count": 0
  }
}
```

### `GET /api/satgas/reports`

Query opsional:

```text
status=Ditinjau
priority=Darurat / Kritis
category=Pelecehan Fisik
```

Status kasus: `Diterima`, `Ditinjau`, `Dalam Pendampingan`, `Selesai`.
Prioritas: `Darurat / Kritis`, `Tinggi`, `Sedang`, `Standar`.

### `GET /api/satgas/reports/{case_code}`

Mengembalikan laporan, bukti, riwayat status, dan catatan internal kasus.

### `POST /api/satgas/reports/update-status`

```json
{
  "case_code": "RA-AB12-CD34",
  "status": "Ditinjau",
  "verification_status": "Menunggu Verifikasi",
  "public_note": "Satgas sedang mendalami informasi laporan ini."
}
```

### `POST /api/satgas/reports/notes`

```json
{
  "case_code": "RA-AB12-CD34",
  "note": "Catatan verifikasi internal.",
  "verification_flag": "VALID"
}
```

## Endpoint Super Admin

Semua endpoint berikut memerlukan JWT role `super_admin`.

### `GET /api/superadmin/users`

Mengembalikan daftar seluruh user tanpa `password_hash`.

### `GET /api/superadmin/users/{id}`

Nilai `{id}` dapat berupa ID pengguna untuk mengambil detail satu user, atau ID universitas untuk mengambil daftar user pada universitas tersebut.

Mengembalikan user yang memiliki `university_id` sesuai path. Jika universitas tidak ditemukan, response adalah `404 Not Found`.

Contoh response:

```json
{
  "success": true,
  "data": [
    {
      "id": "usr_123",
      "username": "satgas01",
      "display_name": "Satgas Kampus",
      "email": "satgas@example.com",
      "role": "satgas",
      "location_id": "loc_123",
      "university_id": "uni_123",
      "is_active": true
    }
  ]
}
```

Field penting: `id`, `username`, `display_name`, `email`, `phone`, `role`, `unit`, `location_id`, `university_id`, `is_active`, `disguised_notification`, `history_lock_pin_set`, `created_at`.

### `POST /api/superadmin/users`

Menambahkan pengguna baru (`satgas`, `admin`, `super_admin`, `pelapor`, atau `saksi`). Akun `admin` tanpa `university_id` disimpan nonaktif sampai ditetapkan ke universitas.

```json
{
  "role": "admin",
  "username": "admin_kampus",
  "password": "minimal_6_karakter",
  "display_name": "Admin Kampus",
  "email": "siti@kampus.ac.id",
  "phone": "081234567890",
  "unit": "Administrasi Kampus"
}
```

`university_id` wajib jika role yang dibuat adalah `satgas`. Super Admin dapat membuat admin tanpa afiliasi lalu menetapkannya melalui endpoint penetapan admin di bawah.

Response `201 Created`:

```json
{
  "success": true,
  "message": "Pengguna baru berhasil ditambahkan.",
  "data": {
    "id": "usr_123",
    "username": "admin_kampus",
    "display_name": "Admin Kampus",
    "role": "admin",
    "university_id": "",
    "is_active": false
  }
}
```

### `POST /api/superadmin/users/toggle`

```json
{
  "user_id": "usr_123"
}
```

Response:

```json
{
  "success": true,
  "is_active": false
}
```

### `GET /api/superadmin/stats`

Membutuhkan JWT role `super_admin`. Response mempertahankan statistik global dan menambahkan `per_university`, sehingga Super Admin dapat melihat statistik setiap universitas, termasuk universitas nonaktif.

```json
{
  "success": true,
  "data": {
    "total_reports": 20,
    "status_distribution": {
      "Diterima": 5,
      "Ditinjau": 5,
      "Dalam Pendampingan": 5,
      "Selesai": 5
    },
    "priority_distribution": {},
    "category_distribution": {},
    "immediate_threat_count": 5,
    "total_satgas_users": 20,
    "per_university": [
      {
        "university_id": "uni_123",
        "university": {
          "id": "uni_123",
          "name": "Universitas Contoh",
          "is_active": true,
          "city": "Kota Contoh",
          "province": "Jawa Barat"
        },
        "stats": {
          "total_reports": 2,
          "status_distribution": {
            "Diterima": 1,
            "Ditinjau": 1
          },
          "priority_distribution": {},
          "category_distribution": {},
          "immediate_threat_count": 0,
          "total_satgas_users": 2
        }
      }
    ]
  }
}
```

### Detail Artikel (Super Admin)

`GET /api/superadmin/articles/{id}` memerlukan JWT role `super_admin`. Respons `200` berbentuk `{"success":true,"data":{...}}` dengan objek artikel yang sama seperti `GET /api/articles/{id}`. Artikel tidak ditemukan menghasilkan `404`; akses tanpa sesi `401` atau role lain `403`.

### Kategori Artikel (Super Admin)

- `GET /api/superadmin/article-categories`: `200`, `{"success":true,"data":[{"name":"Hak dan Perlindungan"}]}`.
- `GET /api/superadmin/article-categories/{name}`: `200`, `{"success":true,"data":{"name":"Hak dan Perlindungan"}}`; nama URL harus di-encode.
- `POST /api/superadmin/article-categories`: JSON `{"name":"Kategori Baru"}`; `201`, objek `data` seperti di atas.
- `PUT /api/superadmin/article-categories/{name}`: JSON `{"name":"Nama Baru"}`; `200`, objek `data`; semua artikel di kategori lama ikut berganti nama.
- `DELETE /api/superadmin/article-categories/{name}`: `200` jika belum dipakai artikel; jika masih dipakai, `409` tanpa menghapus artikel.
- Nama maksimal 100 karakter; tidak boleh kosong atau memuat `/`, `?`, `#`. Duplikat (tanpa membedakan huruf besar/kecil) menghasilkan `409`; kategori tidak ditemukan menghasilkan `404`. Artikel baru/diperbarui harus memilih kategori yang tersedia.

## Endpoint Admin Universitas

Semua endpoint berikut memerlukan JWT role `admin`. Universitas ditentukan dari akun admin yang aktif.

### Pengelolaan Satgas

- `GET /api/admin/satgas`: daftar Satgas di universitas admin. Tiap item memuat `location_id` dan `location_name` (nama lokasi penugasan dari universitas admin; `""` jika lokasi tidak ada atau belum ditetapkan).
- `POST /api/admin/satgas`: membuat Satgas. Username minimal 3 karakter dan kata sandi minimal 6 karakter. `university_id` tidak diperlukan; jika dikirim, nilainya harus sama dengan universitas admin.

```json
{
  "username": "satgas_kampus",
  "password": "minimal_6_karakter",
  "display_name": "Petugas Satgas",
  "email": "satgas@kampus.ac.id",
  "phone": "081234567890",
  "location_id": "loc_123"
}
```

- `PUT /api/admin/satgas/{id}`: memperbarui `display_name`, `email`, `phone`, atau `location_id` milik Satgas kampus. `location_id` harus merupakan lokasi milik universitas admin.
- `POST /api/admin/satgas/{id}/toggle`: mengaktifkan atau menonaktifkan Satgas tanpa menghapus akun dan riwayatnya.

### Direktori Admin Universitas

```http
GET    /api/admin/directory/{id}
POST   /api/admin/directory
PUT    /api/admin/directory/{id}
DELETE /api/admin/directory/{id}
```

Admin universitas hanya dapat mengelola entri yang terikat pada universitas akunnya. Untuk membuat entri, `university_id` tidak perlu dikirim karena ditentukan dari akun admin.

Body create/update:

```json
{
  "name": "Satgas PPKS",
  "category": "Satgas PPKS",
  "city_or_unit": "Kampus Utama",
  "phone": "021000000",
  "whatsapp": "628120000000",
  "service_days": "Senin - Jumat",
  "service_start_time": "08:00",
  "service_end_time": "16:00",
  "description": "Layanan pendampingan",
  "is_emergency": false
}
```

`service_days` dapat diisi dengan satu hari (`"Senin"`), beberapa hari (`"Senin, Rabu"`), atau rentang hari (`"Senin - Jumat"`) menggunakan pilihan Senin sampai Minggu. `service_start_time` dan `service_end_time` wajib menggunakan format `HH:MM`, misalnya `09:00` dan `17:00`. Jika ketiga field jadwal diisi, backend otomatis menyimpan nilai kompatibilitas `service_hour` sebagai `"09:00 - 17:00"`.

Admin dapat melihat daftar publik melalui `GET /api/directory?university_id=<university_id>`; hasilnya hanya memuat direktori kampusnya. Untuk perubahan, backend mengikat `university_id` ke akun admin.

### Master Lokasi Kejadian Admin Universitas

Admin universitas memiliki kontrol penuh untuk melakukan CRUD titik lokasi kejadian resmi pada kampusnya. Titik ini akan muncul pada dropdown pilihan lokasi saat korban/saksi melapor dan menjadi dasar penghitungan agregat peta panas (heatmap).

```http
GET    /api/admin/locations
POST   /api/admin/locations
PUT    /api/admin/locations/{id}
DELETE /api/admin/locations/{id}
```

- `GET /api/admin/locations`: melihat seluruh titik lokasi kejadian di universitas admin.
- `POST /api/admin/locations`: membuat titik lokasi kejadian baru untuk universitas admin (`university_id` otomatis diambil dari akun admin).
- `PUT /api/admin/locations/{id}`: mengubah nama, koordinat, radius, atau deskripsi titik lokasi universitas admin.
- `DELETE /api/admin/locations/{id}`: menghapus titik lokasi kejadian milik universitas admin.

Contoh body create/update lokasi kejadian:

```json
{
  "name": "Area Parkir Timur Gedung B",
  "latitude": -6.891234,
  "longitude": 107.610567,
  "radius": 1000,
  "description": "Area parkir dekat pos satpam motor"
}
```

Field `name` dan `radius` wajib diisi. `radius` harus berupa angka minimal `0` dan lebih kecil dari radius universitas. Field `latitude` dan `longitude` bertipe numerik desimal.

## Direktori Super Admin

`GET /api/superadmin/directory` mengembalikan seluruh entri. Untuk mengambil direktori satu universitas, gunakan `GET /api/superadmin/directory/{university_id}`. Query parameter tidak digunakan. `POST`, `PUT`, dan `DELETE` menggunakan `/api/superadmin/directory` dan `/api/superadmin/directory/{id}`; buat atau ubah entri dengan menyertakan `university_id` aktif pada body.

Contoh response per universitas:

```json
{
  "success": true,
  "data": [
    {
      "id": "dir_123",
      "university_id": "uni_123",
      "name": "Konselor Kampus",
      "category": "Konselor & Psikolog",
      "city_or_unit": "Unit Konseling",
      "phone": "08123456789",
      "whatsapp": "08123456789",
      "service_days": "Senin-Jumat",
      "service_start_time": "08:00",
      "service_end_time": "16:00",
      "description": "Layanan konseling kampus",
      "is_emergency": false
    }
  ]
}
```

## Detail Universitas Super Admin

`GET /api/superadmin/universities/{id}` mengembalikan profil lengkap universitas, akun admin yang terafiliasi, dan seluruh lokasi kejadian yang ditambahkan admin universitas tersebut. Super Admin tidak memiliki route CRUD lokasi; pengelolaan lokasi dilakukan melalui `/api/admin/locations`.

## Bentuk Data Bersama

### Report

Field yang mungkin dikembalikan:

```text
id, case_code, university_id, location_id, reporter_type, witness_relation, privacy_mode,
contact_name, contact_channel, incident_category, incident_time_range,
time_of_day_band, campus_area, location_detail, perpetrator_relation,
description, chronology_narrative, support_needs, immediate_threat,
power_imbalance, repeat_abuse, vulnerable_victim, risk_score,
priority_level, status, verification_status, external_consent,
consent_scope, evidence_files, status_history, created_at_iso,
updated_at_iso
```

`pin_hash` dan `reporter_account_hash` tidak pernah dikembalikan.

### CampusLocation

```json
{
  "id": "loc_123",
  "university_id": "uni_123",
  "name": "Area Parkir Timur Gedung B",
  "latitude": -6.891234,
  "longitude": 107.610567,
  "description": "Area parkir dekat pos satpam motor",
  "created_at_iso": "2026-11-20T05:00:00Z"
}
```

### EvidenceFile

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

## Alur Integrasi Disarankan

1. Tampilkan direktori bantuan melalui `/api/directory?university_id=...`.
2. Muat daftar lokasi kejadian kampus resmi melalui `/api/locations?university_id=...` untuk opsi lokasi pada form pelaporan.
3. Jangan memaksa login sebelum pelaporan.
4. Kirim laporan dengan `FormData` ke `/api/reports/create` menyertakan `university_id` dan `location_id`.
5. Minta pengguna menyimpan `case_code` dan `pin` secara aman.
6. Gunakan `/api/public/track` untuk pelacakan anonim atau `/api/user/track` untuk laporan milik akun login.
7. Simpan JWT hanya untuk sesi akun yang benar-benar teridentifikasi.
8. Jangan mengirim PIN, narasi, atau data chat ke analytics pihak ketiga.
9. Gunakan `/api/vault/upload` untuk bukti pra-lapor, lalu kaitkan `vault_key` saat membuat laporan.
10. Setelah login, tampilkan agregat titik rawan kampus melalui `/api/user/heatmap`, `/api/satgas/heatmap`, atau `/api/admin/heatmap` sesuai peran dan afiliasi akun. Super Admin memakai `/api/superadmin/heatmap?university_id=...`. Agregasi mengikuti prinsip k-anonymity.
