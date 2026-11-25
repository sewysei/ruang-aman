# API Baru dan Pembaruan: Pengajuan Universitas

Dokumen ini menggantikan seluruh isi `new_api.md` sebelumnya. Isinya hanya alur dan kontrak endpoint baru/berubah untuk pendaftaran universitas, dokumen persetujuan, akun admin kampus, serta email status.

## Alur Pendaftaran

1. Perwakilan kampus mengunduh template DOCX melalui endpoint publik.
2. Template dilengkapi, ditandatangani pihak berwenang, lalu dipindai sebagai PDF/JPEG/PNG.
3. Perwakilan mengirim satu pengajuan publik yang berisi data universitas, data kredensial akun admin kampus, dan dokumen yang ditandatangani. Tidak perlu login sebelumnya.
4. Server membuat akun admin berstatus nonaktif dan pengajuan berstatus `pending`. Akun belum dapat login dan universitas belum muncul sebagai pilihan pelapor.
5. Super Admin meninjau pengajuan dan dokumen. Persetujuan membuat universitas, mengaktifkan akun sebagai Satgas untuk universitas itu, lalu mengirim email status. Penolakan mengirim email status juga, dan akun tetap nonaktif.
6. Jika email tidak terkirim, pengajuan tetap sudah diputuskan; Super Admin dapat mengirim ulang notifikasi.

## Konfigurasi Email

Notifikasi menggunakan pustaka Go `github.com/wneessen/go-mail` melalui SMTP, setara fungsi pengiriman email seperti Nodemailer.

Atur environment berikut pada server:

```text
SMTP_HOST=smtp.example.com
SMTP_PORT=587
SMTP_USERNAME=
SMTP_PASSWORD=
SMTP_FROM_EMAIL=ruangaman@example.com
SMTP_FROM_NAME=Ruang Aman
```

Port `587` digunakan untuk SMTP dengan STARTTLS. Kredensial SMTP tidak dikirim lewat API dan jangan disimpan di repositori. Semua pengaturan pengirim/SMTP harus tersedia untuk mengirim email.

## Endpoint Baru

### `GET /api/universities/applications/template`

Publik. Mengunduh `template-pengajuan-universitas.docx`. Formulir menyediakan bagian nama dan alamat universitas, identitas serta jabatan pihak berwenang, pernyataan persetujuan, tanggal, tanda tangan, dan stempel resmi.

### `POST /api/universities/applications`

Publik, tanpa JWT. Kirim sebagai `multipart/form-data`:

| Field | Tipe | Wajib | Keterangan |
|---|---|---:|---|
| `university_name` | text | Ya | Nama universitas |
| `city` | text | Tidak | Kota |
| `province` | text | Tidak | Provinsi |
| `admin_username` | text | Ya | Username akun admin kampus, minimal 3 karakter |
| `admin_password` | text | Ya | Kata sandi, minimal 6 karakter; disimpan dengan bcrypt |
| `admin_name` | text | Ya | Nama pemegang akun |
| `admin_email` | text | Ya | Email login dan penerima status pengajuan |
| `admin_phone` | text | Tidak | Nomor kontak |
| `reason` | text | Ya | Alasan pengajuan |
| `authorization_document` | file | Ya | Dokumen bertanda tangan dalam PDF/JPEG/PNG, maksimal 10 MB |

Validasi konten berkas dilakukan di server; hanya PDF, JPEG, dan PNG yang diterima. Berkas disimpan privat dalam database dan tidak mendapat URL publik.

Response `201 Created`:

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
    "document_sha256": "<sha256>",
    "notification_status": "not_sent"
  }
}
```

Pengajuan dengan nama universitas terdaftar atau username yang telah digunakan ditolak dengan `409 Conflict`. Akun baru belum aktif dan login akan ditolak sampai pengajuan disetujui. Pengajuan yang ditolak tidak mengaktifkan akun.

## Endpoint Super Admin

Semua endpoint berikut memerlukan JWT role `super_admin`.

### `GET /api/admin/university-applications`

Mengembalikan pengajuan termasuk status, informasi admin kampus, metadata dokumen, serta status pengiriman email. Isi file tidak disertakan dalam daftar.

### `GET /api/admin/university-applications/{id}/document`

Mengunduh dokumen bertanda tangan untuk ditinjau. Endpoint terlindungi; tidak ada tautan publik untuk berkas ini.

### `POST /api/admin/university-applications/{id}/review`

Keputusan:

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

Saat disetujui, sistem membuat universitas, mengaktifkan akun pendaftar sebagai `satgas` yang terafiliasi ke universitas tersebut, dan mengirim email pemberitahuan. Universitas baru tersedia pada `GET /api/universities` setelah keputusan persetujuan disimpan. Saat ditolak, akun tetap nonaktif dan email penolakan dikirim dengan catatan jika diberikan.

Response mencantumkan `notification_status`. Jika SMTP gagal, keputusan tetap tersimpan dan response secara eksplisit menandai notifikasi gagal; keputusan tidak dapat diulang sebagai review baru.

### `POST /api/admin/university-applications/{id}/notify`

Mencoba ulang pengiriman email keputusan untuk pengajuan yang sudah ditinjau. Gunakan jika `notification_status` sebelumnya `failed` atau masih `pending`. Pengiriman yang berhasil mengubah status menjadi `sent`.

### Endpoint pengelolaan universitas lain

| Metode dan endpoint | Kegunaan |
|---|---|
| `GET /api/universities` | Daftar universitas aktif untuk pilihan pelapor |
| `GET /api/admin/universities` | Daftar universitas untuk Super Admin |
| `POST /api/admin/universities` | Tambah universitas langsung oleh Super Admin |
| `PUT /api/admin/users/{id}/university` | Mengatur afiliasi Satgas lama |
| `PUT /api/admin/reports/{case_code}/university` | Menautkan laporan lama yang belum mempunyai universitas |

## Kontrak yang Diperbarui

- `POST /api/universities/applications` tidak lagi meminta pengguna login atau membuat akun sebelumnya. Data akun admin dan pengajuan dibuat bersamaan.
- `POST /api/auth/register` tetap untuk akun pelapor biasa; alur pendaftaran universitas tidak menggunakan endpoint ini.
- Akun yang menunggu persetujuan tidak dapat dipakai untuk login. Setelah disetujui, akun menjadi Satgas dengan `university_id` yang baru dibuat.
- `GET /api/universities` hanya menyajikan universitas aktif yang telah disetujui/ditambahkan Super Admin.
- Satgas hanya dapat menangani laporan dan chat di universitas afiliasinya; Super Admin tetap lintas universitas.
- Dokumen pengajuan memuat data institusi yang dapat mengidentifikasi pihak berwenang, sehingga akses file dibatasi kepada Super Admin.
