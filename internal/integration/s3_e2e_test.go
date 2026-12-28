package integration

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
	"github.com/INFNYTY/resonare/internal/server"
	"github.com/INFNYTY/resonare/internal/server/media"
	"github.com/INFNYTY/resonare/internal/server/store/sqlite"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func hmacSHA256Bytes(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

func rfc3986EscapeTest(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func checkS3SigV4Presigned(r *http.Request, accessKey, secretKey, region string) bool {
	q := r.URL.Query()
	gotSig := q.Get("X-Amz-Signature")
	amzDate := q.Get("X-Amz-Date")
	cred := q.Get("X-Amz-Credential")
	signedHeaders := q.Get("X-Amz-SignedHeaders")
	if gotSig == "" || len(amzDate) < 8 || q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" || signedHeaders == "" {
		return false
	}
	dateStamp := amzDate[:8]
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	if cred != accessKey+"/"+scope {
		return false
	}
	hdrList := strings.Split(signedHeaders, ";")
	var canonicalHeaders strings.Builder
	for _, h := range hdrList {
		if h == "host" {
			canonicalHeaders.WriteString("host:" + r.Host + "\n")
		} else if h == "content-length" {
			canonicalHeaders.WriteString("content-length:" + fmt.Sprintf("%d", r.ContentLength) + "\n")
		} else {
			canonicalHeaders.WriteString(h + ":" + strings.TrimSpace(r.Header.Get(h)) + "\n")
		}
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		if k == "X-Amz-Signature" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, rfc3986EscapeTest(k)+"="+rfc3986EscapeTest(q.Get(k)))
	}
	cr := strings.Join([]string{r.Method, r.URL.EscapedPath(), strings.Join(parts, "&"), canonicalHeaders.String(), signedHeaders, "UNSIGNED-PAYLOAD"}, "\n")
	crHash := sha256.Sum256([]byte(cr))
	sts := strings.Join([]string{"AWS4-HMAC-SHA256", amzDate, scope, hex.EncodeToString(crHash[:])}, "\n")
	kDate := hmacSHA256Bytes([]byte("AWS4"+secretKey), []byte(dateStamp))
	kRegion := hmacSHA256Bytes(kDate, []byte(region))
	kService := hmacSHA256Bytes(kRegion, []byte("s3"))
	kSigning := hmacSHA256Bytes(kService, []byte("aws4_request"))
	sig := hex.EncodeToString(hmacSHA256Bytes(kSigning, []byte(sts)))
	return hmac.Equal([]byte(gotSig), []byte(sig))
}

func checkS3SigV4(r *http.Request, body []byte, accessKey, secretKey, region string) bool {
	if r.URL.Query().Get("X-Amz-Signature") != "" {
		return checkS3SigV4Presigned(r, accessKey, secretKey, region)
	}
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 ") {
		return false
	}
	parts := make(map[string]string)
	for _, p := range strings.Split(strings.TrimPrefix(auth, "AWS4-HMAC-SHA256 "), ",") {
		kv := strings.SplitN(strings.TrimSpace(p), "=", 2)
		if len(kv) == 2 {
			parts[kv[0]] = kv[1]
		}
	}
	amzDate := r.Header.Get("X-Amz-Date")
	payloadHash := r.Header.Get("X-Amz-Content-Sha256")
	if len(amzDate) < 8 || parts["SignedHeaders"] != "host;x-amz-content-sha256;x-amz-date" {
		return false
	}
	sum := sha256.Sum256(body)
	if payloadHash != hex.EncodeToString(sum[:]) {
		return false
	}
	dateStamp := amzDate[:8]
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	if parts["Credential"] != accessKey+"/"+scope {
		return false
	}
	headers := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", r.Host, payloadHash, amzDate)
	cr := strings.Join([]string{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, headers, parts["SignedHeaders"], payloadHash}, "\n")
	crHash := sha256.Sum256([]byte(cr))
	sts := strings.Join([]string{"AWS4-HMAC-SHA256", amzDate, scope, hex.EncodeToString(crHash[:])}, "\n")
	kDate := hmacSHA256Bytes([]byte("AWS4"+secretKey), []byte(dateStamp))
	kRegion := hmacSHA256Bytes(kDate, []byte(region))
	kService := hmacSHA256Bytes(kRegion, []byte("s3"))
	kSigning := hmacSHA256Bytes(kService, []byte("aws4_request"))
	sig := hex.EncodeToString(hmacSHA256Bytes(kSigning, []byte(sts)))
	return hmac.Equal([]byte(parts["Signature"]), []byte(sig))
}

