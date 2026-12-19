# Setup

## Prerequisites
- Go 1.22+
- Docker & Docker Compose
- Git

## Quick Start (Docker)
```bash
# 1. Copy env template
cp .env.example .env
# Edit .env with your secrets (JWT secrets, SMTP, DB passwords)

# 2. Start services
docker compose up -d

# 3. App runs auto-migration on startup, then listens on :8080
```

## Environment Variables (`.env.example`)
| Group | Key | Example |
|-------|-----|---------|
| App | `APP_ENV` | `development` |
| App | `APP_PORT` | `8080` |
| App | `FRONTEND_URL` | `http://localhost:3000` |
| App | `CORS_ALLOWED_ORIGINS` | `http://localhost:3000` |
| MySQL | `DB_HOST` | `mysql` |
| MySQL | `DB_PORT` | `3306` |
| MySQL | `DB_ROOT_PASSWORD` | `root_password` |
| MySQL | `DB_USER` | `auth_user` |
| MySQL | `DB_PASSWORD` | `secret_password` |
| MySQL | `DB_NAME` | `auth_db` |
| Redis | `REDIS_HOST` | `redis` |
| Redis | `REDIS_PORT` | `6379` |
| JWT | `JWT_ACCESS_SECRET` | `<strong random>` |
| JWT | `JWT_REFRESH_SECRET` | `<strong random>` |
| SMTP | `SMTP_HOST` | `sandbox.smtp.mailtrap.io` |
| SMTP | `SMTP_PORT` | `2525` |
| SMTP | `SMTP_USER` | `your_smtp_user` |
| SMTP | `SMTP_PASSWORD` | `your_smtp_password` |
| SMTP | `SMTP_FROM` | `"Auth Service <no-reply@domain.com>"` |
| Verification | `VERIFICATION_TTL` | `15m` |
| Verification | `VERIFICATION_HASH_SECRET` | `<strong random>` |
| Verification | `VERIFICATION_LOG_FALLBACK` | `false` |

> `VERIFICATION_HASH_SECRET` is mandatory — app won't start without it.
> Production requires `SMTP_HOST`; `VERIFICATION_LOG_FALLBACK=true` is blocked in production.

## Local Dev Email
For verification/reset emails during development, use **Mailpit** (SMTP at `localhost:1025`, UI at `localhost:8025`) or **Mailtrap**.  
Set `SMTP_HOST=localhost` `SMTP_PORT=1025` and leave user/password empty.

## Build & Test
```bash
go mod tidy
go build ./...
go vet ./...
go test ./...
```

## Phases
See [[Phases]].
