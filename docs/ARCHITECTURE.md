# InfraAtlas — System Architecture & Contracts

## 1. High-Level Architecture
- **Runtime:** Single Go 1.25+ binary με `embed.FS` για τα static frontend assets.
- **Database:** Pure-Go SQLite (`modernc.org/sqlite`) με versioned schema migrations κατά την εκκίνηση.
- **Routing & Subpath Strategy:**
  - Το Go server διαβάζει `BASE_PATH` (normalized: χωρίς trailing slash, π.χ. `""` ή `"/infraatlas"`).
  - Ένα κεντρικό prefix middleware/stripper αφαιρεί το `BASE_PATH` πριν δρομολογήσει στο `http.ServeMux`.
  - Κατά το σερβίρισμα του `index.html`, ο server εγχέει `<meta name="base-path" content="{{.BasePath}}">` (ή `window.__BASE_PATH__`).
  - Το frontend helper `apiUrl(path)` συνθέτει όλα τα αιτήματα ως `${window.__BASE_PATH__}${path}`.
  - Το session cookie ορίζεται με `Path: basePathOrSlash` (π.χ. `/` ή `/infraatlas`).

## 2. Directory Structure (Target Refactoring)
```text
InfraAtlas/
├── cmd/infraatlas/
│   └── main.go                 # Entrypoint, config loading, graceful shutdown
├── internal/
│   ├── config/config.go        # Env vars (PORT, BASE_PATH, DB_PATH, BACKUP_*)
│   ├── database/
│   │   ├── db.go               # SQLite connection, pragmas (WAL, FK), migrations
│   │   └── migrations.go       # Embedded SQL schema migrations
│   ├── models/models.go        # Domain structs & DTOs
│   ├── handlers/
│   │   ├── middleware.go       # BasePath, Auth, Security headers, Logging
│   │   ├── auth.go             # Login, Logout, Setup, Profile
│   │   ├── clusters.go         # Cluster CRUD & resource aggregation
│   │   ├── vms.go              # VM CRUD & filtering
│   │   ├── dns.go              # DNS CRUD & BIND zone import
│   │   ├── csv_io.go           # Canonical CSV Export & Smart Import (Canonical + Legacy)
│   │   ├── backups.go          # Manual backup trigger, list, download
│   │   └── health.go           # /health endpoint & health status API
│   └── services/
│       ├── backup_worker.go    # Scheduled VACUUM INTO & retention cleanup
│       └── health_checker.go   # Concurrent TCP/HTTP/DNS probe worker
├── static/
│   ├── index.html
│   ├── style.css
│   └── js/
│       ├── api.js              # BasePath-aware fetch wrapper
│       ├── app.js              # State & view router
│       └── components.js       # Modals, tables, charts
├── docs/
│   ├── SPEC.md
│   ├── ARCHITECTURE.md
│   └── TICKETS.md
├── AGENTS.md
├── Dockerfile
└── docker-compose.yml
