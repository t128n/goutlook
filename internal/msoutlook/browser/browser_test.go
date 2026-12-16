package browser

import (
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestIsOutlookURL(t *testing.T) {
	if !IsOutlookURL("https://outlook.cloud.microsoft/mail/") {
		t.Fatal("expected true")
	}
	if !IsOutlookURL("https://outlook.office.com/mail") {
		t.Fatal("expected true")
	}
	if IsOutlookURL("http://outlook.cloud.microsoft/mail/") {
		t.Fatal("http should be false")
	}
	if IsOutlookURL("https://evil.example.com/outlook.cloud.microsoft") {
		t.Fatal("wrong host should be false")
	}
	if IsOutlookURL("not a url") {
		t.Fatal("invalid url should be false")
	}
}

func TestGetBrowserChoice(t *testing.T) {
	old, had := os.LookupEnv("OUTLOOK_BROWSER")
	t.Cleanup(func() {
		if had {
			os.Setenv("OUTLOOK_BROWSER", old)
		} else {
			os.Unsetenv("OUTLOOK_BROWSER")
		}
	})
	os.Setenv("OUTLOOK_BROWSER", "msedge")
	if GetBrowserChoice() != BrowserMSEdge {
		t.Fatal("expected msedge")
	}
	os.Setenv("OUTLOOK_BROWSER", " Firefox ")
	if GetBrowserChoice() != BrowserFirefox {
		t.Fatal("expected firefox")
	}
	os.Setenv("OUTLOOK_BROWSER", "unknown")
	choice := GetBrowserChoice()
	if choice != BrowserChrome && choice != BrowserMSEdge {
		t.Fatalf("unexpected default %s", choice)
	}
	os.Unsetenv("OUTLOOK_BROWSER")
	choice = GetBrowserChoice()
	if choice != BrowserChrome && choice != BrowserMSEdge {
		t.Fatalf("unexpected default %s", choice)
	}
}

func TestRecoveryProfileDirectoryNaming(t *testing.T) {
	dir := t.TempDir()
	path, err := mkdtempPrefix(dir, "recovery-chrome-")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`recovery-chrome-[a-zA-Z0-9]{6}$`)
	if !pattern.MatchString(path) {
		t.Fatalf("unexpected profile dir %s", path)
	}
}

func TestBrowserExecutableCandidatesPreferPreinstalledBeforeCached(t *testing.T) {
	installed := map[browserChannel]string{
		channelChrome:   "/preinstalled/chrome",
		channelEdge:     "/preinstalled/edge",
		channelChromium: "/preinstalled/chromium",
	}
	findInstalled := func(channel browserChannel) string { return installed[channel] }
	var cachedHeadlessFlags []bool
	findCached := func(headless bool) []string {
		cachedHeadlessFlags = append(cachedHeadlessFlags, headless)
		paths := []string{"/cached/chromium"}
		if headless {
			paths = append(paths, "/cached/headless-shell")
		}
		return paths
	}

	cases := []struct {
		choice   BrowserChoice
		headless bool
		want     []string
	}{
		{
			choice:   BrowserChrome,
			headless: true,
			want:     []string{"/preinstalled/chrome", "/preinstalled/edge", "/preinstalled/chromium", "/cached/chromium", "/cached/headless-shell"},
		},
		{
			choice:   BrowserMSEdge,
			headless: true,
			want:     []string{"/preinstalled/edge", "/preinstalled/chrome", "/preinstalled/chromium", "/cached/chromium", "/cached/headless-shell"},
		},
		{
			choice:   BrowserFirefox,
			headless: false,
			want:     []string{"/preinstalled/chrome", "/preinstalled/edge", "/preinstalled/chromium", "/cached/chromium"},
		},
	}
	for _, tc := range cases {
		got := buildBrowserExecutableCandidates(tc.choice, tc.headless, findInstalled, findCached)
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Fatalf("choice=%s headless=%v: got %v, want %v", tc.choice, tc.headless, got, tc.want)
		}
	}
	if len(cachedHeadlessFlags) != len(cases) {
		t.Fatalf("cached lookup calls=%d, want %d", len(cachedHeadlessFlags), len(cases))
	}
}

func TestBrowserExecutableCandidatesSkipMissingAndDuplicatePaths(t *testing.T) {
	findInstalled := func(channel browserChannel) string {
		if channel == channelChrome {
			return "/preinstalled/shared"
		}
		if channel == channelChromium {
			return "/preinstalled/shared"
		}
		return ""
	}
	findCached := func(bool) []string { return []string{"/cached/chromium"} }
	got := buildBrowserExecutableCandidates(BrowserChrome, false, findInstalled, findCached)
	want := []string{"/preinstalled/shared", "/cached/chromium"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestLaunchFromCandidatesFallsBackInOrder(t *testing.T) {
	candidates := []string{"/preinstalled/chrome", "/preinstalled/edge", "/cached/chromium"}
	var attempted []string
	provider := func(exe, profileDir string, headless bool) (*BrowserContext, error) {
		attempted = append(attempted, exe)
		if profileDir != "/profile" || !headless {
			t.Fatalf("unexpected launch args profile=%s headless=%v", profileDir, headless)
		}
		if exe != "/cached/chromium" {
			return nil, errors.New("not launchable")
		}
		return &BrowserContext{exePath: exe}, nil
	}
	ctx, err := launchFromCandidates(candidates, "/profile", true, provider)
	if err != nil {
		t.Fatal(err)
	}
	if ctx.exePath != "/cached/chromium" {
		t.Fatalf("ctx.exePath=%s", ctx.exePath)
	}
	if strings.Join(attempted, ",") != strings.Join(candidates, ",") {
		t.Fatalf("attempted=%v, want %v", attempted, candidates)
	}
}

func TestLaunchFromCandidatesReportsAllFailures(t *testing.T) {
	candidates := []string{"/preinstalled/chrome", "/cached/chromium"}
	provider := func(exe, profileDir string, headless bool) (*BrowserContext, error) {
		return nil, errors.New("failed " + exe)
	}
	_, err := launchFromCandidates(candidates, "/profile", true, provider)
	if err == nil {
		t.Fatal("expected error")
	}
	for _, exe := range candidates {
		if !strings.Contains(err.Error(), exe) {
			t.Fatalf("error %q missing candidate %s", err.Error(), exe)
		}
	}
}
