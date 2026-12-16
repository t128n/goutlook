package outlook

// This file is the shared contract between the typed Outlook service, the
// mock MCP server and the native UI. Keep field names and JSON tags in sync
// with the responses returned by t128n/msoutlook-mcp.

import (
	"context"
	"errors"

	"goutlook/internal/mcp"
)

// ---------- Errors ----------

const (
	CodeConfirmRequired = "CONFIRM_REQUIRED"
	CodeAllowSendOff    = "ALLOW_SEND_DISABLED"
	CodeAuthRequired    = "AUTH_REQUIRED"
	CodeAuthExpired     = "AUTH_EXPIRED"
	CodeInvalidArgument = "INVALID_ARGUMENT"
	CodeNotFound        = "NOT_FOUND"
	CodeLoginFailed     = "LOGIN_FAILED"
	CodeInternal        = "INTERNAL_ERROR"
)

// Error is a structured error decoded from an MCP tool result.
type Error struct {
	Code        string   `json:"error"`
	Message     string   `json:"message"`
	Suggestions []string `json:"suggestions,omitempty"`
	Retryable   bool     `json:"retryable,omitempty"`
	Hint        string   `json:"hint,omitempty"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}

// IsCode reports whether err is an *Error with the given code.
func IsCode(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

// ErrorCode returns the structured code of err, or "" when it is not an *Error.
func ErrorCode(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// IsAuthError reports whether err asks the user to sign in or refresh.
func IsAuthError(err error) bool {
	return IsCode(err, CodeAuthRequired) || IsCode(err, CodeAuthExpired)
}

// ---------- Account, status and health ----------

type AuthStatus struct {
	HasSession     bool   `json:"has_session"`
	OutlookToken   bool   `json:"outlook_token"`
	OutlookExpiry  string `json:"outlook_expiry,omitempty"`
	GraphToken     bool   `json:"graph_token"`
	GraphExpiry    string `json:"graph_expiry,omitempty"`
	SubstrateToken bool   `json:"substrate_token"`
	Status         string `json:"status"` // AUTHENTICATED | NEEDS_REFRESH | NOT_AUTHENTICATED
}

type Guardrails struct {
	AllowSendDirect bool   `json:"allow_send_direct"`
	Policy          string `json:"policy,omitempty"`
}

type Health struct {
	Version        string     `json:"version"`
	Platform       string     `json:"platform"`
	SessionPresent bool       `json:"session_present"`
	TokenValid     bool       `json:"token_valid"`
	TokenExpiry    string     `json:"token_expiry,omitempty"`
	Guardrails     Guardrails `json:"guardrails"`
	Status         string     `json:"status"` // OK | AUTH_REQUIRED | NEEDS_REFRESH
}

type Profile struct {
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	InboxUnread int    `json:"inbox_unread"`
	InboxTotal  int    `json:"inbox_total"`
}

type LoginResult struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// ---------- Mail ----------

type Folder struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ParentID    string `json:"parent_id,omitempty"`
	UnreadCount int    `json:"unread_count"`
	TotalCount  int    `json:"total_count"`
}

type MailSummary struct {
	EntryID        string   `json:"entry_id"`
	Subject        string   `json:"subject"`
	SenderName     string   `json:"sender_name"`
	SenderAddress  string   `json:"sender_address"`
	To             []string `json:"to"`
	Cc             []string `json:"cc"`
	ReceivedTime   string   `json:"received_time"`
	HasAttachments bool     `json:"has_attachments"`
	IsRead         bool     `json:"is_read"`
	Importance     string   `json:"importance"`
	ConversationID string   `json:"conversation_id"`
}

type MailList struct {
	Folder     string        `json:"folder"`
	Count      int           `json:"count"`
	Truncated  bool          `json:"truncated"`
	Coverage   any           `json:"coverage,omitempty"`
	Items      []MailSummary `json:"items"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

type Attachment struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Size        int64  `json:"size,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	IsInline    bool   `json:"is_inline,omitempty"`
	DataBase64  string `json:"data_base64,omitempty"`
}

type Mail struct {
	MailSummary
	Body        string       `json:"body"`
	BodyHTML    string       `json:"body_html,omitempty"`
	Bcc         []string     `json:"bcc,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

type SearchResult struct {
	Query      string        `json:"query"`
	Count      int           `json:"count"`
	Truncated  bool          `json:"truncated"`
	Items      []MailSummary `json:"items"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

type AttachmentDownload struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type ListMailOptions struct {
	Folder     string
	Limit      int
	UnreadOnly bool
	SinceISO   string
	Sort       string // "newest" (default) | "oldest"
	Cursor     string
	Mailbox    string
}

type ReadMailOptions struct {
	EntryID      string
	IncludeHTML  bool
	MaxBodyBytes int
	Attachments  string // "none" | "metadata" | "base64"
}

type SearchMailOptions struct {
	Query  string
	Folder string
	Limit  int
	Cursor string
}

type CreateDraftOptions struct {
	To          string
	Subject     string
	Body        string
	Cc          string
	Bcc         string
	HTML        bool
	Attachments []string
	FromMailbox string
}

type DraftResult struct {
	OK      bool   `json:"ok"`
	EntryID string `json:"entry_id"`
	Subject string `json:"subject"`
	Folder  string `json:"drafts_folder"`
}

type ReplyMailOptions struct {
	EntryID  string
	Body     string
	ReplyAll bool
	HTML     bool
	Send     bool
	Confirm  bool
}

type ReplyResult struct {
	OK      bool   `json:"ok"`
	EntryID string `json:"entry_id"`
	Sent    bool   `json:"sent"`
}

// ---------- Calendar ----------

type Event struct {
	EntryID        string `json:"entry_id"`
	Subject        string `json:"subject"`
	Start          string `json:"start"`
	End            string `json:"end"`
	Location       string `json:"location,omitempty"`
	Organizer      string `json:"organizer,omitempty"`
	IsAllDay       bool   `json:"is_all_day"`
	ResponseStatus string `json:"response_status"` // none | accepted | declined | tentative | organizer | ...
}

type Attendee struct {
	Name           string `json:"name,omitempty"`
	Address        string `json:"address"`
	ResponseStatus string `json:"response_status,omitempty"`
	Type           string `json:"type,omitempty"`
}

type EventDetail struct {
	Event
	Body      string     `json:"body"`
	Attendees []Attendee `json:"attendees,omitempty"`
}

type FreeSlot struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type ListEventsOptions struct {
	DaysAhead int
	DaysBack  int
	Limit     int
	Calendar  string
}

type FreeSlotsOptions struct {
	DurationMinutes int
	DaysAhead       int
	Limit           int
}

type FreeSlotsMultiOptions struct {
	Attendees       []string
	DurationMinutes int
	DaysAhead       int
	Limit           int
}

type CreateEventDraftOptions struct {
	Subject   string
	Start     string
	End       string
	Location  string
	Body      string
	Attendees []string
}

type RespondMeetingOptions struct {
	EntryID      string
	Response     string // "accept" | "decline" | "tentative"
	SendResponse bool
	Comment      string
	Confirm      bool
}

// ---------- Contacts ----------

type Contact struct {
	EntryID     string `json:"entry_id"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	JobTitle    string `json:"job_title,omitempty"`
	Department  string `json:"department,omitempty"`
	CompanyName string `json:"company_name,omitempty"`
	MobilePhone string `json:"mobile_phone,omitempty"`
}

// ---------- Rules ----------

type Rule struct {
	ID          string         `json:"id"`
	DisplayName string         `json:"display_name"`
	Sequence    int            `json:"sequence"`
	IsEnabled   bool           `json:"is_enabled"`
	Conditions  map[string]any `json:"conditions,omitempty"`
	Actions     map[string]any `json:"actions,omitempty"`
}

type CreateRuleOptions struct {
	Name       string
	Sequence   int
	Conditions map[string]any
	Actions    map[string]any
	Confirm    bool
}

// ---------- Service ----------

// ToolCaller is satisfied by *mcp.Client (and by test fakes).
type ToolCaller interface {
	CallTool(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error)
}

// Service is the typed Outlook API used by the UI and the analyzer.
// It mirrors the 29 tools exposed by msoutlook-mcp.
type Service interface {
	// Account, session and health
	Status(ctx context.Context) (AuthStatus, error)
	Health(ctx context.Context) (Health, error)
	Guardrails(ctx context.Context) (Guardrails, error)
	WhoAmI(ctx context.Context) (Profile, error)
	Login(ctx context.Context, force bool) (LoginResult, error)

	// Mail read and search
	ListFolders(ctx context.Context, maxDepth int) ([]Folder, error)
	ListMail(ctx context.Context, opts ListMailOptions) (MailList, error)
	ReadMail(ctx context.Context, opts ReadMailOptions) (Mail, error)
	SearchMail(ctx context.Context, opts SearchMailOptions) (SearchResult, error)
	DownloadAttachment(ctx context.Context, entryID string, index int, destDir string) (AttachmentDownload, error)

	// Mail write and actions
	CreateDraft(ctx context.Context, opts CreateDraftOptions) (DraftResult, error)
	SendDraft(ctx context.Context, entryID string, confirm bool) error
	ReplyMail(ctx context.Context, opts ReplyMailOptions) (ReplyResult, error)
	MoveMail(ctx context.Context, entryID, folder string, confirm bool) error
	MarkRead(ctx context.Context, entryID string, unread, confirm bool) error
	FlagMail(ctx context.Context, entryID, flagStatus string, confirm bool) error

	// Calendar read
	ListEvents(ctx context.Context, opts ListEventsOptions) ([]Event, error)
	ReadEvent(ctx context.Context, entryID string) (EventDetail, error)
	FindFreeSlots(ctx context.Context, opts FreeSlotsOptions) ([]FreeSlot, error)
	FindFreeSlotsMulti(ctx context.Context, opts FreeSlotsMultiOptions) ([]FreeSlot, error)

	// Calendar write
	CreateEventDraft(ctx context.Context, opts CreateEventDraftOptions) (string, error)
	SendEventInvites(ctx context.Context, entryID string, confirm bool) error
	RespondMeeting(ctx context.Context, opts RespondMeetingOptions) error

	// Contacts
	SearchContacts(ctx context.Context, query string, limit int) ([]Contact, error)
	GetContactDetails(ctx context.Context, entryID string) (Contact, error)

	// Rules
	ListRules(ctx context.Context) ([]Rule, error)
	CreateRule(ctx context.Context, opts CreateRuleOptions) (string, error)
	ToggleRule(ctx context.Context, ruleID string, enabled, confirm bool) error
	DeleteRule(ctx context.Context, ruleID string, confirm bool) error
}

// Pure helpers (SplitRecipients, ValidateDraft, ValidateEventDraft,
// GroupEventsByDay, ToolName) are implemented by the service agent in
// helpers.go. See docs/contracts.md for their signatures and semantics.
