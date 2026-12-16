package handlers

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"infraatlas/internal/database"
	"infraatlas/internal/models"
)

// canonicalCSVHeaders defines the single canonical ordered list of CSV columns for lossless round-trip export/import.
var canonicalCSVHeaders = []string{
	"cluster",
	"name",
	"urls",
	"in_use",
	"is_important",
	"is_internal",
	"cpu_cores",
	"ram_gb",
	"disk_gb",
	"extra_disk_gb",
	"ipv4",
	"ipv6",
	"vpn_access",
	"backup_status",
	"monitored",
	"os_name",
	"os_version",
	"needs_os_upgrade",
	"needs_app_upgrade",
	"contact_person",
	"description",
	"health_port",
}

// handleExportCSV exports VMs filtered list as UTF-8 BOM CSV using the canonical schema.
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

	// UTF-8 BOM for clean Excel/LibreOffice Calc decoding
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to write response")
		return
	}

	cw := csv.NewWriter(w)
	_ = cw.Write(canonicalCSVHeaders)

	for _, v := range vms {
		row := []string{
			v.ClusterName,
			v.Name,
			v.URL,
			formatBoolCSV(v.InUse),
			formatBoolCSV(v.IsImportant),
			formatBoolCSV(v.IsInternal),
			formatFloatCSV(v.CPU),
			formatFloatCSV(v.RAM),
			formatFloatCSV(v.Disk),
			formatFloatCSV(v.ExtraDisk),
			v.IPv4,
			v.IPv6,
			formatBoolCSV(v.VPN),
			v.Backup,
			formatBoolCSV(v.Monitored),
			v.OS,
			v.OSVersion,
			formatBoolCSV(v.OSUpgrade),
			formatBoolCSV(v.AppUpgrade),
			v.ContactPerson,
			v.Description,
			strconv.Itoa(v.HealthPort),
		}
		_ = cw.Write(row)
	}
	cw.Flush()
}

// handleImportCSV parses either Canonical Header CSV or Legacy Section-Header CSV and upserts VMs transactionally.
func handleImportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 10<<20) // 10 MB limit

	var content string
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		file, _, err := r.FormFile("file")
		if err != nil {
			file, _, err = r.FormFile("csv")
		}
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "Failed to get uploaded CSV file")
			return
		}
		defer file.Close()
		b, err := io.ReadAll(file)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Failed to read uploaded CSV file")
			return
		}
		content = string(b)
	} else {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "Failed to read request body")
			return
		}
		content = string(b)
	}

	items, skipped, rowErrors, err := parseSmartCSV(content)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Failed to parse CSV: "+err.Error())
		return
	}

	created, updated, err := database.UpsertVMsTransactional(items)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to save VMs: "+err.Error())
		return
	}

	if rowErrors == nil {
		rowErrors = []string{}
	}

	respondWithJSON(w, http.StatusOK, models.CSVImportResult{
		Created: created,
		Updated: updated,
		Skipped: skipped,
		Errors:  rowErrors,
	})
}

func formatBoolCSV(val int) string {
	if val == 1 {
		return "true"
	}
	return "false"
}

func formatFloatCSV(val float64) string {
	return strconv.FormatFloat(val, 'f', -1, 64)
}

func parseFlexibleBool(raw string) (int, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "true", "1", "yes", "ναι", "nai", "x", "✓":
		return 1, true
	case "false", "0", "no", "όχι", "οχι", "oxi", "":
		return 0, true
	default:
		return 0, false
	}
}

func detectCSVDelimiter(content string) rune {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		commas := countOutsideQuotes(trimmed, ',')
		semicolons := countOutsideQuotes(trimmed, ';')
		if semicolons > commas {
			return ';'
		}
		return ','
	}
	return ','
}

func countOutsideQuotes(line string, target rune) int {
	inQuotes := false
	count := 0
	for _, r := range line {
		if r == '"' {
			inQuotes = !inQuotes
		} else if !inQuotes && r == target {
			count++
		}
	}
	return count
}

func isCanonicalHeaderRow(row []string) bool {
	hasName := false
	hasSecondary := false
	for _, cell := range row {
		col := strings.ToLower(strings.TrimSpace(cell))
		if col == "name" {
			hasName = true
		}
		if col == "cluster" || col == "ipv4" || col == "cpu_cores" {
			hasSecondary = true
		}
	}
	return hasName && hasSecondary
}

