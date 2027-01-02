package leaf

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/google/uuid"
)

type LANBeacon struct {
	Magic      string   `cbor:"m" json:"magic"`
	Version    uint16   `cbor:"v" json:"version"`
	InstanceID [16]byte `cbor:"id" json:"instanceId"`
	APIPort    uint16   `cbor:"port" json:"apiPort"`
	SentAtMs   int64    `cbor:"ts" json:"sentAtMs"`
}

type DiscoveredLANPeer struct {
	InstanceID string `json:"instanceId"`
	Addr       string `json:"addr"`
	APIPort    uint16 `json:"apiPort"`
	LastSeenMs int64  `json:"lastSeenMs"`
}

type PairedPeerView struct {
	PeerID     string `json:"peerId"`
	PeerPub    string `json:"peerPub"`
	Addr       string `json:"addr"`
	Label      string `json:"label"`
	AutoSync   bool   `json:"autoSync"`
	LastSyncMs int64  `json:"lastSyncMs"`
	CreatedMs  int64  `json:"createdMs"`
}

type LANPairingSession struct {
	Code        string `json:"code"`
	InstanceID  string `json:"instanceId"`
	Nonce       string `json:"nonce"`
	ExpiresAtMs int64  `json:"expiresAtMs"`
}

type lanPairRequest struct {
	InitiatorID   string `json:"initiatorId"`
	InitiatorPub  string `json:"initiatorPub"`
	InitiatorAddr string `json:"initiatorAddr"`
	Label         string `json:"label"`
	Nonce         string `json:"nonce"`
	MAC           string `json:"mac"`
}

type lanPairResponse struct {
	ResponderID  string `json:"responderId"`
	ResponderPub string `json:"responderPub"`
	Label        string `json:"label"`
	ResponderMAC string `json:"responderMac"`
}

type lanSyncRequest struct {
	PeerID          string   `json:"peerId"`
	EphPub          string   `json:"ephPub"`
	TimestampMs     int64    `json:"timestampMs"`
	Signature       string   `json:"signature"`
	RootCommitments []string `json:"rootCommitments"`
}

type lanSyncResponse struct {
	ResponderID     string `json:"responderId"`
	ResponderEphPub string `json:"responderEphPub"`
	CiphertextHex   string `json:"ciphertextHex"`
	Signature       string `json:"signature"`
}

type lanSyncBundle struct {
	Leaves     []BackupLeafItem      `cbor:"leaves"`
	Servers    []BackupServerItem    `cbor:"servers"`
	Channels   []BackupChannelItem   `cbor:"channels"`
	Messages   []BackupMessageItem   `cbor:"messages"`
	Contacts   []BackupContactItem   `cbor:"contacts"`
	StylePacks []BackupStylePackItem `cbor:"packs"`
}

type LANSyncResult struct {
	MatchedRoots int `json:"matchedRoots"`
	Messages     int `json:"messages"`
	Channels     int `json:"channels"`
	Leaves       int `json:"leaves"`
}

type lanManager struct {
	mu           sync.Mutex
	pairing      *LANPairingSession
	pairFailures int
	discovered   map[string]DiscoveredLANPeer
	httpClient   *http.Client
}

