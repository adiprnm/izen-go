package izengo

import (
	"bytes"
	"mime/multipart"
	"path/filepath"
	"strings"
)

var (
	imageTypes      = []string{"image/jpeg", "image/png", "image/webp"}
	imageExtensions = []string{"jpg", "jpeg", "png", "webp"}
)

const MaxImageBytes = 5 * 1024 * 1024

// StorageImageError validates an upload as an image (extension, MIME type,
// magic bytes, 5 MB cap). It returns nil when acceptable, or a readable reason.
func StorageImageError(upload any) any {
	u, ok := uploadForValidation(upload)
	if !ok {
		return "Berkas tidak dikenali."
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(u.filename())), ".")
	if !inStringList(imageExtensions, ext) {
		return "Format gambar harus JPG, PNG, atau WEBP."
	}
	ct := strings.ToLower(strings.TrimSpace(u.contentType()))
	if ct != "" && ct != "application/octet-stream" && !inStringList(imageTypes, ct) {
		return "Tipe berkas tidak didukung."
	}
	if size := u.size(); size > MaxImageBytes {
		return "Ukuran gambar maksimal 5 MB."
	}
	if !imageSignature(u) {
		return "Isi berkas bukan gambar yang valid."
	}
	return nil
}

// StorageImageOK reports whether upload is an acceptable image.
func StorageImageOK(upload any) bool { return StorageImageError(upload) == nil }

func uploadForValidation(upload any) (*Upload, bool) {
	switch upload.(type) {
	case *Upload, *multipart.FileHeader:
	default:
		return nil, false
	}
	u, err := normalizeUpload(upload)
	if err != nil {
		return nil, false
	}
	return u, true
}

func imageSignature(u *Upload) bool {
	head, err := u.head(16)
	if err != nil || len(head) == 0 {
		return false
	}
	if bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}) || bytes.HasPrefix(head, []byte{0x89, 'P', 'N', 'G'}) {
		return true
	}
	if len(head) >= 12 && string(head[0:4]) == "RIFF" && string(head[8:12]) == "WEBP" {
		return true
	}
	return false
}
