package izengo

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLocalStorageCRUD(t *testing.T) {
	root := setupTestRoot(t)
	key, err := StorageStore(UploadFromBytes("photo.PNG", []byte("data")))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^\d{4}/\d{2}/[0-9a-f]{32}\.png$`).MatchString(key) {
		t.Fatalf("generated key = %q", key)
	}
	raw, err := StorageRead(key)
	if err != nil || string(raw) != "data" {
		t.Fatalf("read = %q %v", raw, err)
	}
	if ok, _ := StorageExist(key); !ok {
		t.Fatal("exist should be true")
	}
	url, err := StorageURL(key)
	if err != nil || url != "/uploads/"+key {
		t.Fatalf("url = %q %v", url, err)
	}
	objects, err := StorageList("")
	if err != nil || len(objects) != 1 || objects[0].Key != key || objects[0].Size != 4 {
		t.Fatalf("list = %#v %v", objects, err)
	}
	if filtered, _ := StorageList("1999/"); len(filtered) != 0 {
		t.Fatalf("prefix list = %#v", filtered)
	}
	if _, err := os.Stat(filepath.Join(root, "storage", "uploads", filepath.FromSlash(key))); err != nil {
		t.Fatalf("file not on disk: %v", err)
	}
	custom, err := StorageStore(UploadFromBytes("x.txt", []byte("hi")), "avatars/1.txt")
	if err != nil || custom != "avatars/1.txt" {
		t.Fatalf("custom = %q %v", custom, err)
	}
	deleted, err := StorageDelete(custom)
	if err != nil || !deleted {
		t.Fatalf("delete = %v %v", deleted, err)
	}
	deleted, err = StorageDelete(custom)
	if err != nil || deleted {
		t.Fatalf("second delete = %v %v", deleted, err)
	}
	if ok, _ := StorageExist(custom); ok {
		t.Fatal("deleted key should not exist")
	}
	if _, err := StorageStore(UploadFromBytes("x", nil), "../escape.txt"); err == nil {
		t.Fatal("traversal key should be rejected")
	}
	if _, err := StorageKeyNormalize("a//b"); err == nil {
		t.Fatal("empty segment should be rejected")
	}
	if _, err := StorageKeyNormalize(""); err == nil {
		t.Fatal("empty key should be rejected")
	}
}

func TestStorageConfigAndErrors(t *testing.T) {
	root := setupTestRoot(t)
	cfg := "test:\n  service: local\n  path: storage/files\n  url: /files\n"
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "config", "storage.yml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	StorageReset()
	key, err := StorageStore(UploadFromBytes("a.txt", []byte("abc")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "storage", "files", filepath.FromSlash(key))); err != nil {
		t.Fatalf("custom path file: %v", err)
	}
	if StoragePublicURL() != "/files" || StoragePublicDir() != filepath.Join(root, "storage", "files") {
		t.Fatalf("public = %q %q", StoragePublicURL(), StoragePublicDir())
	}
	bad := "test:\n  service: bogus\n"
	if err := os.WriteFile(filepath.Join(root, "config", "storage.yml"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	StorageReset()
	if _, err := StorageStore(UploadFromBytes("a.txt", []byte("abc"))); err == nil || !strings.Contains(err.Error(), "unknown storage service") {
		t.Fatalf("expected unknown service error, got %v", err)
	}
}

func TestS3StorageWithMockServer(t *testing.T) {
	root := setupTestRoot(t)
	var mu sync.Mutex
	objects := map[string][]byte{}
	authSeen := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			authSeen = true
		}
		object := strings.TrimPrefix(r.URL.Path, "/b/")
		if r.URL.Query().Get("list-type") == "2" {
			prefix := r.URL.Query().Get("prefix")
			var b strings.Builder
			b.WriteString("<ListBucketResult>")
			for k, v := range objects {
				if strings.HasPrefix(k, prefix) {
					b.WriteString("<Contents><Key>" + k + "</Key><Size>" + itoa(len(v)) + "</Size></Contents>")
				}
			}
			b.WriteString("<IsTruncated>false</IsTruncated></ListBucketResult>")
			_, _ = w.Write([]byte(b.String()))
			return
		}
		switch r.Method {
		case http.MethodPut:
			raw, _ := io.ReadAll(r.Body)
			objects[object] = raw
			w.WriteHeader(200)
		case http.MethodGet:
			raw, ok := objects[object]
			if !ok {
				w.WriteHeader(404)
				return
			}
			_, _ = w.Write(raw)
		case http.MethodHead:
			if _, ok := objects[object]; ok {
				w.WriteHeader(200)
			} else {
				w.WriteHeader(404)
			}
		case http.MethodDelete:
			delete(objects, object)
			w.WriteHeader(204)
		}
	}))
	defer server.Close()

	svc, err := NewS3Storage(map[string]any{
		"bucket": "b", "endpoint": server.URL, "region": "auto",
		"access_key_id": "AK", "secret_access_key": "SK", "prefix": "up",
	}, root)
	if err != nil {
		t.Fatal(err)
	}
	key, err := svc.Store(UploadFromBytes("a.txt", []byte("hello")), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := objects["up/"+key]; !ok {
		t.Fatalf("object not stored under prefix: %v", objects)
	}
	if !authSeen {
		t.Fatal("request was not signed")
	}
	raw, err := svc.Read(key)
	if err != nil || string(raw) != "hello" {
		t.Fatalf("read = %q %v", raw, err)
	}
	if ok, err := svc.Exist(key); err != nil || !ok {
		t.Fatalf("exist = %v %v", ok, err)
	}
	if ok, err := svc.Exist("missing.txt"); err != nil || ok {
		t.Fatalf("exist missing = %v %v", ok, err)
	}
	listed, err := svc.List("")
	if err != nil || len(listed) != 1 || listed[0].Key != key || listed[0].Size != 5 {
		t.Fatalf("list = %#v %v", listed, err)
	}
	presigned, err := svc.URL(key, 120)
	if err != nil || !strings.Contains(presigned, "X-Amz-Signature=") || !strings.Contains(presigned, "X-Amz-Expires=120") {
		t.Fatalf("presigned = %q %v", presigned, err)
	}
	svc.PublicBaseURL = "https://cdn.example.com"
	if pub, _ := svc.URL(key); pub != "https://cdn.example.com/up/"+key {
		t.Fatalf("public url = %q", pub)
	}
	if deleted, err := svc.Delete(key); err != nil || !deleted {
		t.Fatalf("delete = %v %v", deleted, err)
	}
	if _, err := svc.Delete(key); err != nil {
		t.Fatalf("delete missing errored: %v", err)
	}
}

func TestStorageImageValidation(t *testing.T) {
	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, make([]byte, 8)...)
	valid := &Upload{Filename: "a.png", ContentType: "image/png", Data: png}
	if err := StorageImageError(valid); err != nil {
		t.Fatalf("valid image rejected: %v", err)
	}
	if !StorageImageOK(valid) {
		t.Fatal("StorageImageOK should be true")
	}
	cases := []struct {
		upload any
		want   string
	}{
		{&Upload{Filename: "a.txt", ContentType: "image/png", Data: png}, "Format gambar harus JPG, PNG, atau WEBP."},
		{&Upload{Filename: "a.png", ContentType: "application/pdf", Data: png}, "Tipe berkas tidak didukung."},
		{&Upload{Filename: "a.png", ContentType: "image/png", Data: png, Size: MaxImageBytes + 1}, "Ukuran gambar maksimal 5 MB."},
		{&Upload{Filename: "a.png", ContentType: "image/png", Data: []byte("not-image")}, "Isi berkas bukan gambar yang valid."},
		{"not-an-upload", "Berkas tidak dikenali."},
	}
	for _, c := range cases {
		if got := StorageImageError(c.upload); got != c.want {
			t.Fatalf("image error = %v, want %q", got, c.want)
		}
	}
	jpeg := &Upload{Filename: "a.jpg", ContentType: "image/jpeg", Data: []byte{0xFF, 0xD8, 0xFF, 0x00}}
	if !StorageImageOK(jpeg) {
		t.Fatal("jpeg should be accepted")
	}
	webp := &Upload{Filename: "a.webp", ContentType: "image/webp", Data: []byte("RIFFxxxxWEBPyyyy")}
	if !StorageImageOK(webp) {
		t.Fatal("webp should be accepted")
	}
}

func TestBackupRun(t *testing.T) {
	root := setupTestDB(t)
	uploads := filepath.Join(root, "storage", "uploads")
	if err := os.MkdirAll(filepath.Join(uploads, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploads, "sub", "a.txt"), []byte("upload-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	result, err := BackupRun(out, now)
	if err != nil {
		t.Fatal(err)
	}
	if result.Stamp != "20260102-030405" {
		t.Fatalf("stamp = %q", result.Stamp)
	}
	if info, err := os.Stat(result.Database); err != nil || info.Size() == 0 {
		t.Fatalf("database snapshot missing: %v", err)
	}
	if result.Uploads != filepath.Join(out, "uploads-"+result.Stamp+".tar.gz") {
		t.Fatalf("uploads path = %q", result.Uploads)
	}
	file, err := os.Open(result.Uploads)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewReader(gz)
	entries := map[string]string{}
	for {
		hdr, err := tw.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeReg {
			raw, _ := io.ReadAll(tw)
			entries[hdr.Name] = string(raw)
		}
	}
	if entries["sub/a.txt"] != "upload-data" {
		t.Fatalf("tar entries = %#v", entries)
	}
	if BackupDefaultDir() != filepath.Join(root, "storage", "backups") {
		t.Fatalf("default dir = %q", BackupDefaultDir())
	}
}
