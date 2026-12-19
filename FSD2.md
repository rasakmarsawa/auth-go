# Functional Specification Document 2 (FSD2)
**Nama Dokumen:** Email Verification Gate for Registration
**Versi:** 1.1
**Merujuk:** `FSD.md` v2.0 (Authentication Service)
**Status:** Spesifikasi revisi untuk tahap implementasi — belum ada kode yang diubah
**Changelog 1.1:** Menambah fallback email ke log untuk development, pengiriman email verifikasi secara sinkron dengan `503` saat gagal, pemetaan duplicate-key ke `409`, transaksi user+audit log, batas global attempt/resend per email, kode `503 AUTH_EMAIL_DELIVERY_UNAVAILABLE`, dan rekomendasi Mailpit.

---

## 1. Tujuan

FSD2 menambahkan *gate* verifikasi kepemilikan email sebelum akun bisa dibuat melalui `POST /api/v1/auth/register`.

Karena akun belum ada saat verifikasi dilakukan, record verifikasi diunikkan berdasarkan **email**, bukan `user_id`. Verifikasi ini membuktikan bahwa pengirim mengendalikan email tersebut, bukan memverifikasi akun yang sudah ada.

Dua metode verifikasi didukung:

1. **Magic link token** — tautan yang dikirim lewat email.
2. **OTP** — kode 6 digit yang dikirim lewat email.

Kedua metode disimpan di **Redis** dengan masa berlaku **15 menit (900 detik)**. Kredensial (token atau OTP) dikirim bersama request `/register` dan divalidasi di level **middleware** sebelum handler registrasi dijalankan.

Saat ini `/register` tetap bisa dijangkau secara HTTP, tetapi tidak akan berhasil tanpa kredensial verifikasi yang valid. Middleware akan menolak request sebelum handler dan service dijalankan.

---

## 2. Ruang Lingkup

### 2.1 Dikarenakan dalam lingkup

- Endpoint baru untuk meminta verifikasi email.
- Perubahan `/register` agar mewajibkan satu kredensial verifikasi.
- Middleware validasi kredensial dan pemusnahan (*single-use*) di Redis.
- Penyimpanan token/OTP di Redis dengan TTL 15 menit.
- Penambahan kolom `email_verified_at` pada `users`.
- Penambahan action `EMAIL_VERIFICATION` pada `auth_logs`.
- Kode error dan konfigurasi baru untuk fitur ini.
- Email yang mengandung magic link dan OTP dalam satu pesan.
- Pengiriman email verifikasi secara sinkron dengan respons yang mencerminkan hasil delivery.
- Fallback email ke log **hanya di development** bila SMTP tidak terkonfigurasi.
- Pemetaan duplicate-key database ke `409` dan transaksi user+audit log.
- Batas global attempt dan batas pengiriman per email, bukan hanya cooldown per record.

### 2.2 Di luar lingkup

- Perubahan perilaku `/login`, `/refresh`, `/logout`, `/change-password`, atau `/reset-password`.
- Verifikasi email untuk akun yang sudah ada (post-registration).
- Endpoint verifikasi terpisah `GET /verify` yang mengonsumsi token saat tautan dibuka.
- UI halaman verifikasi, template email final, dan integrasi frontend.
- Perubahan skema yang lebih besar dari yang disebut dalam dokumen ini.
- Perpanjangan TTL secara otomatis (*sliding expiry*) saat verifikasi dicoba.
- Fallback log kredensial di production.
- Penyimpanan token/OTP mentah di Redis.

---

## 3. Ringkasan Perubahan dari FSD.md

| Area | Perubahan | Dampak |
| :--- | :--- | :--- |
| Endpoint | Menambah `POST /api/v1/auth/email-verification/request` | Menghasilkan kredensial verifikasi dan mengirim email |
| `/register` | Wajib memuat tepat satu dari `verification_token` atau `otp` | Request tanpa kredensial ditolak middleware |
| Middleware | Menambah `EmailVerificationMiddleware` untuk route `/register` | Validasi dan pemusnahan Redis terjadi sebelum handler |
| Redis | Menambah key verifikasi, cooldown, rate limit, dan counter batas global | Data verifikasi tidak tersimpan di MySQL |
| Database | Menambah `users.email_verified_at` dan nilai enum `EMAIL_VERIFICATION` | Perlu migrasi |
| Database | Transaksi user+audit log dan pemetaan duplicate-key ke `409` | Mencegah akun orphan dan response `500` yang salah |
| Email | Pengiriman verifikasi sinkron dengan timeout; `503` bila gagal | Response lebih jujur; fallback log hanya development |
| Error code | Menambah `AUTH_EMAIL_DELIVERY_UNAVAILABLE` (`503`) | Kegagalan SMTP tidak lagi disamarkan sebagai `200` |
| Konfigurasi | Menambah env TTL, cooldown, maksimal percobaan, batas global, hash secret, fallback flag, dan timeout | Perlu `.env.example` dan validasi startup |
| Dokumentasi | FSD2 menjadi addendum untuk fitur ini | Bila ada konflik pada fitur ini, FSD2 berlaku |

---

## 4. Alur End-to-End

1. Frontend meminta verifikasi untuk sebuah email, biasanya setelah pengguna mengisi email di formulir registrasi.
2. API memvalidasi format email, menormalkan email, memeriksa cooldown/batas pengiriman per email dan per IP, lalu menghasilkan:
   - magic link token acak 256-bit,
   - OTP 6 digit.
3. API menyimpan hash dari keduanya di Redis di bawah key berdasarkan email, dengan TTL 900 detik, menetapkan cooldown 60 detik, dan mendaftarkan pengiriman dalam counter batas per email.
4. API mengirim email secara **sinkron** dengan batas waktu (default 10 detik). Email memuat magic link dan OTP.
   - Bila pengiriman berhasil, API mengembalikan `200` dengan pesan generik.
   - Bila SMTP tidak terkonfigurasi dan fallback development aktif, API menulis kredensial ke log development dan mengembalikan `200`.
   - Bila pengiriman gagal dan tidak ada fallback, API menghapus record verifikasi/cooldown dan mengembalikan `503 AUTH_EMAIL_DELIVERY_UNAVAILABLE`.
5. Pengguna membuka magic link atau memakai OTP. Pada tahap ini, kredensial belum dipakai.
6. Frontend memanggil `POST /api/v1/auth/register` dengan `full_name`, `email`, `password`, serta tepat satu kredensial (`verification_token` atau `otp`).
7. Middleware membaca body, menormalkan email, memilih satu kredensial, dan melakukan pengecekan atomik di Redis, termasuk batas global percobaan per email.
   - Bila valid: middleware menghapus record verifikasi, mengembalikan body, lalu memanggil handler.
   - Bila tidak valid: middleware mengembalikan error dan handler tidak dijalankan.
