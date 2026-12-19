# Functional Specification Document (FSD)
**Nama Dokumen:** Authentication Service API Backend  
**Versi:** 2.0 (Production-Ready)  
**Tech Stack:** Go (Golang), MySQL, Redis, Docker & Docker Compose  
**Tipe Layanan:** RESTful API Backend  

---

## 1. Gambaran Umum (Overview)
Authentication Service adalah layanan backend mandiri yang menangani manajemen identitas dan akses pengguna. Layanan ini menyediakan fitur pendaftaran (register), masuk (login), keluar (logout), pembaruan sesi (refresh token), ubah kata sandi (change password), serta pemulihan kata sandi (forgot password).

Sistem menggunakan mekanisme otorisasi berbasis **Bearer JWT (JSON Web Token)** yang dikombinasikan dengan **Redis** sebagai *in-memory token store* untuk mendukung pencabutan token (*revocation/logout*), manajemen sesi *multi-device*, dan *rate limiting*. Seluruh layanan dan dependensinya diorkestrasi menggunakan **Docker Container**.

---

## 2. Arsitektur & Spesifikasi Teknologi
* **Bahasa Pemrograman:** Go (Golang) 1.22+ (direkomendasikan menggunakan framework ringan seperti `Fiber`, `Gin`, atau `Chi`).
* **Database Utama:** MySQL 8.0 (menyimpan data permanen pengguna dan log aktivitas autentikasi).
* **Session / Token Store:** Redis 7.x (menyimpan *whitelist* Access Token & Refresh Token yang aktif, token reset password, dan data *rate limiting*).
* **Password Hashing:** `bcrypt` (cost factor minimal 10) atau `argon2id`.
* **Mekanisme Autentikasi:** JWT (algoritma HS256 atau RS256).
* **Database Migration:** `golang-migrate` atau `goose` (dijalankan otomatis saat aplikasi *startup* atau melalui *entrypoint script*).
* **Email Delivery:** SMTP standar (Mailtrap untuk *development*, SendGrid/AWS SES untuk *production*).
* **Containerization:** Docker & Docker Compose.

### Kebijakan Token & Sesi
| Jenis Token | Masa Berlaku (TTL) | Lokasi Penyimpanan | Keterangan |
| :--- | :--- | :--- | :--- |
| **Access Token** | **15 menit** | Client (Header) & Redis | Digunakan di header `Authorization: Bearer <token>` untuk mengakses endpoint terproteksi. |
| **Refresh Token** | **1 jam** | Client (Body/Cookie) & Redis | Digunakan untuk mendapatkan pasangan Access Token & Refresh Token baru tanpa login ulang. |
| **Reset Password Token** | **15 menit** | Redis | Token acak (UUID / crypto-rand) sekali pakai untuk mereset kata sandi. |

### Aturan Bisnis (Business Rules)
* **Validasi Token Ganda:** Setiap JWT menyertakan `jti` (JWT ID) unik. Saat request masuk ke endpoint terproteksi, middleware akan memvalidasi *signature* JWT **dan** mengecek keberadaan `jti` tersebut di Redis.
* **Multi-Device Session:** Pengguna diizinkan login dari beberapa perangkat secara bersamaan (HP, laptop, dll.). Setiap sesi memiliki `jti` unik sendiri di Redis.
* **Token Revocation:** Saat user melakukan *logout*, kedua token (`access_jti` dan `refresh_jti`) langsung dihapus dari Redis sehingga tidak dapat digunakan lagi meskipun belum kedaluwarsa secara waktu.
* **Global Logout on Password Reset:** Saat user berhasil melakukan *reset password*, seluruh sesi aktif (Access & Refresh Token) milik user tersebut di Redis akan dihapus agar seluruh perangkat wajib login ulang.

---

## 3. Skema Database (MySQL)

### Tabel `users`
Menyimpan data akun pengguna.
```sql
CREATE TABLE users (
    id CHAR(36) PRIMARY KEY, -- UUID v4
    full_name VARCHAR(100) NOT NULL,
    email VARCHAR(150) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);
```

### Tabel `auth_logs` (Audit Trail)
```sql
CREATE TABLE auth_logs (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id CHAR(36) NULL,
    action ENUM('REGISTER', 'LOGIN', 'LOGOUT', 'REFRESH_TOKEN', 'FORGOT_PASSWORD', 'RESET_PASSWORD', 'CHANGE_PASSWORD') NOT NULL,
    ip_address VARCHAR(45),
    user_agent VARCHAR(255),
    status ENUM('SUCCESS', 'FAILED') NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL
);
```

