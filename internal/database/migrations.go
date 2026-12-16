package database

import (
	"database/sql"
	"fmt"
	"strings"
)

type migration struct {
	version int
	run     func(*sql.DB) error
}

var migrations = []migration{
	{version: 1, run: migrateV1},
	{version: 2, run: migrateV2},
}

// Migrate ensures schema_migrations exists and applies any unapplied migrations in order.
func Migrate(db *sql.DB) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	for _, m := range migrations {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, m.version).Scan(&count); err != nil {
			return fmt.Errorf("check migration v%d: %w", m.version, err)
		}
		if count > 0 {
			continue
		}

		if err := m.run(db); err != nil {
			return fmt.Errorf("apply migration v%d: %w", m.version, err)
		}

		if _, err := db.Exec(`INSERT INTO schema_migrations (version) VALUES (?)`, m.version); err != nil {
			return fmt.Errorf("record migration v%d: %w", m.version, err)
		}
	}

	return nil
}

// migrateV1 idempotently creates all v1 tables, indexes, and legacy column upgrades.
func migrateV1(db *sql.DB) error {
	schema := []string{
		`CREATE TABLE IF NOT EXISTS clusters (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			description TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE IF NOT EXISTS vms (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			cluster_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			default_password TEXT,
			url TEXT,
			in_use INTEGER DEFAULT 1,
			is_important INTEGER DEFAULT 0,
			used_by_us INTEGER DEFAULT 1,
			ansible INTEGER DEFAULT 0,
			docker INTEGER DEFAULT 0,
			cpu REAL DEFAULT 0,
			ram REAL DEFAULT 0,
			disk REAL DEFAULT 0,
			extra_disk REAL DEFAULT 0,
			ipv4 TEXT,
			ipv6 TEXT,
			vpn INTEGER DEFAULT 0,
			backup TEXT,
			monitored INTEGER DEFAULT 0,
			os_upgrade INTEGER DEFAULT 0,
			app_upgrade INTEGER DEFAULT 0,
			os TEXT,
			os_version TEXT,
			contact_person TEXT,
			description TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (cluster_id) REFERENCES clusters(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS dns_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			type TEXT NOT NULL CHECK(type IN ('A','CNAME')),
			value TEXT NOT NULL,
			ttl INTEGER DEFAULT 86400,
			description TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_dns_name_type ON dns_records(name, type);`,
		`CREATE INDEX IF NOT EXISTS idx_vms_cluster_id ON vms(cluster_id);`,
		`CREATE INDEX IF NOT EXISTS idx_vms_in_use ON vms(in_use);`,
		`CREATE INDEX IF NOT EXISTS idx_vms_is_important ON vms(is_important);`,
		`CREATE INDEX IF NOT EXISTS idx_vms_ipv4 ON vms(ipv4);`,
		`CREATE TABLE IF NOT EXISTS vm_software (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			vm_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			version TEXT NOT NULL DEFAULT '',
			notes TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (vm_id) REFERENCES vms(id) ON DELETE CASCADE
		);`,
		`CREATE INDEX IF NOT EXISTS idx_vm_software_vm_id ON vm_software(vm_id);`,
	}

	for _, q := range schema {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}

	// Ensure legacy v1 databases have all expected v1 columns
	for _, col := range []string{"os_upgrade", "app_upgrade", "ansible", "docker"} {
		if err := addColumnIfMissing(db, "vms", col, "INTEGER DEFAULT 0"); err != nil {
			return err
		}
	}

	// Legacy migration: vpn TEXT -> INTEGER
	vpnType, err := getColumnType(db, "vms", "vpn")
	if err != nil {
		return err
	}
	if vpnType == "TEXT" {
		if _, err := db.Exec(`ALTER TABLE vms RENAME COLUMN vpn TO vpn_legacy;`); err != nil {
			return err
		}
		if _, err := db.Exec(`ALTER TABLE vms ADD COLUMN vpn INTEGER DEFAULT 0;`); err != nil {
			return err
		}
		if _, err := db.Exec(`UPDATE vms SET vpn = 1
			WHERE LOWER(COALESCE(vpn_legacy,'')) IN ('1','true','yes','nai','ναι')
			   OR LOWER(COALESCE(vpn_legacy,'')) LIKE '%vpn%'
			   OR LOWER(COALESCE(vpn_legacy,'')) LIKE '%client%';`); err != nil {
			return err
		}
	}

	return nil
}

// migrateV2 adds v2.0 columns for internal/external flags and active health checks without data loss.
func migrateV2(db *sql.DB) error {
	vmCols := []struct {
		name string
		def  string
	}{
		{"is_internal", "INTEGER DEFAULT 0"},
		{"health_port", "INTEGER DEFAULT 0"},
		{"health_status", "TEXT DEFAULT 'unknown'"},
		{"last_check_at", "DATETIME"},
		{"latency_ms", "INTEGER DEFAULT 0"},
	}
	for _, c := range vmCols {
		if err := addColumnIfMissing(db, "vms", c.name, c.def); err != nil {
			return err
		}
	}

	dnsCols := []struct {
		name string
		def  string
	}{
		{"dns_status", "TEXT DEFAULT 'unknown'"},
		{"last_check_at", "DATETIME"},
	}
	for _, c := range dnsCols {
		if err := addColumnIfMissing(db, "dns_records", c.name, c.def); err != nil {
			return err
		}
	}

	return nil
}

func addColumnIfMissing(db *sql.DB, table, col, definition string) error {
	exists, err := hasColumn(db, table, col)
	if err != nil {
		return err
	}
	if !exists {
		if _, err := db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s;", table, col, definition)); err != nil {
			return err
		}
	}
	return nil
}

func hasColumn(db *sql.DB, table, col string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s);", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if strings.EqualFold(name, col) {
			return true, nil
		}
	}
	return false, rows.Err()
}

func getColumnType(db *sql.DB, table, col string) (string, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s);", table))
	if err != nil {
		return "", err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return "", err
		}
		if strings.EqualFold(name, col) {
			return strings.ToUpper(ctype), nil
		}
	}
	return "", rows.Err()
}
