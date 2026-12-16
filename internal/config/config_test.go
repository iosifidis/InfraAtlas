package config

import (
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	for _, k := range []string{
		"PORT", "BASE_PATH", "DB_PATH", "BACKUP_DIR",
		"BACKUP_INTERVAL_HOURS", "BACKUP_RETENTION_COUNT", "HEALTH_CHECK_INTERVAL_MINUTES",
	} {
		t.Setenv(k, "")
	}

	cfg := Load()

	if cfg.Port != "8080" {
		t.Errorf("Port = %q; want %q", cfg.Port, "8080")
	}
	if cfg.BasePath != "" {
		t.Errorf("BasePath = %q; want %q", cfg.BasePath, "")
	}
	if cfg.DBPath != "./data/dashboard.db" {
		t.Errorf("DBPath = %q; want %q", cfg.DBPath, "./data/dashboard.db")
	}
	if cfg.BackupDir != "./data/backups" {
		t.Errorf("BackupDir = %q; want %q", cfg.BackupDir, "./data/backups")
	}
	if cfg.BackupIntervalHours != 24 {
		t.Errorf("BackupIntervalHours = %d; want 24", cfg.BackupIntervalHours)
	}
	if cfg.BackupRetentionCount != 7 {
		t.Errorf("BackupRetentionCount = %d; want 7", cfg.BackupRetentionCount)
	}
	if cfg.HealthCheckIntervalMinutes != 5 {
		t.Errorf("HealthCheckIntervalMinutes = %d; want 5", cfg.HealthCheckIntervalMinutes)
	}
}

func TestLoadCustomEnv(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("BASE_PATH", "infraatlas/")
	t.Setenv("DB_PATH", "/tmp/test.db")
	t.Setenv("BACKUP_DIR", "/tmp/backups")
	t.Setenv("BACKUP_INTERVAL_HOURS", "12")
	t.Setenv("BACKUP_RETENTION_COUNT", "14")
	t.Setenv("HEALTH_CHECK_INTERVAL_MINUTES", "2")

	cfg := Load()

	if cfg.Port != "9090" {
		t.Errorf("Port = %q; want %q", cfg.Port, "9090")
	}
	if cfg.BasePath != "/infraatlas" {
		t.Errorf("BasePath = %q; want %q", cfg.BasePath, "/infraatlas")
	}
	if cfg.DBPath != "/tmp/test.db" {
		t.Errorf("DBPath = %q; want %q", cfg.DBPath, "/tmp/test.db")
	}
	if cfg.BackupDir != "/tmp/backups" {
		t.Errorf("BackupDir = %q; want %q", cfg.BackupDir, "/tmp/backups")
	}
	if cfg.BackupIntervalHours != 12 {
		t.Errorf("BackupIntervalHours = %d; want 12", cfg.BackupIntervalHours)
	}
	if cfg.BackupRetentionCount != 14 {
		t.Errorf("BackupRetentionCount = %d; want 14", cfg.BackupRetentionCount)
	}
	if cfg.HealthCheckIntervalMinutes != 2 {
		t.Errorf("HealthCheckIntervalMinutes = %d; want 2", cfg.HealthCheckIntervalMinutes)
	}
}

func TestNormalizeBasePath(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"", ""},
		{"/", ""},
		{"///", ""},
		{"  /  ", ""},
		{"infraatlas", "/infraatlas"},
		{"/infraatlas", "/infraatlas"},
		{"infraatlas/", "/infraatlas"},
		{"/infraatlas/", "/infraatlas"},
		{"///infraatlas///", "/infraatlas"},
		{"/nested/path/", "/nested/path"},
	}

	for _, tt := range tests {
		got := NormalizeBasePath(tt.input)
		if got != tt.want {
			t.Errorf("NormalizeBasePath(%q) = %q; want %q", tt.input, got, tt.want)
		}
	}
}
