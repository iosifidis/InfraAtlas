package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"infraatlas/internal/database"
	"infraatlas/internal/services"
)

func TestBackupHandlersAndPathTraversal(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "handlers-backup.db")
	if err := database.InitDB(dbPath); err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })

	backupDir := filepath.Join(t.TempDir(), "backups")
	bm, err := services.NewBackupManager(database.DB, backupDir, time.Hour, 7)
	if err != nil {
		t.Fatalf("NewBackupManager failed: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/backups", handleListBackups(bm))
	mux.HandleFunc("POST /api/backups/now", handleBackupNow(bm))
	mux.HandleFunc("GET /api/backups/download/{filename}", handleBackupFileDownload(bm))

	// 1. Trigger immediate backup -> 201 Created
	rrNow := httptest.NewRecorder()
	mux.ServeHTTP(rrNow, httptest.NewRequest(http.MethodPost, "/api/backups/now", nil))
	if rrNow.Code != http.StatusCreated {
		t.Fatalf("POST /api/backups/now status = %d; body=%s", rrNow.Code, rrNow.Body.String())
	}

	var created services.BackupInfo
	if err := json.Unmarshal(rrNow.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Filename == "" || created.SizeBytes <= 0 {
		t.Fatalf("unexpected BackupInfo: %+v", created)
	}

	// 2. List backups -> 200 OK with 1 entry
	rrList := httptest.NewRecorder()
	mux.ServeHTTP(rrList, httptest.NewRequest(http.MethodGet, "/api/backups", nil))
	if rrList.Code != http.StatusOK {
		t.Fatalf("GET /api/backups status = %d", rrList.Code)
	}
	var list []services.BackupInfo
	if err := json.Unmarshal(rrList.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Filename != created.Filename {
		t.Errorf("unexpected backup list: %+v", list)
	}

	// 3. Download valid backup -> 200 OK with SQLite magic header
	rrDL := httptest.NewRecorder()
	mux.ServeHTTP(rrDL, httptest.NewRequest(http.MethodGet, "/api/backups/download/"+created.Filename, nil))
	if rrDL.Code != http.StatusOK {
		t.Fatalf("GET /api/backups/download/%s status = %d", created.Filename, rrDL.Code)
	}
	if !bytes.HasPrefix(rrDL.Body.Bytes(), []byte("SQLite format 3\x00")) {
		t.Errorf("downloaded file does not start with SQLite header")
	}

	// 4. Path traversal attempts -> blocked (400/404, or 307 redirect away from download handler)
	traversalPaths := []string{
		"/api/backups/download/..%2F..%2Fdashboard.db",
		"/api/backups/download/not-a-backup.db",
		"/api/backups/download/infraatlas-backup-missing.db",
	}
	for _, p := range traversalPaths {
		rrBad := httptest.NewRecorder()
		mux.ServeHTTP(rrBad, httptest.NewRequest(http.MethodGet, p, nil))
		if rrBad.Code != http.StatusBadRequest && rrBad.Code != http.StatusNotFound {
			t.Errorf("expected 400 or 404 for %q, got %d", p, rrBad.Code)
		}
	}

	// Direct handler invocation with raw ".." path value -> 400 Bad Request
	reqDirect := httptest.NewRequest(http.MethodGet, "/api/backups/download/x", nil)
	reqDirect.SetPathValue("filename", "../../dashboard.db")
	rrDirect := httptest.NewRecorder()
	handleBackupFileDownload(bm)(rrDirect, reqDirect)
	if rrDirect.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for raw traversal filename, got %d", rrDirect.Code)
	}
}
