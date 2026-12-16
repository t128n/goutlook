package events

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const EventsEnabledEnv = "OUTLOOK_EVENTS"
const EventsIntervalEnv = "OUTLOOK_EVENTS_INTERVAL_MS"

const (
	DefaultEventsIntervalMs = 30000
	MinEventsIntervalMs     = 10000
	MaxEventsIntervalMs     = 15 * 60 * 1000
)

type EventsConfig struct {
	Enabled    bool `json:"enabled"`
	IntervalMs int  `json:"intervalMs"`
}

var eventsEnabledPattern = regexp.MustCompile(`(?i)^(1|true|yes|on)$`)

func ParseEventsEnabled(value string) bool {
	return eventsEnabledPattern.MatchString(strings.TrimSpace(value))
}

func ClampEventsIntervalMs(value float64, valid bool) int {
	if !valid || math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
		return DefaultEventsIntervalMs
	}
	clamped := math.Floor(value)
	if clamped < MinEventsIntervalMs {
		return MinEventsIntervalMs
	}
	if clamped > MaxEventsIntervalMs {
		return MaxEventsIntervalMs
	}
	return int(clamped)
}

func envValue(env map[string]string, key string) (string, bool) {
	if env != nil {
		v, ok := env[key]
		return v, ok
	}
	v, ok := os.LookupEnv(key)
	return v, ok
}

func ResolveEventsConfig(env map[string]string) EventsConfig {
	enabledRaw, _ := envValue(env, EventsEnabledEnv)
	rawInterval, hasInterval := envValue(env, EventsIntervalEnv)
	intervalValue := 0.0
	valid := false
	if hasInterval {
		if parsed, err := strconv.ParseFloat(strings.TrimSpace(rawInterval), 64); err == nil {
			intervalValue = parsed
			valid = true
		}
	}
	return EventsConfig{
		Enabled:    ParseEventsEnabled(enabledRaw),
		IntervalMs: ClampEventsIntervalMs(intervalValue, valid),
	}
}
