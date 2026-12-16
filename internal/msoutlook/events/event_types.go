package events

const MailNewEvent = "outlook.mail.new"

type EventTypeName string

type EventDeliveryMode string

const (
	DeliveryPoll EventDeliveryMode = "poll"
	DeliveryPush EventDeliveryMode = "push"
)

type EventTypeDefinition struct {
	Name          string              `json:"name"`
	Description   string              `json:"description"`
	Delivery      []EventDeliveryMode `json:"delivery"`
	InputSchema   map[string]any      `json:"inputSchema"`
	PayloadSchema map[string]any      `json:"payloadSchema"`
}

var MailNewPayloadSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"messageId":     map[string]any{"type": "string", "description": "Unique message ID"},
		"subject":       map[string]any{"type": "string", "description": "Email subject"},
		"senderName":    map[string]any{"type": "string", "description": "Sender display name"},
		"senderAddress": map[string]any{"type": "string", "description": "Sender email address"},
		"receivedAt":    map[string]any{"type": "string", "format": "date-time", "description": "ISO 8601 receive time"},
		"preview":       map[string]any{"type": "string", "description": "Plain-text message preview snippet"},
	},
	"required": []string{"messageId", "subject", "senderName", "senderAddress", "receivedAt"},
}

var EventTypes = []EventTypeDefinition{
	{
		Name:        MailNewEvent,
		Description: "Fires when a new email arrives in the user inbox.",
		Delivery:    []EventDeliveryMode{DeliveryPoll, DeliveryPush},
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"folder": map[string]any{"type": "string", "description": "Optional folder name (default: inbox)"},
			},
		},
		PayloadSchema: MailNewPayloadSchema,
	},
}
