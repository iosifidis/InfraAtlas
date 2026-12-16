package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"infraatlas/internal/database"
	"infraatlas/internal/models"
)

func TestCSVRoundTripAndIdempotency(t *testing.T) {
	setupTestDB(t)

	c1 := &models.Cluster{Name: "Κεντρικό Cluster", Description: "Main"}
	c2 := &models.Cluster{Name: "DMZ"}
	if err := database.CreateCluster(c1); err != nil {
		t.Fatal(err)
	}
	if err := database.CreateCluster(c2); err != nil {
		t.Fatal(err)
	}

	seedVMs := []*models.VM{
		{
			ClusterID:     c1.ID,
			Name:          "web-portal",
			URL:           "https://portal.example.gr, https://www.portal.example.gr",
			InUse:         1,
			IsImportant:   1,
			IsInternal:    0,
			CPU:           4,
			RAM:           16,
			Disk:          120,
			ExtraDisk:     50,
			IPv4:          "192.168.10.20",
			IPv6:          "2001:db8::20",
			VPN:           1,
			Backup:        "Daily PBS",
			Monitored:     1,
			OS:            "Ubuntu",
			OSVersion:     "24.04 LTS",
			OSUpgrade:     1,
			AppUpgrade:    0,
			ContactPerson: "Γιάννης Παπαδόπουλος",
			Description:   "Κύριος web server, με ελληνικά σχόλια",
			HealthPort:    443,
		},
		{
			ClusterID:     c2.ID,
			Name:          "internal-db",
			URL:           "",
			InUse:         1,
			IsImportant:   0,
			IsInternal:    1,
			CPU:           8,
			RAM:           32.5,
			Disk:          500,
			ExtraDisk:     250,
			IPv4:          "10.10.0.5",
			VPN:           0,
			Backup:        "Weekly",
			Monitored:     1,
			OS:            "Debian",
			OSVersion:     "12",
			OSUpgrade:     0,
			AppUpgrade:    1,
			ContactPerson: "Admin Team",
			Description:   "PostgreSQL primary",
			HealthPort:    5432,
		},
	}
	for _, vm := range seedVMs {
		if err := database.CreateVM(vm); err != nil {
			t.Fatalf("CreateVM(%s) failed: %v", vm.Name, err)
		}
	}

	// 1. Export CSV
	rrExport := httptest.NewRecorder()
	handleExportCSV(rrExport, httptest.NewRequest(http.MethodGet, "/api/csv/export", nil))
	if rrExport.Code != http.StatusOK {
		t.Fatalf("GET /api/csv/export status = %d", rrExport.Code)
	}
	exportedBytes := rrExport.Body.Bytes()
	if !bytes.HasPrefix(exportedBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Errorf("expected UTF-8 BOM prefix in exported CSV")
	}

	// 2. Wipe DB (fresh instance)
	_ = database.CloseDB()
	setupTestDB(t)

	// 3. Re-import exact exported CSV bytes
	rrImport := httptest.NewRecorder()
	reqImport := httptest.NewRequest(http.MethodPost, "/api/csv/import", bytes.NewReader(exportedBytes))
	handleImportCSV(rrImport, reqImport)
	if rrImport.Code != http.StatusOK {
		t.Fatalf("POST /api/csv/import status = %d; body=%s", rrImport.Code, rrImport.Body.String())
	}

	var res1 models.CSVImportResult
	if err := json.Unmarshal(rrImport.Body.Bytes(), &res1); err != nil {
		t.Fatal(err)
	}
	if res1.Created != 2 || res1.Updated != 0 || res1.Skipped != 0 || len(res1.Errors) != 0 {
		t.Fatalf("unexpected first import result: %+v", res1)
	}

	// 4. Verify 100% field-for-field equality
	gotVMs, err := database.GetVMs(models.VMFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(gotVMs) != 2 {
		t.Fatalf("expected 2 VMs after import, got %d", len(gotVMs))
	}
	byName := make(map[string]models.VM)
	for _, v := range gotVMs {
		byName[v.Name] = v
	}
	w := byName["web-portal"]
	if w.ClusterName != "Κεντρικό Cluster" || w.URL != seedVMs[0].URL || w.InUse != 1 || w.IsImportant != 1 ||
		w.IsInternal != 0 || w.CPU != 4 || w.RAM != 16 || w.Disk != 120 || w.ExtraDisk != 50 ||
		w.IPv4 != "192.168.10.20" || w.IPv6 != "2001:db8::20" || w.VPN != 1 || w.Backup != "Daily PBS" ||
		w.Monitored != 1 || w.OS != "Ubuntu" || w.OSVersion != "24.04 LTS" || w.OSUpgrade != 1 ||
		w.AppUpgrade != 0 || w.ContactPerson != "Γιάννης Παπαδόπουλος" || w.Description != seedVMs[0].Description ||
		w.HealthPort != 443 {
		t.Errorf("web-portal round-trip mismatch: got %+v", w)
	}
	d := byName["internal-db"]
	if d.ClusterName != "DMZ" || d.IsInternal != 1 || d.RAM != 32.5 || d.HealthPort != 5432 || d.AppUpgrade != 1 {
		t.Errorf("internal-db round-trip mismatch: got %+v", d)
	}

	// 5. Idempotency: re-import exact same CSV -> created == 0, updated == 2
	rrImport2 := httptest.NewRecorder()
	handleImportCSV(rrImport2, httptest.NewRequest(http.MethodPost, "/api/csv/import", bytes.NewReader(exportedBytes)))
	var res2 models.CSVImportResult
	if err := json.Unmarshal(rrImport2.Body.Bytes(), &res2); err != nil {
		t.Fatal(err)
	}
	if res2.Created != 0 || res2.Updated != 2 || res2.Skipped != 0 {
		t.Errorf("expected idempotent re-import (created=0, updated=2), got %+v", res2)
	}
}

func TestCSVSemicolonBOMAndGreekBooleans(t *testing.T) {
	setupTestDB(t)

	csvPayload := "\uFEFFcluster;name;urls;in_use;is_important;is_internal;cpu_cores;ram_gb;disk_gb;extra_disk_gb;ipv4;ipv6;vpn_access;backup_status;monitored;os_name;os_version;needs_os_upgrade;needs_app_upgrade;contact_person;description;health_port\n" +
		"GR-Cluster;greek-vm;https://gr.example.org;ΝΑΙ;✓;ΟΧΙ;2;4;50;10;10.20.30.40;;x;Daily;no;Debian;12;1;false;Κώστας;Δοκιμή;80\n" +
		"GR-Cluster;bad-row;;ΝΑΙ;ΟΧΙ;ΟΧΙ;notanumber;4;50;0;;;;;;;;;;;;\n"

	rr := httptest.NewRecorder()
	handleImportCSV(rr, httptest.NewRequest(http.MethodPost, "/api/csv/import", strings.NewReader(csvPayload)))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rr.Code, rr.Body.String())
	}

	var res models.CSVImportResult
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Created != 1 || res.Skipped != 1 || len(res.Errors) == 0 {
		t.Fatalf("expected created=1, skipped=1, errors>0, got %+v", res)
	}

	vms, err := database.GetVMs(models.VMFilter{})
	if err != nil || len(vms) != 1 {
		t.Fatalf("expected 1 VM, got %d (err=%v)", len(vms), err)
	}
	v := vms[0]
	if v.InUse != 1 || v.IsImportant != 1 || v.IsInternal != 0 || v.VPN != 1 || v.Monitored != 0 || v.OSUpgrade != 1 || v.HealthPort != 80 {
		t.Errorf("unexpected parsed Greek/flexible booleans: %+v", v)
	}
}

