package admin

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	sessionCookieName = "battleship_admin_session"
	defaultSessionTTL = 24 * time.Hour
)

// Config holds runtime settings for the owner-only admin HTTP API.
type Config struct {
	Password     string
	CookieSecret string
	CookieSecure bool
	TrustProxy   bool
	SessionTTL   time.Duration
}

type sessionManager struct {
	passwordHash [32]byte
	hasPassword  bool
	secret       []byte
	cookieSecure bool
	trustProxy   bool
	ttl          time.Duration
	now          func() time.Time
}

func newSessionManager(cfg Config) *sessionManager {
	ttl := cfg.SessionTTL
	if ttl <= 0 {
		ttl = defaultSessionTTL
	}

	var secret []byte
	if cfg.CookieSecret != "" {
		secret = []byte(cfg.CookieSecret)
	} else {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			slog.Warn("failed to generate random admin cookie secret; falling back to timestamp entropy", "error", err)
			fallback := sha256.Sum256(fmt.Appendf(nil, "%d-%s", time.Now().UnixNano(), cfg.Password))
			secret = fallback[:]
		}
	}

	sm := &sessionManager{
		hasPassword:  cfg.Password != "",
		secret:       secret,
		cookieSecure: cfg.CookieSecure,
		trustProxy:   cfg.TrustProxy,
		ttl:          ttl,
		now:          func() time.Time { return time.Now().UTC() },
	}
	if sm.hasPassword {
		sm.passwordHash = sha256.Sum256([]byte(cfg.Password))
	}
	return sm
}

func (sm *sessionManager) verifyPassword(candidate string) bool {
	if !sm.hasPassword || candidate == "" {
		return false
	}
	candidateHash := sha256.Sum256([]byte(candidate))
	return subtle.ConstantTimeCompare(sm.passwordHash[:], candidateHash[:]) == 1
}

func (sm *sessionManager) signToken(expiresAt time.Time) string {
	expStr := strconv.FormatInt(expiresAt.Unix(), 10)
	mac := hmac.New(sha256.New, sm.secret)
	_, _ = mac.Write([]byte(expStr))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return expStr + "." + sig
}

func (sm *sessionManager) verifyToken(token string) bool {
	expStr, sigStr, ok := strings.Cut(token, ".")
	if !ok || expStr == "" || sigStr == "" {
		return false
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(sigStr)
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, sm.secret)
	_, _ = mac.Write([]byte(expStr))
	expectedSig := mac.Sum(nil)
	if !hmac.Equal(sigBytes, expectedSig) {
		return false
	}

	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil {
		return false
	}
	return sm.now().Unix() < expUnix
}

func (sm *sessionManager) isAuthenticated(r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return false
	}
	return sm.verifyToken(cookie.Value)
}

func (sm *sessionManager) setSessionCookie(w http.ResponseWriter, r *http.Request) {
	expiresAt := sm.now().Add(sm.ttl)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sm.signToken(expiresAt),
		Path:     "/api/admin",
		Expires:  expiresAt,
		MaxAge:   int(sm.ttl.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   sm.isSecureCookie(r),
	})
}

func (sm *sessionManager) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/api/admin",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   sm.isSecureCookie(r),
	})
}

func (sm *sessionManager) isSecureCookie(r *http.Request) bool {
	if sm.cookieSecure || r.TLS != nil {
		return true
	}
	if sm.trustProxy {
		proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])
		return strings.EqualFold(proto, "https")
	}
	return false
}
