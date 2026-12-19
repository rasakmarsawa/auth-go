# Phases

Development roadmap per `AGENTS.md`. All work is committed to branch `dev` (never `main`).

## Completed

| Phase | Name | Commit |
|-------|------|--------|
| 1 | Project Setup, Docker & Config | `feat(phase-1): setup project structure, docker, and env config` |
| 2 | Database (MySQL), Redis & Migration | `feat(phase-2): implement mysql, redis connections and database migrations` |
| 3 | Utils (JWT, Bcrypt, Redis Token Store, Response Helpers) | `feat(phase-3): implement jwt, bcrypt, redis store, and response helpers` |
| 4 | Core Auth API (Register, Login, Refresh, Logout, Me) | `feat(phase-4): implement register, login, refresh, logout, and auth middleware` |
| 5 | Password Management & Email Service | `feat(phase-5): implement forgot password, reset password, change password, and async smtp` |
| 6 | Operational Polish, Health Check & Final Verification | `feat(phase-6): add health check, cors, audit logs, graceful shutdown, and readme` |
| FSD2 | Email Verification Gate for Registration | `feat(fsd-2): implement email verification gate for registration` |

## Phase Rules (AGENTS.md)
- One phase per commit/push
- Branch `dev` only (no direct commits to `main`)
- `go mod tidy` + `go build ./...` + `go test ./...` must pass before push
- No `git add .` blindly; stage relevant files selectively
- No secrets in commits (`.env` is gitignored)
