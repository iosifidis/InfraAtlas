package database

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"infraatlas/internal/models"

	_ "modernc.org/sqlite"
)

var (
	DB            *sql.DB
	CurrentDBPath string
	ErrVMNotFound = errors.New("vm not found")
)

// InitDB opens the SQLite database, configures PRAGMAs, and runs versioned migrations.
func InitDB(dbPath string) error {
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return fmt.Errorf("failed to create database directory: %w", err)
			}
		}
	}

	var err error
	CurrentDBPath = dbPath
	DB, err = sql.Open("sqlite", dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}

	// Single open connection avoids SQLITE_BUSY locking issues in pure-Go SQLite.
	DB.SetMaxOpenConns(1)

	if err = DB.Ping(); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA synchronous = NORMAL;",
	}
	for _, p := range pragmas {
		if _, err := DB.Exec(p); err != nil {
			return fmt.Errorf("failed to set pragma %q: %w", p, err)
		}
	}

	if err = Migrate(DB); err != nil {
		return fmt.Errorf("failed migrations: %w", err)
	}

	return nil
}

// CloseDB checkpoints the WAL journal and closes the database connection cleanly.
func CloseDB() error {
	if DB == nil {
		return nil
	}
	_, _ = DB.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	err := DB.Close()
	DB = nil
	return err
}

// --- Clusters CRUD ---

