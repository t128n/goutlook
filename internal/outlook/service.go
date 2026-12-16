package outlook

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"goutlook/internal/mcp"
)

// MCPService implements Service on top of an MCP tool caller. Each method
// invokes the corresponding msoutlook-mcp tool with the real tool's argument
// names and decodes the JSON text payload from the MCP result.
type MCPService struct {
	caller ToolCaller

	refreshMu sync.Mutex
	refresh   *refreshCall
}

// refreshCall single-flights automatic re-authentication through
// outlook_login while concurrent tools wait for the same attempt.
type refreshCall struct {
	done chan struct{}
	err  error
}

// NewMCPService creates a typed Outlook service backed by caller.
func NewMCPService(caller ToolCaller) *MCPService {
	return &MCPService{caller: caller}
}

var _ Service = (*MCPService)(nil)

// resultText returns the text of the first "text" content block in res, or
// the text of the first block when no block is typed "text".
func resultText(res mcp.ToolResult) string {
	for _, c := range res.Content {
		if c.Type == "text" {
			return c.Text
		}
	}
	if len(res.Content) > 0 {
		return res.Content[0].Text
	}
	return ""
}

// jsonString decodes raw as a JSON string, returning "" for any other value.
func jsonString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}

// parseToolError converts an MCP error tool result into a structured *Error.
// It never returns nil. Text that is not a JSON object yields an INTERNAL_ERROR
// whose message is the raw text. Unknown or missing error codes are preserved
// as INTERNAL_ERROR.
func parseToolError(res mcp.ToolResult) error {
	text := strings.TrimSpace(resultText(res))
	if text == "" {
		return &Error{Code: CodeInternal, Message: "tool returned an error with no details"}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &raw); err != nil || raw == nil {
		return &Error{Code: CodeInternal, Message: text}
	}
	e := &Error{Code: CodeInternal}
	if code := jsonString(raw["error"]); code != "" {
		e.Code = code
	}
	e.Message = jsonString(raw["message"])
	if e.Message == "" && e.Code == CodeInternal {
		e.Message = text
	}
	if rawSuggestions, ok := raw["suggestions"]; ok {
		var items []json.RawMessage
		if json.Unmarshal(rawSuggestions, &items) == nil {
			for _, item := range items {
				if s := jsonString(item); s != "" {
					e.Suggestions = append(e.Suggestions, s)
				}
			}
		}
	}
	if rawRetryable, ok := raw["retryable"]; ok {
		var b bool
		if json.Unmarshal(rawRetryable, &b) == nil {
			e.Retryable = b
		}
	}
	e.Hint = jsonString(raw["hint"])
	return e
}

