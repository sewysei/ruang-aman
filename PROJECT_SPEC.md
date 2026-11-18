# SPESIFIKASI PROYEK: RUANG AMAN (SAFE SPACE)
> Platform Pelaporan, Pendampingan, dan Dokumentasi Aman untuk Penanganan Kasus Kekerasan Seksual di Lingkungan Kampus / Institusi.

---

## 1. Ringkasan & Filosofi Proyek
**Ruang Aman** adalah platform berbasis web (mendukung Progressive Web App / PWA) yang dirancang khusus untuk memfasilitasi pelaporan, pendampingan, dan perlindungan korban serta saksi kekerasan seksual.

Prinsip fundamental sistem:
1. **Trauma-Informed Design**: Antarmuka bebas penghakiman, empatik, tidak memicu trauma ulang (*non-retraumatizing*), memberikan kendali penuh kepada korban (*agency*).
2. **Privacy & Security First**: Privasi tingkat tinggi dengan opsi anonimitas mutlak, enkripsi berkas di sisi klien (*client-side encryption*), nihil pencatatan IP (*zero IP logging*), dan isolasi analitik pihak ketiga.
3. **Emergency Readiness**: Fitur keselamatan instan (*Quick Exit*, mode penyamaran *Camouflage*, tombol SOS darurat).
4. **Verifikasi & Integritas Bukti**: Integritas berkas digital menggunakan algoritma hash kriptografi (SHA-256) dan cap waktu (*timestamp*) tanpa melanggar batasan etika hukum.

---

## 2. Manajemen Pengguna dan Peran (RBAC)

| Peran (Role) | Deskripsi & Hak Akses |
| :--- | :--- |
| **Pelapor / Korban** | - Akses antarmuka pelaporan aman & bebas penghakiman.<br>- **Fleksibilitas Akses**: Dapat melapor tanpa akun (*Guest/Anonim*) maupun dengan mendaftar/login akun personal.<br>- Memilih mode anonim penuh atau teridentifikasi.<br>- Mengakses status kasus & chat rahasia via **Kode Kasus + PIN** (untuk tamu) atau via **Riwayat Laporan Saya** (untuk akun login).<br>- Kendali penuh atas data (brankas bukti, hak hapus, hak persetujuan buka bukti). |
| **Saksi / Pendamping** | - Melaporkan kejadian atas nama korban (dengan penanda relasi saksi/pendamping).<br>- Dapat melapor tanpa akun atau menggunakan akun terdaftar.<br>- Memberikan kronologi awal dan bukti pendukung pihak ketiga. |
| **Admin Satgas (Satuan Tugas)** | - Dashboard pemantauan dan pengelolaan laporan masuk.<br>- Pembaruan status penanganan (Diterima, Ditinjau, Pendampingan, Selesai).<br>- Chat aman 2 arah terikat kode kasus tanpa mengetahui identitas pelapor anonim.<br>- Catatan investigasi internal (khusus Satgas) & log tindakan terverifikasi. |
| **Super Admin (Tingkat Institusi)** | - Manajemen akun anggota Satgas (tambah, nonaktifkan, audit peran).<br>- Pengaturan kebijakan sistem & batas retensi data.<br>- Pemantauan statistik agregat institusi (tanpa akses detail kasus individual jika dibatasi hak privasi). |

---

## 3. Fitur Inti (MVP - Minimum Viable Product)

### 3.1. Mode Lapor Anonim dan Teridentifikasi
- **Mode Anonim**: Pelapor tidak diminta email, nomor WhatsApp/HP, NIM, nama, atau data pribadi apa pun. Alamat IP dan user agent perangkat di-strip / diabaikan oleh server.
- **Mode Teridentifikasi**: Pelapor mencantumkan data kontak yang dapat dihubungi oleh Satgas untuk tindak lanjut langsung.

### 3.2. Generator Kode Kasus & PIN
- Setiap laporan baru secara otomatis menghasilkan:
  - **Kode Kasus Unik**: Contoh: `RA-7K2M-9QX4` (format ramah baca, kombinasi alfanumerik acak anti-bentrok).
  - **PIN Rahasia**: 6–8 digit atau passphrase yang di-hash di database menggunakan `Argon2` atau `bcrypt`.