func TestCSVLegacySectionFormat(t *testing.T) {
	setupTestDB(t)

	legacyCSV := `ONOMA,URL,SE XRISI,IMPORTANCE,EMPTY,CPU,RAM,DISK,EXTRA DISK,IPV4,IPV6,VPN,BACKUP,MONITOR,OS,OS VER,EMPTY2,CLUSTER,CONTACT,DESC
Thiseas
vm1.example.com,https://vm1.com,ΝΑΙ,HIGH,,4,8,100,50+25,192.168.1.5,fe80::1,YES,Daily,OXI,Ubuntu,22.04,,Thiseas Cluster,John Doe,Main VM
vm2.example.com,https://vm2.com,OXI,LOW,,2,4,50,0,192.168.1.6,,OXI,None,OXI,Debian,12,,,Jane Doe,Backup VM
`
	rr := httptest.NewRecorder()
	handleImportCSV(rr, httptest.NewRequest(http.MethodPost, "/api/csv/import", strings.NewReader(legacyCSV)))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rr.Code, rr.Body.String())
	}

	var res models.CSVImportResult
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Created != 2 || res.Skipped != 0 {
		t.Fatalf("expected created=2, skipped=0, got %+v", res)
	}

	vms, err := database.GetVMs(models.VMFilter{})
	if err != nil || len(vms) != 2 {
		t.Fatalf("expected 2 VMs, got %d (err=%v)", len(vms), err)
	}
	byName := make(map[string]models.VM)
	for _, v := range vms {
		byName[v.Name] = v
	}
	if byName["vm1.example.com"].ClusterName != "Thiseas Cluster" || byName["vm1.example.com"].ExtraDisk != 75 || byName["vm1.example.com"].VPN != 1 {
		t.Errorf("unexpected legacy vm1: %+v", byName["vm1.example.com"])
	}
	if byName["vm2.example.com"].ClusterName != "Thiseas" || byName["vm2.example.com"].InUse != 0 {
		t.Errorf("unexpected legacy vm2: %+v", byName["vm2.example.com"])
	}
}