// needsAutoRefresh reports whether tool failed because Outlook's session or
// token refresh needs attention. Besides structured AUTH_REQUIRED/AUTH_EXPIRED
// errors, this recognizes refresh/browser failures such as an HTTP refresh
// failure that asks for a new SPA sign-in request.
func needsAutoRefresh(tool string, err error) bool {
	if tool == "outlook_login" || err == nil {
		return false
	}
	e, ok := err.(*Error)
	if !ok || e == nil {
		return false
	}
	if e.Code == CodeAuthRequired || e.Code == CodeAuthExpired {
		return true
	}
	msg := strings.ToLower(strings.Join(append([]string{
		e.Message, e.Hint,
	}, e.Suggestions...), " "))
	for _, needle := range []string{
		"http refresh",
		"refresh failed",
		"token refresh failed",
		"spa sign in",
		"sign in request",
		"new sign in request",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

// refreshSession forces msoutlook-mcp to refresh/re-authenticate by calling
// outlook_login with force=false. Concurrent callers share one attempt.
func (s *MCPService) refreshSession(ctx context.Context) error {
	s.refreshMu.Lock()
	if call := s.refresh; call != nil {
		s.refreshMu.Unlock()
		select {
		case <-call.done:
			return call.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	call := &refreshCall{done: make(chan struct{})}
	s.refresh = call
	s.refreshMu.Unlock()

	err := s.doRefreshSession(ctx)

	s.refreshMu.Lock()
	call.err = err
	if s.refresh == call {
		s.refresh = nil
	}
	s.refreshMu.Unlock()
	close(call.done)
	return err
}

func (s *MCPService) doRefreshSession(ctx context.Context) error {
	res, err := s.caller.CallTool(ctx, "outlook_login", map[string]any{"force": false})
	if err != nil {
		return fmt.Errorf("outlook: call outlook_login: %w", err)
	}
	login, err := decodeToolResult[LoginResult]("outlook_login", res)
	if err != nil {
		return err
	}
	switch login.Status {
	case "", "SUCCESS", "ALREADY_AUTHENTICATED":
		return nil
	default:
		return &Error{Code: CodeLoginFailed, Message: login.Message}
	}
}

// callTool calls the named MCP tool, maps tool error results, and decodes the
// success payload JSON into T. Empty success payloads return the zero value.
// On an authentication/refresh failure it asks msoutlook-mcp to refresh via
// outlook_login(force=false), then retries the interrupted tool once.
func callTool[T any](ctx context.Context, s *MCPService, tool string, args map[string]any) (T, error) {
	var zero T
	if s == nil || s.caller == nil {
		return zero, &Error{Code: CodeInternal, Message: "outlook service has no MCP caller"}
	}
	if args == nil {
		args = map[string]any{}
	}
	retry := true
	for {
		res, err := s.caller.CallTool(ctx, tool, args)
		if err != nil {
			return zero, fmt.Errorf("outlook: call %s: %w", tool, err)
		}
		out, err := decodeToolResult[T](tool, res)
		if err == nil {
			return out, nil
		}
		if retry && needsAutoRefresh(tool, err) {
			retry = false
			if refreshErr := s.refreshSession(ctx); refreshErr == nil {
				continue
			}
		}
		return zero, err
	}
}

// decodeToolResult converts an MCP tool result into a parsed error or a
// decoded success payload of type T.
func decodeToolResult[T any](tool string, res mcp.ToolResult) (T, error) {
	var zero T
	if res.IsError {
		return zero, parseToolError(res)
	}
	text := strings.TrimSpace(resultText(res))
	if text == "" {
		return zero, nil
	}
	var out T
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return zero, &Error{
			Code:    CodeInternal,
			Message: fmt.Sprintf("invalid JSON response from %s: %v", tool, err),
		}
	}
	return out, nil
}

// requireNonEmpty trims value and returns an INVALID_ARGUMENT error when the
// trimmed value is empty.
func requireNonEmpty(field, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", invalidArgument(field + " is required")
	}
	return trimmed, nil
}

func defaultInt(v, fallback int) int {
	if v == 0 {
		return fallback
	}
	return v
}

// ---------- Account, session and health ----------

// Status returns Outlook authentication and session state.
func (s *MCPService) Status(ctx context.Context) (AuthStatus, error) {
	return callTool[AuthStatus](ctx, s, "outlook_status", map[string]any{})
}

// Health returns the server diagnostic health report.
func (s *MCPService) Health(ctx context.Context) (Health, error) {
	return callTool[Health](ctx, s, "health_check", map[string]any{})
}

// Guardrails returns the active send guardrails configuration.
func (s *MCPService) Guardrails(ctx context.Context) (Guardrails, error) {
	return callTool[Guardrails](ctx, s, "guardrails_status", map[string]any{})
}

// WhoAmI returns the signed-in user's profile and inbox counts.
func (s *MCPService) WhoAmI(ctx context.Context) (Profile, error) {
	return callTool[Profile](ctx, s, "whoami", map[string]any{})
}

// Login triggers the Outlook login flow, optionally clearing local
// credentials first when force is true.
func (s *MCPService) Login(ctx context.Context, force bool) (LoginResult, error) {
	return callTool[LoginResult](ctx, s, "outlook_login", map[string]any{"force": force})
}

// ---------- Mail read and search ----------

// ListFolders returns the Outlook folder tree. maxDepth <= 0 lets the server
// apply its default depth.
func (s *MCPService) ListFolders(ctx context.Context, maxDepth int) ([]Folder, error) {
	args := map[string]any{}
	if maxDepth > 0 {
		args["max_depth"] = maxDepth
	}
	folders, err := callTool[[]Folder](ctx, s, "list_folders", args)
	if err != nil {
		return nil, err
	}
	if folders == nil {
		folders = []Folder{}
	}
	return folders, nil
}

// ListMail lists recent summaries from a mail folder.
func (s *MCPService) ListMail(ctx context.Context, opts ListMailOptions) (MailList, error) {
	folder := strings.TrimSpace(opts.Folder)
	if folder == "" {
		folder = "inbox"
	}
	args := map[string]any{
		"folder": folder,
		"limit":  defaultInt(opts.Limit, 20),
	}
	if opts.UnreadOnly {
		args["unread_only"] = true
	}
	if since := strings.TrimSpace(opts.SinceISO); since != "" {
		args["since_iso"] = since
	}
	if sortBy := strings.TrimSpace(opts.Sort); sortBy != "" {
		args["sort"] = sortBy
	}
	if cursor := strings.TrimSpace(opts.Cursor); cursor != "" {
		args["cursor"] = cursor
	}
	if mailbox := strings.TrimSpace(opts.Mailbox); mailbox != "" {
		args["mailbox"] = mailbox
	}
	res, err := callTool[MailList](ctx, s, "list_mail", args)
	if err != nil {
		return MailList{}, err
	}
	if res.Items == nil {
		res.Items = []MailSummary{}
	}
	return res, nil
}

// ReadMail reads a single message by entry ID.
func (s *MCPService) ReadMail(ctx context.Context, opts ReadMailOptions) (Mail, error) {
	entryID, err := requireNonEmpty("entry_id", opts.EntryID)
	if err != nil {
		return Mail{}, err
	}
	args := map[string]any{"entry_id": entryID}
	if opts.IncludeHTML {
		args["include_html"] = true
	}
	if opts.MaxBodyBytes > 0 {
		args["max_body_bytes"] = opts.MaxBodyBytes
	}
	if mode := strings.TrimSpace(opts.Attachments); mode != "" {
		args["attachments"] = mode
	}
	return callTool[Mail](ctx, s, "read_mail", args)
}

// SearchMail searches mail across folders.
func (s *MCPService) SearchMail(ctx context.Context, opts SearchMailOptions) (SearchResult, error) {
	query, err := requireNonEmpty("query", opts.Query)
	if err != nil {
		return SearchResult{}, err
	}
	args := map[string]any{
		"query": query,
		"limit": defaultInt(opts.Limit, 20),
	}
	if folder := strings.TrimSpace(opts.Folder); folder != "" {
		args["folder"] = folder
	}
	if cursor := strings.TrimSpace(opts.Cursor); cursor != "" {
		args["cursor"] = cursor
	}
	res, err := callTool[SearchResult](ctx, s, "search_mail", args)
	if err != nil {
		return SearchResult{}, err
	}
	if res.Items == nil {
		res.Items = []MailSummary{}
	}
	return res, nil
}

// DownloadAttachment saves an attachment by message entry ID and index into
// destDir.
func (s *MCPService) DownloadAttachment(ctx context.Context, entryID string, index int, destDir string) (AttachmentDownload, error) {
	entryID, err := requireNonEmpty("entry_id", entryID)
	if err != nil {
		return AttachmentDownload{}, err
	}
	destDir, err = requireNonEmpty("dest_dir", destDir)
	if err != nil {
		return AttachmentDownload{}, err
	}
	if index < 0 {
		return AttachmentDownload{}, invalidArgument("index must be non-negative")
	}
	args := map[string]any{
		"entry_id": entryID,
		"index":    index,
		"dest_dir": destDir,
	}
	return callTool[AttachmentDownload](ctx, s, "download_attachment", args)
}

// ---------- Mail write and actions ----------

// CreateDraft creates a draft without sending it. The draft is validated
// locally before calling the server.
func (s *MCPService) CreateDraft(ctx context.Context, opts CreateDraftOptions) (DraftResult, error) {
	if err := ValidateDraft(opts); err != nil {
		return DraftResult{}, err
	}
	to := SplitRecipients(opts.To)
	args := map[string]any{
		"to":      strings.Join(to, ", "),
		"subject": strings.TrimSpace(opts.Subject),
		"body":    strings.TrimSpace(opts.Body),
	}
	if cc := SplitRecipients(opts.Cc); len(cc) > 0 {
		args["cc"] = strings.Join(cc, ", ")
	}
	if bcc := SplitRecipients(opts.Bcc); len(bcc) > 0 {
		args["bcc"] = strings.Join(bcc, ", ")
	}
	if opts.HTML {
		args["html"] = true
	}
	if len(opts.Attachments) > 0 {
		attachments := make([]string, 0, len(opts.Attachments))
		for _, a := range opts.Attachments {
			if trimmed := strings.TrimSpace(a); trimmed != "" {
				attachments = append(attachments, trimmed)
			}
		}
		if len(attachments) > 0 {
			args["attachments"] = attachments
		}
	}
	if mailbox := strings.TrimSpace(opts.FromMailbox); mailbox != "" {
		args["from_mailbox"] = mailbox
	}
	return callTool[DraftResult](ctx, s, "create_draft", args)
}

// SendDraft sends an existing draft. confirm must be true and sending must be
// allowed by the server guardrails.
func (s *MCPService) SendDraft(ctx context.Context, entryID string, confirm bool) error {
	entryID, err := requireNonEmpty("entry_id", entryID)
	if err != nil {
		return err
	}
	_, err = callTool[struct{}](ctx, s, "send_draft", map[string]any{
		"entry_id": entryID,
		"confirm":  confirm,
	})
	return err
}

// ReplyMail replies to a message, creating a draft by default or sending when
// opts.Send is true.
func (s *MCPService) ReplyMail(ctx context.Context, opts ReplyMailOptions) (ReplyResult, error) {
	entryID, err := requireNonEmpty("entry_id", opts.EntryID)
	if err != nil {
		return ReplyResult{}, err
	}
	body, err := requireNonEmpty("body", opts.Body)
	if err != nil {
		return ReplyResult{}, err
	}
	args := map[string]any{
		"entry_id": entryID,
		"body":     body,
		"confirm":  opts.Confirm,
	}
	if opts.ReplyAll {
		args["reply_all"] = true
	}
	if opts.HTML {
		args["html"] = true
	}
	if opts.Send {
		args["send"] = true
	}
	return callTool[ReplyResult](ctx, s, "reply_mail", args)
}

// MoveMail moves a message to another folder. confirm must be true.
func (s *MCPService) MoveMail(ctx context.Context, entryID, folder string, confirm bool) error {
	entryID, err := requireNonEmpty("entry_id", entryID)
	if err != nil {
		return err
	}
	folder, err = requireNonEmpty("folder", folder)
	if err != nil {
		return err
	}
	_, err = callTool[struct{}](ctx, s, "move_mail", map[string]any{
		"entry_id": entryID,
		"folder":   folder,
		"confirm":  confirm,
	})
	return err
}

// MarkRead marks a message read (unread=false) or unread (unread=true).
// confirm must be true.
func (s *MCPService) MarkRead(ctx context.Context, entryID string, unread, confirm bool) error {
	entryID, err := requireNonEmpty("entry_id", entryID)
	if err != nil {
		return err
	}
	_, err = callTool[struct{}](ctx, s, "mark_read", map[string]any{
		"entry_id": entryID,
		"unread":   unread,
		"confirm":  confirm,
	})
	return err
}

// FlagMail sets a message's flag status. An empty flagStatus defaults to
// "flagged"; valid values are flagged, complete, and notFlagged. confirm must
// be true.
func (s *MCPService) FlagMail(ctx context.Context, entryID, flagStatus string, confirm bool) error {
	entryID, err := requireNonEmpty("entry_id", entryID)
	if err != nil {
		return err
	}
	status := strings.TrimSpace(flagStatus)
	if status == "" {
		status = "flagged"
	}
	switch status {
	case "flagged", "complete", "notFlagged":
	default:
		return invalidArgument("flag_status must be one of: flagged, complete, notFlagged")
	}
	_, err = callTool[struct{}](ctx, s, "flag_mail", map[string]any{
		"entry_id":    entryID,
		"flag_status": status,
		"confirm":     confirm,
	})
	return err
}

// ---------- Calendar read ----------

// eventListResult mirrors the list_events envelope {count, events}.
type eventListResult struct {
	Count  int     `json:"count"`
	Events []Event `json:"events"`
}

// slotsResult mirrors the find_freeslots / find_freeslots_multi envelope.
type slotsResult struct {
	Slots []FreeSlot `json:"slots"`
}

// ListEvents lists calendar events in a window around now.
func (s *MCPService) ListEvents(ctx context.Context, opts ListEventsOptions) ([]Event, error) {
	args := map[string]any{
		"days_ahead": defaultInt(opts.DaysAhead, 7),
		"days_back":  opts.DaysBack,
		"limit":      defaultInt(opts.Limit, 50),
	}
	if calendar := strings.TrimSpace(opts.Calendar); calendar != "" {
		args["calendar"] = calendar
	}
	res, err := callTool[eventListResult](ctx, s, "list_events", args)
	if err != nil {
		return nil, err
	}
	if res.Events == nil {
		return []Event{}, nil
	}
	return res.Events, nil
}

// ReadEvent reads one calendar event by entry ID.
func (s *MCPService) ReadEvent(ctx context.Context, entryID string) (EventDetail, error) {
	entryID, err := requireNonEmpty("entry_id", entryID)
	if err != nil {
		return EventDetail{}, err
	}
	return callTool[EventDetail](ctx, s, "read_event", map[string]any{
		"entry_id": entryID,
	})
}

// FindFreeSlots finds free time slots on the primary calendar.
func (s *MCPService) FindFreeSlots(ctx context.Context, opts FreeSlotsOptions) ([]FreeSlot, error) {
	args := map[string]any{
		"duration_minutes": defaultInt(opts.DurationMinutes, 30),
		"days_ahead":       defaultInt(opts.DaysAhead, 7),
		"limit":            defaultInt(opts.Limit, 10),
	}
	res, err := callTool[slotsResult](ctx, s, "find_freeslots", args)
	if err != nil {
		return nil, err
	}
	if res.Slots == nil {
		return []FreeSlot{}, nil
	}
	return res.Slots, nil
}

// FindFreeSlotsMulti finds overlapping free time slots for multiple attendees.
func (s *MCPService) FindFreeSlotsMulti(ctx context.Context, opts FreeSlotsMultiOptions) ([]FreeSlot, error) {
	attendees := SplitRecipients(strings.Join(opts.Attendees, ","))
	if len(attendees) == 0 {
		return nil, invalidArgument("at least one attendee is required")
	}
	args := map[string]any{
		"attendees":        strings.Join(attendees, ","),
		"duration_minutes": defaultInt(opts.DurationMinutes, 30),
		"days_ahead":       defaultInt(opts.DaysAhead, 7),
		"limit":            defaultInt(opts.Limit, 10),
	}
	res, err := callTool[slotsResult](ctx, s, "find_freeslots_multi", args)
	if err != nil {
		return nil, err
	}
	if res.Slots == nil {
		return []FreeSlot{}, nil
	}
	return res.Slots, nil
}

// ---------- Calendar write ----------

// CreateEventDraft creates a draft calendar event without sending invitations.
// It returns the new event's entry ID.
func (s *MCPService) CreateEventDraft(ctx context.Context, opts CreateEventDraftOptions) (string, error) {
	if err := ValidateEventDraft(opts); err != nil {
		return "", err
	}
	args := map[string]any{
		"subject": strings.TrimSpace(opts.Subject),
		"start":   strings.TrimSpace(opts.Start),
		"end":     strings.TrimSpace(opts.End),
	}
	if location := strings.TrimSpace(opts.Location); location != "" {
		args["location"] = location
	}
	if body := strings.TrimSpace(opts.Body); body != "" {
		args["body"] = body
	}
	if attendees := SplitRecipients(strings.Join(opts.Attendees, ",")); len(attendees) > 0 {
		args["attendees"] = strings.Join(attendees, ",")
	}
	res, err := callTool[struct {
		EntryID string `json:"entry_id"`
	}](ctx, s, "create_event_draft", args)
	if err != nil {
		return "", err
	}
	return res.EntryID, nil
}

// SendEventInvites sends invitations for a draft event. confirm must be true
// and sending must be allowed.
func (s *MCPService) SendEventInvites(ctx context.Context, entryID string, confirm bool) error {
	entryID, err := requireNonEmpty("entry_id", entryID)
	if err != nil {
		return err
	}
	_, err = callTool[struct{}](ctx, s, "send_event_invites", map[string]any{
		"entry_id": entryID,
		"confirm":  confirm,
	})
	return err
}

// RespondMeeting responds to a meeting invitation with accept, decline, or
// tentative. confirm must be true.
func (s *MCPService) RespondMeeting(ctx context.Context, opts RespondMeetingOptions) error {
	entryID, err := requireNonEmpty("entry_id", opts.EntryID)
	if err != nil {
		return err
	}
	response := strings.TrimSpace(opts.Response)
	if response == "" {
		return invalidArgument("response is required")
	}
	switch response {
	case "accept", "decline", "tentative":
	default:
		return invalidArgument("response must be one of: accept, decline, tentative")
	}
	args := map[string]any{
		"entry_id":      entryID,
		"response":      response,
		"send_response": opts.SendResponse,
		"confirm":       opts.Confirm,
	}
	if comment := strings.TrimSpace(opts.Comment); comment != "" {
		args["comment"] = comment
	}
	_, err = callTool[struct{}](ctx, s, "respond_meeting", args)
	return err
}

// ---------- Contacts ----------

type contactsResult struct {
	Contacts []Contact `json:"contacts"`
}

// SearchContacts searches personal and organizational contacts.
func (s *MCPService) SearchContacts(ctx context.Context, query string, limit int) ([]Contact, error) {
	query, err := requireNonEmpty("query", query)
	if err != nil {
		return nil, err
	}
	res, err := callTool[contactsResult](ctx, s, "search_contacts", map[string]any{
		"query": query,
		"limit": defaultInt(limit, 20),
	})
	if err != nil {
		return nil, err
	}
	if res.Contacts == nil {
		return []Contact{}, nil
	}
	return res.Contacts, nil
}

// GetContactDetails returns detailed information for a contact entry ID.
func (s *MCPService) GetContactDetails(ctx context.Context, entryID string) (Contact, error) {
	entryID, err := requireNonEmpty("entry_id", entryID)
	if err != nil {
		return Contact{}, err
	}
	return callTool[Contact](ctx, s, "get_contact_details", map[string]any{
		"entry_id": entryID,
	})
}

// ---------- Rules ----------

// ListRules lists inbox rules.
func (s *MCPService) ListRules(ctx context.Context) ([]Rule, error) {
	rules, err := callTool[[]Rule](ctx, s, "list_rules", map[string]any{})
	if err != nil {
		return nil, err
	}
	if rules == nil {
		rules = []Rule{}
	}
	return rules, nil
}

// CreateRule creates an inbox rule and returns its ID. confirm must be true.
func (s *MCPService) CreateRule(ctx context.Context, opts CreateRuleOptions) (string, error) {
	name, err := requireNonEmpty("name", opts.Name)
	if err != nil {
		return "", err
	}
	conditions := opts.Conditions
	if conditions == nil {
		conditions = map[string]any{}
	}
	actions := opts.Actions
	if actions == nil {
		actions = map[string]any{}
	}
	res, err := callTool[struct {
		ID string `json:"id"`
	}](ctx, s, "create_rule", map[string]any{
		"name":       name,
		"sequence":   defaultInt(opts.Sequence, 1),
		"conditions": conditions,
		"actions":    actions,
		"confirm":    opts.Confirm,
	})
	if err != nil {
		return "", err
	}
	return res.ID, nil
}

// ToggleRule enables or disables an inbox rule. confirm must be true.
func (s *MCPService) ToggleRule(ctx context.Context, ruleID string, enabled, confirm bool) error {
	ruleID, err := requireNonEmpty("rule_id", ruleID)
	if err != nil {
		return err
	}
	_, err = callTool[struct{}](ctx, s, "toggle_rule", map[string]any{
		"rule_id": ruleID,
		"enabled": enabled,
		"confirm": confirm,
	})
	return err
}

// DeleteRule deletes an inbox rule. confirm must be true.
func (s *MCPService) DeleteRule(ctx context.Context, ruleID string, confirm bool) error {
	ruleID, err := requireNonEmpty("rule_id", ruleID)
	if err != nil {
		return err
	}
	_, err = callTool[struct{}](ctx, s, "delete_rule", map[string]any{
		"rule_id": ruleID,
		"confirm": confirm,
	})
	return err
}
