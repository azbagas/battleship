package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azbagas/battleship/backend/internal/store"
)

func setupAdminHandler(t *testing.T, password string) (http.Handler, *store.SQLiteStore) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "admin_test.db")
	s, err := store.New(dbPath)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	slot1 := 1
	now := time.Now().UTC().Truncate(time.Second)
	if err := s.SaveGame(context.Background(), &store.GameRecord{
		ID:          "admin-test-game-1",
		StartedAt:   now.Add(-4 * time.Minute),
		EndedAt:     now.Add(-1 * time.Minute),
		Player1Name: "Admiral Yi",
		Player2Name: "AI Opponent",
		WinnerSlot:  &slot1,
		EndReason:   "all_sunk",
		TotalShots:  38,
		ShotLog:     "[]",
		IsAI:        true,
	}); err != nil {
		t.Fatalf("seed game: %v", err)
	}

	mux := http.NewServeMux()
	h := NewHandler(s, Config{
		Password:     password,
		CookieSecret: "test-cookie-secret-32-bytes-long",
	})
	h.RegisterRoutes(mux)
	return mux, s
}

func loginCookie(t *testing.T, handler http.Handler, password string) *http.Cookie {
	t.Helper()
	body, _ := json.Marshal(loginRequest{Password: password})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d: %s", rr.Code, rr.Body.String())
	}

	for _, c := range rr.Result().Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatalf("expected %s cookie in login response", sessionCookieName)
	return nil
}

func TestAdminHandler_FailClosedWhenUnconfigured(t *testing.T) {
	mux, _ := setupAdminHandler(t, "")

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/admin/me"},
		{http.MethodPost, "/api/admin/login"},
		{http.MethodGet, "/api/admin/analytics"},
		{http.MethodGet, "/api/admin/matches"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		if rr.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s: expected 503 when unconfigured, got %d", tc.method, tc.path, rr.Code)
		}
		if cc := rr.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("%s %s: expected Cache-Control no-store, got %q", tc.method, tc.path, cc)
		}
	}
}

