---

### 3. `docs/TICKETS.md`

```markdown
# InfraAtlas v2.0 — Implementation Tickets

## TICKET-01: Modular Project Structure, Config & SQLite Migrations
- **Scope:** Αναδιοργάνωση του κώδικα σε `cmd/` και `internal/` packages. Εισαγωγή `config.go` (`PORT`, `BASE_PATH`, `DB_PATH`, `BACKUP_INTERVAL_HOURS`, `BACKUP_RETENTION_COUNT`). Υλοποίηση versioned SQLite migrations (με αυτόματη αναβάθμιση υπάρχουσας `dashboard.db` χωρίς απώλεια δεδομένων) και ενεργοποίηση `WAL` mode + `busy_timeout`.
- **QA:** Unit tests για migration από v1 schema σε v2 schema.

## TICKET-02: Dual-Mode Hosting (`BASE_PATH` Subpath & Subdomain Support)
- **Scope:** Middleware αφαίρεσης `BASE_PATH`, δυναμικό injection του `window.__BASE_PATH__` στο `index.html`, προσαρμογή `Path` στα session cookies, και refactoring όλων των `fetch()` calls στο frontend ώστε να χρησιμοποιούν το `apiUrl()` helper.
- **QA:** Integration tests με `httptest` τόσο με `BASE_PATH=""` όσο και με `BASE_PATH="/infraatlas"`.

## TICKET-03: Canonical Round-Trip CSV Export & Smart Import
- **Scope:** Ενιαίο CSV module (`internal/handlers/csv_io.go`). Το export παράγει UTF-8 CSV με header row (συμπεριλαμβανομένου του `cluster`). Το import αναγνωρίζει αυτόματα είτε το canonical header format είτε το legacy section-header format (`ΕΕΛΛΑΚ-systems.ods.csv`), εκτελεί transactional upsert και επιστρέφει αναλυτικό report.
- **QA:** Round-trip test: Export VMs -> Clear DB -> Import exported CSV -> Verify 100% ταύτιση πεδίων.

## TICKET-04: Automated SQLite Backups & Settings Management
- **Scope:** Background worker (`backup_worker.go`) που εκτελεί `VACUUM INTO` ανά `BACKUP_INTERVAL_HOURS` και διατηρεί τα τελευταία `BACKUP_RETENTION_COUNT` αρχεία. Endpoints για listing, manual backup trigger και download.
- **QA:** Test δημιουργίας backup εν ώρα ταυτόχρονων writes στη βάση και έλεγχος `PRAGMA integrity_check` + retention cleanup.

## TICKET-05: Active Health Checker (VMs & DNS)
- **Scope:** Concurrent worker (`health_checker.go`) με worker pool (max 10 goroutines) και αυστηρά timeouts (3s) που ελέγχει ενεργά VMs (HTTP/HTTPS ή TCP port) και DNS records. Ενημέρωση UI με status badges (`UP`/`DOWN`) και manual "Check Now" button.
- **QA:** Unit tests με local `httptest.Server` (up/down/timeout scenarios).

## TICKET-06: UI Polish, Branding Unification & Docker Portability Hardening
- **Scope:** Διόρθωση sidebar branding από "VM Nexus" σε "InfraAtlas", μετονομασία "Ρυθμίσεις Φόρμας" σε "Ρυθμίσεις", προσθήκη Backup & Health Check controls στο UI. Βελτίωση `Dockerfile` (multi-stage, `su-exec`/entrypoint permission handling για `/app/data`) και `docker-compose.yml` με graceful shutdown.
- **QA:** Docker build & container startup test σε κενό directory χωρίς προϋπάρχον `./data`.
