# Ruang Aman (Safe Space)

Platform Pelaporan, Pendampingan, dan Dokumentasi Aman untuk Penanganan Kasus Kekerasan Seksual di Lingkungan Kampus / Institusi Pendidikan.

---

## 📌 Dokumentasi & Aturan Proyek
- 📖 **Spesifikasi Lengkap & Matriks Status Implementasi**: [PROJECT_SPEC.md](file:///e:/Sekul/Kuliah/RuangAman/PROJECT_SPEC.md)
- 🤖 **Instruksi Khusus AI Assistant & Coding Guidelines**: [GEMINI.md](file:///e:/Sekul/Kuliah/RuangAman/GEMINI.md) / [AGENTS.md](file:///e:/Sekul/Kuliah/RuangAman/AGENTS.md)
- 📬 **Koleksi Postman API**: [postman_collection.json](file:///e:/Sekul/Kuliah/RuangAman/postman_collection.json)

---

## 📊 Matriks Status Implementasi Fitur

### 1. Manajemen Pengguna dan Peran (RBAC)
- [x] **Akses Pelapor / Korban (Backend API)** *(Create report, tracking, auth, my-reports)*
- [ ] **Akses Pelapor / Korban (Frontend UI)**
- [x] **Pelaporan Saksi / Pendamping (Backend API)** *(Dukungan data pihak ketiga & relasi)*
- [ ] **Pelaporan Saksi / Pendamping (Frontend UI)**
- [x] **Model & Autentikasi Admin Satgas (Backend API)**
- [ ] **Dashboard Penanganan & Verifikasi Satgas (Backend API & Frontend UI)**
- [ ] **Panel Super Admin (Manajemen Anggota & Statistik Agregat)**

### 2. Fitur Inti (MVP Wajib)
- [x] **Mode Lapor Anonim dan Teridentifikasi (Backend API)**
- [x] **Generator Kode Kasus (`RA-XXXX-XXXX`) & PIN Rahasia (Argon2id/bcrypt)**
- [x] **Formulir Laporan Terpandu (Backend API Multipart)**
- [ ] **Formulir Laporan Terpandu (Frontend UI Wizard Ramah Trauma)**
- [x] **Pelacakan Status Real-Time (Backend API `/api/reports/track`)**
- [ ] **Pelacakan Status Real-Time (Frontend UI Tracking)**
- [ ] **Chat Aman Dua Arah Kasus (Endpoint `/api/chat` & UI Chat)**
- [x] **Direktori Bantuan Terfilter (Backend API `/api/directory`)**
- [ ] **Direktori Bantuan Terfilter (Frontend UI)**
- [ ] **Dashboard Admin Satgas (Tabel Laporan, Filter Urgensi, Catatan Internal)**
- [ ] **Alur Verifikasi Laporan Satgas (API & UI)**
- [ ] **Halaman Edukasi (Hak Korban, Ragam Kekerasan, SOP Institusi)**
- [x] **Autentikasi Akun Fleksibel (Register & Login Opsional di Backend API)**
- [x] **Dasbor Riwayat Laporan Saya (Backend API `/api/reports/my-reports`)**
- [ ] **Dasbor Riwayat Laporan Saya (Frontend UI)**

### 3. Inovasi Pembeda Utama
- [ ] **Tombol Keluar Cepat (Quick Exit) di Seluruh Halaman**
- [ ] **Mode Tampilan Menyamar (Camouflage Tab & Kalkulator/Catatan + PIN)**
- [ ] **Notifikasi Netral (Tersamar)**
- [ ] **Brankas Bukti Digital Mandiri (Pra-Lapor)**
- [x] **Hash Kriptografis SHA-256 & Cap Waktu ISO 8601 UTC (Backend)**
- [ ] **Enkripsi Sisi Klien (Web Crypto API di Browser)**
- [ ] **Informasi Batasan Hukum Bukti (Banner Disclaimer UI)**
- [ ] **Asisten Penyusun Kronologi & Generator Dokumen Rapi**
- [ ] **Opsi Lewati Pertanyaan ("Lewati, saya belum siap")**
- [x] **Penilai Risiko & Triase Otomatis (Algoritma Skor Urgensi di Backend)**
- [ ] **Pengurutan Kasus Mendesak & Alert Instan ke Satgas**
- [ ] **Peta Panas Anonim (Heatmap) Kampus**
- [ ] **Ambang Batas Minimum Privasi Statistik (*k-anonymity* >= 5 laporan)**
- [ ] **Tombol Darurat SOS (One-tap Location & Hotline)**

### 4. Fitur Pendukung & Aksesibilitas
- [ ] **Dukungan Multibahasa (Bahasa Indonesia, Jawa, Sunda)**
- [ ] **Mode Ramah Disabilitas (WCAG 2.1 AA, High Contrast, Screen Reader)**
- [ ] **Konselor Virtual Awal (Decision Tree Psychological First Aid)**
- [ ] **Modul Pendamping Sebaya (Panduan Etika Mendampingi Korban)**
- [ ] **Mode Offline Progressive Web App (PWA Service Worker)**

### 5. Keamanan, Privasi, & Infrastruktur
- [x] **Minimasi Data (Zero IP Logging & Header Dropping)**
- [x] **Kriptografi & Storage (TLS, Object Storage Cloudinary, Argon2id, bcrypt, JWT)**
- [x] **Log Audit Akses Admin (Tamper-proof Cryptographic Hash Chain di DB)**
- [ ] **Endpoint Hak Hapus Laporan oleh Korban**
- [x] **Gerbang Persetujuan Eksplisit Korban (Field Consent di Backend)**
- [x] **Isolasi Analitik Chat (Bebas Pelacak Pihak Ketiga)**
- [x] **Dual-Mode Deployment (Lokal Express-like di Port 5000 & Vercel Serverless Function)**
