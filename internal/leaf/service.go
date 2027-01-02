package leaf

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/google/uuid"
)

type Config struct {
	DataDir            string
	MasterKey          []byte
	Passphrase         string
	IsBot              bool
	Embedded           bool
	AllowedOrigins     []string
	TrustProxy         bool
	AllowedMediaHosts  []string
	CustomCAPEM        []byte
	StationConfigPath  string
	OnStationConfigSet func(StationRuntimeConfig) error
	Clock              func() time.Time
	RPCTimeout         time.Duration
	ReconnectBase      time.Duration
	ReconnectMax       time.Duration
}

type StationRuntimeConfig struct {
	DataDir           string   `json:"dataDir"`
	Embedded          bool     `json:"embedded"`
	AllowedOrigins    []string `json:"allowedOrigins"`
	TrustProxy        bool     `json:"trustProxy"`
	AllowedMediaHosts []string `json:"allowedMediaHosts"`
	LANDiscovery      bool     `json:"lanDiscovery"`
}

type RootView struct {
	RootPub   string `json:"rootPub"`
	Label     string `json:"label"`
	CreatedMs int64  `json:"createdMs"`
}

type LeafView struct {
	LeafPub           string   `json:"leafPub"`
	RootPub           string   `json:"rootPub"`
	AgreementPub      string   `json:"agreementPub"`
	Label             string   `json:"label"`
	DisplayName       string   `json:"displayName"`
	Revision          uint64   `json:"revision"`
	CreatedMs         int64    `json:"createdMs"`
	RegisteredServers []string `json:"registeredServers"`
}

type ServerView struct {
	ServerID   string                        `json:"serverId"`
	ServerPub  string                        `json:"serverPub"`
	HostServer string                        `json:"hostServer"`
	WSURL      string                        `json:"wsUrl"`
	RootPub    string                        `json:"rootPub"`
	Connected  bool                          `json:"connected"`
	Policy     *protocol.ServerPolicyPayload `json:"policy,omitempty"`
}

type MemberView struct {
	LeafPub     string `json:"leafPub"`
	Role        string `json:"role"`
	DisplayName string `json:"displayName,omitempty"`
}

type CardView struct {
	CardType     string         `json:"cardType"`
	Version      uint16         `json:"version"`
	Data         map[string]any `json:"data,omitempty"`
	FallbackText string         `json:"fallbackText"`
}

type DMView struct {
	ServerID     string `json:"serverId"`
	ChannelID    string `json:"channelId"`
	PeerLeaf     string `json:"peerLeaf"`
	PeerName     string `json:"peerName,omitempty"`
	PeerAgreePub string `json:"peerAgreePub,omitempty"`
	State        string `json:"state"`
	HasKey       bool   `json:"hasKey"`
}

type StylePackView struct {
	PackID       string `json:"packId"`
	Enabled      bool   `json:"enabled"`
	Priority     int    `json:"priority"`
	ManifestJSON string `json:"manifestJson"`
	UpdatedMs    int64  `json:"updatedMs"`
}

type SendMessageOptions struct {
	ServerID      string
	ChannelID     [16]byte
	SenderLeaf    []byte
	TargetLeaf    []byte
	Text          string
	ReplyTo       []byte
	Mentions      [][]byte
	AttachmentIDs [][16]byte
}

type ChannelView struct {
	ServerID       string `json:"serverId"`
	ChannelID      string `json:"channelId"`
	HostServer     string `json:"hostServer"`
	Slug           string `json:"slug"`
	Kind           string `json:"kind"`
	Title          string `json:"title"`
	LeafPub        string `json:"leafPub"`
	OwnerLeaf      string `json:"ownerLeaf,omitempty"`
	JoinPolicy     string `json:"joinPolicy"`
	AllowSameRoot  bool   `json:"allowSameRoot"`
	HasJoinToken   bool   `json:"hasJoinToken"`
	SavedJoinToken string `json:"savedJoinToken,omitempty"`
	LastSeq        uint64 `json:"lastSeq"`
}

type CreateChannelOptions struct {
	ServerID      string
	LeafPub       []byte
	Slug          string
	Kind          string
	Title         string
	JoinPolicy    string
	AllowSameRoot bool
	JoinToken     string
}

type UpdateChannelOptions struct {
	ServerID      string
	ChannelID     [16]byte
	ActorLeaf     []byte
	Title         *string
	JoinPolicy    *string
	AllowSameRoot *bool
	RotateToken   bool
	JoinToken     string
}

type MessageView struct {
	ServerID      string    `json:"serverId"`
	ChannelID     string    `json:"channelId"`
	MessageID     string    `json:"messageId"`
	ChannelSeq    uint64    `json:"channelSeq"`
	ServerTimeMs  int64     `json:"serverTimeMs"`
	SenderLeaf    string    `json:"senderLeaf"`
	TargetLeaf    string    `json:"targetLeaf,omitempty"`
	Kind          string    `json:"kind"`
	Text          string    `json:"text"`
	Retracted     bool      `json:"retracted,omitempty"`
	Encrypted     bool      `json:"encrypted,omitempty"`
	ReplyTo       string    `json:"replyTo,omitempty"`
	Mentions      []string  `json:"mentions,omitempty"`
	AttachmentIDs []string     `json:"attachmentIds,omitempty"`
	Sticker       *StickerView `json:"sticker,omitempty"`
	Card          *CardView    `json:"card,omitempty"`
}

type Service struct {
	cfg        Config
	store      *localStore
	vault      *Vault
	bus        *EventBus
	bridges    *bridgeManager
	lan        *lanManager
	httpClient *http.Client
	tlsConfig  *tls.Config
	loginRate  *loginRateLimiter
	lanActive  bool
	clock      func() time.Time

	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.RWMutex
	conns     map[string]*ServerConn
	members   map[string][]MemberView
	peerAgree map[string][]byte
	peerNames map[string]string
}

