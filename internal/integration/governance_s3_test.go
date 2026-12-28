package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
	"github.com/INFNYTY/resonare/internal/server"
	"github.com/INFNYTY/resonare/internal/server/media"
	"github.com/INFNYTY/resonare/internal/server/store/sqlite"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func mustHexBytes(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("decode hex %q: %v", s, err)
	}
	return b
}

func TestGovernanceQuotasAndRateLimitsE2E(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	clock := func() time.Time { return now }

	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	srv, err := server.New(server.Config{
		HostServer:    "gov.local",
		ServerPrivKey: srvPriv,
		MasterKey:     masterKey,
		Store:         st,
		AdminToken:    "gov-admin",
		Clock:         clock,
		SweepInterval: time.Hour,
		InitialPolicy: &protocol.ServerPolicyPayload{
			AllowDME2EE:             true,
			AllowPublicCreate:       true,
			AllowPrivateCreate:      true,
			BufferRetentionSec:      3600,
			MediaRetentionSec:       3600,
			MaxLeavesPerRoot:        2,
			MaxChannelsPerRoot:      2,
			MaxPersonalPerLeaf:      1,
			MaxMediaBytes:           1024 * 1024,
			MaxChannelCreatePerHour: 3,
		},
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer srv.Close()

	srvTS := httptest.NewServer(srv.Handler())
	defer srvTS.Close()
	wsURL := "ws" + strings.TrimPrefix(srvTS.URL, "http") + server.PathWS
	invite, _, _ := srv.CreateInvite(ctx, 2, time.Hour, wsURL)

	leafKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: leafKey, Clock: clock})
	if err != nil {
		t.Fatalf("open leaf: %v", err)
	}
	defer svc.Close()

	root, err := svc.CreateRoot(ctx, "main")
	if err != nil {
		t.Fatalf("create root: %v", err)
	}
	rootPub := mustHexBytes(t, root.RootPub)
	srvView, err := svc.ConnectWithInvite(ctx, rootPub, invite, wsURL)
	if err != nil {
		t.Fatalf("connect invite: %v", err)
	}

	leaf1, _ := svc.CreateLeaf(ctx, rootPub, "c1", "Callsign1")
	leaf2, _ := svc.CreateLeaf(ctx, rootPub, "c2", "Callsign2")
	leaf3, _ := svc.CreateLeaf(ctx, rootPub, "c3", "Callsign3")
	lp1 := mustHexBytes(t, leaf1.LeafPub)
	lp2 := mustHexBytes(t, leaf2.LeafPub)
	lp3 := mustHexBytes(t, leaf3.LeafPub)
	if _, err := svc.RegisterLeafOnServer(ctx, srvView.ServerID, lp1); err != nil {
		t.Fatalf("register leaf1: %v", err)
	}
	if _, err := svc.RegisterLeafOnServer(ctx, srvView.ServerID, lp2); err != nil {
		t.Fatalf("register leaf2: %v", err)
	}
	if _, err := svc.RegisterLeafOnServer(ctx, srvView.ServerID, lp3); err == nil {
		t.Fatal("expected 3rd callsign to be rejected by MaxLeavesPerRoot=2")
	}

	if _, err := svc.CreateChannel(ctx, srvView.ServerID, lp1, "", protocol.ChannelKindPublic, "中文公开频道"); err != nil {
		t.Fatalf("create public channel with auto slug: %v", err)
	}
	if _, err := svc.CreateChannel(ctx, srvView.ServerID, lp1, "", protocol.ChannelKindPersonal, "Broadcast 1"); err != nil {
		t.Fatalf("create personal broadcast for leaf1: %v", err)
	}
	if _, err := svc.CreateChannel(ctx, srvView.ServerID, lp1, "", protocol.ChannelKindPersonal, "Broadcast 1b"); err == nil {
		t.Fatal("expected 2nd personal broadcast on leaf1 to fail MaxPersonalPerLeaf=1")
	}
	if _, err := svc.CreateChannel(ctx, srvView.ServerID, lp2, "", protocol.ChannelKindPersonal, "Broadcast 2"); err != nil {
		t.Fatalf("expected leaf2 to create its own personal broadcast: %v", err)
	}
	if _, err := svc.CreateChannel(ctx, srvView.ServerID, lp1, "", protocol.ChannelKindPrivate, "Too Fast"); err == nil {
		t.Fatal("expected 4th channel creation within hour to hit rate limit")
	}

	now = now.Add(2 * time.Hour)
	if _, err := svc.CreateChannel(ctx, srvView.ServerID, lp1, "", protocol.ChannelKindPrivate, "Private One"); err != nil {
		t.Fatalf("create private channel after window: %v", err)
	}
	if _, err := svc.CreateChannel(ctx, srvView.ServerID, lp1, "", protocol.ChannelKindPublic, "Over Quota"); err == nil {
		t.Fatal("expected 3rd non-personal channel to hit MaxChannelsPerRoot=2")
	}

	body, _ := json.Marshal(map[string]any{
		"allowDME2EE":             true,
		"requireBotDeclaration":   false,
		"allowPublicCreate":       false,
		"allowPrivateCreate":      false,
		"bufferRetentionSec":      3600,
		"mediaRetentionSec":       3600,
		"maxLeavesPerRoot":        5,
		"maxChannelsPerRoot":      10,
		"maxPersonalPerLeaf":      1,
		"maxMediaBytes":           2 * 1024 * 1024,
		"maxChannelCreatePerHour": 20,
	})
	req, _ := http.NewRequest(http.MethodPut, srvTS.URL+server.PathAdminAPIPolicy, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer gov-admin")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("admin put policy failed: %v %v", err, resp)
	}
	_ = resp.Body.Close()

	if _, err := svc.CreateChannel(ctx, srvView.ServerID, lp1, "", protocol.ChannelKindPublic, "Blocked Public"); err == nil {
		t.Fatal("expected public create to be forbidden after policy update")
	}
	if _, err := svc.CreateChannel(ctx, srvView.ServerID, lp1, "", protocol.ChannelKindPrivate, "Blocked Private"); err == nil {
		t.Fatal("expected private create to be forbidden after policy update")
	}
}

