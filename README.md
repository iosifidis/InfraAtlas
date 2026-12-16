# InfraAtlas

**InfraAtlas** είναι μια σύγχρονη, ελαφριά και αυτοτελής εφαρμογή (Single Binary Go + Embedded SPA + SQLite) για την ολοκληρωμένη καταγραφή, διαχείριση, παρακολούθηση και έλεγχο Υποδομών (Clusters), Εικονικών Μηχανών (Virtual Machines), Λογισμικού και Εγγραφών DNS (A & CNAME).

Αναπτύχθηκε σε **Go** για μέγιστη απόδοση και χαμηλή κατανάλωση πόρων, σε συνδυασμό με ένα **Glassmorphic Dark UI** σχεδιασμένο σε Vanilla CSS και JavaScript ES Modules.

---

## 🚀 Χαρακτηριστικά (Features)

### 1. 📊 Επισκόπηση, Γραφήματα & Dashboard
- **Δυναμικοί Μετρητές & Υγεία Υποδομής**: Προβολή συνολικών Clusters, VMs, ενεργών VMs, Monitored, Σημαντικών και ζωντανής κατάστασης **Online / Offline** με κουμπί άμεσου ελέγχου (*Έλεγχος Υγείας Τώρα*).
- **Γραφήματα Κατανομής**: Οπτικοποίηση κατανομής Λειτουργικών Συστημάτων (OS Donut Chart) και ετοιμότητας υποδομής (Σε Χρήση, Monitored, Ansible, Docker, VPN, Σημαντικά).
- **Υπολογισμός Συνολικών Πόρων**: Ορισμός διαθέσιμων ορίων (CPU, RAM, Disk, IPs) στις *Ρυθμίσεις* για αυτόματο υπολογισμό ποσοστών χρήσης.
- **VMs που Χρειάζονται Αναβάθμιση**: Άμεση προβολή VMs με εκκρεμή αναβάθμιση Λειτουργικού (OS) ή Λογισμικού (App).

### 2. 📦 Διαχείριση Clusters & Πόρων
- Καταγραφή και παρακολούθηση συμπλεγμάτων (Clusters) με αυτόματο υπολογισμό CPU, RAM, Storage και κατανομής VMs.

### 3. 🖥️ Πλήρης Καταγραφή VMs & Εκδόσεων Λογισμικού
- Λεπτομερής παρακολούθηση πεδίων: Όνομα, URL, `In Use`, `Is Important`, `Is Internal`, CPU, RAM, Disk, Extra Disk, IPv4, IPv6, VPN, Backup, Monitoring, OS & OS Version, `OS Upgrade`, `App Upgrade`, `Health Check Port (TCP)`, Υπεύθυνος Επικοινωνίας και Περιγραφή.
- **Εκδόσεις Λογισμικού (Software Stack)**: Καταγραφή εγκατεστημένων εφαρμογών και εκδόσεων ανά VM (π.χ. `nginx`, `php`, `wordpress`, `matrix`, `postgresql`) με quick-add tags και αναζήτηση σε πραγματικό χρόνο.
- **Προαιρετική Ενσωμάτωση Ansible**: Υποστήριξη Bearer API Token, Dynamic Inventory (`GET /api/ansible/inventory`), `POST /api/vms/sync` και έτοιμο playbook (`ansible/sync-infraatlas.yml`), διατηρώντας παράλληλα 100% αυτόνομη λειτουργία.

### 4. 🩺 Active Health Checks (VMs & DNS) & `/health`
- **Background Worker**: Περιοδικός ταυτόχρονος έλεγχος ενεργών VMs (`TCP` σε custom `health_port`, `HTTP/HTTPS` probe ή fallback ports `443/80/22`) και επαλήθευση επίλυσης DNS (`A` & `CNAME`), με αποθήκευση `health_status`, `latency_ms` και `last_check_at`.
- **Public `/health` Endpoint**: Επιστρέφει `{"status":"ok","db":"online","version":"2.0.0"}` για παρακολούθηση από Uptime Kuma / Docker `HEALTHCHECK`.

### 5. 📄 Canonical Round-Trip CSV Export & Smart Import
- **Εξαγωγή CSV (`GET /api/csv/export`)**: Εξαγωγή με UTF-8 BOM (συμβατή με Excel/LibreOffice Calc) και ενιαίο canonical schema 22 στηλών (συμπεριλαμβανομένου του `cluster`).
- **Έξυπνη Εισαγωγή CSV (`POST /api/csv/import`)**: Αυτόματη αναγνώριση delimiter (`,` ή `;`), αφαίρεση BOM, transactional upsert (δημιουργία νέων clusters/VMs και idempotent ενημέρωση υπαρχόντων) με πλήρη συμβατότητα και με legacy αρχεία (`ΕΕΛΛΑΚ-systems.ods.csv`).

### 6. 💾 Αυτοματοποιημένα SQLite Backups & Restore
- **Scheduled `VACUUM INTO` Backups**: Αυτόματα, ασφαλή snapshots εν ώρα λειτουργίας στον φάκελο `/app/data/backups` με ρυθμιζόμενο διάστημα (`BACKUP_INTERVAL_HOURS`) και retention policy (`BACKUP_RETENTION_COUNT`).
- **UI Διαχείριση**: Χειροκίνητο trigger (*Δημιουργία Backup Τώρα*), λίστα διαθέσιμων backups, ασφαλής λήψη `.db` και επαναφορά (*Restore*) από το UI.

### 7. 🌐 Διαχείριση Εγγραφών DNS & Αναφορές
- Καταγραφή `A` & `CNAME` εγγραφών, εισαγωγή από BIND zonefiles, ταξινόμηση στηλών και auditing reports (*DNS χωρίς VM*, *VMs χωρίς DNS*, Ansible, Docker, Unmonitored).