func newLANManager() *lanManager {
	return &lanManager{
		discovered: make(map[string]DiscoveredLANPeer),
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (s *Service) ensureLANInstance(ctx context.Context) ([16]byte, ed25519.PublicKey, ed25519.PrivateKey, error) {
	row, err := s.store.getLANInstance(ctx)
	if err == nil {
		privBytes, err := s.vault.Open(row.SealedPriv, []byte(VaultLANKeyAAD))
		if err != nil {
			return [16]byte{}, nil, nil, err
		}
		return row.InstanceID, ed25519.PublicKey(row.PubKey), ed25519.PrivateKey(privBytes), nil
	}
	pub, priv, err := crypto.GenerateSigningKeypair()
	if err != nil {
		return [16]byte{}, nil, nil, err
	}
	sealed, err := s.vault.Seal(priv, []byte(VaultLANKeyAAD))
	if err != nil {
		return [16]byte{}, nil, nil, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	inst := LANInstanceRow{
		InstanceID: [16]byte(id),
		PubKey:     pub,
		SealedPriv: sealed,
	}
	if err := s.store.putLANInstance(ctx, inst); err != nil {
		return [16]byte{}, nil, nil, err
	}
	return inst.InstanceID, pub, priv, nil
}

func EncodeLANBeacon(instanceID [16]byte, apiPort uint16, sentAtMs int64) ([]byte, error) {
	return protocol.MarshalCBOR(LANBeacon{
		Magic:      LANBeaconMagic,
		Version:    LANBeaconVersion,
		InstanceID: instanceID,
		APIPort:    apiPort,
		SentAtMs:   sentAtMs,
	})
}

func DecodeLANBeacon(raw []byte) (LANBeacon, error) {
	var b LANBeacon
	if err := protocol.UnmarshalCBOR(raw, &b); err != nil {
		return b, err
	}
	if b.Magic != LANBeaconMagic || b.Version != LANBeaconVersion || b.APIPort == 0 {
		return b, ErrInvalidConfig
	}
	return b, nil
}

func isLoopbackOrZeroIP(ip net.IP) bool {
	return ip == nil || ip.IsLoopback() || ip.IsUnspecified()
}

func ipv4SubnetBroadcasts() []*net.UDPAddr {
	var out []*net.UDPAddr
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagBroadcast == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || len(ipNet.Mask) != net.IPv4len {
				continue
			}
			bcast := make(net.IP, net.IPv4len)
			for i := 0; i < net.IPv4len; i++ {
				bcast[i] = ip4[i] | ^ipNet.Mask[i]
			}
			out = append(out, &net.UDPAddr{IP: bcast})
		}
	}
	return out
}

func (s *Service) StartLANDiscovery(ctx context.Context, port int, apiPort uint16) error {
	if port <= 0 {
		port = DefaultLANBroadcastPort
	}
	runCtx, cancel := context.WithCancel(s.ctx)
	go func() {
		select {
		case <-ctx.Done():
			cancel()
		case <-runCtx.Done():
		}
	}()
	instID, _, _, err := s.ensureLANInstance(runCtx)
	if err != nil {
		cancel()
		return err
	}
	listenAddr := &net.UDPAddr{IP: net.IPv4zero, Port: port}
	conn, err := net.ListenUDP("udp4", listenAddr)
	if err != nil {
		cancel()
		return err
	}
	s.mu.Lock()
	s.lanActive = true
	s.mu.Unlock()
	bcastAddr := &net.UDPAddr{IP: net.IPv4bcast, Port: port}
	selfIDHex := hex.EncodeToString(instID[:])

	go func() {
		defer func() {
			s.mu.Lock()
			s.lanActive = false
			s.mu.Unlock()
			_ = conn.Close()
		}()
		buf := make([]byte, 512)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(time.Second))
			n, src, err := conn.ReadFromUDP(buf)
			if err != nil {
				if runCtx.Err() != nil {
					return
				}
				continue
			}
			beacon, err := DecodeLANBeacon(buf[:n])
			if err != nil {
				continue
			}
			idHex := hex.EncodeToString(beacon.InstanceID[:])
			if idHex == selfIDHex {
				continue
			}
			nowMs := s.clock().UnixMilli()
			s.lan.mu.Lock()
			s.lan.discovered[idHex] = DiscoveredLANPeer{
				InstanceID: idHex,
				Addr:       fmt.Sprintf("http://%s:%d", src.IP.String(), beacon.APIPort),
				APIPort:    beacon.APIPort,
				LastSeenMs: nowMs,
			}
			s.lan.mu.Unlock()
		}
	}()

	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		send := func() {
			raw, err := EncodeLANBeacon(instID, apiPort, s.clock().UnixMilli())
			if err != nil {
				return
			}
			_, _ = conn.WriteToUDP(raw, bcastAddr)
			for _, sub := range ipv4SubnetBroadcasts() {
				_, _ = conn.WriteToUDP(raw, &net.UDPAddr{IP: sub.IP, Port: port})
			}
		}
		send()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				send()
			}
		}
	}()

	return nil
}

func (s *Service) ListDiscoveredLANPeers() []DiscoveredLANPeer {
	cutoff := s.clock().UnixMilli() - DefaultLANDiscoverTTL.Milliseconds()
	s.lan.mu.Lock()
	defer s.lan.mu.Unlock()
	out := make([]DiscoveredLANPeer, 0, len(s.lan.discovered))
	for id, p := range s.lan.discovered {
		if p.LastSeenMs < cutoff {
			delete(s.lan.discovered, id)
			continue
		}
		out = append(out, p)
	}
	return out
}

func randomPairingCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf), nil
}

func pairingMAC(code string, initiatorPub []byte, responderID [16]byte, nonce []byte) []byte {
	mac := hmac.New(sha256.New, []byte(strings.ToUpper(strings.TrimSpace(code))))
	mac.Write([]byte(LANPairHMACContext))
	mac.Write(initiatorPub)
	mac.Write(responderID[:])
	mac.Write(nonce)
	return mac.Sum(nil)
}

