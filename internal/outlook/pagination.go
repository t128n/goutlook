package outlook

import (
	"context"
	"strings"
)

const (
	// AllMailPageSize is the page size used when loading all messages.
	// msoutlook-mcp accepts at most 100 items per list_mail call.
	AllMailPageSize = 100
	// AllMailMaxPages is a safety cap for auto-pagination (10,000 messages).
	AllMailMaxPages = 100
)

// ListAllMail loads every page of a folder, following next_cursor until the
// server reports no more messages. opts.Limit, when in 1..100, is used as the
// page size; otherwise 100 is used. Duplicate entry IDs and non-advancing
// cursors are ignored to avoid infinite loops. If the safety cap is reached,
// the returned list is marked Truncated with the next cursor.
func ListAllMail(ctx context.Context, svc Service, opts ListMailOptions) (MailList, error) {
	if svc == nil {
		return MailList{}, &Error{Code: CodeInternal, Message: "outlook service is nil"}
	}
	pageSize := opts.Limit
	if pageSize <= 0 || pageSize > AllMailPageSize {
		pageSize = AllMailPageSize
	}
	out := MailList{Folder: strings.TrimSpace(opts.Folder)}
	if out.Folder == "" {
		out.Folder = "inbox"
	}
	opts.Folder = out.Folder
	out.Items = []MailSummary{}

	seenCursor := map[string]bool{}
	seenID := map[string]bool{}
	cursor := strings.TrimSpace(opts.Cursor)
	if cursor != "" {
		seenCursor[cursor] = true
	}

	for page := 0; page < AllMailMaxPages; page++ {
		pageOpts := opts
		pageOpts.Limit = pageSize
		pageOpts.Cursor = cursor
		res, err := svc.ListMail(ctx, pageOpts)
		if err != nil {
			return MailList{}, err
		}
		if page == 0 {
			if res.Folder != "" {
				out.Folder = res.Folder
			}
			if res.Coverage != nil {
				out.Coverage = res.Coverage
			}
		}
		added := 0
		for _, item := range res.Items {
			if item.EntryID != "" {
				if seenID[item.EntryID] {
					continue
				}
				seenID[item.EntryID] = true
			}
			out.Items = append(out.Items, item)
			added++
		}

		next := strings.TrimSpace(res.NextCursor)
		if next == "" || len(res.Items) == 0 {
			out.Truncated = false
			out.NextCursor = ""
			out.Count = len(out.Items)
			return out, nil
		}
		if next == cursor || seenCursor[next] || added == 0 {
			// A broken server repeated a cursor: stop rather than loop.
			out.Truncated = res.Truncated
			out.NextCursor = next
			out.Count = len(out.Items)
			return out, nil
		}
		if page == AllMailMaxPages-1 {
			out.Truncated = true
			out.NextCursor = next
			out.Count = len(out.Items)
			return out, nil
		}
		seenCursor[next] = true
		cursor = next
	}
	out.Count = len(out.Items)
	return out, nil
}

// SearchAllMail loads every page of search results, following next_cursor.
// Servers that do not paginate search (such as msoutlook-mcp today) return one
// page and this behaves like SearchMail.
func SearchAllMail(ctx context.Context, svc Service, opts SearchMailOptions) (SearchResult, error) {
	if svc == nil {
		return SearchResult{}, &Error{Code: CodeInternal, Message: "outlook service is nil"}
	}
	pageSize := opts.Limit
	if pageSize <= 0 || pageSize > AllMailPageSize {
		pageSize = AllMailPageSize
	}
	out := SearchResult{Query: opts.Query, Items: []MailSummary{}}
	seenCursor := map[string]bool{}
	seenID := map[string]bool{}
	cursor := strings.TrimSpace(opts.Cursor)
	if cursor != "" {
		seenCursor[cursor] = true
	}
	for page := 0; page < AllMailMaxPages; page++ {
		pageOpts := opts
		pageOpts.Limit = pageSize
		pageOpts.Cursor = cursor
		res, err := svc.SearchMail(ctx, pageOpts)
		if err != nil {
			return SearchResult{}, err
		}
		added := 0
		for _, item := range res.Items {
			if item.EntryID != "" {
				if seenID[item.EntryID] {
					continue
				}
				seenID[item.EntryID] = true
			}
			out.Items = append(out.Items, item)
			added++
		}
		next := strings.TrimSpace(res.NextCursor)
		if next == "" || len(res.Items) == 0 {
			out.Truncated = false
			out.NextCursor = ""
			out.Count = len(out.Items)
			return out, nil
		}
		if next == cursor || seenCursor[next] || added == 0 {
			out.Truncated = res.Truncated
			out.NextCursor = next
			out.Count = len(out.Items)
			return out, nil
		}
		if page == AllMailMaxPages-1 {
			out.Truncated = true
			out.NextCursor = next
			out.Count = len(out.Items)
			return out, nil
		}
		seenCursor[next] = true
		cursor = next
	}
	out.Count = len(out.Items)
	return out, nil
}
