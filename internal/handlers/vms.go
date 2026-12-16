package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"infraatlas/internal/database"
	"infraatlas/internal/models"
	"infraatlas/internal/services"
)

func parseIntQueryParam(val string) *int {
	if val == "" {
		return nil
	}
	if n, err := strconv.Atoi(val); err == nil {
		return &n
	}
	return nil
}

func parseVMFilter(r *http.Request) models.VMFilter {
	q := r.URL.Query()
	var clusterID int64
	if cid := q.Get("cluster_id"); cid != "" {
		clusterID, _ = strconv.ParseInt(cid, 10, 64)
	}
	return models.VMFilter{
		ClusterID:   clusterID,
		InUse:       parseIntQueryParam(q.Get("in_use")),
		IsImportant: parseIntQueryParam(q.Get("is_important")),
		Monitored:   parseIntQueryParam(q.Get("monitored")),
		Ansible:     parseIntQueryParam(q.Get("ansible")),
		Docker:      parseIntQueryParam(q.Get("docker")),
		Search:      q.Get("search"),
	}
}

// handleVMs manages listing and creating Virtual Machines.
func handleVMs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		vms, err := database.GetVMs(parseVMFilter(r))
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respondWithJSON(w, http.StatusOK, vms)

	case http.MethodPost:
		var v models.VM
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
			respondWithError(w, http.StatusBadRequest, "Invalid request body")
			return
		}
		v.Name = strings.TrimSpace(v.Name)
		if v.Name == "" || v.ClusterID == 0 {
			respondWithError(w, http.StatusBadRequest, "VM name and Cluster ID are required")
			return
		}
		if err := database.CreateVM(&v); err != nil {
			respondWithError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respondWithJSON(w, http.StatusCreated, v)

	default:
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// handleVMDetail manages getting, updating, patching upgrade flags, and deleting a single VM.
func handleVMDetail(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid VM ID")
		return
	}

	switch r.Method {
	case http.MethodGet:
		v, err := database.GetVM(id)
		if err != nil {
			respondWithError(w, http.StatusNotFound, "VM not found")
			return
		}
		respondWithJSON(w, http.StatusOK, v)

	case http.MethodPut:
		var v models.VM
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
			respondWithError(w, http.StatusBadRequest, "Invalid request body")
			return
		}
		v.ID = id
		v.Name = strings.TrimSpace(v.Name)
		if v.Name == "" || v.ClusterID == 0 {
			respondWithError(w, http.StatusBadRequest, "VM name and Cluster ID are required")
			return
		}
		if err := database.UpdateVM(&v); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				respondWithError(w, http.StatusNotFound, "VM not found")
				return
			}
			respondWithError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respondWithJSON(w, http.StatusOK, v)

	case http.MethodPatch:
		var patch struct {
			OSUpgrade  *int `json:"os_upgrade"`
			AppUpgrade *int `json:"app_upgrade"`
		}
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			respondWithError(w, http.StatusBadRequest, "Invalid request body")
			return
		}
		current, err := database.GetVM(id)
		if err != nil {
			respondWithError(w, http.StatusNotFound, "VM not found")
			return
		}
		osUpgrade := current.OSUpgrade
		appUpgrade := current.AppUpgrade
		if patch.OSUpgrade != nil {
			osUpgrade = *patch.OSUpgrade
		}
		if patch.AppUpgrade != nil {
			appUpgrade = *patch.AppUpgrade
		}
		if err := database.PatchVMUpgradeFlags(id, osUpgrade, appUpgrade); err != nil {
			respondWithError(w, http.StatusInternalServerError, err.Error())
			return
		}
		current.OSUpgrade = osUpgrade
		current.AppUpgrade = appUpgrade
		respondWithJSON(w, http.StatusOK, current)

	case http.MethodDelete:
		if err := database.DeleteVM(id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				respondWithError(w, http.StatusNotFound, "VM not found")
				return
			}
			respondWithError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respondWithJSON(w, http.StatusOK, map[string]string{"message": "VM deleted"})

	default:
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// handleVMHealthCheck triggers an immediate health check for a single VM.
func handleVMHealthCheck(hc *services.HealthChecker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}
		if hc == nil {
			respondWithError(w, http.StatusServiceUnavailable, "Health checker not configured")
			return
		}

		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "Invalid VM ID")
			return
		}

		vm, err := database.GetVM(id)
		if err != nil {
			respondWithError(w, http.StatusNotFound, "VM not found")
			return
		}

		hc.CheckVM(r.Context(), vm)
		updated, err := database.GetVM(id)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respondWithJSON(w, http.StatusOK, updated)
	}
}