func Open(ctx context.Context, cfg Config) (*Service, error) {
	if cfg.DataDir == "" {
		return nil, ErrInvalidConfig
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, err
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	if cfg.RPCTimeout <= 0 {
		cfg.RPCTimeout = DefaultRPCTimeout
	}
	if cfg.ReconnectBase <= 0 {
		cfg.ReconnectBase = DefaultReconnectBase
	}
	if cfg.ReconnectMax <= 0 {
		cfg.ReconnectMax = DefaultReconnectMax
	}

	dbPath := filepath.Join(cfg.DataDir, DefaultSQLiteFileName)
	st, err := openLocalStore(ctx, dbPath)
	if err != nil {
		return nil, err
	}

	vault := NewLockedVault()
	salt, checker, err := st.getVaultMeta(ctx)
	if errors.Is(err, ErrNotFound) {
		var key []byte
		if len(cfg.MasterKey) == crypto.AEADKeySize {
			key = append([]byte(nil), cfg.MasterKey...)
		} else if cfg.Passphrase != "" {
			salt, err = crypto.RandomBytes(crypto.Argon2SaltSize)
			if err != nil {
				_ = st.Close()
				return nil, err
			}
			key = crypto.DerivePassphraseKey([]byte(cfg.Passphrase), salt)
		} else {
			_ = st.Close()
			return nil, ErrVaultLocked
		}
		if err := vault.UnlockWithKey(key); err != nil {
			crypto.Zeroize(key)
			_ = st.Close()
			return nil, err
		}
		crypto.Zeroize(key)
		chk, err := vault.MakeChecker()
		if err != nil {
			_ = st.Close()
			return nil, err
		}
		if err := st.putVaultMeta(ctx, salt, chk); err != nil {
			_ = st.Close()
			return nil, err
		}
	} else if err != nil {
		_ = st.Close()
		return nil, err
	} else {
		var key []byte
		if len(cfg.MasterKey) == crypto.AEADKeySize {
			key = append([]byte(nil), cfg.MasterKey...)
		} else if cfg.Passphrase != "" && len(salt) == crypto.Argon2SaltSize {
			key = crypto.DerivePassphraseKey([]byte(cfg.Passphrase), salt)
		} else {
			_ = st.Close()
			return nil, ErrVaultLocked
		}
		err = vault.UnlockWithKey(key)
		crypto.Zeroize(key)
		if err != nil {
			_ = st.Close()
			return nil, err
		}
		if err := vault.VerifyChecker(checker); err != nil {
			vault.Lock()
			_ = st.Close()
			return nil, err
		}
	}

	runCtx, cancel := context.WithCancel(context.Background())
	tr := http.DefaultTransport.(*http.Transport).Clone()
	var tlsCfg *tls.Config
	if len(cfg.CustomCAPEM) > 0 {
		pool, _ := x509.SystemCertPool()
		if pool == nil {
			pool = x509.NewCertPool()
		}
		if pool.AppendCertsFromPEM(cfg.CustomCAPEM) {
			tlsCfg = &tls.Config{RootCAs: pool}
			tr.TLSClientConfig = tlsCfg
		}
	}
	svc := &Service{
		cfg:       cfg,
		store:     st,
		vault:     vault,
		bus:       NewEventBus(DefaultEventBuffer),
		bridges:   newBridgeManager(),
		lan:       newLANManager(),
		tlsConfig: tlsCfg,
		loginRate: newLoginRateLimiter(),
		clock:     cfg.Clock,
		ctx:       runCtx,
		cancel:    cancel,
		conns:     make(map[string]*ServerConn),
		members:   make(map[string][]MemberView),
		peerAgree: make(map[string][]byte),
		peerNames: make(map[string]string),
	}
	svc.httpClient = &http.Client{
		Timeout:   5 * time.Minute,
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("leaf: too many media redirects")
			}
			srvID, _ := req.Context().Value(mediaServerIDCtxKey{}).(string)
			if err := svc.validateDirectMediaURL(srvID, req.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
	go svc.autoConnectSavedServers()
	return svc, nil
}

func (s *Service) Close() {
	s.cancel()
	s.mu.Lock()
	conns := make([]*ServerConn, 0, len(s.conns))
	for id, c := range s.conns {
		conns = append(conns, c)
		delete(s.conns, id)
	}
	s.mu.Unlock()
	for _, c := range conns {
		c.Close()
	}
	if s.httpClient != nil {
		s.httpClient.CloseIdleConnections()
	}
	if s.lan != nil && s.lan.httpClient != nil {
		s.lan.httpClient.CloseIdleConnections()
	}
	s.vault.Lock()
	_ = s.store.Close()
}

func (s *Service) Bus() *EventBus {
	return s.bus
}

func (s *Service) CreateRoot(ctx context.Context, label string) (RootView, error) {
	pub, priv, err := crypto.GenerateSigningKeypair()
	if err != nil {
		return RootView{}, err
	}
	return s.ImportRoot(ctx, pub, priv, label)
}

func (s *Service) ImportRoot(ctx context.Context, pub ed25519.PublicKey, priv ed25519.PrivateKey, label string) (RootView, error) {
	sealed, err := s.vault.Seal(priv, []byte(VaultRootAAD))
	if err != nil {
		return RootView{}, err
	}
	nowMs := s.clock().UnixMilli()
	row := RootRow{
		RootPub:    pub,
		SealedPriv: sealed,
		Label:      label,
		CreatedMs:  nowMs,
	}
	if err := s.store.insertRoot(ctx, row); err != nil {
		return RootView{}, err
	}
	return RootView{
		RootPub:   hex.EncodeToString(pub),
		Label:     label,
		CreatedMs: nowMs,
	}, nil
}

func (s *Service) ExportRootPriv(ctx context.Context, rootPub []byte) (ed25519.PrivateKey, error) {
	return s.loadRootPriv(ctx, rootPub)
}

func (s *Service) ListRoots(ctx context.Context) ([]RootView, error) {
	rows, err := s.store.listRoots(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RootView, 0, len(rows))
	for _, r := range rows {
		out = append(out, RootView{
			RootPub:   hex.EncodeToString(r.RootPub),
			Label:     r.Label,
			CreatedMs: r.CreatedMs,
		})
	}
	return out, nil
}

func (s *Service) CreateLeaf(ctx context.Context, rootPub []byte, label, displayName string) (LeafView, error) {
	if _, err := s.store.getRoot(ctx, rootPub); err != nil {
		return LeafView{}, err
	}
	pub, priv, err := crypto.GenerateSigningKeypair()
	if err != nil {
		return LeafView{}, err
	}
	agrPriv, err := crypto.GenerateAgreementKeypair()
	if err != nil {
		return LeafView{}, err
	}
	sealedSign, err := s.vault.Seal(priv, []byte(VaultLeafSignAAD))
	if err != nil {
		return LeafView{}, err
	}
	sealedAgree, err := s.vault.Seal(agrPriv.Bytes(), []byte(VaultLeafAgreeAAD))
	if err != nil {
		return LeafView{}, err
	}
	nowMs := s.clock().UnixMilli()
	row := LeafRow{
		LeafPub:      pub,
		RootPub:      rootPub,
		AgreementPub: agrPriv.PublicKey().Bytes(),
		SealedSign:   sealedSign,
		SealedAgree:  sealedAgree,
		Label:        label,
		DisplayName:  displayName,
		Revision:     1,
		CreatedMs:    nowMs,
	}
	if err := s.store.insertLeaf(ctx, row); err != nil {
		return LeafView{}, err
	}
	return LeafView{
		LeafPub:           hex.EncodeToString(pub),
		RootPub:           hex.EncodeToString(rootPub),
		AgreementPub:      hex.EncodeToString(row.AgreementPub),
		Label:             label,
		DisplayName:       displayName,
		Revision:          1,
		CreatedMs:         nowMs,
		RegisteredServers: []string{},
	}, nil
}

func (s *Service) ListLeaves(ctx context.Context) ([]LeafView, error) {
	rows, err := s.store.listLeaves(ctx)
	if err != nil {
		return nil, err
	}
	regs, _ := s.store.listLeafRegistrations(ctx)
	out := make([]LeafView, 0, len(rows))
	for _, l := range rows {
		pubHex := hex.EncodeToString(l.LeafPub)
		srvList := regs[pubHex]
		if srvList == nil {
			srvList = []string{}
		}
		out = append(out, LeafView{
			LeafPub:           pubHex,
			RootPub:           hex.EncodeToString(l.RootPub),
			AgreementPub:      hex.EncodeToString(l.AgreementPub),
			Label:             l.Label,
			DisplayName:       l.DisplayName,
			Revision:          l.Revision,
			CreatedMs:         l.CreatedMs,
			RegisteredServers: srvList,
		})
	}
	return out, nil
}

func (s *Service) loadRootPriv(ctx context.Context, rootPub []byte) (ed25519.PrivateKey, error) {
	row, err := s.store.getRoot(ctx, rootPub)
	if err != nil {
		return nil, err
	}
	privBytes, err := s.vault.Open(row.SealedPriv, []byte(VaultRootAAD))
	if err != nil {
		return nil, err
	}
	return ed25519.PrivateKey(privBytes), nil
}

func (s *Service) loadLeafPriv(ctx context.Context, leafPub []byte) (LeafRow, ed25519.PrivateKey, error) {
	row, err := s.store.getLeaf(ctx, leafPub)
	if err != nil {
		return LeafRow{}, nil, err
	}
	privBytes, err := s.vault.Open(row.SealedSign, []byte(VaultLeafSignAAD))
	if err != nil {
		return LeafRow{}, nil, err
	}
	return row, ed25519.PrivateKey(privBytes), nil
}

func fallbackHostFromURL(wsURL, serverID string) string {
	if u, err := url.Parse(wsURL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	if len(serverID) >= 12 {
		return serverID[:12]
	}
	return serverID
}

func (s *Service) resolveServerBindingID(ctx context.Context, serverPub, rootPub []byte) (string, error) {
	srvs, err := s.store.listServers(ctx)
	if err != nil {
		return "", err
	}
	byID := make(map[string]ServerRow, len(srvs))
	for _, sv := range srvs {
		byID[sv.ServerID] = sv
		if bytes.Equal(sv.ServerPub, serverPub) && bytes.Equal(sv.RootPub, rootPub) {
			return sv.ServerID, nil
		}
	}
	baseID := hex.EncodeToString(serverPub)
	if existing, ok := byID[baseID]; !ok {
		return baseID, nil
	} else if !bytes.Equal(existing.ServerPub, serverPub) {
		return "", ErrServerPinMismatch
	}
	suffix := rootPub
	if len(suffix) > 8 {
		suffix = suffix[:8]
	}
	scopedID := baseID + "." + hex.EncodeToString(suffix)
	if existing, ok := byID[scopedID]; !ok {
		return scopedID, nil
	} else if bytes.Equal(existing.ServerPub, serverPub) && bytes.Equal(existing.RootPub, rootPub) {
		return scopedID, nil
	} else if !bytes.Equal(existing.ServerPub, serverPub) {
		return "", ErrServerPinMismatch
	}
	fullScopedID := baseID + "." + hex.EncodeToString(rootPub)
	if existing, ok := byID[fullScopedID]; ok {
		if !bytes.Equal(existing.ServerPub, serverPub) {
			return "", ErrServerPinMismatch
		}
		if len(existing.RootPub) > 0 && !bytes.Equal(existing.RootPub, rootPub) {
			return "", ErrConflict
		}
	}
	return fullScopedID, nil
}

func normalizeRelayWSURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrInvalidConfig
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "ws://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return "", ErrInvalidConfig
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	case "ws", "wss":
		u.Scheme = strings.ToLower(u.Scheme)
	default:
		return "", ErrInvalidConfig
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/ws"
	}
	u.Fragment = ""
	return u.String(), nil
}

func (s *Service) autoConnectSavedServers() {
	rows, err := s.store.listServers(s.ctx)
	if err != nil {
		return
	}
	for _, row := range rows {
		if s.ctx.Err() != nil {
			return
		}
		if strings.TrimSpace(row.WSURL) == "" {
			continue
		}
		s.mu.RLock()
		_, exists := s.conns[row.ServerID]
		s.mu.RUnlock()
		if exists {
			continue
		}
		rootPriv, err := s.loadRootPriv(s.ctx, row.RootPub)
		if err != nil {
			continue
		}
		wsURL, err := normalizeRelayWSURL(row.WSURL)
		if err != nil {
			continue
		}
		conn := s.buildConn(row.ServerID, wsURL, ed25519.PublicKey(row.ServerPub), rootPriv)
		s.replaceConn(row.ServerID, conn)
		go conn.connectWithRetry()
	}
}

func (s *Service) removeConnIfSame(serverID string, target *ServerConn) {
	s.mu.Lock()
	if s.conns[serverID] == target {
		delete(s.conns, serverID)
	}
	s.mu.Unlock()
}

func (s *Service) StationConfig() StationRuntimeConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	origins := append([]string(nil), s.cfg.AllowedOrigins...)
	if origins == nil {
		origins = []string{}
	}
	mediaHosts := append([]string(nil), s.cfg.AllowedMediaHosts...)
	if mediaHosts == nil {
		mediaHosts = []string{}
	}
	return StationRuntimeConfig{
		DataDir:           s.cfg.DataDir,
		Embedded:          s.cfg.Embedded,
		AllowedOrigins:    origins,
		TrustProxy:        s.cfg.TrustProxy,
		AllowedMediaHosts: mediaHosts,
		LANDiscovery:      s.lanActive,
	}
}