### Manajemen Migrasi Database
* File migrasi disimpan pada direktori `/migrations` (misalnya `000001_create_users_table.up.sql` dan `000001_create_users_table.down.sql`).
* Saat container `app` berjalan setelah MySQL siap, aplikasi menjalankan migrasi otomatis menggunakan `golang-migrate` sebelum membuka *listener* HTTP.

---

## 4. Struktur Penyimpanan Redis (Key-Value Design)

| Purpose | Format Key | Value | TTL |
| :--- | :--- | :--- | :--- |
| **Access Token** | `auth:access:<user_id>:<jti>` | `active` (atau metadata device) | 15 menit (`900s`) |
| **Refresh Token** | `auth:refresh:<user_id>:<jti>` | `active` | 1 jam (`3600s`) |
| **Reset Password** | `auth:reset:<reset_token>` | `<user_id>` | 15 menit (`900s`) |
| **Rate Limit Login** | `ratelimit:login:<ip>:<email>` | `<count>` | 15 menit (`900s`) |
| **Rate Limit Forgot** | `ratelimit:forgot:<ip>` | `<count>` | 1 jam (`3600s`) |

---

## 5. Spesifikasi API Endpoints

**Base URL:** `/api/v1/auth`  
**Content-Type:** `application/json`

### Format Standar Response
**Sukses:**
```json
{
  "success": true,
  "message": "Deskripsi singkat",
  "data": {}
}
```
**Error:**
```json
{
  "success": false,
  "message": "Pesan error yang ramah pengguna",
  "error_code": "KODE_ERROR"
}
```

### Daftar Kode Error (`error_code`)
| HTTP Status | `error_code` | Keterangan |
| :--- | :--- | :--- |
| `400` | `VALIDATION_ERROR` | Payload tidak valid (misal format email salah, password < 8 karakter). |
| `400` | `AUTH_RESET_TOKEN_INVALID` | Token reset password salah, kedaluwarsa, atau sudah dipakai. |
| `400` | `AUTH_OLD_PASSWORD_MISMATCH` | Password lama yang dimasukkan tidak sesuai saat *change password*. |
| `401` | `AUTH_INVALID_CREDENTIALS` | Email atau password salah saat login. |
| `401` | `AUTH_TOKEN_MISSING` | Header `Authorization: Bearer <token>` tidak ditemukan. |
| `401` | `AUTH_TOKEN_EXPIRED` | Access token atau refresh token sudah kedaluwarsa. |
| `401` | `AUTH_TOKEN_REVOKED` | Token valid secara signature JWT, tetapi tidak ada di Redis (sudah logout). |
| `401` | `AUTH_TOKEN_INVALID` | Format atau signature token tidak valid. |
| `409` | `AUTH_EMAIL_ALREADY_EXISTS` | Email sudah terdaftar saat registrasi. |
| `429` | `AUTH_TOO_MANY_REQUESTS` | Melebihi batas *rate limit* percobaan request. |
| `500` | `INTERNAL_SERVER_ERROR` | Terjadi kesalahan pada server atau koneksi database/Redis. |

---

### 5.1. Register (`POST /register`)
* **Auth:** Publik
* **Request Body:**
  ```json
  {
    "full_name": "Budi Santoso",
    "email": "budi@example.com",
    "password": "PasswordKuat123!"
  }
  ```
* **Response `201 Created`:**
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

### 5.2. Login (`POST /login`)
* **Auth:** Publik
* **Rate Limit:** Maksimal 5 percobaan gagal per 15 menit per kombinasi IP & email.
* **Request Body:**
  ```json
  {
    "email": "budi@example.com",
    "password": "PasswordKuat123!"
  }
  ```
* **Response `200 OK`:**
  ```json
  {
    "success": true,
    "message": "Login berhasil",
    "data": {
      "access_token": "eyJhbG...",
      "refresh_token": "eyJhbG...",
      "token_type": "Bearer",
      "expires_in": 900
    }
  }
  ```

### 5.3. Refresh Token (`POST /refresh`)
Menukar Refresh Token valid dengan pasangan Access Token & Refresh Token baru (*token rotation*).
* **Auth:** Publik (memerlukan `refresh_token` di body)
* **Request Body:**
  ```json
  {
    "refresh_token": "eyJhbG..."
  }
  ```
* **Response `200 OK`:**
  ```json
  {
    "success": true,
    "message": "Token berhasil diperbarui",
    "data": {
      "access_token": "eyJhbG...",
      "refresh_token": "eyJhbG...",
      "token_type": "Bearer",
      "expires_in": 900
    }
  }
  ```

### 5.4. Logout (`POST /logout`)
Mencabut Access Token & Refresh Token dari Redis.
* **Auth:** Wajib (`Authorization: Bearer <access_token>`)
* **Request Body:**
  ```json
  {
    "refresh_token": "eyJhbG..."
  }
  ```
