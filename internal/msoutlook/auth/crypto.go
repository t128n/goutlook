package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/user"
	"sync"

	"golang.org/x/crypto/scrypt"
	"goutlook/internal/msoutlook/constants"
)

type EncryptedData struct {
	Iv      string `json:"iv"`
	Content string `json:"content"`
	Tag     string `json:"tag"`
	Version int    `json:"version"`
}

var (
	cachedKey []byte
	keyOnce   sync.Once
	keyErr    error
)

func machineID() string {
	hostname, _ := os.Hostname()
	username := ""
	if u, err := user.Current(); err == nil {
		username = u.Username
	}
	if username == "" {
		username = os.Getenv("USER")
		if username == "" {
			username = os.Getenv("USERNAME")
		}
	}
	return hostname + ":" + username
}

func deriveKeyForMachineID(id string) ([]byte, error) {
	return scrypt.Key([]byte(id), []byte(constants.CredentialSalt), 16384, 8, 1, 32)
}

func deriveKey() ([]byte, error) {
	keyOnce.Do(func() {
		cachedKey, keyErr = deriveKeyForMachineID(machineID())
	})
	return cachedKey, keyErr
}

func Encrypt(plaintext string) (EncryptedData, error) {
	key, err := deriveKey()
	if err != nil {
		return EncryptedData{}, err
	}
	iv := make([]byte, 16)
	if _, err := rand.Read(iv); err != nil {
		return EncryptedData{}, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return EncryptedData{}, err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, len(iv))
	if err != nil {
		return EncryptedData{}, err
	}
	sealed := gcm.Seal(nil, iv, []byte(plaintext), nil)
	tagLen := gcm.Overhead()
	ciphertext := sealed[:len(sealed)-tagLen]
	tag := sealed[len(sealed)-tagLen:]
	return EncryptedData{
		Iv:      hex.EncodeToString(iv),
		Content: hex.EncodeToString(ciphertext),
		Tag:     hex.EncodeToString(tag),
		Version: 1,
	}, nil
}

func Decrypt(data EncryptedData) (string, error) {
	if data.Version != 1 {
		return "", fmt.Errorf("Unsupported encryption version: %d", data.Version)
	}
	key, err := deriveKey()
	if err != nil {
		return "", err
	}
	return decryptWithKey(data, key)
}

func decryptWithKey(data EncryptedData, key []byte) (string, error) {
	iv, err := hex.DecodeString(data.Iv)
	if err != nil {
		return "", err
	}
	tag, err := hex.DecodeString(data.Tag)
	if err != nil {
		return "", err
	}
	content, err := hex.DecodeString(data.Content)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, len(iv))
	if err != nil {
		return "", err
	}
	combined := append(append([]byte{}, content...), tag...)
	plain, err := gcm.Open(nil, iv, combined, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
