# ATURAN PROYEK DAN KONTEKS SISTEM: RUANG AMAN

Dokumen ini adalah instruksi otomatis untuk seluruh AI assistant yang bekerja pada repository **Ruang Aman**.

Dokumen pendukung:

- [PROJECT_SPEC.md](PROJECT_SPEC.md) - matriks status dan spesifikasi teknis
- [README.md](README.md) - quick start dan daftar endpoint
- [API_INTEGRATION.md](API_INTEGRATION.md) - kontrak integrasi frontend
- [AGENTS.md](AGENTS.md) - ringkasan aturan repository

## 1. Identitas, Misi, dan Ruang Lingkup

Ruang Aman adalah backend REST API untuk pelaporan, pendampingan, dokumentasi, triase, dan perlindungan korban serta saksi kekerasan seksual di kampus/institusi pendidikan.

Repository ini khusus untuk **backend API Go**. Jangan mengerjakan frontend UI, PWA, atau komponen klien dalam repository ini.

Status audit implementasi: **25 November 2026**.

## 2. Prinsip Wajib

### Trauma-informed

- Gunakan bahasa empatik, tenang, suportif, dan tidak menghakimi.
- Jangan menyalahkan korban atau mengulang asumsi bersalah.
- Respons validasi harus memberi ruang untuk memperbaiki data.
- Tawarkan opsi lewati untuk input non-kritis.
- Hindari bahasa yang mengancam, mempermalukan, atau memaksa pengungkapan.

### Privasi dan zero knowledge

- Pelaporan anonim tidak boleh mencatat IP, User-Agent, fingerprint browser, atau header pelacak.
- Jangan menyimpan PIN dalam plaintext.
- Chat aman harus terisolasi dari analitik pihak ketiga.
- Enkripsi client-side dapat menggunakan ciphertext, IV, dan hash SHA-256.
- Peta panas dihitung berdasarkan lokasi kejadian kampus yang dipilih pelapor dan hanya boleh menampilkan agregasi yang memenuhi k-anonymity.

### Integritas bukti

- Kode kasus menggunakan format `RA-XXXX-XXXX`.
- PIN disimpan dengan Argon2id atau bcrypt.
- Setiap bukti dihitung hash SHA-256.
- Timestamp bukti menggunakan ISO 8601 UTC.
- Bukti mendukung penyimpanan Cloudinary dan fallback lokal.
- Tindakan administratif harus dapat dicatat dalam audit trail rantai hash.

### Zero barrier

- Register dan login bersifat opsional.
- Pelaporan anonim dan teridentifikasi tidak boleh diperlambat oleh kewajiban login.
- Pengguna terautentikasi dapat mengakses `/api/reports/my-reports`.
- Akun teridentifikasi tidak boleh mengubah hak pelaporan anonim.

## 3. Status Endpoint Aktif

Seluruh endpoint berikut telah terdaftar pada router `internal/app/app.go`:

| Metode | Endpoint | Akses |
|---|---|---|
| GET | `/` | Publik |
| GET | `/api/directory?university_id=&category=&city=` | Publik; `university_id` wajib |
| GET | `/api/locations?university_id=` | Publik; lokasi kejadian kampus (`university_id` wajib) |
| GET | `/api/provinces` | Publik; master provinsi |
| GET | `/api/cities?province_id=` | Publik; master kabupaten/kota |
| GET | `/api/universities` | Publik; universitas aktif |
| GET | `/api/universities/applications/template` | Publik; template DOCX |
| POST | `/api/universities/applications` | Publik; data kampus, akun admin, dokumen bertanda tangan |
| POST | `/api/auth/register` | Publik |
| POST | `/api/auth/login` | Publik |
| POST | `/api/auth/profile/history-lock` | JWT pengguna; atur PIN kunci riwayat |
| PUT | `/api/auth/university` | JWT pelapor/saksi |
| POST | `/api/reports/create` | Publik atau JWT; menyertakan `location_id` & multi `vault_keys` |
| POST | `/api/public/track` | Publik; kode kasus + PIN |
| POST | `/api/user/track` | JWT pelapor/saksi; tracking laporan akun tanpa PIN kasus |
| GET | `/api/user/my-reports/info` | JWT pelapor/saksi; info universitas dan status kunci riwayat |
| GET | `/api/reports/my-reports` | JWT pengguna (terproteksi HTTP 423 jika history lock aktif) |
| POST | `/api/reports/my-reports/unlock` | JWT pengguna; buka kunci riwayat laporan dengan PIN |
| DELETE | `/api/reports/delete` | Kode kasus + PIN |
| POST | `/api/vault/upload` | Publik; dengan validasi MIME & ekstensi |
| GET | `/api/chat/messages` | JWT pemilik laporan atau kode kasus + PIN; JWT Satgas (read receipts otomatis) |
| POST | `/api/chat/send` | JWT pemilik laporan atau kode kasus + PIN; JWT Satgas (multi `vault_keys` & validasi MIME) |
| POST | `/api/chat/read` | Kode kasus + PIN atau JWT; tandai pesan terbaca |
| GET | `/api/chat/stream?case_code=&pin=` | Kode kasus + PIN atau JWT; streaming pesan chat SSE secara real-time |
| GET | `/api/articles` | Publik |
| GET | `/api/articles/{id}` | Publik |
| GET | `/api/public/education` | Publik |
| GET | `/api/public/heatmap?university_id=&k=5` | Publik; agregasi lokasi kejadian k-anonymity |
| GET | `/api/incident-categories` | Publik / Read-only; daftar kategori pelaporan kasus |
| GET | `/api/satgas/reports?page=&limit=&search=` | JWT `satgas` atau `super_admin`; filter, pencarian, & paginasi |
| GET | `/api/satgas/reports/export?year=&status=&priority=&category=&search=` | JWT `satgas` atau `super_admin`; ekspor CSV agregat kasus tanpa PII sesuai filter aktif |
| GET | `/api/satgas/reports/{case_code}` | JWT `satgas` atau `super_admin` |
| POST | `/api/satgas/reports/update-status` | JWT `satgas` atau `super_admin`; memicu notifikasi tersamar jika ada email |
| POST | `/api/satgas/reports/notes` | JWT `satgas` atau `super_admin` |
| GET | `/api/superadmin/audit/verify` | JWT `super_admin`; verifikasi keutuhan rantai hash audit log |
| POST | `/api/internal/cron/purge-vault` | Header `X-Cron-Secret` atau JWT `super_admin`; pembersihan bukti kedaluwarsa |
| GET | `/api/superadmin/users` | JWT `super_admin` |
| POST | `/api/superadmin/users` | JWT `super_admin`; termasuk pembuatan akun admin |
| POST | `/api/superadmin/users/toggle` | JWT `super_admin`; admin diganti melalui endpoint penetapan admin |
| GET | `/api/superadmin/stats` | JWT `super_admin` |
| GET | `/api/superadmin/universities` | JWT `super_admin` |
| GET | `/api/superadmin/universities/{id}` | JWT `super_admin`; detail profil, admin, dan lokasi universitas |
| POST | `/api/superadmin/universities` | JWT `super_admin`; wajib `admin_user_id` |
| PUT | `/api/superadmin/universities/{id}/admin` | JWT `super_admin`; menetapkan/mengganti admin |
| GET | `/api/superadmin/university-applications` | JWT `super_admin` |
| POST | `/api/superadmin/university-applications/{id}/review` | JWT `super_admin` |
| GET | `/api/superadmin/university-applications/{id}/document` | JWT `super_admin`; dokumen privat |
| POST | `/api/superadmin/university-applications/{id}/notify` | JWT `super_admin`; kirim ulang email status |
| PUT | `/api/superadmin/users/{id}/university` | JWT `super_admin`; khusus akun Satgas |
| PUT | `/api/superadmin/reports/{case_code}/university` | JWT `super_admin`; hanya laporan lama tanpa universitas |
| GET | `/api/superadmin/directory?university_id=` | JWT `super_admin`; filter opsional |
| GET | `/api/superadmin/directory/{id}` | JWT `super_admin`; detail satu layanan bantuan |
| POST | `/api/superadmin/directory` | JWT `super_admin` |
| PUT | `/api/superadmin/directory/{id}` | JWT `super_admin` |
| DELETE | `/api/superadmin/directory/{id}` | JWT `super_admin` |
| GET | `/api/superadmin/directory-categories` | JWT `super_admin`; master kategori direktori bantuan |
| GET | `/api/superadmin/directory-categories/{id}` | JWT `super_admin`; detail kategori direktori |
| POST | `/api/superadmin/directory-categories` | JWT `super_admin`; tambah kategori direktori (global/univ) |
| PUT | `/api/superadmin/directory-categories/{id}` | JWT `super_admin`; ubah kategori direktori |
| DELETE | `/api/superadmin/directory-categories/{id}` | JWT `super_admin`; hapus kategori direktori |
| GET | `/api/superadmin/incident-categories` | JWT `super_admin`; master kategori pelaporan |
| GET | `/api/superadmin/incident-categories/{id}` | JWT `super_admin`; detail kategori pelaporan |
| POST | `/api/superadmin/incident-categories` | JWT `super_admin`; tambah kategori pelaporan |
| PUT | `/api/superadmin/incident-categories/{id}` | JWT `super_admin`; ubah kategori pelaporan |
| DELETE | `/api/superadmin/incident-categories/{id}` | JWT `super_admin`; hapus kategori pelaporan |

