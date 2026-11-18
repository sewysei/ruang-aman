# SPESIFIKASI PROYEK & STATUS IMPLEMENTASI: RUANG AMAN (SAFE SPACE)
> Platform Pelaporan, Pendampingan, dan Dokumentasi Aman untuk Penanganan Kasus Kekerasan Seksual di Lingkungan Kampus / Institusi Pendidikan.

---

## 1. Ringkasan & Filosofi Proyek
**Ruang Aman** adalah platform berbasis web (mendukung Progressive Web App / PWA) yang dirancang khusus untuk memfasilitasi pelaporan, pendampingan, dan perlindungan korban serta saksi kekerasan seksual.

Prinsip fundamental sistem:
1. **Trauma-Informed Design**: Antarmuka bebas penghakiman, empatik, tidak memicu trauma ulang (*non-retraumatizing*), memberikan kendali penuh kepada korban (*agency*).
2. **Privacy & Security First**: Privasi tingkat tinggi dengan opsi anonimitas mutlak, enkripsi berkas di sisi klien (*client-side encryption*), nihil pencatatan IP (*zero IP logging*), dan isolasi analitik pihak ketiga.
3. **Emergency Readiness**: Fitur keselamatan instan (*Quick Exit*, mode penyamaran *Camouflage*, tombol SOS darurat).
4. **Verifikasi & Integritas Bukti**: Integritas berkas digital menggunakan algoritma hash kriptografi (SHA-256) dan cap waktu (*timestamp*) tanpa melanggar batasan etika hukum.

---

## 2. Matriks Status Implementasi Fitur (Hasil Audit Terkini)

Berikut adalah status audit menyeluruh atas seluruh fitur platform per **18 November 2026**:

| Kategori | Fitur Spesifik | Status Backend API | Status Frontend UI | Keterangan & Gap Analysis |
| :--- | :--- | :---: | :---: | :--- |
| **RBAC** | Akses Pelapor / Korban | ✅ Selesai | ❌ Belum | Endpoint create, track, register, login, my-reports siap. UI pelapor belum dibuat. |
| **RBAC** | Pelaporan Saksi / Pendamping | ✅ Selesai | ❌ Belum | Backend mendukung `reporter_type: witness` & `witness_relation`. UI form saksi belum ada. |
| **RBAC** | Panel Admin Satgas | 🟡 Sebagian | ❌ Belum | Model, role, & auth siap. Endpoint dashboard satgas (list, filter, verify, notes) belum di-expose. |
| **RBAC** | Panel Super Admin | 🟡 Sebagian | ❌ Belum | Role `super_admin` ada di DB. Endpoint manajemen anggota & statistik agregat belum dibuat. |
| **Fitur Inti** | Mode Lapor Anonim vs Teridentifikasi | ✅ Selesai | ❌ Belum | Backend mendukung `privacy_mode` (anonim, anonim_terlindung, teridentifikasi). |
| **Fitur Inti** | Generator Kode Kasus & PIN | ✅ Selesai | ❌ Belum | Format `RA-XXXX-XXXX` + PIN 6 digit (Argon2id / bcrypt) selesai. |
| **Fitur Inti** | Formulir Laporan Terpandu | ✅ Selesai | ❌ Belum | Endpoint `/api/reports/create` (multipart) selesai. UI multi-step wizard belum dibuat. |
| **Fitur Inti** | Pelacakan Status Real-Time | ✅ Selesai | ❌ Belum | Endpoint `/api/reports/track` via Kode Kasus + PIN selesai. UI tracking belum dibuat. |
| **Fitur Inti** | Chat Aman Dua Arah Kasus | 🟡 Sebagian | ❌ Belum | Tabel DB & query `chat_messages` siap, tapi endpoint HTTP/WebSocket `/api/chat` belum di-expose. |
| **Fitur Inti** | Direktori Bantuan Terfilter | ✅ Selesai | ❌ Belum | Endpoint `/api/directory` selesai (perlu penambahan query filter kota/kategori). UI belum ada. |
| **Fitur Inti** | Dashboard Admin Satgas | ❌ Belum | ❌ Belum | Handler API pemilahan laporan, filter prioritas, dan riwayat tindakan belum di-expose. |
| **Fitur Inti** | Alur Verifikasi Laporan Satgas | 🟡 Sebagian | ❌ Belum | Kolom `verification_status` ada di DB, handler API verifikasi belum dihubungkan. |
| **Fitur Inti** | Halaman Edukasi | ❌ Belum | ❌ Belum | Konten ragam kekerasan, hak korban, dan alur penanganan belum ada endpoint/halaman. |
| **Fitur Inti** | Autentikasi Fleksibel & Riwayat Laporan | ✅ Selesai | ❌ Belum | Endpoint `/api/auth/register`, `/api/auth/login`, dan `/api/reports/my-reports` selesai. |
| **Inovasi** | Quick Exit (Keluar Cepat) | ❌ Belum | ❌ Belum | Fitur frontend murni (redirect instan + purge session/history). |
| **Inovasi** | Mode Tampilan Menyamar (Camouflage) | ❌ Belum | ❌ Belum | Fitur frontend murni (ganti title/favicon jadi Kalkulator/Catatan Kuliah + PIN). |
| **Inovasi** | Notifikasi Netral | 🟡 Sebagian | ❌ Belum | Flag `disguised_notification` & `disguised_title` ada di DB, web-push belum diintegrasikan. |
| **Inovasi** | Brankas Bukti Digital | 🟡 Sebagian | ❌ Belum | Skema `vault_owner_key` ada di DB, endpoint mandiri pra-lapor belum di-expose. |
| **Inovasi** | Hash SHA-256 & Cap Waktu | ✅ Selesai | ❌ Belum | `security.ComputeSHA256` + ISO 8601 UTC timestamp aktif di backend. |
| **Inovasi** | Enkripsi Sisi Klien (Web Crypto API) | 🟡 Sebagian | ❌ Belum | Kolom `is_client_encrypted` & `iv` siap di DB. Pustaka Web Crypto API di browser belum dibuat. |
| **Inovasi** | Informasi Batasan Hukum Bukti | ❌ Belum | ❌ Belum | Komponen banner transparansi hukum pada UI form belum dibuat. |
| **Inovasi** | Asisten Penyusun Kronologi & Generator | ❌ Belum | ❌ Belum | Modul tanya-jawab interaktif dan generator dokumen kronologi rapi belum dibuat. |
| **Inovasi** | Opsi Lewati Pertanyaan | ❌ Belum | ❌ Belum | Opsi interaksi UI form ramah trauma belum dibuat. |
| **Inovasi** | Penilai Risiko & Triase Otomatis | ✅ Selesai | ❌ Belum | Algoritma `security.CalculateTriageScore` otomatis menghitung skor urgensi saat lapor. |
| **Inovasi** | Pengurutan & Peringatan Kasus Mendesak | 🟡 Sebagian | ❌ Belum | Data prioritas tersimpan di DB, sistem alert/notifikasi instan ke Satgas belum dibuat. |
| **Inovasi** | Peta Panas Anonim (Heatmap) | ❌ Belum | ❌ Belum | Query agregasi spasial dan visualisasi peta belum dibuat. |
| **Inovasi** | Ambang Minimum Privasi (k-anonymity >= 5) | ❌ Belum | ❌ Belum | Algoritma ambang batas privasi statistik belum diimplementasikan. |
| **Inovasi** | Tombol Darurat SOS | ❌ Belum | ❌ Belum | Pemicu panggilan cepat/lokasi darurat di frontend belum dibuat. |
| **Aksesibilitas**| Multibahasa (ID, Jawa, Sunda) | ❌ Belum | ❌ Belum | Sistem i18n antarmuka belum dibuat. |
| **Aksesibilitas**| Mode Ramah Disabilitas (WCAG 2.1 AA) | ❌ Belum | ❌ Belum | Kontras tinggi, aria-labels, screen reader support belum dibuat. |
| **Aksesibilitas**| Konselor Virtual Awal (PFA Decision Tree)| ❌ Belum | ❌ Belum | Decision tree FAQ pertolongan pertama belum dibuat. |
| **Aksesibilitas**| Modul Pendamping Sebaya | ❌ Belum | ❌ Belum | Materi edukasi panduan respon suportif teman korban belum dibuat. |
| **Aksesibilitas**| Mode Offline (PWA) | ❌ Belum | ❌ Belum | Service worker & manifest PWA belum dikonfigurasi. |
| **Keamanan** | Minimasi Data (Zero IP Logging) | ✅ Selesai | N/A | `ZeroIPAndPrivacyMiddleware` aktif di backend. |
| **Keamanan** | Kriptografi (TLS, Cloudinary, Argon2, JWT)| ✅ Selesai | N/A | TLS, Cloudinary Storage, Argon2id, bcrypt, JWT aktif. |
| **Keamanan** | Log Audit Akses Admin (Tamper-proof) | ✅ Selesai | ❌ Belum | Hash chain audit trail (`AppendAuditLog`) aktif di DB backend. UI audit log belum ada. |
| **Keamanan** | Hak Hapus & Retensi Data | 🟡 Sebagian | ❌ Belum | Skema `ON DELETE CASCADE` ada di DB, endpoint publik penarikan laporan belum di-expose. |
| **Keamanan** | Gerbang Persetujuan Eksplisit | ✅ Selesai | ❌ Belum | Field `external_consent` & `consent_scope` tersimpan di backend. UI persetujuan belum ada. |
| **Keamanan** | Isolasi Analitik Chat | ✅ Selesai | N/A | Arsitektur backend bersih dari script analitik pihak ketiga. |