8. Handler memvalidasi field, lalu service memeriksa email duplikat, menormalkan/meng-hash password, dan menyiapkan inser akun.
9. Service menjalankan satu transaksi database: insert user dengan `email_verified_at = NOW()` dan `is_active = TRUE`, lalu insert log `REGISTER`/`SUCCESS`. Bila log gagal, transaksi dirollback sehingga tidak ada akun *orphan*.
10. Service mengembalikan data user; API mengembalikan `201 Created` dengan response yang sama seperti FSD1.
11. Bila `/register` gagal setelah kredensial dikonsumsi (duplikat, rollback DB, atau error internal), kredensial sudah tidak valid dan pengguna perlu meminta verifikasi baru.

### Catatan penting: magic link

Magic link **tidak** mengonsumsi token hanya karena tautan dibuka. Tautan membawa token ke halaman frontend; frontend harus mengirimkan token tersebut kembali bersama request `/register` (misalnya melalui form atau auto-fill). Jika frontend tidak dapat mengotomatiskan hal ini, pengguna dapat menempelkan token atau menggunakan OTP.

Konsekuensinya, tanpa frontend yang menghubungkan tautan ke `/register`, pengguna harus memasukkan kredensial secara manual. Ini disengaja sesuai pembagian tanggung jawab: API hanya menyediakan gate, bukan halaman frontend.

---

## 5. Endpoint Baru: Request Email Verification

### 5.1 `POST /api/v1/auth/email-verification/request`

- **Auth:** Publik.
- **Rate Limit dan Batas:**
  - Cooldown 60 detik per email yang ternormalkan.
  - Maksimal 5 pengiriman per email per 900 detik.
  - Maksimal 20 request per IP per 900 detik (default; dapat disesuaikan untuk NAT, tetapi tetap pertahankan batas agar tidak menjadi alat *email bombing*).
  - Batas global percobaan verifikasi per email (10 gagal per 900 detik) diterapkan di `/register`, bukan di endpoint ini.
  - Semua counter memakai *fixed window* 900 detik; TTL diatur saat counter pertama dibuat dan tidak diperpanjang setiap increment.
- **Request Body:**
  ```json
  {
    "email": "budi@example.com"
  }
  ```
- **Validasi:**
  - `email` wajib dan harus format email valid.
  - Email dinormalkan dengan `TrimSpace` dan `ToLower`.
  - Format email invalid → `400 VALIDATION_ERROR`.
- **Processing:**
  1. Cek cooldown email. Bila aktif → `429 AUTH_TOO_MANY_REQUESTS`.
  2. Cek counter pengiriman per email (`auth:verify:requests:{email}`, maksimal 5 per 900 detik). Bila terlampaui → `429 AUTH_TOO_MANY_REQUESTS`. Gunakan operasi atomik untuk melakukan reservasi counter; bila pengiriman nanti gagal dan tidak ada fallback, batalkan reservasi tersebut agar kegagalan tidak menghabiskan kuota tanpa hasil. Selain itu, cek global attempt budget (`auth:verify:attempts:{email}`, maksimal 10 gagal per 900 detik); bila sudah tercapai → `429 AUTH_TOO_MANY_REQUESTS` dan jangan buat record/kredensial baru.
  3. Cek/increment counter per IP (`ratelimit:verify:ip:{ip}`, TTL 900 detik, maksimal 20). Bila terlampaui → `429 AUTH_TOO_MANY_REQUESTS`.
  4. Generate token dan OTP.
  5. Hash keduanya dengan HMAC-SHA256 menggunakan `VERIFICATION_HASH_SECRET`; simpan nilai hex.
  6. Simpan/refresh record verifikasi di Redis dengan TTL 900 detik dan `attempts = 0`.
  7. Set cooldown email dengan TTL 60 detik.
  8. Bila `SMTP_HOST` kosong:
     - fallback development aktif → tulis kredensial ke log development (5.4), pertahankan record, cooldown, dan counter pengiriman, lalu perlakukan pengiriman sebagai berhasil (langsung ke langkah 10);
     - fallback tidak aktif → hapus record verifikasi dan cooldown, batalkan reservasi counter pengiriman, lalu kembalikan `503 AUTH_EMAIL_DELIVERY_UNAVAILABLE`.
  9. Bila SMTP terkonfigurasi, kirim email secara **sinkron** dengan batas waktu (`VERIFICATION_DELIVERY_TIMEOUT_SECONDS`, default 10 detik) berisi magic link dan OTP.
  10. Bila pengiriman berhasil (langsung atau melalui fallback development):
      - tulis log `EMAIL_VERIFICATION`/`SUCCESS` (kegagalan log audit dicatat dan tidak membatalkan delivery, tetapi harus alerting);
      - kembalikan `200 OK` pesan generik.
  11. Bila pengiriman gagal (SMTP terkonfigurasi):
      - jangan fallback ke log;
      - hapus record verifikasi dan cooldown;
      - batalkan reservasi counter pengiriman per email;
      - kembalikan `503 AUTH_EMAIL_DELIVERY_UNAVAILABLE`.
- **Tidak ada user lookup:** endpoint ini tidak mengecek apakah email sudah terdaftar. Response sengaja generik untuk mencegah *user enumeration*.
- **Response `200 OK`:**
  ```json
  {
    "success": true,
    "message": "Jika email valid, instruksi verifikasi telah dikirim."
  }
  ```
- **Error:**
  - `400 VALIDATION_ERROR` — email kosong atau format salah.
  - `429 AUTH_TOO_MANY_REQUESTS` — cooldown email, batas pengiriman per email, atau limit IP terlampaui.
  - `503 AUTH_EMAIL_DELIVERY_UNAVAILABLE` — SMTP tidak terkonfigurasi/tanpa fallback, atau pengiriman gagal; record verifikasi tidak dibiarkan tersimpan.
  - `500 INTERNAL_SERVER_ERROR` — Redis/gagal internal sebelum response.

### 5.2 Email yang Dikirim

Satu email memuat dua metode:

- **Magic link:**
  ```text
  <FRONTEND_URL>/verify-email?token=<token>
  ```
  Token adalah string base64url panjang 43 karakter (32 byte acak).
- **OTP:** 6 digit numerik, boleh memulai dengan `0`. Contoh: `042913`.
- Keduanya berlaku **15 menit** dari dikirimnya email/record terakhir.
- Email memperingatkan pengguna untuk tidak membagikan kredensial dan bahwa request tidak dikenali boleh diabaikan.
- Bahasa salinan email disarankan bahasa Indonesia, konsisten dengan pesan API FSD1.

