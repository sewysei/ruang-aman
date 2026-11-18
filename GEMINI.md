# ATURAN PROYEK & KONTEKS SISTEM: RUANG AMAN (GEMINI.md)

Dokumen ini adalah acuan instruksi otomatis untuk AI Assistant yang bekerja di repositori **Ruang Aman**. Dokumen ini dibaca secara otomatis untuk memandu setiap pembuatan fitur, desain arsitektur, dan penulisan kode.

Detail spesifikasi teknis dan matriks audit lengkap tersimpan di: [PROJECT_SPEC.md](file:///e:/Sekul/Kuliah/RuangAman/PROJECT_SPEC.md)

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

## 2. Status Audit Implementasi (Konteks Kode Saat Ini)

Saat AI diminta melanjutkan pengerjaan proyek, perhatikan status berikut:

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

### B. Fitur Backend yang Perlu Dilengkapi Selanjutnya:
- 🟡 **Dashboard & Alur Verifikasi Satgas**: Endpoint API untuk melihat seluruh daftar laporan, filter urgensi, update status verifikasi, dan catatan internal.
- 🟡 **Chat Dua Arah Terikat Kasus**: Endpoint `/api/chat` (HTTP/WebSocket) berbasis Kode Kasus.
- 🟡 **Brankas Bukti Digital Mandiri**: Endpoint upload & simpan bukti sebelum membuat laporan resmi.
- 🟡 **Peta Panas Anonim (Heatmap)**: Endpoint agregasi lokasi dengan ambang minimum *k-anonymity* (>= 5 laporan).
- 🟡 **Hak Hapus Laporan**: Endpoint penghapusan/penarikan laporan oleh pelapor.

### C. Fitur Frontend Web / PWA (Belum Dibuat):
- ❌ **Antarmuka Web Pengguna / Pelapor**: Belum ada framework frontend di repositori (perlu Next.js / React / Tailwind).
- ❌ **Quick Exit & Camouflage Mode**: Tombol darurat keluar cepat dan mode penyamaran tab/kalkulator.
- ❌ **Asisten Kronologi & Generator Dokumen**: Tanya jawab interaktif dengan tombol "Lewati" dan generator kronologi rapi.
- ❌ **Enkripsi Sisi Klien**: Integrasi Web Crypto API di browser sebelum pengunggahan.
- ❌ **Aksesibilitas**: Dukungan Multibahasa (ID, Jawa, Sunda) dan WCAG 2.1 AA (kontras tinggi, screen reader).
- ❌ **PWA Offline**: Service worker untuk draft offline formulir dan brankas bukti.
- ❌ **Tombol Darurat SOS**: Pemicu cepat kirim lokasi dan kontak darurat.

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
