package config

import (
	"os"
	"strconv"
	"strings"
)

// Config holds the application configuration loaded from environment variables.
type Config struct {
	Port                       string
	BasePath                   string
	DBPath                     string
	BackupDir                  string
	BackupIntervalHours        int
	BackupRetentionCount       int
	HealthCheckIntervalMinutes int
}

// Load reads configuration from environment variables, applying sensible defaults.
func Load() Config {
	return Config{
		Port:                       getEnvStr("PORT", "8080"),
		BasePath:                   NormalizeBasePath(os.Getenv("BASE_PATH")),
		DBPath:                     getEnvStr("DB_PATH", "./data/dashboard.db"),
		BackupDir:                  getEnvStr("BACKUP_DIR", "./data/backups"),
		BackupIntervalHours:        getEnvInt("BACKUP_INTERVAL_HOURS", 24),
		BackupRetentionCount:       getEnvInt("BACKUP_RETENTION_COUNT", 7),
		HealthCheckIntervalMinutes: getEnvInt("HEALTH_CHECK_INTERVAL_MINUTES", 5),
	}
}

// NormalizeBasePath ensures non-empty paths start with a single '/' and never end with '/'.
// Root-only values ("", "/") normalize to "".
func NormalizeBasePath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		return ""
	}
	return "/" + trimmed
}

func getEnvStr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
