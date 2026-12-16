package handlers

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"infraatlas/internal/config"
	"infraatlas/internal/database"
)

// sessionData holds the username and expiry for an in-memory session.
type sessionData struct {
	username  string
	expiresAt time.Time
}

const sessionDuration = 24 * time.Hour

var sessions = struct {
	sync.RWMutex
	m map[string]sessionData // token -> sessionData
}{m: make(map[string]sessionData)}

const sessionCookieName = "session_token"

// Rate Limiter for Authentication Endpoints (max 5 requests per minute per IP)
type rateLimiter struct {
	sync.Mutex
	attempts map[string][]time.Time
}

var authRateLimiter = &rateLimiter{attempts: make(map[string][]time.Time)}

func (rl *rateLimiter) isAllowed(ip string, maxAttempts int, window time.Duration) bool {
	rl.Lock()
	defer rl.Unlock()

	now := time.Now()
	cutoff := now.Add(-window)

	timestamps := rl.attempts[ip]
	var valid []time.Time
	for _, t := range timestamps {
		if t.After(cutoff) {
			valid = append(valid, t)
		}
	}

	if len(valid) >= maxAttempts {
		rl.attempts[ip] = valid
		return false
	}

	valid = append(valid, now)
	rl.attempts[ip] = valid
	return true
}

func (rl *rateLimiter) cleanup(window time.Duration) {
	rl.Lock()
	defer rl.Unlock()

	cutoff := time.Now().Add(-window)
	for ip, timestamps := range rl.attempts {
		var valid []time.Time
		for _, t := range timestamps {
			if t.After(cutoff) {
				valid = append(valid, t)
			}
		}
		if len(valid) == 0 {
			delete(rl.attempts, ip)
		} else {
			rl.attempts[ip] = valid
		}
	}
}

func getClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	if ip, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return ip
	}
	return r.RemoteAddr
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// setupCompleted caches whether the first admin has been created,
// avoiding a HasUsers() DB query on every authenticated API request.
var setupCompleted atomic.Bool

// PrimeSetupCache initializes setupCompleted from the database.
func PrimeSetupCache() {
	if hasUsers, err := database.HasUsers(); err == nil && hasUsers {
		setupCompleted.Store(true)
	}
}

func generateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate secure token: %w", err)
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

// startSessionCleanup purges expired sessions and stale rate-limiter entries once per hour.
func startSessionCleanup() {
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now()
			sessions.Lock()
			for token, data := range sessions.m {
				if now.After(data.expiresAt) {
					delete(sessions.m, token)
				}
			}
			sessions.Unlock()
			authRateLimiter.cleanup(time.Minute)
		}
	}()
}

func cookiePath(basePath string) string {
	norm := config.NormalizeBasePath(basePath)
	if norm == "" {
		return "/"
	}
	return norm + "/"
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token, basePath string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Expires:  time.Now().Add(sessionDuration),
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		Path:     cookiePath(basePath),
		SameSite: http.SameSiteLaxMode,
	})
}

// SecurityHeadersMiddleware attaches standard HTTP security headers to all responses.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

// BasePathMiddleware handles subpath hosting by redirecting exact basePath to basePath+"/"
// and stripping basePath from incoming requests before delegating to next.
func BasePathMiddleware(basePath string, next http.Handler) http.Handler {
	norm := config.NormalizeBasePath(basePath)
	if norm == "" {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/health" {
			next.ServeHTTP(w, r)
			return
		}
		if p == norm {
			http.Redirect(w, r, norm+"/", http.StatusMovedPermanently)
			return
		}
		if strings.HasPrefix(p, norm+"/") {
			r2 := r.Clone(r.Context())
			r2.URL.Path = strings.TrimPrefix(p, norm)
			if r2.URL.RawPath != "" && strings.HasPrefix(r2.URL.RawPath, norm+"/") {
				r2.URL.RawPath = strings.TrimPrefix(r2.URL.RawPath, norm)
			}
			next.ServeHTTP(w, r2)
			return
		}
		http.NotFound(w, r)
	})
}

// AuthMiddleware verifies either a Bearer API token or an active session cookie.
func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/status" || r.URL.Path == "/api/auth/setup" || r.URL.Path == "/api/auth/login" {
			next.ServeHTTP(w, r)
			return
		}

		if !setupCompleted.Load() {
			hasUsers, err := database.HasUsers()
			if err != nil {
				respondWithError(w, http.StatusInternalServerError, "Database error checking users")
				return
			}
			if !hasUsers {
				respondWithError(w, http.StatusForbidden, "Setup required")
				return
			}
			setupCompleted.Store(true)
		}

		// Support optional Bearer API Token for Ansible / automation scripts
		if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
			providedToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
			settings, err := database.GetSettings()
			if err == nil && settings["api_token"] != "" &&
				subtle.ConstantTimeCompare([]byte(providedToken), []byte(settings["api_token"])) == 1 {
				r.Header.Set("X-Authenticated-User", "api-token")
				next.ServeHTTP(w, r)
				return
			}
			respondWithError(w, http.StatusUnauthorized, "Unauthorized: Invalid API token")
			return
		}

		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, "Unauthorized: Session cookie missing")
			return
		}

		sessions.RLock()
		data, exists := sessions.m[cookie.Value]
		sessions.RUnlock()

		if !exists || time.Now().After(data.expiresAt) {
			if exists {
				sessions.Lock()
				delete(sessions.m, cookie.Value)
				sessions.Unlock()
			}
			respondWithError(w, http.StatusUnauthorized, "Unauthorized: Session invalid or expired")
			return
		}

		r.Header.Set("X-Authenticated-User", data.username)
		next.ServeHTTP(w, r)
	})
}