func TestS3MediaBufferAndSweeperE2E(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	clock := func() time.Time { return now }

	const accessKey = "TESTKEY"
	const secretKey = "TESTSECRET"
	const region = "us-east-1"

	var mu sync.Mutex
	objs := make(map[string][]byte)
	var deletes int
	s3TS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !checkS3SigV4(r, body, accessKey, secretKey, region) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			objs[r.URL.Path] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			data, ok := objs[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(data)
		case http.MethodDelete:
			deletes++
			delete(objs, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer s3TS.Close()

	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	s3Store := media.NewS3Store(media.S3Config{
		Endpoint:  s3TS.URL,
		Bucket:    "resonare-media",
		Region:    region,
		AccessKey: accessKey,
		SecretKey: secretKey,
		Clock:     clock,
	})
	srv, err := server.New(server.Config{
		HostServer:     "s3.local",
		ServerPrivKey:  srvPriv,
		MasterKey:      masterKey,
		Store:          st,
		MediaStore:     s3Store,
		MediaMode:      "s3",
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
	leafTS := httptest.NewServer(svc.Handler())
	defer leafTS.Close()

	root, _ := svc.CreateRoot(ctx, "Alice")
	rootPub, _ := hex.DecodeString(root.RootPub)
	lf, _ := svc.CreateLeaf(ctx, rootPub, "main", "Aria")
	leafPub, _ := hex.DecodeString(lf.LeafPub)
	sv, err := svc.ConnectWithInvite(ctx, rootPub, invite, wsURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	_, _ = svc.RegisterLeafOnServer(ctx, sv.ServerID, leafPub)
	chInfo, err := svc.CreateChannel(ctx, sv.ServerID, leafPub, "pics", protocol.ChannelKindPublic, "Pics")
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	chHex := hex.EncodeToString(chInfo.ChannelID[:])

	imgBytes := []byte("fake-png-s3-verified-payload")
	status, raw := httpJSON(t, http.MethodPost, leafTS.URL+leaf.PathAPIMediaUpload, "", map[string]any{
		"serverId":     sv.ServerID,
		"channelId":    chHex,
		"uploaderLeaf": lf.LeafPub,
		"contentType":  "image/png",
		"dataBase64":   base64.StdEncoding.EncodeToString(imgBytes),
	})
	if status != http.StatusCreated {
		t.Fatalf("s3 upload failed: %d %s", status, string(raw))
	}
	var upRes struct {
		ObjectID string `json:"objectId"`
	}
	_ = json.Unmarshal(raw, &upRes)

	dlURL := leafTS.URL + leaf.PathAPIMediaDownload +
		"?serverId=" + sv.ServerID +
		"&channelId=" + chHex +
		"&objectId=" + upRes.ObjectID +
		"&viewerLeaf=" + lf.LeafPub
	status, gotBytes := httpJSON(t, http.MethodGet, dlURL, "", nil)
	if status != http.StatusOK || !bytes.Equal(gotBytes, imgBytes) {
		t.Fatalf("s3 download mismatch: %d %q", status, string(gotBytes))
	}

	now = now.Add(10 * time.Minute)
	_, deletedMedia, err := srv.SweepOnce(ctx)
	if err != nil || deletedMedia != 1 {
		t.Fatalf("expected 1 swept s3 object, got %d (%v)", deletedMedia, err)
	}
	mu.Lock()
	remaining := len(objs)
	delCount := deletes
	mu.Unlock()
	if remaining != 0 || delCount != 1 {
		t.Fatalf("expected s3 empty and 1 delete, remaining=%d deletes=%d", remaining, delCount)
	}
}

func TestPersonalFeedOwnerPostAndMemberCommentE2E(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	srv, err := server.New(server.Config{
		HostServer:    "moments.local",
		ServerPrivKey: srvPriv,
		MasterKey:     masterKey,
		Store:         st,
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

	openClient := func(label string) (*leaf.Service, []byte, string) {
		k, _ := crypto.RandomBytes(crypto.AEADKeySize)
		svc, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: k})
		if err != nil {
			t.Fatalf("open %s: %v", label, err)
		}
		rt, _ := svc.CreateRoot(ctx, label)
		rp, _ := hex.DecodeString(rt.RootPub)
		lf, _ := svc.CreateLeaf(ctx, rp, "main", label)
		lp, _ := hex.DecodeString(lf.LeafPub)
		sv, err := svc.ConnectWithInvite(ctx, rp, invite, wsURL)
		if err != nil {
			t.Fatalf("connect %s: %v", label, err)
		}
		_, _ = svc.RegisterLeafOnServer(ctx, sv.ServerID, lp)
		return svc, lp, sv.ServerID
	}

	aria, ariaLeaf, serverID := openClient("Aria")
	defer aria.Close()
	echo, echoLeaf, _ := openClient("Echo")
	defer echo.Close()

	chInfo, err := aria.CreateChannel(ctx, serverID, ariaLeaf, "aria.moments", protocol.ChannelKindPersonal, "Aria Moments")
	if err != nil {
		t.Fatalf("create personal feed: %v", err)
	}
	if _, err := echo.JoinChannel(ctx, serverID, echoLeaf, chInfo, ""); err != nil {
		t.Fatalf("echo join feed: %v", err)
	}

	post, err := aria.SendMessage(ctx, serverID, chInfo.ChannelID, ariaLeaf, nil, "First moment!")
	if err != nil {
		t.Fatalf("owner post moment: %v", err)
	}
	if _, err := echo.SendMessage(ctx, serverID, chInfo.ChannelID, echoLeaf, nil, "Illegal top-level post"); err == nil {
		t.Fatal("expected non-owner top-level post to be rejected")
	}

	replyBytes, err := hex.DecodeString(post.MessageID)
	if err != nil {
		t.Fatalf("decode post id: %v", err)
	}
	comment, err := echo.SendMessageWithOptions(ctx, leaf.SendMessageOptions{
		ServerID:   serverID,
		ChannelID:  chInfo.ChannelID,
		SenderLeaf: echoLeaf,
		Text:       "Nice shot!",
		ReplyTo:    replyBytes,
	})
	if err != nil {
		t.Fatalf("member comment failed: %v", err)
	}
	if comment.ReplyTo != post.MessageID {
		t.Fatalf("expected comment replyTo=%s, got %s", post.MessageID, comment.ReplyTo)
	}

	_, _, err = aria.SyncChannel(ctx, serverID, chInfo.ChannelID)
	if err != nil {
		t.Fatalf("aria sync: %v", err)
	}
	ariaMsgs, _ := aria.ListMessages(ctx, serverID, chInfo.ChannelID)
	if len(ariaMsgs) != 2 || ariaMsgs[1].ReplyTo != post.MessageID || ariaMsgs[1].Text != "Nice shot!" {
		t.Fatalf("unexpected feed messages on owner: %+v", ariaMsgs)
	}
}