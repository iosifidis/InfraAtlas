package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"infraatlas/internal/database"

	"golang.org/x/crypto/bcrypt"
)

func handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	hasUsers, err := database.HasUsers()
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to check users status")
		return
	}

	loggedIn := false
	cookie, err := r.Cookie(sessionCookieName)
	if err == nil {
		sessions.RLock()
		data, ok := sessions.m[cookie.Value]
		sessions.RUnlock()
		loggedIn = ok && time.Now().Before(data.expiresAt)
	}

	respondWithJSON(w, http.StatusOK, map[string]bool{
		"setup_completed": hasUsers,
		"logged_in":       loggedIn,
	})
}

func handleAuthSetup(basePath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		if !authRateLimiter.isAllowed(getClientIP(r), 5, time.Minute) {
			respondWithError(w, http.StatusTooManyRequests, "Too many requests. Please try again later.")
			return
		}

		hasUsers, err := database.HasUsers()
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Failed to check users status")
			return
		}
		if hasUsers {
			respondWithError(w, http.StatusForbidden, "Setup already completed")
			return
		}

		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondWithError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		req.Username = strings.TrimSpace(req.Username)
		if req.Username == "" || len(req.Password) < 8 {
			respondWithError(w, http.StatusBadRequest, "Username must be non-empty, Password must be at least 8 characters")
			return
		}

		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Failed to hash password")
			return
		}

		if err := database.CreateUser(req.Username, string(hashedPassword)); err != nil {
			respondWithError(w, http.StatusInternalServerError, "Failed to save administrator")
			return
		}
		setupCompleted.Store(true)

		token, err := generateToken()
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Failed to generate session token")
			return
		}
		sessions.Lock()
		sessions.m[token] = sessionData{username: req.Username, expiresAt: time.Now().Add(sessionDuration)}
		sessions.Unlock()

		setSessionCookie(w, r, token, basePath)

		respondWithJSON(w, http.StatusOK, map[string]string{"message": "Setup successful"})
	}
}

func handleAuthLogin(basePath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		if !authRateLimiter.isAllowed(getClientIP(r), 5, time.Minute) {
			respondWithError(w, http.StatusTooManyRequests, "Too many requests. Please try again later.")
			return
		}

		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondWithError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		u, err := database.GetUserByUsername(req.Username)
		if err != nil {
			respondWithError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}

		if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
			respondWithError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}

		token, err := generateToken()
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Failed to generate session token")
			return
		}
		sessions.Lock()
		sessions.m[token] = sessionData{username: u.Username, expiresAt: time.Now().Add(sessionDuration)}
		sessions.Unlock()

		setSessionCookie(w, r, token, basePath)

		respondWithJSON(w, http.StatusOK, map[string]string{"message": "Login successful"})
	}
}

func handleAuthLogout(basePath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		cookie, err := r.Cookie(sessionCookieName)
		if err == nil {
			sessions.Lock()
			delete(sessions.m, cookie.Value)
			sessions.Unlock()
		}

		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookieName,
			Value:    "",
			Expires:  time.Unix(0, 0),
			HttpOnly: true,
			Secure:   isSecureRequest(r),
			Path:     cookiePath(basePath),
			SameSite: http.SameSiteLaxMode,
		})

		respondWithJSON(w, http.StatusOK, map[string]string{"message": "Logout successful"})
	}
}

func handleAuthProfile(w http.ResponseWriter, r *http.Request) {
	currentUsername := r.Header.Get("X-Authenticated-User")
	if currentUsername == "" {
		respondWithError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	u, err := database.GetUserByUsername(currentUsername)
	if err != nil {
		respondWithError(w, http.StatusNotFound, "User not found")
		return
	}

	switch r.Method {
	case http.MethodGet:
		respondWithJSON(w, http.StatusOK, map[string]interface{}{
			"id":       u.ID,
			"username": u.Username,
		})

	case http.MethodPut, http.MethodPost:
		var req struct {
			Username        string `json:"username"`
			CurrentPassword string `json:"current_password"`
			NewPassword     string `json:"new_password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondWithError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		req.Username = strings.TrimSpace(req.Username)
		if req.Username == "" {
			req.Username = u.Username
		}

		if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.CurrentPassword)); err != nil {
			respondWithError(w, http.StatusUnauthorized, "Ο τρέχων κωδικός πρόσβασης είναι εσφαλμένος")
			return
		}

		var newPasswordHash string
		if req.NewPassword != "" {
			if len(req.NewPassword) < 8 {
				respondWithError(w, http.StatusBadRequest, "Ο νέος κωδικός πρόσβασης πρέπει να έχει τουλάχιστον 8 χαρακτήρες")
				return
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
			if err != nil {
				respondWithError(w, http.StatusInternalServerError, "Σφάλμα κρυπτογράφησης κωδικού")
				return
			}
			newPasswordHash = string(hash)
		}

		if err := database.UpdateUserProfile(u.ID, req.Username, newPasswordHash); err != nil {
			respondWithError(w, http.StatusInternalServerError, "Σφάλμα ενημέρωσης προφίλ: "+err.Error())
			return
		}

		if req.Username != u.Username {
			cookie, err := r.Cookie(sessionCookieName)
			if err == nil {
				sessions.Lock()
				if data, ok := sessions.m[cookie.Value]; ok {
					data.username = req.Username
					sessions.m[cookie.Value] = data
				}
				sessions.Unlock()
			}
		}

		respondWithJSON(w, http.StatusOK, map[string]interface{}{
			"message":  "Τα στοιχεία προφίλ ενημερώθηκαν με επιτυχία",
			"username": req.Username,
		})

	default:
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}