* **Response `200 OK`:**
  ```json
  {
    "success": true,
    "message": "Logout berhasil"
  }
  ```

### 5.5. Forgot Password (`POST /forgot-password`)
Meminta token reset kata sandi.
* **Auth:** Publik
* **Rate Limit:** Maksimal 3 request per 1 jam per IP.
* **Request Body:**
  ```json
  {
    "email": "budi@example.com"
  }
  ```
* **Mekanisme Pengiriman Email:**
  * Pengiriman email dilakukan secara *asynchronous* menggunakan **goroutine** agar waktu respons API tetap cepat.
  * Format tautan yang dikirim ke email: `<FRONTEND_URL>/reset-password?token=<reset_token>`.
  * *Anti User-Enumeration:* Selalu kembalikan response sukses yang sama meskipun email tidak terdaftar di database.
* **Response `200 OK`:**
  ```json
  {
    "success": true,
    "message": "Jika email terdaftar, instruksi reset password telah dikirim."
  }
  ```

### 5.6. Reset Password (`POST /reset-password`)
* **Auth:** Publik
* **Request Body:**
  ```json
  {
    "reset_token": "abc123def456...",
    "new_password": "PasswordBaru123!"
  }
  ```
* **Alur:** Validasi token di Redis -> Update password di MySQL -> Hapus token reset -> Hapus seluruh sesi aktif user di Redis.
* **Response `200 OK`:**
  ```json
  {
    "success": true,
    "message": "Password berhasil diubah. Silakan login kembali."
  }
  ```

### 5.7. Change Password (`POST /change-password`)
Untuk pengguna yang sedang login dan ingin mengganti kata sandi dengan memverifikasi kata sandi lama.
* **Auth:** Wajib (`Authorization: Bearer <access_token>`)
* **Request Body:**
  ```json
  {
    "old_password": "PasswordLama123!",
    "new_password": "PasswordBaru123!"
  }
  ```
* **Response `200 OK`:**
  ```json
  {
    "success": true,
    "message": "Password berhasil diperbarui."
  }
  ```

### 5.8. Get Current User (`GET /me`)
* **Auth:** Wajib (`Authorization: Bearer <access_token>`)
* **Response `200 OK`:**
  ```json
  {
    "success": true,
    "message": "Data pengguna ditemukan",
    "data": {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "full_name": "Budi Santoso",
      "email": "budi@example.com"
    }
  }
  ```

### 5.9. Health Check (`GET /health`)
Endpoint operasional di luar prefix auth untuk memantau kesiapan layanan dan dependensi.
* **Auth:** Publik
* **Response `200 OK`:**
  ```json
  {
    "status": "ok",
    "services": {
      "mysql": "connected",
      "redis": "connected"
    }
  }
  ```

---

## 6. Sequence Diagrams

### 6.1. Validasi Request Terproteksi (JWT + Redis)
```mermaid
sequenceDiagram
    participant C as Client
    participant API as Auth API (Middleware)
    participant R as Redis

    C->>API: GET /api/v1/auth/me (Bearer <access_token>)
    API->>API: Verifikasi Signature & Expiry JWT
    alt JWT Invalid / Expired
        API-->>C: 401 Unauthorized (AUTH_TOKEN_INVALID / EXPIRED)
    else JWT Valid
        API->>R: GET auth:access:<user_id>:<jti>
        alt Key Tidak Ditemukan
            API-->>C: 401 Unauthorized (AUTH_TOKEN_REVOKED)
        else Key Ditemukan
            API-->>C: 200 OK (Data Pengguna)
        end
    end
```

### 6.2. Refresh Token Rotation
```mermaid
sequenceDiagram
    participant C as Client
    participant API as Auth API
    participant R as Redis

    C->>API: POST /api/v1/auth/refresh {refresh_token}
    API->>API: Verifikasi Signature & Expiry Refresh JWT
    API->>R: GET auth:refresh:<user_id>:<old_jti>
    alt Tidak Valid / Tidak Ada
        API-->>C: 401 Unauthorized (AUTH_TOKEN_REVOKED)
    else Valid
        API->>R: DEL auth:refresh:<user_id>:<old_jti>
        API->>API: Generate Access JWT Baru (15m) & Refresh JWT Baru (1h)
        API->>R: SET auth:access:<user_id>:<new_access_jti> (TTL 15m)
        API->>R: SET auth:refresh:<user_id>:<new_refresh_jti> (TTL 1h)
        API-->>C: 200 OK {access_token, refresh_token}
    end
```