**Pengiriman:** endpoint ini mengirim email secara sinkron dengan timeout, bukan *fire-and-forget*, agar respons `200` hanya diberikan bila email benar-benar terkirim (atau fallback development aktif). Bila SMTP gagal atau tidak ada, endpoint mengembalikan `503` dan membatalkan record verifikasi. Pola asynchronous FSD1 tetap berlaku untuk endpoint lain yang tidak memerlukan konfirmasi delivery langsung.

Untuk pengembangan lokal, lebih disarankan memakai **Mailpit** (SMTP lokal tanpa kredensial, UI pada `localhost:8025`) atau Mailtrap. Fallback log hanya pilihan terakhir dan dibatasi pada development (lihat 5.4).

### 5.3 Perilaku Resend

- Resend setelah cooldown lewat dan masih dalam batas pengiriman per email:
  - Mengoverwrite record verifikasi: token/OTP baru, `attempts` record ditetapkan ulang ke 0, TTL direset ke 900 detik.
  - Kredensial lama otomatis tidak valid karena record lama tertimpa.
  - Cooldown direset.
  - Counter pengiriman per email bertambah; bila mencapai 5 per 900 detik, resend berikutnya → `429`.
- **Batas global percobaan tidak direset oleh resend.** `auth:verify:attempts:{email}` bertambah pada setiap percobaan `/register` yang gagal dan berlaku lintas record/resend selama 900 detik. Bila mencapai 10, record verifikasi dihapus dan pengiriman baru diblokir sampai counter kedaluwarsa (`429` pada endpoint request, `400 AUTH_VERIFICATION_EXPIRED` pada `/register`).
- Sebelum cooldown lewat, request resend ditolak `429` dan kredensial lama tetap berlaku sampai habis masa berlaku, kecuali batas global percobaan sudah habis (record dihapus dan kredensial lama tidak valid).

### 5.4 Fallback Email ke Log (Development Only)

Fallback ini adalah kenyamanan pengembangan, bukan jalur produksi.

**Kondisi aktif:**
- `APP_ENV=development` (atau setara).
- `VERIFICATION_LOG_FALLBACK=true` secara eksplisit.
- SMTP tidak terkonfigurasi, yaitu `SMTP_HOST` kosong. Kredensial boleh kosong untuk relay lokal yang dikonfigurasi lewat `SMTP_HOST`; jika host terisi, dianggap SMTP terkonfigurasi dan fallback tidak dipakai.
- Email verifikasi baru dibuat dan disimpan di Redis seperti normal; fallback hanya mengganti cara delivery.

**Produksi:**
- Jika `APP_ENV=production` dan `SMTP_HOST` kosong, aplikasi sebaiknya gagal saat startup. Jika tetap diizinkan berjalan, endpoint request mengembalikan `503 AUTH_EMAIL_DELIVERY_UNAVAILABLE` dan tidak menulis kredensial ke log.
- Jika `VERIFICATION_LOG_FALLBACK=true` di production, gagal saat startup. Jangan pernah mengandalkan fallback di production.

**Ketika fallback aktif:**
- Tulis ke stdout/stderr saja, dengan penanda jelas `DEV ONLY EMAIL VERIFICATION FALLBACK`.
- Sertakan request ID, token, OTP, dan TTL. Jangan sertakan email, `full_name`, password, atau URL magic link penuh.
- Gunakan format yang mudah disalin, misalnya:
  ```text
  WARN DEV ONLY EMAIL VERIFICATION FALLBACK request_id=<id> token=<token> otp=<otp> expires_in=900s
  ```
- Jangan kirim ke log collector/retensi jangka panjang di lingkungan development, atau pastikan log tersebut tidak diakses lebih luas dari perlu.
- Kembalikan `200 OK` seperti normal karena kredensial sudah dianggap "dikirim" ke log developer.

**Penting:**
- Fallback hanya untuk `SMTP_HOST` kosong. Bila SMTP terkonfigurasi tetapi pengiriman gagal, jangan fallback ke log; catat error, bersihkan record, dan kembalikan `503`.
- Jangan pernah mencatat kredensial pada jalur normal.
- Tambahkan tes bahwa fallback tidak aktif di production dan bahwa kredensial tidak muncul di log jalur normal.

---

## 6. Perubahan Endpoint Register

### 6.1 `POST /api/v1/auth/register`

- **Auth:** Publik, tetapi dilindungi `EmailVerificationMiddleware`.
- **Request Body:**
  ```json
  {
    "full_name": "Budi Santoso",
    "email": "budi@example.com",
    "password": "PasswordKuat123!",
    "verification_token": "token_magic_link",
    "otp": "042913"
  }
  ```
  Salah satu dari `verification_token` atau `otp` wajib diisi. Keduanya tidak boleh diisi sekaligus.
- **Middleware:** Validasi dan konsumsi kredensial sebelum handler. Kredensial tidak diteruskan ke service/business logic.
- **Handler:** Mempertahankan validasi FSD1:
  - `full_name`, `email`, `password` tidak kosong.
  - Password minimal 8 karakter.
  - Email dinormalkan konsisten dengan middleware (`TrimSpace` + `ToLower`).
  - Format email pada `/register` tidak perlu divalidasi ulang secara ketat karena kredensial hanya bisa diperoleh lewat endpoint yang memvalidasi format; normalisasi tetap wajib.
- **Service:**
  - Periksa email duplikat sebagai *fast path*.
  - Mulai transaksi database.
  - Hash password dengan bcrypt.
  - Insert user dengan `is_active = TRUE` dan `email_verified_at = NOW()`.
  - Insert log `REGISTER`/`SUCCESS` dalam transaksi yang sama, dengan `ip_address` dan `user_agent` bila tersedia.
  - Commit transaksi.
  - Bila insert menghasilkan duplicate-key (`ER_DUP_ENTRY`/MySQL 1062), rollback dan kembalikan `409 AUTH_EMAIL_ALREADY_EXISTS`. Pengecekan awal tidak boleh dianggap tunggal; constraint UNIQUE di database adalah sumber kebenaran untuk race condition.
  - Bila insert log atau operasi DB lain gagal, rollback dan kembalikan `500 INTERNAL_SERVER_ERROR`; jangan biarkan akun tersimpan tanpa log.
  - Response `201 Created` dengan `id`, `full_name`, dan email yang tersimpan (normalisasi email bisa mengubah casing input).
- **Response `201 Created`:**
  ```json
  {
    "success": true,
    "message": "Registrasi berhasil",
    "data": {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "full_name": "Budi Santoso",
      "email": "budi@example.com"
    }
  }
  ```