func parseSmartCSV(content string) ([]models.CSVImportItem, int, []string, error) {
	// Strip leading UTF-8 BOM
	content = strings.TrimPrefix(content, "\uFEFF")
	content = strings.TrimPrefix(content, "\xEF\xBB\xBF")

	if strings.TrimSpace(content) == "" {
		return nil, 0, nil, fmt.Errorf("empty CSV content")
	}

	delim := detectCSVDelimiter(content)
	reader := csv.NewReader(strings.NewReader(content))
	reader.Comma = delim
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	records, err := reader.ReadAll()
	if err != nil {
		return nil, 0, nil, err
	}

	// Find first non-empty row
	firstIdx := -1
	for i, rec := range records {
		if !isEmptyRecord(rec) {
			firstIdx = i
			break
		}
	}
	if firstIdx == -1 {
		return nil, 0, nil, fmt.Errorf("no records found")
	}

	if isCanonicalHeaderRow(records[firstIdx]) {
		return parseCanonicalCSV(records, firstIdx)
	}
	return parseLegacySectionCSV(records)
}

func isEmptyRecord(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func parseCanonicalCSV(records [][]string, headerIdx int) ([]models.CSVImportItem, int, []string, error) {
	headerMap := make(map[string]int)
	for idx, col := range records[headerIdx] {
		key := strings.ToLower(strings.TrimSpace(col))
		if key != "" {
			headerMap[key] = idx
		}
	}

	getField := func(rec []string, key string) string {
		idx, ok := headerMap[key]
		if !ok || idx >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[idx])
	}

	var items []models.CSVImportItem
	var rowErrors []string
	skipped := 0

	for i := headerIdx + 1; i < len(records); i++ {
		rec := records[i]
		if isEmptyRecord(rec) {
			continue
		}
		rowNum := i + 1

		name := getField(rec, "name")
		if name == "" {
			skipped++
			rowErrors = append(rowErrors, fmt.Sprintf("Row %d: missing required name", rowNum))
			continue
		}

		clusterName := getField(rec, "cluster")
		if clusterName == "" {
			clusterName = "Default"
		}

		var vm models.VM
		vm.Name = name
		vm.URL = getField(rec, "urls")
		if vm.URL == "" {
			vm.URL = getField(rec, "url")
		}
		vm.IPv4 = getField(rec, "ipv4")
		vm.IPv6 = getField(rec, "ipv6")
		vm.Backup = getField(rec, "backup_status")
		vm.OS = getField(rec, "os_name")
		vm.OSVersion = getField(rec, "os_version")
		vm.ContactPerson = getField(rec, "contact_person")
		vm.Description = getField(rec, "description")
		vm.UsedByUs = 1

		rowInvalid := false
		parseBoolField := func(col string, target *int) {
			raw := getField(rec, col)
			val, ok := parseFlexibleBool(raw)
			if !ok {
				rowErrors = append(rowErrors, fmt.Sprintf("Row %d: invalid %s %q", rowNum, col, raw))
				rowInvalid = true
				return
			}
			*target = val
		}

		parseBoolField("in_use", &vm.InUse)
		parseBoolField("is_important", &vm.IsImportant)
		parseBoolField("is_internal", &vm.IsInternal)
		parseBoolField("vpn_access", &vm.VPN)
		parseBoolField("monitored", &vm.Monitored)
		parseBoolField("needs_os_upgrade", &vm.OSUpgrade)
		parseBoolField("needs_app_upgrade", &vm.AppUpgrade)

		parseFloatField := func(col string, target *float64) {
			raw := getField(rec, col)
			if raw == "" {
				return
			}
			num, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				rowErrors = append(rowErrors, fmt.Sprintf("Row %d: invalid %s %q", rowNum, col, raw))
				rowInvalid = true
				return
			}
			*target = num
		}

		parseFloatField("cpu_cores", &vm.CPU)
		parseFloatField("ram_gb", &vm.RAM)
		parseFloatField("disk_gb", &vm.Disk)
		parseFloatField("extra_disk_gb", &vm.ExtraDisk)

		if hpRaw := getField(rec, "health_port"); hpRaw != "" {
			hp, err := strconv.Atoi(hpRaw)
			if err != nil || hp < 0 {
				rowErrors = append(rowErrors, fmt.Sprintf("Row %d: invalid health_port %q", rowNum, hpRaw))
				rowInvalid = true
			} else {
				vm.HealthPort = hp
			}
		}

		if rowInvalid {
			skipped++
			continue
		}

		items = append(items, models.CSVImportItem{
			RowNumber:   rowNum,
			ClusterName: clusterName,
			VM:          vm,
		})
	}

	return items, skipped, rowErrors, nil
}

