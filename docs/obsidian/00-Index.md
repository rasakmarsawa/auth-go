# Auth Service — Documentation Index

This folder contains Obsidian-compatible markdown notes for the **auth-go** Authentication Service project. Open the `docs/obsidian/` folder as an Obsidian vault (or add it to an existing vault) to use linked notes, graph view, and backlinks.

## Project
- [[Architecture]]
- [[Setup]]
- [[API-Endpoints]]
- [[Phases]]

## Source Docs
- [[../../FSD.md|FSD.md v2.0]] — Functional Specification (primary)
- [[../../FSD2.md|FSD2.md v1.1]] — Email Verification Gate (addendum)
- [[../../AGENTS.md|AGENTS.md]] — AI agent guardrails & roadmap

## Quick Facts
- **Base URL:** `http://localhost:8080`
- **Auth prefix:** `/api/v1/auth`
- **Auth scheme:** Bearer JWT (HS256), Redis whitelist
- **Database:** MySQL 8.0 (`users`, `auth_logs`)
- **Cache/Store:** Redis 7.x (tokens, rate limits, verification)
- **OpenAPI spec:** [[../../docs/openapi.yaml|openapi.yaml]] (Swagger UI compatible)