- **Error:**
  - `400 VALIDATION_ERROR` — payload invalid atau password < 8.
  - `400 AUTH_VERIFICATION_REQUIRED` — tidak ada token/OTP.
  - `400 AUTH_VERIFICATION_INVALID` — kredensial salah/format salah/kedua-duanya diisi.
  - `400 AUTH_VERIFICATION_EXPIRED` — tidak ada record, TTL habis, batas percobaan tercapai, atau global attempt budget habis.
  - `409 AUTH_EMAIL_ALREADY_EXISTS` — email sudah terdaftar, termasuk race condition duplicate-key.
  - `500 INTERNAL_SERVER_ERROR` — gagal Redis/DB/internal, termasuk rollback transaksi.

### 6.2 Catatan Konsekuensi Pemusnahan

Kredensial dikonsumsi di middleware sebelum pengecekan duplikat dan operasi DB. Jika `/register` gagal setelah kredensial dikonsumsi — email duplikat, rollback transaksi, atau error DB — kredensial sudah tidak valid dan pengguna harus meminta verifikasi baru. Ini dipilih agar pengecekan *single-use* tetap aman terhadap request concurrent.

Dengan transaksi, kegagalan log tidak lagi menghasilkan akun *orphan*: user insert dibatalkan. Namun kredensial tetap terpakai, sehingga pengguna tetap perlu verifikasi baru. Untuk email duplikat, akun sudah ada dan registrasi tidak akan berhasil; `409` diberikan dan kredensial terpaksa diganti bila pengguna mencoba lagi.

---

## 7. Spesifikasi Middleware

### 7.1 Posisi dan Pendaftaran

- Nama: `EmailVerificationMiddleware`.
- Berlaku hanya untuk `POST /api/v1/auth/register`.
- Bukan middleware global; endpoint auth lain tidak terdampak.
- Dijalankan setelah middleware global (CORS, dsb.) dan sebelum handler registrasi.
- Tidak memerlukan JWT dan tidak memerlukan Redis session yang ada.

### 7.2 Alur

1. Baca body dengan batas ukuran (misalnya 1 MB).
2. Parse JSON ke struktur minimal:
   ```go
   type registerVerificationInput struct {
       Email              string
       VerificationToken string `json:"verification_token"`
       OTP               string `json:"otp"`
   }
   ```
3. Jika JSON invalid → `400 VALIDATION_ERROR`.
4. Normalisasi email.
5. Tentukan kredensial:
   - Keduanya kosong setelah trim → `400 AUTH_VERIFICATION_REQUIRED`.
   - Keduanya terisi → `400 AUTH_VERIFICATION_INVALID`.
6. Validasi format:
   - OTP: tepat 6 digit ASCII.
   - Token: tidak kosong dan sesuai format base64url yang diharapkan.
   - Format salah → `400 AUTH_VERIFICATION_INVALID`.
7. Hitung HMAC-SHA256 hash untuk kredensial yang dipakai.
8. Panggil verifier Redis yang melakukan pengecekan dan pemusnahan atomik, termasuk pembaruan counter batas global percobaan (bagian 8.4).
9. Terapkan hasil:
   - `OK` → kembalikan body, panggil `next.ServeHTTP`.
   - `INVALID` → `400 AUTH_VERIFICATION_INVALID`.
   - `EXPIRED` / tidak ada key → `400 AUTH_VERIFICATION_EXPIRED`.
   - `EXHAUSTED` → hapus key, `400 AUTH_VERIFICATION_EXPIRED`.
   - Error Redis → `500 INTERNAL_SERVER_ERROR`.
10. Sebelum memanggil `next`, kembalikan body agar handler dapat membaca ulang:
    ```go
    r.Body = io.NopCloser(bytes.NewReader(rawBody))
    ```
11. Pada jalur normal, jangan log token/OTP. Email normalisasi boleh ditulis di log dengan tingkat yang aman; hasil dan alasan penolakan boleh dicatat tanpa kredensial. Satu-satunya pengecualian adalah fallback development pada 5.4, yang dikelola endpoint request email, bukan middleware ini, dan hanya boleh menulis kredensial dengan syarat development + flag eksplisit.

### 7.3 Keterbatasan & Kepatuhan Layer

- Middleware hanya berkontribusi pada **gate verifikasi**. Logika registrasi (duplikat, transaksi, hashing, insert, log) tetap di service.
- Middleware tidak boleh membuat perubahan di MySQL.
- Bila Redis gagal, request ditolak (`500`) — *fail closed*. Jangan ada jalur yang mengizinkan registrasi tanpa verifikasi.

---

## 8. Storage Redis

### 8.1 Key Design

| Purpose | Format Key | Type | Value / Fields | TTL |
| :--- | :--- | :--- | :--- | :--- |
| Record verifikasi email | `auth:verify:email:{normalizedEmail}` | Hash | `token_hash`, `otp_hash`, `attempts`, `created_at` | 900 detik |
| Cooldown resend | `auth:verify:cooldown:{normalizedEmail}` | String | `1` | 60 detik |
| Counter pengiriman per email | `auth:verify:requests:{normalizedEmail}` | String (counter) | `<count>` | 900 detik (fixed window) |
| Counter global attempt per email | `auth:verify:attempts:{normalizedEmail}` | String (counter) | `<count>` | 900 detik (fixed window) |
| Rate limit request per IP | `ratelimit:verify:ip:{ip}` | String (counter) | `<count>` | 900 detik |

- Email di key adalah email yang ternormalkan (`TrimSpace` + `ToLower`).
- Nilai record hanya hash, bukan token/OTP mentah.
- Hash menggunakan HMAC-SHA256 dengan `VERIFICATION_HASH_SECRET`; disimpan sebagai hex 64 karakter.
- `attempts` di record menyimpan jumlah percobaan gagal untuk record tersebut (0–5).
- Counter global attempt menyimpan total percobaan gagal per email lintas record/resend (0–10).
- Counter pengiriman menyimpan jumlah email verifikasi yang berhasil/akan dikirim per email dalam window 900 detik (0–5).
- Counter memakai fixed window: TTL diatur saat counter pertama dibuat dan tidak diperpanjang setiap increment.
- **Opsional hardening:** email di key bisa diganti HMAC-SHA256(email) dengan secret terpisah untuk mengurangi PII di Redis. Bila dipakai, semua key, tes, dan dokumentasi harus disesuaikan; ini bukan kewajiban fase 1.1.

### 8.2 Generasi & Hashing

