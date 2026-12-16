package auth

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"goutlook/internal/msoutlook/config"
	"goutlook/internal/msoutlook/constants"
	"goutlook/internal/msoutlook/utils"
)

type Cookie map[string]any

type LocalStorageItem struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Origin struct {
	Origin       string             `json:"origin"`
	LocalStorage []LocalStorageItem `json:"localStorage"`
}

type SessionState struct {
	BrowserProfile string   `json:"browserProfile,omitempty"`
	Cookies        []Cookie `json:"cookies"`
	Origins        []Origin `json:"origins"`
}

type TokenCache struct {
	GraphToken           string `json:"graphToken,omitempty"`
	GraphTokenExpiry     int64  `json:"graphTokenExpiry,omitempty"`
	SubstrateToken       string `json:"substrateToken,omitempty"`
	SubstrateTokenExpiry int64  `json:"substrateTokenExpiry,omitempty"`
	ExtractedAt          int64  `json:"extractedAt,omitempty"`
}

func sessionStatePath() string {
	return filepath.Join(config.DefaultPaths().StateDir, "session-state.json")
}
func tokenCachePath() string {
	return filepath.Join(config.DefaultPaths().StateDir, "token-cache.json")
}

func EnsureConfigDir() error {
	return config.EnsurePrivateDir(config.DefaultPaths().StateDir)
}

func writeSecure(filePath string, data any) error {
	jsonText, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	encrypted, err := Encrypt(string(jsonText))
	if err != nil {
		return err
	}
	encryptedJSON, err := json.MarshalIndent(encrypted, "", "  ")
	if err != nil {
		return err
	}
	if err := EnsureConfigDir(); err != nil {
		return err
	}
	if err := os.WriteFile(filePath, encryptedJSON, 0o600); err != nil {
		return err
	}
	_ = os.Chmod(filePath, 0o600)
	return nil
}

func readSecure(filePath string) ([]byte, bool) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false
		}
		utils.Error("session-store", fmt.Sprintf("Failed to read %s: %v", filePath, err))
		return nil, false
	}
	var encrypted EncryptedData
	if err := json.Unmarshal(data, &encrypted); err != nil {
		utils.Error("session-store", fmt.Sprintf("Failed to read %s: %v", filePath, err))
		return nil, false
	}
	plain, err := Decrypt(encrypted)
	if err != nil {
		utils.Error("session-store", fmt.Sprintf("Failed to read %s: %v", filePath, err))
		return nil, false
	}
	return []byte(plain), true
}

func HasSessionState() bool {
	_, err := os.Stat(sessionStatePath())
	return err == nil
}

func ReadSessionState() *SessionState {
	raw, ok := readSecure(sessionStatePath())
	if !ok {
		return nil
	}
	var state SessionState
	if err := json.Unmarshal(raw, &state); err != nil {
		utils.Error("session-store", fmt.Sprintf("Failed to read %s: %v", sessionStatePath(), err))
		return nil
	}
	DecryptStorageState(&state)
	return &state
}

func WriteSessionState(state *SessionState) error {
	if err := EnsureConfigDir(); err != nil {
		return err
	}
	return writeSecure(sessionStatePath(), state)
}

func ClearSessionState() {
	_ = os.Remove(sessionStatePath())
}

func ClearAllLocalData() {
	_ = os.RemoveAll(config.DefaultPaths().StateDir)
}

var tokenCacheMu sync.Mutex
var inMemoryTokenCache *TokenCache

func ClearTokenCache() {
	tokenCacheMu.Lock()
	inMemoryTokenCache = nil
	tokenCacheMu.Unlock()
	_ = os.Remove(tokenCachePath())
}

func ReadTokenCache() *TokenCache {
	tokenCacheMu.Lock()
	if inMemoryTokenCache != nil {
		cached := *inMemoryTokenCache
		tokenCacheMu.Unlock()
		return &cached
	}
	tokenCacheMu.Unlock()

	raw, ok := readSecure(tokenCachePath())
	if !ok {
		return nil
	}
	var cache TokenCache
	if err := json.Unmarshal(raw, &cache); err != nil {
		utils.Error("session-store", fmt.Sprintf("Failed to read %s: %v", tokenCachePath(), err))
		return nil
	}
	tokenCacheMu.Lock()
	inMemoryTokenCache = &cache
	cached := cache
	tokenCacheMu.Unlock()
	return &cached
}

func WriteTokenCache(cache TokenCache) {
	tokenCacheMu.Lock()
	copyCache := cache
	inMemoryTokenCache = &copyCache
	tokenCacheMu.Unlock()
	_ = EnsureConfigDir()
	_ = writeSecure(tokenCachePath(), cache)
}

func GetOutlookOrigin(state *SessionState) string {
	s := state
	if s == nil {
		s = ReadSessionState()
	}
	if s != nil {
		for _, host := range constants.OutlookHosts {
			origin := "https://" + host
			for _, o := range s.Origins {
				if o.Origin == origin {
					return origin
				}
			}
		}
	}
	return "https://outlook.cloud.microsoft"
}