func (s *Service) StartLANPairing(ctx context.Context) (LANPairingSession, error) {
	instID, _, _, err := s.ensureLANInstance(ctx)
	if err != nil {
		return LANPairingSession{}, err
	}
	code, err := randomPairingCode()
	if err != nil {
		return LANPairingSession{}, err
	}
	nonce, err := crypto.RandomBytes(16)
	if err != nil {
		return LANPairingSession{}, err
	}
	sess := LANPairingSession{
		Code:        code,
		InstanceID:  hex.EncodeToString(instID[:]),
		Nonce:       hex.EncodeToString(nonce),
		ExpiresAtMs: s.clock().UnixMilli() + DefaultLANPairingTTL.Milliseconds(),
	}
	s.lan.mu.Lock()
	s.lan.pairing = &sess
	s.lan.pairFailures = 0
	s.lan.mu.Unlock()
	return sess, nil
}

func pairingRespMAC(code string, respPub []byte, initID [16]byte, nonce []byte) []byte {
	mac := hmac.New(sha256.New, []byte(strings.ToUpper(strings.TrimSpace(code))))
	mac.Write([]byte(LANPairRespHMACContext))
	mac.Write(respPub)
	mac.Write(initID[:])
	mac.Write(nonce)
	return mac.Sum(nil)
}

func (s *Service) recordLANPairFailure() {
	s.lan.mu.Lock()
	s.lan.pairFailures++
	if s.lan.pairFailures >= MaxLANPairingFailures {
		s.lan.pairing = nil
		s.lan.pairFailures = 0
	}
	s.lan.mu.Unlock()
}

func resolvePeerInitiatorAddr(rawAddr, remoteAddr string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(rawAddr), "/")
	remoteHost, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		remoteHost = strings.TrimSpace(remoteAddr)
	}
	remoteIP := net.ParseIP(remoteHost)
	if trimmed == "" {
		return ""
	}
	u, uErr := url.Parse(trimmed)
	if uErr != nil || u.Hostname() == "" {
		return trimmed
	}
	initHost := strings.ToLower(u.Hostname())
	initIP := net.ParseIP(initHost)
	if (initHost == "localhost" || isLoopbackOrZeroIP(initIP)) && remoteIP != nil && !isLoopbackOrZeroIP(remoteIP) {
		port := u.Port()
		if port != "" {
			u.Host = net.JoinHostPort(remoteIP.String(), port)
		} else {
			u.Host = remoteIP.String()
		}
		return strings.TrimRight(u.String(), "/")
	}
	return trimmed
}

func (s *Service) handleLANP2PPair(ctx context.Context, req lanPairRequest, remoteAddr ...string) (lanPairResponse, error) {
	s.lan.mu.Lock()
	sess := s.lan.pairing
	s.lan.mu.Unlock()
	if sess == nil || s.clock().UnixMilli() >= sess.ExpiresAtMs {
		return lanPairResponse{}, ErrInvalidPairingCode
	}
	instID, pub, _, err := s.ensureLANInstance(ctx)
	if err != nil {
		return lanPairResponse{}, err
	}
	initPub, err := hex.DecodeString(req.InitiatorPub)
	if err != nil || len(initPub) != ed25519.PublicKeySize {
		s.recordLANPairFailure()
		return lanPairResponse{}, ErrInvalidPairingCode
	}
	initIDBytes, err := hex.DecodeString(req.InitiatorID)
	if err != nil || len(initIDBytes) != 16 {
		s.recordLANPairFailure()
		return lanPairResponse{}, ErrInvalidPairingCode
	}
	var initID [16]byte
	copy(initID[:], initIDBytes)
	nonce, err := hex.DecodeString(req.Nonce)
	if err != nil || hex.EncodeToString(nonce) != sess.Nonce {
		s.recordLANPairFailure()
		return lanPairResponse{}, ErrInvalidPairingCode
	}
	gotMAC, err := hex.DecodeString(req.MAC)
	if err != nil {
		s.recordLANPairFailure()
		return lanPairResponse{}, ErrInvalidPairingCode
	}
	expectedMAC := pairingMAC(sess.Code, initPub, instID, nonce)
	if subtle.ConstantTimeCompare(gotMAC, expectedMAC) != 1 {
		s.recordLANPairFailure()
		return lanPairResponse{}, ErrInvalidPairingCode
	}
	s.lan.mu.Lock()
	code := sess.Code
	s.lan.pairing = nil
	s.lan.pairFailures = 0
	s.lan.mu.Unlock()

	label := req.Label
	if label == "" {
		label = req.InitiatorID
	}
	peerAddr := strings.TrimRight(req.InitiatorAddr, "/")
	if len(remoteAddr) > 0 && remoteAddr[0] != "" {
		peerAddr = resolvePeerInitiatorAddr(req.InitiatorAddr, remoteAddr[0])
	}
	if err := s.store.upsertPairedPeer(ctx, PairedPeerRow{
		PeerID:    req.InitiatorID,
		PeerPub:   initPub,
		Addr:      peerAddr,
		Label:     label,
		CreatedMs: s.clock().UnixMilli(),
	}); err != nil {
		return lanPairResponse{}, err
	}
	respMAC := pairingRespMAC(code, pub, initID, nonce)
	return lanPairResponse{
		ResponderID:  hex.EncodeToString(instID[:]),
		ResponderPub: hex.EncodeToString(pub),
		Label:        "resonare-leaf",
		ResponderMAC: hex.EncodeToString(respMAC),
	}, nil
}

