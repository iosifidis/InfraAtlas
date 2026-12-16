package handlers

import (
	"net/http"

	"infraatlas/internal/database"
	"infraatlas/internal/models"
	"infraatlas/internal/services"
)

const AppVersion = "2.0.0"

// HandleHealth serves the public GET /health endpoint for monitoring tools (e.g. Uptime Kuma).
func HandleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	if database.DB == nil {
		respondWithJSON(w, http.StatusServiceUnavailable, models.HealthResponse{
			Status:  "error",
			DB:      "offline",
			Version: AppVersion,
		})
		return
	}

	if err := database.DB.Ping(); err != nil {
		respondWithJSON(w, http.StatusServiceUnavailable, models.HealthResponse{
			Status:  "error",
			DB:      "offline",
			Version: AppVersion,
		})
		return
	}

	respondWithJSON(w, http.StatusOK, models.HealthResponse{
		Status:  "ok",
		DB:      "online",
		Version: AppVersion,
	})
}

// handleHealthCheckAll triggers an immediate full health check sweep across active VMs and DNS records.
func handleHealthCheckAll(hc *services.HealthChecker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}
		if hc == nil {
			respondWithError(w, http.StatusServiceUnavailable, "Health checker not configured")
			return
		}

		checkedVMs, checkedDNS, err := hc.RunAll(r.Context())
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, err.Error())
			return
		}

		respondWithJSON(w, http.StatusOK, map[string]interface{}{
			"message":     "Ο έλεγχος υγείας ολοκληρώθηκε",
			"checked_vms": checkedVMs,
			"checked_dns": checkedDNS,
		})
	}
}
