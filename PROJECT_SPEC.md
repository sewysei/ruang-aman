# Spesifikasi dan Status Implementasi Ruang Aman

Status audit: **25 November 2026**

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
| Direktori Bantuan | `GET /api/directory?university_id=&category=&city=` | Diperbarui | `university_id` wajib; hanya entri universitas aktif yang dipilih dikembalikan. |
| Lokasi Kejadian Kampus | `GET /api/locations?university_id=` | Baru | Publik; daftar lokasi kejadian resmi untuk universitas terpilih (`university_id` wajib). |
| Master Provinsi | `GET /api/provinces` | Baru | Publik; 38 provinsi dengan kode wilayah sebagai ID. |
| Master Kabupaten/Kota | `GET /api/cities?province_id=` | Baru | Publik; 514 kabupaten/kota; filter provinsi opsional. |
| Universitas | `GET /api/universities` | Diperbarui | Publik; hanya universitas aktif; menampilkan `email_domain` jika kampus menentukan domain email. |
| Template Pengajuan Universitas | `GET /api/universities/applications/template` | Selesai | Publik; mengunduh formulir DOCX untuk diisi dan ditandatangani. |
| Pengajuan Universitas | `POST /api/universities/applications` | Diperbarui | Publik; domain email kampus (`email_domain`) opsional, selain data universitas, akun admin dan dokumen. Akun nonaktif sampai disetujui. |
| Registrasi | `POST /api/auth/register` | Diperbarui | Opsional; membuat akun pelapor dengan `email_verified=false`, mengirim tautan verifikasi 30 menit, dan tidak mengembalikan JWT. Email harus memakai domain kampus bila ditetapkan. Pelaporan anonim tetap tersedia. |
| Kirim Ulang Verifikasi | `POST /api/auth/verification/send` | Baru | Publik; body `username`; mengirim tautan baru ke email terdaftar untuk akun pelapor/saksi yang belum terverifikasi. Tautan lama tidak berlaku. |
| Verifikasi Email | `GET /api/auth/verify-email?token=` | Diperbarui | Publik; tautan sekali pakai berlaku 30 menit, mengubah `email_verified` menjadi `true`, lalu redirect 303 ke halaman login web. |
| Login | `POST /api/auth/login` | Diperbarui | Mendukung semua role; akun pelapor/saksi baru harus memverifikasi email sebelum mendapat JWT. Respons `user.phone` berisi nomor telepon akun. |
| Kunci Riwayat (PIN) | `POST /api/auth/profile/history-lock` | Baru | JWT login; mengatur / menghapus PIN kunci riwayat (4-6 digit). |
| Pilih Universitas Akun | `PUT /api/auth/university` | Selesai | JWT pelapor/saksi; mengatur universitas untuk laporan berikutnya. |
| Buat Laporan | `POST /api/reports/create` | Diperbarui | `multipart/form-data`; wajib memilih universitas dan lokasi kejadian (`location_id`); mendukung multi `vault_keys` & validasi MIME bukti. |
| Pelacakan Publik | `POST /api/public/track` | Diperbarui | Kode kasus + PIN; anti brute-force (memori & Upstash Redis). |
| Pelacakan User | `POST /api/user/track` | Baru | JWT pelapor/saksi; hanya laporan terhubung ke akun. |
| Info Riwayat User | `GET /api/user/my-reports/info` | Baru | JWT; universitas akun dan status kunci riwayat. |
| Riwayat Saya | `GET /api/reports/my-reports` | Diperbarui | JWT; daftar berdasarkan pengenal akun HMAC; terproteksi HTTP 423 jika history lock aktif. |
| Buka Kunci Riwayat | `POST /api/reports/my-reports/unlock` | Baru | JWT; memverifikasi PIN Kunci Riwayat sebelum membuka daftar laporan akun. |
| Hapus Laporan | `DELETE /api/reports/delete` | Selesai | Membutuhkan kode kasus dan PIN; menghapus laporan serta relasinya. |
| Brankas Bukti | `POST /api/vault/upload` | Diperbarui | Unggah bukti pra-lapor; validasi MIME whitelist & verifikasi magic bytes anti-malware. |
| Chat - Baca | `GET /api/chat/messages` | Diperbarui | JWT pemilik laporan atau kode kasus+PIN; JWT Satgas; otomatis menandai `is_read = true` saat dibaca lawan bicara. |
| Chat - Kirim | `POST /api/chat/send` | Diperbarui | Mendukung multi `vault_keys`, lampiran aman, dan notifikasi tersamar. |
| Chat - Tandai Terbaca | `POST /api/chat/read` | Baru | Kode kasus+PIN atau JWT; menandai pesan-pesan kasus sebagai terbaca. |
| Chat - Stream Real-time | `GET /api/chat/stream?case_code=&pin=` | Baru | Kode kasus+PIN atau JWT; streaming pesan Server-Sent Events (SSE) tanpa polling berulang. |
| Artikel Publik | `GET /api/articles?category=` | Selesai | Daftar artikel, filter kategori opsional. |
| Detail Artikel | `GET /api/articles/{id}` | Selesai | Detail artikel publik. |
| Edukasi Publik | `GET /api/public/education?category=` | Selesai | Mengembalikan daftar artikel edukasi. |
| Peta Panas | `GET /api/user/heatmap`, `/api/satgas/heatmap`, `/api/admin/heatmap`, `/api/superadmin/heatmap` | Diperbarui | JWT sesuai namespace peran; tiga jalur pertama memakai afiliasi universitas akun, sedangkan Super Admin wajib memilih `university_id`. Route lama `/api/public/heatmap` mengembalikan 404. Hanya area yang memenuhi ambang k-anonymity ditampilkan. |
| Satgas - Daftar | `GET /api/satgas/reports?page=&limit=&search=` | Diperbarui | JWT `satgas` atau `super_admin`; paginasi (`total_items`, `total_pages`), filter, & pencarian kata kunci. |
| Satgas - Ekspor CSV | `GET /api/satgas/reports/export?year=&status=&priority=&category=&search=` | Diperbarui | JWT `satgas` atau `super_admin`; unduh rekapitulasi kepatuhan Kemendikbudristek tanpa PII sesuai filter aktif. |
| Satgas - Detail | `GET /api/satgas/reports/{case_code}` | Selesai | JWT `satgas` atau `super_admin`. |
| Satgas - Status | `POST /api/satgas/reports/update-status` | Diperbarui | Perbarui status dan catatan publik; kirim notifikasi tersamar jika pelapor memiliki email. |
| Satgas - Catatan | `POST /api/satgas/reports/notes` | Selesai | Catatan internal rahasia. |
| Super Admin - Verifikasi Audit | `GET /api/superadmin/audit/verify` | Baru | JWT `super_admin`; memeriksa keutuhan seluruh rantai hash audit log (tamper-proof). |
| Cron - Purge Brankas | `GET/POST /api/internal/cron/purge-vault?days=14` | Diperbarui | Vercel Cron memakai `GET` dengan Bearer `CRON_SECRET`; `POST` juga menerima `X-Cron-Secret` atau JWT `super_admin`. Tanpa secret, hanya JWT Super Admin yang diizinkan. |
| Super Admin - Pengguna | `GET /api/superadmin/users` | Selesai | Daftar akun; JWT `super_admin`. |
| Super Admin - Buat Pengguna | `POST /api/superadmin/users` | Selesai | Tambah akun, termasuk admin universitas yang belum ditetapkan; JWT `super_admin`. |
| Super Admin - Toggle Pengguna | `POST /api/superadmin/users/toggle` | Selesai | Aktif/nonaktif akun; admin universitas harus diganti melalui endpoint penetapan admin. |
| Super Admin - Statistik | `GET /api/superadmin/stats` | Selesai | Statistik agregat tanpa data pribadi. |
| Super Admin - Universitas | `GET /api/superadmin/universities`, `GET/POST /api/superadmin/universities/{id}` | Diperbarui | Daftar, detail profil + admin + lokasi, dan tambah universitas dengan `email_domain` opsional; pembuatan wajib menyertakan `admin_user_id`; JWT `super_admin`. |
| Super Admin - Tetapkan Admin Universitas | `PUT /api/superadmin/universities/{id}/admin` | Selesai | JWT `super_admin`; menetapkan atau mengganti admin aktif universitas. |
| Super Admin - Pengajuan Universitas | `GET /api/superadmin/university-applications`, `GET /api/superadmin/university-applications/{id}`, `POST /api/superadmin/university-applications/{id}/review` | Diperbarui | Detail pengajuan berdasarkan ID (metadata tanpa dokumen); persetujuan mengaktifkan pemohon sebagai admin universitas. |
| Super Admin - Dokumen Pengajuan | `GET /api/superadmin/university-applications/{id}/document` | Selesai | Unduh dokumen bertanda tangan; JWT `super_admin`. |
| Super Admin - Kirim Ulang Email Status | `POST /api/superadmin/university-applications/{id}/notify` | Selesai | Kirim ulang notifikasi jika pengiriman otomatis gagal; JWT `super_admin`. |
| Super Admin - Afiliasi Satgas | `PUT /api/superadmin/users/{id}/university` | Selesai | Menetapkan universitas aktif bagi akun Satgas lama; JWT `super_admin`. |
| Super Admin - Migrasi Laporan Lama | `PUT /api/superadmin/reports/{case_code}/university` | Selesai | Menautkan laporan lama yang belum beruniversitas; laporan yang sudah tertaut tidak dapat dipindah lewat endpoint ini. |
| Admin Universitas - Profil Universitas | `GET /api/admin/university`, `GET /api/admin/universities/{id}` | Baru | JWT `admin`; mendapatkan informasi universitas milik admin sendiri. |
| Admin Universitas - Daftar Pengguna | `GET /api/admin/users` | Baru | JWT `admin`; pengguna yang terafiliasi pada universitas admin. |
| Admin Universitas - Daftar Satgas | `GET /api/admin/satgas` | Diperbarui | JWT `admin`; hanya Satgas di universitas akun admin, termasuk `location_name` dari lokasi penugasan kampusnya. |
| Admin Universitas - Tambah Satgas | `POST /api/admin/satgas` | Selesai | JWT `admin`; membuat Satgas di universitas akun admin. |
| Admin Universitas - Ubah Satgas | `PUT /api/admin/satgas/{id}` | Selesai | JWT `admin`; hanya akun Satgas di universitas admin. |
| Admin Universitas - Aktif/nonaktif Satgas | `POST /api/admin/satgas/{id}/toggle` | Selesai | JWT `admin`; menonaktifkan akun mempertahankan riwayat penanganan. |
| Admin Universitas - Kelola Direktori | `GET/POST /api/admin/directory`, `GET/PUT/DELETE /api/admin/directory/{id}` | Selesai | JWT `admin`; hanya direktori universitas pada JWT. |
| Admin Universitas - Kategori Direktori | `GET/POST /api/admin/directory-categories`, `GET/PUT/DELETE /api/admin/directory-categories/{id}` | Baru | JWT `admin`; CRUD kategori bantuan kampus sendiri + melihat kategori global. |
| Admin Universitas - Kelola Lokasi Kejadian | `GET/POST /api/admin/locations`, `PUT/DELETE /api/admin/locations/{id}` | Baru | JWT `admin`; CRUD lokasi kejadian kampus untuk universitasnya sendiri. |
| Super Admin - Lihat Direktori | `GET /api/superadmin/directory?university_id=`, `GET /api/superadmin/directory/{id}` | Selesai | JWT `super_admin`; filter universitas opsional atau ambil detail item berdasarkan ID. |
| Super Admin - Kelola Direktori | `POST /api/superadmin/directory`, `PUT/DELETE /api/superadmin/directory/{id}` | Selesai | JWT `super_admin`; dapat mengelola direktori semua universitas. |
| Super Admin - Kategori Direktori | `GET/POST /api/superadmin/directory-categories`, `GET/PUT/DELETE /api/superadmin/directory-categories/{id}` | Baru | JWT `super_admin`; CRUD master kategori direktori bantuan (global maupun per univ). |
| Super Admin - Kategori Pelaporan Kasus | `GET/POST /api/superadmin/incident-categories`, `GET/PUT/DELETE /api/superadmin/incident-categories/{id}` | Baru | JWT `super_admin`; CRUD master kategori pelaporan (read-only publik di `GET /api/incident-categories`). |
| Super Admin - Detail Lokasi Universitas | `GET /api/superadmin/universities/{id}` | Diperbarui | JWT `super_admin`; profil universitas, admin terafiliasi, dan lokasi kejadian yang dikelola admin universitas. Tidak ada CRUD lokasi langsung oleh Super Admin. |
| Super Admin - Kategori Artikel | `GET/POST /api/superadmin/article-categories`, `GET/PUT/DELETE /api/superadmin/article-categories/{name}` | Baru | JWT `super_admin`; kategori unik tanpa beda huruf besar/kecil, rename memperbarui artikel, kategori terpakai tidak bisa dihapus. |
| Super Admin - Detail Artikel | `GET /api/superadmin/articles/{id}` | Baru | JWT `super_admin`; detail artikel berdasarkan ID. |
| Super Admin - Buat Artikel | `POST /api/superadmin/articles` | Diperbarui | JWT `super_admin`; kategori harus sudah terdaftar. |
| Super Admin - Ubah/Hapus Artikel | `PUT/DELETE /api/superadmin/articles/{id}` | Selesai | JWT `super_admin`. |
| Berkas Lokal | `GET /uploads/{file}` | Selesai | Fallback HTTP untuk berkas yang tersimpan lokal. |

