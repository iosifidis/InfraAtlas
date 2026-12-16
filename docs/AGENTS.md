# AGENTS.md — Workspace Rules for InfraAtlas

## Project Identity
- **Name:** InfraAtlas
- **Language:** Go 1.25+ (Backend) / Vanilla ES6+ JS, HTML5, CSS3 (Frontend)
- **Database:** SQLite (`modernc.org/sqlite` — strictly CGO-free)
- **UI Language:** Greek (Ελληνικά) for all user-facing labels, messages, and alerts.

## Strict Engineering Rules
1. **No External Heavy Frameworks:** Do NOT introduce React, Vue, Tailwind, or heavy Go web frameworks. Keep the Go standard library `net/http` and Vanilla JS/CSS.
2. **Subpath Safety:** NEVER hardcode leading slashes in frontend `fetch('/api/...')` or asset paths. Always use the `apiUrl('/api/...')` helper so `BASE_PATH` works in both root and subpath deployments.
3. **Database Migrations & Safety:**
   - Never alter existing tables destructively. Add new columns/tables via sequential steps in `internal/database/migrations.go`.
   - Always use parameterized SQL queries (`?`). Never concatenate user input into SQL strings.
   - Always use `VACUUM INTO` for SQLite backups — never copy `.db` files directly via `io.Copy` while connections are open.
4. **Error Handling & Security:**
   - Never expose raw internal errors or stack traces in HTTP JSON responses. Log details server-side via `log/slog` and return clean Greek/English error messages with proper HTTP status codes.
   - Protect all `/api/*` routes (except `/api/auth/login` and `/api/auth/status`) with the session auth middleware.
   - Validate path parameters on backup downloads (`filepath.Base`) to prevent path traversal (`../`).
5. **Testing Mandate:**
   - Every ticket MUST include `_test.go` unit/integration tests.
   - Before marking any task complete, run `go vet ./...` and `go test -race ./...` and verify zero failures.
