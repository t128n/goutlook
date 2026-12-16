package api

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"goutlook/internal/msoutlook/types"
)

type MailRecipient struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address"`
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

func parseRecipient(r any) string {
	recipient, ok := r.(map[string]any)
	if !ok || recipient == nil {
		return ""
	}
	email := getMap(recipient, "EmailAddress", "emailAddress")
	return getString(email, "Address", "address", "Name", "name")
}

func mapRecipients(v any) []string {
	arr := asArray(v)
	out := make([]string, 0, len(arr))
	for _, r := range arr {
		if parsed := parseRecipient(r); parsed != "" {
			out = append(out, parsed)
		}
	}
	return out
}

func mapGraphMessage(msg map[string]any) map[string]any {
	importance := strings.ToLower(getString(msg, "Importance", "importance"))
	if importance == "" {
		importance = "normal"
	}
	return map[string]any{
		"entry_id":        getString(msg, "Id", "id"),
		"subject":         getString(msg, "Subject", "subject"),
		"sender_name":     senderNameFor(msg),
		"sender_address":  senderAddressFor(msg),
		"to":              mapRecipients(getAny(msg, "ToRecipients", "toRecipients")),
		"cc":              mapRecipients(getAny(msg, "CcRecipients", "ccRecipients")),
		"received_time":   getString(msg, "ReceivedDateTime", "receivedDateTime"),
		"has_attachments": coalesceBool(msg, "HasAttachments", "hasAttachments"),
		"is_read":         coalesceBool(msg, "IsRead", "isRead"),
		"importance":      importance,
		"conversation_id": getString(msg, "ConversationId", "conversationId"),
	}
}

// nestedChainField evaluates a?.P1?.C1 || a?.P2?.C1 || ... like the source expressions.
func nestedChainField(m map[string]any, parentKeys, childKeys []string) string {
	for _, parentKey := range parentKeys {
		parent := getMap(m, parentKey)
		if parent == nil {
			continue
		}
		if s := getString(parent, childKeys...); s != "" {
			return s
		}
	}
	return ""
}

// senderNameFor computes sender display name with the same fallback chain as sender_address.
func senderNameFor(msg map[string]any) string {
	from := getMap(msg, "From", "from", "Sender", "sender")
	return nestedChainField(from, []string{"EmailAddress", "emailAddress"}, []string{"Name", "name"})
}

func senderAddressFor(msg map[string]any) string {
	from := getMap(msg, "From", "from", "Sender", "sender")
	return nestedChainField(from, []string{"EmailAddress", "emailAddress"}, []string{"Address", "address"})
}

func mapGraphMessageFixed(msg map[string]any) map[string]any {
	return mapGraphMessage(msg)
}

func WhoAmI() types.Result[map[string]any] {
	userRes := GraphRequest("/me")
	if !userRes.OK {
		return types.Err[map[string]any](userRes.Err)
	}
	inboxRes := GraphRequest("/me/mailFolders/inbox")
	unread := float64(0)
	total := float64(0)
	if inboxRes.OK {
		if inboxMap, ok := inboxRes.Value.(map[string]any); ok {
			if v := coalesceNumber(inboxMap, "UnreadItemCount", "unreadItemCount"); v != nil {
				unread = asNumber(v)
			}
			if v := coalesceNumber(inboxMap, "TotalItemCount", "totalItemCount"); v != nil {
				total = asNumber(v)
			}
		}
	}
	userMap, _ := userRes.Value.(map[string]any)
	return types.Ok(map[string]any{
		"display_name": getString(userMap, "DisplayName", "displayName"),
		"email":        getString(userMap, "EmailAddress", "mail", "userPrincipalName"),
		"inbox_unread": unread,
		"inbox_total":  total,
	})
}

func copyKey(out map[string]any, outKey string, src map[string]any, srcKey string) {
	if src != nil {
		if v, ok := src[srcKey]; ok {
			out[outKey] = v
		}
	}
}

const (
	folderDefaultDepth = 3
	folderMaxDepth     = 6
	folderPageSize     = 100
	folderMaxPages     = 100
	folderSelect       = "$select=id,displayName,parentFolderId,unreadItemCount,totalItemCount"
)

func folderChildrenEndpoint(parentID string) string {
	if parentID == "" {
		return fmt.Sprintf("/me/mailFolders?$top=%d&%s", folderPageSize, folderSelect)
	}
	return fmt.Sprintf("/me/mailFolders/%s/childFolders?$top=%d&%s", encodeURIComponent(parentID), folderPageSize, folderSelect)
}