func TestAdminHandler_AuthLifecycleAndProtectedEndpoints(t *testing.T) {
	mux, _ := setupAdminHandler(t, "super-secret-pass")

	// Unauthenticated requests are rejected with 401
	for _, path := range []string{"/api/admin/me", "/api/admin/analytics", "/api/admin/matches"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("GET %s without cookie: expected 401, got %d", path, rr.Code)
		}
	}

	// Wrong password fails with 401
	badBody := strings.NewReader(`{"password":"wrong"}`)
	badReq := httptest.NewRequest(http.MethodPost, "/api/admin/login", badBody)
	badReq.RemoteAddr = "10.0.0.1:1000"
	badRR := httptest.NewRecorder()
	mux.ServeHTTP(badRR, badReq)
	if badRR.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong password, got %d", badRR.Code)
	}

	// Valid login sets HttpOnly, SameSite=Strict cookie
	cookie := loginCookie(t, mux, "super-secret-pass")
	if !cookie.HttpOnly {
		t.Errorf("expected HttpOnly cookie")
	}
	if cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("expected SameSiteStrictMode, got %v", cookie.SameSite)
	}
	if cookie.Path != "/api/admin" {
		t.Errorf("expected cookie path /api/admin, got %q", cookie.Path)
	}

	// Tampered cookie rejected
	tampered := *cookie
	tampered.Value = cookie.Value + "tamper"
	tamperReq := httptest.NewRequest(http.MethodGet, "/api/admin/me", nil)
	tamperReq.AddCookie(&tampered)
	tamperRR := httptest.NewRecorder()
	mux.ServeHTTP(tamperRR, tamperReq)
	if tamperRR.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for tampered cookie, got %d", tamperRR.Code)
	}

	// Authenticated /me succeeds
	meReq := httptest.NewRequest(http.MethodGet, "/api/admin/me", nil)
	meReq.AddCookie(cookie)
	meRR := httptest.NewRecorder()
	mux.ServeHTTP(meRR, meReq)
	if meRR.Code != http.StatusOK {
		t.Fatalf("expected 200 on /me, got %d", meRR.Code)
	}

	// Authenticated /analytics returns seeded match
	anReq := httptest.NewRequest(http.MethodGet, "/api/admin/analytics?range=7d&mode=ai", nil)
	anReq.AddCookie(cookie)
	anRR := httptest.NewRecorder()
	mux.ServeHTTP(anRR, anReq)
	if anRR.Code != http.StatusOK {
		t.Fatalf("expected 200 on /analytics, got %d: %s", anRR.Code, anRR.Body.String())
	}
	var report store.AnalyticsReport
	if err := json.Unmarshal(anRR.Body.Bytes(), &report); err != nil {
		t.Fatalf("decode analytics report: %v", err)
	}
	if report.Summary.TotalGames != 1 || report.Summary.AIGames != 1 {
		t.Fatalf("unexpected analytics summary: %+v", report.Summary)
	}

	// Authenticated /matches returns paginated rows
	mReq := httptest.NewRequest(http.MethodGet, "/api/admin/matches?range=7d&mode=all&page=1&pageSize=10", nil)
	mReq.AddCookie(cookie)
	mRR := httptest.NewRecorder()
	mux.ServeHTTP(mRR, mReq)
	if mRR.Code != http.StatusOK {
		t.Fatalf("expected 200 on /matches, got %d: %s", mRR.Code, mRR.Body.String())
	}
	var page store.GameListPage
	if err := json.Unmarshal(mRR.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode matches page: %v", err)
	}
	if page.Total != 1 || len(page.Games) != 1 || page.Games[0].ID != "admin-test-game-1" {
		t.Fatalf("unexpected matches response: %+v", page)
	}

	// Invalid filter and pagination params return 400
	badFilterReq := httptest.NewRequest(http.MethodGet, "/api/admin/analytics?range=99d", nil)
	badFilterReq.AddCookie(cookie)
	badFilterRR := httptest.NewRecorder()
	mux.ServeHTTP(badFilterRR, badFilterReq)
	if badFilterRR.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid filter, got %d", badFilterRR.Code)
	}

	badPageReq := httptest.NewRequest(http.MethodGet, "/api/admin/matches?page=0", nil)
	badPageReq.AddCookie(cookie)
	badPageRR := httptest.NewRecorder()
	mux.ServeHTTP(badPageRR, badPageReq)
	if badPageRR.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid page, got %d", badPageRR.Code)
	}

	// Logout clears cookie
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/admin/logout", nil)
	logoutReq.AddCookie(cookie)
	logoutRR := httptest.NewRecorder()
	mux.ServeHTTP(logoutRR, logoutReq)
	if logoutRR.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", logoutRR.Code)
	}
	var cleared *http.Cookie
	for _, c := range logoutRR.Result().Cookies() {
		if c.Name == sessionCookieName {
			cleared = c
		}
	}
	if cleared == nil || cleared.MaxAge != -1 {
		t.Fatalf("expected cleared cookie with MaxAge=-1, got %+v", cleared)
	}
}

func TestAdminHandler_LoginRateLimitingAndExpiry(t *testing.T) {
	mux, _ := setupAdminHandler(t, "secret-123")

	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(`{"password":"wrong"}`))
		req.RemoteAddr = "192.0.2.50:5000"
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, rr.Code)
		}
	}

	// 6th attempt from same IP hits rate limit
	req6 := httptest.NewRequest(http.MethodPost, "/api/admin/login", strings.NewReader(`{"password":"secret-123"}`))
	req6.RemoteAddr = "192.0.2.50:5000"
	rr6 := httptest.NewRecorder()
	mux.ServeHTTP(rr6, req6)
	if rr6.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 6th rapid attempt, got %d", rr6.Code)
	}

	// Expired token is rejected
	sm := newSessionManager(Config{
		Password:     "secret-123",
		CookieSecret: "abc",
		SessionTTL:   time.Minute,
	})
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	sm.now = func() time.Time { return now }
	tok := sm.signToken(now.Add(time.Minute))
	if !sm.verifyToken(tok) {
		t.Fatalf("expected fresh token to verify")
	}
	sm.now = func() time.Time { return now.Add(2 * time.Minute) }
	if sm.verifyToken(tok) {
		t.Fatalf("expected expired token to be rejected")
	}
}