- **Token:** 32 byte acak dari `crypto/rand`, di-encode base64url tanpa padding (43 karakter).
- **OTP:** angka 6 digit acak; `000000`–`999999` diperbolehkan. Simpan sebagai string, bukan angka, agar leading zero aman.
- **Hash:** HMAC-SHA256(nilai, secret) → hex. Gunakan perbandingan yang aman terhadap hash; karena pengecekan dilakukan di Redis Lua, gunakan perbandingan string di dalam script dengan catatan bahwa entropi token tinggi dan OTP dibatasi percobaan.
- Secret wajib; jika kosong, aplikasi gagal saat startup. Jangan ada fallback default.

### 8.3 TTL, Attempts, Resend, dan Batas Global

- TTL record verifikasi: 900 detik dari issuance/resend terakhir. Tidak ada perpanjangan saat percobaan gagal.
- **Per record:** maksimal 5 percobaan gagal. Bila mencapai batas, record dihapus dan hasil `EXHAUSTED`.
- **Global per email:** maksimal 10 percobaan gagal per 900 detik, bertahan lintas record dan resend. Bila mencapai batas, record dihapus dan pengiriman baru diblokir sampai counter kedaluwarsa.
- Resend:
  - overwrite `token_hash`, `otp_hash`, `attempts = 0`, `created_at` sekarang;
  - TTL record direset ke 900 detik;
  - cooldown email diatur 60 detik;
  - counter pengiriman per email bertambah; bila sudah 5, resend ditolak `429` dan record tidak diubah.
  - counter global attempt **tidak** direset.
- Kredensial lama tidak valid setelah resend berhasil karena record ditimpa.
- Bila global attempt budget habis, `/register` dengan record yang sudah dihapus mendapat `400 AUTH_VERIFICATION_EXPIRED`; endpoint request verifikasi mendapat `429` sampai counter 900 detik kedaluwarsa.
- Catatan availability: pihak lain yang mengetahui email dapat menghabiskan global attempt budget dan menunda verifikasi korban sampai window 900 detik selesai. Ini trade-off yang diterima untuk mencegah brute force; batas request per IP dan per email membatasi skala serangan, tetapi tidak sepenuhnya menghilangkan DoS tepat-sasaran.
- Counter pengiriman dan counter attempt memakai fixed window 900 detik; setelah kedaluwarsa, kuota berulang.

### 8.4 Atomicity dan Concurrent Requests

Gunakan Lua script (atau operasi atomik setara) untuk melakukan `HMGET` + perbandingan + update counter + `DEL` dalam satu operasi. Ini mencegah dua request `/register` paralel dengan kredensial yang sama sama-sama lulus pengecekan dan mencegah race pada counter.

Alur logis script:

1. Jika key record tidak ada → kembalikan `EXPIRED`.
2. Baca `token_hash`, `otp_hash`, dan `attempts` record.
3. Jika `attempts >= maxRecordAttempts` → `DEL` record, kembalikan `EXHAUSTED`.
4. Tentukan kecocokan:
   - kredensial token cocok dengan `token_hash`, atau
   - kredensial OTP cocok dengan `otp_hash`.
5. Bila cocok → `DEL` record, kembalikan `OK`. Counter global attempt tidak ditambah.
6. Bila tidak cocok:
   - increment counter global attempt atomik;
   - jika hasil global `>= maxGlobalAttempts` → `DEL` record, kembalikan `EXHAUSTED`;
   - increment `attempts` record;
   - jika hasil record `>= maxRecordAttempts` → `DEL` record, kembalikan `EXHAUSTED`;
   - jika belum → kembalikan `INVALID`.

Karena record dihapus setelah `OK`, hanya satu request yang bisa memakai kredensial. Request paralel lain akan mendapat `EXPIRED` atau `INVALID` tergantung titik waktu. Counter diupdate dalam script yang sama agar increment tidak race.

Untuk endpoint request email, cooldown, counter pengiriman per email, dan counter IP perlu dicek/diupdate secara atomik (misalnya Lua atau `SET NX`/transaksi Redis) agar request paralel tidak melewati batas. Bila pengiriman gagal, batalkan reservasi counter pengiriman per email.

### 8.5 Kasus Edge

- **Key tidak ada:** mencakup email yang belum pernah meminta verifikasi, record sudah habis, atau kredensial sudah dipakai. Semua mendapat `AUTH_VERIFICATION_EXPIRED`.
- **Email berbeda dengan kredensial:** key diambil berdasarkan email di body; bila tidak ada record untuk email tersebut, hasilnya `EXPIRED`. Tidak ada kebocoran apakah record ada di email lain.
- **Token dan OTP sama-sama diisi:** middleware menolak `INVALID` sebelum menghitung hash.
- **Redis kehilangan data:** record verifikasi dan counter hilang; pengguna perlu meminta verifikasi ulang dan kuota batas berulang. Ini dianggap dapat diterima.
- **Body tidak valid JSON:** middleware mengembalikan `VALIDATION_ERROR`; handler tidak dijalankan.
- **Batas pengiriman per email tercapai:** endpoint request mengembalikan `429`; tidak ada kredensial baru.
- **Global attempt budget habis:** record dihapus; `/register` → `400 AUTH_VERIFICATION_EXPIRED`; request verifikasi baru → `429` sampai window 900 detik selesai.
- **Counter kedaluwarsa:** fixed window 900 detik berakhir; batas dan kuota berulang.

---

## 9. Perubahan Skema Database

### 9.1 `users.email_verified_at`

```sql
ALTER TABLE users
ADD COLUMN email_verified_at TIMESTAMP NULL DEFAULT NULL AFTER is_active;
```

- Akun baru dibuat melalui `/register` setelah verifikasi diisi `email_verified_at = NOW()`.
- `is_active` tetap `TRUE`.
- Baris lama dapat bernilai `NULL`; tidak ada migrasi data untuk akun legacy pada fase ini.
- Login tidak diblokir berdasarkan `email_verified_at` pada fase ini, karena seluruh akun baru melalui alur ini sudah terverifikasi. Perubahan keputusan login untuk akun legacy adalah topik terpisah.

### 9.2 `auth_logs.action`

Tambahkan nilai enum:

```sql
ALTER TABLE auth_logs
MODIFY COLUMN action ENUM(
    'REGISTER',
    'LOGIN',
    'LOGOUT',
    'REFRESH_TOKEN',
    'FORGOT_PASSWORD',
    'RESET_PASSWORD',
    'CHANGE_PASSWORD',
    'EMAIL_VERIFICATION'
) NOT NULL;
```

