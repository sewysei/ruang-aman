# ATURAN PROYEK & KONTEKS SISTEM: RUANG AMAN (GEMINI.md)

Dokumen ini adalah acuan instruksi otomatis untuk AI Assistant yang bekerja di repositori **Ruang Aman**. Dokumen ini dibaca secara otomatis untuk memandu setiap pembuatan fitur, desain arsitektur, dan penulisan kode.

Detail spesifikasi teknis dan fungsional lengkap tersimpan di: [PROJECT_SPEC.md](file:///e:/Sekul/Kuliah/RuangAman/PROJECT_SPEC.md)

---

## 1. Identitas & Misi Proyek
**Ruang Aman** adalah platform berbasis web (PWA) untuk pelaporan, pendampingan, dan perlindungan korban serta saksi kekerasan seksual di lingkungan kampus/institusi pendidikan. 

### Prinsip Inti yang Wajib Dipatuhi AI:
1. **Trauma-Informed & Bebas Penghakiman**:
   - Seluruh teks UI, pesan error, panduan formulir, dan respons bot harus bernada suportif, empatik, menghargai batas kenyamanan pengguna, dan tidak menyalahkan korban (*non-victim blaming*).
   - Pengguna harus selalu diberi kendali penuh (*agency*), seperti tombol "Lewati, saya belum siap" di setiap pertanyaan non-kritis.
2. **Privasi Mutlak & Zero-Knowledge Security**:
   - Mode lapor anonim sama sekali **tidak boleh** mencatat alamat IP, user-agent, email, atau sidik jari browser.
   - Bukti sensitif dienkripsi di sisi klien (*client-side encryption*) via Web Crypto API sebelum dikirim ke server.
   - Ruang chat aman diisolasi dari pustaka analitik pihak ketiga.
3. **Keselamatan Darurat (*Safety First*)**:
   - Fitur *Quick Exit* harus selalu fungsional, me-redirect ke situs netral dan membersihkan riwayat navigasi serta cache sesi.
   - Mode penyamaran (*Camouflage Mode*) menyamarkan judul tab, ikon, dan antarmuka menjadi aplikasi umum (misal: "Catatan Kuliah" atau "Kalkulator") dengan proteksi PIN.

---

## 2. Peta Fitur Utama Proyek

### A. Role-Based Access Control (RBAC)
- **Pelapor / Korban**: Akses lapor aman (bisa tanpa akun maupun via akun terdaftar), pelacakan progres dengan Kode Kasus + PIN (tamu) atau Riwayat Akun (pengguna login), chat 2 arah, brankas bukti.
- **Saksi / Pendamping**: Pelaporan atas nama pihak ketiga dengan informasi relasi (tersedia tanpa akun maupun login).
- **Admin Satgas**: Dashboard penanganan laporan, filter urgensi, verifikasi laporan, catatan investigasi internal, chat terikat kasus.
- **Super Admin**: Manajemen anggota Satgas, pengaturan retensi data, statistik institusi agregat.

### B. Fitur Inti (MVP Wajib)
- **Mode Anonim vs Teridentifikasi**: Pilihan tegas di awal tanpa paksaan data pribadi.
- **Sistem Akun & Autentikasi Fleksibel (Opsional)**: Register dan login pengguna bersifat pilihan (tidak wajib). Pengguna tanpa akun tetap memiliki akses penuh melapor.
- **Riwayat Laporan Saya (Untuk Pengguna Login)**: Dasbor personal bagi pengguna yang masuk untuk melihat daftar seluruh laporan yang pernah dibuat, status real-time, dan akses instan ke chat kasus tanpa perlu input ulang Kode Kasus & PIN.
- **Generator Kode Kasus & PIN**: Contoh `RA-7K2M-9QX4` + PIN rahasia (di-hash dengan Argon2/bcrypt) untuk akses tanpa login dan verifikasi klaim riwayat.
- **Formulir Terpandu**: Multi-step wizard ramah trauma untuk pengumpulan detail kejadian.
- **Pelacakan Status Real-Time**: Status `Diterima` -> `Ditinjau` -> `Dalam Pendampingan` -> `Selesai`.
- **Chat Aman Terikat Kasus**: Obrolan dua arah antara Satgas dan pelapor berbasis Kode Kasus.
- **Direktori Bantuan Terfilter**: Kontak konselor kampus, Satgas PPKS, LBH, psikolog, hotline darurat.
- **Dashboard & Alur Verifikasi Satgas**: Pemilahan kasus, filter prioritas, log tindakan, dan peninjauan pencegahan hoax.
- **Halaman Edukasi**: Informasi ragam kekerasan, hak korban, alur penanganan dengan bahasa lugas.

### C. Inovasi Pembeda Unggulan
- **Quick Exit**: Tombol keluar cepat darurat di seluruh halaman.
- **Mode Penyamaran (Camouflage)**: Mengubah tab & UI menjadi kalkulator / catatan kuliah.
- **Notifikasi Netral**: Notifikasi dengan judul/pesan tersamar.
- **Brankas Bukti Digital**: Simpan bukti dulu sebelum siap lapor.
- **Hash SHA-256 & Cap Waktu**: Bukti integritas berkas digital + disclaimer batasan alat bukti hukum.
- **Enkripsi Sisi Klien (Web Crypto API)**: Server zero-knowledge terhadap berkas terenkripsi.
- **Asisten Penyusun Kronologi & Generator Dokumen**: Tanya jawab bertahap empatik -> ringkasan kronologis rapi untuk Satgas/kepolisian.
- **Penilai Risiko & Triase Otomatis**: Algoritma skor ancaman, relasi kuasa, dan kerentanan kasus mendesak.
- **Peta Panas Anonim (Heatmap)**: Titik rawan agregat dengan ambang minimum privasi (*k-anonymity* minimal 5 laporan).
- **Tombol Darurat SOS**: Pemicu cepat kirim lokasi & pesan ke kontak tepercaya / panggil hotline.

### D. Aksesibilitas & Fitur Pendukung
- **Multibahasa**: Bahasa Indonesia, Bahasa Jawa, Bahasa Sunda.
- **Ramah Disabilitas (WCAG 2.1 AA)**: Screen reader ready, kontras tinggi, penyesuaian font.
- **Konselor Virtual Awal**: Decision tree FAQ untuk *Psychological First Aid* (PFA).
- **Modul Pendamping Sebaya**: Edukasi respons suportif untuk teman korban.
- **PWA Offline Mode**: Akses draft form & brankas bukti saat jaringan buruk.

### E. Keamanan, Privasi, & Infrastruktur
- **No-IP Logging** pada jalur anonim.
- **Kriptografi & Auth**: TLS, JWT short-lived, hashing Argon2/bcrypt, secure Object Storage (S3-compatible).
- **Log Audit Admin**: Catatan mutlak siapa yang mengakses data laporan.
- **Hak Hapus & Retensi**: Hard-delete berkas atas permintaan korban + retensi kebijakan waktu.
- **Persetujuan Eksplisit**: Izin korban sebelum data dibagikan ke pihak luar.
- **Isolasi Analitik Chat**: Tidak ada data chat dikirim ke pihak ketiga.

---

## 3. Instruksi Khusus Pengembangan (Guidelines for Code Generation)
1. **Keamanan Data**:
   - Jangan pernah menyematkan logging IP di handler request anonim.
   - Jangan pernah menyimpan PIN dalam bentuk plaintext; selalu hash sebelum disimpan.
   - Selalu terapkan sanitasi input pada form dan upload file.
2. **Kualitas UI/UX**:
   - Selalu sertakan tombol *Quick Exit* di layout global.
   - Desain responsif (Mobile-first) karena sebagian besar korban mengakses lewat smartphone.
   - Gunakan palet warna yang menenangkan, ramah, dan tidak mencolok/menakutkan.
3. **Dokumentasi & Konsistensi**:
   - Saat membuat modul baru, pastikan modul tersebut terhubung dengan peran (RBAC) yang tepat.
   - Setiap fitur yang dibangun harus merujuk ke bab yang sesuai di [PROJECT_SPEC.md](file:///e:/Sekul/Kuliah/RuangAman/PROJECT_SPEC.md).
