# API Endpoints

Base path: `/api/v1/auth` (except `GET /health`)

## Auth
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| POST | `/register` | Public + verification gate | Create user (requires `verification_token` or `otp`) |
| POST | `/login` | Public (5×/15m per IP+email) | Get access + refresh token |
| POST | `/refresh` | Public | Rotate token pair |
| POST | `/logout` | Bearer JWT + Redis | Revoke access + refresh token |
| GET | `/me` | Bearer JWT + Redis | Current user |

## Password
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| POST | `/forgot-password` | Public (3×/1h per IP) | Async reset email (anti-enumeration) |
| POST | `/reset-password` | Public | Reset via token (global logout) |
| POST | `/change-password` | Bearer JWT + Redis | Change with old password verify |

## Verification (FSD2)
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| POST | `/email-verification/request` | Public (cooldown 60s/email) | Send magic link + OTP (sync) |

## System
| Method | Endpoint | Auth | Description |
|--------|----------|------|-------------|
| GET | `/health` | Public | MySQL + Redis health |

## Standard Response

**Success:**
```json
{
  "success": true,
  "message": "...",
  "data": {}
}
```

**Error:**
```json
{
  "success": false,
  "message": "...",
  "error_code": "KODE_ERROR"
}
```

## OpenAPI Spec
View the full machine-readable spec: [[../../docs/openapi.yaml|openapi.yaml]]

Load it in [Swagger UI](https://swagger.io/tools/swagger-ui/) or paste into [Swagger Editor](https://editor.swagger.io/).