| POST | `/api/superadmin/articles` | JWT `super_admin` |
| PUT | `/api/superadmin/articles/{id}` | JWT `super_admin` |
| DELETE | `/api/superadmin/articles/{id}` | JWT `super_admin` |
| GET | `/api/admin/university` | JWT `admin`; profil universitas sendiri |
| GET | `/api/admin/users` | JWT `admin`; pengguna universitas sendiri |
| GET | `/api/admin/universities/{id}` | JWT `admin`; profil universitas sendiri berdasarkan ID |
| GET | `/api/admin/satgas` | JWT `admin`; Satgas universitas sendiri |
| POST | `/api/admin/satgas` | JWT `admin`; tambah Satgas universitas sendiri |
| PUT | `/api/admin/satgas/{id}` | JWT `admin`; ubah Satgas universitas sendiri |
| POST | `/api/admin/satgas/{id}/toggle` | JWT `admin`; aktif/nonaktif Satgas universitas sendiri |
| GET | `/api/admin/directory/{id}` | JWT `admin`; detail direktori universitas sendiri |
| POST | `/api/admin/directory` | JWT `admin`; direktori universitas sendiri |
| PUT | `/api/admin/directory/{id}` | JWT `admin`; direktori universitas sendiri |
| DELETE | `/api/admin/directory/{id}` | JWT `admin`; direktori universitas sendiri |
| GET | `/api/admin/directory-categories` | JWT `admin`; kategori direktori global + kampus sendiri |
| GET | `/api/admin/directory-categories/{id}` | JWT `admin`; detail kategori direktori kampus sendiri |
| POST | `/api/admin/directory-categories` | JWT `admin`; tambah kategori direktori kampus sendiri |
| PUT | `/api/admin/directory-categories/{id}` | JWT `admin`; ubah kategori direktori kampus sendiri |
| DELETE | `/api/admin/directory-categories/{id}` | JWT `admin`; hapus kategori direktori kampus sendiri |
| GET | `/api/admin/locations` | JWT `admin`; lokasi kejadian universitas sendiri |
| POST | `/api/admin/locations` | JWT `admin`; tambah lokasi kejadian universitas sendiri |
| PUT | `/api/admin/locations/{id}` | JWT `admin`; ubah lokasi kejadian universitas sendiri |
| DELETE | `/api/admin/locations/{id}` | JWT `admin`; hapus lokasi kejadian universitas sendiri |
| GET | `/uploads/{file}` | Berkas fallback lokal |

Fitur-fitur baru atau perubahan route harus diperbarui pada `PROJECT_SPEC.md`, `README.md`, dan `API_INTEGRATION.md`.

### Namespace Endpoint Role

- Endpoint Super Admin berada di `/api/superadmin/*`; admin universitas menggunakan `/api/admin/*`.

### Role Admin Universitas

