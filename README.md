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
│   ├── middleware/             # Auth (JWT + Redis), CORS
│   ├── model/                  # DTOs, response structs, error codes
│   ├── repository/             # MySQL & Redis access
│   ├── service/                # Auth business logic, async email
│   └── utils/                  # bcrypt, JWT, response helpers
├── migrations/                 # SQL migration files
├── Dockerfile
├── docker-compose.yml
├── .env.example
├── .gitignore
├── FSD.md
├── AGENTS.md
└── README.md
```

## API Endpoints

Base path: `/api/v1/auth` (except `GET /health`)

| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| POST | `/register` | Public | Register a new user |
| POST | `/login` | Public (rate limited 5x/15m) | Login & get token pair |
| POST | `/refresh` | Public | Rotate access & refresh token |
| POST | `/logout` | Bearer JWT + Redis | Revoke access & refresh token |
| GET | `/me` | Bearer JWT + Redis | Get current user |
| POST | `/forgot-password` | Public (rate limited 3x/1h) | Request password reset (async email) |
| POST | `/reset-password` | Public | Reset password using token |
| POST | `/change-password` | Bearer JWT + Redis | Change password (verify old password) |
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
