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
| Universitas | `GET /api/universities` | Selesai | Publik; hanya universitas aktif yang telah disetujui. |
| Template Pengajuan Universitas | `GET /api/universities/applications/template` | Selesai | Publik; mengunduh formulir DOCX untuk diisi dan ditandatangani. |
| Pengajuan Universitas | `POST /api/universities/applications` | Diperbarui | Publik; mengirim data universitas, registrasi akun admin kampus, dan dokumen bertanda tangan. Akun nonaktif sampai disetujui. |
| Registrasi | `POST /api/auth/register` | Selesai | Opsional; menghasilkan JWT. |
| Login | `POST /api/auth/login` | Selesai | Mendukung role pelapor, saksi, satgas, admin, super_admin. |
| Pilih Universitas Akun | `PUT /api/auth/university` | Selesai | JWT pelapor/saksi; mengatur universitas untuk laporan berikutnya. |
| Buat Laporan | `POST /api/reports/create` | Diperbarui | `multipart/form-data`; wajib memilih universitas dan memilih lokasi kejadian terdaftar (`location_id`); akun terafiliasi otomatis memakai universitas akunnya. |
| Pelacakan | `POST /api/reports/track` | Selesai | Membutuhkan kode kasus dan PIN; anti brute-force. |
| Riwayat Saya | `GET /api/reports/my-reports` | Selesai | JWT; daftar berdasarkan pengenal akun HMAC. |
| Hapus Laporan | `DELETE /api/reports/delete` | Selesai | Membutuhkan kode kasus dan PIN; menghapus laporan serta relasinya. |
| Brankas Bukti | `POST /api/vault/upload` | Selesai | Unggah bukti pra-lapor dan menghasilkan vault token. |
| Chat - Baca | `GET /api/chat/messages` | Selesai | JWT pemilik laporan atau kode kasus+PIN untuk pelapor; JWT Satgas untuk petugas. |
| Chat - Kirim | `POST /api/chat/send` | Selesai | JWT pemilik laporan atau kode kasus+PIN untuk pelapor; JWT Satgas untuk petugas. Mendukung teks JSON, `vault_key`, dan lampiran `multipart/form-data` ke Cloudinary. |
| Artikel Publik | `GET /api/articles?category=` | Selesai | Daftar artikel, filter kategori opsional. |
| Detail Artikel | `GET /api/articles/{id}` | Selesai | Detail artikel publik. |
| Edukasi Publik | `GET /api/public/education?category=` | Selesai | Mengembalikan daftar artikel edukasi. |
| Peta Panas | `GET /api/public/heatmap?university_id=&k=5` | Diperbarui | Peta panas dihitung per titik lokasi kejadian kampus pilihan pelapor; filter `university_id` opsional; hanya area memenuhi ambang k-anonymity ditampilkan. |
| Satgas - Daftar | `GET /api/satgas/reports?status=&priority=&category=` | Selesai | JWT `satgas` atau `super_admin`. |
| Satgas - Detail | `GET /api/satgas/reports/{case_code}` | Selesai | JWT `satgas` atau `super_admin`. |
| Satgas - Status | `POST /api/satgas/reports/update-status` | Selesai | Perbarui status dan catatan publik. |
| Satgas - Catatan | `POST /api/satgas/reports/notes` | Selesai | Catatan internal rahasia. |
| Super Admin - Pengguna | `GET /api/superadmin/users` | Selesai | Daftar akun; JWT `super_admin`. |
| Super Admin - Buat Pengguna | `POST /api/superadmin/users` | Selesai | Tambah akun, termasuk admin universitas yang belum ditetapkan; JWT `super_admin`. |
| Super Admin - Toggle Pengguna | `POST /api/superadmin/users/toggle` | Selesai | Aktif/nonaktif akun; admin universitas harus diganti melalui endpoint penetapan admin. |
| Super Admin - Statistik | `GET /api/superadmin/stats` | Selesai | Statistik agregat tanpa data pribadi. |
| Super Admin - Universitas | `GET /api/superadmin/universities`, `POST /api/superadmin/universities` | Diperbarui | Daftar dan tambah universitas; pembuatan wajib menyertakan `admin_user_id`; JWT `super_admin`. |
| Super Admin - Tetapkan Admin Universitas | `PUT /api/superadmin/universities/{id}/admin` | Selesai | JWT `super_admin`; menetapkan atau mengganti admin aktif universitas. |
| Super Admin - Pengajuan Universitas | `GET /api/superadmin/university-applications`, `POST /api/superadmin/university-applications/{id}/review` | Diperbarui | Persetujuan mengaktifkan pemohon sebagai admin universitas. |
| Super Admin - Dokumen Pengajuan | `GET /api/superadmin/university-applications/{id}/document` | Selesai | Unduh dokumen bertanda tangan; JWT `super_admin`. |
| Super Admin - Kirim Ulang Email Status | `POST /api/superadmin/university-applications/{id}/notify` | Selesai | Kirim ulang notifikasi jika pengiriman otomatis gagal; JWT `super_admin`. |
| Super Admin - Afiliasi Satgas | `PUT /api/superadmin/users/{id}/university` | Selesai | Menetapkan universitas aktif bagi akun Satgas lama; JWT `super_admin`. |
| Super Admin - Migrasi Laporan Lama | `PUT /api/superadmin/reports/{case_code}/university` | Selesai | Menautkan laporan lama yang belum beruniversitas; laporan yang sudah tertaut tidak dapat dipindah lewat endpoint ini. |
| Admin Universitas - Daftar Satgas | `GET /api/admin/satgas` | Selesai | JWT `admin`; hanya Satgas di universitas akun admin. |
| Admin Universitas - Tambah Satgas | `POST /api/admin/satgas` | Selesai | JWT `admin`; membuat Satgas di universitas akun admin. |
| Admin Universitas - Ubah Satgas | `PUT /api/admin/satgas/{id}` | Selesai | JWT `admin`; hanya akun Satgas di universitas admin. |
| Admin Universitas - Aktif/nonaktif Satgas | `POST /api/admin/satgas/{id}/toggle` | Selesai | JWT `admin`; menonaktifkan akun mempertahankan riwayat penanganan. |
| Admin Universitas - Kelola Direktori | `POST /api/admin/directory`, `PUT/DELETE /api/admin/directory/{id}` | Selesai | JWT `admin`; hanya direktori universitas pada JWT. |
| Admin Universitas - Kelola Lokasi Kejadian | `GET/POST /api/admin/locations`, `PUT/DELETE /api/admin/locations/{id}` | Baru | JWT `admin`; CRUD lokasi kejadian kampus untuk universitasnya sendiri. |
| Super Admin - Lihat Direktori | `GET /api/superadmin/directory?university_id=` | Selesai | JWT `super_admin`; filter universitas opsional, tanpa filter menampilkan semua. |
| Super Admin - Kelola Direktori | `POST /api/superadmin/directory`, `PUT/DELETE /api/superadmin/directory/{id}` | Selesai | JWT `super_admin`; dapat mengelola direktori semua universitas. |
| Super Admin - Kelola Lokasi Kejadian | `GET/POST /api/superadmin/locations`, `PUT/DELETE /api/superadmin/locations/{id}` | Baru | JWT `super_admin`; CRUD lokasi kejadian seluruh universitas (`university_id` wajib pada body). |
| Super Admin - Buat Artikel | `POST /api/superadmin/articles` | Selesai | JWT `super_admin`. |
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
- Peta Panas (`/api/public/heatmap`) dihitung per titik lokasi kejadian kampus:
  - Mengagregasikan total laporan untuk setiap lokasi yang dipilih pelapor pada `university_id` (opsional filter universitas).
  - Menerapkan privasi k-anonymity (ambang batas $k$, default 5). Lokasi dengan frekuensi laporan $< k$ disamarkan ke dalam `masked_areas_count` dan `masked_reports_total`.
  - Lokasi yang memenuhi ambang menampilkan `campus_area`, koordinat dengan penyesuaian offset acak (`lat_offset`, `lng_offset`) agar tidak mengekspos titik persis, tingkat risiko (`risk_level`), dan distribusi waktu kejadian.

