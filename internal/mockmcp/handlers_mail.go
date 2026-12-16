package mockmcp

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func coverageFor(items []map[string]any) map[string]any {
	dates := make([]string, 0)
	for _, item := range items {
		if value, ok := item["received_time"].(string); ok && value != "" {
			dates = append(dates, value)
		}
	}
	sort.Strings(dates)
	var oldest any
	var newest any
	if len(dates) > 0 {
		oldest = dates[0]
		newest = dates[len(dates)-1]
	}
	return map[string]any{
		"oldest_received": oldest,
		"newest_received": newest,
	}
}

func parseSkipCursor(cursor string) int {
	if cursor == "" {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(cursor))
	if err != nil || n < 0 {
		panic(errInvalid("cursor must be a non-negative integer offset"))
	}
	return n
}

func sortMails(mails []*mail, order string) {
	sort.Slice(mails, func(i, j int) bool {
		if !mails[i].ReceivedTime.Equal(mails[j].ReceivedTime) {
			if order == "oldest" {
				return mails[i].ReceivedTime.Before(mails[j].ReceivedTime)
			}
			return mails[i].ReceivedTime.After(mails[j].ReceivedTime)
		}
		return mails[i].ID < mails[j].ID
	})
}

func paginateMails(all []*mail, skip, limit int) ([]*mail, string) {
	if skip < 0 {
		skip = 0
	}
	if skip > len(all) {
		skip = len(all)
	}
	end := skip + limit
	if end > len(all) {
		end = len(all)
	}
	page := all[skip:end]
	nextCursor := ""
	if end < len(all) {
		nextCursor = strconv.Itoa(end)
	}
	return page, nextCursor
}

func (s *Server) mailSummaries(mails []*mail) []map[string]any {
	items := make([]map[string]any, 0, len(mails))
	for _, m := range mails {
		items = append(items, s.mailSummary(m))
	}
	return items
}

func handleListFolders(s *Server, args map[string]any) any {
	maxDepth := integerArg(args, "max_depth", 3, 1, 6)
	_ = optionalString(args, "mailbox") // accepted for parity; the real handler ignores it
	out := make([]map[string]any, 0, len(s.folders))
	for _, f := range s.folders {
		if s.folderDepthLocked(f) > maxDepth {
			continue
		}
		total, unread := s.folderCountsLocked(f.ID)
		out = append(out, map[string]any{
			"id":           f.ID,
			"name":         f.Name,
			"parent_id":    f.ParentID,
			"unread_count": unread,
			"total_count":  total,
		})
	}
	return out
}

func handleListMail(s *Server, args map[string]any) any {
	folder := optionalString(args, "folder")
	if folder == "" {
		folder = "inbox"
	}
	limit := integerArg(args, "limit", 20, 1, 100)
	unreadOnly := booleanArg(args, "unread_only", false)
	sinceISO := optionalString(args, "since_iso")
	sortOrder := oneOfArg(args, "sort", []string{"newest", "oldest"}, "newest")
	skip := parseSkipCursor(optionalString(args, "cursor"))
	_ = optionalString(args, "mailbox")

	hasSince := false
	var sinceTime time.Time
	if sinceISO != "" {
		parsed, err := parseISOTime(sinceISO)
		if err != nil {
			panic(errInvalid("since_iso must be an ISO 8601 time"))
		}
		hasSince = true
		sinceTime = parsed
	}

	resolved := s.resolveFolderLocked(folder)
	if resolved == nil {
		panic(errNotFound(fmt.Sprintf("Folder not found: %s", folder)))
	}
	matched := make([]*mail, 0, len(s.mails))
	for _, m := range s.mails {
		if m.FolderID != resolved.ID {
			continue
		}
		if unreadOnly && m.IsRead {
			continue
		}
		if hasSince && m.ReceivedTime.Before(sinceTime) {
			continue
		}
		matched = append(matched, m)
	}
	sortMails(matched, sortOrder)
	page, nextCursor := paginateMails(matched, skip, limit)
	items := s.mailSummaries(page)
	out := map[string]any{
		"folder":    folder,
		"count":     len(items),
		"truncated": nextCursor != "",
		"coverage":  coverageFor(items),
		"items":     items,
	}
	if nextCursor != "" {
		out["next_cursor"] = nextCursor
	}
	return out
}

