package services

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// BackupInfo describes a stored SQLite backup file.
type BackupInfo struct {
	Filename  string    `json:"filename"`
	SizeBytes int64     `json:"size_bytes"`
	CreatedAt time.Time `json:"created_at"`
}

// BackupManager handles atomic SQLite backups via VACUUM INTO, listing, and retention pruning.
type BackupManager struct {
	db             *sql.DB
	backupDir      string
	interval       time.Duration
	retentionCount int
	mu             sync.Mutex
}

// NewBackupManager creates a BackupManager and ensures backupDir exists.
func NewBackupManager(db *sql.DB, backupDir string, interval time.Duration, retentionCount int) (*BackupManager, error) {
	if backupDir == "" {
		backupDir = "./data/backups"
	}
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return nil, fmt.Errorf("create backup directory: %w", err)
	}
	return &BackupManager{
		db:             db,
		backupDir:      backupDir,
		interval:       interval,
		retentionCount: retentionCount,
	}, nil
}

// BackupDir returns the configured backup directory path.
func (bm *BackupManager) BackupDir() string {
	return bm.backupDir
}

// CreateBackup creates an atomic SQLite snapshot using VACUUM INTO and prunes old backups.
func (bm *BackupManager) CreateBackup() (BackupInfo, error) {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	if bm.db == nil {
		return BackupInfo{}, fmt.Errorf("database is not initialized")
	}

	if err := os.MkdirAll(bm.backupDir, 0755); err != nil {
		return BackupInfo{}, fmt.Errorf("ensure backup directory: %w", err)
	}

	now := time.Now()
	baseName := fmt.Sprintf("infraatlas-backup-%s", now.Format("20060102-150405"))
	filename := baseName + ".db"
	targetPath := filepath.Join(bm.backupDir, filename)

	// Avoid collisions on rapid consecutive manual triggers within the same second
	for seq := 1; ; seq++ {
		if _, err := os.Stat(targetPath); os.IsNotExist(err) {
			break
		}
		filename = fmt.Sprintf("%s-%03d.db", baseName, seq)
		targetPath = filepath.Join(bm.backupDir, filename)
		if seq > 999 {
			return BackupInfo{}, fmt.Errorf("failed to allocate unique backup filename")
		}
	}

	absDir, err := filepath.Abs(bm.backupDir)
	if err != nil {
		return BackupInfo{}, err
	}
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return BackupInfo{}, err
	}
	if !strings.HasPrefix(absTarget, absDir+string(os.PathSeparator)) {
		return BackupInfo{}, fmt.Errorf("invalid backup target path")
	}

	escapedPath := strings.ReplaceAll(absTarget, "'", "''")
	if _, err := bm.db.Exec(fmt.Sprintf("VACUUM INTO '%s';", escapedPath)); err != nil {
		return BackupInfo{}, fmt.Errorf("vacuum into backup: %w", err)
	}

	info, err := os.Stat(absTarget)
	if err != nil {
		return BackupInfo{}, fmt.Errorf("stat backup file: %w", err)
	}
	if info.Size() == 0 {
		return BackupInfo{}, fmt.Errorf("generated backup file is empty")
	}

	if err := bm.pruneOldBackupsLocked(); err != nil {
		slog.Warn("backup retention cleanup failed", "error", err)
	}

	return BackupInfo{
		Filename:  filename,
		SizeBytes: info.Size(),
		CreatedAt: info.ModTime(),
	}, nil
}

// ListBackups returns all matching backup files sorted newest-first.
func (bm *BackupManager) ListBackups() ([]BackupInfo, error) {
	bm.mu.Lock()
	defer bm.mu.Unlock()
	return bm.listBackupsLocked()
}

func (bm *BackupManager) listBackupsLocked() ([]BackupInfo, error) {
	entries, err := os.ReadDir(bm.backupDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []BackupInfo{}, nil
		}
		return nil, err
	}

	backups := make([]BackupInfo, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, "infraatlas-backup-") || !strings.HasSuffix(name, ".db") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		backups = append(backups, BackupInfo{
			Filename:  name,
			SizeBytes: info.Size(),
			CreatedAt: info.ModTime(),
		})
	}

	sort.Slice(backups, func(i, j int) bool {
		if !backups[i].CreatedAt.Equal(backups[j].CreatedAt) {
			return backups[i].CreatedAt.After(backups[j].CreatedAt)
		}
		return backups[i].Filename > backups[j].Filename
	})

	return backups, nil
}

// PruneOldBackups removes backup files exceeding retentionCount (keeping the newest).
func (bm *BackupManager) PruneOldBackups() error {
	bm.mu.Lock()
	defer bm.mu.Unlock()
	return bm.pruneOldBackupsLocked()
}

func (bm *BackupManager) pruneOldBackupsLocked() error {
	if bm.retentionCount <= 0 {
		return nil
	}
	backups, err := bm.listBackupsLocked()
	if err != nil {
		return err
	}
	if len(backups) <= bm.retentionCount {
		return nil
	}
	for _, old := range backups[bm.retentionCount:] {
		if err := os.Remove(filepath.Join(bm.backupDir, old.Filename)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// Start runs the scheduled backup ticker in the background until ctx is cancelled.
func (bm *BackupManager) Start(ctx context.Context) {
	if bm.interval <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(bm.interval)
		defer ticker.Stop()

		slog.Info("scheduled SQLite backup worker started", "interval", bm.interval.String(), "dir", bm.backupDir, "retention", bm.retentionCount)
		for {
			select {
			case <-ctx.Done():
				slog.Info("scheduled SQLite backup worker stopped")
				return
			case <-ticker.C:
				info, err := bm.CreateBackup()
				if err != nil {
					slog.Error("scheduled SQLite backup failed", "error", err)
				} else {
					slog.Info("scheduled SQLite backup completed", "filename", info.Filename, "size_bytes", info.SizeBytes)
				}
			}
		}
	}()
}
