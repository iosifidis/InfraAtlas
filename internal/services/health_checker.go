package services

import (
	"context"
	"crypto/tls"
	"database/sql"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"infraatlas/internal/database"
	"infraatlas/internal/models"
)

const (
	maxHealthConcurrency = 10
	probeTimeout         = 3 * time.Second
)

// HealthChecker performs concurrent TCP/HTTP/DNS probes for VMs and DNS records.
type HealthChecker struct {
	db         *sql.DB
	interval   time.Duration
	httpClient *http.Client
	resolver   *net.Resolver
	sem        chan struct{}
}

// NewHealthChecker initializes a bounded concurrent HealthChecker.
func NewHealthChecker(db *sql.DB, interval time.Duration) *HealthChecker {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // internal/self-signed infra endpoints
		DialContext: (&net.Dialer{
			Timeout: probeTimeout,
		}).DialContext,
	}
	return &HealthChecker{
		db:       db,
		interval: interval,
		httpClient: &http.Client{
			Timeout:   probeTimeout,
			Transport: transport,
		},
		resolver: &net.Resolver{},
		sem:      make(chan struct{}, maxHealthConcurrency),
	}
}

// CheckVM probes a single VM and persists health_status, latency_ms, and last_check_at.
func (hc *HealthChecker) CheckVM(ctx context.Context, vm models.VM) (string, int) {
	now := time.Now().UTC()
	if vm.InUse == 0 {
		_ = hc.persistVMHealth(vm.ID, "unknown", 0, now)
		return "unknown", 0
	}

	ip := strings.TrimSpace(vm.IPv4)
	firstURL := extractFirstURL(vm.URL)

	var status string
	var latencyMs int

	switch {
	case vm.HealthPort > 0 && ip != "":
		start := time.Now()
		if hc.dialTCP(ctx, ip, vm.HealthPort, probeTimeout) {
			status = "up"
			latencyMs = int(time.Since(start).Milliseconds())
		} else {
			status = "down"
		}

	case firstURL != "":
		start := time.Now()
		if hc.probeHTTP(ctx, firstURL) {
			status = "up"
			latencyMs = int(time.Since(start).Milliseconds())
		} else {
			status = "down"
		}

	case ip != "":
		start := time.Now()
		up := false
		for _, port := range []int{443, 80, 22} {
			if hc.dialTCP(ctx, ip, port, 1500*time.Millisecond) {
				up = true
				break
			}
		}
		if up {
			status = "up"
			latencyMs = int(time.Since(start).Milliseconds())
		} else {
			status = "down"
		}

	default:
		status = "unknown"
	}

	_ = hc.persistVMHealth(vm.ID, status, latencyMs, now)
	return status, latencyMs
}

// CheckDNSRecord verifies A or CNAME resolution against the expected record value.
func (hc *HealthChecker) CheckDNSRecord(ctx context.Context, rec models.DNSRecord) string {
	now := time.Now().UTC()
	domain := strings.TrimSuffix(strings.TrimSpace(rec.Name), ".")
	if domain == "" {
		_ = hc.persistDNSHealth(rec.ID, "unknown", now)
		return "unknown"
	}

	resolveCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	status := "mismatch"
	switch strings.ToUpper(rec.Type) {
	case "A":
		ips, err := hc.resolver.LookupIP(resolveCtx, "ip4", domain)
		if err == nil {
			expected := strings.TrimSpace(rec.Value)
			for _, ip := range ips {
				if ip.String() == expected {
					status = "ok"
					break
				}
			}
		}
	case "CNAME":
		cname, err := hc.resolver.LookupCNAME(resolveCtx, domain)
		if err == nil {
			got := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(cname), "."))
			want := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(rec.Value), "."))
			if got == want && got != "" {
				status = "ok"
			}
		}
	default:
		status = "unknown"
	}

	_ = hc.persistDNSHealth(rec.ID, status, now)
	return status
}

