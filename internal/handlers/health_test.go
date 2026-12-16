package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"infraatlas/internal/database"
	"infraatlas/internal/models"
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
