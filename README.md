# Ruang Aman - Backend API

Backend REST API Go untuk pelaporan, pendampingan, dokumentasi aman, dan penanganan kasus kekerasan seksual di lingkungan kampus/institusi pendidikan.

Repositori ini hanya mencakup backend. Frontend Web/PWA diperlakukan sebagai aplikasi klien terpisah.

## Dokumentasi

- [PROJECT_SPEC.md](PROJECT_SPEC.md) - status implementasi dan matriks spesifikasi teknis
- [API_INTEGRATION.md](API_INTEGRATION.md) - kontrak API untuk integrasi frontend
- [postman_collection.json](postman_collection.json) - koleksi Postman untuk pengujian endpoint

## Cara Menjalankan

### Lokal

```bash
# Pastikan konfigurasi environment sudah tersedia
go run main.go
```

Server mencoba port dari konfigurasi, lalu port cadangan `5000`, `8888`, `9000`, `4000`, atau `3000`.

Isi `JWT_SECRET` dan `ACCOUNT_HASH_SALT` dengan secret acak yang stabil sebelum menjalankan server; aplikasi menolak startup jika salah satunya kosong. Isi `CRON_SECRET` agar Vercel Cron dapat mengakses jalur purge melalui `GET` dengan `Authorization: Bearer <CRON_SECRET>`. Pemanggilan manual `POST` juga menerima `X-Cron-Secret` atau JWT Super Admin. Tanpa `CRON_SECRET`, jalur purge hanya dapat digunakan oleh Super Admin yang login. Jangan gunakan nilai contoh yang pernah tercantum dalam repositori sebagai secret deployment.

```text
http://localhost:<port>
```

### Vercel Serverless

Entrypoint: `api/index.go`

```bash
git push origin main
```

Live URL default proyek: `https://ruang-aman-backend.vercel.app`

## Daftar Endpoint Aktif

| Metode | Endpoint | Akses |
|---|---|---|
| GET | `/` | Publik, health check |
| GET | `/api/directory?university_id=&category=&city=` | Publik; `university_id` wajib |
| GET | `/api/locations?university_id=` | Publik; lokasi kejadian kampus (`university_id` wajib) |
| GET | `/api/provinces` | Publik; 38 provinsi |
| GET | `/api/cities?province_id=` | Publik; 514 kabupaten/kota, filter provinsi opsional |
| GET | `/api/universities` | Publik; universitas aktif, termasuk `email_domain` jika ditetapkan |
| GET | `/api/universities/applications/template` | Publik; unduh template DOCX |
| POST | `/api/universities/applications` | Publik; data kampus + `email_domain` opsional + akun admin + dokumen bertanda tangan |
| POST | `/api/auth/register` | Publik; akun baru menunggu verifikasi email, tanpa JWT otomatis |
| POST | `/api/auth/verification/send` | Publik; kirim ulang tautan verifikasi 30 menit berdasarkan `username` |
| GET | `/api/auth/verify-email?token=` | Publik; verifikasi email sekali pakai lalu redirect ke halaman login web |
| POST | `/api/auth/login` | Publik; email akun baru harus terverifikasi |
| POST | `/api/auth/profile/history-lock` | JWT pengguna; atur / hapus PIN kunci riwayat |
| PUT | `/api/auth/university` | JWT pelapor/saksi |
| POST | `/api/reports/create` | Publik atau JWT; dukungan `location_id` & multi `vault_keys` |
| POST | `/api/public/track` | Publik; kode kasus + PIN |
| POST | `/api/user/track` | JWT pelapor/saksi; tracking laporan milik akun tanpa PIN kasus |
| GET | `/api/reports/my-reports` | JWT pelapor (terproteksi HTTP 423 jika kunci riwayat aktif) |
| GET | `/api/user/my-reports/info` | JWT pelapor/saksi; info universitas dan status kunci riwayat |
| POST | `/api/reports/my-reports/unlock` | JWT pelapor; buka kunci riwayat laporan via PIN |
| DELETE | `/api/reports/delete` | Kode kasus + PIN |
| POST | `/api/vault/upload` | Publik; dengan validasi MIME & ekstensi |
| GET | `/api/chat/messages?case_code=&pin=` | JWT pemilik laporan atau kode kasus+PIN; JWT Satgas (read receipts otomatis) |
| POST | `/api/chat/send` | JWT pemilik laporan atau kode kasus+PIN; JWT Satgas; multi `vault_keys` & notifikasi tersamar |
| POST | `/api/chat/read` | Kode kasus+PIN atau JWT; tandai pesan terbaca |
| GET | `/api/chat/stream?case_code=&pin=` | Kode kasus+PIN atau JWT; streaming pesan SSE real-time |
| GET | `/api/articles?category=` | Publik |
| GET | `/api/articles/{id}` | Publik |
| GET | `/api/public/education?category=` | Publik |
| GET | `/api/user/heatmap?k=5` | JWT pelapor/saksi; universitas afiliasi akun |
| GET | `/api/satgas/heatmap?k=5` | JWT Satgas; universitas afiliasi akun |
| GET | `/api/admin/heatmap?k=5` | JWT admin; universitas afiliasi akun |
| GET | `/api/superadmin/heatmap?university_id=&k=5` | JWT Super Admin; `university_id` wajib |
| GET | `/api/incident-categories` | Publik / Read-only; master kategori pelaporan kasus |
| GET | `/api/satgas/reports?page=&limit=&search=` | JWT `satgas` atau `super_admin`; filter, pencarian, & paginasi |
| GET | `/api/satgas/reports/export?year=&status=&priority=&category=&search=` | JWT `satgas` atau `super_admin`; unduh CSV kepatuhan Kemendikbudristek sesuai filter aktif |
| GET | `/api/satgas/reports/{case_code}` | JWT `satgas` atau `super_admin` |
| POST | `/api/satgas/reports/update-status` | JWT `satgas` atau `super_admin` |
| POST | `/api/satgas/reports/notes` | JWT `satgas` atau `super_admin` |
| GET | `/api/superadmin/audit/verify` | JWT `super_admin`; periksa integritas rantai hash tamper-proof |
| GET/POST | `/api/internal/cron/purge-vault?days=14` | Bearer `CRON_SECRET`, header `X-Cron-Secret`, atau JWT `super_admin` |
| GET | `/api/superadmin/users` | JWT `super_admin` |
| POST | `/api/superadmin/users` | JWT `super_admin` |
| POST | `/api/superadmin/users/toggle` | JWT `super_admin` |
| GET | `/api/superadmin/stats` | JWT `super_admin` |
| GET | `/api/superadmin/universities` | JWT `super_admin` |
| GET | `/api/superadmin/universities/{id}` | JWT `super_admin`; detail profil, admin, dan lokasi universitas |
| POST | `/api/superadmin/universities` | JWT `super_admin`; wajib `admin_user_id` |
| PUT | `/api/superadmin/universities/{id}/admin` | JWT `super_admin`; menetapkan/mengganti admin |
| GET | `/api/superadmin/university-applications` | JWT `super_admin` |
| GET | `/api/superadmin/university-applications/{id}` | JWT `super_admin`; detail pengajuan tanpa berkas dokumen |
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
| GET/POST | `/api/superadmin/directory-categories` | JWT `super_admin`; master kategori direktori |
| GET/PUT/DELETE | `/api/superadmin/directory-categories/{id}` | JWT `super_admin`; kelola kategori direktori |
| GET/POST | `/api/superadmin/incident-categories` | JWT `super_admin`; master kategori pelaporan |
| GET/PUT/DELETE | `/api/superadmin/incident-categories/{id}` | JWT `super_admin`; kelola kategori pelaporan |

