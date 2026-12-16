package events

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"goutlook/internal/msoutlook/auth"
)

func TestParseEventsEnabled(t *testing.T) {
	cases := map[string]bool{
		"1": true, "true": true, "yes": true, "on": true,
		"0": false, "false": false, "": false,
	}
	for input, expected := range cases {
		if ParseEventsEnabled(input) != expected {
			t.Fatalf("ParseEventsEnabled(%q) != %v", input, expected)
		}
	}
}

func TestClampEventsInterval(t *testing.T) {
	if ClampEventsIntervalMs(0, false) != 30000 {
		t.Fatal("default")
	}
	if ClampEventsIntervalMs(5000, true) != 10000 {
		t.Fatal("min clamp")
	}
	if ClampEventsIntervalMs(60000, true) != 60000 {
		t.Fatal("keep")
	}
}

func TestResolveEventsConfig(t *testing.T) {
	cfg := ResolveEventsConfig(map[string]string{
		"OUTLOOK_EVENTS":             "1",
		"OUTLOOK_EVENTS_INTERVAL_MS": "20000",
	})
	if !cfg.Enabled || cfg.IntervalMs != 20000 {
		t.Fatalf("cfg=%+v", cfg)
	}
}

func TestListEventTypes(t *testing.T) {
	service := NewEventsService(EventsConfig{Enabled: true, IntervalMs: 30000})
	list := service.List()
	if len(list) != 1 || list[0].Name != MailNewEvent {
		t.Fatalf("list=%+v", list)
	}
}

func makeJWT(aud, scp string, expOffsetSec int) string {
	header, _ := json.Marshal(map[string]any{"alg": "none", "typ": "JWT"})
	payload, _ := json.Marshal(map[string]any{
		"aud": aud,
		"scp": scp,
		"exp": time.Now().Unix() + int64(expOffsetSec),
	})
	return base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func writeTestSession(t *testing.T, outlookToken string) {
	t.Helper()
	t.Setenv("MSOUTLOOK_MCP_HOME", t.TempDir())
	auth.ClearTokenCache()
	state := &auth.SessionState{
		Cookies: []auth.Cookie{},
		Origins: []auth.Origin{{
			Origin: "https://outlook.cloud.microsoft",
			LocalStorage: []auth.LocalStorageItem{{
				Name:  "token",
				Value: `{"credentialType":"AccessToken","target":"https://outlook.office.com/Mail.ReadWrite","secret":"` + outlookToken + `"}`,
			}},
		}},
	}
	if err := auth.WriteSessionState(state); err != nil {
		t.Fatal(err)
	}
}

func TestPollMapsMailToOutlookNewEvents(t *testing.T) {
	outlookToken := makeJWT("https://outlook.office.com/", "Mail.ReadWrite", 3600)
	writeTestSession(t, outlookToken)
	oldTransport := http.DefaultTransport
	var requestedURL string
	http.DefaultTransport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		requestedURL = req.URL.String()
		body := `{"value":[{"id":"m1","subject":"Hello","from":{"emailAddress":{"name":"Alice","address":"a@x.com"}},"toRecipients":[],"ccRecipients":[],"receivedDateTime":"2026-12-16T10:00:00Z","hasAttachments":false,"isRead":false,"importance":"normal","conversationId":"c1"}]}`
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewBufferString(body)),
			Request:    req,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = oldTransport })

	service := NewEventsService(EventsConfig{Enabled: true, IntervalMs: 30000})
	maxEvents := 20
	result, err := service.Poll(PollParams{
		Name:      MailNewEvent,
		Cursor:    "2026-12-16T09:00:00Z",
		MaxEvents: &maxEvents,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(requestedURL, "/me/mailFolders/inbox/messages?") {
		t.Fatalf("url=%s", requestedURL)
	}
	if len(result.Events) != 1 {
		t.Fatalf("events=%+v", result.Events)
	}
	ev := result.Events[0]
	if ev.Type != MailNewEvent || ev.OccurrenceID != "m1" || ev.Timestamp != "2026-12-16T10:00:00Z" {
		t.Fatalf("event=%+v", ev)
	}
	if ev.Payload["messageId"] != "m1" || ev.Payload["subject"] != "Hello" || ev.Payload["senderName"] != "Alice" || ev.Payload["senderAddress"] != "a@x.com" || ev.Payload["receivedAt"] != "2026-12-16T10:00:00Z" || ev.Payload["preview"] != "Hello" {
		t.Fatalf("payload=%+v", ev.Payload)
	}
	if result.Cursor != "2026-12-16T10:00:00Z" || result.Truncated || result.HasMore || result.NextPollMs != 30000 || result.ResultType != "complete" {
		t.Fatalf("result=%+v", result)
	}
}

func TestStreamSendsActiveNotificationAndMeta(t *testing.T) {
	service := NewEventsService(EventsConfig{Enabled: true, IntervalMs: 60000})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	methods := make([]string, 0)
	notify := func(method string, params map[string]any) error {
		mu.Lock()
		methods = append(methods, method)
		mu.Unlock()
		cancel()
		return nil
	}
	result, err := service.Stream("sub-1", StreamParams{Name: MailNewEvent}, notify, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result.ResultType != "complete" || result.Meta["io.modelcontextprotocol/subscriptionId"] != "sub-1" {
		t.Fatalf("result=%+v", result)
	}
	if len(methods) != 1 || methods[0] != "notifications/events/active" {
		t.Fatalf("methods=%v", methods)
	}
	_ = os.Getenv
}