func (s *Service) CompleteLANPairing(ctx context.Context, peerAddr, code, nonceHex, responderIDHex, selfAddr, label string) (PairedPeerView, error) {
	instID, pub, _, err := s.ensureLANInstance(ctx)
	if err != nil {
		return PairedPeerView{}, err
	}
	nonce, err := hex.DecodeString(strings.TrimSpace(nonceHex))
	if err != nil || len(nonce) == 0 {
		return PairedPeerView{}, ErrInvalidPairingCode
	}
	respIDBytes, err := hex.DecodeString(strings.TrimSpace(responderIDHex))
	if err != nil || len(respIDBytes) != 16 {
		return PairedPeerView{}, ErrInvalidPairingCode
	}
	var respID [16]byte
	copy(respID[:], respIDBytes)
	mac := pairingMAC(code, pub, respID, nonce)

	body, _ := json.Marshal(lanPairRequest{
		InitiatorID:   hex.EncodeToString(instID[:]),
		InitiatorPub:  hex.EncodeToString(pub),
		InitiatorAddr: strings.TrimRight(selfAddr, "/"),
		Label:         label,
		Nonce:         hex.EncodeToString(nonce),
		MAC:           hex.EncodeToString(mac),
	})
	url := strings.TrimRight(peerAddr, "/") + PathAPILANP2PPair
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return PairedPeerView{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := s.lan.httpClient.Do(httpReq)
	if err != nil {
		return PairedPeerView{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, MaxLANP2PBodyBytes))
	if resp.StatusCode != http.StatusOK {
		return PairedPeerView{}, ErrInvalidPairingCode
	}
	var out lanPairResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return PairedPeerView{}, err
	}
	if !strings.EqualFold(out.ResponderID, strings.TrimSpace(responderIDHex)) {
		return PairedPeerView{}, ErrInvalidPairingCode
	}
	respPub, err := hex.DecodeString(out.ResponderPub)
	if err != nil || len(respPub) != ed25519.PublicKeySize {
		return PairedPeerView{}, ErrInvalidConfig
	}
	gotRespMAC, err := hex.DecodeString(out.ResponderMAC)
	if err != nil {
		return PairedPeerView{}, ErrInvalidPairingCode
	}
	wantRespMAC := pairingRespMAC(code, respPub, instID, nonce)
	if subtle.ConstantTimeCompare(gotRespMAC, wantRespMAC) != 1 {
		return PairedPeerView{}, ErrInvalidPairingCode
	}
	nowMs := s.clock().UnixMilli()
	peerLabel := label
	if peerLabel == "" {
		peerLabel = out.Label
	}
	row := PairedPeerRow{
		PeerID:    out.ResponderID,
		PeerPub:   respPub,
		Addr:      strings.TrimRight(peerAddr, "/"),
		Label:     peerLabel,
		CreatedMs: nowMs,
	}
	if err := s.store.upsertPairedPeer(ctx, row); err != nil {
		return PairedPeerView{}, err
	}
	return toPairedPeerView(row), nil
}

func (s *Service) ListPairedPeers(ctx context.Context) ([]PairedPeerView, error) {
	rows, err := s.store.listPairedPeers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PairedPeerView, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPairedPeerView(r))
	}
	return out, nil
}

func toPairedPeerView(r PairedPeerRow) PairedPeerView {
	return PairedPeerView{
		PeerID:     r.PeerID,
		PeerPub:    hex.EncodeToString(r.PeerPub),
		Addr:       r.Addr,
		Label:      r.Label,
		AutoSync:   r.AutoSync,
		LastSyncMs: r.LastSyncMs,
		CreatedMs:  r.CreatedMs,
	}
}

