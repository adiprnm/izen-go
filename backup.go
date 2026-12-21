package izengo

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// BackupResult holds the written backup paths and stamp.
type BackupResult struct {
	Stamp    string
	Database string
	Uploads  string
}

// BackupDefaultDir is <root>/storage/backups.
func BackupDefaultDir() string {
	return filepath.Join(Root(), "storage", "backups")
}

// BackupRun snapshots the SQLite database with VACUUM INTO and uploads as a
// .tar.gz into dir (default storage/backups).
func BackupRun(dir string, now ...time.Time) (BackupResult, error) {
	if dir == "" {
		dir = BackupDefaultDir()
	}
	ref := time.Now().UTC()
	if len(now) > 0 {
		ref = now[0].UTC()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return BackupResult{}, err
	}
	stamp := ref.Format("20060102-150405")
	dbPath := filepath.Join(dir, "database-"+stamp+".sqlite3")
	uploadsPath := filepath.Join(dir, "uploads-"+stamp+".tar.gz")

	if err := backupDatabase(dbPath); err != nil {
		return BackupResult{}, err
	}
	if err := backupUploads(uploadsPath); err != nil {
		return BackupResult{}, err
	}
	return BackupResult{Stamp: stamp, Database: dbPath, Uploads: uploadsPath}, nil
}

func backupDatabase(path string) error {
	_ = os.Remove(path)
	quoted := "'" + strings.ReplaceAll(path, "'", "''") + "'"
	_, err := DB().Exec("VACUUM INTO " + quoted)
	return err
}

func backupUploads(path string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)

	dir := StoragePublicDir()
	if dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			if err := writeLocalUploads(tw, dir); err != nil {
				return err
			}
		}
	} else {
		objects, err := StorageList("")
		if err != nil {
			return err
		}
		sort.Slice(objects, func(i, j int) bool { return objects[i].Key < objects[j].Key })
		for _, obj := range objects {
			data, err := StorageRead(obj.Key)
			if err != nil {
				return err
			}
			hdr := &tar.Header{Name: obj.Key, Mode: 0o644, Size: int64(len(data)), ModTime: time.Now()}
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			if _, err := tw.Write(data); err != nil {
				return err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	return nil
}

func writeLocalUploads(tw *tar.Writer, dir string) error {
	var paths []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == dir {
			return nil
		}
		paths = append(paths, p)
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(paths)
	for _, p := range paths {
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(rel)
		info, err := os.Stat(p)
		if err != nil {
			return err
		}
		if info.IsDir() {
			hdr := &tar.Header{Name: key + "/", Mode: int64(info.Mode().Perm()), Typeflag: tar.TypeDir, ModTime: info.ModTime()}
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		hdr := &tar.Header{Name: key, Mode: int64(info.Mode().Perm()), Size: info.Size(), ModTime: info.ModTime()}
		if err := tw.WriteHeader(hdr); err != nil {
			_ = f.Close()
			return err
		}
		if _, err := io.Copy(tw, f); err != nil {
			_ = f.Close()
			return err
		}
		_ = f.Close()
	}
	return nil
}

var _ = fmt.Sprintf
