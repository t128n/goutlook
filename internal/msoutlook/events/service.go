package events

import (
	"context"
	"fmt"
	"time"

	"goutlook/internal/msoutlook/api"
	"goutlook/internal/msoutlook/utils"
)

type RequestID = any

type EventOccurrence struct {
	Type         string         `json:"type"`
	OccurrenceID string         `json:"occurrenceId"`
	Timestamp    string         `json:"timestamp"`
	Payload      map[string]any `json:"payload"`
}

type PollParams struct {
	Name      string
	Arguments any
	Cursor    string
	MaxAgeMs  *int
	MaxEvents *int
}

type PollResult struct {
	ResultType string            `json:"resultType"`
	Events     []EventOccurrence `json:"events"`
	Cursor     string            `json:"cursor"`
	Truncated  bool              `json:"truncated"`
	HasMore    bool              `json:"hasMore"`
	NextPollMs int               `json:"nextPollMs"`
}

type StreamParams struct {
	Name        string
	Arguments   any
	Cursor      string
	MaxAgeMs    *int
	HeartbeatMs *int
}

type StreamResult struct {
	ResultType string         `json:"resultType"`
	Meta       map[string]any `json:"_meta"`
}

type EventNotifier func(method string, params map[string]any) error

func SleepUnlessAborted(ms int, ctx context.Context) error {
	if ctx.Err() != nil || ms <= 0 {
		return nil
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type EventsService struct {
	config EventsConfig
}

func NewEventsService(config EventsConfig) *EventsService {
	return &EventsService{config: config}
}

func (s *EventsService) List() []EventTypeDefinition {
	return EventTypes
}

func nowISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}

func (s *EventsService) Poll(params PollParams) (PollResult, error) {
	if params.Name != MailNewEvent {
		return PollResult{}, fmt.Errorf("Unknown event type %q", params.Name)
	}
	now := nowISO()
	cursor := params.Cursor
	if cursor == "" {
		cursor = now
	}
	limit := 20
	if params.MaxEvents != nil {
		limit = *params.MaxEvents
	}
	if limit > 100 {
		limit = 100
	}
	res := api.ListMail(api.ListMailOptions{
		Folder:   "inbox",
		SinceISO: cursor,
		Limit:    limit,
		Sort:     "newest",
	})
	if !res.OK {
		return PollResult{}, fmt.Errorf("Failed to poll mail: %s", res.Err.Message)
	}
	rawItems := asAnySlice(res.Value["items"])
	newestISO := cursor
	events := make([]EventOccurrence, 0, len(rawItems))
	for _, raw := range rawItems {
		item, _ := raw.(map[string]any)
		entryID, _ := item["entry_id"].(string)
		subject, _ := item["subject"].(string)
		senderName, _ := item["sender_name"].(string)
		senderAddress, _ := item["sender_address"].(string)
		receivedTime, _ := item["received_time"].(string)
		if receivedTime > newestISO {
			newestISO = receivedTime
		}
		events = append(events, EventOccurrence{
			Type:         MailNewEvent,
			OccurrenceID: entryID,
			Timestamp:    receivedTime,
			Payload: map[string]any{
				"messageId":     entryID,
				"subject":       subject,
				"senderName":    senderName,
				"senderAddress": senderAddress,
				"receivedAt":    receivedTime,
				"preview":       subject,
			},
		})
	}
	hasMore := false
	if next, ok := res.Value["next_cursor"]; ok && next != nil {
		if s, ok := next.(string); ok && s != "" {
			hasMore = true
		}
	}
	return PollResult{
		ResultType: "complete",
		Events:     events,
		Cursor:     newestISO,
		Truncated:  hasMore,
		HasMore:    hasMore,
		NextPollMs: s.config.IntervalMs,
	}, nil
}

func asAnySlice(v any) []any {
	if arr, ok := v.([]any); ok {
		return arr
	}
	return []any{}
}

func (s *EventsService) Stream(subscriptionID RequestID, params StreamParams, notify EventNotifier, ctx context.Context) (StreamResult, error) {
	if params.Name != MailNewEvent {
		return StreamResult{}, fmt.Errorf("Unknown event type %q", params.Name)
	}
	cursor := params.Cursor
	if cursor == "" {
		cursor = nowISO()
	}
	if err := notify("notifications/events/active", map[string]any{
		"subscriptionId": subscriptionID,
		"cursor":         cursor,
	}); err != nil {
		return StreamResult{}, err
	}
	utils.Debug("events", fmt.Sprintf("Push stream active for %s (sub: %v)", params.Name, subscriptionID))

	go func() {
		for ctx.Err() == nil {
			if err := SleepUnlessAborted(s.config.IntervalMs, ctx); err != nil || ctx.Err() != nil {
				break
			}
			maxEvents := 20
			pollRes, err := s.Poll(PollParams{
				Name:      params.Name,
				Cursor:    cursor,
				MaxEvents: &maxEvents,
			})
			if err != nil {
				utils.Warn("events", fmt.Sprintf("Stream poll error: %v", err))
				continue
			}
			cursor = pollRes.Cursor
			for _, ev := range pollRes.Events {
				if ctx.Err() != nil {
					break
				}
				if err := notify("notifications/events/event", map[string]any{
					"subscriptionId": subscriptionID,
					"event":          ev,
					"cursor":         cursor,
				}); err != nil {
					return
				}
			}
		}
	}()

	return StreamResult{
		ResultType: "complete",
		Meta: map[string]any{
			"io.modelcontextprotocol/subscriptionId": subscriptionID,
		},
	}, nil
}