- Saat meminta verifikasi, buat log `EMAIL_VERIFICATION` dengan:
  - `user_id = NULL`,
  - `status = SUCCESS` bila email berhasil dikirim, atau `FAILED` bila pengiriman gagal,
  - `ip_address` dan `user_agent` dari request.
  - Bila fallback development digunakan, log `EMAIL_VERIFICATION`/`SUCCESS` boleh ditulis dengan catatan fallback; kredensial tetap tidak disimpan di `auth_logs`.
- Saat registrasi berhasil, log `REGISTER`/`SUCCESS` seperti FSD1, dalam transaksi yang sama dengan insert user. Disarankan `ip_address` dan `user_agent` diisi pada log ini (perbaikan perilaku existing).
- Log tidak boleh memuat token/OTP atau password.

### 9.3 Migrasi

- Tambahkan migrasi baru, misalnya `000003_add_email_verified_at.up.sql/.down.sql` dan `000004_add_email_verification_action.up.sql/.down.sql`, atau gabungkan menjadi satu migrasi fitur.
- `down` harus mengembalikan skema semula (drop kolom, hapus nilai enum).
- Pastikan migrasi dijalankan sebelum aplikasi menerima request, sesuai pola FSD1.
- Tidak ada tabel baru.

### 9.4 Transaksi Registrasi

- `INSERT INTO users` dan `INSERT INTO auth_logs` dijalankan dalam satu transaksi database.
- Duplicate-key pada insert user → rollback dan `409 AUTH_EMAIL_ALREADY_EXISTS`.
- Error pada insert log atau operasi lain → rollback dan `500 INTERNAL_SERVER_ERROR`.
- Pengecekan duplikat awal di service bersifat *fast path*; bukan pengganti constraint UNIQUE.

---

## 10. Kode Error

| HTTP Status | `error_code` | Keterangan |
| :--- | :--- | :--- |
| `400` | `AUTH_VERIFICATION_REQUIRED` | Tidak ada `verification_token` maupun `otp` |
| `400` | `AUTH_VERIFICATION_INVALID` | Kredensial salah, format salah, atau token/OTP kedua-duanya diisi |
| `400` | `AUTH_VERIFICATION_EXPIRED` | Tidak ada record, TTL 15 menit habis, batas percobaan record/global tercapai, atau global attempt budget habis |
| `429` | `AUTH_TOO_MANY_REQUESTS` | Cooldown resend 60 detik, batas pengiriman per email, batas global request, atau limit IP (kode existing) |
| `503` | `AUTH_EMAIL_DELIVERY_UNAVAILABLE` | SMTP tidak terkonfigurasi tanpa fallback, atau pengiriman email gagal; record verifikasi dibersihkan |
| `500` | `INTERNAL_SERVER_ERROR` | Redis/DB/transaksi/gagal internal |

Catatan:

- `AUTH_VERIFICATION_EXPIRED` dipakai juga untuk key yang tidak ada, karena Redis tidak membedakan "belum pernah diminta", "habis", dan "sudah dipakai" setelah key dihapus.
- `503` hanya untuk endpoint request email. `/register` tidak mengirim email dan tidak mengembalikan `503` delivery.
- Pada kesalahan validasi input (misalnya email format salah pada endpoint request), gunakan `VALIDATION_ERROR` seperti FSD1.
- Pesan error ramah pengguna, tetapi tidak menyebutkan apakah email terdaftar atau tidak.

---

## 11. Konfigurasi

Tambahkan variabel berikut (dan perbarui `.env.example` saat implementasi):

| Variabel | Contoh | Keterangan |
| :--- | :--- | :--- |
| `VERIFICATION_TTL` | `15m` | Masa berlaku record verifikasi; default 900 detik |
| `VERIFICATION_RESEND_COOLDOWN_SECONDS` | `60` | Cooldown resend per email |
| `VERIFICATION_MAX_ATTEMPTS` | `5` | Maksimal percobaan gagal per record |
| `VERIFICATION_GLOBAL_ATTEMPT_BUDGET` | `10` | Maksimal percobaan gagal per email per 900 detik, lintas resend |
| `VERIFICATION_EMAIL_MAX_REQUESTS` | `5` | Maksimal pengiriman per email per 900 detik |
| `VERIFICATION_HASH_SECRET` | `<random 32+ bytes>` | Secret HMAC untuk hash token/OTP; wajib, tanpa default |
| `VERIFICATION_IP_MAX_REQUESTS` | `20` | Maksimal request verifikasi per IP per 900 detik |
| `VERIFICATION_IP_WINDOW_MINUTES` | `15` | Jendela rate limit per IP |
| `VERIFICATION_DELIVERY_TIMEOUT_SECONDS` | `10` | Timeout pengiriman email verifikasi |
| `VERIFICATION_LOG_FALLBACK` | `false` | Hanya development; wajib eksplisit; gagal start di production |

`FRONTEND_URL` dan `APP_ENV` sudah ada di FSD1/`docker-compose`/konfigurasi existing dan dipakai untuk magic link serta pengembangan.

Aturan:
- Secret di-generate dengan aman (misalnya `openssl rand -hex 32`) dan tidak di-commit.
- Jika `VERIFICATION_HASH_SECRET` kosong, aplikasi gagal start — jangan gunakan secret default.
- Jika `APP_ENV=production` dan `SMTP_HOST` kosong, gagal start (atau jalankan dengan endpoint `503` dan alert, tanpa fallback log).
- Jika `APP_ENV=production` dan `VERIFICATION_LOG_FALLBACK=true`, gagal start.
- Jika SMTP terkonfigurasi tetapi pengiriman gagal, jangan fallback ke log; kembalikan `503` dan bersihkan record.
- Tidak menambah library pihak ketiga; gunakan package stdlib (`crypto/rand`, `crypto/hmac`, `crypto/sha256`, `encoding/base64`) dan `go-redis` yang sudah ada.

---

## 12. Keamanan & Kebutuhan Non-Fungsional