func parseLegacySectionCSV(records [][]string) ([]models.CSVImportItem, int, []string, error) {
	var items []models.CSVImportItem
	currentCluster := "Default"

	for i, record := range records {
		if len(record) == 0 || isEmptyRecord(record) {
			continue
		}
		if i == 0 && strings.EqualFold(strings.TrimSpace(record[0]), "ONOMA") {
			continue
		}

		name := strings.TrimSpace(record[0])
		if name == "" {
			continue
		}

		isClusterHeader := true
		for colIdx := 1; colIdx < len(record); colIdx++ {
			if strings.TrimSpace(record[colIdx]) != "" {
				isClusterHeader = false
				break
			}
		}
		if isClusterHeader {
			currentCluster = name
			continue
		}

		clusterName := currentCluster
		if len(record) > 17 && strings.TrimSpace(record[17]) != "" {
			clusterName = strings.TrimSpace(record[17])
		}

		var vm models.VM
		vm.Name = name
		vm.UsedByUs = 1

		if len(record) > 1 {
			vm.URL = strings.TrimSpace(record[1])
		}
		if len(record) > 2 {
			val := strings.ToUpper(strings.TrimSpace(record[2]))
			if strings.Contains(val, "ΝΑΙ") || strings.Contains(val, "YES") || val == "1" {
				vm.InUse = 1
			}
		}
		if len(record) > 3 {
			val := strings.ToUpper(strings.TrimSpace(record[3]))
			if strings.Contains(val, "ΝΑΙ") || strings.Contains(val, "YES") || strings.Contains(val, "HIGH") || strings.Contains(val, "MEDIUM") {
				vm.IsImportant = 1
			}
		}
		if len(record) > 5 {
			if num, err := strconv.ParseFloat(strings.TrimSpace(record[5]), 64); err == nil {
				vm.CPU = num
			}
		}
		if len(record) > 6 {
			if num, err := strconv.ParseFloat(strings.TrimSpace(record[6]), 64); err == nil {
				vm.RAM = num
			}
		}
		if len(record) > 7 {
			if num, err := strconv.ParseFloat(strings.TrimSpace(record[7]), 64); err == nil {
				vm.Disk = num
			}
		}
		if len(record) > 8 {
			val := strings.TrimSpace(record[8])
			if num, err := strconv.ParseFloat(val, 64); err == nil {
				vm.ExtraDisk = num
			} else if strings.Contains(val, "+") {
				var sum float64
				for _, p := range strings.Split(val, "+") {
					if n, e := strconv.ParseFloat(strings.TrimSpace(p), 64); e == nil {
						sum += n
					}
				}
				vm.ExtraDisk = sum
			}
		}
		if len(record) > 9 {
			vm.IPv4 = strings.TrimSpace(record[9])
		}
		if len(record) > 10 {
			vm.IPv6 = strings.TrimSpace(record[10])
		}
		if len(record) > 11 {
			val := strings.ToUpper(strings.TrimSpace(record[11]))
			if val != "" && !strings.Contains(val, "OXI") && !strings.Contains(val, "ΟΧΙ") && val != "0" {
				vm.VPN = 1
			}
		}
		if len(record) > 12 {
			vm.Backup = strings.TrimSpace(record[12])
		}
		if len(record) > 13 {
			val := strings.ToUpper(strings.TrimSpace(record[13]))
			if val != "" && !strings.Contains(val, "OXI") && !strings.Contains(val, "ΟΧΙ") {
				vm.Monitored = 1
			}
		}
		if len(record) > 14 {
			vm.OS = strings.TrimSpace(record[14])
		}
		if len(record) > 15 {
			vm.OSVersion = strings.TrimSpace(record[15])
		}
		if len(record) > 18 {
			vm.ContactPerson = strings.TrimSpace(record[18])
		}
		if len(record) > 19 {
			vm.Description = strings.TrimSpace(record[19])
		}

		items = append(items, models.CSVImportItem{
			RowNumber:   i + 1,
			ClusterName: clusterName,
			VM:          vm,
		})
	}

	return items, 0, []string{}, nil
}