- Kode kasus + PIN adalah satu-satunya kunci bagi pelapor anonim untuk membuka kembali laporan, membaca pesan Satgas, dan menambahkan bukti.

### 3.3. Formulir Laporan Terpandu (*Guided Reporting*)
- Form tahapan bertingkat (*multi-step wizard*) yang ramah pengguna:
  - Jenis insiden / kekerasan.
  - Perkiraan rentang waktu kejadian (bisa spesifik atau perkiraan jika korban trauma).
  - Lokasi kejadian (pilihan area kampus/luar kampus).
  - Deskripsi bebas dan unggahan berkas bukti.
  - Pertanyaan opsional yang dapat dilewati kapan saja.

### 3.4. Pelacakan Status Real-Time
- Pelapor dapat memasukkan Kode Kasus + PIN pada halaman pelacakan untuk melihat status kasus secara transparan:
  1. `Diterima`: Laporan masuk ke sistem.
  2. `Ditinjau`: Satgas sedang memvalidasi data dan bukti.
  3. `Dalam Pendampingan`: Satgas atau konselor telah mengambil tindakan pendampingan medis/psikologis/hukum.
  4. `Selesai`: Penanganan laporan selesai berdasarkan kesepakatan korban dan Satgas.

### 3.5. Chat Aman Dua Arah (*Secure Case-Bound Chat*)
- Ruang komunikasi pesan teks antara Satgas dan pelapor.
- Terikat strictly pada Kode Kasus.
- Satgas tidak dapat melihat identitas asli pelapor anonim.
- Pelapor dapat mengirim pesan tambahan atau menanyakan perkembangan kasus.

### 3.6. Direktori Bantuan Terfilter
- Daftar layanan bantuan yang relevan:
  - Konselor dan Psikolog Kampus.
  - Kontak Resmi Satgas PPKS.
  - Lembaga Bantuan Hukum (LBH) / Asosiasi Perempuan untuk Keadilan.
  - Hotline Nasional (misal: SAPA 129, kepolisian, ambulans).
- Filter berdasarkan lokasi, kota, atau unit institusi.

### 3.7. Dashboard & Alur Verifikasi Admin Satgas
- Tabel laporan masuk dengan pemilahan tingkat keparahan/urgensi.
- Catatan internal Satgas (*internal notes*) yang tidak terlihat oleh pelapor.
- Alur verifikasi laporan terstruktur untuk memvalidasi indikasi laporan palsu (*spam/hoax*) tanpa mengesampingkan laporan yang rentan.
- Rekam jejak riwayat tindakan (*audit trail*) setiap perubahan status.

### 3.8. Halaman Edukasi
- Penjelasan ragam bentuk kekerasan seksual (verbal, non-fisik, fisik, daring/KBGO).
- Panduan hak-hak korban dan perlindungan saksi.
- Alur resmi penanganan kekerasan seksual di institusi dalam bahasa sederhana dan mudah dipahami.

### 3.9. Sistem Akun Fleksibel (Register/Login Opsional) & Riwayat Laporan
- **Pendaftaran & Masuk Akun Bersifat Pilihan (Non-Mandatory)**:
  - Pelapor sama sekali **tidak diwajibkan** mendaftar atau login untuk membuat laporan. Filosofi akses tanpa hambatan (*zero barrier to report*) tetap diutamakan.
  - Pengguna tanpa akun (*tamu*) tetap dapat melapor dan mengakses kembali laporannya kapan saja hanya bermodalkan **Kode Kasus + PIN**.
