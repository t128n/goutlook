package browser

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"goutlook/internal/msoutlook/auth"
	"goutlook/internal/msoutlook/config"
	"goutlook/internal/msoutlook/utils"
)

type BrowserChoice string

const (
	BrowserChrome  BrowserChoice = "chrome"
	BrowserMSEdge  BrowserChoice = "msedge"
	BrowserFirefox BrowserChoice = "firefox"
)

var browserChoices = []BrowserChoice{BrowserChrome, BrowserMSEdge, BrowserFirefox}

func GetBrowserChoice() BrowserChoice {
	requested := strings.ToLower(strings.TrimSpace(os.Getenv("OUTLOOK_BROWSER")))
	for _, choice := range browserChoices {
		if string(choice) == requested {
			return choice
		}
	}
	if runtime.GOOS == "windows" {
		return BrowserMSEdge
	}
	return BrowserChrome
}

type recoveryProfile struct {
	Name           string
	DiscardOnClose bool
}

type cdpResponse struct {
	result map[string]any
	err    error
}

type Page struct {
	Context *BrowserContext
}

type BrowserContext struct {
	cmd        *exec.Cmd
	ws         *websocket.Conn
	writeMu    sync.Mutex
	mu         sync.Mutex
	nextID     int64
	pending    map[int64]chan cdpResponse
	closed     bool
	recovery   *recoveryProfile
	exePath    string
	profileDir string
	stderrBuf  *bytes.Buffer
	waitDone   chan error
}

type BrowserManager struct {
	Context *BrowserContext
	Page    *Page
}

func randomSuffix(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf)
}

func mkdtempPrefix(dir, prefix string) (string, error) {
	for i := 0; i < 10; i++ {
		candidate := filepath.Join(dir, prefix+randomSuffix(6))
		if err := os.Mkdir(candidate, 0o700); err == nil {
			return candidate, nil
		} else if !os.IsExist(err) {
			return "", err
		}
	}
	return os.MkdirTemp(dir, prefix)
}

func createBrowserContext(headless, freshProfile bool) (*BrowserManager, error) {
	if err := auth.EnsureConfigDir(); err != nil {
		return nil, err
	}
	paths := config.DefaultPaths()
	stateDir := paths.StateDir
	choice := GetBrowserChoice()
	isFirefox := choice == BrowserFirefox
	prefix := "recovery-" + string(choice) + "-"
	defaultDir := filepath.Join(stateDir, "browser-profile")
	if isFirefox {
		defaultDir = filepath.Join(stateDir, "browser-profile-firefox")
	}
	profileDir := defaultDir
	if state := auth.ReadSessionState(); state != nil && state.BrowserProfile != "" {
		pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(prefix) + `[a-zA-Z0-9]{6}$`)
		if pattern.MatchString(state.BrowserProfile) {
			profileDir = filepath.Join(stateDir, state.BrowserProfile)
		}
	}
	if freshProfile {
		var err error
		profileDir, err = mkdtempPrefix(stateDir, prefix)
		if err != nil {
			return nil, err
		}
	}
	candidates := browserExecutableCandidates(choice, headless)
	if len(candidates) == 0 {
		if freshProfile {
			_ = os.RemoveAll(profileDir)
		}
		if isFirefox {
			return nil, errors.New("firefox CDP automation is not available and no Chrome or Edge fallback browser was found")
		}
		return nil, fmt.Errorf("could not find a %s browser executable", choice)
	}
	if isFirefox {
		// The Go implementation drives Chromium-compatible browsers over CDP.
		// Keep the firefox profile/channel layout and fall back to pre-installed
		// Chromium-compatible browsers before any cached/downloaded browser.
		utils.Warn("browser", "Firefox is not supported by the Go CDP driver; using a Chromium-compatible browser with the firefox profile")
	}
	ctx, err := launchFromCandidates(candidates, profileDir, headless, launchCDP)
	if err != nil {
		if freshProfile {
			_ = os.RemoveAll(profileDir)
		}
		return nil, err
	}
	if profileDir != defaultDir {
		ctx.recovery = &recoveryProfile{Name: filepath.Base(profileDir), DiscardOnClose: freshProfile}
	}
	return &BrowserManager{Context: ctx, Page: &Page{Context: ctx}}, nil
}