// RunAll probes all active VMs and DNS records concurrently with bounded concurrency.
func (hc *HealthChecker) RunAll(ctx context.Context) (int, int, error) {
	vms, err := database.GetVMs(models.VMFilter{})
	if err != nil {
		return 0, 0, err
	}
	dnsRecords, err := database.GetDNSRecords("", "")
	if err != nil {
		return 0, 0, err
	}

	var wg sync.WaitGroup
	checkedVMs := 0
	for _, vm := range vms {
		if vm.InUse == 0 {
			continue
		}
		checkedVMs++
		wg.Add(1)
		go func(v models.VM) {
			defer wg.Done()
			select {
			case hc.sem <- struct{}{}:
				defer func() { <-hc.sem }()
			case <-ctx.Done():
				return
			}
			hc.CheckVM(ctx, v)
		}(vm)
	}

	for _, rec := range dnsRecords {
		wg.Add(1)
		go func(r models.DNSRecord) {
			defer wg.Done()
			select {
			case hc.sem <- struct{}{}:
				defer func() { <-hc.sem }()
			case <-ctx.Done():
				return
			}
			hc.CheckDNSRecord(ctx, r)
		}(rec)
	}

	wg.Wait()
	return checkedVMs, len(dnsRecords), nil
}

// Start runs an initial health sweep shortly after startup and then periodically until ctx is cancelled.
func (hc *HealthChecker) Start(ctx context.Context) {
	if hc.interval <= 0 {
		return
	}
	go func() {
		slog.Info("active health checker started", "interval", hc.interval.String(), "concurrency", maxHealthConcurrency)

		// Initial delay before first sweep
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
			if vms, dns, err := hc.RunAll(ctx); err != nil {
				slog.Warn("initial health check sweep failed", "error", err)
			} else {
				slog.Info("initial health check sweep completed", "vms", vms, "dns", dns)
			}
		}

		ticker := time.NewTicker(hc.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				slog.Info("active health checker stopped")
				return
			case <-ticker.C:
				if vms, dns, err := hc.RunAll(ctx); err != nil {
					slog.Warn("periodic health check sweep failed", "error", err)
				} else {
					slog.Info("periodic health check sweep completed", "vms", vms, "dns", dns)
				}
			}
		}
	}()
}

func (hc *HealthChecker) dialTCP(ctx context.Context, host string, port int, timeout time.Duration) bool {
	dialer := &net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func (hc *HealthChecker) probeHTTP(ctx context.Context, targetURL string) bool {
	parsed, err := url.Parse(targetURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return false
	}

	reqCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return false
	}
	resp, err := hc.httpClient.Do(req)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	return resp.StatusCode >= 100 && resp.StatusCode < 500
}

func (hc *HealthChecker) persistVMHealth(id int64, status string, latencyMs int, checkedAt time.Time) error {
	if hc.db != nil {
		_, err := hc.db.Exec(
			`UPDATE vms SET health_status = ?, latency_ms = ?, last_check_at = ? WHERE id = ?`,
			status, latencyMs, checkedAt.UTC(), id,
		)
		return err
	}
	return database.UpdateVMHealth(id, status, latencyMs, checkedAt)
}

func (hc *HealthChecker) persistDNSHealth(id int64, status string, checkedAt time.Time) error {
	if hc.db != nil {
		_, err := hc.db.Exec(
			`UPDATE dns_records SET dns_status = ?, last_check_at = ? WHERE id = ?`,
			status, checkedAt.UTC(), id,
		)
		return err
	}
	return database.UpdateDNSHealth(id, status, checkedAt)
}

func extractFirstURL(raw string) string {
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
	}) {
		s := strings.TrimSpace(part)
		if s == "" {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(s), "http://") && !strings.HasPrefix(strings.ToLower(s), "https://") {
			s = "https://" + s
		}
		return s
	}
	return ""
}