### 6.3. Forgot Password & Reset Password
```mermaid
sequenceDiagram
    participant C as Client
    participant API as Auth API
    participant DB as MySQL
    participant R as Redis
    participant SMTP as Email Server

    C->>API: POST /forgot-password {email}
    API->>DB: SELECT id FROM users WHERE email = ?
    alt Email Ditemukan
        API->>R: SET auth:reset:<token> = <user_id> (TTL 15m)
        API-->>SMTP: (Async Goroutine) Kirim Email Reset Link
    end
    API-->>C: 200 OK (Pesan generik aman)

    C->>API: POST /reset-password {reset_token, new_password}
    API->>R: GET auth:reset:<token>
    alt Token Valid
        API->>DB: UPDATE users SET password_hash = ? WHERE id = ?
        API->>R: DEL auth:reset:<token>
        API->>R: DEL semua auth:*:<user_id>:*
        API-->>C: 200 OK (Password berhasil diubah)
    else Token Invalid
        API-->>C: 400 Bad Request (AUTH_RESET_TOKEN_INVALID)
    end
```

---

## 7. Spesifikasi Docker & Environment Configuration

### `Dockerfile` (Multi-stage build)
```dockerfile
FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o auth-service ./cmd/main.go

FROM alpine:latest
WORKDIR /root/
COPY --from=builder /app/auth-service .
COPY --from=builder /app/migrations ./migrations
EXPOSE 8080
CMD ["./auth-service"]
```

### `docker-compose.yml`
```yaml
version: '3.8'

services:
  app:
    build: .
    container_name: auth_api
    restart: unless-stopped
    ports:
      - "8080:8080"
    env_file:
      - .env
    depends_on:
      mysql:
        condition: service_healthy
      redis:
        condition: service_healthy
    networks:
      - auth_network

  mysql:
    image: mysql:8.0
    container_name: auth_mysql
    restart: unless-stopped
    environment:
      MYSQL_ROOT_PASSWORD: ${DB_ROOT_PASSWORD}
      MYSQL_DATABASE: ${DB_NAME}
      MYSQL_USER: ${DB_USER}
      MYSQL_PASSWORD: ${DB_PASSWORD}
    ports:
      - "3306:3306"
    volumes:
      - mysql_data:/var/lib/mysql
    healthcheck:
      test: ["CMD", "mysqladmin", "ping", "-h", "localhost"]
      interval: 10s
      timeout: 5s
      retries: 5
    networks:
      - auth_network

  redis:
    image: redis:7-alpine
    container_name: auth_redis
    restart: unless-stopped
    ports:
      - "6379:6379"
    volumes:
      - redis_data:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 10s
      timeout: 5s
      retries: 5
    networks:
      - auth_network

volumes:
  mysql_data:
  redis_data:

networks:
  auth_network:
    driver: bridge
```

### Contoh File `.env.example`
```env
# Application
APP_ENV=development
APP_PORT=8080
FRONTEND_URL=http://localhost:3000
CORS_ALLOWED_ORIGINS=http://localhost:3000,https://app.domain.com

# Database (MySQL)
DB_HOST=mysql
DB_PORT=3306
DB_ROOT_PASSWORD=root_password
DB_USER=auth_user
DB_PASSWORD=secret_password
DB_NAME=auth_db

# Redis
REDIS_HOST=redis
REDIS_PORT=6379
REDIS_PASSWORD=

# JWT
JWT_ACCESS_SECRET=replace_with_strong_random_access_secret
JWT_REFRESH_SECRET=replace_with_strong_random_refresh_secret
JWT_ACCESS_TTL=15m
JWT_REFRESH_TTL=60m

# Rate Limiting
LOGIN_MAX_ATTEMPTS=5
LOGIN_WINDOW_MINUTES=15
FORGOT_MAX_ATTEMPTS=3
FORGOT_WINDOW_MINUTES=60

# SMTP (Email)
SMTP_HOST=sandbox.smtp.mailtrap.io
SMTP_PORT=2525
SMTP_USER=your_smtp_user
SMTP_PASSWORD=your_smtp_password
SMTP_FROM="Auth Service <no-reply@domain.com>"
```

---

## 8. Kebutuhan Non-Fungsional (Non-Functional Requirements)
1. **Keamanan:**
   * Gunakan secret key berbeda untuk Access Token dan Refresh Token.
   * Terapkan kebijakan **CORS** yang ketat sesuai daftar `CORS_ALLOWED_ORIGINS`.
   * Password tidak boleh pernah dicatat dalam log aplikasi maupun dikembalikan dalam response API.
2. **Performa:**
   * Validasi token melalui Redis ditargetkan memiliki latensi di bawah **5 ms**.
3. **Reliability:**
   * Container `app` hanya dijalankan setelah container `mysql` dan `redis` berstatus `healthy`.
   * Sediakan *graceful shutdown* pada server Golang agar request yang sedang berjalan selesai sebelum container dimatikan.