package services

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"infraatlas/internal/database"
	"infraatlas/internal/models"
)

func getClosedPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestHealthCheckerCheckVM(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "hc.db")
	if err := database.InitDB(dbPath); err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })

	if _, err := database.DB.Exec(`INSERT INTO clusters (id, name) VALUES (1, 'HC-Cluster')`); err != nil {
		t.Fatal(err)
	}

	okServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer okServer.Close()

	errServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer errServer.Close()

	tcpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcpLn.Close()
	go func() {
		for {
			c, err := tcpLn.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	tcpPort := tcpLn.Addr().(*net.TCPAddr).Port
	closedPort := getClosedPort(t)

	hc := NewHealthChecker(database.DB, time.Minute)
	ctx := context.Background()

	// 1. Healthy HTTP target -> "up"
	vmHTTPUp := models.VM{ClusterID: 1, Name: "http-up", InUse: 1, URL: okServer.URL}
	if err := database.CreateVM(&vmHTTPUp); err != nil {
		t.Fatal(err)
	}
	status, lat := hc.CheckVM(ctx, vmHTTPUp)
	if status != "up" || lat < 0 {
		t.Errorf("expected up with latency >= 0 for okServer, got status=%q lat=%d", status, lat)
	}

	// 2. Unhealthy HTTP 503 target -> "down"
	vmHTTPDown := models.VM{ClusterID: 1, Name: "http-down", InUse: 1, URL: errServer.URL}
	if err := database.CreateVM(&vmHTTPDown); err != nil {
		t.Fatal(err)
	}
	status, _ = hc.CheckVM(ctx, vmHTTPDown)
	if status != "down" {
		t.Errorf("expected down for 503 server, got %q", status)
	}

	// 3. Healthy TCP target -> "up"
	vmTCPUp := models.VM{ClusterID: 1, Name: "tcp-up", InUse: 1, IPv4: "127.0.0.1", HealthPort: tcpPort}
	if err := database.CreateVM(&vmTCPUp); err != nil {
		t.Fatal(err)
	}
	status, lat = hc.CheckVM(ctx, vmTCPUp)
	if status != "up" || lat < 0 {
		t.Errorf("expected up for open TCP port, got status=%q lat=%d", status, lat)
	}

	// 4. Closed TCP target -> "down"
	vmTCPDown := models.VM{ClusterID: 1, Name: "tcp-down", InUse: 1, IPv4: "127.0.0.1", HealthPort: closedPort}
	if err := database.CreateVM(&vmTCPDown); err != nil {
		t.Fatal(err)
	}
	status, _ = hc.CheckVM(ctx, vmTCPDown)
	if status != "down" {
		t.Errorf("expected down for closed TCP port, got %q", status)
	}

	// 5. Inactive VM (in_use = 0) -> "unknown"
	vmInactive := models.VM{ClusterID: 1, Name: "inactive", InUse: 0, URL: okServer.URL}
	if err := database.CreateVM(&vmInactive); err != nil {
		t.Fatal(err)
	}
	status, _ = hc.CheckVM(ctx, vmInactive)
	if status != "unknown" {
		t.Errorf("expected unknown for in_use=0 VM, got %q", status)
	}
}

func TestHealthCheckerRunAllConcurrency(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "hc-runall.db")
	if err := database.InitDB(dbPath); err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })

	if _, err := database.DB.Exec(`INSERT INTO clusters (id, name) VALUES (1, 'Batch')`); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized) // 401 should still be treated as "up"
	}))
	defer srv.Close()

	for i := 0; i < 15; i++ {
		vm := models.VM{
			ClusterID: 1,
			Name:      fmt.Sprintf("batch-vm-%d", i),
			InUse:     1,
			URL:       srv.URL + "/item/" + strconv.Itoa(i),
		}
		if err := database.CreateVM(&vm); err != nil {
			t.Fatal(err)
		}
	}

	hc := NewHealthChecker(database.DB, time.Minute)
	checkedVMs, _, err := hc.RunAll(context.Background())
	if err != nil {
		t.Fatalf("RunAll failed: %v", err)
	}
	if checkedVMs != 15 {
		t.Errorf("expected 15 checked VMs, got %d", checkedVMs)
	}

	vms, err := database.GetVMs(models.VMFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vms {
		if v.HealthStatus != "up" {
			t.Errorf("expected VM %s health_status=\"up\", got %q", v.Name, v.HealthStatus)
		}
		if v.LastCheckAt == nil {
			t.Errorf("expected VM %s last_check_at to be populated", v.Name)
		}
	}
}

func TestHealthCheckerRejectsInvalidSchemes(t *testing.T) {
	hc := NewHealthChecker(nil, time.Minute)
	if hc.probeHTTP(context.Background(), "ftp://example.com/file") {
		t.Errorf("expected ftp:// scheme to be rejected")
	}
	if hc.probeHTTP(context.Background(), "file:///etc/passwd") {
		t.Errorf("expected file:// scheme to be rejected")
	}
}
