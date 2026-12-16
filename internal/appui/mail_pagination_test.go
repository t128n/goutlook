package appui

import (
	"fmt"
	"testing"

	"goutlook/internal/outlook"
)

func TestMailLoadsAllInboxPages(t *testing.T) {
	app, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)

	const total = 230
	fake.mu.Lock()
	list := make([]outlook.MailSummary, total)
	for i := range list {
		list[i] = outlook.MailSummary{
			EntryID:       fmt.Sprintf("bulk-%03d", i),
			Subject:       fmt.Sprintf("Bulk item %03d", i),
			SenderName:    "Bulk Sender",
			SenderAddress: "bulk@example.com",
			ReceivedTime:  "2026-03-01T10:00:00Z",
			IsRead:        i%2 == 0,
		}
	}
	fake.mails["inbox"] = list
	fake.mu.Unlock()

	clickOK(t, tt, "Refresh")
	waitFor(t, tt, "inbox loads all 230 messages across pages", func() bool {
		msgs := app.mail.messages.Peek()
		return app.mail.messagesLoaded.Peek() && len(msgs) == total && !app.mail.messagesTrunc.Peek()
	})
	waitText(t, tt, "Bulk item 000")
	waitFor(t, tt, "inbox ListMail called at least 3 times (3 pages)", func() bool {
		return fake.countCall("ListMail") >= 3
	})
	assertClean(t, tt)
}
