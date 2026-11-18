# ATURAN PROYEK & KONTEKS SISTEM: RUANG AMAN (GEMINI.md)

Dokumen ini adalah acuan instruksi otomatis untuk AI Assistant yang bekerja di repositori **Ruang Aman**. Dokumen ini dibaca secara otomatis untuk memandu perancangan, penulisan kode, dan penyelesaian endpoint backend.

Detail spesifikasi teknis dan matriks audit lengkap tersimpan di: [PROJECT_SPEC.md](file:///e:/Sekul/Kuliah/RuangAman/PROJECT_SPEC.md)

---

## 1. Identitas, Misi, & Ruang Lingkup Proyek
**Ruang Aman** adalah sistem backend REST API untuk pelaporan, pendampingan, dan perlindungan korban serta saksi kekerasan seksual di lingkungan kampus/institusi pendidikan. 

> **Ruang Lingkup Repositori**: Repositori ini dikhususkan secara eksklusif untuk **Backend API (Go)**. Komponen antarmuka pengguna (Frontend UI / PWA) dikerjakan secara terpisah sebagai aplikasi klien.

### Prinsip Inti yang Wajib Dipatuhi AI:
1. **Trauma-Informed & Bebas Penghakiman**:
   - Seluruh pesan error, pesan status, validasi input, dan respons API harus bernada suportif, empatik, menghargai batas kenyamanan pengguna, dan tidak menyalahkan korban (*non-victim blaming*).
2. **Privasi Mutlak & Zero-Knowledge Security**:
   - Mode lapor anonim sama sekali **tidak boleh** mencatat alamat IP, user-agent, email, atau sidik jari browser.
   - Enkripsi client-side (Web Crypto API) didukung dengan menyimpan ciphertext, IV, dan hash SHA-256 tanpa membuka privasi di server.
   - Ruang chat aman diisolasi dari pustaka analitik pihak ketiga.
3. **Validasi & Integritas Bukti**:
   - Kode Kasus format `RA-XXXX-XXXX` + PIN rahasia (di-hash dengan Argon2id / bcrypt).
   - Seluruh berkas bukti diverifikasi dengan hash SHA-256 dan ISO 8601 UTC timestamp.
   - Seluruh aksi administratif Satgas/Admin dicatat dalam log audit tamper-proof dengan rantai hash kriptografis.
4. **Autentikasi Fleksibel (Zero Barrier)**:
   - Register/login adalah opsional dan tidak boleh menghalangi pelaporan anonim.

---

## 2. Status Audit Implementasi Backend API

### A. Fitur yang Sudah Selesai di Backend API:
- ✅ **Mode Lapor Anonim & Teridentifikasi**: Didukung penuh di backend (`/api/reports/create`).
- ✅ **Generator Kode Kasus & PIN**: Format unik `RA-XXXX-XXXX` + PIN rahasia di-hash dengan `Argon2id` / `bcrypt`.
- ✅ **Formulir Laporan Terpandu**: Endpoint backend menerima form multipart (kategori, lokasi, waktu, narasi, file bukti).
- ✅ **Pelacakan Status Real-Time**: Endpoint `/api/reports/track` via Kode Kasus + PIN dengan rate limiting anti brute-force.
- ✅ **Autentikasi Akun Fleksibel**: Register (`/api/auth/register`) dan Login (`/api/auth/login`) bersifat pilihan, tidak wajib untuk melapor.
- ✅ **Riwayat Laporan Saya**: Endpoint `/api/reports/my-reports` dengan enkripsi HMAC pengenal akun anonim.
- ✅ **Direktori Bantuan**: Endpoint `/api/directory` kontak Satgas & darurat.
- ✅ **Penilai Risiko & Triase Otomatis**: Algoritma `security.CalculateTriageScore` otomatis menghitung bobot urgensi.
- ✅ **Integritas Bukti**: Perhitungan SHA-256 + ISO 8601 UTC timestamp dan penyimpanan Cloudinary/lokal.
- ✅ **Keamanan Privasi**: `ZeroIPAndPrivacyMiddleware` (pemblokiran IP logging) dan Log Audit rantai hash tamper-proof.

### B. Endpoint Backend yang Perlu Dilengkapi Selanjutnya:
- ✅ **Dashboard & Alur Verifikasi Satgas**:
  - `GET /api/satgas/reports`: Ambil seluruh daftar laporan dengan filter prioritas dan status.
  - `GET /api/satgas/reports/{case_code}`: Detail lengkap satu kasus.
  - `POST /api/satgas/reports/update-status`: Pembaruan status penanganan kasus.
  - `POST /api/satgas/reports/notes`: Catatan internal verifikasi rahasia Satgas.
- ✅ **Panel Super Admin**:
  - `GET /api/admin/users`: Daftar akun anggota Satgas.
  - `POST /api/admin/users/toggle`: Toggle aktif/nonaktif akun Satgas.
  - `GET /api/admin/stats`: Statistik metrik kampus tanpa data pribadi.
- ✅ **Chat Dua Arah Terikat Kasus**:
  - `GET /api/chat/messages`: Baca pesan chat via Kode Kasus + PIN (pelapor) atau JWT (Satgas).
  - `POST /api/chat/send`: Kirim pesan dua arah terikat kasus.
- ✅ **Brankas Bukti Digital Mandiri (Pra-Lapor)**:
  - `POST /api/vault/upload`: Unggah dan amankan bukti sebelum membuat laporan formal (berbasis vault token).
- ✅ **Peta Panas Anonim (Heatmap)**:
  - `GET /api/public/heatmap`: Agregasi lokasi rawan dengan ambang minimum *k-anonymity* (>= 5 laporan).
- ✅ **Hak Hapus / Tarik Laporan**:
  - `DELETE /api/reports/delete`: Penghapusan mandiri laporan oleh pelapor (Kode Kasus + PIN).
- ✅ **Edukasi Hak & Alur Publik**:
  - `GET /api/public/education`: Endpoint konten edukasi hak korban dan SOP kampus.

---

## 3. Instruksi Khusus Pengembangan Kode Backend (Go)
1. **Keamanan Data**:
   - Jangan pernah menyematkan logging IP di handler request anonim.
   - Jangan pernah menyimpan PIN dalam bentuk plaintext; selalu hash sebelum disimpan.
   - Selalu terapkan sanitasi input pada form dan upload file.
2. **Kepatuhan RBAC**:
   - Lindungi endpoint `/api/satgas/*` dengan verifikasi JWT role `satgas` atau `super_admin`.
   - Lindungi endpoint `/api/admin/*` dengan verifikasi JWT role `super_admin`.
3. **Dokumentasi & Konsistensi**:
   - Selalu perbarui [PROJECT_SPEC.md](file:///e:/Sekul/Kuliah/RuangAman/PROJECT_SPEC.md) dan [README.md](file:///e:/Sekul/Kuliah/RuangAman/README.md) jika ada penambahan endpoint baru.