### RBAC

- `pelapor`: akses riwayat akun dan laporan teridentifikasi milik akun.
- `saksi`: dapat membuat laporan dengan relasi saksi.
- `satgas`: wajib memiliki `university_id`; hanya dapat melihat dan menangani laporan dari universitas afiliasinya.
- `admin`: tepat satu akun admin aktif untuk setiap universitas aktif; hanya mengelola akun Satgas, direktori, dan master lokasi kejadian pada universitasnya. Admin tidak dapat mengakses data universitas lain atau endpoint `/api/superadmin/*`.
- `super_admin`: dapat melihat semua universitas, mengakses `/api/satgas/*` lintas universitas, dan seluruh `/api/superadmin/*`; dapat menetapkan atau mengganti admin universitas serta mengelola direktori dan lokasi kejadian seluruh kampus.
- Setiap universitas baru dibuat bersama admin aktif atau melalui persetujuan pengajuan. Universitas lama yang belum memiliki admin harus ditetapkan melalui endpoint Super Admin.
- Admin universitas tidak otomatis memperoleh akses penanganan laporan sebagai Satgas. Pengurangan Satgas dilakukan dengan menonaktifkan akun agar jejak audit dan riwayat penanganan tetap utuh.
- Tamu memilih universitas pada saat membuat laporan. Akun pelapor/saksi dapat memilih universitas; bila telah terafiliasi, laporan otomatis menggunakan universitas akun.
- Master wilayah menyimpan relasi kabupaten/kota ke provinsi. Universitas menggunakan `city_id` dan `province_id` tervalidasi; jika lokasi disertakan, kedua ID harus cocok.
- Pengajuan universitas bersifat publik dan sekaligus mendaftarkan akun admin kampus serta mengunggah dokumen persetujuan bertanda tangan. Akun disimpan nonaktif dan tidak dapat login sampai persetujuan Super Admin.
- Persetujuan membuat universitas dan mengaktifkan pemohon sebagai `admin` universitas tersebut; penolakan membiarkan akun nonaktif. Universitas lama memerlukan penetapan admin secara manual oleh Super Admin.
- Setiap universitas hanya boleh memiliki satu admin aktif. Pembuatan, penggantian, dan penonaktifan admin dilakukan Super Admin serta dicatat pada audit trail.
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
