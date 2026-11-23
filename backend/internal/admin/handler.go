package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/azbagas/battleship/backend/internal/store"
	"github.com/azbagas/battleship/backend/internal/ws"
)

const (
	maxLoginBodyBytes = 4096
	defaultPageSize   = 10
	maxPageSize       = 100
)

// AnalyticsStore provides read-only historical analytics queries from SQLite.
type AnalyticsStore interface {
	GetAnalytics(ctx context.Context, filter store.AnalyticsFilter) (*store.AnalyticsReport, error)
	ListGames(ctx context.Context, filter store.AnalyticsFilter, page, pageSize int) (*store.GameListPage, error)
}

// Handler serves authenticated admin analytics endpoints under /api/admin/.
type Handler struct {
	store        AnalyticsStore
	sessions     *sessionManager
	loginLimiter *ws.HandshakeLimiter
	trustProxy   bool
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type loginRequest struct {
	Password string `json:"password"`
}

type authStatusResponse struct {
	Authenticated bool `json:"authenticated"`
}

// NewHandler constructs an admin HTTP Handler backed by AnalyticsStore and Config.
func NewHandler(s AnalyticsStore, cfg Config) *Handler {
	return &Handler{
		store:        s,
		sessions:     newSessionManager(cfg),
		loginLimiter: ws.NewHandshakeLimiter(5.0/60.0, 5.0),
		trustProxy:   cfg.TrustProxy,
	}
}

// RegisterRoutes attaches all /api/admin/* endpoints onto mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/admin/login", h.requireConfigured(h.handleLogin))
	mux.HandleFunc("POST /api/admin/logout", h.requireConfigured(h.handleLogout))
	mux.HandleFunc("GET /api/admin/me", h.requireConfigured(h.requireAuth(h.handleMe)))
	mux.HandleFunc("GET /api/admin/analytics", h.requireConfigured(h.requireAuth(h.handleAnalytics)))
	mux.HandleFunc("GET /api/admin/matches", h.requireConfigured(h.requireAuth(h.handleMatches)))
}

func (h *Handler) requireConfigured(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !h.sessions.hasPassword {
			writeJSONError(w, http.StatusServiceUnavailable, "ADMIN_NOT_CONFIGURED", "Admin dashboard is not configured on this server")
			return
		}
		next(w, r)
	}
}

func (h *Handler) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.sessions.isAuthenticated(r) {
			writeJSONError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Admin authentication required")
			return
		}
		next(w, r)
	}
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	clientIP := ws.ExtractClientIP(r, h.trustProxy)
	if !h.loginLimiter.Allow(clientIP) {
		slog.Warn("admin login rate limited", "ip", clientIP)
		writeJSONError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many login attempts. Please wait a minute and try again.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxLoginBodyBytes)
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid JSON login payload")
		return
	}
	if strings.TrimSpace(req.Password) == "" {
		writeJSONError(w, http.StatusBadRequest, "INVALID_REQUEST", "Password is required")
		return
	}

	if !h.sessions.verifyPassword(req.Password) {
		slog.Warn("failed admin login attempt", "ip", clientIP)
		writeJSONError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Incorrect admin password")
		return
	}

	h.sessions.setSessionCookie(w, r)
	writeJSON(w, http.StatusOK, authStatusResponse{Authenticated: true})
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	h.sessions.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, authStatusResponse{Authenticated: false})
}

func (h *Handler) handleMe(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, authStatusResponse{Authenticated: true})
}

func (h *Handler) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "STORE_UNAVAILABLE", "Analytics store is unavailable")
		return
	}

	filter, err := store.ParseAnalyticsFilter(r.URL.Query().Get("range"), r.URL.Query().Get("mode"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error())
		return
	}

	report, err := h.store.GetAnalytics(r.Context(), filter)
	if err != nil {
		slog.Error("failed to query admin analytics", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "ANALYTICS_ERROR", "Failed to load analytics")
		return
	}

	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) handleMatches(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "STORE_UNAVAILABLE", "Analytics store is unavailable")
		return
	}

	q := r.URL.Query()
	filter, err := store.ParseAnalyticsFilter(q.Get("range"), q.Get("mode"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error())
		return
	}

	page, err := parsePositiveIntParam(q.Get("page"), 1, 1000000)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_PAGINATION", "page must be a positive integer")
		return
	}
	pageSize, err := parsePositiveIntParam(q.Get("pageSize"), defaultPageSize, maxPageSize)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_PAGINATION", "pageSize must be between 1 and 100")
		return
	}

	result, err := h.store.ListGames(r.Context(), filter, page, pageSize)
	if err != nil {
		slog.Error("failed to query admin matches", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "MATCHES_ERROR", "Failed to load matches")
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func parsePositiveIntParam(raw string, fallback, maxVal int) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback, nil
	}
	val, err := strconv.Atoi(trimmed)
	if err != nil || val < 1 || val > maxVal {
		return 0, errors.New("out of range")
	}
	return val, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Error("failed to encode admin JSON response", "error", err)
	}
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, apiError{
		Code:    code,
		Message: message,
	})
}