func (s *Service) UpdateStationConfig(origins []string, trustProxy bool, mediaHosts []string) (StationRuntimeConfig, error) {
	cleanOrigins := normalizeStringList(origins)
	cleanMedia := normalizeStringList(mediaHosts)
	s.mu.Lock()
	s.cfg.AllowedOrigins = cleanOrigins
	s.cfg.TrustProxy = trustProxy
	s.cfg.AllowedMediaHosts = cleanMedia
	cb := s.cfg.OnStationConfigSet
	s.mu.Unlock()
	view := s.StationConfig()
	if cb != nil {
		if err := cb(view); err != nil {
			return view, err
		}
	}
	return view, nil
}

func normalizeStringList(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, item := range in {
		v := strings.TrimSpace(item)
		if v == "" {
			continue
		}
		lk := strings.ToLower(v)
		if _, ok := seen[lk]; ok {
			continue
		}
		seen[lk] = struct{}{}
		out = append(out, v)
	}
	return out
}

func (s *Service) ConnectWithInvite(ctx context.Context, rootPub []byte, inviteCode, wsURLOverride string) (ServerView, error) {
	payload, _, err := protocol.DecodeAndVerifyInviteCode(inviteCode)
	if err != nil {
		return ServerView{}, err
	}
	rawWSURL := wsURLOverride
	if rawWSURL == "" {
		rawWSURL = payload.AddressHint
	}
	wsURL, err := normalizeRelayWSURL(rawWSURL)
	if err != nil {
		return ServerView{}, err
	}

	serverID, err := s.resolveServerBindingID(ctx, payload.ServerPub, rootPub)
	if err != nil {
		return ServerView{}, err
	}

	rootPriv, err := s.loadRootPriv(ctx, rootPub)
	if err != nil {
		return ServerView{}, err
	}

	conn := s.buildConn(serverID, wsURL, ed25519.PublicKey(payload.ServerPub), rootPriv)
	s.replaceConn(serverID, conn)
	pol, err := conn.ConnectOnce(ctx, payload.Token)
	if err != nil {
		s.removeConnIfSame(serverID, conn)
		conn.Close()
		return ServerView{}, err
	}

	hostServer := strings.TrimSpace(conn.HostServer())
	if hostServer == "" {
		hostServer = fallbackHostFromURL(wsURL, serverID)
	}
	row := ServerRow{
		ServerID:   serverID,
		ServerPub:  payload.ServerPub,
		HostServer: hostServer,
		WSURL:      wsURL,
		RootPub:    rootPub,
		CreatedMs:  s.clock().UnixMilli(),
	}
	if err := s.store.upsertServer(ctx, row); err != nil {
		s.removeConnIfSame(serverID, conn)
		conn.Close()
		return ServerView{}, err
	}

	polCopy := pol
	return ServerView{
		ServerID:   row.ServerID,
		ServerPub:  hex.EncodeToString(row.ServerPub),
		HostServer: row.HostServer,
		WSURL:      row.WSURL,
		RootPub:    hex.EncodeToString(row.RootPub),
		Connected:  true,
		Policy:     &polCopy,
	}, nil
}

func (s *Service) ConnectServer(ctx context.Context, serverID, wsURLOverride string) error {
	row, err := s.store.getServer(ctx, serverID)
	if err != nil {
		return err
	}
	rawWSURL := wsURLOverride
	if rawWSURL == "" {
		rawWSURL = row.WSURL
	}
	wsURL, err := normalizeRelayWSURL(rawWSURL)
	if err != nil {
		return err
	}
	rootPriv, err := s.loadRootPriv(ctx, row.RootPub)
	if err != nil {
		return err
	}
	conn := s.buildConn(serverID, wsURL, ed25519.PublicKey(row.ServerPub), rootPriv)
	s.replaceConn(serverID, conn)
	if _, err := conn.ConnectOnce(ctx, nil); err != nil {
		if wsURLOverride != "" && wsURL != row.WSURL {
			row.WSURL = wsURL
			_ = s.store.upsertServer(ctx, row)
		}
		go conn.connectWithRetry()
		return err
	}
	changed := false
	if wsURL != row.WSURL {
		row.WSURL = wsURL
		changed = true
	}
	if h := strings.TrimSpace(conn.HostServer()); h != "" && h != row.HostServer {
		row.HostServer = h
		changed = true
	} else if row.HostServer == "" || (len(serverID) >= 12 && row.HostServer == serverID[:12]) {
		if fb := fallbackHostFromURL(wsURL, serverID); fb != "" && fb != row.HostServer {
			row.HostServer = fb
			changed = true
		}
	}
	if changed {
		_ = s.store.upsertServer(ctx, row)
	}
	return nil
}

func (s *Service) syncServerChannels(serverID string) {
	channels, err := s.store.listChannels(s.ctx, serverID)
	if err != nil {
		return
	}
	for _, ch := range channels {
		if s.ctx.Err() != nil {
			return
		}
		_, _, _ = s.SyncChannel(s.ctx, serverID, ch.ChannelID)
	}
}