func TestStickerCacheAndDedupeE2E(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	clock := func() time.Time { return now }

	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	localMedia, err := media.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatalf("local media: %v", err)
	}
	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	srv, err := server.New(server.Config{
		HostServer:     "stk.local",
		ServerPrivKey:  srvPriv,
		MasterKey:      masterKey,
		Store:          st,
		MediaStore:     localMedia,
		MediaMode:      "local-http",
		Clock:          clock,
		MediaRetention: 5 * time.Minute,
		SweepInterval:  time.Hour,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer srv.Close()

	srvTS := httptest.NewServer(srv.Handler())
	defer srvTS.Close()
	wsURL := "ws" + strings.TrimPrefix(srvTS.URL, "http") + server.PathWS
	invite, _, _ := srv.CreateInvite(ctx, 4, time.Hour, wsURL)

	openLeaf := func() (*leaf.Service, []byte, leaf.ServerView) {
		key, _ := crypto.RandomBytes(crypto.AEADKeySize)
		svc, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: key, Clock: clock})
		if err != nil {
			t.Fatalf("open leaf: %v", err)
		}
		r, _ := svc.CreateRoot(ctx, "main")
		rp := mustHexBytes(t, r.RootPub)
		s, err := svc.ConnectWithInvite(ctx, rp, invite, wsURL)
		if err != nil {
			t.Fatalf("connect: %v", err)
		}
		lf, _ := svc.CreateLeaf(ctx, rp, "c1", "Aria")
		lp := mustHexBytes(t, lf.LeafPub)
		if _, err := svc.RegisterLeafOnServer(ctx, s.ServerID, lp); err != nil {
			t.Fatalf("reg leaf: %v", err)
		}
		return svc, lp, s
	}

	svcA, lpA, srvA := openLeaf()
	defer svcA.Close()
	svcB, lpB, srvB := openLeaf()
	defer svcB.Close()

	ch, err := svcA.CreateChannel(ctx, srvA.ServerID, lpA, "stickers", protocol.ChannelKindPublic, "Stickers")
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if _, err := svcB.JoinChannel(ctx, srvB.ServerID, lpB, ch, ""); err != nil {
		t.Fatalf("leafB join: %v", err)
	}

	stickerBytes := append([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, []byte("fake-png-sticker-payload-for-cache-test")...)
	stk, err := svcA.ImportSticker(ctx, "image/png", stickerBytes, 128, 128, "wave")
	if err != nil {
		t.Fatalf("import sticker: %v", err)
	}
	msg, err := svcA.SendStickerMessage(ctx, srvA.ServerID, ch.ChannelID, lpA, nil, stk.SHA256)
	if err != nil {
		t.Fatalf("send sticker: %v", err)
	}
	if msg.Sticker == nil || msg.Sticker.SHA256 != stk.SHA256 || msg.Sticker.ObjectID == "" {
		t.Fatalf("unexpected sticker message view: %+v", msg.Sticker)
	}

	objIDBytes := mustHexBytes(t, msg.Sticker.ObjectID)
	var objID [16]byte
	copy(objID[:], objIDBytes)
	got, _, hit, err := svcB.GetStickerBlob(ctx, stk.SHA256, srvB.ServerID, ch.ChannelID, objID, lpB)
	if err != nil || hit || !bytes.Equal(got, stickerBytes) {
		t.Fatalf("expected cache miss + valid download, got hit=%v err=%v", hit, err)
	}

	now = now.Add(10 * time.Minute)
	if _, _, err := srv.SweepOnce(ctx); err != nil {
		t.Fatalf("sweep: %v", err)
	}

	got2, _, hit2, err := svcB.GetStickerBlob(ctx, stk.SHA256, srvB.ServerID, ch.ChannelID, objID, lpB)
	if err != nil || !hit2 || !bytes.Equal(got2, stickerBytes) {
		t.Fatalf("expected cache hit after server sweep, got hit=%v err=%v", hit2, err)
	}

	upRes, err := svcA.UploadMediaWithDedupe(ctx, srvA.ServerID, ch.ChannelID, lpA, "image/png", stickerBytes, true)
	if err != nil || upRes.ObjectID == ([16]byte{}) {
		t.Fatalf("re-upload after sweep failed: %v", err)
	}
	upRes2, err := svcB.UploadMediaWithDedupe(ctx, srvB.ServerID, ch.ChannelID, lpB, "image/png", stickerBytes, true)
	if err != nil || upRes2.ObjectID == ([16]byte{}) {
		t.Fatalf("deduped upload failed: %v", err)
	}
	if _, err := svcB.DownloadMedia(ctx, srvB.ServerID, ch.ChannelID, upRes2.ObjectID, lpB); err != nil {
		t.Fatalf("deduped object should resolve to same blob: %v", err)
	}
}

