package leaf

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/INFNYTY/resonare/pkg/crypto"
)

type localUserCtxKey struct{}

type LocalUserContext struct {
	Username     string   `json:"username"`
	Role         string   `json:"role"`
	AllowedRoots []string `json:"allowedRoots"`
}

func (u LocalUserContext) CanAccessRoot(rootPubHex string) bool {
	if u.Role == LocalRoleAdmin || len(u.AllowedRoots) == 0 {
		return true
	}
	for _, allowed := range u.AllowedRoots {
		if allowed == rootPubHex {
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
	n, err := s.store.countLocalUsers(ctx)
	if err != nil {
		return LocalSessionView{}, err
	}
	if n > 0 {
		return LocalSessionView{}, ErrConflict
	}
	if err := s.CreateLocalUser(ctx, username, password, LocalRoleAdmin, nil); err != nil {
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

func (s *Service) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == PathAPIHealth ||
			p == PathAPIAuthStatus ||
			p == PathAPIAuthSetup ||
			p == PathAPIAuthLogin ||
			strings.HasPrefix(p, "/api/lan/p2p/") {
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