func handleReadMail(s *Server, args map[string]any) any {
	entryID := requireString(args, "entry_id")
	includeHTML := booleanArg(args, "include_html", false)
	maxBodyBytes := integerArg(args, "max_body_bytes", 50000, 0, 500000)
	attachmentsMode := oneOfArg(args, "attachments", []string{"none", "metadata", "base64"}, "metadata")
	m := s.mails[entryID]
	if m == nil {
		panic(errNotFound(fmt.Sprintf("Mail not found: %s", entryID)))
	}
	out := s.mailSummary(m)
	body := m.Body
	if m.BodyHTML != "" {
		if includeHTML {
			body = m.BodyHTML
		} else {
			body = stripHTML(m.BodyHTML)
		}
	}
	out["body"] = truncateBody(body, maxBodyBytes)
	if includeHTML && m.BodyHTML != "" {
		out["body_html"] = m.BodyHTML
	}
	bcc := append([]string{}, m.Bcc...)
	if bcc == nil {
		bcc = []string{}
	}
	out["bcc"] = bcc
	attachments := make([]map[string]any, 0)
	if attachmentsMode != "none" {
		for _, a := range m.Attachments {
			item := map[string]any{
				"is_inline":    a.IsInline,
				"id":           a.ID,
				"name":         a.Name,
				"size":         a.Size,
				"content_type": a.ContentType,
			}
			if attachmentsMode == "base64" && len(a.Data) > 0 {
				item["data_base64"] = base64.StdEncoding.EncodeToString(a.Data)
			}
			attachments = append(attachments, item)
		}
	}
	out["attachments"] = attachments
	out["flag_status"] = m.FlagStatus
	return out
}

func handleSearchMail(s *Server, args map[string]any) any {
	query := requireString(args, "query")
	folder := optionalString(args, "folder")
	limit := integerArg(args, "limit", 20, 1, 100)
	skip := parseSkipCursor(optionalString(args, "cursor"))

	folderID := ""
	if folder != "" {
		resolved := s.resolveFolderLocked(folder)
		if resolved == nil {
			panic(errNotFound(fmt.Sprintf("Folder not found: %s", folder)))
		}
		folderID = resolved.ID
	}
	lowerQuery := strings.ToLower(query)
	matched := make([]*mail, 0)
	for _, m := range s.mails {
		if folderID != "" && m.FolderID != folderID {
			continue
		}
		if strings.Contains(strings.ToLower(m.Subject), lowerQuery) ||
			strings.Contains(strings.ToLower(m.Body), lowerQuery) ||
			strings.Contains(strings.ToLower(m.BodyHTML), lowerQuery) ||
			strings.Contains(strings.ToLower(m.SenderName), lowerQuery) ||
			strings.Contains(strings.ToLower(m.SenderAddress), lowerQuery) {
			matched = append(matched, m)
		}
	}
	sortMails(matched, "newest")
	page, nextCursor := paginateMails(matched, skip, limit)
	items := s.mailSummaries(page)
	out := map[string]any{
		"query":     query,
		"count":     len(items),
		"truncated": nextCursor != "",
		"items":     items,
	}
	if nextCursor != "" {
		out["next_cursor"] = nextCursor
	}
	return out
}

func handleDownloadAttachment(s *Server, args map[string]any) any {
	entryID := requireString(args, "entry_id")
	index := integerArg(args, "index", 0, 0, 100)
	destDir := requireString(args, "dest_dir")
	m := s.mails[entryID]
	if m == nil {
		panic(errNotFound(fmt.Sprintf("Mail not found: %s", entryID)))
	}
	if index < 0 || index >= len(m.Attachments) {
		panic(errNotFound(fmt.Sprintf("Attachment index %d not found.", index)))
	}
	att := m.Attachments[index]
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		panic(errInternal(err.Error()))
	}
	name := att.Name
	if name == "" {
		name = fmt.Sprintf("attachment_%d", index)
	}
	filePath := filepath.Join(destDir, name)
	if err := os.WriteFile(filePath, att.Data, 0o644); err != nil {
		panic(errInternal(err.Error()))
	}
	return map[string]any{
		"path": filePath,
		"name": name,
		"size": att.Size,
	}
}

func handleCreateDraft(s *Server, args map[string]any) any {
	to := splitRecipients(requireString(args, "to"))
	cc := splitRecipients(optionalString(args, "cc"))
	bcc := splitRecipients(optionalString(args, "bcc"))
	subject := requireString(args, "subject")
	body := requireString(args, "body")
	html := booleanArg(args, "html", false)
	attachments := stringListArg(args, "attachments")
	_ = optionalString(args, "from_mailbox")

	id := s.newDraftIDLocked()
	m := &mail{
		ID:             id,
		Subject:        subject,
		SenderName:     userDisplayName,
		SenderAddress:  userEmail,
		To:             to,
		Cc:             cc,
		Bcc:            bcc,
		ReceivedTime:   s.currentTime(),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: "conv-" + id,
		FlagStatus:     "notFlagged",
		FolderID:       folderDraftsID,
	}
	if html {
		m.BodyHTML = body
	} else {
		m.Body = body
	}
	for i, path := range attachments {
		data, err := os.ReadFile(path)
		if err != nil {
			// The real server silently skips unreadable local attachments.
			continue
		}
		name := filepath.Base(path)
		m.Attachments = append(m.Attachments, mailAttachment{
			ID:          fmt.Sprintf("%s-att-%d", id, i),
			Name:        name,
			ContentType: contentTypeForName(name),
			Size:        int64(len(data)),
			Data:        data,
		})
	}
	s.mails[id] = m
	return map[string]any{
		"ok":            true,
		"entry_id":      id,
		"to":            to,
		"cc":            cc,
		"bcc":           bcc,
		"subject":       subject,
		"drafts_folder": "Drafts",
	}
}

