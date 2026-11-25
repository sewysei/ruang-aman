# Endpoint Baru dan Diperbarui

Dokumen ini mencakup endpoint yang ditambahkan atau mengalami perubahan kontrak sejak commit `d6b31a406d3720df02a610509c45dfab51918479` sampai kondisi repository saat ini. Endpoint lain yang tidak tercantum tidak berubah dalam rentang tersebut.

Endpoint terlindungi memakai header:

```http
Authorization: Bearer <jwt>
```

## Master Wilayah Indonesia

Master data mencakup 38 provinsi dan 514 kabupaten/kota. Gunakan kode wilayah sebagai ID relasi; setiap kabupaten/kota menyertakan `province_id`.

### `GET /api/provinces`

Publik. Mengembalikan daftar provinsi:

```json
{
  "success": true,
  "data": [
    { "id": "32", "name": "Jawa Barat" }
  ]
}
```

### `GET /api/cities?province_id=32`

Publik. Mengembalikan semua kabupaten/kota jika filter dihilangkan, atau wilayah dalam provinsi yang dipilih. Setiap item memiliki `id`, `province_id`, `name`, dan `type` (`kabupaten` atau `kota`). ID provinsi tidak dikenal menghasilkan `404`.

## Chat Kasus

### `GET /api/chat/messages`

Mengambil pesan untuk satu kasus. `case_code` wajib. Pelapor dapat mengakses dengan PIN kasus atau JWT milik akun yang membuat laporan. Satgas hanya dapat mengakses kasus di universitas afiliasinya; `super_admin` dapat mengakses lintas universitas.

```text
GET /api/chat/messages?case_code=RA-AB12-CD34&pin=123456
```

Untuk JWT pemilik laporan atau Satgas/Super Admin, kirim `case_code` dan header JWT; PIN tidak diperlukan. Hindari mencatat URL permintaan karena query dapat memuat PIN. Response `200`:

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

Item pesan dapat menyertakan `attachment_url`, `attachment_name`, `attachment_mime_type`, `attachment_size`, `attachment_sha256`, dan `storage_provider`.

### `POST /api/chat/send`

Menerima JSON atau `multipart/form-data`. Autentikasi dan cakupan kasus mengikuti aturan `GET /api/chat/messages`. Kirim pesan teks, lampiran, atau keduanya.

JSON:

```json
{
  "case_code": "RA-AB12-CD34",
  "pin": "123456",
  "message": "Mohon informasi perkembangan.",
  "vault_key": "vk_opsional"
}
```

JSON juga dapat mengirim metadata lampiran melalui `attachment_url`, `attachment_name`, `attachment_mime_type`, `attachment_size`, dan `attachment_sha256`. `vault_key` dapat digunakan untuk mengaitkan bukti yang telah diunggah ke brankas.

Untuk unggah berkas, kirim `multipart/form-data` dengan field `case_code`, `pin` (jika memakai PIN), `message`, dan berkas pada salah satu field `attachment`, `file`, atau `evidence_file`. `message` boleh kosong jika ada lampiran. Batas ukuran lampiran adalah 10 MB; server menghitung SHA-256 dan menyimpan berkas melalui Cloudinary atau fallback penyimpanan yang tersedia.

Response berhasil berupa `200` dengan bentuk:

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

## Akun dan Universitas Pelapor

### `GET /api/universities`