- **Fitur Khusus Pengguna yang Login (Riwayat Laporan Saya)**:
  - **Dasbor Riwayat Laporan Personal**: Bagi pelapor yang memilih mendaftar/login, sistem menyediakan halaman riwayat yang menampilkan seluruh laporan yang pernah diajukan dari akun tersebut secara otomatis tanpa perlu mengingat/memasukkan Kode Kasus dan PIN berulang kali.
  - **Monitoring Status Terpusat**: Pengguna dapat melihat daftar status penanganan seluruh laporannya (Diterima, Ditinjau, Dalam Pendampingan, Selesai), ringkasan tanggal, dan tombol cepat menuju ruang chat 2 arah terikat kasus.
  - **Tautkan Laporan Tamu (*Link/Claim Existing Case*)**: Pengguna yang sebelumnya melapor sebagai tamu anonim dapat menautkan laporan tersebut ke akun mereka dengan memasukkan Kode Kasus + PIN yang valid.
  - **Kerahasiaan Identitas Tetap Fleksibel**: Pengguna yang login tetap dapat memilih apakah suatu laporan diajukan secara **Teridentifikasi** (data profil dibagikan ke Satgas) atau **Anonim Terlindung** (identitas akun disembunyikan/dihash sehingga Satgas tetap memperlakukan laporan sebagai anonim murni, namun tetap muncul di riwayat pribadi pengguna).
  - **Kunci Keamanan Tambahan Riwayat**: Opsi penguncian halaman riwayat dengan PIN akun lokal atau auto-logout cepat saat perangkat tidak aktif guna melindungi kerahasiaan saat gawai dipinjam orang lain.

---

## 4. Fitur Pembeda Utama (Inovasi Unggulan)

### 4.1. Quick Exit (Tombol Keluar Cepat)
- Selalu tersedia di sudut layar (*floating button*) di semua halaman.
- Sekali klik langsung me-redirect browser ke halaman netral (misalnya Google Search, Wikipedia, atau portal berita).
- Otomatis membersihkan state sesi aktif, cache lokal sensitif, dan me-replace riwayat browser (*history replace*) agar tombol *Back* tidak membuka kembali halaman Ruang Aman.

### 4.2. Mode Tampilan Menyamar (*Camouflage Mode*)
- Pengguna dapat beralih ke mode penyamaran dalam 1 klik atau tombol pintas:
  - Judul tab browser (*document.title*) dan favicon berubah menjadi situs netral (contoh: "Catatan Kuliah", "Portal Akademik", atau "Kalkulator Sederhana").
  - Antarmuka utama berganti menjadi tampilan catatan kuliah atau kalkulator fungsional.
  - Masukkan PIN rahasia untuk kembali ke antarmuka Ruang Aman.

### 4.3. Notifikasi Netral (*Disguised Notifications*)
- Opsi notifikasi web push atau email bersandi netral (misal: "Pemberitahuan Tugas Kuliah Baru" atau "Pengingat Jadwal Kuliah") untuk melindungi korban dari kecurigaan pihak sekitar.

### 4.4. Brankas Bukti Digital (*Digital Evidence Vault*)
- Fitur bagi korban yang belum siap melapor secara formal, namun ingin mengamankan bukti:
  - Unggah tangkapan layar, foto, rekaman audio, atau dokumen.
  - Bukti tersimpan aman di brankas digital pribadi.
  - Kapan pun korban siap, bukti di brankas dapat langsung ditautkan ke formulir laporan resmi.

### 4.5. Hash SHA-256 & Cap Waktu (*Proof of Existence & Integrity*)
- Setiap berkas bukti yang diunggah langsung dihitung nilai hash kriptografisnya (`SHA-256`) dan dicatat cap waktu (*ISO 8601 UTC timestamp*).
- Menghasilkan ringkasan integritas untuk membuktikan bahwa berkas tidak mengalami manipulasi sejak tanggal dan jam unggah.
- **Informasi Batasan Hukum Bukti**: Banner transparan di antarmuka yang menjelaskan bahwa sistem hash menjamin keaslian dan keutuhan berkas digital, tetapi keputusan status alat bukti hukum tunduk pada peraturan perundang-undangan dan aparat penegak hukum yang berlaku.

### 4.6. Enkripsi Sisi Klien (*Client-Side Zero-Knowledge Encryption*)
- Berkas sensitif dienkripsi di peramban pengguna menggunakan **Web Crypto API** (AES-GCM 256-bit) sebelum dikirimkan ke server.
- Kunci dekripsi diturunkan dari PIN/Kunci yang hanya dipegang pelapor (dan diberikan ke Satgas jika korban menyetujui pembukaan bukti).
- Pihak pengelola server atau database tidak dapat melihat isi berkas tanpa kunci otorisasi.

