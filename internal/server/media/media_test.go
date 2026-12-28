package media

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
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

func TestS3StoreSigV4RoundTrip(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	objects := make(map[string][]byte)
	var seenAuth string
	var seenHash string

	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		seenAuth = r.Header.Get("Authorization")
		seenHash = r.Header.Get("X-Amz-Content-Sha256")
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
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
		Region:    "us-east-1",
		AccessKey: "AKIAEXAMPLE",
		SecretKey: "SECRETEXAMPLE",
	})

	payload := []byte("encrypted-blob")
	if err := s3.Put(ctx, "blob-1", payload, "application/octet-stream"); err != nil {
		t.Fatalf("s3 put: %v", err)
	}
	if !strings.HasPrefix(seenAuth, "AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE/") || len(seenHash) != 64 {
		t.Fatalf("unexpected sigv4 headers: auth=%q hash=%q", seenAuth, seenHash)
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
}
