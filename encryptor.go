package izengo

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

const encryptorPBKDF2Iterations = 20000

type encryptedPayload struct {
	CT   string `json:"ct"`
	IV   string `json:"iv"`
	Tag  string `json:"tag"`
	Salt string `json:"salt,omitempty"`
}

// Encrypt encrypts plaintext with AES-256-GCM, deriving the key from
// APP_ENCRYPTION_KEY via PBKDF2-HMAC-SHA256 and a fresh salt.
func Encrypt(plaintext string) (string, error) {
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", err
	}
	key, err := deriveKey(salt)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	iv := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, iv, []byte(plaintext), nil)
	ct, tag := sealed[:len(sealed)-gcm.Overhead()], sealed[len(sealed)-gcm.Overhead():]

	payload := encryptedPayload{
		CT:   base64.StdEncoding.EncodeToString(ct),
		IV:   base64.StdEncoding.EncodeToString(iv),
		Tag:  base64.StdEncoding.EncodeToString(tag),
		Salt: base64.StdEncoding.EncodeToString(salt),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func deriveKey(salt []byte) ([]byte, error) {
	master, ok := os.LookupEnv("APP_ENCRYPTION_KEY")
	if !ok || master == "" {
		return nil, errors.New("Set APP_ENCRYPTION_KEY in environment")
	}
	if salt != nil {
		return pbkdf2.Key(sha256.New, master, salt, encryptorPBKDF2Iterations, 32)
	}
	sum := sha256.Sum256([]byte(master))
	return sum[:], nil
}

// Decrypt decrypts a payload produced by Encrypt. Legacy payloads without a
// salt still decrypt with a warning (re-save the secret to upgrade).
func Decrypt(payload string) (string, error) {
	var data encryptedPayload
	if err := json.Unmarshal([]byte(payload), &data); err != nil {
		return "", err
	}
	var salt []byte
	if data.Salt != "" {
		s, err := base64.StdEncoding.DecodeString(data.Salt)
		if err != nil {
			return "", err
		}
		salt = s
	} else {
		_, _ = fmt.Fprintln(os.Stderr, "[Encryptor] legacy no-salt payload — re-save this secret to upgrade key derivation")
	}
	key, err := deriveKey(salt)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	ct, err := base64.StdEncoding.DecodeString(data.CT)
	if err != nil {
		return "", err
	}
	iv, err := base64.StdEncoding.DecodeString(data.IV)
	if err != nil {
		return "", err
	}
	tag, err := base64.StdEncoding.DecodeString(data.Tag)
	if err != nil {
		return "", err
	}
	if len(iv) != gcm.NonceSize() {
		return "", errors.New("invalid nonce size")
	}
	sealed := append(append([]byte{}, ct...), tag...)
	plain, err := gcm.Open(nil, iv, sealed, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
