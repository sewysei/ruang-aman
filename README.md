# Ruang Aman - Backend API

Backend REST API Go untuk pelaporan, pendampingan, dokumentasi aman, dan penanganan kasus kekerasan seksual di lingkungan kampus/institusi pendidikan.

Repositori ini hanya mencakup backend. Frontend Web/PWA diperlakukan sebagai aplikasi klien terpisah.

## Dokumentasi

- [PROJECT_SPEC.md](PROJECT_SPEC.md) - status implementasi dan matriks spesifikasi
- [GEMINI.md](GEMINI.md) - aturan pengembangan dan trauma-informed design
- [AGENTS.md](AGENTS.md) - instruksi otomatis untuk AI agent
- [API_INTEGRATION.md](API_INTEGRATION.md) - kontrak API untuk integrasi frontend
- [postman_collection.json](postman_collection.json) - koleksi Postman

## Cara Menjalankan

### Lokal

```bash
# Pastikan konfigurasi environment sudah tersedia
go run main.go
```

Server mencoba port dari konfigurasi, lalu port cadangan `5000`, `8888`, `9000`, `4000`, atau `3000`.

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
| GET | `/api/directory?category=&city=` | Publik |
| GET | `/api/provinces` | Publik; 38 provinsi |
| GET | `/api/cities?province_id=` | Publik; 514 kabupaten/kota, filter provinsi opsional |
| GET | `/api/universities` | Publik; universitas aktif |
| GET | `/api/universities/applications/template` | Publik; unduh template DOCX |
| POST | `/api/universities/applications` | Publik; data kampus + akun admin + dokumen bertanda tangan |
| POST | `/api/auth/register` | Publik |
| POST | `/api/auth/login` | Publik |
| PUT | `/api/auth/university` | JWT pelapor/saksi |
| POST | `/api/reports/create` | Publik atau JWT |
| POST | `/api/reports/track` | Kode kasus + PIN |
| GET | `/api/reports/my-reports` | JWT pelapor |
| DELETE | `/api/reports/delete` | Kode kasus + PIN |
| POST | `/api/vault/upload` | Publik |
| GET | `/api/chat/messages?case_code=&pin=` | JWT pemilik laporan atau kode kasus+PIN; JWT Satgas |
| POST | `/api/chat/send` | JWT pemilik laporan atau kode kasus+PIN; JWT Satgas |
| GET | `/api/articles?category=` | Publik |
| GET | `/api/articles/{id}` | Publik |
| GET | `/api/public/education?category=` | Publik |
| GET | `/api/public/heatmap?k=5` | Publik |
| GET | `/api/satgas/reports?status=&priority=&category=` | JWT `satgas` atau `super_admin` |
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
| GET | `/uploads/{file}` | Berkas penyimpanan lokal |

## Prinsip Implementasi

- Pelaporan anonim tidak memerlukan akun atau login.
- Agar laporan muncul di `/api/reports/my-reports`, laporan harus dibuat saat login dengan JWT yang valid dari akun yang sama. Laporan yang dibuat sebagai tamu tidak terhubung otomatis ke akun; simpan Kode Kasus dan PIN untuk mengaksesnya.
- Jangan menyimpan atau mencatat IP, User-Agent, email, atau identitas pelacak pada mode anonim.
- PIN tidak disimpan dalam bentuk plaintext; gunakan hash PIN yang aman.
- Bukti digital dihitung dengan SHA-256 dan diberi timestamp UTC ISO 8601.
- Chat dikaitkan dengan kasus dan dipisahkan dari analitik pihak ketiga.
- Aksi Satgas/Super Admin dicatat melalui rantai hash audit.
- Setiap laporan terhubung ke universitas. Satgas wajib berafiliasi dengan universitas dan hanya menangani laporan dari universitas tersebut.
- Master wilayah berisi 38 provinsi dan 514 kabupaten/kota; universitas menyimpan `province_id` dan `city_id` yang saling sesuai.
- Akun pelapor/saksi dapat memilih universitas. Pengajuan universitas publik sekaligus mendaftarkan akun admin kampus dan mengunggah dokumen bertanda tangan; akun tidak dapat digunakan sebelum disetujui Super Admin.
- Persetujuan mengaktifkan akun pemohon sebagai Satgas universitas tersebut dan mengirim email status.
- Notifikasi email menggunakan SMTP; atur `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM_EMAIL`, dan `SMTP_FROM_NAME` pada environment deployment.
- Respons dan validasi memakai bahasa empatik, non-victim-blaming, dan tidak memaksa.

## Keamanan dan RBAC

Gunakan header berikut untuk endpoint terlindungi:

```http
Authorization: Bearer <jwt>
```

- `satgas` dan `super_admin`: dapat mengakses endpoint `/api/satgas/*`.
- `super_admin`: dapat mengakses endpoint `/api/admin/*`.
- JWT dipublikasikan saat register/login dengan masa berlaku 48 jam.
- CORS mengizinkan `GET, POST, PUT, DELETE, OPTIONS`.
