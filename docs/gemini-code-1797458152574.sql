-- Schema version tracking
CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS clusters (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT UNIQUE NOT NULL,
    description TEXT DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS vms (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    cluster_id INTEGER NOT NULL,
    name TEXT NOT NULL,
    urls TEXT DEFAULT '',
    in_use BOOLEAN DEFAULT 1,
    is_important BOOLEAN DEFAULT 0,
    is_internal BOOLEAN DEFAULT 1,
    cpu_cores INTEGER DEFAULT 1,
    ram_gb REAL DEFAULT 1,
    disk_gb REAL DEFAULT 10,
    extra_disk_gb REAL DEFAULT 0,
    ipv4 TEXT DEFAULT '',
    ipv6 TEXT DEFAULT '',
    vpn_access TEXT DEFAULT '',
    backup_status TEXT DEFAULT '',
    monitored BOOLEAN DEFAULT 0,
    os_name TEXT DEFAULT '',
    os_version TEXT DEFAULT '',
    needs_os_upgrade BOOLEAN DEFAULT 0,
    needs_app_upgrade BOOLEAN DEFAULT 0,
    contact_person TEXT DEFAULT '',
    description TEXT DEFAULT '',
    health_port INTEGER DEFAULT 0,
    health_status TEXT DEFAULT 'unknown', -- 'up' | 'down' | 'unknown'
    last_check_at DATETIME,
    latency_ms INTEGER DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (cluster_id) REFERENCES clusters(id) ON DELETE RESTRICT,
    UNIQUE(cluster_id, name)
);

CREATE TABLE IF NOT EXISTS dns_records (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    domain TEXT NOT NULL,
    record_type TEXT NOT NULL CHECK(record_type IN ('A', 'CNAME')),
    value TEXT NOT NULL,
    dns_status TEXT DEFAULT 'unknown', -- 'ok' | 'mismatch' | 'unknown'
    last_check_at DATETIME,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(domain, record_type, value)
);