### Namespace Endpoint Role

- Endpoint Super Admin berada pada prefix `/api/superadmin/*`; admin universitas menggunakan `/api/admin/*`.
- Setiap entri direktori bantuan dan master lokasi kejadian memiliki `university_id`; daftar publik wajib memilih universitas. Admin hanya mengelola data universitas pada JWT, sedangkan Super Admin dapat mengelola lintas universitas. Data direktori lama tanpa universitas tidak ditampilkan kepada publik dan harus ditautkan oleh Super Admin.

## Spesifikasi Teknis

### Format, Lokasi Kejadian, dan Privasi

- Kode kasus menggunakan format `RA-XXXX-XXXX`.
- PIN dibuat acak, hanya dikembalikan saat laporan dibuat, dan disimpan sebagai hash.
- Bukti dihitung `SHA-256` serta dicatat timestamp `uploaded_at_iso` dalam format UTC.
- Berkas mendukung penyimpanan Cloudinary dan fallback penyimpanan lokal/in-memory.
- Mode lapor anonim tidak boleh mencatat IP, User-Agent, atau sidik jari browser.
- Chat tidak boleh mengirim data kasus ke analitik pihak ketiga.
- Master lokasi kejadian kampus mencakup `id`, `university_id`, `name`, `latitude`, `longitude`, dan `description`. Pelapor dapat memilih lokasi kejadian terdaftar (`location_id`) pada laporan.
- Peta Panas (`/api/user/heatmap`, `/api/satgas/heatmap`, `/api/admin/heatmap`, `/api/superadmin/heatmap`) dihitung per titik lokasi kejadian kampus:
  - Mengagregasikan total laporan untuk setiap lokasi yang dipilih pelapor pada satu universitas. Pelapor/saksi, Satgas, dan admin menggunakan `university_id` akun; Super Admin wajib mengirim `university_id` universitas yang ingin dilihat.
  - Menerapkan privasi k-anonymity (ambang batas $k$, minimum dan default 5). Permintaan `k` di bawah 5 memakai 5. Lokasi dengan frekuensi laporan $< k$ disamarkan ke dalam `masked_areas_count` dan `masked_reports_total`.
  - Lokasi yang memenuhi ambang menampilkan `campus_area`, koordinat dengan penyesuaian offset acak (`lat_offset`, `lng_offset`) agar tidak mengekspos titik persis, tingkat risiko (`risk_level`), dan distribusi waktu kejadian.

