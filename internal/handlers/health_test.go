package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"infraatlas"
	"infraatlas/internal/database"
	"infraatlas/internal/models"
	"infraatlas/internal/services"
)

func TestHealthEndpoint(t *testing.T) {
	setupTestDB(t)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	HandleHealth(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp models.HealthResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode health response: %v", err)
	}
	if resp.Status != "ok" || resp.DB != "online" || resp.Version != AppVersion {
		t.Errorf("unexpected health response: %+v", resp)
	}

	// Simulate closed DB -> 503 Service Unavailable
	_ = database.CloseDB()
	rrDown := httptest.NewRecorder()
	HandleHealth(rrDown, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rrDown.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 Service Unavailable when DB is closed, got %d", rrDown.Code)
	}
}

func TestVMHealthCheckAndCheckAllHandlers(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "health-handlers.db")
	if err := database.InitDB(dbPath); err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })

	c := &models.Cluster{Name: "HealthCluster"}
	if err := database.CreateCluster(c); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	vm := &models.VM{
		ClusterID: c.ID,
		Name:      "web-health",
		InUse:     1,
		URL:       srv.URL,
	}
	if err := database.CreateVM(vm); err != nil {
		t.Fatal(err)
	}

	hc := services.NewHealthChecker(database.DB, time.Minute)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/vms/{id}/check", handleVMHealthCheck(hc))
	mux.HandleFunc("POST /api/health/check-all", handleHealthCheckAll(hc))

	// Single VM check
	rrSingle := httptest.NewRecorder()
	mux.ServeHTTP(rrSingle, httptest.NewRequest(http.MethodPost, "/api/vms/1/check", nil))
	if rrSingle.Code != http.StatusOK {
		t.Fatalf("POST /api/vms/1/check status = %d; body=%s", rrSingle.Code, rrSingle.Body.String())
	}
	var updated models.VM
	if err := json.Unmarshal(rrSingle.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.HealthStatus != "up" || updated.LastCheckAt == nil {
		t.Errorf("expected health_status=\"up\" and last_check_at set, got %+v", updated)
	}

	// Check-all sweep
	rrAll := httptest.NewRecorder()
	mux.ServeHTTP(rrAll, httptest.NewRequest(http.MethodPost, "/api/health/check-all", nil))
	if rrAll.Code != http.StatusOK {
		t.Fatalf("POST /api/health/check-all status = %d; body=%s", rrAll.Code, rrAll.Body.String())
	}
	var sweepResp map[string]interface{}
	if err := json.Unmarshal(rrAll.Body.Bytes(), &sweepResp); err != nil {
		t.Fatal(err)
	}
	if sweepResp["checked_vms"] != float64(1) {
		t.Errorf("expected checked_vms=1, got %v", sweepResp["checked_vms"])
	}
}

func TestSecurityHeadersAndErrorSanitization(t *testing.T) {
	setupTestDB(t)

	router := NewRouter(infraatlas.StaticFS, "8080", "", nil, nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/health", nil))

	if got := rr.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q; want %q", got, "nosniff")
	}
	if got := rr.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("X-Frame-Options = %q; want %q", got, "SAMEORIGIN")
	}
	if got := rr.Header().Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
		t.Errorf("Referrer-Policy = %q; want %q", got, "strict-origin-when-cross-origin")
	}

	rrErr := httptest.NewRecorder()
	respondWithInternalError(rrErr, "test failure", errors.New("SQLITE_BUSY: secret internal path /var/lib/secret.db"))
	if rrErr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 status, got %d", rrErr.Code)
	}
	if strings.Contains(rrErr.Body.String(), "SQLITE_BUSY") || strings.Contains(rrErr.Body.String(), "secret.db") {
		t.Errorf("internal error details leaked to HTTP client: %s", rrErr.Body.String())
	}
}
