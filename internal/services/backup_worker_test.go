package services

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"infraatlas/internal/database"

	_ "modernc.org/sqlite"
)

func TestBackupCreateUnderConcurrentWritesAndIntegrity(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "concurrent.db")
	if err := database.InitDB(dbPath); err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })

	// Seed initial cluster
	if _, err := database.DB.Exec(`INSERT INTO clusters (name, description) VALUES ('Cluster-1', 'Test')`); err != nil {
		t.Fatal(err)
	}

	backupDir := filepath.Join(t.TempDir(), "backups")
	bm, err := NewBackupManager(database.DB, backupDir, time.Hour, 7)
	if err != nil {
		t.Fatalf("NewBackupManager failed: %v", err)
	}

	// Start concurrent writers while creating a backup
	var wg sync.WaitGroup
	errCh := make(chan error, 20)
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 5; i++ {
				_, execErr := database.DB.Exec(
					`INSERT INTO vms (cluster_id, name, cpu, ram) VALUES (1, ?, 2, 4)`,
					fmt.Sprintf("vm-%d-%d", worker, i),
				)
				if execErr != nil {
					errCh <- execErr
					return
				}
			}
		}(g)
	}

	info, err := bm.CreateBackup()
	wg.Wait()
	close(errCh)

	for wErr := range errCh {
		t.Errorf("concurrent write failed: %v", wErr)
	}
	if err != nil {
		t.Fatalf("CreateBackup failed under concurrent writes: %v", err)
	}
	if info.SizeBytes <= 0 {
		t.Errorf("expected non-empty backup, got %d bytes", info.SizeBytes)
	}

	// Verify integrity and row count of the backup file
	bPath := filepath.Join(backupDir, info.Filename)
	bDB, err := sql.Open("sqlite", bPath)
	if err != nil {
		t.Fatalf("open backup file failed: %v", err)
	}
	defer bDB.Close()

	var integrity string
	if err := bDB.QueryRow(`PRAGMA integrity_check;`).Scan(&integrity); err != nil || integrity != "ok" {
		t.Errorf("PRAGMA integrity_check = %q (err=%v); want \"ok\"", integrity, err)
	}

	var clusterCount int
	if err := bDB.QueryRow(`SELECT COUNT(*) FROM clusters`).Scan(&clusterCount); err != nil || clusterCount != 1 {
		t.Errorf("expected 1 cluster in backup, got %d (err=%v)", clusterCount, err)
	}
}

func TestPruneOldBackupsRetention(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "prune.db")
	if err := database.InitDB(dbPath); err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })

	backupDir := filepath.Join(t.TempDir(), "backups")
	bm, err := NewBackupManager(database.DB, backupDir, time.Hour, 3)
	if err != nil {
		t.Fatalf("NewBackupManager failed: %v", err)
	}

	var createdNames []string
	for i := 0; i < 5; i++ {
		info, err := bm.CreateBackup()
		if err != nil {
			t.Fatalf("CreateBackup #%d failed: %v", i, err)
		}
		createdNames = append(createdNames, info.Filename)
		time.Sleep(15 * time.Millisecond)
	}

	list, err := bm.ListBackups()
	if err != nil {
		t.Fatalf("ListBackups failed: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 retained backups, got %d: %+v", len(list), list)
	}

	// Newest 3 should remain (createdNames[4], createdNames[3], createdNames[2])
	expected := map[string]bool{
		createdNames[4]: true,
		createdNames[3]: true,
		createdNames[2]: true,
	}
	for _, b := range list {
		if !expected[b.Filename] {
			t.Errorf("unexpected retained backup %q (expected only newest 3: %v)", b.Filename, expected)
		}
	}
}