| GET/POST | `/api/superadmin/article-categories` | JWT `super_admin`; daftar/buat kategori artikel |
| GET/PUT/DELETE | `/api/superadmin/article-categories/{name}` | JWT `super_admin`; detail/ubah/hapus kategori artikel |
| GET | `/api/superadmin/articles/{id}` | JWT `super_admin`; detail artikel berdasarkan ID |
| POST | `/api/superadmin/articles` | JWT `super_admin`; kategori harus sudah tersedia |
| PUT | `/api/superadmin/articles/{id}` | JWT `super_admin` |
| DELETE | `/api/superadmin/articles/{id}` | JWT `super_admin` |
| GET | `/api/admin/university` | JWT `admin`; profil universitas sendiri |
| GET | `/api/admin/users` | JWT `admin`; pengguna yang terafiliasi pada universitas sendiri |
| GET | `/api/admin/stats` | JWT `admin`; statistik universitas sendiri |
| GET | `/api/admin/universities/{id}` | JWT `admin`; profil universitas sendiri berdasarkan ID |
| GET | `/api/admin/satgas` | JWT `admin`; Satgas universitas sendiri dengan `location_name` lokasi penugasan |
| POST | `/api/admin/satgas` | JWT `admin`; tambah Satgas di universitas sendiri |
| PUT | `/api/admin/satgas/{id}` | JWT `admin`; ubah Satgas universitas sendiri |
| POST | `/api/admin/satgas/{id}/toggle` | JWT `admin`; aktif/nonaktif Satgas |
| GET | `/api/admin/directory/{id}` | JWT `admin`; detail direktori universitas sendiri |
| POST | `/api/admin/directory` | JWT `admin`; tambah direktori universitas sendiri |
| PUT | `/api/admin/directory/{id}` | JWT `admin`; ubah direktori universitas sendiri |
| DELETE | `/api/admin/directory/{id}` | JWT `admin`; hapus direktori universitas sendiri |
| GET/POST | `/api/admin/directory-categories` | JWT `admin`; kategori direktori global & kampus sendiri |
| GET/PUT/DELETE | `/api/admin/directory-categories/{id}` | JWT `admin`; kelola kategori direktori kampus sendiri |
| GET | `/api/admin/locations` | JWT `admin`; lokasi kejadian universitas sendiri |
| POST | `/api/admin/locations` | JWT `admin`; tambah lokasi kejadian universitas sendiri |
| PUT | `/api/admin/locations/{id}` | JWT `admin`; ubah lokasi kejadian universitas sendiri |
| DELETE | `/api/admin/locations/{id}` | JWT `admin`; hapus lokasi kejadian universitas sendiri |
| GET | `/uploads/{file}` | Berkas penyimpanan lokal |