### 4.7. Asisten Penyusun Kronologi & Generator Dokumen
- Pendekatan dialog terpandu (*conversational multi-step flow*) yang empatik:
  - Pertanyaan terstruktur bertahap (Waktu, Lokasi, Pihak Terlibat, Rangkaian Peristiwa, Saksi).
  - Opsi *"Lewati, saya belum siap menjawab ini"* di setiap tahapan tanpa membatalkan proses.
- **Generator Dokumen Kronologis**: Mengompilasi jawaban menjadi narasi kronologi kejadian yang runtut, rapi, dan siap unduh/cetak untuk kebutuhan investigasi Satgas atau pelaporan ke aparat kepolisian (berbasis aturan terstruktur atau model AI/LLM yang telah di-anonimkan tanpa data pribadi).

### 4.8. Penilai Risiko & Prioritas Otomatis (*Automated Triage Scoring*)
- Algoritma penilaian risiko menghitung skor urgensi kasus berdasarkan parameter objektif:
  - Adanya ancaman fisik / keselamatan jiwa langsung.
  - Relasi kuasa (*power imbalance*, misal dosen-mahasiswa, atasan-bawahan).
  - Kejadian berulang (*pattern of abuse*).
  - Korban di bawah umur atau kondisi rentan khusus.
- Kasus dengan skor risiko tinggi otomatis dinaikkan ke urutan teratas dashboard Satgas disertai indikator visual darurat dan notifikasi langsung ke petugas piket Satgas.

### 4.9. Peta Panas Anonim (*Anonymous Heatmap*)
- Visualisasi peta kampus/area publik yang menampilkan area rawan dan tren waktu kejadian tanpa pernah membuka identitas korban atau detail kasus spesifik.
- **Ambang Batas Minimum Privasi (*k-anonymity threshold*)**: Titik panas atau agregat statistik hanya ditampilkan jika suatu area telah mencapai batas minimum pelaporan (misal: minimal 5 laporan agregat) guna mencegah korban atau pelaku teridentifikasi secara silang.

### 4.10. Tombol Darurat SOS (*Panic Button*)
- Pemicu satu ketukan (*one-tap*) atau tekan lama (*long-press*) pada tombol khusus atau elemen tersembunyi.
- Membuka panggilan langsung ke hotline darurat atau mengirimkan koordinat lokasi serta pesan darurat yang telah diatur sebelumnya ke kontak tepercaya yang didaftarkan.

---

## 5. Fitur Pendukung & Aksesibilitas

1. **Dukungan Multibahasa**:
   - Bahasa Indonesia (Default).
   - Bahasa daerah: Bahasa Jawa dan Bahasa Sunda.
   - Bahasa Inggris (opsional).
2. **Mode Ramah Disabilitas (WCAG 2.1 AA Compliant)**:
   - Dukungan pembaca layar (*screen reader friendly*, aria-labels lengkap).
   - Mode kontras tinggi (*high-contrast theme*).
   - Kontrol pembesaran ukuran huruf tanpa merusak tata letak responsif.
   - Navigasi penuh melalui papan ketik (*keyboard navigation*).
3. **Konselor Virtual Awal (Pertolongan Pertama Psikologis / PFA)**:
   - Modul FAQ interaktif berbasis pohon keputusan (*decision tree*) untuk panduan stabilisasi emosi dan pertolongan pertama pascakejadian.
   - Tombol langsung untuk menghubungkan ke konselor/pendamping manusia.
4. **Modul Pendamping Sebaya (*Peer Counselor Guide*)**:
   - Materi edukasi ringkas di dalam sistem bagi teman sebaya tentang etika menerima cerita korban (*active listening, non-blaming, trauma acknowledgment*).
5. **Dukungan Offline (Progressive Web App - PWA)**:
   - Service worker untuk caching halaman kritis.
   - Formulir draft pelaporan dan brankas bukti lokal yang dapat disimpan saat jaringan lemah/terputus dan disinkronkan saat koneksi kembali stabil.