func handleSendDraft(s *Server, args map[string]any) any {
	entryID := requireString(args, "entry_id")
	confirmed := confirmArg(args)
	if !confirmed {
		panic(errConfirmRequired("send_draft"))
	}
	if !s.allowSend {
		panic(errAllowSendDisabled())
	}
	m := s.mails[entryID]
	if m == nil {
		panic(errNotFound(fmt.Sprintf("Mail not found: %s", entryID)))
	}
	m.FolderID = folderSentID
	m.IsRead = true
	m.ReceivedTime = s.currentTime()
	return map[string]any{"ok": true, "entry_id": entryID, "sent": true}
}

func handleReplyMail(s *Server, args map[string]any) any {
	entryID := requireString(args, "entry_id")
	body := requireString(args, "body")
	replyAll := booleanArg(args, "reply_all", false)
	html := booleanArg(args, "html", false)
	send := booleanArg(args, "send", false)
	confirmed := confirmArg(args)
	if send {
		if !confirmed {
			panic(errConfirmRequired("reply_mail"))
		}
		if !s.allowSend {
			panic(errAllowSendDisabled())
		}
	}
	orig := s.mails[entryID]
	if orig == nil {
		panic(errNotFound(fmt.Sprintf("Mail not found: %s", entryID)))
	}
	to := []string{orig.SenderAddress}
	cc := []string{}
	if replyAll {
		to = append(to, orig.To...)
		to = uniqueStrings(to, userEmail)
		candidates := uniqueStrings(orig.Cc, userEmail)
		inTo := make(map[string]bool, len(to))
		for _, addr := range to {
			inTo[strings.ToLower(addr)] = true
		}
		for _, addr := range candidates {
			if !inTo[strings.ToLower(addr)] {
				cc = append(cc, addr)
			}
		}
	}
	subject := orig.Subject
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(subject)), "re:") {
		subject = "RE: " + subject
	}
	id := s.newReplyIDLocked()
	folderID := folderDraftsID
	if send {
		folderID = folderSentID
	}
	m := &mail{
		ID:             id,
		Subject:        subject,
		SenderName:     userDisplayName,
		SenderAddress:  userEmail,
		To:             to,
		Cc:             cc,
		Bcc:            []string{},
		ReceivedTime:   s.currentTime(),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: orig.ConversationID,
		FlagStatus:     "notFlagged",
		FolderID:       folderID,
	}
	if html {
		m.BodyHTML = body
	} else {
		m.Body = body
	}
	s.mails[id] = m
	return map[string]any{"ok": true, "entry_id": id, "sent": send}
}

func handleMoveMail(s *Server, args map[string]any) any {
	entryID := requireString(args, "entry_id")
	folder := requireString(args, "folder")
	confirmed := confirmArg(args)
	if !confirmed {
		panic(errConfirmRequired("move_mail"))
	}
	m := s.mails[entryID]
	if m == nil {
		panic(errNotFound(fmt.Sprintf("Mail not found: %s", entryID)))
	}
	dest := s.resolveFolderLocked(folder)
	if dest == nil {
		panic(errNotFound(fmt.Sprintf("Folder not found: %s", folder)))
	}
	m.FolderID = dest.ID
	return map[string]any{"ok": true, "entry_id": entryID, "destination_folder": folder}
}

func handleMarkRead(s *Server, args map[string]any) any {
	entryID := requireString(args, "entry_id")
	unread := booleanArg(args, "unread", false)
	confirmed := confirmArg(args)
	if !confirmed {
		panic(errConfirmRequired("mark_read"))
	}
	m := s.mails[entryID]
	if m == nil {
		panic(errNotFound(fmt.Sprintf("Mail not found: %s", entryID)))
	}
	m.IsRead = !unread
	return map[string]any{"ok": true, "entry_id": entryID, "is_read": !unread}
}

func handleFlagMail(s *Server, args map[string]any) any {
	entryID := requireString(args, "entry_id")
	flagStatus := optionalString(args, "flag_status")
	if flagStatus == "" {
		flagStatus = "flagged"
	}
	switch flagStatus {
	case "flagged", "complete", "notFlagged":
	default:
		panic(errInvalid("flag_status must be one of: flagged, complete, notFlagged"))
	}
	confirmed := confirmArg(args)
	if !confirmed {
		panic(errConfirmRequired("flag_mail"))
	}
	m := s.mails[entryID]
	if m == nil {
		panic(errNotFound(fmt.Sprintf("Mail not found: %s", entryID)))
	}
	m.FlagStatus = flagStatus
	return map[string]any{"ok": true, "entry_id": entryID, "flag_status": flagStatus}
}