func GetClusters() ([]models.Cluster, error) {
	query := `
		SELECT c.id, c.name, c.description, c.created_at, c.updated_at, COUNT(v.id) as vm_count
		FROM clusters c
		LEFT JOIN vms v ON c.id = v.cluster_id
		GROUP BY c.id
		ORDER BY c.name ASC
	`
	rows, err := DB.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var clusters []models.Cluster
	for rows.Next() {
		var c models.Cluster
		var desc sql.NullString
		err := rows.Scan(&c.ID, &c.Name, &desc, &c.CreatedAt, &c.UpdatedAt, &c.VMCount)
		if err != nil {
			return nil, err
		}
		c.Description = desc.String
		clusters = append(clusters, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return clusters, nil
}

func GetCluster(id int64) (models.Cluster, error) {
	var c models.Cluster
	var desc sql.NullString
	query := `
		SELECT c.id, c.name, c.description, c.created_at, c.updated_at, COUNT(v.id) as vm_count
		FROM clusters c
		LEFT JOIN vms v ON c.id = v.cluster_id
		WHERE c.id = ?
		GROUP BY c.id
	`
	err := DB.QueryRow(query, id).Scan(&c.ID, &c.Name, &desc, &c.CreatedAt, &c.UpdatedAt, &c.VMCount)
	if err != nil {
		return c, err
	}
	c.Description = desc.String
	return c, nil
}

func CreateCluster(c *models.Cluster) error {
	query := `INSERT INTO clusters (name, description, updated_at) VALUES (?, ?, CURRENT_TIMESTAMP)`
	res, err := DB.Exec(query, c.Name, c.Description)
	if err != nil {
		return err
	}
	c.ID, err = res.LastInsertId()
	return err
}

func UpdateCluster(c *models.Cluster) error {
	query := `UPDATE clusters SET name = ?, description = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`
	res, err := DB.Exec(query, c.Name, c.Description, c.ID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func DeleteCluster(id int64) error {
	query := `DELETE FROM clusters WHERE id = ?`
	res, err := DB.Exec(query, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// --- VMs CRUD ---

const vmSelectColumns = `
		SELECT v.id, v.cluster_id, c.name as cluster_name, v.name, v.default_password, v.url, 
		       v.in_use, v.is_important, v.used_by_us, v.is_internal, v.ansible, v.docker, v.cpu, v.ram, v.disk, v.extra_disk, 
		       v.ipv4, v.ipv6, v.vpn, v.backup, v.monitored, v.os_upgrade, v.app_upgrade, v.os, v.os_version, 
		       v.contact_person, v.description, v.health_port, v.health_status, v.last_check_at, v.latency_ms,
		       v.created_at, v.updated_at
		FROM vms v
		JOIN clusters c ON v.cluster_id = c.id`

func scanVM(scanner interface{ Scan(...any) error }) (models.VM, error) {
	var v models.VM
	var pass, url, ipv4, ipv6, backup, osName, osVer, contact, desc, healthStatus sql.NullString
	var vpn, healthPort, latencyMs sql.NullInt64
	var lastCheck sql.NullTime
	err := scanner.Scan(
		&v.ID, &v.ClusterID, &v.ClusterName, &v.Name, &pass, &url,
		&v.InUse, &v.IsImportant, &v.UsedByUs, &v.IsInternal, &v.Ansible, &v.Docker, &v.CPU, &v.RAM, &v.Disk, &v.ExtraDisk,
		&ipv4, &ipv6, &vpn, &backup, &v.Monitored, &v.OSUpgrade, &v.AppUpgrade, &osName, &osVer,
		&contact, &desc, &healthPort, &healthStatus, &lastCheck, &latencyMs,
		&v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return v, err
	}
	v.DefaultPassword = pass.String
	v.URL = url.String
	v.IPv4 = ipv4.String
	v.IPv6 = ipv6.String
	v.VPN = int(vpn.Int64)
	v.Backup = backup.String
	v.OS = osName.String
	v.OSVersion = osVer.String
	v.ContactPerson = contact.String
	v.Description = desc.String
	v.HealthPort = int(healthPort.Int64)
	v.HealthStatus = healthStatus.String
	if v.HealthStatus == "" {
		v.HealthStatus = "unknown"
	}
	if lastCheck.Valid {
		t := lastCheck.Time
		v.LastCheckAt = &t
	}
	v.LatencyMs = int(latencyMs.Int64)
	return v, nil
}

func GetVMs(f models.VMFilter) ([]models.VM, error) {
	query := vmSelectColumns + "\n\t\tWHERE 1=1\n\t"
	var args []interface{}

	if f.ClusterID > 0 {
		query += " AND v.cluster_id = ?"
		args = append(args, f.ClusterID)
	}
	if f.InUse != nil {
		query += " AND v.in_use = ?"
		args = append(args, *f.InUse)
	}
	if f.IsImportant != nil {
		query += " AND v.is_important = ?"
		args = append(args, *f.IsImportant)
	}
	if f.Monitored != nil {
		query += " AND v.monitored = ?"
		args = append(args, *f.Monitored)
	}
	if f.Ansible != nil {
		query += " AND v.ansible = ?"
		args = append(args, *f.Ansible)
	}
	if f.Docker != nil {
		query += " AND v.docker = ?"
		args = append(args, *f.Docker)
	}
	if f.Search != "" {
		query += ` AND (v.name LIKE ? OR v.ipv4 LIKE ? OR v.ipv6 LIKE ? OR v.url LIKE ? OR v.os LIKE ? OR v.contact_person LIKE ? OR v.description LIKE ?
			OR EXISTS (SELECT 1 FROM vm_software s WHERE s.vm_id = v.id AND (s.name LIKE ? OR s.version LIKE ?)))`
		likePattern := "%" + f.Search + "%"
		args = append(args, likePattern, likePattern, likePattern, likePattern, likePattern, likePattern, likePattern, likePattern, likePattern)
	}

	query += " ORDER BY v.name ASC"

	rows, err := DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var vms []models.VM
	for rows.Next() {
		v, err := scanVM(rows)
		if err != nil {
			return nil, err
		}
		v.Software = []models.VMSoftware{}
		vms = append(vms, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(vms) > 0 {
		swMap, err := getAllVMSoftware()
		if err != nil {
			return nil, err
		}
		for i := range vms {
			if items, ok := swMap[vms[i].ID]; ok {
				vms[i].Software = items
			}
		}
	}
	return vms, nil
}

func getAllVMSoftware() (map[int64][]models.VMSoftware, error) {
	rows, err := DB.Query(`SELECT id, vm_id, name, version, notes FROM vm_software ORDER BY name ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[int64][]models.VMSoftware)
	for rows.Next() {
		var s models.VMSoftware
		var notes sql.NullString
		if err := rows.Scan(&s.ID, &s.VMID, &s.Name, &s.Version, &notes); err != nil {
			return nil, err
		}
		s.Notes = notes.String
		result[s.VMID] = append(result[s.VMID], s)
	}
	return result, rows.Err()
}

func getVMSoftware(vmID int64) ([]models.VMSoftware, error) {
	rows, err := DB.Query(`SELECT id, vm_id, name, version, notes FROM vm_software WHERE vm_id = ? ORDER BY name ASC, id ASC`, vmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []models.VMSoftware{}
	for rows.Next() {
		var s models.VMSoftware
		var notes sql.NullString
		if err := rows.Scan(&s.ID, &s.VMID, &s.Name, &s.Version, &notes); err != nil {
			return nil, err
		}
		s.Notes = notes.String
		items = append(items, s)
	}
	return items, rows.Err()
}

func GetVM(id int64) (models.VM, error) {
	v, err := scanVM(DB.QueryRow(vmSelectColumns+" WHERE v.id = ?", id))
	if err != nil {
		return v, err
	}
	sw, err := getVMSoftware(id)
	if err != nil {
		return v, err
	}
	v.Software = sw
	return v, nil
}

func replaceVMSoftwareTx(tx *sql.Tx, vmID int64, items []models.VMSoftware) error {
	if _, err := tx.Exec(`DELETE FROM vm_software WHERE vm_id = ?`, vmID); err != nil {
		return err
	}
	for _, s := range items {
		name := strings.TrimSpace(s.Name)
		if name == "" {
			continue
		}
		if _, err := tx.Exec(
			`INSERT INTO vm_software (vm_id, name, version, notes) VALUES (?, ?, ?, ?)`,
			vmID, name, strings.TrimSpace(s.Version), strings.TrimSpace(s.Notes),
		); err != nil {
			return err
		}
	}
	return nil
}

func CreateVM(v *models.VM) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	query := `
		INSERT INTO vms (
			cluster_id, name, default_password, url, in_use, is_important, used_by_us, is_internal, ansible, docker,
			cpu, ram, disk, extra_disk, ipv4, ipv6, vpn, backup, monitored, os_upgrade, app_upgrade,
			os, os_version, contact_person, description, health_port, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
	`
	res, err := tx.Exec(query,
		v.ClusterID, v.Name, v.DefaultPassword, v.URL, v.InUse, v.IsImportant, v.UsedByUs, v.IsInternal, v.Ansible, v.Docker,
		v.CPU, v.RAM, v.Disk, v.ExtraDisk, v.IPv4, v.IPv6, v.VPN, v.Backup, v.Monitored, v.OSUpgrade, v.AppUpgrade,
		v.OS, v.OSVersion, v.ContactPerson, v.Description, v.HealthPort,
	)
	if err != nil {
		return err
	}
	v.ID, err = res.LastInsertId()
	if err != nil {
		return err
	}
	if err := replaceVMSoftwareTx(tx, v.ID, v.Software); err != nil {
		return err
	}
	return tx.Commit()
}

func UpdateVM(v *models.VM) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	query := `
		UPDATE vms SET 
			cluster_id = ?, name = ?, default_password = ?, url = ?, in_use = ?, is_important = ?, used_by_us = ?, is_internal = ?, ansible = ?, docker = ?,
			cpu = ?, ram = ?, disk = ?, extra_disk = ?, ipv4 = ?, ipv6 = ?, vpn = ?, backup = ?, monitored = ?, os_upgrade = ?, app_upgrade = ?, 
			os = ?, os_version = ?, contact_person = ?, description = ?, health_port = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`
	res, err := tx.Exec(query,
		v.ClusterID, v.Name, v.DefaultPassword, v.URL, v.InUse, v.IsImportant, v.UsedByUs, v.IsInternal, v.Ansible, v.Docker,
		v.CPU, v.RAM, v.Disk, v.ExtraDisk, v.IPv4, v.IPv6, v.VPN, v.Backup, v.Monitored, v.OSUpgrade, v.AppUpgrade,
		v.OS, v.OSVersion, v.ContactPerson, v.Description, v.HealthPort, v.ID,
	)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	if err := replaceVMSoftwareTx(tx, v.ID, v.Software); err != nil {
		return err
	}
	return tx.Commit()
}

func PatchVMUpgradeFlags(id int64, osUpgrade int, appUpgrade int) error {
	query := `UPDATE vms SET os_upgrade = ?, app_upgrade = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`
	_, err := DB.Exec(query, osUpgrade, appUpgrade, id)
	return err
}

func UpdateVMHealth(id int64, status string, latencyMs int, checkedAt time.Time) error {
	_, err := DB.Exec(
		`UPDATE vms SET health_status = ?, latency_ms = ?, last_check_at = ? WHERE id = ?`,
		status, latencyMs, checkedAt.UTC(), id,
	)
	return err
}

func UpdateDNSHealth(id int64, status string, checkedAt time.Time) error {
	_, err := DB.Exec(
		`UPDATE dns_records SET dns_status = ?, last_check_at = ? WHERE id = ?`,
		status, checkedAt.UTC(), id,
	)
	return err
}

func DeleteVM(id int64) error {
	query := `DELETE FROM vms WHERE id = ?`
	res, err := DB.Exec(query, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// SyncVM updates OS, specs, and software versions for an existing VM matched by name or IPv4.
func SyncVM(p models.VMSyncPayload) (models.VM, error) {
	var vmID int64
	var err error

	if p.Name != "" {
		err = DB.QueryRow(`SELECT id FROM vms WHERE LOWER(name) = LOWER(?) LIMIT 1`, p.Name).Scan(&vmID)
	}
	if (err != nil || vmID == 0) && p.IPv4 != "" {
		err = DB.QueryRow(`SELECT id FROM vms WHERE ipv4 = ? LIMIT 1`, p.IPv4).Scan(&vmID)
	}
	if err != nil || vmID == 0 {
		return models.VM{}, ErrVMNotFound
	}

	current, err := GetVM(vmID)
	if err != nil {
		return models.VM{}, err
	}

	if p.OS != "" {
		current.OS = p.OS
	}
	if p.OSVersion != "" {
		current.OSVersion = p.OSVersion
	}
	if p.CPU > 0 {
		current.CPU = p.CPU
	}
	if p.RAM > 0 {
		current.RAM = p.RAM
	}
	if p.Disk > 0 {
		current.Disk = p.Disk
	}
	if p.Software != nil {
		current.Software = p.Software
	}

	if err := UpdateVM(&current); err != nil {
		return models.VM{}, err
	}
	return GetVM(vmID)
}

// --- DNS Records CRUD ---

func GetDNSRecords(search, recType string) ([]models.DNSRecord, error) {
	query := `SELECT id, name, type, value, ttl, description, dns_status, last_check_at, created_at, updated_at FROM dns_records WHERE 1=1`
	var args []interface{}

	if recType != "" {
		query += " AND type = ?"
		args = append(args, recType)
	}
	if search != "" {
		query += " AND (name LIKE ? OR value LIKE ? OR description LIKE ?)"
		p := "%" + search + "%"
		args = append(args, p, p, p)
	}
	query += " ORDER BY name ASC"

	rows, err := DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []models.DNSRecord
	for rows.Next() {
		var r models.DNSRecord
		var desc, dnsStatus sql.NullString
		var lastCheck sql.NullTime
		if err := rows.Scan(&r.ID, &r.Name, &r.Type, &r.Value, &r.TTL, &desc, &dnsStatus, &lastCheck, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Description = desc.String
		r.DNSStatus = dnsStatus.String
		if r.DNSStatus == "" {
			r.DNSStatus = "unknown"
		}
		if lastCheck.Valid {
			t := lastCheck.Time
			r.LastCheckAt = &t
		}
		records = append(records, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func GetDNSRecord(id int64) (models.DNSRecord, error) {
	var r models.DNSRecord
	var desc, dnsStatus sql.NullString
	var lastCheck sql.NullTime
	err := DB.QueryRow(`SELECT id, name, type, value, ttl, description, dns_status, last_check_at, created_at, updated_at FROM dns_records WHERE id = ?`, id).
		Scan(&r.ID, &r.Name, &r.Type, &r.Value, &r.TTL, &desc, &dnsStatus, &lastCheck, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return r, err
	}
	r.Description = desc.String
	r.DNSStatus = dnsStatus.String
	if r.DNSStatus == "" {
		r.DNSStatus = "unknown"
	}
	if lastCheck.Valid {
		t := lastCheck.Time
		r.LastCheckAt = &t
	}
	return r, nil
}

func CreateDNSRecord(r *models.DNSRecord) error {
	res, err := DB.Exec(
		`INSERT INTO dns_records (name, type, value, ttl, description, updated_at) VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`,
		r.Name, r.Type, r.Value, r.TTL, r.Description,
	)
	if err != nil {
		return err
	}
	r.ID, err = res.LastInsertId()
	return err
}

func UpdateDNSRecord(r *models.DNSRecord) error {
	res, err := DB.Exec(
		`UPDATE dns_records SET name=?, type=?, value=?, ttl=?, description=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		r.Name, r.Type, r.Value, r.TTL, r.Description, r.ID,
	)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func DeleteDNSRecord(id int64) error {
	res, err := DB.Exec(`DELETE FROM dns_records WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// BulkUpsertDNSRecords inserts or replaces records inside a transaction (used during zone file import).
func BulkUpsertDNSRecords(records []models.DNSRecord) (int, int, error) {
	tx, err := DB.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	inserted, updated := 0, 0
	for _, r := range records {
		var existing int64
		qErr := tx.QueryRow(`SELECT id FROM dns_records WHERE name = ? AND type = ?`, r.Name, r.Type).Scan(&existing)
		if qErr == nil {
			if _, err := tx.Exec(`UPDATE dns_records SET value=?, ttl=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, r.Value, r.TTL, existing); err != nil {
				return 0, 0, err
			}
			updated++
		} else {
			if _, err := tx.Exec(`INSERT INTO dns_records (name, type, value, ttl, description, updated_at) VALUES (?, ?, ?, ?, '', CURRENT_TIMESTAMP)`, r.Name, r.Type, r.Value, r.TTL); err != nil {
				return 0, 0, err
			}
			inserted++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return inserted, updated, nil
}

// UpsertVMsTransactional upserts parsed CSV VM items inside a single SQLite transaction.
func UpsertVMsTransactional(items []models.CSVImportItem) (created int, updated int, err error) {
	tx, err := DB.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	clusterCache := make(map[string]int64)

	for _, item := range items {
		cName := strings.TrimSpace(item.ClusterName)
		if cName == "" {
			cName = "Default"
		}
		key := strings.ToLower(cName)
		clusterID, ok := clusterCache[key]
		if !ok {
			if err := tx.QueryRow(`SELECT id FROM clusters WHERE LOWER(name) = LOWER(?)`, cName).Scan(&clusterID); err != nil {
				if _, err := tx.Exec(
					`INSERT OR IGNORE INTO clusters (name, description, updated_at) VALUES (?, '', CURRENT_TIMESTAMP)`,
					cName,
				); err != nil {
					return 0, 0, err
				}
				if err := tx.QueryRow(`SELECT id FROM clusters WHERE LOWER(name) = LOWER(?)`, cName).Scan(&clusterID); err != nil {
					return 0, 0, err
				}
			}
			clusterCache[key] = clusterID
		}

		v := item.VM
		v.ClusterID = clusterID

		var existingID int64
		qErr := tx.QueryRow(
			`SELECT id FROM vms WHERE cluster_id = ? AND LOWER(name) = LOWER(?)`,
			v.ClusterID, v.Name,
		).Scan(&existingID)

		if qErr == nil {
			if _, err := tx.Exec(`
				UPDATE vms SET
					cluster_id = ?, name = ?, url = ?, in_use = ?, is_important = ?, is_internal = ?,
					cpu = ?, ram = ?, disk = ?, extra_disk = ?, ipv4 = ?, ipv6 = ?, vpn = ?,
					backup = ?, monitored = ?, os = ?, os_version = ?, os_upgrade = ?, app_upgrade = ?,
					contact_person = ?, description = ?, health_port = ?, updated_at = CURRENT_TIMESTAMP
				WHERE id = ?`,
				v.ClusterID, v.Name, v.URL, v.InUse, v.IsImportant, v.IsInternal,
				v.CPU, v.RAM, v.Disk, v.ExtraDisk, v.IPv4, v.IPv6, v.VPN,
				v.Backup, v.Monitored, v.OS, v.OSVersion, v.OSUpgrade, v.AppUpgrade,
				v.ContactPerson, v.Description, v.HealthPort, existingID,
			); err != nil {
				return 0, 0, err
			}
			updated++
		} else {
			if _, err := tx.Exec(`
				INSERT INTO vms (
					cluster_id, name, default_password, url, in_use, is_important, used_by_us, is_internal,
					ansible, docker, cpu, ram, disk, extra_disk, ipv4, ipv6, vpn, backup, monitored,
					os_upgrade, app_upgrade, os, os_version, contact_person, description, health_port, updated_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`,
				v.ClusterID, v.Name, v.DefaultPassword, v.URL, v.InUse, v.IsImportant, v.UsedByUs, v.IsInternal,
				v.Ansible, v.Docker, v.CPU, v.RAM, v.Disk, v.ExtraDisk, v.IPv4, v.IPv6, v.VPN, v.Backup, v.Monitored,
				v.OSUpgrade, v.AppUpgrade, v.OS, v.OSVersion, v.ContactPerson, v.Description, v.HealthPort,
			); err != nil {
				return 0, 0, err
			}
			created++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return created, updated, nil
}

// --- Users (Auth) ---

func HasUsers() (bool, error) {
	var count int
	err := DB.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	return count > 0, err
}

func GetUserByUsername(username string) (models.User, error) {
	var u models.User
	err := DB.QueryRow("SELECT id, username, password_hash, created_at FROM users WHERE username = ?", username).Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.CreatedAt,
	)
	return u, err
}

func CreateUser(username, passwordHash string) error {
	_, err := DB.Exec("INSERT INTO users (username, password_hash) VALUES (?, ?)", username, passwordHash)
	return err
}

func UpdateUserProfile(id int64, newUsername, newPasswordHash string) error {
	if newPasswordHash != "" {
		_, err := DB.Exec("UPDATE users SET username = ?, password_hash = ? WHERE id = ?", newUsername, newPasswordHash, id)
		return err
	}
	_, err := DB.Exec("UPDATE users SET username = ? WHERE id = ?", newUsername, id)
	return err
}

// --- Settings ---

func GetSettings() (map[string]string, error) {
	rows, err := DB.Query("SELECT key, value FROM settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	settings := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		settings[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return settings, nil
}

func SaveSetting(key, val string) error {
	_, err := DB.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)", key, val)
	return err
}
