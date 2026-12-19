# AGENTS.md — Panduan Kerja & Guardrails AI Agent

Dokumen ini adalah aturan wajib yang **harus diikuti** oleh setiap AI Agent saat membangun **Authentication Service** berdasarkan `fsd.md`. Tujuannya adalah mencegah halusinasi, menjaga konsistensi arsitektur, mengamankan kredensial, dan memastikan setiap fase pengembangan terdokumentasi serta di-push ke branch `dev` di GitHub dengan rapi.

---

## 1. Aturan Anti-Halusinasi & Batasan Scope (Strict Guardrails)

1. **Single Source of Truth (`fsd.md`):**
   - Seluruh nama endpoint, payload JSON, `error_code`, skema tabel MySQL, format key Redis, dan TTL token **WAJIB** mengikuti `fsd.md`.
   - **DILARANG** mengarang fitur, endpoint, kolom database, atau logika bisnis yang tidak tertulis di `fsd.md` tanpa persetujuan eksplisit dari user.

2. **Batasan Scope per Fase (Anti Over-Engineering):**
   - Agen hanya boleh membuat atau mengedit file yang relevan dengan **fase aktif**.
   - **DILARANG** mencicil kode fase berikutnya atau me-*refactor* kode fase sebelumnya yang sudah lolos tes tanpa diminta.

3. **Aturan Manajemen Dependency (`go.mod`):**
   - **DILARANG** menambahkan library pihak ketiga baru di luar yang sudah disepakati (HTTP framework, JWT, Redis, MySQL driver, migrasi, bcrypt) tanpa persetujuan eksplisit dari user.
   - Setiap kali ada perubahan import package, **WAJIB** menjalankan `go mod tidy`.

4. **Verifikasi Sebelum Asumsi:**
   - Sebelum mengedit atau membuat file yang saling berhubungan, baca terlebih dahulu isi file terkait di repositori.
   - Jangan pernah menebak nama fungsi, struct, atau package import yang belum ada.

5. **Build & Test Mandatory:**
   - Agen **DILARANG** mengklaim sebuah fase selesai atau melakukan `git push` sebelum menjalankan verifikasi lokal:
     - `go mod tidy`
     - `go build ./...`
     - `go test ./...` (jika unit test sudah tersedia)
     - `docker compose config` (saat menyentuh konfigurasi Docker)

6. **Stop Condition (Protokol Kegagalan & Konflik):**
   - Jika `go build`, `go test`, atau `docker compose up` gagal **lebih dari 2 kali berturut-turut** (atau ada konflik Git / ambiguitas spesifikasi di `fsd.md`), agen **WAJIB BERHENTI**.
   - **DILARANG** memaksakan *commit* atau *push* kode yang rusak.
   - Laporkan log error asli secara faktual dan minta arahan user sebelum melanjutkan.

---

## 2. Konvensi Struktur Direktori Golang

Seluruh kode **WAJIB** mengikuti struktur folder berikut agar rapi dan konsisten di setiap fase:

```text
.
├── cmd/
│   └── main.go                 # Entry point aplikasi, inisialisasi dependency & graceful shutdown
├── internal/
│   ├── config/                 # Pembacaan & validasi environment variables
│   ├── handler/                # HTTP handler (validasi request & format response JSON)
│   ├── middleware/             # Middleware Bearer JWT + cek Redis, CORS, rate limiter
│   ├── model/                  # Struct entitas domain, DTO request/response, & error_code
│   ├── repository/             # Akses data ke MySQL dan Redis
│   ├── service/                # Logika bisnis autentikasi & pengiriman email async
│   └── utils/                  # Helper JWT, bcrypt, response JSON standar
├── migrations/                 # File migrasi SQL (*.up.sql & *.down.sql)
├── .env.example                # Template konfigurasi environment (tanpa nilai rahasia)
├── .gitignore                  # Daftar file yang diabaikan Git (.env, binary, dll.)
├── Dockerfile
├── docker-compose.yml
├── fsd.md
├── agents.md
└── README.md
```

**Aturan Layering:**
- **DILARANG** menaruh logika bisnis langsung di dalam `internal/handler/`.
- **DILARANG** menulis query SQL atau perintah Redis langsung di luar `internal/repository/`.

---

## 3. Keamanan Secret & File Terlarang

- **DILARANG** menuliskan secret key, password database, atau kredensial SMTP secara *hardcoded* di dalam kode.
- **DILARANG** melakukan `git add .` secara buta. Selalu periksa `git status` dan tambahkan file secara selektif (atau pastikan `.gitignore` sudah benar).
- **DILARANG** melakukan commit file `.env`, file binary hasil build (seperti `auth-service`), atau kredensial/API key asli. Hanya `.env.example` yang boleh masuk ke Git.

---

## 4. Alur Kerja Git & Push ke GitHub (Wajib Branch `dev`)

Setiap fase pengembangan **wajib** diselesaikan satu per satu. Jangan menggabungkan dua fase dalam satu commit/push.