func (s *Service) DisconnectServer(serverID string) {
	s.mu.Lock()
	c := s.conns[serverID]
	delete(s.conns, serverID)
	s.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

func (s *Service) buildConn(serverID, wsURL string, serverPub ed25519.PublicKey, rootPriv ed25519.PrivateKey) *ServerConn {
	return newServerConn(s.ctx, connOptions{
		serverID:      serverID,
		wsURL:         wsURL,
		expectedPub:   serverPub,
		rootPriv:      rootPriv,
		isBot:         s.cfg.IsBot,
		rpcTimeout:    s.cfg.RPCTimeout,
		writeTimeout:  DefaultWriteTimeout,
		reconnectBase: s.cfg.ReconnectBase,
		reconnectMax:  s.cfg.ReconnectMax,
		tlsConfig:     s.tlsConfig,
		onDelta: func(frame protocol.DeltaFrame) {
			s.handleIncomingDelta(serverID, frame)
		},
		onEvent: func(ev protocol.ServerEvent) {
			s.handleIncomingEvent(serverID, ev)
		},
		onState: func(connected bool, pub []byte) {
			evType := EventDisconnected
			if connected {
				evType = EventConnected
				go s.syncServerChannels(serverID)
			}
			s.bus.Publish(Event{
				Type:   evType,
				TimeMs: s.clock().UnixMilli(),
				Data:   map[string]string{"serverId": serverID, "serverPub": hex.EncodeToString(pub)},
			})
		},
		onRegLeaves: func(leaves [][]byte) {
			nowMs := s.clock().UnixMilli()
			for _, lf := range leaves {
				_ = s.store.ensureLeafRegistrationStub(s.ctx, serverID, lf, nowMs)
			}
		},
	})
}

func (s *Service) replaceConn(serverID string, conn *ServerConn) {
	s.mu.Lock()
	prev := s.conns[serverID]
	s.conns[serverID] = conn
	s.mu.Unlock()
	if prev != nil {
		prev.Close()
	}
}

func (s *Service) getConn(serverID string) (*ServerConn, error) {
	s.mu.RLock()
	c := s.conns[serverID]
	s.mu.RUnlock()
	if c == nil || !c.IsConnected() {
		return nil, ErrNotConnected
	}
	return c, nil
}

func (s *Service) handleIncomingEvent(serverID string, ev protocol.ServerEvent) {
	nowMs := s.clock().UnixMilli()
	switch ev.Event {
	case protocol.EventSyncBridgeOpened:
		var data protocol.SyncBridgeOpenedEvent
		if protocol.UnmarshalCBOR(ev.Data, &data) == nil {
			go s.handleBridgeOpened(serverID, data)
		}
	case protocol.EventSyncBridgeData:
		var data protocol.SyncBridgeDataEvent
		if protocol.UnmarshalCBOR(ev.Data, &data) == nil {
			s.handleBridgeData(serverID, data)
		}
	case protocol.EventSyncBridgeClosed:
		var data protocol.SyncBridgeClosedEvent
		if protocol.UnmarshalCBOR(ev.Data, &data) == nil {
			s.handleBridgeClosed(data.OfferID)
		}
	case protocol.EventDMRequest:
		var data protocol.DMRequestEvent
		if protocol.UnmarshalCBOR(ev.Data, &data) == nil {
			if len(data.InitiatorAgreePub) == crypto.X25519KeySize {
				s.cachePeerAgreePub(data.InitiatorLeaf, data.InitiatorAgreePub)
			}
			initName := verifySignedProfileName(data.InitiatorLeaf, data.InitiatorProfile)
			if initName != "" {
				s.cachePeerName(data.InitiatorLeaf, initName)
			}
			out := map[string]any{
				"serverId":      serverID,
				"channelId":     hex.EncodeToString(data.ChannelID[:]),
				"initiatorLeaf": hex.EncodeToString(data.InitiatorLeaf),
				"targetLeaf":    hex.EncodeToString(data.TargetLeaf),
				"expiresAtMs":   data.ExpiresAtMs,
			}
			if len(data.InitiatorAgreePub) > 0 {
				out["initiatorAgreePub"] = hex.EncodeToString(data.InitiatorAgreePub)
			}
			if initName != "" {
				out["initiatorName"] = initName
			}
			s.bus.Publish(Event{Type: EventDMRequest, TimeMs: nowMs, Data: out})
		}
	case protocol.EventDMState:
		var data protocol.DMStateEvent
		if protocol.UnmarshalCBOR(ev.Data, &data) == nil {
			if data.State == protocol.DMStateDestroyed {
				_ = s.store.clearDMKeySecret(s.ctx, serverID, data.ChannelID, protocol.DMStateDestroyed)
			} else if data.State != "" {
				_ = s.store.updateDMKeyState(s.ctx, serverID, data.ChannelID, data.State)
			}
			s.bus.Publish(Event{Type: EventDMState, TimeMs: nowMs, Data: map[string]any{
				"serverId":  serverID,
				"channelId": hex.EncodeToString(data.ChannelID[:]),
				"state":     data.State,
			}})
		}
	case protocol.EventChannelMemberRemoved:
		var data protocol.MemberRemovedEvent
		if protocol.UnmarshalCBOR(ev.Data, &data) == nil {
			targetHex := hex.EncodeToString(data.TargetLeaf)
			key := memberCacheKey(serverID, data.ChannelID)
			s.mu.Lock()
			prev := s.members[key]
			next := make([]MemberView, 0, len(prev))
			for _, m := range prev {
				if m.LeafPub != targetHex {
					next = append(next, m)
				}
			}
			s.members[key] = next
			s.mu.Unlock()
			s.bus.Publish(Event{Type: protocol.EventChannelMemberRemoved, TimeMs: nowMs, Data: map[string]any{
				"serverId":   serverID,
				"channelId":  hex.EncodeToString(data.ChannelID[:]),
				"targetLeaf": targetHex,
				"reason":     data.Reason,
			}})
		}
	case protocol.EventChannelBanned:
		var data protocol.ChannelBannedEvent
		if protocol.UnmarshalCBOR(ev.Data, &data) == nil {
			s.bus.Publish(Event{Type: EventChannelBan, TimeMs: nowMs, Data: map[string]any{
				"serverId":   serverID,
				"channelId":  hex.EncodeToString(data.ChannelID[:]),
				"bannedAtMs": data.BannedAtMs,
			}})
		}
	case protocol.EventAdminAlert:
		var data protocol.AdminAlertEvent
		if protocol.UnmarshalCBOR(ev.Data, &data) == nil {
			s.bus.Publish(Event{Type: EventAdminAlert, TimeMs: nowMs, Data: map[string]any{
				"serverId":   serverID,
				"channelId":  hex.EncodeToString(data.ChannelID[:]),
				"actorLeaf":  hex.EncodeToString(data.ActorLeaf),
				"targetLeaf": hex.EncodeToString(data.TargetLeaf),
				"action":     data.Action,
			}})
		}
	case protocol.EventChannelUpdated:
		var info protocol.ChannelInfo
		if protocol.UnmarshalCBOR(ev.Data, &info) == nil {
			updateSealed := info.JoinPolicy == protocol.JoinPolicyInviteOnly || !info.HasJoinToken
			_ = s.store.updateChannelMeta(s.ctx, serverID, info.ChannelID, info.Title, info.JoinPolicy, info.AllowSameRoot, info.HasJoinToken, updateSealed, nil)
			s.bus.Publish(Event{Type: EventChannelUpdated, TimeMs: nowMs, Data: map[string]any{
				"serverId":      serverID,
				"channelId":     hex.EncodeToString(info.ChannelID[:]),
				"title":         info.Title,
				"joinPolicy":    info.JoinPolicy,
				"allowSameRoot": info.AllowSameRoot,
				"hasJoinToken":  info.HasJoinToken,
			}})
		}
	case protocol.EventChannelInvited:
		var data protocol.ChannelInvitedEvent
		if protocol.UnmarshalCBOR(ev.Data, &data) == nil {
			_ = s.store.upsertChannel(s.ctx, ChannelRow{
				ServerID:      serverID,
				ChannelID:     data.Channel.ChannelID,
				HostServer:    data.Channel.HostServer,
				Slug:          data.Channel.Slug,
				Kind:          data.Channel.Kind,
				Title:         data.Channel.Title,
				LeafPub:       data.TargetLeaf,
				OwnerLeaf:     data.Channel.OwnerLeaf,
				JoinPolicy:    data.Channel.JoinPolicy,
				AllowSameRoot: data.Channel.AllowSameRoot,
				HasJoinToken:  data.Channel.HasJoinToken,
				LastSeq:       data.Channel.NextSeq,
			})
			go func(chID [16]byte) {
				_, _, _ = s.SyncChannel(s.ctx, serverID, chID)
			}(data.Channel.ChannelID)
			s.bus.Publish(Event{Type: EventChannelInvited, TimeMs: nowMs, Data: map[string]any{
				"serverId":   serverID,
				"channelId":  hex.EncodeToString(data.Channel.ChannelID[:]),
				"targetLeaf": hex.EncodeToString(data.TargetLeaf),
			}})
		}
	case protocol.EventChannelDeleted:
		var data protocol.ChannelDeletedEvent
		if protocol.UnmarshalCBOR(ev.Data, &data) == nil {
			s.mu.Lock()
			delete(s.members, memberCacheKey(serverID, data.ChannelID))
			s.mu.Unlock()
			_ = s.store.deleteChannel(s.ctx, serverID, data.ChannelID)
			s.bus.Publish(Event{Type: EventChannelDeleted, TimeMs: nowMs, Data: map[string]any{
				"serverId":  serverID,
				"channelId": hex.EncodeToString(data.ChannelID[:]),
			}})
		}
	}
}

func (s *Service) handleIncomingDelta(serverID string, frame protocol.DeltaFrame) {
	row, inserted, err := s.persistDelta(s.ctx, serverID, frame)
	if err != nil || !inserted {
		return
	}
	if muted, mErr := s.store.isLeafMuted(s.ctx, frame.Object.Signer); mErr == nil && muted {
		return
	}
	s.bus.Publish(Event{
		Type:   EventDelta,
		TimeMs: s.clock().UnixMilli(),
		Data:   s.toMessageViewEnriched(s.ctx, row),
	})
}

func (s *Service) persistDelta(ctx context.Context, serverID string, frame protocol.DeltaFrame) (MessageRow, bool, error) {
	if err := protocol.VerifySigned(frame.Object); err != nil {
		return MessageRow{}, false, err
	}
	rawSigned, err := protocol.MarshalCBOR(frame.Object)
	if err != nil {
		return MessageRow{}, false, err
	}

	var msgID [16]byte
	var text string
	switch frame.Object.Kind {
	case protocol.SignKindChannelMessage:
		var payload protocol.ChannelMessagePayload
		if err := protocol.UnmarshalCBOR(frame.Object.Payload, &payload); err != nil {
			return MessageRow{}, false, err
		}
		if payload.ChannelID != frame.ChannelID {
			return MessageRow{}, false, protocol.ErrInvalidSignature
		}
		msgID = payload.MessageID
		text = payload.Text
	case protocol.SignKindCardMessage:
		var payload protocol.CardMessagePayload
		if err := protocol.UnmarshalCBOR(frame.Object.Payload, &payload); err != nil {
			return MessageRow{}, false, err
		}
		if payload.ChannelID != frame.ChannelID {
			return MessageRow{}, false, protocol.ErrInvalidSignature
		}
		msgID = payload.MessageID
		text = payload.FallbackText
	case protocol.SignKindEncryptedDM:
		var payload protocol.EncryptedDMPayload
		if err := protocol.UnmarshalCBOR(frame.Object.Payload, &payload); err != nil {
			return MessageRow{}, false, err
		}
		if payload.ChannelID != frame.ChannelID {
			return MessageRow{}, false, protocol.ErrInvalidSignature
		}
		msgID = payload.MessageID
		if id, plain, err := s.decryptDMObject(ctx, serverID, frame.ChannelID, frame.Object); err == nil {
			msgID = id
			text = plain
		}
	case protocol.SignKindRetractNotice:
		var payload protocol.RetractNoticePayload
		if err := protocol.UnmarshalCBOR(frame.Object.Payload, &payload); err != nil {
			return MessageRow{}, false, err
		}
		if payload.ChannelID != frame.ChannelID {
			return MessageRow{}, false, protocol.ErrInvalidSignature
		}
		_ = s.store.updateChannelMaxSeq(ctx, serverID, frame.ChannelID, frame.ChannelSeq)
		var origSender []byte
		err := s.store.db.QueryRowContext(
			ctx,
			`SELECT sender_leaf FROM messages WHERE server_id = ? AND channel_id = ? AND message_id = ?`,
			serverID, frame.ChannelID[:], payload.TargetMessageID[:],
		).Scan(&origSender)
		if err == nil && hexEqual(origSender, frame.Object.Signer) {
			_ = s.store.markMessageRetracted(ctx, serverID, frame.ChannelID, payload.TargetMessageID)
			s.bus.Publish(Event{
				Type:   EventRetracted,
				TimeMs: s.clock().UnixMilli(),
				Data: map[string]string{
					"serverId":        serverID,
					"channelId":       hex.EncodeToString(frame.ChannelID[:]),
					"targetMessageId": hex.EncodeToString(payload.TargetMessageID[:]),
				},
			})
		}
		return MessageRow{}, false, nil
	default:
		return MessageRow{}, false, protocol.ErrKindMismatch
	}
	row := MessageRow{
		ServerID:     serverID,
		ChannelID:    frame.ChannelID,
		MessageID:    msgID,
		ChannelSeq:   frame.ChannelSeq,
		ServerTimeMs: frame.ServerTimeMs,
		SenderLeaf:   frame.Object.Signer,
		TargetLeaf:   frame.TargetLeaf,
		Kind:         frame.Object.Kind,
		Text:         text,
		RawSigned:    rawSigned,
	}
	inserted, err := s.store.insertMessageDedup(ctx, row)
	return row, inserted, err
}

func (s *Service) RegisterLeafOnServer(ctx context.Context, serverID string, leafPub []byte) (*protocol.CosignedObject, error) {
	srvRow, err := s.store.getServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	leafRow, leafPriv, err := s.loadLeafPriv(ctx, leafPub)
	if err != nil {
		return nil, err
	}
	conn, err := s.getConn(serverID)
	if err != nil {
		return nil, err
	}
	idObj, err := protocol.SealSigned(protocol.SignKindLeafIdentity, leafPriv, protocol.LeafIdentityPayload{
		FormatVersion: protocol.ProtocolVersion,
		LeafPub:       leafRow.LeafPub,
		AgreementPub:  leafRow.AgreementPub,
		ServerPub:     srvRow.ServerPub,
		CreatedAtMs:   s.clock().UnixMilli(),
	})
	if err != nil {
		return nil, err
	}
	var cosigned protocol.CosignedObject
	if err := conn.Call(ctx, protocol.MethodLeafRegister, protocol.LeafRegisterParams{Identity: idObj}, &cosigned); err != nil {
		return nil, err
	}
	if err := protocol.VerifyCosigned(&cosigned, protocol.SignKindLeafIdentity, ed25519.PublicKey(srvRow.ServerPub)); err != nil {
		return nil, err
	}
	if raw, err := protocol.MarshalCBOR(&cosigned); err == nil {
		_ = s.store.upsertLeafRegistration(ctx, serverID, leafPub, raw, s.clock().UnixMilli())
	}
	if name := strings.TrimSpace(leafRow.DisplayName); name != "" {
		rev := leafRow.Revision
		if rev == 0 {
			rev = 1
		}
		if profObj, pErr := protocol.SealSigned(protocol.SignKindProfile, leafPriv, protocol.ProfilePayload{
			Revision:    rev,
			DisplayName: name,
			UpdatedAtMs: s.clock().UnixMilli(),
		}); pErr == nil {
			if conn.Call(ctx, protocol.MethodProfileUpdate, protocol.ProfileUpdateParams{Profile: profObj}, nil) == nil && leafRow.Revision == 0 {
				_ = s.store.updateLeafProfile(ctx, leafPub, name, rev)
			}
		}
	}
	return &cosigned, nil
}

func (s *Service) UpdateProfile(ctx context.Context, serverID string, leafPub []byte, displayName string) error {
	leafRow, leafPriv, err := s.loadLeafPriv(ctx, leafPub)
	if err != nil {
		return err
	}
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	nextRev := leafRow.Revision + 1
	profObj, err := protocol.SealSigned(protocol.SignKindProfile, leafPriv, protocol.ProfilePayload{
		Revision:    nextRev,
		DisplayName: displayName,
		UpdatedAtMs: s.clock().UnixMilli(),
	})
	if err != nil {
		return err
	}
	if err := conn.Call(ctx, protocol.MethodProfileUpdate, protocol.ProfileUpdateParams{Profile: profObj}, nil); err != nil {
		return err
	}
	return s.store.updateLeafProfile(ctx, leafPub, displayName, nextRev)
}

func (s *Service) sealJoinToken(token string) ([]byte, error) {
	if token == "" {
		return nil, nil
	}
	return s.vault.Seal([]byte(token), []byte(VaultJoinTokenAAD))
}

func (s *Service) openJoinToken(sealed []byte) string {
	if len(sealed) == 0 {
		return ""
	}
	plain, err := s.vault.Open(sealed, []byte(VaultJoinTokenAAD))
	if err != nil {
		return ""
	}
	return string(plain)
}

func generateLocalJoinToken() (string, error) {
	raw, err := crypto.RandomBytes(LocalJoinTokenBytes)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func (s *Service) CreateChannel(ctx context.Context, serverID string, leafPub []byte, slug, kind, title string) (protocol.ChannelInfo, error) {
	return s.CreateChannelWithOptions(ctx, CreateChannelOptions{
		ServerID: serverID,
		LeafPub:  leafPub,
		Slug:     slug,
		Kind:     kind,
		Title:    title,
	})
}

func (s *Service) CreateChannelWithOptions(ctx context.Context, opts CreateChannelOptions) (protocol.ChannelInfo, error) {
	conn, err := s.getConn(opts.ServerID)
	if err != nil {
		return protocol.ChannelInfo{}, err
	}
	joinPolicy := strings.TrimSpace(opts.JoinPolicy)
	if joinPolicy == "" {
		joinPolicy = protocol.JoinPolicyToken
	}
	var plainToken string
	var tokenHash []byte
	var sealedToken []byte
	if opts.Kind == protocol.ChannelKindPrivate && joinPolicy == protocol.JoinPolicyToken {
		plainToken = strings.TrimSpace(opts.JoinToken)
		if plainToken == "" {
			plainToken, err = generateLocalJoinToken()
			if err != nil {
				return protocol.ChannelInfo{}, err
			}
		}
		h := crypto.HashToken([]byte(plainToken))
		tokenHash = h[:]
		sealedToken, _ = s.sealJoinToken(plainToken)
	}
	var info protocol.ChannelInfo
	err = conn.Call(ctx, protocol.MethodChannelCreate, protocol.ChannelCreateParams{
		Slug:          opts.Slug,
		Kind:          opts.Kind,
		Title:         opts.Title,
		CreatorLeaf:   opts.LeafPub,
		JoinTokenHash: tokenHash,
		JoinPolicy:    joinPolicy,
		AllowSameRoot: opts.AllowSameRoot,
	}, &info)
	if err != nil {
		return protocol.ChannelInfo{}, err
	}
	if plainToken != "" {
		info.JoinToken = plainToken
	} else if info.JoinToken != "" {
		sealedToken, _ = s.sealJoinToken(info.JoinToken)
	}
	_ = s.store.upsertChannel(ctx, ChannelRow{
		ServerID:        opts.ServerID,
		ChannelID:       info.ChannelID,
		HostServer:      info.HostServer,
		Slug:            info.Slug,
		Kind:            info.Kind,
		Title:           info.Title,
		LeafPub:         opts.LeafPub,
		OwnerLeaf:       opts.LeafPub,
		JoinPolicy:      info.JoinPolicy,
		AllowSameRoot:   info.AllowSameRoot,
		HasJoinToken:    info.HasJoinToken,
		SealedJoinToken: sealedToken,
		LastSeq:         info.NextSeq,
	})
	return info, nil
}

func (s *Service) UpdateChannel(ctx context.Context, opts UpdateChannelOptions) (protocol.ChannelInfo, string, error) {
	conn, err := s.getConn(opts.ServerID)
	if err != nil {
		return protocol.ChannelInfo{}, "", err
	}
	params := protocol.ChannelUpdateParams{
		ChannelID:     opts.ChannelID,
		ActorLeaf:     opts.ActorLeaf,
		Title:         opts.Title,
		JoinPolicy:    opts.JoinPolicy,
		AllowSameRoot: opts.AllowSameRoot,
	}
	var newPlainToken string
	var sealedToken []byte
	updateSealed := false
	switchToInviteOnly := opts.JoinPolicy != nil && strings.TrimSpace(*opts.JoinPolicy) == protocol.JoinPolicyInviteOnly
	if switchToInviteOnly {
		params.SetTokenHash = true
		params.JoinTokenHash = nil
		updateSealed = true
	} else if opts.RotateToken || strings.TrimSpace(opts.JoinToken) != "" {
		newPlainToken = strings.TrimSpace(opts.JoinToken)
		if newPlainToken == "" {
			newPlainToken, err = generateLocalJoinToken()
			if err != nil {
				return protocol.ChannelInfo{}, "", err
			}
		}
		h := crypto.HashToken([]byte(newPlainToken))
		params.SetTokenHash = true
		params.JoinTokenHash = h[:]
		sealedToken, _ = s.sealJoinToken(newPlainToken)
		updateSealed = true
	}
	var info protocol.ChannelInfo
	if err := conn.Call(ctx, protocol.MethodChannelUpdate, params, &info); err != nil {
		return protocol.ChannelInfo{}, "", err
	}
	if err := s.store.updateChannelMeta(ctx, opts.ServerID, opts.ChannelID, info.Title, info.JoinPolicy, info.AllowSameRoot, info.HasJoinToken, updateSealed, sealedToken); err != nil {
		return protocol.ChannelInfo{}, "", err
	}
	return info, newPlainToken, nil
}

func (s *Service) InviteToChannel(ctx context.Context, serverID string, channelID [16]byte, actorLeaf, targetLeaf []byte) (protocol.ChannelInfo, error) {
	conn, err := s.getConn(serverID)
	if err != nil {
		return protocol.ChannelInfo{}, err
	}
	var res struct {
		JoinedSeq uint64               `cbor:"joined_seq"`
		Channel   protocol.ChannelInfo `cbor:"channel"`
	}
	if err := conn.Call(ctx, protocol.MethodChannelInvite, protocol.ChannelInviteParams{
		ChannelID:  channelID,
		ActorLeaf:  actorLeaf,
		TargetLeaf: targetLeaf,
	}, &res); err != nil {
		return protocol.ChannelInfo{}, err
	}
	_, _, _ = s.SyncChannel(ctx, serverID, channelID)
	return res.Channel, nil
}

func (s *Service) DeleteChannel(ctx context.Context, serverID string, channelID [16]byte, actorLeaf []byte) error {
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	if err := conn.Call(ctx, protocol.MethodChannelDelete, protocol.ChannelDeleteParams{
		ChannelID: channelID,
		ActorLeaf: actorLeaf,
	}, nil); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.members, memberCacheKey(serverID, channelID))
	s.mu.Unlock()
	return s.store.deleteChannel(ctx, serverID, channelID)
}

func (s *Service) ResolveChannel(ctx context.Context, serverID, address, token string) (protocol.ChannelInfo, error) {
	conn, err := s.getConn(serverID)
	if err != nil {
		return protocol.ChannelInfo{}, err
	}
	normalized := strings.TrimSpace(address)
	if normalized != "" && !strings.HasPrefix(normalized, protocol.PublicChannelPrefix) && !strings.Contains(normalized, "://") {
		normalized = protocol.PublicChannelPrefix + normalized
	}
	var info protocol.ChannelInfo
	err = conn.Call(ctx, protocol.MethodChannelResolve, protocol.ChannelResolveParams{
		Address: normalized,
		Token:   strings.TrimSpace(token),
	}, &info)
	return info, err
}

func (s *Service) JoinChannel(ctx context.Context, serverID string, leafPub []byte, info protocol.ChannelInfo, token string) (uint64, error) {
	conn, err := s.getConn(serverID)
	if err != nil {
		return 0, err
	}
	var res struct {
		JoinedSeq uint64 `cbor:"joined_seq"`
	}
	err = conn.Call(ctx, protocol.MethodChannelJoin, protocol.ChannelJoinParams{
		ChannelID: info.ChannelID,
		LeafPub:   leafPub,
		Token:     token,
	}, &res)
	if err != nil {
		return 0, err
	}
	boundLeaf := leafPub
	ownerLeaf := info.OwnerLeaf
	lastSeq := res.JoinedSeq
	if existing, getErr := s.store.getChannel(ctx, serverID, info.ChannelID); getErr == nil {
		if len(existing.LeafPub) > 0 {
			boundLeaf = existing.LeafPub
		}
		if len(existing.OwnerLeaf) > 0 {
			ownerLeaf = existing.OwnerLeaf
		}
	} else if info.Kind == protocol.ChannelKindPersonal {
		lastSeq = 0
	}
	var sealedToken []byte
	if info.Kind == protocol.ChannelKindPrivate && strings.TrimSpace(token) != "" {
		sealedToken, _ = s.sealJoinToken(strings.TrimSpace(token))
	}
	_ = s.store.upsertChannel(ctx, ChannelRow{
		ServerID:        serverID,
		ChannelID:       info.ChannelID,
		HostServer:      info.HostServer,
		Slug:            info.Slug,
		Kind:            info.Kind,
		Title:           info.Title,
		LeafPub:         boundLeaf,
		OwnerLeaf:       ownerLeaf,
		JoinPolicy:      info.JoinPolicy,
		AllowSameRoot:   info.AllowSameRoot,
		HasJoinToken:    info.HasJoinToken,
		SealedJoinToken: sealedToken,
		LastSeq:         lastSeq,
	})
	return res.JoinedSeq, nil
}

func (s *Service) LeaveChannel(ctx context.Context, serverID string, channelID [16]byte, leafPub []byte) error {
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	if err := conn.Call(ctx, protocol.MethodChannelLeave, protocol.ChannelLeaveParams{
		ChannelID: channelID,
		LeafPub:   leafPub,
	}, nil); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.members, memberCacheKey(serverID, channelID))
	s.mu.Unlock()
	return s.store.deleteChannel(ctx, serverID, channelID)
}

