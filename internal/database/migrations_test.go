package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestInitDBFreshDatabase(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "fresh.db")
	if err := InitDB(dbPath); err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	t.Cleanup(func() { _ = CloseDB() })

	// Verify schema_migrations has v1 and v2
	var maxVer int
	if err := DB.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&maxVer); err != nil {
		t.Fatalf("query schema_migrations failed: %v", err)
	}
	if maxVer != 2 {
		t.Errorf("expected schema_migrations max version 2, got %d", maxVer)
	}

	// Verify v2 columns exist on vms and dns_records
	for _, col := range []string{"is_internal", "health_port", "health_status", "last_check_at", "latency_ms"} {
		ok, err := hasColumn(DB, "vms", col)
		if err != nil || !ok {
			t.Errorf("expected column vms.%s to exist (ok=%v, err=%v)", col, ok, err)
		}
	}
	for _, col := range []string{"dns_status", "last_check_at"} {
		ok, err := hasColumn(DB, "dns_records", col)
		if err != nil || !ok {
			t.Errorf("expected column dns_records.%s to exist (ok=%v, err=%v)", col, ok, err)
		}
	}
}

func TestMigrateLegacyV1ToV2PreservesData(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy_v1.db")

	// Create a legacy v1 SQLite database without schema_migrations or v2 columns
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy db failed: %v", err)
	}
	legacySchema := []string{
		`CREATE TABLE clusters (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			description TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE vms (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			cluster_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			default_password TEXT,
			url TEXT,
			in_use INTEGER DEFAULT 1,
			is_important INTEGER DEFAULT 0,
			used_by_us INTEGER DEFAULT 1,
			cpu REAL DEFAULT 0,
			ram REAL DEFAULT 0,
			disk REAL DEFAULT 0,
			extra_disk REAL DEFAULT 0,
			ipv4 TEXT,
			ipv6 TEXT,
			vpn TEXT,
			backup TEXT,
			monitored INTEGER DEFAULT 0,
			os TEXT,
			os_version TEXT,
			contact_person TEXT,
			description TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT);`,
		`CREATE TABLE dns_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			type TEXT NOT NULL CHECK(type IN ('A','CNAME')),
			value TEXT NOT NULL,
			ttl INTEGER DEFAULT 86400,
			description TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`INSERT INTO users (username, password_hash) VALUES ('admin', 'legacyhash');`,
		`INSERT INTO clusters (id, name, description) VALUES (1, 'LegacyCluster', 'Prod');`,
		`INSERT INTO vms (id, cluster_id, name, ipv4, vpn, cpu, ram) VALUES (1, 1, 'legacy-web', '10.0.0.5', 'Client Configured', 4, 8);`,
		`INSERT INTO dns_records (id, name, type, value) VALUES (1, 'web.example.gr', 'A', '10.0.0.5');`,
	}
	for _, q := range legacySchema {
		if _, err := rawDB.Exec(q); err != nil {
			t.Fatalf("legacy setup query failed (%s): %v", q, err)
		}
	}
	_ = rawDB.Close()

	// Run InitDB which should execute v1 + v2 migrations safely
	if err := InitDB(dbPath); err != nil {
		t.Fatalf("InitDB on legacy v1 db failed: %v", err)
	}
	t.Cleanup(func() { _ = CloseDB() })

	// Verify legacy rows survived intact
	hasUsers, err := HasUsers()
	if err != nil || !hasUsers {
		t.Fatalf("expected legacy user to remain intact, hasUsers=%v, err=%v", hasUsers, err)
	}

	vm, err := GetVM(1)
	if err != nil {
		t.Fatalf("GetVM(1) failed after migration: %v", err)
	}
	if vm.Name != "legacy-web" || vm.IPv4 != "10.0.0.5" || vm.VPN != 1 {
		t.Errorf("unexpected legacy VM after migration: %+v", vm)
	}
	if vm.IsInternal != 0 || vm.HealthPort != 0 || vm.HealthStatus != "unknown" || vm.LatencyMs != 0 {
		t.Errorf("unexpected v2 default values on migrated VM: %+v", vm)
	}

	rec, err := GetDNSRecord(1)
	if err != nil {
		t.Fatalf("GetDNSRecord(1) failed after migration: %v", err)
	}
	if rec.Name != "web.example.gr" || rec.DNSStatus != "unknown" {
		t.Errorf("unexpected migrated DNS record: %+v", rec)
	}
}
