# auth-go

Authentication Service API Backend built with Go, MySQL, Redis, and Docker.

## Tech Stack

* **Language:** Go 1.22+
* **Database:** MySQL 8.0
* **Token Store / Rate Limiting:** Redis 7.x
* **Password Hashing:** bcrypt
* **Authentication:** JWT (HS256)
* **Containerization:** Docker & Docker Compose

## Project Structure

```
.
├── cmd/
│   └── main.go                 # Entry point, dependency init, graceful shutdown
├── internal/
│   ├── config/                 # Environment configuration
│   ├── handler/                # HTTP handlers (auth, health)
│   ├── middleware/             # Auth (JWT + Redis), CORS, email verification gate
│   ├── model/                  # DTOs, response structs, error codes
│   ├── repository/             # MySQL & Redis access
│   ├── service/                # Auth business logic, async/sync email
│   └── utils/                  # bcrypt, JWT, HMAC verification, response helpers
├── migrations/                 # SQL migration files
├── docs/
│   ├── openapi.yaml            # OpenAPI 3.0 spec (Swagger UI compatible)
│   └── obsidian/               # Obsidian-compatible markdown notes
│       ├── 00-Index.md
│       ├── Architecture.md
│       ├── API-Endpoints.md
│       ├── Setup.md
│       └── Phases.md
├── Dockerfile
├── docker-compose.yml
├── .env.example
├── .gitignore
├── FSD.md
├── FSD2.md                     # Email Verification Gate addendum
├── AGENTS.md
└── README.md
```

## API Documentation

### OpenAPI / Swagger UI
The full machine-readable API spec is at `docs/openapi.yaml` (OpenAPI 3.0).  
Use it with **Swagger UI**:
- Paste into [Swagger Editor](https://editor.swagger.io/)
- Or serve locally with Swagger UI pointing at `docs/openapi.yaml`

> Note: Swagger UI is not embedded in the Go binary. Adding `swaggo` Go dependencies requires explicit approval per `AGENTS.md` rule #3 (no new third-party libraries without permission).

### Obsidian Notes
Obsidian-compatible markdown notes live in `docs/obsidian/`. Open that folder as an Obsidian vault (or add it to an existing vault) for linked notes, graph view, and backlinks:
- `00-Index.md` — index
- `Architecture.md` — tech stack, layering, token policy
- `API-Endpoints.md` — endpoint reference
- `Setup.md` — local dev setup
- `Phases.md` — development roadmap

## API Endpoints

Base path: `/api/v1/auth` (except `GET /health`)

| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| POST | `/register` | Public + verification gate | Register a new user (requires `verification_token` or `otp`) |
| POST | `/login` | Public (rate limited 5x/15m) | Login & get token pair |
| POST | `/refresh` | Public | Rotate access & refresh token |
| POST | `/logout` | Bearer JWT + Redis | Revoke access & refresh token |
| GET | `/me` | Bearer JWT + Redis | Get current user |
| POST | `/forgot-password` | Public (rate limited 3x/1h) | Request password reset (async email) |
| POST | `/reset-password` | Public | Reset password using token |
| POST | `/change-password` | Bearer JWT + Redis | Change password (verify old password) |
| POST | `/email-verification/request` | Public (cooldown 60s/email) | Request email verification: magic link + OTP (sync) |
| GET | `/health` | Public | Health check (MySQL & Redis) |

## Standard Response

Success:
```json
{
  "success": true,
  "message": "...",
  "data": {}
}
```

Error:
```json
{
  "success": false,
  "message": "...",
  "error_code": "KODE_ERROR"
}
```

## Setup

1. Copy `.env.example` to `.env` and fill in secrets.
2. Run `docker compose up -d` to start MySQL, Redis, and the app.
3. The app runs auto-migration on startup, then listens on port 8080.

## Development Phases

See `AGENTS.md` for the phased roadmap and guardrails.

## License

Internal use.
