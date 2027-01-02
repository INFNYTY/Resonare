package leaf

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/INFNYTY/resonare/pkg/crypto"
)

type loginRateLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func newLoginRateLimiter() *loginRateLimiter {
	return &loginRateLimiter{failures: make(map[string][]time.Time)}
}

func (l *loginRateLimiter) isBlocked(key string, now time.Time) bool {
	if l == nil {
		return false
	}
	cutoff := now.Add(-LoginRateWindow)
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.prune(key, cutoff)) >= LoginRateMaxFailures
}

func (l *loginRateLimiter) recordFailure(key string, now time.Time) {
	if l == nil {
		return
	}
	cutoff := now.Add(-LoginRateWindow)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures[key] = append(l.prune(key, cutoff), now)
}

func (l *loginRateLimiter) reset(key string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	delete(l.failures, key)
	l.mu.Unlock()
}

func (l *loginRateLimiter) prune(key string, cutoff time.Time) []time.Time {
	prev := l.failures[key]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, key)
		return nil
	}
	l.failures[key] = kept
	return kept
}

var errTooManyLoginAttempts = errors.New("too many failed login attempts, try again later")

func requestClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

type localUserCtxKey struct{}

type LocalUserContext struct {
	Username     string   `json:"username"`
	Role         string   `json:"role"`
	AllowedRoots []string `json:"allowedRoots"`
}

func (u LocalUserContext) CanAccessRoot(rootPubHex string) bool {
	if u.Role == LocalRoleAdmin {
		return true
	}
	if len(u.AllowedRoots) == 0 {
		return false
	}
	for _, allowed := range u.AllowedRoots {
		if strings.EqualFold(allowed, rootPubHex) {
			return true
		}
	}
	return false
}

type LocalUserView struct {
	Username     string   `json:"username"`
	Role         string   `json:"role"`
	AllowedRoots []string `json:"allowedRoots"`
	CreatedMs    int64    `json:"createdMs"`
}

type LocalSessionView struct {
	Token       string           `json:"token"`
	ExpiresAtMs int64            `json:"expiresAtMs"`
	User        LocalUserContext `json:"user"`
}

func userFromContext(ctx context.Context) (LocalUserContext, bool) {
	u, ok := ctx.Value(localUserCtxKey{}).(LocalUserContext)
	return u, ok
}

func extractBearerOrQueryToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
		return q
	}
	return ""
}

func (s *Service) AuthEnabled(ctx context.Context) (bool, error) {
	n, err := s.store.countLocalUsers(ctx)
	return n > 0, err
}