func deriveLANSyncKey(priv *ecdh.PrivateKey, peerPubBytes []byte) ([]byte, error) {
	peerPub, err := crypto.ParseAgreementPublicKey(peerPubBytes)
	if err != nil {
		return nil, err
	}
	shared, err := priv.ECDH(peerPub)
	if err != nil {
		return nil, err
	}
	defer crypto.Zeroize(shared)
	return hkdf.Key(sha256.New, shared, []byte(LANSyncSalt), LANSyncKeyInfo, crypto.AEADKeySize)
}

func rootCommitment(sharedSalt, rootPub []byte) string {
	mac := hmac.New(sha256.New, sharedSalt)
	mac.Write(rootPub)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) buildLANSyncBundle(ctx context.Context, allowedRoots map[string]bool) (lanSyncBundle, error) {
	var bundle lanSyncBundle
	leaves, err := s.store.listLeaves(ctx)
	if err != nil {
		return bundle, err
	}
	allowedLeaves := make(map[string]bool)
	for _, l := range leaves {
		if !allowedRoots[hex.EncodeToString(l.RootPub)] {
			continue
		}
		signPriv, err := s.vault.Open(l.SealedSign, []byte(VaultLeafSignAAD))
		if err != nil {
			return bundle, err
		}
		agreePriv, err := s.vault.Open(l.SealedAgree, []byte(VaultLeafAgreeAAD))
		if err != nil {
			return bundle, err
		}
		allowedLeaves[hex.EncodeToString(l.LeafPub)] = true
		bundle.Leaves = append(bundle.Leaves, BackupLeafItem{
			LeafPub:      l.LeafPub,
			RootPub:      l.RootPub,
			AgreementPub: l.AgreementPub,
			SignPriv:     signPriv,
			AgreePriv:    agreePriv,
			Label:        l.Label,
			DisplayName:  l.DisplayName,
			Revision:     l.Revision,
			CreatedMs:    l.CreatedMs,
		})
	}
	servers, err := s.store.listServers(ctx)
	if err != nil {
		return bundle, err
	}
	allowedServers := make(map[string]bool)
	for _, sv := range servers {
		if !allowedRoots[hex.EncodeToString(sv.RootPub)] {
			continue
		}
		allowedServers[sv.ServerID] = true
		bundle.Servers = append(bundle.Servers, BackupServerItem{
			ServerID:   sv.ServerID,
			ServerPub:  sv.ServerPub,
			HostServer: sv.HostServer,
			WSURL:      sv.WSURL,
			RootPub:    sv.RootPub,
			CreatedMs:  sv.CreatedMs,
		})
	}
	channels, err := s.store.listChannels(ctx, "")
	if err != nil {
		return bundle, err
	}
	allowedChannels := make(map[string]bool)
	for _, ch := range channels {
		if !allowedServers[ch.ServerID] || !allowedLeaves[hex.EncodeToString(ch.LeafPub)] {
			continue
		}
		allowedChannels[memberCacheKey(ch.ServerID, ch.ChannelID)] = true
		bundle.Channels = append(bundle.Channels, BackupChannelItem{
			ServerID:   ch.ServerID,
			ChannelID:  ch.ChannelID,
			HostServer: ch.HostServer,
			Slug:       ch.Slug,
			Kind:       ch.Kind,
			Title:      ch.Title,
			LeafPub:    ch.LeafPub,
			LastSeq:    ch.LastSeq,
		})
	}
	msgs, err := s.store.listAllMessages(ctx)
	if err != nil {
		return bundle, err
	}
	for _, m := range msgs {
		if !allowedChannels[memberCacheKey(m.ServerID, m.ChannelID)] {
			continue
		}
		bundle.Messages = append(bundle.Messages, BackupMessageItem{
			ServerID:     m.ServerID,
			ChannelID:    m.ChannelID,
			MessageID:    m.MessageID,
			ChannelSeq:   m.ChannelSeq,
			ServerTimeMs: m.ServerTimeMs,
			SenderLeaf:   m.SenderLeaf,
			TargetLeaf:   m.TargetLeaf,
			Kind:         m.Kind,
			Text:         m.Text,
			RawSigned:    m.RawSigned,
			Retracted:    m.Retracted,
		})
	}
	if len(allowedRoots) > 0 {
		contacts, err := s.store.listContacts(ctx)
		if err == nil {
			for _, c := range contacts {
				bundle.Contacts = append(bundle.Contacts, BackupContactItem{
					LeafPub:       c.LeafPub,
					ServerPub:     c.ServerPub,
					DisplayName:   c.DisplayName,
					CosignedBytes: c.CosignedBytes,
					ProfileBytes:  c.ProfileBytes,
					Note:          c.Note,
					CreatedMs:     c.CreatedMs,
				})
			}
		}
		packs, err := s.store.listStylePacks(ctx)
		if err == nil {
			for _, p := range packs {
				bundle.StylePacks = append(bundle.StylePacks, BackupStylePackItem{
					PackID:       p.PackID,
					Enabled:      p.Enabled,
					Priority:     p.Priority,
					ManifestJSON: p.ManifestJSON,
					UpdatedMs:    p.UpdatedMs,
				})
			}
		}
	}
	return bundle, nil
}