func (s *Service) SendMessage(ctx context.Context, serverID string, channelID [16]byte, senderLeaf, targetLeaf []byte, text string) (MessageView, error) {
	return s.SendMessageWithOptions(ctx, SendMessageOptions{
		ServerID:   serverID,
		ChannelID:  channelID,
		SenderLeaf: senderLeaf,
		TargetLeaf: targetLeaf,
		Text:       text,
	})
}

func (s *Service) SendMessageWithOptions(ctx context.Context, opts SendMessageOptions) (MessageView, error) {
	_, leafPriv, err := s.loadLeafPriv(ctx, opts.SenderLeaf)
	if err != nil {
		return MessageView{}, err
	}
	conn, err := s.getConn(opts.ServerID)
	if err != nil {
		return MessageView{}, err
	}
	msgUUID, err := uuid.NewV7()
	if err != nil {
		msgUUID = uuid.New()
	}
	msgID := [16]byte(msgUUID)
	nowMs := s.clock().UnixMilli()
	obj, err := protocol.SealSigned(protocol.SignKindChannelMessage, leafPriv, protocol.ChannelMessagePayload{
		MessageID:     msgID,
		ChannelID:     opts.ChannelID,
		Text:          opts.Text,
		ReplyTo:       opts.ReplyTo,
		Mentions:      opts.Mentions,
		AttachmentIDs: opts.AttachmentIDs,
		SentAtMs:      nowMs,
	})
	if err != nil {
		return MessageView{}, err
	}
	var res struct {
		ChannelSeq   uint64 `cbor:"channel_seq"`
		ServerTimeMs int64  `cbor:"server_time_ms"`
	}
	err = conn.Call(ctx, protocol.MethodMessageSend, protocol.MessageSendParams{
		ChannelID:  opts.ChannelID,
		TargetLeaf: opts.TargetLeaf,
		Object:     obj,
	}, &res)
	if err != nil {
		return MessageView{}, err
	}
	row, inserted, err := s.persistDelta(ctx, opts.ServerID, protocol.DeltaFrame{
		ChannelID:    opts.ChannelID,
		ChannelSeq:   res.ChannelSeq,
		ServerTimeMs: res.ServerTimeMs,
		TargetLeaf:   opts.TargetLeaf,
		Object:       obj,
	})
	if err != nil {
		return MessageView{}, err
	}
	view := toMessageView(row)
	if inserted {
		s.bus.Publish(Event{Type: EventDelta, TimeMs: s.clock().UnixMilli(), Data: view})
	}
	return view, nil
}

