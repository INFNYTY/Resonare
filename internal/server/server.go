package server

import (
	"bytes"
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
	chRate   *channelRateLimiter
	admRate  *adminRateLimiter
	sweeper  *Sweeper
	mu       sync.RWMutex
	runCtx   context.Context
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
		chRate:   newChannelRateLimiter(),
		admRate:  newAdminRateLimiter(),
		sweeper:  NewSweeper(cfg.Store, cfg.MediaStore, hub, bridge, cfg.Clock, cfg.SweepInterval),
		mux:      http.NewServeMux(),
	}
	s.sweeper.chRate = s.chRate
	s.mux.HandleFunc("GET "+PathHealthz, s.handleHealthz)
	s.mux.HandleFunc("GET "+PathWS, s.handleWS)
	s.mux.HandleFunc("PUT "+PathMediaBlob, s.handleMediaBlobPut)
	s.mux.HandleFunc("GET "+PathMediaBlob, s.handleMediaBlobGet)
	s.registerAdminRoutes()
	return s, nil
}

func (s *Server) Start(ctx context.Context) error {
	if existing, err := s.cfg.Store.GetPolicy(ctx); errors.Is(err, store.ErrNotFound) {
		defaultPol := protocol.ServerPolicyPayload{
			Version:                 1,
			AllowDME2EE:             true,
			RequireBotDeclaration:   false,
			AllowPublicCreate:       DefaultAllowPublicCreate,
			AllowPrivateCreate:      DefaultAllowPrivateCreate,
			BufferRetentionSec:      int64(s.cfg.BufferRetention.Seconds()),
			MediaRetentionSec:       int64(s.cfg.MediaRetention.Seconds()),
			MaxLeavesPerRoot:        DefaultMaxLeavesPerRoot,
			MaxChannelsPerRoot:      DefaultMaxChannelsPerRoot,
			MaxPersonalPerLeaf:      DefaultMaxPersonalPerLeaf,
			MaxMediaBytes:           DefaultMaxMediaBytes,
			MaxChannelCreatePerHour: DefaultMaxChannelCreatePerHour,
			UpdatedAtMs:             s.cfg.Clock().UnixMilli(),
		}
		if s.cfg.InitialPolicy != nil {
			ip := *s.cfg.InitialPolicy
			ip.Version = 1
			ip.UpdatedAtMs = s.cfg.Clock().UnixMilli()
			if ip.BufferRetentionSec <= 0 {
				ip.BufferRetentionSec = int64(s.cfg.BufferRetention.Seconds())
			}
			if ip.MediaRetentionSec <= 0 {
				ip.MediaRetentionSec = int64(s.cfg.MediaRetention.Seconds())
			}
			if ip.MaxMediaBytes <= 0 {
				ip.MaxMediaBytes = DefaultMaxMediaBytes
			}
			if ip.MaxMediaBytes > mediaMaxBytesCeiling() {
				ip.MaxMediaBytes = mediaMaxBytesCeiling()
			}
			defaultPol = ip
		}
		if err := s.UpdatePolicy(ctx, defaultPol); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		var obj protocol.SignedObject
		needsResign := protocol.UnmarshalCBOR(existing.SignedPolicyBytes, &obj) != nil ||
			!bytes.Equal(obj.Signer, s.pub)
		if !needsResign {
			if _, decErr := protocol.DecodeSigned[protocol.ServerPolicyPayload](&obj, protocol.SignKindServerPolicy); decErr != nil {
				needsResign = true
			}
		}
		if needsResign {
			pol := protocol.ServerPolicyPayload{
				Version:                 existing.Version,
				AllowDME2EE:             existing.AllowDME2EE,
				RequireBotDeclaration:   existing.RequireBotDeclaration,
				AllowPublicCreate:       existing.AllowPublicCreate,
				AllowPrivateCreate:      existing.AllowPrivateCreate,
				BufferRetentionSec:      existing.BufferRetentionSec,
				MediaRetentionSec:       existing.MediaRetentionSec,
				MaxLeavesPerRoot:        existing.MaxLeavesPerRoot,
				MaxChannelsPerRoot:      existing.MaxChannelsPerRoot,
				MaxPersonalPerLeaf:      existing.MaxPersonalPerLeaf,
				MaxMediaBytes:           existing.MaxMediaBytes,
				MaxChannelCreatePerHour: existing.MaxChannelCreatePerHour,
				UpdatedAtMs:             s.cfg.Clock().UnixMilli(),
			}
			if err := s.UpdatePolicy(ctx, pol); err != nil {
				return err
			}
		}
	}

	runCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.runCtx = runCtx
	s.cancel = cancel
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.sweeper.Run(runCtx)
	}()
	return nil
}

func (s *Server) baseContext() context.Context {
	s.mu.RLock()
	ctx := s.runCtx
	s.mu.RUnlock()
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

func (s *Server) Close() {
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.hub.CloseAll()
	s.wg.Wait()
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
		Version:                 pol.Version,
		AllowDME2EE:             pol.AllowDME2EE,
		RequireBotDeclaration:   pol.RequireBotDeclaration,
		AllowPublicCreate:       pol.AllowPublicCreate,
		AllowPrivateCreate:      pol.AllowPrivateCreate,
		BufferRetentionSec:      pol.BufferRetentionSec,
		MediaRetentionSec:       pol.MediaRetentionSec,
		MaxLeavesPerRoot:        pol.MaxLeavesPerRoot,
		MaxChannelsPerRoot:      pol.MaxChannelsPerRoot,
		MaxPersonalPerLeaf:      pol.MaxPersonalPerLeaf,
		MaxMediaBytes:           pol.MaxMediaBytes,
		MaxChannelCreatePerHour: pol.MaxChannelCreatePerHour,
		SignedPolicyBytes:       raw,
		UpdatedAtMs:             pol.UpdatedAtMs,
	})
}

func (s *Server) allowChannelCreate(rootPub []byte, maxPerHour int64, nowMs int64) bool {
	return s.chRate.Allow(rootPub, maxPerHour, nowMs)
}

func (s *Server) effectiveBufferRetention(pol store.PolicyRecord) time.Duration {
	if pol.BufferRetentionSec > 0 {
		return time.Duration(pol.BufferRetentionSec) * time.Second
	}
	return s.cfg.BufferRetention
}

func (s *Server) effectiveMediaRetention(pol store.PolicyRecord) time.Duration {
	if pol.MediaRetentionSec > 0 {
		return time.Duration(pol.MediaRetentionSec) * time.Second
	}
	return s.cfg.MediaRetention
}

func (s *Server) effectiveMaxMediaBytes(pol store.PolicyRecord) int64 {
	if pol.MaxMediaBytes > 0 {
		if pol.MaxMediaBytes > mediaMaxBytesCeiling() {
			return mediaMaxBytesCeiling()
		}
		return pol.MaxMediaBytes
	}
	return DefaultMaxMediaBytes
}

func mediaMaxBytesCeiling() int64 {
	return 50 * 1024 * 1024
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