// fetchFolderItems fetches every page of a folder collection, following
// @odata.nextLink when the API paginates.
func fetchFolderItems(endpoint string) types.Result[[]any] {
	items := make([]any, 0)
	next := endpoint
	seen := map[string]bool{}
	for page := 0; page < folderMaxPages && next != ""; page++ {
		if seen[next] {
			break
		}
		seen[next] = true
		contextPath := next
		if idx := strings.IndexByte(contextPath, '?'); idx >= 0 {
			contextPath = contextPath[:idx]
		}
		res := GraphRequest(next)
		if !res.OK {
			return types.Err[[]any](res.Err)
		}
		listRes := expectGraphList(res.Value, "GET "+contextPath)
		if !listRes.OK {
			return types.Err[[]any](listRes.Err)
		}
		items = append(items, listRes.Value...)
		m, _ := res.Value.(map[string]any)
		next = getString(m, "@odata.nextLink", "@OData.NextLink")
	}
	return types.Ok(items)
}

// mapFolder converts a Graph or Exchange REST mailFolder into the flat folder
// item returned by list_folders. Both lowerCamelCase (Graph) and PascalCase
// (Outlook REST v2) field names are supported.
func mapFolder(f map[string]any, fallbackParentID string) (item map[string]any, id string, parentID string) {
	item = map[string]any{}
	id = getString(f, "id", "Id")
	name := getString(f, "displayName", "DisplayName")
	parentID = getString(f, "parentFolderId", "ParentFolderId")
	if parentID == "" {
		parentID = fallbackParentID
	}
	if id != "" {
		item["id"] = id
	}
	if name != "" {
		item["name"] = name
	}
	if v := coalesceNumber(f, "unreadItemCount", "UnreadItemCount"); v != nil {
		item["unread_count"] = v
	}
	if v := coalesceNumber(f, "totalItemCount", "TotalItemCount"); v != nil {
		item["total_count"] = v
	}
	if parentID != "" {
		item["parent_id"] = parentID
	}
	return item, id, parentID
}

