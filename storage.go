package izengo

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// StorageError is returned for storage configuration and key errors.
type StorageError struct{ Message string }

func (e *StorageError) Error() string { return e.Message }

const (
	DefaultStoragePath = "storage/uploads"
	DefaultStorageURL  = "/uploads"
)

var storageKeyExtRe = regexp.MustCompile(`\A\.[a-z0-9]{1,8}\z`)

// StorageObject is one entry returned by StorageList.
type StorageObject struct {
	Key       string
	Size      int64
	SizeKnown bool
}

// StorageService is the interface every storage backend implements.
type StorageService interface {
	Store(upload any, key string) (string, error)
	Read(key string) ([]byte, error)
	Delete(key string) (bool, error)
	Exist(key string) (bool, error)
	List(prefix string) ([]StorageObject, error)
	URL(key string, expiresIn ...int) (string, error)
	PublicDir() string
	PublicURL() string
}

var (
	storageMu      sync.Mutex
	storageSvc     StorageService
	storageCfg     map[string]any
	storageCfgLoad bool
)

// StorageReset drops the memoized config and service.
func StorageReset() {
	storageMu.Lock()
	defer storageMu.Unlock()
	storageSvc = nil
	storageCfg = nil
	storageCfgLoad = false
}

// StorageEnv returns APP_ENV or "development".
func StorageEnv() string { return Env("APP_ENV", "development") }

// StorageConfigPath finds config/storage.yml or .yaml, or "" when absent.
func StorageConfigPath() string {
	candidates := []string{
		filepath.Join(Root(), "config", "storage.yml"),
		filepath.Join(Root(), "config", "storage.yaml"),
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

// StorageConfig returns the active environment's storage settings.
func StorageConfig() (map[string]any, error) {
	storageMu.Lock()
	defer storageMu.Unlock()
	return storageConfigLocked()
}

func storageConfigLocked() (map[string]any, error) {
	if storageCfgLoad && storageCfg != nil {
		return storageCfg, nil
	}
	cfgPath := StorageConfigPath()
	if cfgPath == "" {
		storageCfg = map[string]any{
			"service": "local",
			"path":    DefaultStoragePath,
			"url":     DefaultStorageURL,
		}
		storageCfgLoad = true
		return storageCfg, nil
	}
	parsed, err := LoadYAML(cfgPath)
	if err != nil {
		return nil, &StorageError{Message: err.Error()}
	}
	current, ok := parsed[StorageEnv()].(map[string]any)
	if !ok {
		current, ok = parsed["default"].(map[string]any)
	}
	if !ok {
		current = map[string]any{
			"service": "local",
			"path":    DefaultStoragePath,
			"url":     DefaultStorageURL,
		}
	}
	storageCfg = current
	storageCfgLoad = true
	return storageCfg, nil
}

// StorageServiceInstance returns the active service, building it lazily.
func StorageServiceInstance() (StorageService, error) {
	storageMu.Lock()
	defer storageMu.Unlock()
	if storageSvc != nil {
		return storageSvc, nil
	}
	settings, err := storageConfigLocked()
	if err != nil {
		return nil, err
	}
	name := stringSetting(settings, "service", "local")
	switch name {
	case "local":
		storageSvc = NewLocalStorage(settings, Root())
	case "s3", "s3_compatible":
		svc, err := NewS3Storage(settings, Root())
		if err != nil {
			return nil, err
		}
		storageSvc = svc
	default:
		return nil, &StorageError{Message: fmt.Sprintf("unknown storage service %q (known: local, s3, s3_compatible)", name)}
	}
	return storageSvc, nil
}

func stringSetting(settings map[string]any, key, fallback string) string {
	if v, ok := settings[key]; ok && v != nil {
		s := fmt.Sprint(v)
		if s != "" {
			return s
		}
	}
	return fallback
}

// StorageKeyGenerate makes a date-sharded random key preserving a safe extension.
func StorageKeyGenerate(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if !storageKeyExtRe.MatchString(ext) {
		ext = ""
	}
	return time.Now().UTC().Format("2006/01") + "/" + randomHex(16) + ext
}

// StorageKeyNormalize validates and normalizes a storage key.
func StorageKeyNormalize(key string) (string, error) {
	key = strings.TrimLeft(strings.ReplaceAll(key, "\\", "/"), "/")
	if key == "" {
		return "", &StorageError{Message: fmt.Sprintf("invalid storage key %q", key)}
	}
	parts := strings.Split(key, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", &StorageError{Message: fmt.Sprintf("invalid storage key %q", key)}
		}
	}
	return path.Clean(key), nil
}

// StorageStore writes upload and returns its key. Pass a non-empty key to
// choose the path yourself.
func StorageStore(upload any, key ...string) (string, error) {
	svc, err := StorageServiceInstance()
	if err != nil {
		return "", err
	}
	chosen := ""
	if len(key) > 0 {
		chosen = key[0]
	}
	return svc.Store(upload, chosen)
}

// StorageRead reads a stored file.
func StorageRead(key string) ([]byte, error) {
	svc, err := StorageServiceInstance()
	if err != nil {
		return nil, err
	}
	return svc.Read(key)
}

// StorageDelete deletes a stored file; returns false when already gone.
func StorageDelete(key string) (bool, error) {
	svc, err := StorageServiceInstance()
	if err != nil {
		return false, err
	}
	return svc.Delete(key)
}

// StorageExist reports whether a stored file exists.
func StorageExist(key string) (bool, error) {
	svc, err := StorageServiceInstance()
	if err != nil {
		return false, err
	}
	return svc.Exist(key)
}

// StorageURL returns the public URL for a stored key.
func StorageURL(key string, expiresIn ...int) (string, error) {
	svc, err := StorageServiceInstance()
	if err != nil {
		return "", err
	}
	return svc.URL(key, expiresIn...)
}

// StorageList enumerates stored keys, optionally under prefix.
func StorageList(prefix string) ([]StorageObject, error) {
	svc, err := StorageServiceInstance()
	if err != nil {
		return nil, err
	}
	return svc.List(prefix)
}

// StoragePublicDir returns the directory served locally, or "".
func StoragePublicDir() string {
	svc, err := StorageServiceInstance()
	if err != nil || svc == nil {
		return ""
	}
	return svc.PublicDir()
}

// StoragePublicURL returns the URL prefix served by the app, or "".
func StoragePublicURL() string {
	svc, err := StorageServiceInstance()
	if err != nil || svc == nil {
		return ""
	}
	return svc.PublicURL()
}