1. **Binding ke email:** kredensial hanya berlaku untuk email yang sama dengan yang disimpan di key. Token/OTP untuk email A tidak bisa dipakai untuk email B.
2. **Single-use:** record dihapus saat verifikasi berhasil; percobaan concurrent dicegah dengan operasi atomik.
3. **Entropi:** token 256-bit; OTP 6 digit (~20 bit) sehingga harus dibatasi percobaan (5 per record, 10 global per email per 900 detik) dan batas pengiriman.
4. **Penyimpanan & log:** jangan simpan token/OTP mentah di Redis; simpan HMAC-SHA256. Pada jalur normal, jangan log kredensial. Pengecualian hanya fallback development pada 5.4, dengan syarat `APP_ENV=development`, flag eksplisit, dan `SMTP_HOST` kosong; production tidak boleh fallback.
5. **TTL:** 15 menit, tanpa sliding. Resend mereset TTL record dan invalidasi kredensial lama, tetapi tidak mereset global attempt budget.
6. **Anti-enumerasi:** endpoint request tidak mengecek database dan mengembalikan response generik yang sama.
7. **Fail closed:** Redis tidak tersedia → `/register` tidak dapat dilanjutkan. SMTP tidak tersedia di production tanpa fallback → request email `503`, bukan kegagalan terbuka.
8. **Magic link leakage:** token di URL bisa muncul di log/proxy/referrer. Terapkan `Referrer-Policy: no-referrer` di halaman frontend, hindari pencatatan URL penuh, dan jadikan token single-use dengan TTL singkat.
9. **Rate limiting:** cooldown 60 detik/email, maksimal 5 pengiriman/email/900 detik, maksimal 20 request/IP/900 detik, 5 gagal/record, dan 10 gagal global/email/900 detik. Pertimbangkan trusted proxy saat membaca `X-Forwarded-For` (existing `clientIP` perlu dievaluasi di deployment).
10. **Email delivery:** verifikasi dikirim sinkron dengan timeout; respons `200` hanya bila terkirim (atau fallback development), sedangkan gagal → `503` dan record dibersihkan. Fallback log hanya development. Jangan jadikan respons API bergantung pada pengiriman *best-effort* untuk endpoint ini.
11. **Data di Redis:** key memuat email, sehingga akses Redis harus terkendali dan Redis tidak boleh diuji ke lingkungan publik tanpa proteksi. Enkripsi at-rest/disallow external exposure sesuai kebijakan existing. Pertimbangkan hashing email di key sebagai hardening opsional.
12. **Performa:** target operasi Redis untuk verifikasi di bawah 5 ms; baca body dibatasi ukurannya; timeout email mencegah request menggantung.
13. **Reliability:** bila Redis restart dan kehilangan data, verifikasi dan counter hilang; pengguna minta ulang dan kuota berulang. Tidak ada mekanisme recovery tambahan pada fase ini.
14. **Operasional development:** lebih suka Mailpit/Mailtrap untuk menangkap email; fallback log hanya bila SMTP tidak terkonfigurasi dan hanya di development. Pastikan log development tidak dianggap kanal delivery produksi.

---

## 13. Sequence Diagrams

### 13.1 Request Verifikasi

```mermaid
sequenceDiagram
    participant C as Client
    participant API as Auth API
    participant R as Redis
    participant SMTP as Email Server

    C->>API: POST /email-verification/request {email}
    API->>API: Validasi & normalisasi email, cek cooldown + batas pengiriman/IP
    alt Cooldown / batas terlampaui
        API-->>C: 429 AUTH_TOO_MANY_REQUESTS
    else Boleh proses
        API->>API: Generate token 32 byte & OTP 6 digit
        API->>API: HMAC-SHA256 token & OTP
        API->>R: Simpan record verifikasi (TTL 900s, attempts 0)
        API->>R: Set cooldown (TTL 60s) dan counter pengiriman/IP
        API->>SMTP: Kirim email sinkron dengan timeout
        alt SMTP tidak terkonfigurasi + fallback development
            API-->>SMTP/stdout: Log token/OTP (DEV ONLY)
            API-->>C: 200 OK pesan generik
        else Pengiriman berhasil
            API-->>C: 200 OK pesan generik
        else Pengiriman gagal / tanpa fallback
            API->>R: Hapus record, cooldown, dan batalkan reservasi counter
            API-->>C: 503 AUTH_EMAIL_DELIVERY_UNAVAILABLE
        end
    end
```

### 13.2 Registrasi dengan Kredensial

```mermaid
sequenceDiagram
    participant C as Client
    participant API as Auth API
    participant M as EmailVerificationMiddleware
    participant R as Redis
    participant DB as MySQL
    participant S as Auth Service

    C->>API: POST /register {full_name, email, password, verification_token | otp}
    API->>M: Middleware validasi
    M->>M: Parse body, normalisasi email, pilih satu kredensial
    M->>R: Lua: cek hash + attempts record/global + DEL atomik
    alt Invalid / Expired / Exhausted
        R-->>M: status error
        M-->>C: 400 AUTH_VERIFICATION_INVALID / EXPIRED
    else Valid
        R-->>M: OK, record dihapus
        M->>M: Restore body
        M->>API: Lanjut ke handler
        API->>S: Register(full_name, email, password)
        S->>DB: Cek email duplikat (fast path)
        S->>DB: Mulai transaksi
        alt Email sudah ada / duplicate-key
            S->>DB: Rollback
            S-->>API: 409 AUTH_EMAIL_ALREADY_EXISTS
            API-->>C: 409
        else Email baru
            S->>DB: bcrypt hash + INSERT user (email_verified_at = NOW)
            S->>DB: INSERT auth_logs REGISTER SUCCESS
            alt Log/DB error
                S->>DB: Rollback
                S-->>API: 500 INTERNAL_SERVER_ERROR
                API-->>C: 500
            else Sukses
                S->>DB: Commit
                S-->>API: RegisterResponse
                API-->>C: 201 Created
            end
        end
    end
```

---

## 14. Acceptance Criteria & Skenario Uji

