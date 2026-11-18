# Ruang Aman (Safe Space)

Platform Pelaporan, Pendampingan, dan Dokumentasi Aman untuk Penanganan Kasus Kekerasan Seksual di Lingkungan Kampus / Institusi Pendidikan.

---

## 📌 Dokumentasi & Aturan Proyek
- 📖 **Spesifikasi Lengkap Fitur & Arsitektur**: [PROJECT_SPEC.md](file:///e:/Sekul/Kuliah/RuangAman/PROJECT_SPEC.md)
- 🤖 **Instruksi Khusus AI Assistant & Coding Guidelines**: [GEMINI.md](file:///e:/Sekul/Kuliah/RuangAman/GEMINI.md) / [AGENTS.md](file:///e:/Sekul/Kuliah/RuangAman/AGENTS.md)

---

## 🛡️ Ruang Lingkup Fitur Utama

1. **Role-Based Access Control (RBAC)**:
   - Akses Pelapor / Korban (Mode Tanpa Akun / Tamu maupun Akun Terdaftar)
   - Pelaporan Saksi / Pendamping (Tamu atau Akun Terdaftar)
   - Panel Admin Satgas PPKS
   - Panel Super Admin Tingkat Institusi

2. **Fitur Inti (MVP Wajib)**:
   - Mode Lapor Anonim & Teridentifikasi (Nihil pencatatan IP/metadata)
   - **Autentikasi Pengguna Fleksibel (Opsional)**: Register & Login bersifat pilihan (tidak wajib untuk melapor).
   - **Riwayat Laporan Saya (My Reports)**: Panel khusus pengguna yang login untuk melihat seluruh riwayat laporan, memantau status real-time, dan akses chat tanpa input ulang Kode Kasus & PIN.
   - Generator Kode Kasus (`RA-XXXX-XXXX`) & PIN Akses Rahasia (untuk tamu & klaim kasus)
   - Formulir Laporan Terpandu Berbasis Trauma-Informed
   - Pelacakan Status Real-Time (`Diterima` -> `Ditinjau` -> `Dalam Pendampingan` -> `Selesai`)
   - Chat Aman Dua Arah Terikat Kode Kasus
   - Direktori Bantuan Terfilter (Konselor, LBH, Hotline, Satgas)
   - Dashboard Admin Satgas, Verifikasi Laporan & Catatan Internal
   - Halaman Edukasi Hak Korban & Jenis Kekerasan

3. **Inovasi Pembeda Unggulan**:
   - **Quick Exit**: Tombol keluar darurat instan yang menghapus jejak sesi
   - **Mode Penyamaran (Camouflage)**: Mengubah tab & antarmuka menjadi catatan kuliah atau kalkulator dengan PIN rahasia
   - **Notifikasi Netral**: Pesan notifikasi tersamar
   - **Brankas Bukti Digital**: Simpan bukti mandiri sebelum siap melapor
   - **Hash SHA-256 & Cap Waktu**: Keutuhan berkas digital dan penjelasan batasan hukum bukti
   - **Enkripsi Sisi Klien**: Enkripsi Web Crypto API sebelum payload dikirim ke server
   - **Asisten Penyusun Kronologi & Generator Dokumen**: Tanya-jawab empatik dengan opsi lewati -> generator laporan terstruktur
   - **Penilai Risiko & Triase Otomatis**: Algoritma skor urgensi (ancaman, relasi kuasa, kerentanan)
   - **Peta Panas Anonim (Heatmap)**: Titik rawan agregat dengan ambang minimum *k-anonymity* (>= 5 laporan)
   - **Tombol Darurat SOS**: Pemicu cepat kirim lokasi & pesan ke kontak tepercaya

4. **Aksesibilitas & Fitur Pendukung**:
   - Multibahasa (Bahasa Indonesia, Jawa, Sunda)
   - Aksesibilitas WCAG 2.1 AA (Screen reader, kontras tinggi, font scaler)
   - Konselor Virtual Awal (Panduan Psychological First Aid)
   - Modul Pendamping Sebaya
   - Progressive Web App (PWA) Offline-ready

5. **Keamanan & Privasi Data**:
   - Zero IP Logging pada jalur anonim
   - Argon2 / bcrypt untuk hashing PIN
   - Tamper-proof Admin Audit Logs
   - Hak Hapus (Right to Erasure) & Retensi Data Otomatis
   - Gerbang Persetujuan Eksplisit Korban
   - Isolasi Penuh Analitik pada Ruang Chat