### RBAC

- `pelapor`: akses riwayat akun dan laporan teridentifikasi milik akun.
- `saksi`: dapat membuat laporan dengan relasi saksi.
- `satgas`: wajib memiliki `university_id`; hanya dapat melihat dan menangani laporan dari universitas afiliasinya.
- `admin`: maksimal dua akun admin aktif dan minimal satu admin aktif untuk setiap universitas aktif; hanya mengelola akun Satgas, direktori, dan master lokasi kejadian pada universitasnya. Admin tidak dapat mengakses data universitas lain atau endpoint `/api/superadmin/*`.
- `super_admin`: dapat melihat semua universitas, mengakses `/api/satgas/*` lintas universitas, dan seluruh `/api/superadmin/*`; dapat menetapkan atau mengganti admin universitas serta mengelola direktori dan lokasi kejadian seluruh kampus.
- Setiap universitas baru dibuat bersama admin aktif atau melalui persetujuan pengajuan. Universitas lama yang belum memiliki admin harus ditetapkan melalui endpoint Super Admin.
- Admin universitas tidak otomatis memperoleh akses penanganan laporan sebagai Satgas. Pengurangan Satgas dilakukan dengan menonaktifkan akun agar jejak audit dan riwayat penanganan tetap utuh.
- Tamu memilih universitas pada saat membuat laporan. Akun pelapor/saksi dapat memilih universitas; bila telah terafiliasi, laporan otomatis menggunakan universitas akun.
- Master wilayah menyimpan relasi kabupaten/kota ke provinsi. Universitas menggunakan `city_id` dan `province_id` tervalidasi; jika lokasi disertakan, kedua ID harus cocok.
- Pengajuan universitas bersifat publik dan sekaligus mendaftarkan akun admin kampus serta mengunggah dokumen persetujuan bertanda tangan. Akun disimpan nonaktif dan tidak dapat login sampai persetujuan Super Admin.
- Persetujuan membuat universitas dan mengaktifkan pemohon sebagai `admin` universitas tersebut; penolakan membiarkan akun nonaktif. Universitas lama memerlukan penetapan admin secara manual oleh Super Admin.
- Setiap universitas dapat memiliki maksimal dua admin aktif dan wajib memiliki minimal satu admin aktif. Penambahan akun admin baru saat sudah ada dua admin aktif akan ditolak sampai salah satu dinonaktifkan. Penonaktifan admin melalui endpoint toggle memerlukan minimal satu admin pengganti tetap aktif. Pembuatan, aktivasi, dan penonaktifan admin dicatat pada audit trail.
- Email keputusan pengajuan dikirim melalui SMTP. Jika email gagal dikirim, Super Admin dapat mengirim ulang.
- Dokumen pengajuan dibatasi ke PDF/JPEG/PNG dan disimpan privat, tidak melalui URL berkas publik.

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