---

## 6. Arsitektur Keamanan, Privasi, dan Infrastruktur

1. **Prinsip Minimasi Data (*Zero-Knowledge & Privacy-by-Design*)**:
   - Untuk mode anonim: Web server dan aplikasi dikonfigurasi agar **TIDAK MENCATAT** alamat IP (*IP address masking/dropping*), `User-Agent`, atau sidik jari peramban (*browser fingerprinting*).
2. **Kriptografi & Autentikasi**:
   - Komunikasi seluruhnya melalui TLS 1.3 terkini.
   - Penyimpanan berkas bukti di Object Storage (S3-compatible) dengan *Server-Side Encryption* (SSE) + *Client-Side Encryption* (CSE).
   - Autentikasi Admin & Satgas menggunakan JWT terenkripsi dengan *short-lived access tokens* dan rotasi *refresh token*.
   - Hash PIN Kode Kasus menggunakan `Argon2id` atau `bcrypt` (faktor kerja tinggi).
3. **Log Audit Akses Admin (*Audit Trail*)**:
   - Setiap tindakan personil Satgas (melihat laporan, mengunduh bukti, mengubah status, mengirim pesan) dicatat dalam log audit yang tidak dapat diubah (*tamper-proof / append-only audit log*).
4. **Hak Hapus dan Retensi Data (*Right to Erasure & Auto-retention*)**:
   - Korban memiliki hak kapan saja untuk membatalkan atau meminta penghapusan total (*hard delete*) atas berkas bukti dan laporannya.
   - Kebijakan retensi otomatis: Laporan non-aktif/selesai secara berkala diarsipkan atau dihapus sesuai regulasi kampus.
5. **Gerbang Persetujuan Eksplisit (*Explicit Consent Gate*)**:
   - Bukti atau data detail kejadian tidak dapat dibagikan atau diekspor ke pihak eksternal (misal: dekanat, rektorat, atau kepolisian) tanpa persetujuan eksplisit (*opt-in consent*) dari pelapor.
6. **Isolasi Analitik Chat**:
   - Endpoint obrolan rahasia diisolasi dari pustaka analitik pihak ketiga (Google Analytics, Mixpanel, Sentry, dsb.) untuk mencegah kebocoran percakapan korban.

---

## 7. Rekomendasi Tech Stack
- **Frontend**: Next.js / React, Tailwind CSS, Shadcn UI / Radix Primitives, Lucide Icons, Web Crypto API, PWA (next-pwa / serwist).
- **Backend / API**: Next.js API Routes / NestJS / Express / Go / FastAPI.
- **Database**: PostgreSQL (dengan ekstensi `pgcrypto` & skema relasional aman) atau Supabase.
- **Storage**: S3-compatible Object Storage (MinIO / Cloudflare R2 / AWS S3) dengan akses *Pre-signed URLs* berdurasi terbatas.
- **Keamanan**: Helmet, CORS ketat, Rate Limiting (Redis / Upstash) untuk mencegah brute-force pada endpoint verifikasi Kode Kasus + PIN.

---

## 8. Panduan Khusus AI Assistant (Agent Rules)
Saat mengembangkan atau mengedit kode untuk proyek ini:
- **Prioritaskan Keamanan & Privasi**: Jangan pernah mengimplementasikan logging IP, pelacakan analitik pada chat, atau penyimpanan berkas sensitif dalam bentuk teks polos (*plaintext*).
- **Gunakan Bahasa Empatik**: Semua salinan antarmuka (*UI copy*) harus bernada suportif, ramah, tidak menyalahkan korban, dan mengutamakan rasa aman.
- **Pertahankan Mekanisme Quick Exit**: Pastikan tombol Quick Exit tidak terhalang oleh modal, dialog, atau error banner.
- **Validasi Sisi Klien & Sisi Server**: Terapkan sanitasi input ketat terhadap berkas yang diunggah untuk mencegah ancaman malware tanpa membatasi korban mengirimkan bukti tangkapan layar atau rekaman.