## Prinsip Implementasi

- Pelaporan anonim tidak memerlukan akun atau login.
- Agar laporan muncul di `/api/reports/my-reports`, laporan harus dibuat saat login dengan JWT yang valid dari akun yang sama. Laporan yang dibuat sebagai tamu tidak terhubung otomatis ke akun; simpan Kode Kasus dan PIN untuk mengaksesnya.
- Jangan menyimpan atau mencatat IP, User-Agent, email, atau identitas pelacak pada mode anonim.
- PIN tidak disimpan dalam bentuk plaintext; gunakan hash PIN yang aman.
- Bukti digital dihitung dengan SHA-256 dan diberi timestamp UTC ISO 8601.
- Chat dikaitkan dengan kasus dan dipisahkan dari analitik pihak ketiga.
- Aksi Satgas, Admin Universitas, dan Super Admin dicatat melalui rantai hash audit.
- Setiap laporan terhubung ke universitas. Satgas wajib berafiliasi dengan universitas dan hanya menangani laporan dari universitas tersebut.
- Master wilayah berisi 38 provinsi dan 514 kabupaten/kota; universitas menyimpan `province_id` dan `city_id` yang saling sesuai.
- Akun pelapor/saksi dapat memilih universitas. Pengajuan universitas publik sekaligus mendaftarkan akun admin kampus dan mengunggah dokumen bertanda tangan; akun tidak dapat digunakan sebelum disetujui Super Admin.
- Persetujuan mengaktifkan pemohon sebagai admin universitas dan mengirim email status; akun tersebut dapat mengelola Satgas, direktori, dan lokasi kejadian di kampusnya.
- Setiap entri direktori bantuan dan master lokasi kejadian memiliki `university_id`; endpoint publik mewajibkan parameter `university_id` sehingga data antaruniversitas tidak tercampur.
- Admin universitas mengelola master lokasi kejadian kampusnya (`/api/admin/locations`). Pelapor memilih lokasi kejadian terdaftar saat membuat laporan, dan peta panas pada jalur `/api/user/heatmap`, `/api/satgas/heatmap`, `/api/admin/heatmap`, atau `/api/superadmin/heatmap` mengagregasikan frekuensi laporan per titik dengan ambang privasi k-anonymity. Akses memerlukan login; pelapor/saksi, Satgas, dan admin memakai afiliasi universitas akun, sedangkan Super Admin wajib memilih universitas. Jalur lama `/api/public/heatmap` mengembalikan 404.
- Super Admin melihat semua universitas dan dapat mengelola hingga maksimal 2 admin aktif per universitas (dengan minimal 1 admin aktif selalu tersedia). Universitas lama yang belum memiliki admin harus ditetapkan melalui endpoint Super Admin.
- Notifikasi email menggunakan SMTP; atur `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM_EMAIL`, dan `SMTP_FROM_NAME` pada environment deployment.
- Tautan verifikasi email akun baru menggunakan `PUBLIC_API_BASE_URL` sebagai alamat backend publik. Tautan berlaku 30 menit; jika pengiriman gagal, akun tetap tersimpan dan tautan dapat diminta ulang. Pelaporan tanpa akun tetap tersedia.
- Respons dan validasi memakai bahasa empatik, non-victim-blaming, dan tidak memaksa.

## Namespace Endpoint Role

Endpoint Super Admin menggunakan prefix `/api/superadmin/*`. Prefix `/api/admin/*` digunakan untuk admin universitas dan aksesnya dibatasi berdasarkan `university_id` pada akun admin.

## Keamanan dan RBAC

Gunakan header berikut untuk endpoint terlindungi:

```http
Authorization: Bearer <jwt>
```

- `satgas` dan `super_admin`: dapat mengakses endpoint `/api/satgas/*`.
- `super_admin`: dapat mengakses endpoint `/api/superadmin/*`.
- `admin` universitas: hanya dapat mengelola Satgas, direktori bantuan, dan master lokasi kejadian universitas sendiri melalui `/api/admin/*`; tidak dapat mengakses `/api/superadmin/*`.
- JWT dipublikasikan saat register/login dengan masa berlaku 48 jam.
- CORS mengizinkan `GET, POST, PUT, DELETE, OPTIONS`.

Endpoint admin kampus mengambil cakupan universitas dari JWT yang tervalidasi. Menonaktifkan Satgas mempertahankan akun dan riwayat penanganan untuk kebutuhan audit.
