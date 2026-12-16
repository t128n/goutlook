package outlook

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"pgregory.net/rapid"
)

// pagingService embeds Service so only ListMail/SearchMail need implementations.
type pagingService struct {
	Service
	list   func(opts ListMailOptions) (MailList, error)
	search func(opts SearchMailOptions) (SearchResult, error)
}

func (p *pagingService) ListMail(ctx context.Context, opts ListMailOptions) (MailList, error) {
	if p.list == nil {
		return MailList{}, errors.New("unexpected ListMail call")
	}
	return p.list(opts)
}

func (p *pagingService) SearchMail(ctx context.Context, opts SearchMailOptions) (SearchResult, error) {
	if p.search == nil {
		return SearchResult{}, errors.New("unexpected SearchMail call")
	}
	return p.search(opts)
}

func mails(ids ...string) []MailSummary {
	out := make([]MailSummary, len(ids))
	for i, id := range ids {
		out[i] = MailSummary{EntryID: id, Subject: "Subject " + id}
	}
	return out
}

func TestListAllMailFollowsAllPages(t *testing.T) {
	ctx := context.Background()
	pages := []MailList{
		{Folder: "inbox", Items: mails("m1", "m2"), Truncated: true, NextCursor: "2"},
		{Folder: "inbox", Items: mails("m3", "m4"), Truncated: true, NextCursor: "4"},
		{Folder: "inbox", Items: mails("m5"), Truncated: false},
	}
	var gotLimits []int
	svc := &pagingService{list: func(opts ListMailOptions) (MailList, error) {
		gotLimits = append(gotLimits, opts.Limit)
		idx := 0
		if opts.Cursor != "" {
			idx, _ = strconv.Atoi(opts.Cursor)
			idx /= 2
		}
		if idx >= len(pages) {
			return MailList{Folder: "inbox"}, nil
		}
		return pages[idx], nil
	}}
	res, err := ListAllMail(ctx, svc, ListMailOptions{Folder: "inbox"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 5 || res.Count != 5 || res.Truncated || res.NextCursor != "" {
		t.Fatalf("res = %+v", res)
	}
	for i, it := range res.Items {
		if want := fmt.Sprintf("m%d", i+1); it.EntryID != want {
			t.Fatalf("item %d = %q, want %q", i, it.EntryID, want)
		}
	}
	for i, limit := range gotLimits {
		if limit != AllMailPageSize {
			t.Fatalf("page %d limit = %d, want %d", i, limit, AllMailPageSize)
		}
	}
}

func TestListAllMailPageSizeAndSafety(t *testing.T) {
	ctx := context.Background()
	t.Run("custom page size in range", func(t *testing.T) {
		var seen []int
		svc := &pagingService{list: func(opts ListMailOptions) (MailList, error) {
			seen = append(seen, opts.Limit)
			if opts.Cursor == "" {
				return MailList{Folder: "inbox", Items: mails("a", "b"), Truncated: true, NextCursor: "2"}, nil
			}
			return MailList{Folder: "inbox", Items: mails("c")}, nil
		}}
		res, err := ListAllMail(ctx, svc, ListMailOptions{Folder: "inbox", Limit: 2})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Items) != 3 || len(seen) != 2 || seen[0] != 2 || seen[1] != 2 {
			t.Fatalf("items=%d limits=%v", len(res.Items), seen)
		}
	})
	t.Run("empty page at exact end stops", func(t *testing.T) {
		calls := 0
		svc := &pagingService{list: func(opts ListMailOptions) (MailList, error) {
			calls++
			if opts.Cursor == "" {
				return MailList{Folder: "inbox", Items: mails("a", "b"), Truncated: true, NextCursor: "2"}, nil
			}
			// Real msoutlook-mcp can hand out a cursor at an exact page boundary.
			return MailList{Folder: "inbox", Items: nil, Truncated: false}, nil
		}}
		res, err := ListAllMail(ctx, svc, ListMailOptions{Folder: "inbox"})
		if err != nil {
			t.Fatal(err)
		}
		if calls != 2 || len(res.Items) != 2 || res.Truncated {
			t.Fatalf("calls=%d res=%+v", calls, res)
		}
	})
	t.Run("repeated cursor stops", func(t *testing.T) {
		calls := 0
		svc := &pagingService{list: func(opts ListMailOptions) (MailList, error) {
			calls++
			return MailList{Folder: "inbox", Items: mails("a"), Truncated: true, NextCursor: "x"}, nil
		}}
		res, err := ListAllMail(ctx, svc, ListMailOptions{Folder: "inbox"})
		if err != nil {
			t.Fatal(err)
		}
		if calls != 2 || len(res.Items) != 1 {
			t.Fatalf("calls=%d items=%d", calls, len(res.Items))
		}
	})
	t.Run("duplicate pages stop", func(t *testing.T) {
		calls := 0
		svc := &pagingService{list: func(opts ListMailOptions) (MailList, error) {
			calls++
			return MailList{Folder: "inbox", Items: mails("a", "b"), Truncated: true, NextCursor: strconv.Itoa(calls)}, nil
		}}
		res, err := ListAllMail(ctx, svc, ListMailOptions{Folder: "inbox"})
		if err != nil {
			t.Fatal(err)
		}
		if calls != 2 || len(res.Items) != 2 {
			t.Fatalf("calls=%d items=%d", calls, len(res.Items))
		}
	})
	t.Run("dedupes entry ids", func(t *testing.T) {
		svc := &pagingService{list: func(opts ListMailOptions) (MailList, error) {
			if opts.Cursor == "" {
				return MailList{Folder: "inbox", Items: mails("a", "b"), Truncated: true, NextCursor: "2"}, nil
			}
			return MailList{Folder: "inbox", Items: mails("b", "c")}, nil
		}}
		res, err := ListAllMail(ctx, svc, ListMailOptions{Folder: "inbox"})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Items) != 3 || res.Items[0].EntryID != "a" || res.Items[1].EntryID != "b" || res.Items[2].EntryID != "c" {
			t.Fatalf("items = %+v", res.Items)
		}
	})
	t.Run("page error aborts", func(t *testing.T) {
		boom := errors.New("boom")
		svc := &pagingService{list: func(opts ListMailOptions) (MailList, error) {
			if opts.Cursor == "" {
				return MailList{Folder: "inbox", Items: mails("a"), Truncated: true, NextCursor: "1"}, nil
			}
			return MailList{}, boom
		}}
		_, err := ListAllMail(ctx, svc, ListMailOptions{Folder: "inbox"})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("unicode and empty folder default", func(t *testing.T) {
		svc := &pagingService{list: func(opts ListMailOptions) (MailList, error) {
			if opts.Folder != "inbox" {
				t.Fatalf("folder = %q, want inbox", opts.Folder)
			}
			return MailList{Folder: "inbox", Items: []MailSummary{}}, nil
		}}
		res, err := ListAllMail(ctx, svc, ListMailOptions{})
		if err != nil || res.Folder != "inbox" || len(res.Items) != 0 || res.Items == nil {
			t.Fatalf("res=%+v err=%v", res, err)
		}
	})
}

func TestSearchAllMailFollowsAllPages(t *testing.T) {
	ctx := context.Background()
	pages := []SearchResult{
		{Query: "q", Items: mails("s1", "s2"), Truncated: true, NextCursor: "2"},
		{Query: "q", Items: mails("s3")},
	}
	svc := &pagingService{search: func(opts SearchMailOptions) (SearchResult, error) {
		idx := 0
		if opts.Cursor != "" {
			idx, _ = strconv.Atoi(opts.Cursor)
			idx--
		}
		return pages[idx], nil
	}}
	res, err := SearchAllMail(ctx, svc, SearchMailOptions{Query: "q"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 3 || res.Count != 3 || res.Truncated || res.Query != "q" {
		t.Fatalf("res = %+v", res)
	}
}

func TestListAllMailProperty(t *testing.T) {
	ctx := context.Background()
	rapid.Check(t, func(t *rapid.T) {
		nPages := rapid.IntRange(1, 8).Draw(t, "pages")
		pageIDs := make([][]string, nPages)
		total := 0
		for p := 0; p < nPages; p++ {
			n := rapid.IntRange(1, 6).Draw(t, "page-items")
			for i := 0; i < n; i++ {
				pageIDs[p] = append(pageIDs[p], fmt.Sprintf("p%d-m%d", p, i))
			}
			total += n
		}
		calls := 0
		svc := &pagingService{list: func(opts ListMailOptions) (MailList, error) {
			idx := 0
			if opts.Cursor != "" {
				idx, _ = strconv.Atoi(opts.Cursor)
			}
			if idx >= nPages {
				t.Fatalf("cursor %q out of range", opts.Cursor)
			}
			calls++
			res := MailList{Folder: "inbox", Items: mails(pageIDs[idx]...), Count: len(pageIDs[idx])}
			if idx+1 < nPages {
				res.Truncated = true
				res.NextCursor = strconv.Itoa(idx + 1)
			}
			return res, nil
		}}
		res, err := ListAllMail(ctx, svc, ListMailOptions{Folder: "inbox"})
		if err != nil {
			t.Fatal(err)
		}
		if calls != nPages {
			t.Fatalf("calls=%d want %d", calls, nPages)
		}
		if len(res.Items) != total || res.Count != total || res.Truncated || res.NextCursor != "" {
			t.Fatalf("items=%d count=%d total=%d truncated=%v next=%q", len(res.Items), res.Count, total, res.Truncated, res.NextCursor)
		}
		seen := map[string]bool{}
		var want []string
		for _, ids := range pageIDs {
			want = append(want, ids...)
		}
		for i, it := range res.Items {
			if seen[it.EntryID] {
				t.Fatalf("duplicate item %s", it.EntryID)
			}
			seen[it.EntryID] = true
			if it.EntryID != want[i] {
				t.Fatalf("item %d = %q, want %q", i, it.EntryID, want[i])
			}
		}
	})
}
