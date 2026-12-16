package appui

import (
	"reflect"
	"testing"

	"goutlook/internal/outlook"
	"pgregory.net/rapid"
)

func TestDefaultBoardColumnsFixtures(t *testing.T) {
	folders := []outlook.Folder{
		{ID: "inbox", Name: "Inbox"},
		{ID: "sent", Name: "Sent Items"},
		{ID: "drafts", Name: "Drafts"},
		{ID: "archive", Name: "Archive"},
		{ID: "work", Name: "Work"},
		{ID: "projects", Name: "Projects", ParentID: "work"},
		{ID: "receipts", Name: "Receipts"},
		{ID: "deleted", Name: "Deleted Items"},
	}
	got := defaultBoardColumns(folders)
	var ids []string
	for _, f := range got {
		ids = append(ids, f.ID)
	}
	want := []string{"inbox", "archive", "work", "receipts"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("defaultBoardColumns ids = %v, want %v", ids, want)
	}

	// Cap at five total, Inbox first.
	var many []outlook.Folder
	many = append(many, outlook.Folder{ID: "inbox", Name: "Inbox"})
	for i := 0; i < 8; i++ {
		many = append(many, outlook.Folder{ID: "f" + string(rune('a'+i)), Name: "Folder " + string(rune('A'+i))})
	}
	got = defaultBoardColumns(many)
	if len(got) != 5 || got[0].ID != "inbox" {
		t.Fatalf("capped defaults = %+v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].ID != many[i].ID {
			t.Fatalf("capped order at %d = %q, want %q", i, got[i].ID, many[i].ID)
		}
	}

	// No Inbox: first non-system top-level folders.
	noInbox := []outlook.Folder{
		{ID: "sent", Name: "Sent"},
		{ID: "a", Name: "Alpha"},
		{ID: "nested", Name: "Nested", ParentID: "a"},
		{ID: "b", Name: "Beta"},
	}
	got = defaultBoardColumns(noInbox)
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("no-inbox defaults = %+v", got)
	}

	// Duplicate Inbox entries are deduped.
	dupInbox := []outlook.Folder{
		{ID: "inbox", Name: "Inbox"},
		{ID: "x", Name: "inbox"},
		{ID: "archive", Name: "Archive"},
	}
	got = defaultBoardColumns(dupInbox)
	if len(got) != 2 || got[0].ID != "inbox" || got[1].ID != "archive" {
		t.Fatalf("duplicate inbox defaults = %+v", got)
	}

	// Only system folders and no Inbox: fallback to top-level folders.
	onlySystem := []outlook.Folder{
		{ID: "sent", Name: "Sent Items"},
		{ID: "drafts", Name: "Drafts"},
		{ID: "deleted", Name: "Deleted Items"},
	}
	got = defaultBoardColumns(onlySystem)
	if len(got) != 3 || got[0].ID != "sent" {
		t.Fatalf("system fallback defaults = %+v", got)
	}

	// Only nested folders: no top-level default columns.
	if got := defaultBoardColumns([]outlook.Folder{{ID: "p", Name: "Projects", ParentID: "work"}}); len(got) != 0 {
		t.Fatalf("nested-only defaults = %+v, want empty", got)
	}
}

func TestDefaultBoardColumnsProperties(t *testing.T) {
	names := []string{
		"Inbox", "inbox", "INBOX",
		"Sent", "Sent Items", "Drafts", "Draft",
		"Deleted Items", "Junk Email", "Outbox",
		"Conversation History", "RSS Feeds", "Sync Issues",
		"Archive", "Work", "Projects", "Receipts", "Notes", "Client",
	}
	ids := []string{"id-0", "id-1", "id-2", "id-3", "id-4", "id-5", "id-6", "id-7"}
	parents := []string{"", "", "", "id-0", "id-1", "parent-x"}

	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(0, 14).Draw(t, "n")
		folders := make([]outlook.Folder, 0, n)
		for i := 0; i < n; i++ {
			folders = append(folders, outlook.Folder{
				ID:       rapid.SampledFrom(ids).Draw(t, "id"),
				Name:     rapid.SampledFrom(names).Draw(t, "name"),
				ParentID: rapid.SampledFrom(parents).Draw(t, "parent"),
			})
		}
		out := defaultBoardColumns(folders)

		if len(out) > 5 {
			t.Fatalf("got %d columns, want at most 5: %+v", len(out), out)
		}
		seen := map[string]bool{}
		inboxCount := 0
		for _, f := range out {
			if f.ID != "" {
				if seen[f.ID] {
					t.Fatalf("duplicate folder ID %q in %+v", f.ID, out)
				}
				seen[f.ID] = true
			}
			if isInboxFolder(f) {
				inboxCount++
			}
			found := false
			for _, in := range folders {
				if reflect.DeepEqual(in, f) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("output folder %+v is not an input folder", f)
			}
		}
		if inboxCount > 1 {
			t.Fatalf("Inbox appears %d times in %+v", inboxCount, out)
		}

		hasInbox := false
		hasNonSystemTop := false
		hasTop := false
		for _, f := range folders {
			if isInboxFolder(f) {
				hasInbox = true
			}
			if f.ParentID == "" {
				hasTop = true
				if !isInboxFolder(f) && !isSystemFolderName(f.Name) {
					hasNonSystemTop = true
				}
			}
		}
		if hasInbox {
			if len(out) == 0 || !isInboxFolder(out[0]) {
				t.Fatalf("Inbox present but not first: %+v from %+v", out, folders)
			}
		}
		if len(out) > 0 && !hasInbox && !hasNonSystemTop {
			// Fallback path: only system top-level folders were available.
		}
		for _, f := range out {
			if isSystemFolderName(f.Name) {
				if hasInbox || hasNonSystemTop {
					t.Fatalf("system folder %q included although non-system/Inbox exists: out=%+v in=%+v", f.Name, out, folders)
				}
			}
		}
		if (hasInbox || hasTop) && len(out) == 0 {
			t.Fatalf("folders have top-level entries but defaults are empty: %+v", folders)
		}
	})
}
