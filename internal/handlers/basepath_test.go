package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"infraatlas"
	"infraatlas/internal/database"

	"golang.org/x/crypto/bcrypt"
)

func TestBasePathSubpathAndRootHosting(t *testing.T) {
	setupTestDB(t)

	hash, err := bcrypt.GenerateFromPassword([]byte("SecretPass123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.CreateUser("admin", string(hash)); err != nil {
		t.Fatal(err)
	}

	// --- Subpath mode: BASE_PATH="/infraatlas" ---
	subRouter := NewRouter(infraatlas.StaticFS, "8080", "/infraatlas", nil, nil)

	// 1. GET /infraatlas -> 301 redirect to /infraatlas/
	rrRedirect := httptest.NewRecorder()
	subRouter.ServeHTTP(rrRedirect, httptest.NewRequest(http.MethodGet, "/infraatlas", nil))
	if rrRedirect.Code != http.StatusMovedPermanently {
		t.Errorf("GET /infraatlas status = %d; want 301", rrRedirect.Code)
	}
	if loc := rrRedirect.Header().Get("Location"); loc != "/infraatlas/" {
		t.Errorf("GET /infraatlas Location = %q; want %q", loc, "/infraatlas/")
	}

	// 2. GET /infraatlas/ -> 200 with injected window.__BASE_PATH__ = "/infraatlas"
	rrIndex := httptest.NewRecorder()
	subRouter.ServeHTTP(rrIndex, httptest.NewRequest(http.MethodGet, "/infraatlas/", nil))
	if rrIndex.Code != http.StatusOK {
		t.Fatalf("GET /infraatlas/ status = %d; want 200", rrIndex.Code)
	}
	body := rrIndex.Body.String()
	if !strings.Contains(body, `window.__BASE_PATH__ = "/infraatlas"`) {
		t.Errorf("index.html missing window.__BASE_PATH__ = \"/infraatlas\"")
	}
	if !strings.Contains(body, `<meta name="base-path" content="/infraatlas">`) {
		t.Errorf("index.html missing <meta name=\"base-path\" content=\"/infraatlas\">")
	}

	// 3. GET /infraatlas/style.css -> 200
	rrCSS := httptest.NewRecorder()
	subRouter.ServeHTTP(rrCSS, httptest.NewRequest(http.MethodGet, "/infraatlas/style.css", nil))
	if rrCSS.Code != http.StatusOK {
		t.Errorf("GET /infraatlas/style.css status = %d; want 200", rrCSS.Code)
	}

	// 4. POST /infraatlas/api/auth/login -> sets session cookie with Path=/infraatlas/
	reqLogin := httptest.NewRequest(http.MethodPost, "/infraatlas/api/auth/login", strings.NewReader(`{"username":"admin","password":"SecretPass123"}`))
	rrLogin := httptest.NewRecorder()
	subRouter.ServeHTTP(rrLogin, reqLogin)
	if rrLogin.Code != http.StatusOK {
		t.Fatalf("POST /infraatlas/api/auth/login status = %d; body=%s", rrLogin.Code, rrLogin.Body.String())
	}
	cookies := rrLogin.Result().Cookies()
	var sessionCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == sessionCookieName {
			sessionCookie = c
			break
		}
	}
	if sessionCookie == nil {
		t.Fatalf("expected session cookie to be set on login")
	}
	if sessionCookie.Path != "/infraatlas/" {
		t.Errorf("session cookie Path = %q; want %q", sessionCookie.Path, "/infraatlas/")
	}

	// 5. GET /infraatlas/api/auth/status with cookie -> logged_in: true
	reqStatus := httptest.NewRequest(http.MethodGet, "/infraatlas/api/auth/status", nil)
	reqStatus.AddCookie(sessionCookie)
	rrStatus := httptest.NewRecorder()
	subRouter.ServeHTTP(rrStatus, reqStatus)
	if rrStatus.Code != http.StatusOK {
		t.Fatalf("GET /infraatlas/api/auth/status status = %d", rrStatus.Code)
	}
	var statusResp map[string]bool
	if err := json.Unmarshal(rrStatus.Body.Bytes(), &statusResp); err != nil {
		t.Fatal(err)
	}
	if !statusResp["logged_in"] || !statusResp["setup_completed"] {
		t.Errorf("unexpected auth status with cookie: %+v", statusResp)
	}

	// 6. GET /other-path -> 404
	rr404 := httptest.NewRecorder()
	subRouter.ServeHTTP(rr404, httptest.NewRequest(http.MethodGet, "/other-path", nil))
	if rr404.Code != http.StatusNotFound {
		t.Errorf("GET /other-path status = %d; want 404", rr404.Code)
	}

	// --- Root mode: BASE_PATH="" ---
	rootRouter := NewRouter(infraatlas.StaticFS, "8080", "", nil, nil)

	rrRootIndex := httptest.NewRecorder()
	rootRouter.ServeHTTP(rrRootIndex, httptest.NewRequest(http.MethodGet, "/", nil))
	if rrRootIndex.Code != http.StatusOK {
		t.Fatalf("GET / status = %d; want 200", rrRootIndex.Code)
	}
	if !strings.Contains(rrRootIndex.Body.String(), `window.__BASE_PATH__ = ""`) {
		t.Errorf("root index.html missing window.__BASE_PATH__ = \"\"")
	}

	rrRootCSS := httptest.NewRecorder()
	rootRouter.ServeHTTP(rrRootCSS, httptest.NewRequest(http.MethodGet, "/style.css", nil))
	if rrRootCSS.Code != http.StatusOK {
		t.Errorf("GET /style.css status = %d; want 200", rrRootCSS.Code)
	}

	reqRootLogin := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":"SecretPass123"}`))
	rrRootLogin := httptest.NewRecorder()
	rootRouter.ServeHTTP(rrRootLogin, reqRootLogin)
	if rrRootLogin.Code != http.StatusOK {
		t.Fatalf("POST /api/auth/login status = %d", rrRootLogin.Code)
	}
	var rootCookie *http.Cookie
	for _, c := range rrRootLogin.Result().Cookies() {
		if c.Name == sessionCookieName {
			rootCookie = c
			break
		}
	}
	if rootCookie == nil || rootCookie.Path != "/" {
		t.Errorf("expected root session cookie with Path=\"/\", got %+v", rootCookie)
	}
}
