package media

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLocalStoreRoundTripAndTraversal(t *testing.T) {
	ctx := context.Background()
	ls, err := NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatalf("new local store: %v", err)
	}
	if err := ls.Put(ctx, "../escape", []byte("x"), "application/octet-stream"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey, got %v", err)
	}
	data := []byte("hello-media")
	if err := ls.Put(ctx, "obj-1", data, "text/plain"); err != nil {
		t.Fatalf("put: %v", err)
	}
	got, err := ls.Get(ctx, "obj-1")
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("get mismatch: %q (%v)", got, err)
	}
	if err := ls.Delete(ctx, "obj-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := ls.Get(ctx, "obj-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func verifySigV4Request(r *http.Request, body []byte, accessKey, secretKey, region string) bool {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 ") {
		return false
	}
	fields := make(map[string]string)
	for _, part := range strings.Split(strings.TrimPrefix(auth, "AWS4-HMAC-SHA256 "), ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 {
			fields[kv[0]] = kv[1]
		}
	}
	amzDate := r.Header.Get("X-Amz-Date")
	payloadHash := r.Header.Get("X-Amz-Content-Sha256")
	if len(amzDate) < 8 || fields["SignedHeaders"] != "host;x-amz-content-sha256;x-amz-date" {
		return false
	}
	sum := sha256.Sum256(body)
	if payloadHash != hex.EncodeToString(sum[:]) {
		return false
	}
	dateStamp := amzDate[:8]
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	if fields["Credential"] != accessKey+"/"+scope {
		return false
	}
	canonicalHeaders := fmt.Sprintf(
		"host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n",
		r.Host, payloadHash, amzDate,
	)
	canonicalRequest := strings.Join([]string{
		r.Method,
		r.URL.EscapedPath(),
		r.URL.RawQuery,
		canonicalHeaders,
		fields["SignedHeaders"],
		payloadHash,
	}, "\n")
	crHash := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(crHash[:]),
	}, "\n")
	kDate := hmacSHA256([]byte("AWS4"+secretKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte("s3"))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	wantSig := hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))
	return hmac.Equal([]byte(fields["Signature"]), []byte(wantSig))
}

func TestS3StoreSigV4RoundTrip(t *testing.T) {
	ctx := context.Background()
	const accessKey = "AKIAEXAMPLE"
	const secretKey = "SECRETEXAMPLE"
	const region = "us-east-1"

	var mu sync.Mutex
	objects := make(map[string][]byte)
	var verifiedMethods []string

	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !verifySigV4Request(r, body, accessKey, secretKey, region) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		verifiedMethods = append(verifiedMethods, r.Method)
		switch r.Method {
		case http.MethodPut:
			objects[r.URL.Path] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			data, ok := objects[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(data)
		case http.MethodDelete:
			delete(objects, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer hs.Close()

	s3 := NewS3Store(S3Config{
		Endpoint:  hs.URL,
		Bucket:    "resonare",
		Region:    region,
		AccessKey: accessKey,
		SecretKey: secretKey,
	})

	payload := []byte("encrypted-blob")
	if err := s3.Put(ctx, "blob-1", payload, "application/octet-stream"); err != nil {
		t.Fatalf("s3 put: %v", err)
	}
	got, err := s3.Get(ctx, "blob-1")
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("s3 get mismatch: %q (%v)", got, err)
	}
	if err := s3.Delete(ctx, "blob-1"); err != nil {
		t.Fatalf("s3 delete: %v", err)
	}
	if _, err := s3.Get(ctx, "blob-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}

	bad := NewS3Store(S3Config{
		Endpoint:  hs.URL,
		Bucket:    "resonare",
		Region:    region,
		AccessKey: accessKey,
		SecretKey: "WRONGSECRET",
	})
	if err := bad.Put(ctx, "blob-bad", payload, "application/octet-stream"); err == nil {
		t.Fatal("expected bad secret to be rejected with 403")
	}

	if len(verifiedMethods) != 4 {
		t.Fatalf("expected 4 verified sigv4 requests, got %v", verifiedMethods)
	}
}

func verifySigV4PresignedURL(rawURL, method, accessKey, secretKey, region string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	q := u.Query()
	gotSig := q.Get("X-Amz-Signature")
	amzDate := q.Get("X-Amz-Date")
	cred := q.Get("X-Amz-Credential")
	if gotSig == "" || len(amzDate) < 8 || q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" || q.Get("X-Amz-SignedHeaders") != "host" {
		return false
	}
	dateStamp := amzDate[:8]
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	if cred != accessKey+"/"+scope {
		return false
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
		parts = append(parts, rfc3986Escape(k)+"="+rfc3986Escape(q.Get(k)))
	}
	canonicalQuery := strings.Join(parts, "&")
	canonicalRequest := strings.Join([]string{
		method,
		u.EscapedPath(),
		canonicalQuery,
		fmt.Sprintf("host:%s\n", u.Host),
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")
	crHash := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(crHash[:]),
	}, "\n")
	kDate := hmacSHA256([]byte("AWS4"+secretKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte("s3"))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	wantSig := hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))
	return hmac.Equal([]byte(gotSig), []byte(wantSig))
}

func TestS3StorePresignPutAndGet(t *testing.T) {
	const accessKey = "AKIAEXAMPLE"
	const secretKey = "SECRETEXAMPLE"
	const region = "us-east-1"

	fixed := time.Date(2026, 12, 28, 18, 0, 0, 0, time.UTC)
	s3 := NewS3Store(S3Config{
		Endpoint:       "http://minio.internal:9000",
		PublicEndpoint: "https://cdn.example.com",
		Bucket:         "resonare-private",
		Region:         region,
		AccessKey:      accessKey,
		SecretKey:      secretKey,
		Clock:          func() time.Time { return fixed },
	})

	putURL, headers, err := s3.PresignPut("obj-42", 2*time.Minute)
	if err != nil {
		t.Fatalf("presign put: %v", err)
	}
	if len(headers) != 0 {
		t.Fatalf("expected empty required headers for direct PUT, got %v", headers)
	}
	if !strings.HasPrefix(putURL, "https://cdn.example.com/resonare-private/obj-42?") {
		t.Fatalf("expected public endpoint override, got %s", putURL)
	}
	if !verifySigV4PresignedURL(putURL, http.MethodPut, accessKey, secretKey, region) {
		t.Fatalf("presigned PUT signature invalid: %s", putURL)
	}

	getURL, err := s3.PresignGet("obj-42", 5*time.Minute)
	if err != nil {
		t.Fatalf("presign get: %v", err)
	}
	if !verifySigV4PresignedURL(getURL, http.MethodGet, accessKey, secretKey, region) {
		t.Fatalf("presigned GET signature invalid: %s", getURL)
	}
	if verifySigV4PresignedURL(getURL, http.MethodPut, accessKey, secretKey, region) {
		t.Fatal("expected GET presigned URL not to validate as PUT")
	}
	if verifySigV4PresignedURL(getURL, http.MethodGet, accessKey, "WRONGSECRET", region) {
		t.Fatal("expected wrong secret to fail presign verification")
	}
}