func (s *Service) SetupAdminUser(ctx context.Context, username, password string) (LocalSessionView, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return LocalSessionView{}, ErrInvalidConfig
	}
	salt, err := crypto.RandomBytes(crypto.Argon2SaltSize)
	if err != nil {
		return LocalSessionView{}, err
	}
	hash := crypto.DerivePassphraseKey([]byte(password), salt)
	defer crypto.Zeroize(hash)
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return LocalSessionView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var n int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM local_users`).Scan(&n); err != nil {
		return LocalSessionView{}, err
	}
	if n > 0 {
		return LocalSessionView{}, ErrConflict
	}
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO local_users (username, password_salt, password_hash, role, allowed_roots_json, created_ms)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		username, salt, append([]byte(nil), hash...), LocalRoleAdmin, "[]", s.clock().UnixMilli(),
	); err != nil {
		return LocalSessionView{}, err
	}
	if err := tx.Commit(); err != nil {
		return LocalSessionView{}, err
	}
	return s.LoginLocalUser(ctx, username, password)
}

func (s *Service) CreateLocalUser(ctx context.Context, username, password, role string, allowedRoots []string) error {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return ErrInvalidConfig
	}
	if role != LocalRoleAdmin && role != LocalRoleUser {
		role = LocalRoleUser
	}
	if _, err := s.store.getLocalUser(ctx, username); err == nil {
		return ErrConflict
	}
	salt, err := crypto.RandomBytes(crypto.Argon2SaltSize)
	if err != nil {
		return err
	}
	hash := crypto.DerivePassphraseKey([]byte(password), salt)
	defer crypto.Zeroize(hash)
	if allowedRoots == nil {
		allowedRoots = []string{}
	}
	rootsJSON, err := json.Marshal(allowedRoots)
	if err != nil {
		return err
	}
	return s.store.insertLocalUser(ctx, LocalUserRow{
		Username:         username,
		PasswordSalt:     salt,
		PasswordHash:     append([]byte(nil), hash...),
		Role:             role,
		AllowedRootsJSON: string(rootsJSON),
		CreatedMs:        s.clock().UnixMilli(),
	})
}

func (s *Service) ListLocalUsers(ctx context.Context) ([]LocalUserView, error) {
	rows, err := s.store.listLocalUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]LocalUserView, 0, len(rows))
	for _, r := range rows {
		var roots []string
		_ = json.Unmarshal([]byte(r.AllowedRootsJSON), &roots)
		if roots == nil {
			roots = []string{}
		}
		out = append(out, LocalUserView{
			Username:     r.Username,
			Role:         r.Role,
			AllowedRoots: roots,
			CreatedMs:    r.CreatedMs,
		})
	}
	return out, nil
}

func (s *Service) LoginLocalUser(ctx context.Context, username, password string) (LocalSessionView, error) {
	u, err := s.store.getLocalUser(ctx, strings.TrimSpace(username))
	if err != nil {
		return LocalSessionView{}, ErrUnauthorized
	}
	derived := crypto.DerivePassphraseKey([]byte(password), u.PasswordSalt)
	defer crypto.Zeroize(derived)
	if subtle.ConstantTimeCompare(derived, u.PasswordHash) != 1 {
		return LocalSessionView{}, ErrUnauthorized
	}
	rawTok, err := crypto.RandomBytes(32)
	if err != nil {
		return LocalSessionView{}, err
	}
	tokHex := hex.EncodeToString(rawTok)
	tokHash := crypto.HashToken([]byte(tokHex))
	nowMs := s.clock().UnixMilli()
	expMs := nowMs + DefaultSessionTTL.Milliseconds()
	if err := s.store.insertLocalSession(ctx, LocalSessionRow{
		TokenHash:   tokHash[:],
		Username:    u.Username,
		ExpiresAtMs: expMs,
		CreatedMs:   nowMs,
	}); err != nil {
		return LocalSessionView{}, err
	}
	var allowed []string
	_ = json.Unmarshal([]byte(u.AllowedRootsJSON), &allowed)
	if allowed == nil {
		allowed = []string{}
	}
	return LocalSessionView{
		Token:       tokHex,
		ExpiresAtMs: expMs,
		User: LocalUserContext{
			Username:     u.Username,
			Role:         u.Role,
			AllowedRoots: allowed,
		},
	}, nil
}

func (s *Service) AuthenticateToken(ctx context.Context, token string) (LocalUserContext, error) {
	if token == "" {
		return LocalUserContext{}, ErrUnauthorized
	}
	tokHash := crypto.HashToken([]byte(token))
	sess, err := s.store.getLocalSession(ctx, tokHash[:])
	if err != nil {
		return LocalUserContext{}, ErrUnauthorized
	}
	if sess.ExpiresAtMs > 0 && s.clock().UnixMilli() >= sess.ExpiresAtMs {
		_ = s.store.deleteLocalSession(ctx, tokHash[:])
		return LocalUserContext{}, ErrUnauthorized
	}
	u, err := s.store.getLocalUser(ctx, sess.Username)
	if err != nil {
		return LocalUserContext{}, ErrUnauthorized
	}
	var allowed []string
	_ = json.Unmarshal([]byte(u.AllowedRootsJSON), &allowed)
	if allowed == nil {
		allowed = []string{}
	}
	return LocalUserContext{
		Username:     u.Username,
		Role:         u.Role,
		AllowedRoots: allowed,
	}, nil
}

func (s *Service) LogoutToken(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	tokHash := crypto.HashToken([]byte(token))
	return s.store.deleteLocalSession(ctx, tokHash[:])
}

func (s *Service) UpdateLocalUser(ctx context.Context, username, role string, allowedRoots []string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return ErrInvalidConfig
	}
	existing, err := s.store.getLocalUser(ctx, username)
	if err != nil {
		return err
	}
	if role != LocalRoleAdmin && role != LocalRoleUser {
		role = existing.Role
	}
	if existing.Role == LocalRoleAdmin && role != LocalRoleAdmin {
		admins, err := s.store.countAdminUsers(ctx)
		if err != nil {
			return err
		}
		if admins <= 1 {
			return ErrConflict
		}
	}
	if allowedRoots == nil {
		allowedRoots = []string{}
	}
	rootsJSON, err := json.Marshal(allowedRoots)
	if err != nil {
		return err
	}
	return s.store.updateLocalUser(ctx, username, role, string(rootsJSON))
}

func (s *Service) DeleteLocalUser(ctx context.Context, username string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return ErrInvalidConfig
	}
	existing, err := s.store.getLocalUser(ctx, username)
	if err != nil {
		return err
	}
	if existing.Role == LocalRoleAdmin {
		admins, err := s.store.countAdminUsers(ctx)
		if err != nil {
			return err
		}
		if admins <= 1 {
			return ErrConflict
		}
	}
	return s.store.deleteLocalUser(ctx, username)
}

func (s *Service) ChangeLocalPassword(ctx context.Context, username, oldPassword, newPassword string) (LocalSessionView, error) {
	username = strings.TrimSpace(username)
	if username == "" || oldPassword == "" || newPassword == "" {
		return LocalSessionView{}, ErrInvalidConfig
	}
	u, err := s.store.getLocalUser(ctx, username)
	if err != nil {
		return LocalSessionView{}, ErrUnauthorized
	}
	derived := crypto.DerivePassphraseKey([]byte(oldPassword), u.PasswordSalt)
	match := subtle.ConstantTimeCompare(derived, u.PasswordHash) == 1
	crypto.Zeroize(derived)
	if !match {
		return LocalSessionView{}, ErrUnauthorized
	}
	salt, err := crypto.RandomBytes(crypto.Argon2SaltSize)
	if err != nil {
		return LocalSessionView{}, err
	}
	hash := crypto.DerivePassphraseKey([]byte(newPassword), salt)
	err = s.store.updateLocalUserPassword(ctx, username, salt, append([]byte(nil), hash...))
	crypto.Zeroize(hash)
	if err != nil {
		return LocalSessionView{}, err
	}
	_ = s.store.deleteSessionsByUsername(ctx, username)
	return s.LoginLocalUser(ctx, username, newPassword)
}

func (s *Service) effectiveRequestHost(r *http.Request) string {
	s.mu.RLock()
	trustProxy := s.cfg.TrustProxy
	s.mu.RUnlock()
	if trustProxy {
		if xfh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfh != "" {
			first, _, _ := strings.Cut(xfh, ",")
			if trimmed := strings.TrimSpace(first); trimmed != "" {
				return trimmed
			}
		}
	}
	return r.Host
}

func (s *Service) isOriginExplicitlyAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	normOrigin := strings.ToLower(strings.TrimRight(origin, "/"))
	normHost := strings.ToLower(u.Host)
	s.mu.RLock()
	list := s.cfg.AllowedOrigins
	s.mu.RUnlock()
	for _, allowed := range list {
		a := strings.ToLower(strings.TrimRight(strings.TrimSpace(allowed), "/"))
		if a == "" {
			continue
		}
		if a == "*" || a == normOrigin || a == normHost {
			return true
		}
	}
	return false
}

func (s *Service) isAllowedOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin != "" {
		u, err := url.Parse(origin)
		if err == nil && strings.EqualFold(u.Host, s.effectiveRequestHost(r)) {
			return true
		}
		return s.isOriginExplicitlyAllowed(origin)
	}
	if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" && sfs != "same-origin" && sfs != "none" {
		return false
	}
	return true
}

func (s *Service) wsOriginPatterns(r *http.Request) []string {
	seen := make(map[string]struct{})
	var patterns []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		lk := strings.ToLower(p)
		if _, ok := seen[lk]; ok {
			return
		}
		seen[lk] = struct{}{}
		patterns = append(patterns, p)
	}
	if h := s.effectiveRequestHost(r); h != "" {
		add(h)
	}
	s.mu.RLock()
	list := s.cfg.AllowedOrigins
	s.mu.RUnlock()
	for _, allowed := range list {
		a := strings.TrimSpace(allowed)
		if a == "" {
			continue
		}
		if a == "*" {
			add("*")
			continue
		}
		if strings.Contains(a, "://") {
			if u, err := url.Parse(a); err == nil && u.Host != "" {
				add(u.Host)
				continue
			}
		}
		add(a)
	}
	return patterns
}

func writeCORSHeaders(w http.ResponseWriter, origin string) {
	w.Header().Add("Vary", "Origin")
	if origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
	} else {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Resonare-File-Key")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Max-Age", "600")
}

func (s *Service) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/lan/p2p/") {
			next.ServeHTTP(w, r)
			return
		}
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		originAllowed := s.isAllowedOrigin(r)
		if origin != "" && originAllowed {
			writeCORSHeaders(w, origin)
		}
		if r.Method == http.MethodOptions {
			if origin == "" || originAllowed {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			writeErr(w, http.StatusForbidden, errors.New("cross-origin request blocked"))
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if !originAllowed {
				writeErr(w, http.StatusForbidden, errors.New("cross-origin request blocked"))
				return
			}
			ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
			if r.ContentLength > 0 && ct != "" && !strings.HasPrefix(ct, "application/json") {
				writeErr(w, http.StatusUnsupportedMediaType, errors.New("application/json required"))
				return
			}
		}
		if p == PathAPIHealth ||
			p == PathAPIAuthStatus ||
			p == PathAPIAuthSetup ||
			p == PathAPIAuthLogin {
			next.ServeHTTP(w, r)
			return
		}
		enabled, err := s.AuthEnabled(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if !enabled {
			next.ServeHTTP(w, r)
			return
		}
		user, err := s.AuthenticateToken(r.Context(), extractBearerOrQueryToken(r))
		if err != nil {
			writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
			return
		}
		ctx := context.WithValue(r.Context(), localUserCtxKey{}, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}