func minioCreateBucket(endpoint, bucket, accessKey, secretKey, region string) error {
	target := strings.TrimRight(endpoint, "/") + "/" + url.PathEscape(bucket)
	req, err := http.NewRequest(http.MethodPut, target, nil)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	empty := sha256.Sum256(nil)
	payloadHash := hex.EncodeToString(empty[:])
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", req.URL.Host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	cr := strings.Join([]string{req.Method, req.URL.EscapedPath(), "", canonicalHeaders, signedHeaders, payloadHash}, "\n")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	crHash := sha256.Sum256([]byte(cr))
	sts := strings.Join([]string{"AWS4-HMAC-SHA256", amzDate, scope, hex.EncodeToString(crHash[:])}, "\n")
	kDate := hmacSHA256Bytes([]byte("AWS4"+secretKey), []byte(dateStamp))
	kRegion := hmacSHA256Bytes(kDate, []byte(region))
	kService := hmacSHA256Bytes(kRegion, []byte("s3"))
	kSigning := hmacSHA256Bytes(kService, []byte("aws4_request"))
	sig := hex.EncodeToString(hmacSHA256Bytes(kSigning, []byte(sts)))
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", accessKey, scope, signedHeaders, sig))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusConflict {
		return nil
	}
	b, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("create bucket status %d: %s", resp.StatusCode, string(b))
}