func (s *Service) mergeLANSyncBundle(ctx context.Context, bundle lanSyncBundle) (LANSyncResult, error) {
	var res LANSyncResult
	allowedChannels := make(map[string]bool)
	for _, l := range bundle.Leaves {
		if _, err := s.store.getRoot(ctx, l.RootPub); err != nil {
			continue
		}
		if _, err := s.store.getLeaf(ctx, l.LeafPub); err == nil {
			continue
		}
		sealedSign, err := s.vault.Seal(l.SignPriv, []byte(VaultLeafSignAAD))
		if err != nil {
			return res, err
		}
		sealedAgree, err := s.vault.Seal(l.AgreePriv, []byte(VaultLeafAgreeAAD))
		if err != nil {
			return res, err
		}
		if err := s.store.insertLeaf(ctx, LeafRow{
			LeafPub:      l.LeafPub,
			RootPub:      l.RootPub,
			AgreementPub: l.AgreementPub,
			SealedSign:   sealedSign,
			SealedAgree:  sealedAgree,
			Label:        l.Label,
			DisplayName:  l.DisplayName,
			Revision:     l.Revision,
			CreatedMs:    l.CreatedMs,
		}); err == nil {
			res.Leaves++
		}
	}
	serverIDRemap := make(map[string]string)
	remapServerID := func(id string) string {
		if mapped, ok := serverIDRemap[id]; ok {
			return mapped
		}
		return id
	}
	for _, sv := range bundle.Servers {
		if _, err := s.store.getRoot(ctx, sv.RootPub); err != nil {
			continue
		}
		targetID := sv.ServerID
		if existing, err := s.store.getServer(ctx, targetID); err == nil && len(existing.RootPub) > 0 && !bytes.Equal(existing.RootPub, sv.RootPub) {
			resolvedID, rErr := s.resolveServerBindingID(ctx, sv.ServerPub, sv.RootPub)
			if rErr != nil {
				continue
			}
			serverIDRemap[sv.ServerID] = resolvedID
			targetID = resolvedID
		}
		_ = s.store.upsertServer(ctx, ServerRow{
			ServerID:   targetID,
			ServerPub:  sv.ServerPub,
			HostServer: sv.HostServer,
			WSURL:      sv.WSURL,
			RootPub:    sv.RootPub,
			CreatedMs:  sv.CreatedMs,
		})
	}
	for _, ch := range bundle.Channels {
		if _, err := s.store.getLeaf(ctx, ch.LeafPub); err != nil {
			continue
		}
		sid := remapServerID(ch.ServerID)
		if err := s.store.upsertChannel(ctx, ChannelRow{
			ServerID:   sid,
			ChannelID:  ch.ChannelID,
			HostServer: ch.HostServer,
			Slug:       ch.Slug,
			Kind:       ch.Kind,
			Title:      ch.Title,
			LeafPub:    ch.LeafPub,
			LastSeq:    ch.LastSeq,
		}); err == nil {
			res.Channels++
			allowedChannels[memberCacheKey(sid, ch.ChannelID)] = true
		}
	}
	for _, m := range bundle.Messages {
		sid := remapServerID(m.ServerID)
		if !allowedChannels[memberCacheKey(sid, m.ChannelID)] {
			continue
		}
		var obj protocol.SignedObject
		if err := protocol.UnmarshalCBOR(m.RawSigned, &obj); err != nil {
			continue
		}
		if err := protocol.VerifySigned(&obj); err != nil {
			continue
		}
		row, inserted, err := s.persistDelta(ctx, sid, protocol.DeltaFrame{
			ChannelID:    m.ChannelID,
			ChannelSeq:   m.ChannelSeq,
			ServerTimeMs: m.ServerTimeMs,
			TargetLeaf:   m.TargetLeaf,
			Object:       &obj,
		})
		if err != nil {
			continue
		}
		if inserted {
			res.Messages++
		}
		if m.Retracted && row.MessageID != ([16]byte{}) {
			_ = s.store.markMessageRetracted(ctx, sid, m.ChannelID, row.MessageID)
		}
	}
	for _, c := range bundle.Contacts {
		var cosigned protocol.CosignedObject
		if protocol.UnmarshalCBOR(c.CosignedBytes, &cosigned) != nil {
			continue
		}
		if protocol.VerifyCosigned(&cosigned, protocol.SignKindLeafIdentity, ed25519.PublicKey(c.ServerPub)) != nil {
			continue
		}
		_ = s.store.upsertContact(ctx, ContactRow{
			LeafPub:       c.LeafPub,
			ServerPub:     c.ServerPub,
			DisplayName:   c.DisplayName,
			CosignedBytes: c.CosignedBytes,
			ProfileBytes:  c.ProfileBytes,
			Note:          c.Note,
			CreatedMs:     c.CreatedMs,
		})
	}
	for _, p := range bundle.StylePacks {
		_ = s.store.upsertStylePack(ctx, StylePackRow{
			PackID:       p.PackID,
			Enabled:      p.Enabled,
			Priority:     p.Priority,
			ManifestJSON: p.ManifestJSON,
			UpdatedMs:    p.UpdatedMs,
		})
	}
	return res, nil
}