func (s *Service) SyncChannel(ctx context.Context, serverID string, channelID [16]byte) (int, uint64, error) {
	ch, err := s.store.getChannel(ctx, serverID, channelID)
	if err != nil {
		return 0, 0, err
	}
	conn, err := s.getConn(serverID)
	if err != nil {
		return 0, 0, err
	}
	since := ch.SyncedSeq
	insertedCount := 0
	var finalAtSeq uint64
	var lastMembers []protocol.MemberSummary
	for {
		var snap protocol.SyncSnapshotResult
		err = conn.Call(ctx, protocol.MethodChannelSync, struct {
			ChannelID [16]byte `cbor:"ch"`
			LeafPub   []byte   `cbor:"leaf"`
			SinceSeq  uint64   `cbor:"since"`
			Limit     int      `cbor:"limit,omitempty"`
		}{
			ChannelID: channelID,
			LeafPub:   ch.LeafPub,
			SinceSeq:  since,
			Limit:     200,
		}, &snap)
		if err != nil {
			return insertedCount, finalAtSeq, err
		}
		finalAtSeq = snap.AtSeq
		lastMembers = snap.Members
		var maxBatchSeq uint64
		for _, d := range snap.Deltas {
			if d.ChannelSeq > maxBatchSeq {
				maxBatchSeq = d.ChannelSeq
			}
			_, inserted, pErr := s.persistDelta(ctx, serverID, d)
			if pErr != nil {
				continue
			}
			if inserted {
				insertedCount++
			}
		}
		if !snap.HasMore || maxBatchSeq <= since {
			break
		}
		since = maxBatchSeq
		_ = s.store.updateChannelSeq(ctx, serverID, channelID, maxBatchSeq)
	}
	_ = s.store.updateChannelSeq(ctx, serverID, channelID, finalAtSeq)
	memViews := make([]MemberView, 0, len(lastMembers))
	var syncedOwner []byte
	for _, m := range lastMembers {
		if m.Role == protocol.MemberRoleOwner && len(syncedOwner) == 0 {
			syncedOwner = m.LeafPub
		}
		if m.Identity != nil && m.Identity.Inner != nil {
			var idPayload protocol.LeafIdentityPayload
			if protocol.UnmarshalCBOR(m.Identity.Inner.Payload, &idPayload) == nil {
				s.cachePeerAgreePub(m.LeafPub, idPayload.AgreementPub)
			}
		}
		name := verifySignedProfileName(m.LeafPub, m.Profile)
		if name != "" {
			s.cachePeerName(m.LeafPub, name)
		}
		memViews = append(memViews, MemberView{
			LeafPub:     hex.EncodeToString(m.LeafPub),
			Role:        m.Role,
			DisplayName: name,
		})
	}
	if len(syncedOwner) > 0 && len(ch.OwnerLeaf) == 0 {
		ch.OwnerLeaf = syncedOwner
		_ = s.store.upsertChannel(ctx, ch)
	}
	s.mu.Lock()
	s.members[memberCacheKey(serverID, channelID)] = memViews
	s.mu.Unlock()
	s.bus.Publish(Event{
		Type:   EventSynced,
		TimeMs: s.clock().UnixMilli(),
		Data: map[string]any{
			"serverId":  serverID,
			"channelId": hex.EncodeToString(channelID[:]),
			"atSeq":     finalAtSeq,
			"inserted":  insertedCount,
		},
	})
	return insertedCount, finalAtSeq, nil
}

