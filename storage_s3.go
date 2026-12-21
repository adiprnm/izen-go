package izengo

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

const (
	S3DefaultRegion  = "auto"
	S3DefaultExpires = 3600
)

// S3Storage stores files in any S3-compatible object store (AWS S3,
// Cloudflare R2, MinIO, ...). It signs requests with AWS Signature V4 using
// only the standard library.
type S3Storage struct {
	Bucket        string
	Region        string
	Endpoint      string
	AccessKey     string
	SecretKey     string
	PublicBaseURL string
	Prefix        string
	ExpiresIn     int
	PathStyle     bool
}

func s3Setting(settings map[string]any, key, envKey string) string {
	if v, ok := settings[key]; ok && v != nil {
		if s := fmt.Sprint(v); s != "" {
			return s
		}
	}
	if envKey != "" {
		if s := os.Getenv(envKey); s != "" {
			return s
		}
	}
	return ""
}

func s3Truthy(value string) bool {
	switch strings.ToLower(value) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// NewS3Storage builds the S3-compatible service from settings/env vars.
func NewS3Storage(settings map[string]any, _ string) (*S3Storage, error) {
	bucket := s3Setting(settings, "bucket", "S3_BUCKET")
	if bucket == "" {
		return nil, &StorageError{Message: "storage service s3 requires bucket (set it in config/storage.yml or S3_BUCKET)"}
	}
	region := s3Setting(settings, "region", "S3_REGION")
	if region == "" {
		region = S3DefaultRegion
	}
	expires := S3DefaultExpires
	if raw := s3Setting(settings, "expires_in", "S3_URL_EXPIRES_IN"); raw != "" {
		var n int
		if _, err := fmt.Sscan(raw, &n); err == nil && n > 0 {
			expires = n
		}
	}
	prefix := strings.Trim(s3Setting(settings, "prefix", "S3_PREFIX"), "/")
	return &S3Storage{
		Bucket:        bucket,
		Region:        region,
		Endpoint:      strings.TrimRight(s3Setting(settings, "endpoint", "S3_ENDPOINT"), "/"),
		AccessKey:     s3Setting(settings, "access_key_id", "S3_ACCESS_KEY_ID"),
		SecretKey:     s3Setting(settings, "secret_access_key", "S3_SECRET_ACCESS_KEY"),
		PublicBaseURL: strings.TrimRight(s3Setting(settings, "public_url", "S3_PUBLIC_URL"), "/"),
		Prefix:        prefix,
		ExpiresIn:     expires,
		PathStyle:     s3Truthy(s3Setting(settings, "force_path_style", "S3_FORCE_PATH_STYLE")),
	}, nil
}

func (s *S3Storage) baseEndpoint() string {
	if s.Endpoint != "" {
		return s.Endpoint
	}
	return fmt.Sprintf("https://s3.%s.amazonaws.com", s.Region)
}

func (s *S3Storage) objectKey(key string) (string, error) {
	norm, err := StorageKeyNormalize(key)
	if err != nil {
		return "", err
	}
	if s.Prefix == "" {
		return norm, nil
	}
	return s.Prefix + "/" + norm, nil
}

func (s *S3Storage) stripPrefix(key string) string {
	if s.Prefix == "" {
		return key
	}
	return strings.TrimPrefix(key, s.Prefix+"/")
}

func (s *S3Storage) requestURL(objectKey string, query url.Values) string {
	base := s.baseEndpoint()
	escapedKey := escapeS3Path(objectKey)
	var raw string
	if s.PathStyle || s.Endpoint != "" {
		raw = base + "/" + escapeS3Path(s.Bucket) + "/" + escapedKey
	} else {
		u, err := url.Parse(base)
		if err == nil {
			u.Host = s.Bucket + "." + u.Host
			raw = u.String() + "/" + escapedKey
		} else {
			raw = base + "/" + escapeS3Path(s.Bucket) + "/" + escapedKey
		}
	}
	if len(query) > 0 {
		raw += "?" + awsEncodeQuery(query)
	}
	return raw
}

func escapeS3Path(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = awsURIEncode(part)
	}
	return strings.Join(parts, "/")
}

