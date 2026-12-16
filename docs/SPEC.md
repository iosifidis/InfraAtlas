# InfraAtlas — Functional & Technical Specification (v2.0 Refactor)

## 1. Overview & Goals
Το **InfraAtlas** είναι μια αυτοτελής (single-binary Go + embedded SPA + SQLite) εφαρμογή καταγραφής και ελέγχου υποδομών (Clusters, Virtual Machines, DNS Records). Στόχος του refactoring v2.0 είναι η πλήρης φορητότητα (subdomain & subpath hosting, απρόσκοπτη μεταφορά Docker), η αξιοπιστία δεδομένων (round-trip CSV, automated SQLite backups) και η προσθήκη active health checks.

## 2. User Roles
- **Administrator (Single Admin):** Πλήρης πρόσβαση σε Dashboard, Clusters, VMs, DNS, Reports, Imports/Exports, Backups και Ρυθμίσεις.

## 3. Core Functional Requirements

### FR-01: Dual-Mode Hosting (Subdomain & Subpath Support)
- Η εφαρμογή πρέπει να λειτουργεί χωρίς αλλαγή κώδικα τόσο σε root domain (`https://infraatlas.example.com/`) όσο και σε subpath (`https://example.com/infraatlas/`).
- Η ρύθμιση γίνεται μέσω environment variable `BASE_PATH` (default: `""`, π.χ. `"/infraatlas"`).
- Όλα τα frontend assets, API `fetch()` calls, redirects και session cookies προσαρμόζονται δυναμικά στο `BASE_PATH`.

### FR-02: Portable Docker Deployment & SQLite Safety
- Η μεταφορά του φακέλου του project (`docker-compose.yml` + `./data/`) σε νέο VM πρέπει να εκκινεί χωρίς permission errors (`SQLITE_READONLY` / `attempt to write a readonly database`).
- Η SQLite λειτουργεί σε `WAL` mode με `busy_timeout` και ασφαλές shutdown (`db.Close()` σε `SIGTERM`/`SIGINT`) ώστε να μην αφήνει ασύγχρονα `.wal`/`.shm` αρχεία κατά τη μεταφορά.
- Ενεργοποίηση `PUID`/`PGID` (ή explicit entrypoint ownership fix στον φάκελο `/app/data`) και external Docker network `web` για άμεση σύνδεση με Caddy.

### FR-03: Round-Trip CSV Export & Import
- **Canonical CSV Schema:** Ενιαίο σχήμα στηλών για εξαγωγή και εισαγωγή (περιλαμβάνοντας στήλη `Cluster`).
- Το αρχείο που εξάγεται από το **Αναφορές & Έλεγχος -> Εξαγωγή CSV** πρέπει να μπορεί να εισαχθεί αυτούσιο μέσω **Bulk Import** (σε νέο ή υπάρχον instance) με idempotent upsert logic (ενημέρωση υπαρχόντων VMs βάσει ονόματος+cluster, δημιουργία νέων).
- Διατήρηση συμβατότητας (backwards-compatible parser) με το legacy format `ΕΕΛΛΑΚ-systems.ods.csv` (section-based cluster headers).
- Σαφές summary response μετά το import: `created`, `updated`, `skipped`, και αναλυτική λίστα `errors` ανά γραμμή.

### FR-04: Automated SQLite Backups & Download
- Προγραμματισμένο αυτόματο backup της SQLite βάσης μέσω `VACUUM INTO` (atomic, safe εν ώρα λειτουργίας) στον φάκελο `/app/data/backups/`.
- Ρυθμιζόμενο schedule (`BACKUP_INTERVAL_HOURS`, default `24`) και retention policy (`BACKUP_RETENTION_COUNT`, default `7` τελευταία αντίγραφα).
- Χειροκίνητο trigger ("Backup Τώρα") και δυνατότητα λήψης (download) του `.db` backup μέσα από τις Ρυθμίσεις.

### FR-05: Active Health Checks (VMs & DNS)
- Background worker σε Go που ελέγχει περιοδικά (configurable interval, π.χ. κάθε 5 λεπτά) την προσβασιμότητα των ενεργών VMs (`In Use = true`):
  - **TCP / HTTP(S) Probe:** Έλεγχος HTTP/HTTPS αν υπάρχει URL (status code 2xx/3xx/401/403 = UP), αλλιώς TCP connect check (π.χ. ports 22, 80, 443 ή custom `health_port` ανά VM).
  - **DNS Resolution Check:** Επαλήθευση ότι τα A/CNAME records επιλύονται στην αναμενόμενη IP.
- Αποθήκευση `last_check_at`, `health_status` (`up`, `down`, `unknown`), και `latency_ms`.
- Οπτική ένδειξη (status badge) στη λίστα VMs και μετρητής στο Dashboard.

### FR-06: UI Consistency & Observability
- Ενοποίηση branding σε **InfraAtlas** (αντικατάσταση υπολειμμάτων "VM Nexus" στο sidebar) και μετονομασία "Ρυθμίσεις Φόρμας" σε **Ρυθμίσεις**.
- Προσθήκη public/internal `GET /health` endpoint για παρακολούθηση από Uptime Kuma.

## 4. Acceptance Criteria
1. Με `BASE_PATH=/infraatlas` πίσω από Caddy (`handle_path` ή `handle`), login, CRUD λειτουργίες και static assets λειτουργούν χωρίς 404.
2. Αντιγραφή του project σε νέο VM και εκτέλεση `docker compose up -d` δουλεύει με την πρώτη χωρίς manual `chown`.
3. Export CSV από VM A -> Import CSV σε VM B μεταφέρει 100% των VMs και Clusters χωρίς απώλεια πεδίων.
4. Το automated backup παράγει έγκυρο SQLite αρχείο που περνά `PRAGMA integrity_check;`.
5. Όλα τα Go packages διαθέτουν unit/integration tests (`go test ./...` passes).
