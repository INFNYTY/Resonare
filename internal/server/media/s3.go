package media

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type S3Config struct {
	Endpoint         string
	PublicEndpoint   string
	Bucket           string
	Region           string
	AccessKey        string
	SecretKey        string
	VirtualHostStyle bool
	Client           *http.Client
	Clock            func() time.Time
}

type S3Store struct {
	cfg S3Config
}

func NewS3Store(cfg S3Config) *S3Store {
	if cfg.Region == "" {
		cfg.Region = DefaultS3Region
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: 30 * time.Second}
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	cfg.Endpoint = strings.TrimRight(cfg.Endpoint, "/")
	if cfg.PublicEndpoint == "" {
		cfg.PublicEndpoint = cfg.Endpoint
	} else {
		cfg.PublicEndpoint = strings.TrimRight(cfg.PublicEndpoint, "/")
	}
	return &S3Store{cfg: cfg}
}

func (s *S3Store) buildObjectURL(base, key string) (string, error) {
	if key == "" || strings.Contains(key, "..") || strings.ContainsAny(key, `/\`) {
		return "", ErrInvalidKey
	}
	escKey := rfc3986Escape(key)
	if !s.cfg.VirtualHostStyle {
		return base + "/" + rfc3986Escape(s.cfg.Bucket) + "/" + escKey, nil
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return base + "/" + rfc3986Escape(s.cfg.Bucket) + "/" + escKey, nil
	}
	u.Host = s.cfg.Bucket + "." + u.Host
	u.Path = strings.TrimRight(u.Path, "/") + "/" + escKey
	return u.String(), nil
}

func (s *S3Store) objectURL(key string) (string, error) {
	return s.buildObjectURL(s.cfg.Endpoint, key)
}

func (s *S3Store) publicObjectURL(key string) (string, error) {
	return s.buildObjectURL(s.cfg.PublicEndpoint, key)
}

func rfc3986Escape(s string) string {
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

func canonicalHost(u *url.URL) string {
	host := u.Hostname()
	port := u.Port()
	if port == "" || (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		if strings.Contains(host, ":") {
			return "[" + host + "]"
		}
		return host
	}
	return u.Host
}

func (s *S3Store) presign(method, key string, ttl time.Duration, extraSigned map[string]string) (string, error) {
	if ttl <= 0 {
		ttl = DefaultPresignGetTTL
	}
	target, err := s.publicObjectURL(key)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(target)
	if err != nil {
		return "", err
	}
	now := s.cfg.Clock().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.cfg.Region)
	credential := s.cfg.AccessKey + "/" + scope
	expiresSec := strconv.FormatInt(int64(ttl.Seconds()), 10)
	if int64(ttl.Seconds()) < 1 {
		expiresSec = "1"
	}

	hdrMap := map[string]string{
		"host": canonicalHost(u),
	}
	for k, v := range extraSigned {
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk != "" && v != "" {
			hdrMap[lk] = strings.TrimSpace(v)
		}
	}
	hdrKeys := make([]string, 0, len(hdrMap))
	for k := range hdrMap {
		hdrKeys = append(hdrKeys, k)
	}
	sort.Strings(hdrKeys)
	signedHeaders := strings.Join(hdrKeys, ";")
	var canonicalHeaders strings.Builder
	for _, k := range hdrKeys {
		canonicalHeaders.WriteString(k)
		canonicalHeaders.WriteByte(':')
		canonicalHeaders.WriteString(hdrMap[k])
		canonicalHeaders.WriteByte('\n')
	}

	params := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    credential,
		"X-Amz-Date":          amzDate,
		"X-Amz-Expires":       expiresSec,
		"X-Amz-SignedHeaders": signedHeaders,
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, rfc3986Escape(k)+"="+rfc3986Escape(params[k]))
	}
	canonicalQuery := strings.Join(parts, "&")

	canonicalRequest := strings.Join([]string{
		method,
		u.EscapedPath(),
		canonicalQuery,
		canonicalHeaders.String(),
		signedHeaders,
		"UNSIGNED-PAYLOAD",
	}, "\n")

	crHash := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(crHash[:]),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+s.cfg.SecretKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(s.cfg.Region))
	kService := hmacSHA256(kRegion, []byte("s3"))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	sig := hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))

	return target + "?" + canonicalQuery + "&X-Amz-Signature=" + sig, nil
}

func (s *S3Store) PresignPut(key string, ttl time.Duration) (string, map[string]string, error) {
	if ttl <= 0 {
		ttl = DefaultPresignPutTTL
	}
	u, err := s.presign(http.MethodPut, key, ttl, nil)
	if err != nil {
		return "", nil, err
	}
	return u, map[string]string{}, nil
}

func (s *S3Store) PresignPutWithMeta(key string, ttl time.Duration, contentLength int64, contentType string) (string, map[string]string, error) {
	if ttl <= 0 {
		ttl = DefaultPresignPutTTL
	}
	extra := map[string]string{}
	outHdrs := map[string]string{}
	if contentLength > 0 {
		cl := strconv.FormatInt(contentLength, 10)
		extra["content-length"] = cl
		outHdrs["Content-Length"] = cl
	}
	if ct := strings.TrimSpace(contentType); ct != "" {
		extra["content-type"] = ct
		outHdrs["Content-Type"] = ct
	}
	u, err := s.presign(http.MethodPut, key, ttl, extra)
	if err != nil {
		return "", nil, err
	}
	return u, outHdrs, nil
}

func (s *S3Store) PresignGet(key string, ttl time.Duration) (string, error) {
	return s.presign(http.MethodGet, key, ttl, nil)
}

func hmacSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

func (s *S3Store) sign(req *http.Request, payloadHash string) {
	now := s.cfg.Clock().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	canonicalHeaders := fmt.Sprintf(
		"host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n",
		canonicalHost(req.URL), payloadHash, amzDate,
	)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := strings.Join([]string{
		req.Method,
		req.URL.EscapedPath(),
		req.URL.RawQuery,
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.cfg.Region)
	crHash := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(crHash[:]),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+s.cfg.SecretKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(s.cfg.Region))
	kService := hmacSHA256(kRegion, []byte("s3"))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	sig := hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))

	auth := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.cfg.AccessKey, scope, signedHeaders, sig,
	)
	req.Header.Set("Authorization", auth)
}

func (s *S3Store) Put(ctx context.Context, key string, data []byte, contentType string) error {
	if len(data) > MaxMediaBytes {
		return ErrTooLarge
	}
	target, err := s.objectURL(key)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, bytes.NewReader(data))
	if err != nil {
		return err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	sum := sha256.Sum256(data)
	s.sign(req, hex.EncodeToString(sum[:]))

	resp, err := s.cfg.Client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("s3 put failed: status %d", resp.StatusCode)
	}
	return nil
}

func (s *S3Store) Get(ctx context.Context, key string) ([]byte, error) {
	target, err := s.objectURL(key)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	emptyHash := sha256.Sum256(nil)
	s.sign(req, hex.EncodeToString(emptyHash[:]))

	resp, err := s.cfg.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("s3 get failed: status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxMediaBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxMediaBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}

func (s *S3Store) Delete(ctx context.Context, key string) error {
	target, err := s.objectURL(key)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, target, nil)
	if err != nil {
		return err
	}
	emptyHash := sha256.Sum256(nil)
	s.sign(req, hex.EncodeToString(emptyHash[:]))

	resp, err := s.cfg.Client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("s3 delete failed: status %d", resp.StatusCode)
	}
	return nil
}

func (s *S3Store) Stat(ctx context.Context, key string) (int64, error) {
	target, err := s.objectURL(key)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, target, nil)
	if err != nil {
		return 0, err
	}
	emptyHash := sha256.Sum256(nil)
	s.sign(req, hex.EncodeToString(emptyHash[:]))

	resp, err := s.cfg.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return 0, ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("s3 head failed: status %d", resp.StatusCode)
	}
	if resp.ContentLength >= 0 {
		return resp.ContentLength, nil
	}
	if cl := strings.TrimSpace(resp.Header.Get("Content-Length")); cl != "" {
		if n, parseErr := strconv.ParseInt(cl, 10, 64); parseErr == nil && n >= 0 {
			return n, nil
		}
	}
	return 0, nil
}
