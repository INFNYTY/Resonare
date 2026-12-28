package server

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/google/uuid"
)

type Server struct {
	cfg      Config
	pub      ed25519.PublicKey
	hub      *Hub
	presence *PresenceHub
	bridge   *SyncBridgeHub
	sweeper  *Sweeper
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	mux      *http.ServeMux
}

func New(cfg Config) (*Server, error) {
	if err := cfg.ValidateAndNormalize(); err != nil {
		return nil, err
	}
	pub := cfg.ServerPrivKey.Public().(ed25519.PublicKey)
	hub := NewHub()
	presence := NewPresenceHub()
	bridge := NewSyncBridgeHub()
	s := &Server{
		cfg:      cfg,
		pub:      pub,
		hub:      hub,
		presence: presence,
		bridge:   bridge,
		sweeper:  NewSweeper(cfg.Store, cfg.MediaStore, hub, bridge, cfg.Clock, cfg.SweepInterval),
		mux:      http.NewServeMux(),
	}
	s.mux.HandleFunc("GET "+PathHealthz, s.handleHealthz)
	s.mux.HandleFunc("GET "+PathWS, s.handleWS)
	s.registerAdminRoutes()
	return s, nil
}

func (s *Server) Start(ctx context.Context) error {
	if _, err := s.cfg.Store.GetPolicy(ctx); errors.Is(err, store.ErrNotFound) {
		defaultPol := protocol.ServerPolicyPayload{
			Version:               1,
			AllowDME2EE:           true,
			RequireBotDeclaration: false,
			AllowPublicCreate:     true,
			BufferRetentionSec:    int64(s.cfg.BufferRetention.Seconds()),
			UpdatedAtMs:           s.cfg.Clock().UnixMilli(),
		}
		if err := s.UpdatePolicy(ctx, defaultPol); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	runCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.sweeper.Run(runCtx)
	}()
	return nil
}

func (s *Server) Close() {
	if s.cancel != nil {
		s.cancel()
		s.wg.Wait()
	}
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) ServerPub() ed25519.PublicKey {
	return append(ed25519.PublicKey(nil), s.pub...)
}

func (s *Server) SweepOnce(ctx context.Context) (int64, int64, error) {
	return s.sweeper.SweepOnce(ctx)
}

func (s *Server) RevokeRoot(ctx context.Context, rootPub []byte) error {
	if err := s.cfg.Store.RevokeRoot(ctx, rootPub); err != nil {
		return err
	}
	s.hub.DisconnectRoot(rootPub)
	return nil
}

func (s *Server) RevokeInvite(ctx context.Context, inviteID [16]byte) error {
	return s.cfg.Store.RevokeInvite(ctx, inviteID)
}

func (s *Server) UpdatePolicy(ctx context.Context, pol protocol.ServerPolicyPayload) error {
	if pol.Version == 0 {
		pol.Version = 1
	}
	if pol.UpdatedAtMs == 0 {
		pol.UpdatedAtMs = s.cfg.Clock().UnixMilli()
	}
	signed, err := protocol.SealSigned(protocol.SignKindServerPolicy, s.cfg.ServerPrivKey, pol)
	if err != nil {
		return err
	}
	raw, err := protocol.MarshalCBOR(signed)
	if err != nil {
		return err
	}
	return s.cfg.Store.PutPolicy(ctx, store.PolicyRecord{
		Version:               pol.Version,
		AllowDME2EE:           pol.AllowDME2EE,
		RequireBotDeclaration: pol.RequireBotDeclaration,
		AllowPublicCreate:     pol.AllowPublicCreate,
		BufferRetentionSec:    pol.BufferRetentionSec,
		SignedPolicyBytes:     raw,
		UpdatedAtMs:           pol.UpdatedAtMs,
	})
}

func (s *Server) SignedPolicy(ctx context.Context) (*protocol.SignedObject, error) {
	rec, err := s.cfg.Store.GetPolicy(ctx)
	if err != nil {
		return nil, err
	}
	var obj protocol.SignedObject
	if err := protocol.UnmarshalCBOR(rec.SignedPolicyBytes, &obj); err != nil {
		return nil, err
	}
	return &obj, nil
}

func newUUIDv7() [16]byte {
	id, err := uuid.NewV7()
	if err != nil {
		return [16]byte(uuid.New())
	}
	return [16]byte(id)
}

func (s *Server) CreateInvite(ctx context.Context, maxUses int64, ttl time.Duration, addrHint string) (string, store.InviteRecord, error) {
	if maxUses <= 0 {
		maxUses = 1
	}
	if ttl <= 0 {
		ttl = DefaultInviteTTL
	}
	token, err := crypto.RandomBytes(protocol.InviteTokenLength)
	if err != nil {
		return "", store.InviteRecord{}, err
	}
	nowMs := s.cfg.Clock().UnixMilli()
	expiresAtMs := nowMs + ttl.Milliseconds()
	rec := store.InviteRecord{
		InviteID:    newUUIDv7(),
		TokenHash:   crypto.HashToken(token),
		MaxUses:     maxUses,
		UsedCount:   0,
		ExpiresAtMs: expiresAtMs,
		CreatedAtMs: nowMs,
	}
	if err := s.cfg.Store.CreateInvite(ctx, rec); err != nil {
		return "", store.InviteRecord{}, err
	}
	code, err := protocol.EncodeInviteCode(s.cfg.ServerPrivKey, protocol.InvitePayload{
		FormatVersion: protocol.ProtocolVersion,
		ServerPub:     s.pub,
		AddressHint:   addrHint,
		Token:         token,
		ExpiresAtMs:   expiresAtMs,
	})
	if err != nil {
		return "", store.InviteRecord{}, err
	}
	return code, rec, nil
}

func (s *Server) sealDelta(channelID [16]byte, seq uint64, obj *protocol.SignedObject) ([]byte, error) {
	raw, err := protocol.MarshalCBOR(obj)
	if err != nil {
		return nil, err
	}
	if s.cfg.DisableAtRestEncryption {
		return raw, nil
	}
	return crypto.SealAESGCM(s.cfg.MasterKey, raw, crypto.ChannelSeqAAD(channelID, seq))
}

func (s *Server) openDelta(channelID [16]byte, seq uint64, sealed []byte) (*protocol.SignedObject, error) {
	raw := sealed
	if !s.cfg.DisableAtRestEncryption {
		var err error
		raw, err = crypto.OpenAESGCM(s.cfg.MasterKey, sealed, crypto.ChannelSeqAAD(channelID, seq))
		if err != nil {
			return nil, err
		}
	}
	var obj protocol.SignedObject
	if err := protocol.UnmarshalCBOR(raw, &obj); err != nil {
		return nil, err
	}
	return &obj, nil
}

func (s *Server) currentPolicy(ctx context.Context) (store.PolicyRecord, error) {
	return s.cfg.Store.GetPolicy(ctx)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":   true,
		"host": s.cfg.HostServer,
	})
}
