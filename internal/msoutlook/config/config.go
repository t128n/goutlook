package config

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const ConfigVersion = 1

type Config struct {
	Version   int  `json:"version"`
	AllowSend bool `json:"allow_send"`
}

var DefaultConfig = Config{Version: ConfigVersion, AllowSend: false}

type ConfigError struct {
	Message string
	Hint    string
}

func (e *ConfigError) Error() string { return e.Message }

func newConfigError(message string, hint ...string) *ConfigError {
	e := &ConfigError{Message: message}
	if len(hint) > 0 {
		e.Hint = hint[0]
	}
	return e
}

func asObject(value any) (map[string]any, error) {
	switch v := value.(type) {
	case map[string]any:
		return v, nil
	case Config:
		return map[string]any{"version": v.Version, "allow_send": v.AllowSend}, nil
	case *Config:
		return map[string]any{"version": v.Version, "allow_send": v.AllowSend}, nil
	default:
		return nil, newConfigError("config must be a JSON object")
	}
}

func convertVersion(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
		return 0, false
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i), true
		}
		return 0, false
	default:
		return 0, false
	}
}

func validateBool(raw map[string]any, key string, fallback bool) (bool, error) {
	value, exists := raw[key]
	if !exists {
		return fallback, nil
	}
	b, ok := value.(bool)
	if !ok {
		return false, newConfigError(fmt.Sprintf("config.%s must be true or false", key))
	}
	return b, nil
}

func jsValueString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case json.Number:
		return x.String()
	default:
		return fmt.Sprint(x)
	}
}

func ValidateConfig(input any) (Config, error) {
	raw, err := asObject(input)
	if err != nil {
		return Config{}, err
	}
	version := ConfigVersion
	if v, ok := raw["version"]; ok {
		if parsed, ok := convertVersion(v); ok {
			version = parsed
		} else {
			return Config{}, newConfigError(fmt.Sprintf("unsupported config version %s", jsValueString(v)), "Update msoutlook-mcp or run setup again.")
		}
	}
	if version != ConfigVersion {
		return Config{}, newConfigError(fmt.Sprintf("unsupported config version %d", version), "Update msoutlook-mcp or run setup again.")
	}
	allowSend, err := validateBool(raw, "allow_send", DefaultConfig.AllowSend)
	if err != nil {
		return Config{}, err
	}
	return Config{Version: ConfigVersion, AllowSend: allowSend}, nil
}

func LoadConfig(paths AppPaths) (Config, error) {
	data, err := os.ReadFile(paths.ConfigFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if saveErr := SaveConfig(paths, DefaultConfig); saveErr != nil {
				return Config{}, saveErr
			}
			return DefaultConfig, nil
		}
		return Config{}, newConfigError(fmt.Sprintf("failed to read config at %s: %v", paths.ConfigFile, err))
	}
	var parsed any
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return Config{}, newConfigError(fmt.Sprintf("config is not valid JSON: %v", err))
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			err = errors.New("unexpected trailing JSON value")
		}
		return Config{}, newConfigError(fmt.Sprintf("config is not valid JSON: %v", err))
	}
	return ValidateConfig(parsed)
}

func SaveConfig(paths AppPaths, cfg Config) error {
	if err := EnsurePrivateDir(paths.ConfigDir); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return WritePrivateFile(paths.ConfigFile, string(data)+"\n")
}

func HasConfig(paths AppPaths) bool {
	_, err := os.Stat(paths.ConfigFile)
	return err == nil
}

func GenerateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func WriteToken(paths AppPaths) (string, error) {
	token, err := GenerateToken()
	if err != nil {
		return "", err
	}
	if err := EnsurePrivateDir(paths.ConfigDir); err != nil {
		return "", err
	}
	if err := WritePrivateFile(paths.TokenFile, token+"\n"); err != nil {
		return "", err
	}
	return token, nil
}

func ReadToken(paths AppPaths) (string, error) {
	data, err := os.ReadFile(paths.TokenFile)
	if err != nil {
		return "", newConfigError(fmt.Sprintf("no access token at %s", paths.TokenFile), "Run msoutlook-mcp setup first.")
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return "", newConfigError(fmt.Sprintf("access token at %s is empty", paths.TokenFile), "Run msoutlook-mcp setup --force.")
	}
	return text, nil
}

func TokenExists(paths AppPaths) bool {
	data, err := os.ReadFile(paths.TokenFile)
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(data)) != ""
}

func PurgeConfigAndState(paths AppPaths) {
	_ = os.Remove(paths.ConfigFile)
	_ = os.Remove(paths.TokenFile)
	_ = os.Remove(paths.StateFile)
	_ = os.Remove(paths.EventsFile)
}