### 8. 🔐 Ασφάλεια & Dual-Mode Hosting (`BASE_PATH`)
- Αρχικό setup διαχειριστή, αυθεντικοποίηση με `bcrypt`, `HttpOnly` session cookies (με δυναμικό `Path` βάσει `BASE_PATH`), IP rate limiting, HTTP security headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`) και υποστήριξη τόσο root subdomain όσο και subpath (`/infraatlas`) hosting.

---

## 🛠️ Τεχνολογικό Στοίβαγμα (Tech Stack)

- **Backend**: Go 1.25+ (`net/http`, `embed.FS`, `log/slog`, `modernc.org/sqlite` pure-Go SQLite σε WAL mode).
- **Frontend**: Vanilla HTML5 / CSS3 (Glassmorphism dark UI) / Native ES Modules (`static/js/`).
- **Containerization**: Multi-stage Docker (`golang:1.25-alpine` -> `alpine:3.21`) με `su-exec` (`PUID`/`PGID`), `HEALTHCHECK` και graceful shutdown (`SIGTERM`/`SIGINT`).

---

## ⚙️ Μεταβλητές Περιβάλλοντος (`.env.example`)

Αντιγράψτε το [.env.example](.env.example) σε `.env` και προσαρμόστε τις τιμές:

| Μεταβλητή | Προεπιλογή | Περιγραφή |
| :--- | :--- | :--- |
| `PORT` | `8080` | Θύρα ακρόασης του HTTP server |
| `BASE_PATH` | `""` | Προαιρετικό subpath prefix (π.χ. `/infraatlas`). Κενό για root/subdomain |
| `DB_PATH` | `./data/dashboard.db` (Docker: `/app/data/dashboard.db`) | Διαδρομή αρχείου βάσης SQLite |
| `BACKUP_DIR` | `./data/backups` (Docker: `/app/data/backups`) | Φάκελος αποθήκευσης αυτόματων backups |
| `BACKUP_INTERVAL_HOURS` | `24` | Συχνότητα αυτόματου backup (σε ώρες) |
| `BACKUP_RETENTION_COUNT` | `7` | Πλήθος νεότερων backups που διατηρούνται |
| `HEALTH_CHECK_INTERVAL_MINUTES` | `5` | Συχνότητα ενεργού ελέγχου υγείας VMs & DNS (σε λεπτά) |
| `PUID` / `PGID` | `1000` / `1000` | UID/GID στο container για ownership του `/app/data` |

---

## 🐳 Γρήγορη Εκκίνηση & Φορητότητα με Docker

### 1. Κλωνοποίηση & Εκκίνηση
```bash
git clone https://github.com/iosifidis/InfraAtlas.git
cd InfraAtlas
cp .env.example .env
docker network create web   # μόνο την πρώτη φορά αν δεν υπάρχει ήδη
docker compose up --build -d
```

Η εφαρμογή θα είναι διαθέσιμη στη διεύθυνση: **`http://localhost:8080`**

> **Φορητότητα σε νέο VM:** Το `entrypoint.sh` ρυθμίζει αυτόματα τα δικαιώματα του `./data` (`/app/data`) με βάση τα `PUID`/`PGID` κατά την εκκίνηση, ενώ το `stop_grace_period: 15s` επιτρέπει καθαρό `PRAGMA wal_checkpoint(TRUNCATE)` κατά τη διακοπή, αποτρέποντας σφάλματα `SQLITE_READONLY` κατά τη μεταφορά.

### Reverse Proxy με Caddy (Subdomain & Subpath)

1. **Subdomain (`infraatlas.example.com`)** (`BASE_PATH=""`):
   ```caddyfile
   infraatlas.example.com {
       reverse_proxy infraatlas:8080
   }
   ```

2. **Subpath (`example.com/infraatlas/`)** (με `BASE_PATH=/infraatlas` στο `.env`):
   ```caddyfile
   example.com {
       handle /infraatlas* {
           reverse_proxy infraatlas:8080
       }
   }
   ```

---

## 📂 Δομή Αρχείων Έργου

```text
InfraAtlas/
├── cmd/infraatlas/
│   └── main.go                 # Entrypoint, config loading, workers & graceful shutdown
├── internal/
│   ├── config/                 # Φόρτωση & κανονικοποίηση env vars (config.go)
│   ├── database/               # Σύνδεση SQLite (WAL/FK), CRUD & versioned migrations
│   ├── models/                 # Domain structs & DTOs
│   ├── handlers/               # HTTP routers, auth, middleware, CRUD, CSV I/O, backups, health
│   └── services/               # BackupManager (VACUUM INTO) & HealthChecker workers
├── static/                     # Embedded Frontend SPA (HTML, CSS, Native ES Modules)
├── ansible/                    # Προαιρετικό playbook (sync-infraatlas.yml)
├── docs/                       # Τεχνικές προδιαγραφές (SPEC.md, ARCHITECTURE.md)
├── embed.go                    # //go:embed static
├── entrypoint.sh               # PUID/PGID ownership & su-exec privilege drop
├── Dockerfile                  # Multi-stage Docker build + HEALTHCHECK
├── docker-compose.yml          # Portable Docker Compose configuration
└── .env.example                # Πρότυπο ρυθμίσεων περιβάλλοντος
```

---

## 📜 Άδεια Χρήσης (License)

Το **InfraAtlas** είναι ελεύθερο λογισμικό και διατίθεται υπό την άδεια **GNU Affero General Public License v3.0 (AGPL-3.0)**.
Δείτε το αρχείο [LICENSE](LICENSE) για περισσότερες λεπτομέρειες.