// ListFolders returns the mailbox folders as a flat, depth-first list including
// child folders up to maxDepth levels (default 3, clamped to 6). Each item has
// id, name, parent_id, unread_count, and total_count.
func ListFolders(maxDepth ...int) types.Result[[]any] {
	depth := folderDefaultDepth
	if len(maxDepth) > 0 && maxDepth[0] > 0 {
		depth = maxDepth[0]
	}
	if depth > folderMaxDepth {
		depth = folderMaxDepth
	}

	folders := make([]any, 0, 32)
	seen := map[string]bool{}
	var walk func(endpoint string, level int, fallbackParentID string) *types.McpError
	walk = func(endpoint string, level int, fallbackParentID string) *types.McpError {
		res := fetchFolderItems(endpoint)
		if !res.OK {
			return res.Err
		}
		for _, raw := range res.Value {
			f, _ := raw.(map[string]any)
			item, id, _ := mapFolder(f, fallbackParentID)
			if id != "" {
				if seen[id] {
					continue
				}
				seen[id] = true
			}
			folders = append(folders, item)
			if id != "" && level < depth {
				if err := walk(folderChildrenEndpoint(id), level+1, id); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(folderChildrenEndpoint(""), 1, ""); err != nil {
		return types.Err[[]any](err)
	}
	return types.Ok(folders)
}

type ListMailOptions struct {
	Folder     string
	Limit      int
	UnreadOnly bool
	SinceISO   string
	Sort       string
	Cursor     string
}

func ListMail(options ListMailOptions) types.Result[map[string]any] {
	limit := options.Limit
	if limit == 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	folder := "inbox"
	if options.Folder != "" && strings.ToLower(options.Folder) != "inbox" {
		folder = options.Folder
	}
	orderBy := "receivedDateTime desc"
	if options.Sort == "oldest" {
		orderBy = "receivedDateTime asc"
	}
	filters := make([]string, 0)
	if options.UnreadOnly {
		filters = append(filters, "isRead eq false")
	}
	if options.SinceISO != "" {
		filters = append(filters, "receivedDateTime ge "+options.SinceISO)
	}
	pairs := []queryPair{
		{"$top", fmt.Sprintf("%d", limit)},
		{"$select", "id,subject,from,sender,toRecipients,ccRecipients,hasAttachments,isRead,receivedDateTime,importance,conversationId"},
		{"$orderby", orderBy},
	}
	if len(filters) > 0 {
		pairs = append(pairs, queryPair{"$filter", strings.Join(filters, " and ")})
	}
	if options.Cursor != "" {
		pairs = append(pairs, queryPair{"$skip", options.Cursor})
	}
	endpoint := "/me/mailFolders/" + encodeURIComponent(folder) + "/messages?" + buildQuery(pairs...)
	res := GraphRequest(endpoint)
	if !res.OK {
		return types.Err[map[string]any](res.Err)
	}
	rawMap, _ := res.Value.(map[string]any)
	rawItems := asArray(rawMap["value"])
	items := make([]any, 0, len(rawItems))
	for _, raw := range rawItems {
		msg, _ := raw.(map[string]any)
		items = append(items, mapGraphMessageFixed(msg))
	}
	nextSkip := len(items)
	if options.Cursor != "" {
		var previous int
		_, _ = fmt.Sscanf(options.Cursor, "%d", &previous)
		nextSkip = previous + len(items)
	}
	result := map[string]any{"items": items}
	if len(rawItems) >= limit {
		result["next_cursor"] = fmt.Sprintf("%d", nextSkip)
	}
	return types.Ok(result)
}

type ReadMailOptions struct {
	EntryID      string
	IncludeHTML  bool
	MaxBodyBytes int
	Attachments  string
}

func ReadMail(options ReadMailOptions) types.Result[map[string]any] {
	endpoint := "/me/messages/" + encodeURIComponent(options.EntryID) + "?$expand=attachments"
	res := GraphRequest(endpoint)
	if !res.OK {
		return types.Err[map[string]any](res.Err)
	}
	msg, _ := res.Value.(map[string]any)
	summary := mapGraphMessageFixed(msg)
	bodyObj := getMap(msg, "Body", "body")
	body := getString(bodyObj, "Content", "content")
	contentType := strings.ToLower(getString(bodyObj, "ContentType", "contentType"))
	if contentType == "html" && !options.IncludeHTML {
		body = stripHTML(body)
	}
	if options.MaxBodyBytes != 0 && jsLength(body) > options.MaxBodyBytes {
		body = jsSubstring(body, options.MaxBodyBytes)
	}
	attachmentsMode := options.Attachments
	if attachmentsMode == "" {
		attachmentsMode = "metadata"
	}
	rawAttachments := asArray(getAny(msg, "Attachments", "attachments"))
	attachments := make([]any, 0, len(rawAttachments))
	for _, raw := range rawAttachments {
		att, _ := raw.(map[string]any)
		item := map[string]any{
			"is_inline": coalesceBool(att, "IsInline", "isInline"),
		}
		if v := firstTruthyValue(att, "Id", "id"); v != nil {
			item["id"] = v
		}
		if v := firstTruthyValue(att, "Name", "name"); v != nil {
			item["name"] = v
		}
		if v := firstTruthyValue(att, "Size", "size"); v != nil {
			item["size"] = v
		}
		if v := firstTruthyValue(att, "ContentType", "contentType"); v != nil {
			item["content_type"] = v
		}
		contentBytes := getString(att, "ContentBytes", "contentBytes")
		if attachmentsMode == "base64" && contentBytes != "" {
			item["data_base64"] = contentBytes
		}
		attachments = append(attachments, item)
	}
	out := map[string]any{}
	for k, v := range summary {
		out[k] = v
	}
	out["body"] = body
	if options.IncludeHTML && contentType == "html" {
		if raw := getString(bodyObj, "Content", "content"); raw != "" {
			out["body_html"] = raw
		}
	}
	out["bcc"] = mapRecipients(getAny(msg, "BccRecipients", "bccRecipients"))
	out["attachments"] = attachments
	return types.Ok(out)
}

type SearchMailOptions struct {
	Query  string
	Folder string
	Limit  int
	Cursor string
}

func SearchMail(options SearchMailOptions) types.Result[map[string]any] {
	limit := options.Limit
	if limit == 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	query := buildQuery(
		queryPair{"$top", fmt.Sprintf("%d", limit)},
		queryPair{"$search", `"` + options.Query + `"`},
		queryPair{"$select", "id,subject,from,sender,toRecipients,ccRecipients,hasAttachments,isRead,receivedDateTime,importance,conversationId"},
	)
	res := GraphRequest("/me/messages?" + query)
	if !res.OK {
		return types.Err[map[string]any](res.Err)
	}
	rawMap, _ := res.Value.(map[string]any)
	rawItems := asArray(rawMap["value"])
	items := make([]any, 0, len(rawItems))
	for _, raw := range rawItems {
		msg, _ := raw.(map[string]any)
		items = append(items, mapGraphMessageFixed(msg))
	}
	return types.Ok(map[string]any{"items": items})
}

type DownloadAttachmentOptions struct {
	EntryID string
	Index   int
	DestDir string
}

func DownloadAttachment(options DownloadAttachmentOptions) types.Result[map[string]any] {
	endpoint := "/me/messages/" + encodeURIComponent(options.EntryID) + "/attachments"
	res := GraphRequest(endpoint)
	if !res.OK {
		return types.Err[map[string]any](res.Err)
	}
	rawMap, _ := res.Value.(map[string]any)
	attachments := asArray(rawMap["value"])
	var att map[string]any
	if options.Index >= 0 && options.Index < len(attachments) {
		att, _ = attachments[options.Index].(map[string]any)
	}
	if att == nil {
		return types.Err[map[string]any](types.CreateError(types.NotFound, fmt.Sprintf("Attachment index %d not found.", options.Index)))
	}
	contentBytes := getString(att, "contentBytes")
	if contentBytes == "" {
		return types.Err[map[string]any](types.CreateError(types.APIError, "Attachment has no raw bytes content."))
	}
	if err := os.MkdirAll(options.DestDir, 0o755); err != nil {
		return types.Err[map[string]any](types.CreateError(types.Unknown, err.Error()))
	}
	name := getString(att, "name")
	if name == "" {
		name = fmt.Sprintf("attachment_%d", options.Index)
	}
	filePath := filepath.Join(options.DestDir, name)
	decoded, err := base64.StdEncoding.DecodeString(contentBytes)
	if err != nil {
		decoded, _ = base64.RawStdEncoding.DecodeString(contentBytes)
	}
	if err := os.WriteFile(filePath, decoded, 0o644); err != nil {
		return types.Err[map[string]any](types.CreateError(types.Unknown, err.Error()))
	}
	return types.Ok(map[string]any{
		"path": filePath,
		"name": getString(att, "name"),
		"size": att["size"],
	})
}

type CreateDraftOptions struct {
	To          []string
	Subject     string
	Body        string
	Cc          []string
	Bcc         []string
	HTML        bool
	Attachments []string
}

func recipientsPayload(addresses []string) []any {
	out := make([]any, 0, len(addresses))
	for _, address := range addresses {
		out = append(out, map[string]any{"emailAddress": map[string]any{"address": address}})
	}
	return out
}

func CreateDraft(options CreateDraftOptions) types.Result[map[string]any] {
	contentType := "text"
	if options.HTML {
		contentType = "html"
	}
	payload := map[string]any{
		"subject": options.Subject,
		"body": map[string]any{
			"contentType": contentType,
			"content":     options.Body,
		},
		"toRecipients":  recipientsPayload(options.To),
		"ccRecipients":  recipientsPayload(options.Cc),
		"bccRecipients": recipientsPayload(options.Bcc),
	}
	res := GraphRequest("/me/messages", GraphRequestOptions{Method: "POST", Body: payload, HasBody: true})
	if !res.OK {
		return types.Err[map[string]any](res.Err)
	}
	resMap, _ := res.Value.(map[string]any)
	messageID := getString(resMap, "Id", "id")
	if len(options.Attachments) > 0 {
		for _, filePath := range options.Attachments {
			data, err := os.ReadFile(filePath)
			if err != nil {
				continue
			}
			encoded := base64.StdEncoding.EncodeToString(data)
			_ = GraphRequest("/me/messages/"+encodeURIComponent(messageID)+"/attachments", GraphRequestOptions{
				Method: "POST",
				Body: map[string]any{
					"@odata.type":  "#microsoft.graph.fileAttachment",
					"name":         filepath.Base(filePath),
					"contentBytes": encoded,
				},
				HasBody: true,
			})
		}
	}
	return types.Ok(map[string]any{"entry_id": messageID})
}

func SendDraft(entryID string) types.Result[struct{}] {
	res := GraphRequest("/me/messages/"+encodeURIComponent(entryID)+"/send", GraphRequestOptions{Method: "POST"})
	if !res.OK {
		return types.Err[struct{}](res.Err)
	}
	return types.Ok(struct{}{})
}

func prependHTMLBody(existingHTML, replyHTML string) string {
	if existingHTML == "" {
		return replyHTML
	}
	loc := htmlBodyOpenPattern.FindStringIndex(existingHTML)
	if loc != nil {
		insertAt := loc[1]
		return existingHTML[:insertAt] + replyHTML + "<br><br>" + existingHTML[insertAt:]
	}
	return replyHTML + "<br><br>" + existingHTML
}

var htmlBodyOpenPattern = mustRegexp(`(?i)<body[^>]*>`)

type ReplyMailOptions struct {
	EntryID  string
	Body     string
	ReplyAll bool
	HTML     bool
	Send     bool
}

func ReplyMail(options ReplyMailOptions) types.Result[map[string]any] {
	action := "createReply"
	if options.ReplyAll {
		action = "createReplyAll"
	}
	var draftRes types.Result[any]
	if options.HTML {
		draftRes = GraphRequest("/me/messages/"+encodeURIComponent(options.EntryID)+"/"+action, GraphRequestOptions{Method: "POST"})
	} else {
		draftRes = GraphRequest("/me/messages/"+encodeURIComponent(options.EntryID)+"/"+action, GraphRequestOptions{
			Method:  "POST",
			Body:    map[string]any{"comment": options.Body},
			HasBody: true,
		})
	}
	if !draftRes.OK {
		return types.Err[map[string]any](draftRes.Err)
	}
	draftMap, _ := draftRes.Value.(map[string]any)
	replyDraftID := getString(draftMap, "Id", "id")
	if options.HTML {
		bodyObj := getMap(draftMap, "Body", "body")
		existingBody := ""
		if bodyObj != nil {
			if v, ok := bodyObj["Content"]; ok && v != nil {
				if s, ok := v.(string); ok {
					existingBody = s
				}
			} else if v, ok := bodyObj["content"]; ok && v != nil {
				if s, ok := v.(string); ok {
					existingBody = s
				}
			}
		}
		updateRes := GraphRequest("/me/messages/"+encodeURIComponent(replyDraftID), GraphRequestOptions{
			Method: "PATCH",
			Body: map[string]any{
				"body": map[string]any{
					"contentType": "html",
					"content":     prependHTMLBody(existingBody, options.Body),
				},
			},
			HasBody: true,
		})
		if !updateRes.OK {
			return types.Err[map[string]any](updateRes.Err)
		}
	}
	if options.Send {
		sendRes := SendDraft(replyDraftID)
		if !sendRes.OK {
			return types.Err[map[string]any](sendRes.Err)
		}
		return types.Ok(map[string]any{"entry_id": replyDraftID, "sent": true})
	}
	return types.Ok(map[string]any{"entry_id": replyDraftID, "sent": false})
}

func MoveMail(entryID, folder string) types.Result[struct{}] {
	res := GraphRequest("/me/messages/"+encodeURIComponent(entryID)+"/move", GraphRequestOptions{
		Method:  "POST",
		Body:    map[string]any{"destinationId": folder},
		HasBody: true,
	})
	if !res.OK {
		return types.Err[struct{}](res.Err)
	}
	return types.Ok(struct{}{})
}

func MarkRead(entryID string, unread bool) types.Result[struct{}] {
	res := GraphRequest("/me/messages/"+encodeURIComponent(entryID), GraphRequestOptions{
		Method:  "PATCH",
		Body:    map[string]any{"isRead": !unread},
		HasBody: true,
	})
	if !res.OK {
		return types.Err[struct{}](res.Err)
	}
	return types.Ok(struct{}{})
}

func FlagMail(entryID, flagStatus string) types.Result[struct{}] {
	if flagStatus == "" {
		flagStatus = "flagged"
	}
	res := GraphRequest("/me/messages/"+encodeURIComponent(entryID), GraphRequestOptions{
		Method:  "PATCH",
		Body:    map[string]any{"flag": map[string]any{"flagStatus": flagStatus}},
		HasBody: true,
	})
	if !res.OK {
		return types.Err[struct{}](res.Err)
	}
	return types.Ok(struct{}{})
}