func memberCacheKey(serverID string, channelID [16]byte) string {
	return serverID + ":" + hex.EncodeToString(channelID[:])
}

func (s *Service) ListChannelMembers(serverID string, channelID [16]byte) []MemberView {
	s.mu.RLock()
	cached := s.members[memberCacheKey(serverID, channelID)]
	out := make([]MemberView, len(cached))
	copy(out, cached)
	s.mu.RUnlock()
	return out
}

func (s *Service) ListServers(ctx context.Context) ([]ServerView, error) {
	rows, err := s.store.listServers(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ServerView, 0, len(rows))
	for _, r := range rows {
		conn := s.conns[r.ServerID]
		connected := conn != nil && conn.IsConnected()
		var polPtr *protocol.ServerPolicyPayload
		if conn != nil {
			if pol, ok := conn.Policy(); ok {
				polCopy := pol
				polPtr = &polCopy
			}
		}
		out = append(out, ServerView{
			ServerID:   r.ServerID,
			ServerPub:  hex.EncodeToString(r.ServerPub),
			HostServer: r.HostServer,
			WSURL:      r.WSURL,
			RootPub:    hex.EncodeToString(r.RootPub),
			Connected:  connected,
			Policy:     polPtr,
		})
	}
	return out, nil
}

func (s *Service) ListChannels(ctx context.Context, serverID string) ([]ChannelView, error) {
	rows, err := s.store.listChannels(ctx, serverID)
	if err != nil {
		return nil, err
	}
	out := make([]ChannelView, 0, len(rows))
	s.mu.RLock()
	for _, ch := range rows {
		ownerHex := hex.EncodeToString(ch.OwnerLeaf)
		if ownerHex == "" {
			for _, m := range s.members[memberCacheKey(ch.ServerID, ch.ChannelID)] {
				if m.Role == protocol.MemberRoleOwner {
					ownerHex = m.LeafPub
					break
				}
			}
		}
		out = append(out, ChannelView{
			ServerID:       ch.ServerID,
			ChannelID:      hex.EncodeToString(ch.ChannelID[:]),
			HostServer:     ch.HostServer,
			Slug:           ch.Slug,
			Kind:           ch.Kind,
			Title:          ch.Title,
			LeafPub:        hex.EncodeToString(ch.LeafPub),
			OwnerLeaf:      ownerHex,
			JoinPolicy:     ch.JoinPolicy,
			AllowSameRoot:  ch.AllowSameRoot,
			HasJoinToken:   ch.HasJoinToken,
			SavedJoinToken: s.openJoinToken(ch.SealedJoinToken),
			LastSeq:        ch.LastSeq,
		})
	}
	s.mu.RUnlock()
	return out, nil
}

