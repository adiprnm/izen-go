package izengo

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// LocalStorage stores files under a directory on disk.
type LocalStorage struct {
	Path    string
	URLBase string
}

// NewLocalStorage builds a local storage service from settings.
func NewLocalStorage(settings map[string]any, root string) *LocalStorage {
	p := stringSetting(settings, "path", DefaultStoragePath)
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	p = filepath.Clean(p)
	u := normalizeStorageURL(stringSetting(settings, "url", DefaultStorageURL))
	return &LocalStorage{Path: p, URLBase: u}
}

func normalizeStorageURL(raw string) string {
	u := strings.TrimRight(raw, "/")
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return u
	}
	return "/" + strings.TrimLeft(u, "/")
}

func (s *LocalStorage) absolute(key string) (string, error) {
	norm, err := StorageKeyNormalize(key)
	if err != nil {
		return "", err
	}
	full := filepath.Clean(filepath.Join(s.Path, filepath.FromSlash(norm)))
	rel, err := filepath.Rel(s.Path, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", &StorageError{Message: "storage key escapes the storage root"}
	}
	return full, nil
}

// Store writes upload to disk and returns its key.
func (s *LocalStorage) Store(upload any, key string) (string, error) {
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
	dest, err := s.absolute(norm)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	src, err := u.Open()
	if err != nil {
		return "", err
	}
	defer func() { _ = src.Close() }()
	out, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	if _, err := out.ReadFrom(src); err != nil {
		_ = out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	return norm, nil
}

// Read returns the stored file bytes.
func (s *LocalStorage) Read(key string) ([]byte, error) {
	full, err := s.absolute(key)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(full)
}

// Delete removes a stored file; returns false when it was already gone.
func (s *LocalStorage) Delete(key string) (bool, error) {
	full, err := s.absolute(key)
	if err != nil {
		return false, err
	}
	if err := os.Remove(full); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Exist reports whether the file exists.
func (s *LocalStorage) Exist(key string) (bool, error) {
	full, err := s.absolute(key)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return false, nil
	}
	return true, nil
}

// List walks the storage directory sorted by key.
func (s *LocalStorage) List(prefix string) ([]StorageObject, error) {
	if info, err := os.Stat(s.Path); err != nil || !info.IsDir() {
		return []StorageObject{}, nil
	}
	var out []StorageObject
	err := filepath.WalkDir(s.Path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(s.Path, p)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(rel)
		if prefix != "" && !strings.HasPrefix(key, prefix) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, StorageObject{Key: key, Size: info.Size(), SizeKnown: true})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// URL returns the public path for a key.
func (s *LocalStorage) URL(key string, _ ...int) (string, error) {
	norm, err := StorageKeyNormalize(key)
	if err != nil {
		return "", err
	}
	return s.URLBase + "/" + norm, nil
}

// PublicDir returns the served directory.
func (s *LocalStorage) PublicDir() string { return s.Path }

// PublicURL returns the URL prefix when the service is served by the app.
func (s *LocalStorage) PublicURL() string {
	if strings.HasPrefix(s.URLBase, "/") {
		return s.URLBase
	}
	return ""
}