Publik. Mengembalikan universitas aktif yang dapat dipilih:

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
      "province": "Jawa Barat",
      "is_active": true
    }
  ]
}
```

### `POST /api/auth/register` — diperbarui

Pendaftaran akun `pelapor` tetap opsional. `university_id` kini dapat disertakan dan harus mengacu pada universitas aktif.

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

`username` minimal 3 byte dan `password` minimal 6 byte. `display_name`, email, telepon, dan `university_id` bersifat opsional. Response `201` berisi JWT dan objek `user`, termasuk `university_id`.

### `POST /api/auth/login` — response diperbarui

Body tetap:

```json
{ "username": "pelapor_aman", "password": "rahasia123" }
```

Response `200` berisi `success`, `token`, dan `user`; objek `user` kini menyertakan `university_id`. Akun yang belum aktif (termasuk akun admin kampus yang menunggu keputusan pengajuan) belum dapat login.

### `PUT /api/auth/university`

JWT wajib; khusus akun `pelapor` dan `saksi`. Pilih universitas aktif untuk laporan berikutnya. Pilihan universitas tidak memberikan akses Satgas.

```json
{ "university_id": "uni_123" }
```

Response `200`:

```json
{
  "success": true,
  "message": "Universitas akun berhasil diperbarui.",
  "university_id": "uni_123"
}
```

### `POST /api/reports/create` — diperbarui

Kirim `multipart/form-data`; login tetap opsional. `university_id` wajib untuk tamu dan akun tanpa afiliasi. Bila akun sudah terhubung ke universitas, server memakai afiliasi tersebut; permintaan yang mencantumkan universitas berbeda ditolak. Universitas harus aktif.

Field terkait universitas:

| Field | Tipe | Keterangan |
|---|---|---|
| `university_id` | text | ID universitas aktif; wajib bagi tamu atau akun tanpa afiliasi |
| `reporter_type` | text | `korban` atau `saksi`; default `korban` |
| `privacy_mode` | text | `anonim`, `anonim_terlindung`, atau `teridentifikasi` |

Field laporan lainnya tetap mencakup kategori dan waktu kejadian, area kampus, deskripsi, indikator risiko, bukti (`evidence_files`), dan `vault_key` opsional. Response berhasil `200` mengembalikan `success`, `case_code`, PIN sekali tampil, dan pesan konfirmasi. Simpan Kode Kasus dan PIN secara aman.

## Panel Satgas dan Pemisahan Universitas

Seluruh endpoint berikut memerlukan JWT role `satgas` atau `super_admin`. Akun Satgas harus aktif dan terafiliasi ke universitas aktif. Satgas hanya dapat membaca atau mengubah laporan universitasnya; Super Admin dapat mengakses lintas universitas.

### `GET /api/satgas/reports`

Mengembalikan daftar kasus yang berada dalam cakupan akses. Filter query opsional:

```text
?status=Ditinjau&priority=Tinggi&category=Pelecehan%20Fisik
```

Response `200`: `{"success": true, "data": [...]}`.

### `GET /api/satgas/reports/{case_code}`

Mengembalikan detail laporan, bukti, riwayat status, dan catatan internal. Satgas di luar universitas laporan menerima penolakan akses.

### `POST /api/satgas/reports/update-status`

Perbarui status hanya untuk laporan dalam cakupan akses:

```json
{
  "case_code": "RA-AB12-CD34",
  "status": "Ditinjau",
  "verification_status": "Menunggu Verifikasi",
  "public_note": "Satgas sedang meninjau informasi laporan ini."
}
```

Response berhasil: `{"success": true, "message": "Status berhasil diperbarui"}`.

### `POST /api/satgas/reports/notes`

Tambahkan catatan internal pada laporan dalam cakupan akses:

```json
{
  "case_code": "RA-AB12-CD34",
  "note": "Catatan tindak lanjut internal.",
  "verification_flag": "VALID"
}
```

Response berhasil: `{"success": true, "message": "Catatan rahasia ditambahkan."}`.

## Pengelolaan Universitas oleh Super Admin

Semua endpoint dalam bagian ini memerlukan JWT role `super_admin`.

### `GET /api/admin/universities`

Mengembalikan daftar universitas untuk administrasi (termasuk status aktif).

### `POST /api/admin/universities`

Menambahkan universitas secara langsung:

```json
{
  "name": "Universitas Contoh",
  "city_id": "3273",
  "province_id": "32"
}
```

`name` wajib dan tidak boleh sama dengan universitas yang sudah terdaftar. Kedua ID lokasi boleh dilewati bersama-sama; jika digunakan, keduanya wajib cocok. Response `201` mengembalikan data universitas beserta ID dan nama wilayah.

### `POST /api/admin/users`

Membuat akun dengan role `pelapor`, `saksi`, `satgas`, atau `super_admin`. Username minimal 3 byte; kata sandi minimal 6 karakter dan disimpan dalam hash bcrypt. `display_name` opsional (default username), demikian pula `email`, `phone`, dan `unit`. Untuk role `satgas`, `university_id` wajib dan harus universitas aktif.

```json
{
  "username": "satgas_siti",
  "password": "kata-sandi-awal",
  "display_name": "Siti",
  "role": "satgas",
  "email": "siti@kampus.ac.id",
  "phone": "081234567890",
  "unit": "Satgas PPKS",
  "university_id": "uni_123"
}
```

Response `201` berisi `success`, pesan, dan objek akun; hash kata sandi tidak disertakan.

### `PUT /api/admin/users/{id}/university`

Menetapkan atau memperbarui afiliasi universitas untuk akun Satgas. `university_id` harus mengacu pada universitas aktif.

```json
{ "university_id": "uni_123" }
```

Response `200`: `{"success": true, "university_id": "uni_123"}`.

### `PUT /api/admin/reports/{case_code}/university`

Menautkan laporan lama yang belum mempunyai universitas. Universitas tujuan harus aktif.

```json
{ "university_id": "uni_123" }
```

Response `200` berisi `success`, `case_code`, dan `university_id`. Laporan yang sudah tertaut tidak dapat dipindahkan dengan endpoint migrasi ini (`409 Conflict`).

## Pengajuan Universitas dan Akun Admin Kampus

### `GET /api/universities/applications/template`

Publik. Mengunduh template DOCX `template-pengajuan-universitas.docx` untuk diisi dan ditandatangani pihak berwenang kampus.

### `POST /api/universities/applications`

Publik, tanpa JWT. Kirim `multipart/form-data`; pengajuan membuat akun admin kampus nonaktif dan berstatus `pending`.

| Field | Tipe | Wajib | Keterangan |
|---|---|---:|---|
| `university_name` | text | Ya | Nama universitas |
| `province_id` | text | Tidak | ID dari `GET /api/provinces` |
| `city_id` | text | Tidak | ID dari `GET /api/cities?province_id=...`, harus bagian dari provinsi tersebut |
| `admin_username` | text | Ya | Username akun, 3–50 byte |
| `admin_password` | text | Ya | 6–72 byte; disimpan dengan bcrypt |
| `admin_name` | text | Ya | Nama pemegang akun |
| `admin_email` | text | Ya | Email login dan penerima status pengajuan |
| `admin_phone` | text | Tidak | Nomor kontak |
| `reason` | text | Ya | Alasan pengajuan, maksimal 5.000 karakter |
| `authorization_document` | file | Ya | Dokumen bertanda tangan PDF, JPEG, atau PNG; maksimal 10 MB |

Batas panjang lainnya (dihitung dalam byte): `university_name` 180; username 50; nama admin 100; email 100; telepon 30; alasan 5.000. ID lokasi harus dikirim berpasangan dan saling sesuai; nama wilayah bebas tidak diterima. Server memvalidasi isi dokumen, menghitung SHA-256, dan menyimpan dokumen secara privat. Universitas yang sudah ada, username yang dipakai, atau pengajuan duplikat yang masih ditinjau menghasilkan `409 Conflict`.

Response `201`:

```json
{
  "success": true,
  "message": "Pengajuan universitas telah diterima untuk ditinjau. Akun admin kampus baru dapat digunakan setelah disetujui.",
  "data": {
    "id": "una_123",
    "university_name": "Universitas Contoh",
    "contact_name": "Nama pemohon",
    "contact_email": "kontak@kampus.ac.id",
    "status": "pending",
    "document_file_name": "surat-persetujuan.pdf",
    "document_mime_type": "application/pdf",
    "document_sha256": "<sha256>",
    "notification_status": "not_sent"
  }
}
```

### `GET /api/admin/university-applications`

JWT `super_admin`. Mengembalikan daftar pengajuan beserta informasi kontak, status, metadata dokumen, dan status notifikasi. Isi dokumen tidak disertakan dalam daftar.

### `GET /api/admin/university-applications/{id}/document`

JWT `super_admin`. Mengunduh dokumen pengajuan sebagai berkas; respons berisi `Content-Disposition: attachment`, bukan JSON atau URL publik.

### `POST /api/admin/university-applications/{id}/review`

JWT `super_admin`. Tinjau pengajuan satu kali:

```json
{ "decision": "approve" }
```

atau:

```json
{
  "decision": "reject",
  "review_note": "Mohon lengkapi kembali dokumen yang diperlukan."
}
```

Persetujuan membuat universitas dan mengaktifkan akun pemohon sebagai Satgas di universitas tersebut. Penolakan membiarkan akun nonaktif. Kedua keputusan mengirim email status dan response menyertakan data pengajuan, termasuk `notification_status`. Keputusan tetap tersimpan jika pengiriman email gagal; pengajuan yang sudah ditinjau tidak dapat diputuskan ulang.

### `POST /api/admin/university-applications/{id}/notify`

JWT `super_admin`. Mengirim ulang email untuk pengajuan yang telah ditinjau. Pengajuan `pending` menghasilkan `409`; jika email sudah terkirim, endpoint mengembalikan status tersebut tanpa mengirim ulang. Response memuat data pengajuan dan status `sent` atau `failed`.

Pengiriman email memerlukan konfigurasi SMTP server:

```text
SMTP_HOST
SMTP_PORT
SMTP_USERNAME
SMTP_PASSWORD
SMTP_FROM_EMAIL
SMTP_FROM_NAME
```

Port `587` digunakan untuk STARTTLS. Kredensial SMTP hanya disimpan pada konfigurasi environment server, bukan dikirim melalui API.
