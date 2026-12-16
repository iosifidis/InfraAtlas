package handlers

import (
	"net/http"

	"infraatlas/internal/database"
	"infraatlas/internal/models"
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