func TestMinIOPresignedDirectE2E(t *testing.T) {
	endpoint := os.Getenv("RESONARE_MINIO_ENDPOINT")
	if endpoint == "" {
		t.Skip("RESONARE_MINIO_ENDPOINT not set")
	}
	bucket := os.Getenv("RESONARE_MINIO_BUCKET")
	if bucket == "" {
		bucket = "resonare-media"
	}
	accessKey := os.Getenv("RESONARE_MINIO_ACCESS_KEY")
	secretKey := os.Getenv("RESONARE_MINIO_SECRET_KEY")
	region := "us-east-1"

	if err := minioCreateBucket(endpoint, bucket, accessKey, secretKey, region); err != nil {
		t.Fatalf("create minio bucket: %v", err)
	}

	ctx := context.Background()
	now := time.Now().UTC()
	clock := func() time.Time { return now }

	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	s3Store := media.NewS3Store(media.S3Config{
		Endpoint:       endpoint,
		PublicEndpoint: endpoint,
		Bucket:         bucket,
		Region:         region,
		AccessKey:      accessKey,
		SecretKey:      secretKey,
		Clock:          clock,
	})
	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	srv, err := server.New(server.Config{
		HostServer:     "minio.local",
		ServerPrivKey:  srvPriv,
		MasterKey:      masterKey,
		Store:          st,
		MediaStore:     s3Store,
		MediaMode:      "s3-direct",
		Clock:          clock,
		MediaRetention: 5 * time.Minute,
		SweepInterval:  time.Hour,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer srv.Close()

	srvTS := httptest.NewServer(srv.Handler())
	defer srvTS.Close()
	wsURL := "ws" + strings.TrimPrefix(srvTS.URL, "http") + server.PathWS
	invite, _, _ := srv.CreateInvite(ctx, 2, time.Hour, wsURL)

	leafKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: leafKey, Clock: clock})
	if err != nil {
		t.Fatalf("open leaf: %v", err)
	}
	defer svc.Close()

	r, _ := svc.CreateRoot(ctx, "main")
	rp := mustHexBytes(t, r.RootPub)
	sv, err := svc.ConnectWithInvite(ctx, rp, invite, wsURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	lf, _ := svc.CreateLeaf(ctx, rp, "c1", "Aria")
	lp := mustHexBytes(t, lf.LeafPub)
	if _, err := svc.RegisterLeafOnServer(ctx, sv.ServerID, lp); err != nil {
		t.Fatalf("reg leaf: %v", err)
	}
	ch, err := svc.CreateChannel(ctx, sv.ServerID, lp, "minio", protocol.ChannelKindPublic, "MinIO Direct")
	if err != nil {
		t.Fatalf("create ch: %v", err)
	}

	payload := []byte("real-minio-direct-presigned-payload-bytes")
	upRes, err := svc.UploadMediaWithDedupe(ctx, sv.ServerID, ch.ChannelID, lp, "application/octet-stream", payload, true)
	if err != nil {
		t.Fatalf("presigned upload to minio: %v", err)
	}

	objRec, err := st.GetMediaObject(ctx, upRes.ObjectID)
	if err != nil {
		t.Fatalf("get media obj meta: %v", err)
	}
	unauthResp, err := http.Get(strings.TrimRight(endpoint, "/") + "/" + bucket + "/" + objRec.StorageKey)
	if err != nil {
		t.Fatalf("unauth probe: %v", err)
	}
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected private bucket 403 without signature, got %d", unauthResp.StatusCode)
	}

	dlRes, err := svc.DownloadMedia(ctx, sv.ServerID, ch.ChannelID, upRes.ObjectID, lp)
	if err != nil || !bytes.Equal(dlRes.Data, payload) {
		t.Fatalf("presigned download from minio failed: %v", err)
	}

	upRes2, err := svc.UploadMediaWithDedupe(ctx, sv.ServerID, ch.ChannelID, lp, "application/octet-stream", payload, true)
	if err != nil {
		t.Fatalf("deduped upload to minio: %v", err)
	}
	objRec2, _ := st.GetMediaObject(ctx, upRes2.ObjectID)
	if objRec2.StorageKey != objRec.StorageKey {
		t.Fatalf("expected dedupe to reuse storage key %s, got %s", objRec.StorageKey, objRec2.StorageKey)
	}

	now = now.Add(10 * time.Minute)
	_, deletedMedia, err := srv.SweepOnce(ctx)
	if err != nil || deletedMedia != 1 {
		t.Fatalf("expected 1 unique minio blob deleted on sweep, got %d (err=%v)", deletedMedia, err)
	}
	if _, err := s3Store.Get(ctx, objRec.StorageKey); !errors.Is(err, media.ErrNotFound) {
		t.Fatalf("expected minio blob deleted after sweep, got %v", err)
	}
}
