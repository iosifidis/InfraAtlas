package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"

	"infraatlas/internal/database"
)

// handleExportCSV exports VMs filtered list as UTF-8 BOM CSV.
func handleExportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	vms, err := database.GetVMs(parseVMFilter(r))
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=vms-report-%s.csv", time.Now().Format("2006-01-02")))

	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to write response")
		return
	}

	cw := csv.NewWriter(w)
	cw.Comma = ';'

	headers := []string{
		"Όνομα VM", "Cluster", "URL", "Σε Χρήση", "Σημαντικό", "Χρήση από Εμάς",
		"Ansible", "Docker", "CPU", "RAM", "Δίσκος", "Extra Δίσκος", "IPv4", "IPv6",
		"VPN", "Backup", "Monitored", "Αναβάθμιση OS", "Αναβάθμιση App", "OS", "OS Version", "Λογισμικό / Εκδόσεις", "Υπεύθυνος Επικοινωνίας", "Περιγραφή",
	}
	_ = cw.Write(headers)

	for _, v := range vms {
		var swParts []string
		for _, s := range v.Software {
			if s.Version != "" {
				swParts = append(swParts, fmt.Sprintf("%s %s", s.Name, s.Version))
			} else {
				swParts = append(swParts, s.Name)
			}
		}
		row := []string{
			v.Name,
			v.ClusterName,
			v.URL,
			boolToGreek(v.InUse),
			boolToGreek(v.IsImportant),
			boolToGreek(v.UsedByUs),
			boolToGreek(v.Ansible),
			boolToGreek(v.Docker),
			fmt.Sprintf("%.1f", v.CPU),
			fmt.Sprintf("%.1f", v.RAM),
			fmt.Sprintf("%.1f", v.Disk),
			fmt.Sprintf("%.1f", v.ExtraDisk),
			v.IPv4,
			v.IPv6,
			boolToGreek(v.VPN),
			v.Backup,
			boolToGreek(v.Monitored),
			boolToGreek(v.OSUpgrade),
			boolToGreek(v.AppUpgrade),
			v.OS,
			v.OSVersion,
			strings.Join(swParts, ", "),
			v.ContactPerson,
			v.Description,
		}
		_ = cw.Write(row)
	}
	cw.Flush()
}