func firstExisting(paths ...string) string {
	for _, p := range paths {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func findInPath(names ...string) string {
	for _, name := range names {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func findPlaywrightChromium() string {
	candidates := findPlaywrightChromiumCandidates(true)
	if len(candidates) > 0 {
		return candidates[0]
	}
	return ""
}

func findPlaywrightChromiumCandidates(includeHeadlessShell bool) []string {
	home, _ := os.UserHomeDir()
	var bases []string
	if runtime.GOOS == "darwin" {
		bases = append(bases, filepath.Join(home, "Library", "Caches", "ms-playwright"))
	} else if runtime.GOOS == "windows" {
		if v := os.Getenv("LOCALAPPDATA"); v != "" {
			bases = append(bases, filepath.Join(v, "ms-playwright"))
		}
	} else {
		bases = append(bases, filepath.Join(home, ".cache", "ms-playwright"))
	}
	candidates := make([]string, 0, 2)
	for _, base := range bases {
		matches, _ := filepath.Glob(filepath.Join(base, "chromium-*"))
		// newest first by name descending (revision numbers)
		for i := len(matches) - 1; i >= 0; i-- {
			root := matches[i]
			var paths []string
			if runtime.GOOS == "darwin" {
				sub, _ := filepath.Glob(filepath.Join(root, "chrome-mac*"))
				for _, s := range sub {
					paths = append(paths,
						filepath.Join(s, "Google Chrome for Testing.app", "Contents", "MacOS", "Google Chrome for Testing"),
						filepath.Join(s, "Chromium.app", "Contents", "MacOS", "Chromium"),
						filepath.Join(s, "Google Chrome for Testing.app", "Contents", "MacOS", "Chromium"),
					)
				}
			} else if runtime.GOOS == "windows" {
				sub, _ := filepath.Glob(filepath.Join(root, "chrome-win*"))
				for _, s := range sub {
					paths = append(paths,
						filepath.Join(s, "chrome.exe"),
						filepath.Join(s, "Google Chrome for Testing.exe"),
					)
				}
			} else {
				sub, _ := filepath.Glob(filepath.Join(root, "chrome-linux*"))
				for _, s := range sub {
					paths = append(paths, filepath.Join(s, "chrome"))
				}
			}
			if p := firstExisting(paths...); p != "" {
				candidates = append(candidates, p)
				break
			}
		}
		if len(candidates) > 0 {
			break
		}
	}
	if includeHeadlessShell {
		// Cached headless shell is only usable for headless launches.
		for _, base := range bases {
			matches, _ := filepath.Glob(filepath.Join(base, "chromium_headless_shell-*"))
			for i := len(matches) - 1; i >= 0; i-- {
				root := matches[i]
				var paths []string
				if runtime.GOOS == "darwin" {
					sub, _ := filepath.Glob(filepath.Join(root, "chrome-headless-shell-mac*"))
					for _, s := range sub {
						paths = append(paths, filepath.Join(s, "chrome-headless-shell"))
					}
				} else if runtime.GOOS == "windows" {
					sub, _ := filepath.Glob(filepath.Join(root, "chrome-headless-shell-win*"))
					for _, s := range sub {
						paths = append(paths, filepath.Join(s, "chrome-headless-shell.exe"))
					}
				} else {
					sub, _ := filepath.Glob(filepath.Join(root, "chrome-headless-shell-linux*"))
					for _, s := range sub {
						paths = append(paths, filepath.Join(s, "chrome-headless-shell"))
					}
				}
				if p := firstExisting(paths...); p != "" {
					candidates = append(candidates, p)
					return candidates
				}
			}
		}
	}
	return candidates
}

type browserChannel string

const (
	channelChrome   browserChannel = "chrome"
	channelEdge     browserChannel = "msedge"
	channelChromium browserChannel = "chromium"
)

func findInstalledBrowser(channel browserChannel) string {
	home, _ := os.UserHomeDir()
	switch channel {
	case channelChrome:
		if runtime.GOOS == "darwin" {
			return firstExisting(
				"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
				filepath.Join(home, "Applications/Google Chrome.app/Contents/MacOS/Google Chrome"),
			)
		} else if runtime.GOOS == "windows" {
			var paths []string
			for _, key := range []string{"PROGRAMFILES", "PROGRAMFILES(X86)", "LOCALAPPDATA"} {
				if v := os.Getenv(key); v != "" {
					paths = append(paths, filepath.Join(v, "Google", "Chrome", "Application", "chrome.exe"))
				}
			}
			return firstExisting(paths...)
		}
		return findInPath("google-chrome", "google-chrome-stable")
	case channelEdge:
		if runtime.GOOS == "darwin" {
			return firstExisting(
				"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
				filepath.Join(home, "Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"),
			)
		} else if runtime.GOOS == "windows" {
			var paths []string
			for _, key := range []string{"PROGRAMFILES(X86)", "PROGRAMFILES", "LOCALAPPDATA"} {
				if v := os.Getenv(key); v != "" {
					paths = append(paths, filepath.Join(v, "Microsoft", "Edge", "Application", "msedge.exe"))
				}
			}
			return firstExisting(paths...)
		}
		return findInPath("microsoft-edge", "microsoft-edge-stable", "microsoft-edge-beta", "microsoft-edge-dev")
	case channelChromium:
		if runtime.GOOS == "darwin" {
			return firstExisting(
				"/Applications/Chromium.app/Contents/MacOS/Chromium",
				filepath.Join(home, "Applications/Chromium.app/Contents/MacOS/Chromium"),
			)
		} else if runtime.GOOS == "windows" {
			var paths []string
			for _, key := range []string{"PROGRAMFILES", "PROGRAMFILES(X86)", "LOCALAPPDATA"} {
				if v := os.Getenv(key); v != "" {
					paths = append(paths, filepath.Join(v, "Chromium", "Application", "chrome.exe"))
				}
			}
			return firstExisting(paths...)
		}
		return findInPath("chromium", "chromium-browser")
	}
	return ""
}

func browserChannelPriority(choice BrowserChoice) []browserChannel {
	switch choice {
	case BrowserMSEdge:
		return []browserChannel{channelEdge, channelChrome, channelChromium}
	default:
		// Chrome is the default channel on macOS/Linux and the existing
		// fallback for Firefox requests.
		return []browserChannel{channelChrome, channelEdge, channelChromium}
	}
}

func buildBrowserExecutableCandidates(
	choice BrowserChoice,
	headless bool,
	findInstalled func(browserChannel) string,
	findCached func(bool) []string,
) []string {
	candidates := make([]string, 0, 5)
	seen := make(map[string]struct{})
	add := func(path string) {
		if path == "" {
			return
		}
		if _, exists := seen[path]; exists {
			return
		}
		seen[path] = struct{}{}
		candidates = append(candidates, path)
	}
	// Always try every pre-installed Chromium-compatible browser before any
	// cached/downloaded executable. The requested OUTLOOK_BROWSER channel
	// wins when it is installed.
	for _, channel := range browserChannelPriority(choice) {
		add(findInstalled(channel))
	}
	for _, path := range findCached(headless) {
		add(path)
	}
	return candidates
}

func browserExecutableCandidates(choice BrowserChoice, headless bool) []string {
	return buildBrowserExecutableCandidates(
		choice,
		headless,
		findInstalledBrowser,
		findPlaywrightChromiumCandidates,
	)
}

func findBrowserExecutable(choice BrowserChoice) (string, error) {
	candidates := browserExecutableCandidates(choice, true)
	if len(candidates) > 0 {
		return candidates[0], nil
	}
	return "", fmt.Errorf("could not find a %s browser executable", choice)
}

func launchFromCandidates(
	candidates []string,
	profileDir string,
	headless bool,
	launch func(string, string, bool) (*BrowserContext, error),
) (*BrowserContext, error) {
	if len(candidates) == 0 {
		return nil, errors.New("no browser executable candidates found")
	}
	var failures []string
	for _, exe := range candidates {
		ctx, err := launch(exe, profileDir, headless)
		if err == nil {
			return ctx, nil
		}
		failures = append(failures, fmt.Sprintf("%s: %v", exe, err))
	}
	return nil, fmt.Errorf("could not launch a browser executable: %s", strings.Join(failures, "; "))
}

func launchCDP(exe, profileDir string, headless bool) (*BrowserContext, error) {
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return nil, err
	}
	args := []string{
		"--user-data-dir=" + profileDir,
		"--remote-debugging-port=0",
		"--remote-allow-origins=*",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-sync",
		"--disable-default-apps",
		"--disable-features=Translate",
		"--window-size=1280,800",
		"--accept-lang=en-US",
	}
	isHeadlessShell := strings.Contains(strings.ToLower(filepath.Base(exe)), "headless-shell")
	if headless {
		if isHeadlessShell {
			args = append(args, "--headless")
		} else {
			args = append(args, "--headless=new")
		}
	}
	args = append(args, "about:blank")
	portFile := filepath.Join(profileDir, "DevToolsActivePort")
	// A failed launch attempt can leave a stale port file behind; clear it so
	// fallback candidates do not read an old port.
	_ = os.Remove(portFile)
	cmd := exec.Command(exe, args...)
	var stderr bytes.Buffer
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()

	deadline := time.Now().Add(20 * time.Second)
	var devtoolsContent string
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(portFile); err == nil && len(bytes.TrimSpace(data)) > 0 {
			devtoolsContent = string(data)
			break
		}
		select {
		case err := <-waitDone:
			// put it back for close handling
			waitDone <- err
			return nil, fmt.Errorf("browser exited before startup: %v: %s", err, strings.TrimSpace(stderr.String()))
		default:
		}
		time.Sleep(100 * time.Millisecond)
	}
	if devtoolsContent == "" {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("timed out waiting for browser DevTools port: %s", strings.TrimSpace(stderr.String()))
	}
	lines := strings.Split(strings.TrimSpace(devtoolsContent), "\n")
	port := strings.TrimSpace(lines[0])
	baseHTTP := "http://127.0.0.1:" + port

	wsURL := ""
	client := &http.Client{Timeout: 5 * time.Second}
	// Wait a moment for the HTTP endpoint.
	for i := 0; i < 50 && wsURL == ""; i++ {
		resp, err := client.Get(baseHTTP + "/json/list")
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			var targets []map[string]any
			if json.Unmarshal(body, &targets) == nil {
				for _, target := range targets {
					if t, _ := target["type"].(string); t == "page" {
						if u, ok := target["webSocketDebuggerUrl"].(string); ok {
							wsURL = u
							break
						}
					}
				}
			}
		}
		if wsURL == "" {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if wsURL == "" {
		// Try creating a new page target.
		req, _ := http.NewRequest(http.MethodPut, baseHTTP+"/json/new?about:blank", nil)
		if resp, err := client.Do(req); err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			var target map[string]any
			if json.Unmarshal(body, &target) == nil {
				if u, ok := target["webSocketDebuggerUrl"].(string); ok {
					wsURL = u
				}
			}
		}
	}
	if wsURL == "" {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("could not discover browser page target: %s", strings.TrimSpace(stderr.String()))
	}
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	ws, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		_ = cmd.Process.Kill()
		return nil, err
	}
	ctx := &BrowserContext{
		cmd:        cmd,
		ws:         ws,
		pending:    make(map[int64]chan cdpResponse),
		exePath:    exe,
		profileDir: profileDir,
		stderrBuf:  &stderr,
		waitDone:   waitDone,
	}
	go ctx.readLoop()
	_, _ = ctx.call("Runtime.enable", nil, 5*time.Second)
	_, _ = ctx.call("Network.enable", nil, 5*time.Second)
	_, _ = ctx.call("Page.enable", nil, 5*time.Second)
	return ctx, nil
}

func (c *BrowserContext) readLoop() {
	for {
		_, data, err := c.ws.ReadMessage()
		if err != nil {
			c.mu.Lock()
			c.closed = true
			for id, ch := range c.pending {
				close(ch)
				delete(c.pending, id)
			}
			c.mu.Unlock()
			return
		}
		var msg map[string]any
		if json.Unmarshal(data, &msg) != nil {
			continue
		}
		if idVal, ok := msg["id"].(float64); ok {
			id := int64(idVal)
			c.mu.Lock()
			ch, exists := c.pending[id]
			if exists {
				delete(c.pending, id)
			}
			c.mu.Unlock()
			if exists {
				var resp cdpResponse
				if errObj, ok := msg["error"].(map[string]any); ok {
					code, _ := errObj["code"].(float64)
					message, _ := errObj["message"].(string)
					resp.err = fmt.Errorf("CDP error %d: %s", int(code), message)
				} else if result, ok := msg["result"].(map[string]any); ok {
					resp.result = result
				} else {
					resp.result = map[string]any{}
				}
				ch <- resp
			}
		}
	}
}

func (c *BrowserContext) call(method string, params map[string]any, timeout time.Duration) (map[string]any, error) {
	if params == nil {
		params = map[string]any{}
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("browser connection closed")
	}
	c.nextID++
	id := c.nextID
	ch := make(chan cdpResponse, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	message := map[string]any{"id": id, "method": method, "params": params}
	payload, err := json.Marshal(message)
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, err
	}
	c.writeMu.Lock()
	err = c.ws.WriteMessage(websocket.TextMessage, payload)
	c.writeMu.Unlock()
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, err
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case resp, ok := <-ch:
		if !ok {
			return nil, errors.New("browser connection closed")
		}
		if resp.err != nil {
			return nil, resp.err
		}
		return resp.result, nil
	case <-timer.C:
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("%s timed out after %s", method, timeout)
	}
}