> **ATURAN BRANCH WAJIB:**
> - **DILARANG KERAS** melakukan commit atau `git push` langsung ke branch `main`.
> - Seluruh pekerjaan dan push per fase **WAJIB** dilakukan di branch `dev`.
> - **DILARANG** melakukan `git push --force`, `rebase` destruktif, atau mengubah riwayat commit yang sudah ada di remote.

### Urutan Perintah Wajib di Awal & Akhir Setiap Fase:
1. **Sinkronisasi Branch `dev` (sebelum mulai fase baru):**
   ```bash
   git checkout dev
   git pull origin dev
   ```
   *(Jika branch `dev` belum ada, buat dengan `git checkout -b dev`)*
2. Pastikan seluruh kriteria fase selesai, `go build ./...` & `go test ./...` lulus.
3. Periksa branch aktif dan status file:
   ```bash
   git branch --show-current
   git status
   ```
4. Stage file yang relevan secara selektif (hindari file sampah/rahasia) lalu commit dengan format **Conventional Commits**:
   ```bash
   git add <file-yang-relevan>
   git commit -m "feat(phase-X): deskripsi singkat perubahan"
   ```
5. Push **hanya** ke branch `dev`:
   ```bash
   git push origin dev
   ```
6. **Sinkronisasi Dokumentasi:** Jika ada penyesuaian kecil pada endpoint atau skema yang disetujui user, perbarui `fsd.md` dan tandai progres fase pada dokumen ini dalam commit yang sama.

---

## 5. Roadmap Pengembangan Per Fase

- [ ] **Fase 1: Project Setup, Docker & Konfigurasi**
  - Target: Struktur folder Go standar, `go.mod`, `Dockerfile`, `docker-compose.yml`, `.env.example`, `.gitignore`, dan package `internal/config`.
  - Commit: `feat(phase-1): setup project structure, docker, and env config`

- [ ] **Fase 2: Database (MySQL), Redis & Migration**
  - Target: Koneksi MySQL & Redis dengan healthcheck, file migrasi SQL (`users` dan `auth_logs`) di `migrations/`, serta auto-migrate saat startup.
  - Commit: `feat(phase-2): implement mysql, redis connections and database migrations`

- [ ] **Fase 3: Utilitas Inti (JWT, Bcrypt, Redis Token Store & Response Helper)**
  - Target: Helper bcrypt, JWT Access (15m) & Refresh (1h) dengan `jti`, repository Redis sesuai pola key di `fsd.md`, standar response JSON & konstanta `error_code`, serta unit test dasar.
  - Commit: `feat(phase-3): implement jwt, bcrypt, redis store, and response helpers`

- [ ] **Fase 4: Core Auth API (Register, Login, Refresh, Logout, Me)**
  - Target: Endpoint `/register`, `/login` (rate limit 5x/15m), `/refresh` (token rotation), `/logout` (revoke di Redis), `/me`, dan middleware Bearer JWT + cek Redis.
  - Commit: `feat(phase-4): implement register, login, refresh, logout, and auth middleware`

- [ ] **Fase 5: Password Management & Email Service**
  - Target: Pengiriman email SMTP *asynchronous* (goroutine), endpoint `/forgot-password` (rate limit 3x/1h + anti user-enumeration), `/reset-password` (hapus token reset + global logout), dan `/change-password`.
  - Commit: `feat(phase-5): implement forgot password, reset password, change password, and async smtp`

- [ ] **Fase 6: Operational Polish, Health Check & Final Verification**
  - Target: Endpoint `GET /health`, konfigurasi CORS, audit log ke tabel `auth_logs`, *graceful shutdown* HTTP server, dan dokumentasi `README.md`.
  - Commit: `feat(phase-6): add health check, cors, audit logs, graceful shutdown, and readme`

---

## 6. Format Laporan Selesai Fase (Wajib)

Setiap selesai satu fase dan berhasil push ke `dev`, agen wajib melaporkan hasil menggunakan template berikut:

```markdown
### Laporan Fase [X]: [Nama Fase]
- **Status:** Selesai / Terhenti (Stop Condition)
- **Branch & Commit:** `dev` (`<hash-commit>`) — `feat(phase-X): ...`
- **File Dibuat/Diubah:**
  - `path/to/file1.go`
  - `path/to/file2.go`
- **Hasil Verifikasi:**
  - `go mod tidy`: OK
  - `go build ./...`: OK
  - `go test ./...`: OK (atau N/A jika belum ada test)
- **Langkah Selanjutnya:** Menunggu konfirmasi user untuk lanjut ke **Fase [X+1]**.
```

---

## 7. Checklist Sebelum Push (Wajib Dicentang Agen)
- [ ] Branch aktif adalah `dev` (BUKAN `main`) dan sudah `git pull origin dev` sebelum mulai.
- [ ] Perubahan hanya mencakup 1 fase aktif dan 100% sesuai `fsd.md`.
- [ ] Tidak ada dependency baru di luar kesepakatan.
- [ ] Tidak menggunakan `git add .` buta; tidak ada `.env`, binary, atau secret yang ikut ter-commit.
- [ ] `go build ./...` dan `go test ./...` berhasil tanpa error.
- [ ] `git push origin dev` (tanpa `--force`) berhasil dan laporan selesai fase sudah dikirim.