func awsURIEncode(s string) string {
	encoded := url.QueryEscape(s)
	encoded = strings.ReplaceAll(encoded, "+", "%20")
	encoded = strings.ReplaceAll(encoded, "%7E", "~")
	return encoded
}

func awsEncodeQuery(values url.Values) string {
	if len(values) == 0 {
		return ""
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vals := append([]string(nil), values[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			parts = append(parts, awsURIEncode(k)+"="+awsURIEncode(v))
		}
	}
	return strings.Join(parts, "&")
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func (s *S3Storage) signingKey(date string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+s.SecretKey), date)
	kRegion := hmacSHA256(kDate, s.Region)
	kService := hmacSHA256(kRegion, "s3")
	return hmacSHA256(kService, "aws4_request")
}

type signedRequestOptions struct {
	Method      string
	ObjectKey   string
	Query       url.Values
	Headers     map[string]string
	Body        []byte
	PayloadHash string
	Now         time.Time
}

func (s *S3Storage) buildRequest(opts signedRequestOptions) (*http.Request, error) {
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	now := opts.Now.UTC()
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")

	body := opts.Body
	payloadHash := opts.PayloadHash
	if payloadHash == "" {
		payloadHash = sha256Hex(body)
	}

	rawURL := s.requestURL(opts.ObjectKey, opts.Query)
	req, err := http.NewRequest(opts.Method, rawURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}

	headers := map[string]string{
		"host":                 parsed.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	for k, v := range opts.Headers {
		headers[strings.ToLower(k)] = v
		req.Header.Set(k, v)
	}
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	req.Header.Set("X-Amz-Date", amzDate)

	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var canonicalHeaders strings.Builder
	for _, name := range names {
		canonicalHeaders.WriteString(name + ":" + strings.TrimSpace(headers[name]) + "\n")
	}
	signedHeaders := strings.Join(names, ";")

	canonicalURI := parsed.EscapedPath()
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonicalQuery := awsEncodeQuery(parsed.Query())
	canonicalRequest := strings.Join([]string{
		opts.Method,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := date + "/" + s.Region + "/s3/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	signature := hex.EncodeToString(hmacSHA256(s.signingKey(date), stringToSign))

	auth := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.AccessKey, scope, signedHeaders, signature)
	req.Header.Set("Authorization", auth)
	return req, nil
}

func (s *S3Storage) do(opts signedRequestOptions) (*http.Response, error) {
	req, err := s.buildRequest(opts)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		return resp, &StorageError{Message: fmt.Sprintf("s3 %s %s failed: HTTP %d %s", opts.Method, opts.ObjectKey, resp.StatusCode, strings.TrimSpace(string(raw)))}
	}
	return resp, nil
}

// Store uploads an object and returns its storage key.
func (s *S3Storage) Store(upload any, key string) (string, error) {
	u, err := normalizeUpload(upload)
	if err != nil {
		return "", err
	}
	if key == "" {
		key = StorageKeyGenerate(u.filename())
	}
	norm, err := StorageKeyNormalize(key)
	if err != nil {
		return "", err
	}
	object, err := s.objectKey(norm)
	if err != nil {
		return "", err
	}
	data, err := u.Bytes()
	if err != nil {
		return "", err
	}
	contentType := u.contentType()
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	resp, err := s.do(signedRequestOptions{
		Method:    http.MethodPut,
		ObjectKey: object,
		Headers:   map[string]string{"content-type": contentType},
		Body:      data,
	})
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	return norm, nil
}

// Read downloads an object.
func (s *S3Storage) Read(key string) ([]byte, error) {
	object, err := s.objectKey(key)
	if err != nil {
		return nil, err
	}
	resp, err := s.do(signedRequestOptions{Method: http.MethodGet, ObjectKey: object})
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	return io.ReadAll(resp.Body)
}

// Delete removes an object; returns false when it was already absent.
func (s *S3Storage) Delete(key string) (bool, error) {
	object, err := s.objectKey(key)
	if err != nil {
		return false, err
	}
	resp, err := s.do(signedRequestOptions{Method: http.MethodDelete, ObjectKey: object})
	if err != nil {
		if isS3NotFound(err) {
			return false, nil
		}
		return false, err
	}
	_ = resp.Body.Close()
	return true, nil
}

// Exist checks whether an object exists.
func (s *S3Storage) Exist(key string) (bool, error) {
	object, err := s.objectKey(key)
	if err != nil {
		return false, err
	}
	resp, err := s.do(signedRequestOptions{Method: http.MethodHead, ObjectKey: object})
	if err != nil {
		if isS3NotFound(err) {
			return false, nil
		}
		return false, err
	}
	_ = resp.Body.Close()
	return true, nil
}

func isS3NotFound(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "HTTP 404") || strings.Contains(msg, "NoSuchKey") || strings.Contains(msg, "NotFound")
}