func lanSyncSignMessage(peerID, ephPub string, tsMs int64, commits []string) string {
	return fmt.Sprintf("%s|%s|%d|%s", peerID, ephPub, tsMs, strings.Join(commits, ","))
}

func (s *Service) handleLANP2PSync(ctx context.Context, req lanSyncRequest) (lanSyncResponse, error) {
	peer, err := s.store.getPairedPeer(ctx, req.PeerID)
	if err != nil {
		return lanSyncResponse{}, ErrPeerNotPaired
	}
	nowMs := s.clock().UnixMilli()
	diff := nowMs - req.TimestampMs
	if diff < 0 {
		diff = -diff
	}
	if diff > LANSyncMaxClockSkew.Milliseconds() {
		return lanSyncResponse{}, ErrUnauthorized
	}
	ephPub, err := hex.DecodeString(req.EphPub)
	if err != nil {
		return lanSyncResponse{}, ErrInvalidConfig
	}
	sig, err := hex.DecodeString(req.Signature)
	if err != nil {
		return lanSyncResponse{}, ErrUnauthorized
	}
	msg := lanSyncSignMessage(req.PeerID, req.EphPub, req.TimestampMs, req.RootCommitments)
	if !ed25519.Verify(ed25519.PublicKey(peer.PeerPub), []byte(msg), sig) {
		return lanSyncResponse{}, ErrUnauthorized
	}

	instID, _, priv, err := s.ensureLANInstance(ctx)
	if err != nil {
		return lanSyncResponse{}, err
	}
	respEphPriv, err := crypto.GenerateAgreementKeypair()
	if err != nil {
		return lanSyncResponse{}, err
	}
	key, err := deriveLANSyncKey(respEphPriv, ephPub)
	if err != nil {
		return lanSyncResponse{}, err
	}
	defer crypto.Zeroize(key)

	wanted := make(map[string]bool, len(req.RootCommitments))
	for _, c := range req.RootCommitments {
		wanted[c] = true
	}
	roots, err := s.store.listRoots(ctx)
	if err != nil {
		return lanSyncResponse{}, err
	}
	matchedRoots := make(map[string]bool)
	commitSalt := sha256.Sum256(append([]byte(LANSyncSalt), peer.PeerPub...))
	for _, r := range roots {
		if wanted[rootCommitment(commitSalt[:], r.RootPub)] {
			matchedRoots[hex.EncodeToString(r.RootPub)] = true
		}
	}

	bundle, err := s.buildLANSyncBundle(ctx, matchedRoots)
	if err != nil {
		return lanSyncResponse{}, err
	}
	defer func() {
		for i := range bundle.Leaves {
			crypto.Zeroize(bundle.Leaves[i].SignPriv)
			crypto.Zeroize(bundle.Leaves[i].AgreePriv)
		}
	}()
	rawBundle, err := protocol.MarshalCBOR(bundle)
	if err != nil {
		return lanSyncResponse{}, err
	}
	defer crypto.Zeroize(rawBundle)
	ct, err := crypto.SealXChaCha(key, rawBundle, []byte(req.PeerID))
	if err != nil {
		return lanSyncResponse{}, err
	}
	respIDHex := hex.EncodeToString(instID[:])
	respEphHex := hex.EncodeToString(respEphPriv.PublicKey().Bytes())
	respSig := ed25519.Sign(priv, []byte(respIDHex+"|"+respEphHex+"|"+hex.EncodeToString(ct[:min(16, len(ct))])))
	_ = s.store.updatePairedPeerSyncTime(ctx, peer.PeerID, s.clock().UnixMilli())

	return lanSyncResponse{
		ResponderID:     respIDHex,
		ResponderEphPub: respEphHex,
		CiphertextHex:   hex.EncodeToString(ct),
		Signature:       hex.EncodeToString(respSig),
	}, nil
}

