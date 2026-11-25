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
- Peta panas hanya boleh menampilkan agregasi yang memenuhi k-anonymity.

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
| GET | `/api/directory` | Publik |
| GET | `/api/universities` | Publik; universitas aktif |
| GET | `/api/universities/applications/template` | Publik; template DOCX |
| POST | `/api/universities/applications` | Publik; data kampus, akun admin, dokumen bertanda tangan |
| POST | `/api/auth/register` | Publik |
| POST | `/api/auth/login` | Publik |
| PUT | `/api/auth/university` | JWT pelapor/saksi |
| POST | `/api/reports/create` | Publik atau JWT |
| POST | `/api/reports/track` | Kode kasus + PIN |
| GET | `/api/reports/my-reports` | JWT pengguna |
| DELETE | `/api/reports/delete` | Kode kasus + PIN |
| POST | `/api/vault/upload` | Publik |
| GET | `/api/chat/messages` | JWT pemilik laporan atau kode kasus + PIN; JWT Satgas |
| POST | `/api/chat/send` | JWT pemilik laporan atau kode kasus + PIN; JWT Satgas |
| GET | `/api/articles` | Publik |
| GET | `/api/articles/{id}` | Publik |
| GET | `/api/public/education` | Publik |
| GET | `/api/public/heatmap` | Publik |
| GET | `/api/satgas/reports` | JWT `satgas` atau `super_admin` |
| GET | `/api/satgas/reports/{case_code}` | JWT `satgas` atau `super_admin` |
| POST | `/api/satgas/reports/update-status` | JWT `satgas` atau `super_admin` |
| POST | `/api/satgas/reports/notes` | JWT `satgas` atau `super_admin` |
| GET | `/api/admin/users` | JWT `super_admin` |
| POST | `/api/admin/users` | JWT `super_admin` |
| POST | `/api/admin/users/toggle` | JWT `super_admin` |
| GET | `/api/admin/stats` | JWT `super_admin` |
| GET | `/api/admin/universities` | JWT `super_admin` |
| POST | `/api/admin/universities` | JWT `super_admin` |
| GET | `/api/admin/university-applications` | JWT `super_admin` |
| POST | `/api/admin/university-applications/{id}/review` | JWT `super_admin` |
| GET | `/api/admin/university-applications/{id}/document` | JWT `super_admin`; dokumen privat |
| POST | `/api/admin/university-applications/{id}/notify` | JWT `super_admin`; kirim ulang email status |
| PUT | `/api/admin/users/{id}/university` | JWT `super_admin`; khusus akun Satgas |
| PUT | `/api/admin/reports/{case_code}/university` | JWT `super_admin`; hanya laporan lama tanpa universitas |
| POST | `/api/admin/directory` | JWT `super_admin` |
| PUT | `/api/admin/directory/{id}` | JWT `super_admin` |
| DELETE | `/api/admin/directory/{id}` | JWT `super_admin` |
| POST | `/api/admin/articles` | JWT `super_admin` |
| PUT | `/api/admin/articles/{id}` | JWT `super_admin` |
| DELETE | `/api/admin/articles/{id}` | JWT `super_admin` |
| GET | `/uploads/{file}` | Berkas fallback lokal |

Fitur-fitur baru atau perubahan route harus diperbarui pada `PROJECT_SPEC.md`, `README.md`, dan `API_INTEGRATION.md`.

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
- Lindungi seluruh `/api/admin/*` dengan role `super_admin`.
- Satgas harus memiliki afiliasi `university_id` dan hanya boleh mengakses laporan universitas tersebut; Super Admin dapat mengakses lintas universitas.
- Tamu harus menentukan universitas saat membuat laporan. Akun pelapor/saksi dapat memilih universitas; afiliasi akun otomatis dipakai untuk laporan.
- Pengajuan universitas publik sekaligus mendaftarkan akun admin kampus dan dokumen bertanda tangan; akun tetap nonaktif sampai disetujui Super Admin.
- Persetujuan mengaktifkan akun pemohon sebagai Satgas universitas tersebut dan mengirim email status SMTP; penolakan juga mengirim email dan akun tetap nonaktif. Email gagal dapat dikirim ulang oleh Super Admin.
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