---

## 3. Rincian Arsitektur & Spesifikasi Fitur

### 3.1. Manajemen Pengguna dan Peran (RBAC)
1. **Pelapor / Korban**:
   - Akses melapor tanpa akun (*Guest*) atau dengan akun terdaftar (*Registered*).
   - Melacak laporan via **Kode Kasus + PIN** atau via halaman **Riwayat Laporan Saya**.
   - Hak persetujuan pelepasan data dan hak hapus.
2. **Saksi / Pendamping**:
   - Mengirim laporan atas nama orang lain dengan mencantumkan informasi relasi saksi.
3. **Admin Satgas**:
   - Dashboard pengelolaan laporan masuk, pembaruan status penanganan (`Diterima`, `Ditinjau`, `Dalam Pendampingan`, `Selesai`), catatan internal terisolasi, dan obrolan kasus 2 arah.
4. **Super Admin**:
   - Pengelolaan anggota Satgas, kebijakan retensi institusi, dan monitoring statistik agregat.

### 3.2. Fitur Inti (MVP)
- **Mode Anonim & Teridentifikasi**: Pilihan tegas di awal tanpa paksaan identitas.
- **Generator Kode Kasus & PIN**: Format `RA-XXXX-XXXX` + PIN rahasia (di-hash Argon2id/bcrypt).
- **Formulir Laporan Terpandu**: Multi-step ramah trauma (waktu, lokasi, kategori, narasi, bukti).
- **Pelacakan Status Real-Time**: Transparansi tahapan penanganan kasus.
- **Chat Aman Terikat Kasus**: Obrolan rahasia 2 arah pelapor dan Satgas berbasis Kode Kasus.
- **Direktori Bantuan Terfilter**: Kontak konselor kampus, Satgas PPKS, LBH, psikolog, hotline resmi.
- **Dashboard & Verifikasi Satgas**: Pemilahan urgensi, validasi keabsahan, dan catatan investigasi internal.
- **Halaman Edukasi**: Informasi ragam kekerasan, hak korban, dan SOP penanganan kampus.
- **Autentikasi Akun Fleksibel & Riwayat Laporan**: Register dan login opsional + dasbor riwayat terpadu.