func (s *Service) SyncWithLANPeer(ctx context.Context, peerID string) (LANSyncResult, error) {
	peer, err := s.store.getPairedPeer(ctx, peerID)
	if err != nil {
		return LANSyncResult{}, ErrPeerNotPaired
	}
	instID, pub, priv, err := s.ensureLANInstance(ctx)
	if err != nil {
		return LANSyncResult{}, err
	}
	ephPriv, err := crypto.GenerateAgreementKeypair()
	if err != nil {
		return LANSyncResult{}, err
	}
	roots, err := s.store.listRoots(ctx)
	if err != nil {
		return LANSyncResult{}, err
	}
	commitSalt := sha256.Sum256(append([]byte(LANSyncSalt), pub...))
	commits := make([]string, 0, len(roots))
	for _, r := range roots {
		commits = append(commits, rootCommitment(commitSalt[:], r.RootPub))
	}

	instIDHex := hex.EncodeToString(instID[:])
	ephHex := hex.EncodeToString(ephPriv.PublicKey().Bytes())
	tsMs := s.clock().UnixMilli()
	sig := ed25519.Sign(priv, []byte(lanSyncSignMessage(instIDHex, ephHex, tsMs, commits)))

	body, _ := json.Marshal(lanSyncRequest{
		PeerID:          instIDHex,
		EphPub:          ephHex,
		TimestampMs:     tsMs,
		Signature:       hex.EncodeToString(sig),
		RootCommitments: commits,
	})
	url := strings.TrimRight(peer.Addr, "/") + PathAPILANP2PSync
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return LANSyncResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := s.lan.httpClient.Do(httpReq)
	if err != nil {
		return LANSyncResult{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, MaxLANP2PBodyBytes))
	if resp.StatusCode != http.StatusOK {
		return LANSyncResult{}, fmt.Errorf("lan sync failed: status %d", resp.StatusCode)
	}
	var out lanSyncResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return LANSyncResult{}, err
	}
	if !strings.EqualFold(out.ResponderID, peer.PeerID) {
		return LANSyncResult{}, ErrUnauthorized
	}
	respEphBytes, err := hex.DecodeString(out.ResponderEphPub)
	if err != nil {
		return LANSyncResult{}, err
	}
	ct, err := hex.DecodeString(out.CiphertextHex)
	if err != nil {
		return LANSyncResult{}, err
	}
	respSig, err := hex.DecodeString(out.Signature)
	if err != nil {
		return LANSyncResult{}, ErrUnauthorized
	}
	verifyMsg := out.ResponderID + "|" + out.ResponderEphPub + "|" + hex.EncodeToString(ct[:min(16, len(ct))])
	if !ed25519.Verify(ed25519.PublicKey(peer.PeerPub), []byte(verifyMsg), respSig) {
		return LANSyncResult{}, ErrUnauthorized
	}
	key, err := deriveLANSyncKey(ephPriv, respEphBytes)
	if err != nil {
		return LANSyncResult{}, err
	}
	defer crypto.Zeroize(key)
	plain, err := crypto.OpenXChaCha(key, ct, []byte(instIDHex))
	if err != nil {
		return LANSyncResult{}, err
	}
	defer crypto.Zeroize(plain)
	var bundle lanSyncBundle
	if err := protocol.UnmarshalCBOR(plain, &bundle); err != nil {
		return LANSyncResult{}, err
	}
	res, err := s.mergeLANSyncBundle(ctx, bundle)
	if err != nil {
		return LANSyncResult{}, err
	}
	sharedRoots := make(map[string]bool)
	for _, l := range bundle.Leaves {
		if _, err := s.store.getRoot(ctx, l.RootPub); err == nil {
			sharedRoots[hex.EncodeToString(l.RootPub)] = true
		}
	}
	res.MatchedRoots = len(sharedRoots)
	_ = s.store.updatePairedPeerSyncTime(ctx, peer.PeerID, s.clock().UnixMilli())
	return res, nil
}