func (p *Page) CurrentURL() string {
	value, err := p.Evaluate("location.href", false)
	if err != nil {
		return ""
	}
	s, _ := value.(string)
	return s
}

func (p *Page) Evaluate(expression string, awaitPromise bool) (any, error) {
	result, err := p.Context.call("Runtime.evaluate", map[string]any{
		"expression":    expression,
		"returnByValue": true,
		"awaitPromise":  awaitPromise,
	}, 15*time.Second)
	if err != nil {
		return nil, err
	}
	if exc, ok := result["exceptionDetails"]; ok && exc != nil {
		return nil, fmt.Errorf("evaluation failed: %v", exc)
	}
	remote, _ := result["result"].(map[string]any)
	if remote == nil {
		return nil, nil
	}
	return remote["value"], nil
}

func (p *Page) Navigate(url string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	result, err := p.Context.call("Page.navigate", map[string]any{"url": url}, timeout)
	if err != nil {
		return err
	}
	if errorText, ok := result["errorText"].(string); ok && errorText != "" {
		return fmt.Errorf("navigation failed: %s", errorText)
	}
	return nil
}

func (p *Page) WaitForTimeout(ms int) {
	if ms > 0 {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}
}

func (c *BrowserContext) storageState() *auth.SessionState {
	state := &auth.SessionState{Cookies: make([]auth.Cookie, 0), Origins: make([]auth.Origin, 0)}
	if cookiesResult, err := c.call("Network.getAllCookies", nil, 10*time.Second); err == nil {
		if rawCookies, ok := cookiesResult["cookies"].([]any); ok {
			for _, raw := range rawCookies {
				cookieMap, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				cookie := auth.Cookie{}
				for _, key := range []string{"name", "value", "domain", "path", "expires", "httpOnly", "secure", "sameSite"} {
					if v, exists := cookieMap[key]; exists && v != nil {
						cookie[key] = v
					}
				}
				state.Cookies = append(state.Cookies, cookie)
			}
		}
	}
	// Collect localStorage for the active page origin. This is where Outlook Web and
	// MSAL store session credentials during login.
	page := &Page{Context: c}
	if value, err := page.Evaluate("location.origin", false); err == nil {
		origin, _ := value.(string)
		if strings.HasPrefix(origin, "http://") || strings.HasPrefix(origin, "https://") {
			if entriesVal, err := page.Evaluate("JSON.stringify(Object.keys(localStorage).map(function(k){return [k, localStorage.getItem(k)];}))", false); err == nil {
				if entriesStr, ok := entriesVal.(string); ok && entriesStr != "" {
					var entries [][]any
					if json.Unmarshal([]byte(entriesStr), &entries) == nil {
						localStorage := make([]auth.LocalStorageItem, 0, len(entries))
						for _, pair := range entries {
							if len(pair) >= 2 {
								name, _ := pair[0].(string)
								val, _ := pair[1].(string)
								localStorage = append(localStorage, auth.LocalStorageItem{Name: name, Value: val})
							}
						}
						if len(localStorage) > 0 {
							state.Origins = append(state.Origins, auth.Origin{Origin: origin, LocalStorage: localStorage})
						}
					}
				}
			}
		}
	}
	return state
}

