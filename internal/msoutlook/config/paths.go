package config

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
)

const appName = "msoutlook-mcp"

type AppPaths struct {
	Home           string `json:"home"`
	ConfigDir      string `json:"configDir"`
	StateDir       string `json:"stateDir"`
	ConfigFile     string `json:"configFile"`
	TokenFile      string `json:"tokenFile"`
	StateFile      string `json:"stateFile"`
	EventsFile     string `json:"eventsFile"`
	LogDir         string `json:"logDir"`
	LogFile        string `json:"logFile"`
	InstallDir     string `json:"installDir"`
	InstalledExe   string `json:"installedExe"`
	HiddenLauncher string `json:"hiddenLauncher"`
}

// CurrentPlatform returns the Node-style platform name used on the wire/paths.
func CurrentPlatform() string {
	if runtime.GOOS == "windows" {
		return "win32"
	}
	return runtime.GOOS
}

// CurrentArch returns the Node-style arch name (x64/arm64) for diagnostics.
func CurrentArch() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x64"
	case "386":
		return "ia32"
	default:
		return runtime.GOARCH
	}
}

func envValue(env map[string]string, key string) string {
	if env != nil {
		return env[key]
	}
	return os.Getenv(key)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func userHomeDir() string {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h
	}
	if u, err := user.Current(); err == nil {
		return u.HomeDir
	}
	return ""
}

// AppPaths resolves config, state, and install paths. Nil env reads the process
// environment; an empty platform uses the current runtime platform.
func ResolveAppPaths(env map[string]string, platform string) AppPaths {
	if platform == "" {
		platform = CurrentPlatform()
	}
	if platform == "windows" {
		platform = "win32"
	}
	override := envValue(env, "MSOUTLOOK_MCP_HOME")
	homeDir := userHomeDir()

	var configDir, stateDir, home string
	if platform == "win32" {
		base := firstNonEmpty(envValue(env, "LOCALAPPDATA"), envValue(env, "APPDATA"), homeDir)
		home = firstNonEmpty(override, filepath.Join(base, appName))
		configDir = home
		stateDir = home
	} else if override != "" {
		home = override
		configDir = override
		stateDir = override
	} else {
		configBase := firstNonEmpty(envValue(env, "XDG_CONFIG_HOME"), filepath.Join(homeDir, ".config"))
		stateBase := firstNonEmpty(envValue(env, "XDG_STATE_HOME"), filepath.Join(homeDir, ".local", "state"))
		configDir = filepath.Join(configBase, appName)
		stateDir = filepath.Join(stateBase, appName)
		home = configDir
	}

	installDir := filepath.Join(stateDir, "install")
	if platform == "win32" {
		installDir = home
	}
	exeName := "msoutlook-mcp"
	if platform == "win32" {
		exeName = "msoutlook-mcp.exe"
	}
	return AppPaths{
		Home:           home,
		ConfigDir:      configDir,
		StateDir:       stateDir,
		ConfigFile:     filepath.Join(configDir, "config.json"),
		TokenFile:      filepath.Join(configDir, "token"),
		StateFile:      filepath.Join(stateDir, "state.json"),
		EventsFile:     filepath.Join(stateDir, "events.json"),
		LogDir:         filepath.Join(stateDir, "logs"),
		LogFile:        filepath.Join(stateDir, "logs", "server.log"),
		InstallDir:     installDir,
		InstalledExe:   filepath.Join(installDir, exeName),
		HiddenLauncher: filepath.Join(installDir, "start-hidden.vbs"),
	}
}

// DefaultPaths resolves paths from the current process environment and platform.
func DefaultPaths() AppPaths {
	return ResolveAppPaths(nil, "")
}

func hardenWindowsACL(path string, directory bool) {
	if runtime.GOOS != "windows" {
		return
	}
	domain := os.Getenv("USERDOMAIN")
	name := os.Getenv("USERNAME")
	userName := name
	if domain != "" && name != "" {
		userName = domain + "\\" + name
	}
	if userName == "" {
		return
	}
	perm := userName + ":F"
	if directory {
		perm = userName + ":(OI)(CI)F"
	}
	_ = exec.Command("icacls.exe", path, "/inheritance:r", "/grant:r", perm).Run()
}

func EnsurePrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		hardenWindowsACL(dir, true)
		return nil
	}
	_ = os.Chmod(dir, 0o700)
	return nil
}

// WritePrivateFile atomically writes contents with mode 0600.
func WritePrivateFile(file, contents string) error {
	if err := EnsurePrivateDir(filepath.Dir(file)); err != nil {
		return err
	}
	temporary := fmt.Sprintf("%s.tmp-%d", file, os.Getpid())
	if err := os.WriteFile(temporary, []byte(contents), 0o600); err != nil {
		return err
	}
	if runtime.GOOS != "win32" && runtime.GOOS != "windows" {
		_ = os.Chmod(temporary, 0o600)
	}
	if err := os.Rename(temporary, file); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	if runtime.GOOS == "windows" {
		hardenWindowsACL(file, false)
	} else {
		_ = os.Chmod(file, 0o600)
	}
	return nil
}

func FileExists(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

func platformIsWindows() bool {
	return runtime.GOOS == "windows" || strings.EqualFold(runtime.GOOS, "win32")
}
