package models

import "time"

// Cluster represents a logical group of virtual machines.
type Cluster struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	VMCount     int       `json:"vm_count"`
}

// VMSoftware represents an installed software package or application on a VM.
type VMSoftware struct {
	ID      int64  `json:"id"`
	VMID    int64  `json:"vm_id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Notes   string `json:"notes,omitempty"`
}

// VM represents a virtual machine and its specs, status, and software stack.
type VM struct {
	ID              int64        `json:"id"`
	ClusterID       int64        `json:"cluster_id"`
	ClusterName     string       `json:"cluster_name,omitempty"`
	Name            string       `json:"name"`
	DefaultPassword string       `json:"default_password"`
	URL             string       `json:"url"`
	InUse           int          `json:"in_use"`       // 0 or 1
	IsImportant     int          `json:"is_important"` // 0 or 1
	UsedByUs        int          `json:"used_by_us"`   // 0 or 1
	IsInternal      int          `json:"is_internal"`  // 0 or 1
	Ansible         int          `json:"ansible"`      // 0 or 1
	Docker          int          `json:"docker"`       // 0 or 1
	CPU             float64      `json:"cpu"`
	RAM             float64      `json:"ram"`
	Disk            float64      `json:"disk"`
	ExtraDisk       float64      `json:"extra_disk"`
	IPv4            string       `json:"ipv4"`
	IPv6            string       `json:"ipv6"`
	VPN             int          `json:"vpn"` // 0 or 1
	Backup          string       `json:"backup"`
	Monitored       int          `json:"monitored"`   // 0 or 1
	OSUpgrade       int          `json:"os_upgrade"`  // 0 or 1
	AppUpgrade      int          `json:"app_upgrade"` // 0 or 1
	OS              string       `json:"os"`
	OSVersion       string       `json:"os_version"`
	ContactPerson   string       `json:"contact_person"`
	Description     string       `json:"description"`
	HealthPort      int          `json:"health_port"`
	HealthStatus    string       `json:"health_status"`
	LastCheckAt     *time.Time   `json:"last_check_at,omitempty"`
	LatencyMs       int          `json:"latency_ms"`
	Software        []VMSoftware `json:"software"`
	CreatedAt       time.Time    `json:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
}

// VMFilter specifies optional filters for querying VMs.
type VMFilter struct {
	ClusterID   int64
	InUse       *int
	IsImportant *int
	Monitored   *int
	Ansible     *int
	Docker      *int
	Search      string
}

// VMSyncPayload represents data sent by Ansible or external automation to update a VM.
type VMSyncPayload struct {
	Name      string       `json:"name"`
	IPv4      string       `json:"ipv4"`
	OS        string       `json:"os"`
	OSVersion string       `json:"os_version"`
	CPU       float64      `json:"cpu"`
	RAM       float64      `json:"ram"`
	Disk      float64      `json:"disk"`
	Software  []VMSoftware `json:"software"`
}

// User represents an administrator account.
type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

// DNSRecord represents an A or CNAME DNS record.
type DNSRecord struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Type        string     `json:"type"`
	Value       string     `json:"value"`
	TTL         int        `json:"ttl"`
	Description string     `json:"description"`
	DNSStatus   string     `json:"dns_status"`
	LastCheckAt *time.Time `json:"last_check_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// HealthResponse is returned by the GET /health endpoint.
type HealthResponse struct {
	Status  string `json:"status"`
	DB      string `json:"db"`
	Version string `json:"version"`
}

// CSVImportItem represents a single parsed VM row with its target cluster name.
type CSVImportItem struct {
	RowNumber   int
	ClusterName string
	VM          VM
}

// CSVImportResult summarizes the outcome of a CSV bulk import operation.
type CSVImportResult struct {
	Created int      `json:"created"`
	Updated int      `json:"updated"`
	Skipped int      `json:"skipped"`
	Errors  []string `json:"errors"`
}
