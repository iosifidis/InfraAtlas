package handlers

import (
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"log"
	"net/http"
	"strings"

	"infraatlas/internal/config"
	"infraatlas/internal/services"
)

// NewRouter sets up all public, authenticated, and static routes with BasePath support.
func NewRouter(staticFS embed.FS, port, basePath string, backupMgr *services.BackupManager, healthChecker *services.HealthChecker) http.Handler {
	startSessionCleanup()
	PrimeSetupCache()

	normBasePath := config.NormalizeBasePath(basePath)

	subFS, err := fs.Sub(staticFS, "static")
	if err != nil {
		log.Fatalf("Failed to sub-embed static folder: %v", err)
	}
	rawIndexBytes, err := fs.ReadFile(subFS, "index.html")
	if err != nil {
		log.Fatalf("Failed to read embedded index.html: %v", err)
	}
	injectedIndex := injectBasePathHTML(string(rawIndexBytes), normBasePath)
	fileServer := http.FileServer(http.FS(subFS))

	mux := http.NewServeMux()

	// Public Health Endpoint
	mux.HandleFunc("GET /health", HandleHealth)

	// Auth Public/Status Endpoints
	mux.HandleFunc("GET /api/auth/status", handleAuthStatus)
	mux.HandleFunc("POST /api/auth/setup", handleAuthSetup(normBasePath))
	mux.HandleFunc("POST /api/auth/login", handleAuthLogin(normBasePath))
	mux.HandleFunc("POST /api/auth/logout", handleAuthLogout(normBasePath))

	// Protected API Multiplexer
	apiMux := http.NewServeMux()
	apiMux.HandleFunc("GET /api/auth/profile", handleAuthProfile)
	apiMux.HandleFunc("POST /api/auth/profile", handleAuthProfile)
	apiMux.HandleFunc("PUT /api/auth/profile", handleAuthProfile)

	// Clusters API
	apiMux.HandleFunc("GET /api/clusters", handleClusters)
	apiMux.HandleFunc("POST /api/clusters", handleClusters)
	apiMux.HandleFunc("GET /api/clusters/{id}", handleClusterDetail)
	apiMux.HandleFunc("PUT /api/clusters/{id}", handleClusterDetail)
	apiMux.HandleFunc("DELETE /api/clusters/{id}", handleClusterDetail)

	// VMs API
	apiMux.HandleFunc("GET /api/vms", handleVMs)
	apiMux.HandleFunc("POST /api/vms", handleVMs)
	apiMux.HandleFunc("POST /api/vms/sync", handleVMSync)
	apiMux.HandleFunc("GET /api/vms/{id}", handleVMDetail)
	apiMux.HandleFunc("PUT /api/vms/{id}", handleVMDetail)
	apiMux.HandleFunc("PATCH /api/vms/{id}", handleVMDetail)
	apiMux.HandleFunc("DELETE /api/vms/{id}", handleVMDetail)
	apiMux.HandleFunc("POST /api/vms/{id}/check", handleVMHealthCheck(healthChecker))

	// Active Health Sweep API
	apiMux.HandleFunc("POST /api/health/check-all", handleHealthCheckAll(healthChecker))

	// Ansible Integration API (Optional)
	apiMux.HandleFunc("GET /api/ansible/status", handleAnsibleStatus)
	apiMux.HandleFunc("GET /api/ansible/inventory", handleAnsibleInventory)
	apiMux.HandleFunc("POST /api/ansible/sync", handleAnsibleRun(port))
	apiMux.HandleFunc("POST /api/settings/token", handleAPITokenGenerate)

	// Stats, Settings, Backup and Export/Import APIs
	apiMux.HandleFunc("GET /api/stats", handleStats)
	apiMux.HandleFunc("GET /api/settings", handleSettings)
	apiMux.HandleFunc("POST /api/settings", handleSettings)
	apiMux.HandleFunc("GET /api/csv/export", handleExportCSV)
	apiMux.HandleFunc("GET /api/export/csv", handleExportCSV)
	apiMux.HandleFunc("POST /api/csv/import", handleImportCSV)
	apiMux.HandleFunc("GET /api/backup", handleBackupDownload)
	apiMux.HandleFunc("POST /api/backup/restore", handleBackupRestore)
	apiMux.HandleFunc("GET /api/backups", handleListBackups(backupMgr))
	apiMux.HandleFunc("POST /api/backups/now", handleBackupNow(backupMgr))
	apiMux.HandleFunc("GET /api/backups/download/{filename}", handleBackupFileDownload(backupMgr))

	// DNS Records API
	apiMux.HandleFunc("GET /api/dns", handleDNSRecords)
	apiMux.HandleFunc("POST /api/dns", handleDNSRecords)
	apiMux.HandleFunc("POST /api/dns/import", handleDNSImport)
	apiMux.HandleFunc("GET /api/dns/{id}", handleDNSRecordDetail)
	apiMux.HandleFunc("PUT /api/dns/{id}", handleDNSRecordDetail)
	apiMux.HandleFunc("DELETE /api/dns/{id}", handleDNSRecordDetail)

	mux.Handle("/api/", AuthMiddleware(apiMux))

	staticHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")

		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(injectedIndex))
			return
		}
		fileServer.ServeHTTP(w, r)
	})
	mux.Handle("/", staticHandler)

	return SecurityHeadersMiddleware(BasePathMiddleware(normBasePath, mux))
}

func injectBasePathHTML(htmlContent, basePath string) string {
	jsBasePath, _ := json.Marshal(basePath)
	injection := fmt.Sprintf(
		"\n    <meta name=\"base-path\" content=\"%s\">\n    <script>window.__BASE_PATH__ = %s;</script>\n</head>",
		html.EscapeString(basePath),
		string(jsBasePath),
	)
	if strings.Contains(htmlContent, "</head>") {
		return strings.Replace(htmlContent, "</head>", injection, 1)
	}
	return htmlContent
}
