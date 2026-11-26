# AGENTS.md

Petunjuk proyek ini dirangkum dalam [GEMINI.md](GEMINI.md) dan [PROJECT_SPEC.md](PROJECT_SPEC.md).

Semua AI Agent (Antigravity, Claude, Cursor, OpenAI Codex, Gemini, dll.) yang bekerja pada repositori **Ruang Aman** wajib mematuhi aturan berikut:
1. **Ruang Lingkup Eksklusif Backend**: Repositori ini difokuskan hanya untuk **Backend REST API Server (Go)**. Komponen Frontend UI tidak dikerjakan di repositori ini.
2. **Prinsip Trauma-Informed**: Menggunakan bahasa empatik pada setiap pesan respons error atau validasi backend, tidak menyalahkan korban, dan mendukung opsi lewati pada input non-kritis.
3. **Privasi & Anonimitas Mutlak**: Dilarang mencatat IP, User-Agent, atau data pribadi pada mode anonim (`ZeroIPAndPrivacyMiddleware`).
4. **Validasi & Integritas Kriptografis**: Kode Kasus + PIN (di-hash dengan Argon2id/bcrypt), berkas bukti dengan hash SHA-256 + ISO 8601 UTC timestamp, dan isolasi analitik chat.
5. **Autentikasi Fleksibel (Zero Barrier)**: Register/login adalah opsional dan tidak boleh menghalangi proses lapor anonim. Pengguna yang login memiliki akses ke endpoint "Riwayat Laporan Saya" (`/api/reports/my-reports`).
6. **Konsistensi Status Pengembangan**: Selalu periksa matriks status implementasi di [PROJECT_SPEC.md](file:///e:/Sekul/Kuliah/RuangAman/PROJECT_SPEC.md) dan [README.md](file:///e:/Sekul/Kuliah/RuangAman/README.md) sebelum mulai mengerjakan endpoint baru.
7. **Afiliasi Universitas dan RBAC**: Setiap laporan terkait universitas; Satgas wajib terafiliasi ke satu universitas dan hanya boleh menangani laporan universitas tersebut. Super Admin dapat melihat semua universitas dan menetapkan/mengganti satu admin aktif per universitas. Admin mengelola Satgas, direktori bantuan, dan master lokasi kejadian kampusnya. Direktori dan lokasi memiliki `university_id`, dan query publik wajib memilih universitas. Route Super Admin memakai `/api/superadmin/*`; admin universitas memakai `/api/admin/*`. Persetujuan pengajuan mengaktifkan pemohon sebagai admin universitas, bukan Satgas; universitas lama yang belum memiliki admin harus ditetapkan oleh Super Admin.
8. **Master Lokasi Kejadian & Peta Panas Kampus**: Admin universitas memiliki hak CRUD penuh atas master lokasi kejadian kampusnya (`/api/admin/locations`). Pelapor memilih lokasi kejadian yang telah terdaftar saat membuat laporan (`location_id`), dan endpoint peta panas (`/api/public/heatmap`) mengagregasi data berdasarkan lokasi pilihan pelapor dengan tetap menerapkan ambang privasi k-anonymity per universitas.

Silakan baca dokumen lengkap:
- Matriks Status & Spesifikasi Lengkap: [PROJECT_SPEC.md](file:///e:/Sekul/Kuliah/RuangAman/PROJECT_SPEC.md)
- Instruksi & Panduan Teknis AI: [GEMINI.md](file:///e:/Sekul/Kuliah/RuangAman/GEMINI.md)
- Catatan Proyek & Quick Start: [README.md](file:///e:/Sekul/Kuliah/RuangAman/README.md)