### 3.3. Inovasi Pembeda Unggulan
- **Quick Exit**: Tombol darurat di semua halaman yang me-redirect ke Google/Wikipedia dan membersihkan sesi.
- **Mode Tampilan Menyamar (Camouflage)**: Mengubah tab & antarmuka menjadi catatan kuliah atau kalkulator dengan PIN.
- **Notifikasi Netral**: Pesan notifikasi tersamar (misal: "Pengingat Jadwal Kuliah").
- **Brankas Bukti Digital**: Unggah dan amankan bukti sebelum korban siap melapor formal.
- **Hash SHA-256 & Cap Waktu**: Bukti keutuhan berkas digital + banner informasi batasan hukum bukti.
- **Enkripsi Sisi Klien (Web Crypto API)**: Enkripsi file di browser sebelum diunggah ke server.
- **Asisten Penyusun Kronologi & Generator Dokumen**: Tanya jawab bertahap empatik dengan opsi lewati -> generator PDF/teks kronologi rapi.
- **Penilai Risiko & Triase Otomatis**: Algoritma skor ancaman, relasi kuasa, dan pengurutan kasus mendesak.
- **Peta Panas Anonim (Heatmap) & Ambang k-anonymity (>= 5)**: Visualisasi area rawan tanpa identitas korban.
- **Tombol Darurat SOS**: Pemicu cepat kirim lokasi & pesan ke kontak tepercaya.

### 3.4. Aksesibilitas & Pendukung
- **Dukungan Multibahasa**: Bahasa Indonesia, Bahasa Jawa, Bahasa Sunda.
- **Mode Ramah Disabilitas (WCAG 2.1 AA)**: Screen reader, kontras tinggi, font scaler.
- **Konselor Virtual Awal**: Decision tree FAQ Psychological First Aid (PFA).
- **Modul Pendamping Sebaya**: Edukasi respon suportif untuk teman korban.
- **PWA Offline Mode**: Caching formulir dan brankas bukti saat jaringan buruk.

### 3.5. Keamanan, Privasi, & Infrastruktur
- **Minimasi Data (Zero IP Logging)** pada jalur anonim.
- **Kriptografi & Auth**: TLS, Object Storage Cloudinary, JWT short-lived, Argon2id/bcrypt.
- **Log Audit Tamper-proof** untuk setiap akses admin.
- **Hak Hapus & Kebijakan Retensi Otomatis**.
- **Gerbang Persetujuan Eksplisit** sebelum data dibagikan ke pihak luar.
- **Isolasi Analitik Chat** dari pihak ketiga.

---

## 4. Rencana Kerja Selanjutnya (Next Execution Steps)
1. **Penyelesaian Sisa Endpoint Backend**:
   - Endpoint Satgas Dashboard (`GET /api/satgas/reports`, filter status & prioritas).
   - Endpoint Verifikasi Kasus & Catatan Internal (`POST /api/satgas/reports/verify`, `/notes`).
   - Endpoint Chat 2 Arah Kasus (`GET /api/chat`, `POST /api/chat`).
   - Endpoint Brankas Bukti Mandiri (`POST /api/vault/upload`).
   - Endpoint Peta Panas Agregat dengan filter *k-anonymity* min. 5 laporan (`GET /api/public/heatmap`).
   - Endpoint Hak Hapus Laporan oleh Pelapor (`DELETE /api/reports/delete`).
2. **Pembangunan Antarmuka Frontend (Next.js / Tailwind / PWA)**:
   - Inisialisasi proyek antarmuka web modern responsif.
   - Pemasangan tombol *Quick Exit* global & *Camouflage Mode*.
   - Formulir pelaporan bertingkat ramah trauma dengan enkripsi Web Crypto API.
   - Dasbor pelacakan status & ruang chat rahasia.
   - Dasbor Satgas PPKS untuk manajemen kasus.
   - PWA Service Worker (offline mode) dan modul multibahasa.
