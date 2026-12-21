package izengo

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
)

// Upload is the transport-neutral shape of an uploaded file.
type Upload struct {
	Filename    string
	ContentType string
	Size        int64
	Data        []byte
	path        string
	header      *multipart.FileHeader
}

// NewUpload buffers r into an Upload.
func NewUpload(filename, contentType string, r io.Reader) (*Upload, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return &Upload{Filename: filename, ContentType: contentType, Size: int64(len(data)), Data: data}, nil
}

// UploadFromBytes builds an in-memory upload.
func UploadFromBytes(filename string, data []byte) *Upload {
	return &Upload{Filename: filename, Size: int64(len(data)), Data: data}
}

// UploadFromPath builds an upload backed by a file on disk.
func UploadFromPath(path string) (*Upload, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, &StorageError{Message: "no such file: " + path}
	}
	return &Upload{Filename: filepath.Base(path), Size: info.Size(), path: path}, nil
}

// UploadFromFileHeader wraps a net/http multipart file.
func UploadFromFileHeader(header *multipart.FileHeader) *Upload {
	if header == nil {
		return nil
	}
	return &Upload{
		Filename:    header.Filename,
		ContentType: header.Header.Get("Content-Type"),
		Size:        header.Size,
		header:      header,
	}
}

// Open opens the upload content for reading.
func (u *Upload) Open() (io.ReadCloser, error) {
	if u == nil {
		return nil, &StorageError{Message: "cannot read an upload from <nil>"}
	}
	if u.header != nil {
		return u.header.Open()
	}
	if u.path != "" {
		return os.Open(u.path)
	}
	return io.NopCloser(bytes.NewReader(u.Data)), nil
}

// Bytes returns the upload content in memory.
func (u *Upload) Bytes() ([]byte, error) {
	if u == nil {
		return nil, &StorageError{Message: "cannot read an upload from <nil>"}
	}
	if u.Data != nil || (u.path == "" && u.header == nil) {
		return append([]byte(nil), u.Data...), nil
	}
	if u.path != "" {
		return os.ReadFile(u.path)
	}
	f, err := u.header.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(f)
}

func (u *Upload) head(n int) ([]byte, error) {
	if u == nil {
		return nil, nil
	}
	if u.Data != nil || (u.path == "" && u.header == nil) {
		if len(u.Data) < n {
			return u.Data, nil
		}
		return u.Data[:n], nil
	}
	f, err := u.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, n)
	m, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	return buf[:m], nil
}

func (u *Upload) size() int64 {
	if u == nil {
		return 0
	}
	if u.Size > 0 || u.Data != nil {
		return u.Size
	}
	if u.path != "" {
		if info, err := os.Stat(u.path); err == nil {
			return info.Size()
		}
	}
	if u.header != nil {
		return u.header.Size
	}
	return 0
}

func (u *Upload) filename() string {
	if u == nil {
		return ""
	}
	return cleanUploadName(u.Filename)
}

func (u *Upload) contentType() string {
	if u == nil {
		return ""
	}
	return u.ContentType
}

func cleanUploadName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if idx := strings.LastIndex(name, "/"); idx >= 0 {
		return name[idx+1:]
	}
	return name
}

// normalizeUpload accepts *Upload, *multipart.FileHeader, a path string, a
// []byte, or a map with filename/tempfile/type keys.
func normalizeUpload(value any) (*Upload, error) {
	switch v := value.(type) {
	case *Upload:
		if v == nil {
			return nil, &StorageError{Message: "cannot read an upload from <nil>"}
		}
		return v, nil
	case *multipart.FileHeader:
		if v == nil {
			return nil, &StorageError{Message: "cannot read an upload from <nil>"}
		}
		return UploadFromFileHeader(v), nil
	case string:
		return UploadFromPath(v)
	case []byte:
		return UploadFromBytes("", v), nil
	case map[string]any:
		path, _ := v["tempfile"].(string)
		if path == "" {
			path, _ = v["path"].(string)
		}
		if path == "" {
			return nil, &StorageError{Message: "upload hash is missing :tempfile"}
		}
		u, err := UploadFromPath(path)
		if err != nil {
			return nil, &StorageError{Message: err.Error()}
		}
		if name, ok := v["filename"].(string); ok && name != "" {
			u.Filename = name
		}
		if ct, ok := v["type"].(string); ok && ct != "" {
			u.ContentType = ct
		} else if ct, ok := v["content_type"].(string); ok && ct != "" {
			u.ContentType = ct
		}
		return u, nil
	default:
		return nil, &StorageError{Message: "cannot read an upload from value"}
	}
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}