type s3ListContents struct {
	Key  string `xml:"Key"`
	Size *int64 `xml:"Size"`
}

type s3ListResult struct {
	Contents    []s3ListContents `xml:"Contents"`
	IsTruncated bool             `xml:"IsTruncated"`
	NextToken   string           `xml:"NextContinuationToken"`
}

// List enumerates objects, following continuation tokens.
func (s *S3Storage) List(prefix string) ([]StorageObject, error) {
	fullPrefix := strings.Join(nonEmpty(s.Prefix, strings.Trim(prefix, "/")), "/")
	var entries []StorageObject
	token := ""
	for {
		query := url.Values{"list-type": {"2"}}
		if fullPrefix != "" {
			query.Set("prefix", fullPrefix)
		}
		if token != "" {
			query.Set("continuation-token", token)
		}
		resp, err := s.do(signedRequestOptions{
			Method:    http.MethodGet,
			ObjectKey: "",
			Query:     query,
		})
		if err != nil {
			return nil, err
		}
		raw, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		var parsed s3ListResult
		if err := xml.Unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
		for _, item := range parsed.Contents {
			obj := StorageObject{Key: s.stripPrefix(item.Key)}
			if item.Size != nil {
				obj.Size = *item.Size
				obj.SizeKnown = true
			}
			entries = append(entries, obj)
		}
		if !parsed.IsTruncated || parsed.NextToken == "" {
			break
		}
		token = parsed.NextToken
	}
	if entries == nil {
		entries = []StorageObject{}
	}
	return entries, nil
}

func nonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// URL returns a permanent public URL when configured, otherwise a presigned
// GET URL.
func (s *S3Storage) URL(key string, expiresIn ...int) (string, error) {
	object, err := s.objectKey(key)
	if err != nil {
		return "", err
	}
	if s.PublicBaseURL != "" {
		return s.PublicBaseURL + "/" + object, nil
	}
	expires := s.ExpiresIn
	if len(expiresIn) > 0 && expiresIn[0] > 0 {
		expires = expiresIn[0]
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	scope := date + "/" + s.Region + "/s3/aws4_request"
	parsed, err := url.Parse(s.requestURL(object, nil))
	if err != nil {
		return "", err
	}
	query := url.Values{
		"X-Amz-Algorithm":     {"AWS4-HMAC-SHA256"},
		"X-Amz-Credential":    {s.AccessKey + "/" + scope},
		"X-Amz-Date":          {amzDate},
		"X-Amz-Expires":       {fmt.Sprint(expires)},
		"X-Amz-SignedHeaders": {"host"},
	}
	canonicalURI := parsed.EscapedPath()
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonicalRequest := strings.Join([]string{
		http.MethodGet,
		canonicalURI,
		awsEncodeQuery(query),
		"host:" + parsed.Host + "\n",
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	query.Set("X-Amz-Signature", hex.EncodeToString(hmacSHA256(s.signingKey(date), stringToSign)))
	parsed.RawQuery = awsEncodeQuery(query)
	return parsed.String(), nil
}

// PublicDir returns "" because S3 is not backed by a local directory.
func (s *S3Storage) PublicDir() string { return "" }

// PublicURL returns "" because files are served by the object store/CDN.
func (s *S3Storage) PublicURL() string { return "" }