| ID | Skenario | Hasil yang Diharapkan |
| :--- | :--- | :--- |
| AC-01 | Request verifikasi email valid | `200`; key verifikasi ada dengan TTL 900; email terkirim berisi link dan OTP |
| AC-02 | Resend di dalam 60 detik | `429 AUTH_TOO_MANY_REQUESTS`; kredensial lama tetap ada |
| AC-03 | Resend setelah cooldown | Key baru, token/OTP lama invalid, `attempts` record reset, TTL 900; counter global attempt tidak direset |
| AC-04 | `/register` dengan `verification_token` valid | `201`; user terbuat; `email_verified_at` terisi; key verifikasi terhapus |
| AC-05 | `/register` dengan `otp` valid | `201`; user terbuat; key verifikasi terhapus (token dan OTP tidak dapat dipakai lagi) |
| AC-06 | `/register` tanpa kredensial | `400 AUTH_VERIFICATION_REQUIRED`; handler tidak dijalankan |
| AC-07 | `/register` dengan token dan OTP sekaligus | `400 AUTH_VERIFICATION_INVALID` |
| AC-08 | `/register` dengan token/OTP salah | `400 AUTH_VERIFICATION_INVALID`; `attempts` record dan global attempt bertambah |
| AC-09 | 5 gagal pada satu record atau 10 gagal global per 900 detik | Record dihapus; `/register` berikutnya `400 AUTH_VERIFICATION_EXPIRED`; request verifikasi baru `429` bila global habis |
| AC-10 | TTL 15 menit lewat | `400 AUTH_VERIFICATION_EXPIRED` |
| AC-11 | Token email A dipakai dengan email B | `400 AUTH_VERIFICATION_EXPIRED` (tidak ada key untuk email B) |
| AC-12 | Dua request `/register` paralel dengan kredensial sama | Hanya satu `201`; request lain `400` (expired/invalid) |
| AC-13 | Redis tidak tersedia | `500 INTERNAL_SERVER_ERROR`; registrasi ditolak |
| AC-14 | Email dengan spasi/uppercase berbeda pada request dan register | Ditanggap sama setelah normalisasi; verifikasi berhasil |
| AC-15 | Request verifikasi dengan email format invalid | `400 VALIDATION_ERROR` |
| AC-16 | Email sudah terdaftar, lalu `/register` dengan kredensial valid | Middleware mengonsumsi kredensial, handler rollback/duplicate → `409 AUTH_EMAIL_ALREADY_EXISTS` |
| AC-17 | Jalur normal tidak memuat kredensial di log | Log tidak memuat token/OTP; fallback hanya pada kondisi development + flag + SMTP kosong |
| AC-18 | SMTP tidak terkonfigurasi, development + fallback aktif | `200`; kredensial muncul di log development; Redis record ada; email tidak dikirim |
| AC-19 | SMTP tidak terkonfigurasi, production/tanpa fallback | `503 AUTH_EMAIL_DELIVERY_UNAVAILABLE`; record/cooldown dibersihkan; kredensial tidak di-log |
| AC-20 | SMTP terkonfigurasi tetapi pengiriman gagal | `503`; record/cooldown dibersihkan; kredensial tidak di-log sebagai fallback |
| AC-21 | Dua request `/register` paralel dengan kredensial berbeda untuk email yang sama (mis. dua verification email) | Satu `201`, satu `409`; tidak ada `500` akibat race duplicate-key |
| AC-22 | Insert audit log gagal setelah insert user | Transaksi rollback; `500`; tidak ada akun *orphan* |
| AC-23 | Keenam pengiriman untuk satu email dalam 900 detik | `429 AUTH_TOO_MANY_REQUESTS`; record tidak diubah |
| AC-24 | Global attempt budget 10 per 900 detik tercapai | Record dihapus; `/register` → `400 EXPIRED`; request verifikasi baru → `429` sampai window selesai |
| AC-25 | Fallback log aktif di production | Aplikasi gagal start atau request `503`; kredensial tidak di-log |
| AC-26 | Limit IP 20 per 900 detik tercapai | `429 AUTH_TOO_MANY_REQUESTS` |
| AC-27 | Counter 900 detik kedaluwarsa | Kuota pengiriman/attempt berulang sesuai batas |

---

## 15. Catatan Implementasi (Untuk Tahap Depan, Bukan Bagian Ini)

Area yang akan berubah saat implementasi:

- Middleware baru di `internal/middleware` (parse body, normalisasi, pemanggil verifier, restore body).
- Repositori/verifier Redis baru untuk key verifikasi, cooldown, rate limit, counter global, dan script atomik.
- Util generasi/hash token/OTP.
- Template/pengiriman email untuk verifikasi dengan pengiriman sinkron, timeout, dan fallback development.
- Peta fallback SMTP/log, validasi startup `APP_ENV`/`SMTP_HOST`/`VERIFICATION_LOG_FALLBACK`.
- Pemasangan middleware pada route `/register`.
- DTO `RegisterRequest` dan/atau parser body untuk kredensial.
- Migrasi MySQL untuk `email_verified_at` dan enum `auth_logs`.
- Transaksi database + pemetaan duplicate-key pada service registrasi.
- Counter/resend cap pada endpoint request verifikasi.
- Perbarui `.env.example`, README, dan `FSD.md` bila perlu konsistensi.
- Untuk development, pertimbangkan menambahkan Mailpit/Mailtrap sebagai mail catcher.

Tidak ada perubahan library pihak ketiga yang disepakati; gunakan stdlib dan dependency existing.

---

## 16. Asumsi & Pertanyaan Terbuka

1. Kredensial dikirim sebagai field body `verification_token` atau `otp`, bukan header. Bila Anda lebih suka header (misalnya `X-Verification-Token` / `X-OTP`), bagian 6.1 dan 7.2 perlu disesuaikan.
2. Token dan OTP dikirim dalam satu email; keduanya saling menginvalidasi saat satu dipakai.
3. Klik magic link tidak langsung mengonsumsi token; frontend harus meneruskannya ke `/register`. Ini mengikuti permintaan bahwa kredensial dikirim bersama `/register`.
4. Email di-normalkan dengan `TrimSpace` + `ToLower` (termasuk local part; ini penyederhanaan yang diterima untuk layanan ini).
5. Kredensial dikonsumsi sebelum cek duplikat/DB; bila `/register` gagal sesudah itu, pengguna perlu verifikasi ulang. Transaksi mencegah akun *orphan*, tetapi tidak mengembalikan kredensial.
6. Batas default: 5 gagal per record, 10 gagal global per email per 900 detik, 5 pengiriman per email per 900 detik, cooldown 60 detik, dan 20 request per IP per 900 detik.
7. Nama endpoint request verifikasi adalah `POST /api/v1/auth/email-verification/request`. Bila Anda ingin nama lain (misalnya `/verify-email/send`), dokumen ini perlu disesuaikan.
8. Tidak ada endpoint verifikasi terpisah; `/register` adalah satu-satunya titik konsumsi kredensial.
9. Penambahan `users.email_verified_at` dan enum `EMAIL_VERIFICATION` dianggap diperlukan untuk audit/keterbukaan status. Bila dianggap tidak perlu, bagian 9 dapat dihapus.
10. Email verifikasi dikirim sinkron dengan timeout; respons `200` hanya bila terkirim (atau fallback development), sedangkan kegagalan tanpa fallback menghasilkan `503` dan record dibersihkan. Ini berbeda dari pola asynchronous FSD1 untuk endpoint lain, dengan alasan kepastian delivery pada endpoint verifikasi.
11. Fallback log hanya berlaku di development dengan `APP_ENV=development`, `VERIFICATION_LOG_FALLBACK=true`, dan `SMTP_HOST` kosong. Di production, aplikasi sebaiknya gagal start atau mengembalikan `503`; kredensial tidak boleh di-log.
12. Counter memakai fixed window 900 detik. Global attempt budget tidak direset oleh resend; bila habis, pengguna menunggu window berakhir atau memakai email lain. Ini trade-off antara mencegah brute force dan kenyamanan pengguna, serta mencakup risiko DoS tepat-sasaran oleh pihak yang mengetahui email.