- `super_admin` dapat melihat semua universitas dan menetapkan atau mengganti satu admin aktif untuk setiap universitas.
- `admin` universitas terikat pada satu `university_id` dan hanya dapat mengelola akun Satgas, direktori, serta master lokasi kejadian kampusnya. Admin tidak mendapat akses lintas universitas atau ke endpoint `/api/superadmin/*`.
- Admin universitas dapat melihat, menambahkan, mengubah, dan menonaktifkan Satgas. Nonaktifkan, jangan hapus, untuk mempertahankan riwayat dan audit.
- Admin tidak otomatis memiliki akses penanganan laporan milik role `satgas`.
- Semua endpoint admin universitas mengambil cakupan dari identitas JWT yang tervalidasi, bukan input bebas.
- Direktori bantuan dan master lokasi kejadian dipisahkan per universitas; setiap entri memiliki `university_id` dan query publik wajib memilih universitas. Data lama tanpa universitas tidak ditampilkan publik dan dapat ditautkan oleh Super Admin.
- Master lokasi kejadian kampus dikelola oleh Admin Universitas melalui `/api/admin/locations`. Super Admin melihat profil dan lokasi universitas melalui `/api/superadmin/universities/{id}`. Pelapor memilih lokasi kejadian ini (`location_id`) saat membuat laporan, yang menjadi dasar kalkulasi titik pada endpoint peta panas publik (`/api/public/heatmap`) dengan penerapan k-anonymity.
- Persetujuan pengajuan universitas mengaktifkan pemohon sebagai `admin`; universitas lama yang belum memiliki admin harus ditetapkan oleh Super Admin.

## 4. Aturan Pengembangan Backend

### Keamanan data

- Jangan mencatat atau menyimpan IP pada rute anonim.
- Jangan menyimpan PIN plaintext.
- Sanitasi input form, JSON, dan upload file.
- Batasi ukuran form dan berkas sesuai konfigurasi handler.
- Hitung SHA-256 untuk setiap berkas bukti yang diterima.
- Hindari logging narasi laporan, PIN, JWT, atau kredensial.

### RBAC

- Lindungi seluruh `/api/satgas/*` dengan role `satgas` atau `super_admin`.
- Lindungi seluruh `/api/superadmin/*` dengan role `super_admin`; lindungi endpoint `/api/admin/*` dengan role `admin` dan batasi operasi pada universitas di JWT.
- Satgas harus memiliki afiliasi `university_id` dan hanya boleh mengakses laporan universitas tersebut; Super Admin dapat mengakses lintas universitas.
- Tamu harus menentukan universitas saat membuat laporan. Akun pelapor/saksi dapat memilih universitas; afiliasi akun otomatis dipakai untuk laporan.
- Pengajuan universitas publik sekaligus mendaftarkan akun admin kampus dan dokumen bertanda tangan; akun tetap nonaktif sampai disetujui Super Admin. Persetujuan mengaktifkannya sebagai admin universitas; email gagal dapat dikirim ulang oleh Super Admin.
- Universitas baru harus memiliki admin aktif; Super Admin dapat mengganti admin tanpa mempertahankan akun lama sebagai admin aktif.
- Jangan hanya mengandalkan route publik untuk otorisasi detail kasus.
- Validasi kredensial kode kasus/PIN untuk akses pelapor pada track, hapus, dan chat.

### Validasi

- Periksa metode HTTP pada handler yang menerimanya.
- Validasi field wajib tanpa menyalahkan pengguna.
- Gunakan status HTTP yang tepat.
- Gunakan pesan JSON yang empatik dan non-victim-blaming.
- Saat field boleh dilewati, jangan mengubahnya menjadi kewajiban tersembunyi.

### Penyimpanan dan audit

- Gunakan database store dan model yang sudah ada.
- Pertahankan fallback Cloudinary/lokal.
- Catat timestamp bukti dengan UTC ISO 8601.
- Catat aksi administratif pada audit log tamper-proof dengan rantai hash.

### Test dan verifikasi

- Jalankan pengujian atau build Go sekecil mungkin untuk perubahan yang dilakukan.
- Verifikasi endpoint melalui route, method, role, dan response shape yang nyata.
- Jangan mengklaim endpoint aktif hanya berdasarkan keberadaan handler tanpa pendaftaran router.
- Untuk perubahan dokumentasi, pastikan semua endpoint dan status matriks sinkron.

## 5. Deployment

- Jalankan lokal melalui `go run main.go`.
- Server memakai fallback port jika port konfigurasi tidak tersedia.
- Entrypoint serverless adalah `api/index.go`.
- Deployment Vercel menggunakan konfigurasi `vercel.json`.
- Middleware global yang diterapkan: CORS, perlindungan privasi, dan autentikasi opsional.
