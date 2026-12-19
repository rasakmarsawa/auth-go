# Architecture

## Overview
Authentication Service — standalone backend for identity and access management.

## Tech Stack
| Layer | Technology |
|-------|-----------|
| Language | Go 1.22+ |
| HTTP Framework | chi / chi-middleware |
| Database | MySQL 8.0 |
| Token Store / Rate Limit | Redis 7.x |
| Password Hashing | bcrypt (cost ≥ 10) |
| JWT | HS256 (access 15m, refresh 1h) |
| Email | SMTP (sync for verification, async for reset) |
| Container | Docker & Docker Compose |

## Directory Structure
```
.
├── cmd/main.go              # Entry point, DI, graceful shutdown
├── internal/
│   ├── config/              # Env config + startup validation
│   ├── handler/             # HTTP handlers (auth, health)
│   ├── middleware/          # CORS, auth (JWT+Redis), email verification gate
│   ├── model/               # DTOs, response structs, error codes
│   ├── repository/          # MySQL + Redis access (queries only here)
│   ├── service/             # Business logic, async/sync email
│   └── utils/               # bcrypt, JWT, HMAC verification, response helpers
├── migrations/              # SQL migrations (000001-000004)
├── docs/                    # OpenAPI spec + Obsidian notes
├── Dockerfile
├── docker-compose.yml
└── .env.example
```

## Layering Rules (AGENTS.md)
- **No business logic in `internal/handler/`** — handlers only validate request & format response.
- **No SQL/Redis outside `internal/repository/`** — all data access lives in repository.

## Token & Session Policy
| Token | TTL | Storage | Purpose |
|-------|-----|---------|---------|
| Access Token | 15 min | Client + Redis (`auth:access:<uid>:<jti>`) | Protected endpoint access |
| Refresh Token | 1 hour | Client + Redis (`auth:refresh:<uid>:<jti>`) | Token rotation |
| Reset Token | 15 min | Redis (`auth:reset:<token>`) | Password reset |
| Verification Record | 15 min | Redis (`auth:verify:email:<email>`) | Email verification gate (FSD2) |

## Redis Key Patterns
- `auth:access:<user_id>:<jti>` — active access token (900s)
- `auth:refresh:<user_id>:<jti>` — active refresh token (3600s)
- `auth:reset:<reset_token>` → `<user_id>` (900s)
- `ratelimit:login:<ip>:<email>` — login attempts (900s)
- `ratelimit:forgot:<ip>` — forgot password attempts (3600s)
- `auth:verify:email:<email>` — verification record hash (900s)
- `auth:verify:cooldown:<email>` — resend cooldown (60s)
- `auth:verify:requests:<email>` — send counter (900s)
- `auth:verify:attempts:<email>` — global fail budget (900s)
- `ratelimit:verify:ip:<ip>` — IP request counter (900s)

## Error Codes
| HTTP | error_code | Meaning |
|------|-----------|---------|
| 400 | VALIDATION_ERROR | Invalid payload |
| 400 | AUTH_VERIFICATION_REQUIRED | No token/OTP on /register |
| 400 | AUTH_VERIFICATION_INVALID | Bad/format/dual credential |
| 400 | AUTH_VERIFICATION_EXPIRED | Missing/TTL/budget exhausted |
| 400 | AUTH_RESET_TOKEN_INVALID | Bad/expired/used reset token |
| 400 | AUTH_OLD_PASSWORD_MISMATCH | Wrong old password |
| 401 | AUTH_INVALID_CREDENTIALS | Bad email/password |
| 401 | AUTH_TOKEN_MISSING | No Bearer header |
| 401 | AUTH_TOKEN_EXPIRED | JWT expired |
| 401 | AUTH_TOKEN_REVOKED | Not in Redis (logged out) |
| 401 | AUTH_TOKEN_INVALID | Bad signature/format |
| 409 | AUTH_EMAIL_ALREADY_EXISTS | Duplicate email |
| 429 | AUTH_TOO_MANY_REQUESTS | Rate limit exceeded |
| 503 | AUTH_EMAIL_DELIVERY_UNAVAILABLE | SMTP failed / not configured |
| 500 | INTERNAL_SERVER_ERROR | Server/DB/Redis error |

## Security
- Separate JWT secrets for access vs refresh
- CORS restricted to `CORS_ALLOWED_ORIGINS`
- Passwords never logged or returned
- Single-use verification credentials (consumed atomically via Lua)
- Fail-closed: Redis down → /register rejected (500)