func (c *BrowserContext) close() error {
	_ = c.ws.Close()
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	select {
	case <-c.waitDone:
	case <-time.After(3 * time.Second):
		if c.cmd != nil && c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
	}
	return nil
}

func SaveAuthenticatedSession(context *BrowserContext, allowPartial bool) bool {
	if context == nil {
		return false
	}
	state := context.storageState()
	stats := auth.DecryptStorageState(state)
	if stats.Encrypted > 0 {
		utils.Debug("browser", fmt.Sprintf("MSAL cache entries: %d encrypted, %d decrypted", stats.Encrypted, stats.Decrypted))
	}
	hasToken := auth.ExtractGraphToken(state) != nil || auth.ExtractSubstrateToken(state) != nil ||
		(allowPartial && auth.ExtractOutlookServiceToken(state) != nil)
	if !hasToken {
		return false
	}
	if context.recovery != nil {
		state.BrowserProfile = context.recovery.Name
	}
	if err := auth.WriteSessionState(state); err != nil {
		utils.Error("browser", fmt.Sprintf("Failed to save session state: %v", err))
		return false
	}
	if context.recovery != nil {
		context.recovery.DiscardOnClose = false
	}
	auth.ClearTokenCache()
	return true
}

func CloseBrowser(manager *BrowserManager) error {
	if manager == nil || manager.Context == nil {
		return nil
	}
	err := manager.Context.close()
	if manager.Context.recovery != nil && manager.Context.recovery.DiscardOnClose {
		_ = os.RemoveAll(filepath.Join(config.DefaultPaths().StateDir, manager.Context.recovery.Name))
	}
	return err
}

// CreateBrowserContext is the exported constructor matching browser/context.ts.
func CreateBrowserContext(headless, freshProfile bool) (*BrowserManager, error) {
	return createBrowserContext(headless, freshProfile)
}