func (s *Service) ListMessages(ctx context.Context, serverID string, channelID [16]byte) ([]MessageView, error) {
	rows, err := s.store.listMessages(ctx, serverID, channelID)
	if err != nil {
		return nil, err
	}
	mutedList, _ := s.store.listLeafMutes(ctx)
	muted := make(map[string]bool, len(mutedList))
	for _, pub := range mutedList {
		muted[hex.EncodeToString(pub)] = true
	}
	out := make([]MessageView, 0, len(rows))
	for _, r := range rows {
		if r.Kind == protocol.SignKindRetractNotice {
			continue
		}
		if muted[hex.EncodeToString(r.SenderLeaf)] {
			continue
		}
		out = append(out, s.toMessageViewEnriched(ctx, r))
	}
	return out, nil
}

func (s *Service) toMessageViewEnriched(ctx context.Context, r MessageRow) MessageView {
	view := toMessageView(r)
	if r.Retracted || r.Kind != protocol.SignKindEncryptedDM || len(r.RawSigned) == 0 {
		return view
	}
	dmRow, err := s.store.getDMKey(ctx, r.ServerID, r.ChannelID)
	if err != nil || len(dmRow.SealedKey) == 0 {
		return view
	}
	var obj protocol.SignedObject
	if protocol.UnmarshalCBOR(r.RawSigned, &obj) != nil {
		return view
	}
	var payload protocol.EncryptedDMPayload
	if protocol.UnmarshalCBOR(obj.Payload, &payload) != nil {
		return view
	}
	symKey, err := s.vault.Open(dmRow.SealedKey, []byte(VaultDMKeyAAD))
	if err != nil {
		return view
	}
	defer crypto.Zeroize(symKey)
	plain, err := crypto.OpenXChaCha(symKey, payload.Ciphertext, r.ChannelID[:])
	if err != nil {
		return view
	}
	text, replyTo, atts := decodeDMPlaintext(plain)
	view.Text = text
	if len(replyTo) > 0 {
		view.ReplyTo = hex.EncodeToString(replyTo)
	}
	if len(atts) > 0 {
		ids := make([]string, 0, len(atts))
		for _, a := range atts {
			ids = append(ids, hex.EncodeToString(a.ObjectID[:]))
		}
		view.AttachmentIDs = ids
	}
	return view
}

func normalizeJSONValue(v any) any {
	switch val := v.(type) {
	case map[any]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[toStringKey(k)] = normalizeJSONValue(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = normalizeJSONValue(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = normalizeJSONValue(item)
		}
		return out
	case []byte:
		return hex.EncodeToString(val)
	default:
		return v
	}
}

func toStringKey(k any) string {
	switch kv := k.(type) {
	case string:
		return kv
	case []byte:
		return hex.EncodeToString(kv)
	default:
		return ""
	}
}

func toMessageView(r MessageRow) MessageView {
	var target string
	if len(r.TargetLeaf) > 0 {
		target = hex.EncodeToString(r.TargetLeaf)
	}
	view := MessageView{
		ServerID:     r.ServerID,
		ChannelID:    hex.EncodeToString(r.ChannelID[:]),
		MessageID:    hex.EncodeToString(r.MessageID[:]),
		ChannelSeq:   r.ChannelSeq,
		ServerTimeMs: r.ServerTimeMs,
		SenderLeaf:   hex.EncodeToString(r.SenderLeaf),
		TargetLeaf:   target,
		Kind:         r.Kind,
		Text:         r.Text,
		Retracted:    r.Retracted,
	}
	if r.Retracted || len(r.RawSigned) == 0 {
		return view
	}
	var obj protocol.SignedObject
	if err := protocol.UnmarshalCBOR(r.RawSigned, &obj); err != nil {
		return view
	}
	switch obj.Kind {
	case protocol.SignKindChannelMessage:
		var payload protocol.ChannelMessagePayload
		if err := protocol.UnmarshalCBOR(obj.Payload, &payload); err == nil {
			if len(payload.ReplyTo) > 0 {
				view.ReplyTo = hex.EncodeToString(payload.ReplyTo)
			}
			for _, m := range payload.Mentions {
				view.Mentions = append(view.Mentions, hex.EncodeToString(m))
			}
			for _, att := range payload.AttachmentIDs {
				view.AttachmentIDs = append(view.AttachmentIDs, hex.EncodeToString(att[:]))
			}
			if payload.Sticker != nil && len(payload.Sticker.SHA256) == 32 {
				var oidHex string
				if payload.Sticker.ObjectID != ([16]byte{}) {
					oidHex = hex.EncodeToString(payload.Sticker.ObjectID[:])
				}
				view.Sticker = &StickerView{
					SHA256:      hex.EncodeToString(payload.Sticker.SHA256),
					ObjectID:    oidHex,
					ContentType: payload.Sticker.ContentType,
					Width:       payload.Sticker.Width,
					Height:      payload.Sticker.Height,
					Alt:         payload.Sticker.Alt,
				}
			}
		}
	case protocol.SignKindCardMessage:
		var payload protocol.CardMessagePayload
		if err := protocol.UnmarshalCBOR(obj.Payload, &payload); err == nil {
			var norm map[string]any
			if payload.Data != nil {
				if m, ok := normalizeJSONValue(payload.Data).(map[string]any); ok {
					norm = m
				}
			}
			view.Card = &CardView{
				CardType:     payload.CardType,
				Version:      payload.Version,
				Data:         norm,
				FallbackText: payload.FallbackText,
			}
		}
	case protocol.SignKindEncryptedDM:
		view.Encrypted = true
	}
	return view
}

func hexEqual(a, b []byte) bool {
	return hex.EncodeToString(a) == hex.EncodeToString(b)
}
