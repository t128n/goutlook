package mockmcp

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	userDisplayName = "Avery Chen"
	userEmail       = "avery.chen@contoso.com"
	mockVersion     = "0.3.1"
	guardrailPolicy = "create_draft never sends. Sending requires allow_send=true in config.json and confirm=true."
)

const (
	folderInboxID    = "folder-inbox"
	folderSentID     = "folder-sent"
	folderDraftsID   = "folder-drafts"
	folderArchiveID  = "folder-archive"
	folderWorkID     = "folder-work"
	folderProjectsID = "folder-projects"
	folderReceiptsID = "folder-receipts"
	folderDeletedID  = "folder-deleted"
)

type folder struct {
	ID       string
	Name     string
	ParentID string
}

type mailAttachment struct {
	ID          string
	Name        string
	ContentType string
	Size        int64
	IsInline    bool
	Data        []byte
}

type mail struct {
	ID             string
	Subject        string
	SenderName     string
	SenderAddress  string
	To             []string
	Cc             []string
	Bcc            []string
	ReceivedTime   time.Time
	IsRead         bool
	Importance     string
	ConversationID string
	FlagStatus     string
	Body           string
	BodyHTML       string
	FolderID       string
	Attachments    []mailAttachment
}

type attendee struct {
	Name           string
	Address        string
	ResponseStatus string
	Type           string
}

type calendarEvent struct {
	ID             string
	Subject        string
	Start          time.Time
	End            time.Time
	Location       string
	Body           string
	Organizer      string
	ResponseStatus string
	IsAllDay       bool
	IsDraft        bool
	InvitesSent    bool
	Attendees      []attendee
}

type contact struct {
	ID          string
	Name        string
	Email       string
	JobTitle    string
	Department  string
	CompanyName string
	MobilePhone string
}

type rule struct {
	ID          string
	DisplayName string
	Sequence    int
	IsEnabled   bool
	Conditions  map[string]any
	Actions     map[string]any
}

func contentTypeForName(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf":
		return "application/pdf"
	case ".csv":
		return "text/csv"
	case ".txt":
		return "text/plain"
	case ".md":
		return "text/markdown"
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".png":
		return "image/png"
	case ".json":
		return "application/json"
	default:
		return "application/octet-stream"
	}
}

func fixtureAttachment(id, name string, data []byte) mailAttachment {
	return mailAttachment{
		ID:          id,
		Name:        name,
		ContentType: contentTypeForName(name),
		Size:        int64(len(data)),
		Data:        append([]byte(nil), data...),
	}
}

func (s *Server) seedFixtures(base time.Time) {
	s.folders = []*folder{
		{ID: folderInboxID, Name: "Inbox"},
		{ID: folderSentID, Name: "Sent Items"},
		{ID: folderDraftsID, Name: "Drafts"},
		{ID: folderArchiveID, Name: "Archive"},
		{ID: folderWorkID, Name: "Work"},
		{ID: folderProjectsID, Name: "Projects", ParentID: folderWorkID},
		{ID: folderReceiptsID, Name: "Receipts"},
		{ID: folderDeletedID, Name: "Deleted Items"},
	}

	s.mails = make(map[string]*mail)
	add := func(m *mail) { s.mails[m.ID] = m }

	add(&mail{
		ID:             "m-001",
		Subject:        "Q4 budget review — final numbers",
		SenderName:     "Dana Whitfield",
		SenderAddress:  "dana.whitfield@contoso.com",
		To:             []string{userEmail},
		Cc:             []string{"marcus.lee@contoso.com"},
		ReceivedTime:   base.Add(-25 * time.Minute),
		IsRead:         false,
		Importance:     "high",
		ConversationID: "c-001",
		FlagStatus:     "notFlagged",
		FolderID:       folderInboxID,
		Body: "Hi Avery,\n\nI've attached the final Q4 budget numbers ahead of this week's review. " +
			"Please check the marketing variance column before Thursday — it is about 4% over plan.\n\nThanks,\nDana",
		Attachments: []mailAttachment{
			fixtureAttachment("att-m001-0", "q4-budget.csv", []byte("category,plan,actual,variance\nSales,420000,431500,11500\nMarketing,180000,187200,7200\nEngineering,510000,505800,-4200\nOperations,95000,93200,-1800\n")),
			fixtureAttachment("att-m001-1", "budget-notes.txt", []byte("Q4 review notes:\n- Marketing variance driven by conference sponsorship\n- Hiring freeze saved two open roles\n- Final sign-off needs CFO approval by Friday\n")),
		},
	})

	add(&mail{
		ID:             "m-002",
		Subject:        "Re: Client onboarding checklist",
		SenderName:     "Marcus Lee",
		SenderAddress:  "marcus.lee@contoso.com",
		To:             []string{userEmail},
		Cc:             []string{},
		ReceivedTime:   base.Add(-2 * time.Hour),
		IsRead:         false,
		Importance:     "normal",
		ConversationID: "c-002",
		FlagStatus:     "flagged",
		FolderID:       folderInboxID,
		Body: "Avery,\n\nI updated steps 4 and 5 of the onboarding checklist to include the new security training " +
			"and access request forms. Can you review the document before we send it to the customer?\n\nMarcus",
		Attachments: []mailAttachment{
			fixtureAttachment("att-m002-0", "onboarding-checklist.md", []byte("# Client Onboarding Checklist\n\n1. Kickoff call\n2. Signed order form\n3. Tenant provisioning\n4. Security training\n5. Access request forms\n6. Go-live review\n")),
		},
	})

	add(&mail{
		ID:             "m-003",
		Subject:        "Lunch tomorrow?",
		SenderName:     "Priya Nair",
		SenderAddress:  "priya.nair@northwind.com",
		To:             []string{userEmail},
		Cc:             []string{},
		ReceivedTime:   base.Add(-5 * time.Hour),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: "c-003",
		FlagStatus:     "notFlagged",
		FolderID:       folderInboxID,
		Body:           "Are you free for lunch tomorrow around 12:30? There's a new Thai place two blocks from your office. My treat — I want to hear how the Phoenix kickoff went.",
	})

	add(&mail{
		ID:             "m-004",
		Subject:        "Invoice #4821 overdue",
		SenderName:     "Billing",
		SenderAddress:  "billing@fabrikam.com",
		To:             []string{userEmail},
		Cc:             []string{"accounts-payable@contoso.com"},
		ReceivedTime:   base.Add(-22 * time.Hour),
		IsRead:         false,
		Importance:     "high",
		ConversationID: "c-004",
		FlagStatus:     "notFlagged",
		FolderID:       folderInboxID,
		Body: "Hello,\n\nOur records show that invoice #4821 for cloud hosting services is past due by 12 days. " +
			"The PDF copy is attached. Please remit payment or let us know if it is already in process.\n\nRegards,\nBilling Team",
		Attachments: []mailAttachment{
			fixtureAttachment("att-m004-0", "invoice-4821.pdf", []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\nInvoice: 4821\nAmount Due: 1280.00 USD\nDue Date: 2026-12-04\nService: Contoso Cloud Hosting - December\n%%EOF\n")),
		},
	})

	add(&mail{
		ID:             "m-005",
		Subject:        "Welcome to the new intranet",
		SenderName:     "IT Communications",
		SenderAddress:  "it-comms@contoso.com",
		To:             []string{"all-staff@contoso.com"},
		Cc:             []string{},
		ReceivedTime:   base.Add(-2 * 24 * time.Hour),
		IsRead:         true,
		Importance:     "low",
		ConversationID: "c-005",
		FlagStatus:     "notFlagged",
		FolderID:       folderInboxID,
		BodyHTML:       "<html><body><h1>Welcome to the new Contoso intranet</h1><p>The new intranet is live. Log in with your company account to explore the people directory, benefits, and team spaces.</p><p>Check the <b>Getting Started</b> guide for tips.</p></body></html>",
	})

	add(&mail{
		ID:             "m-006",
		Subject:        "Weekly team sync notes",
		SenderName:     "Dana Whitfield",
		SenderAddress:  "dana.whitfield@contoso.com",
		To:             []string{"finance-team@contoso.com"},
		Cc:             []string{userEmail},
		ReceivedTime:   base.Add(-3 * 24 * time.Hour),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: "c-006",
		FlagStatus:     "notFlagged",
		FolderID:       folderInboxID,
		Body:           "Team,\n\nNotes from this week's sync:\n- Budget review is scheduled for Thursday at 10:00\n- Please submit December expenses by Friday\n- Next week's sync moves to Tuesday\n\nThanks,\nDana",
	})

	add(&mail{
		ID:             "m-007",
		Subject:        "Security alert: new sign-in",
		SenderName:     "Microsoft account team",
		SenderAddress:  "no-reply@microsoft.com",
		To:             []string{userEmail},
		Cc:             []string{},
		ReceivedTime:   base.Add(-4 * 24 * time.Hour),
		IsRead:         false,
		Importance:     "normal",
		ConversationID: "c-007",
		FlagStatus:     "notFlagged",
		FolderID:       folderInboxID,
		Body:           "We detected a new sign-in to your Microsoft account from a Windows device. If this was you, no action is needed. If not, review your recent activity and change your password.",
	})

	add(&mail{
		ID:             "m-008",
		Subject:        "Holiday schedule 2027",
		SenderName:     "Sofia Alvarez",
		SenderAddress:  "hr@contoso.com",
		To:             []string{"all-staff@contoso.com"},
		Cc:             []string{},
		ReceivedTime:   base.Add(-6 * 24 * time.Hour),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: "c-008",
		FlagStatus:     "notFlagged",
		FolderID:       folderInboxID,
		Body:           "All,\n\nThe 2027 company holiday schedule is now available on the intranet. Offices will be closed on January 1, Martin Luther King Jr. Day, Memorial Day, Independence Day, Labor Day, Thanksgiving, and the winter holiday week.\n\nBest,\nSofia",
	})

	add(&mail{
		ID:             "m-009",
		Subject:        "Q4 budget review — questions",
		SenderName:     userDisplayName,
		SenderAddress:  userEmail,
		To:             []string{"dana.whitfield@contoso.com"},
		Cc:             []string{},
		ReceivedTime:   base.Add(-3 * time.Hour),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: "c-001",
		FlagStatus:     "notFlagged",
		FolderID:       folderSentID,
		Body:           "Hi Dana,\n\nTwo quick questions before the review: is the marketing variance based on committed spend, and do we expect any offsets in Q1?\n\nThanks,\nAvery",
	})

	add(&mail{
		ID:             "m-010",
		Subject:        "Re: Client onboarding checklist",
		SenderName:     userDisplayName,
		SenderAddress:  userEmail,
		To:             []string{"marcus.lee@contoso.com"},
		Cc:             []string{},
		ReceivedTime:   base.Add(-24 * time.Hour),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: "c-002",
		FlagStatus:     "notFlagged",
		FolderID:       folderSentID,
		Body:           "Hi Marcus,\n\nThanks for updating the checklist. I will review steps 4 and 5 this afternoon and add comments directly to the document.\n\nAvery",
	})

	add(&mail{
		ID:             "m-011",
		Subject:        "Project Phoenix kickoff",
		SenderName:     userDisplayName,
		SenderAddress:  userEmail,
		To:             []string{"dana.whitfield@contoso.com", "marcus.lee@contoso.com"},
		Cc:             []string{},
		ReceivedTime:   base.Add(-1 * time.Hour),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: "c-011",
		FlagStatus:     "notFlagged",
		FolderID:       folderDraftsID,
		Body:           "Hi team,\n\nDraft agenda for the Project Phoenix kickoff:\n1. Goals and success metrics\n2. Milestones and owners\n3. Dependencies and risks\n4. Next steps\n\nPlease add anything I missed before I send this out.\n\nAvery",
	})

	add(&mail{
		ID:             "m-012",
		Subject:        "2026 benefits enrollment",
		SenderName:     "Sofia Alvarez",
		SenderAddress:  "hr@contoso.com",
		To:             []string{"all-staff@contoso.com"},
		Cc:             []string{},
		ReceivedTime:   base.Add(-20 * 24 * time.Hour),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: "c-012",
		FlagStatus:     "complete",
		FolderID:       folderArchiveID,
		Body:           "Reminder: open enrollment for 2026 benefits closes at the end of the month. Review your plan selections in the benefits portal and confirm any dependent changes.",
	})

	add(&mail{
		ID:             "m-013",
		Subject:        "Conference travel itinerary",
		SenderName:     "Travel Desk",
		SenderAddress:  "travel@contoso.com",
		To:             []string{userEmail},
		Cc:             []string{},
		ReceivedTime:   base.Add(-40 * 24 * time.Hour),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: "c-013",
		FlagStatus:     "notFlagged",
		FolderID:       folderArchiveID,
		Body:           "Your travel itinerary for the industry conference is attached. Please verify your flight times and hotel confirmation number.",
		Attachments: []mailAttachment{
			fixtureAttachment("att-m013-0", "itinerary.pdf", []byte("%PDF-1.4\nItinerary\nFlight CO 1284 departs 08:15, returns CO 1289 at 19:40\nHotel: Harborview, confirmation HV-77812\n%%EOF\n")),
		},
	})

	add(&mail{
		ID:             "m-014",
		Subject:        "Phoenix milestone dependencies",
		SenderName:     "Marcus Lee",
		SenderAddress:  "marcus.lee@contoso.com",
		To:             []string{userEmail},
		Cc:             []string{"dana.whitfield@contoso.com"},
		ReceivedTime:   base.Add(-8 * time.Hour),
		IsRead:         false,
		Importance:     "high",
		ConversationID: "c-014",
		FlagStatus:     "flagged",
		FolderID:       folderWorkID,
		Body:           "Avery,\n\nAttached is the current dependency list for the Phoenix milestones. The customer portal integration is still blocked on the vendor sandbox credentials.\n\nMarcus",
		Attachments: []mailAttachment{
			fixtureAttachment("att-m014-0", "phoenix-deps.csv", []byte("milestone,owner,depends_on,status\nM1 Provisioning,IT,Vendor contract,On track\nM2 Data migration,Analytics,Legacy export,At risk\nM3 Portal integration,Engineering,Vendor sandbox,Blocked\nM4 Go-live,PMO,All milestones,Not started\n")),
		},
	})

	add(&mail{
		ID:             "m-015",
		Subject:        "Vendor contract redlines",
		SenderName:     "Elena Rossi",
		SenderAddress:  "legal@contoso.com",
		To:             []string{userEmail},
		Cc:             []string{"marcus.lee@contoso.com"},
		ReceivedTime:   base.Add(-2 * 24 * time.Hour),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: "c-015",
		FlagStatus:     "notFlagged",
		FolderID:       folderWorkID,
		Body:           "Hi Avery,\n\nLegal has reviewed the vendor contract redlines. The main open items are data residency, termination notice, and liability caps. Please let me know if you want to discuss before we respond.\n\nElena",
	})

	add(&mail{
		ID:             "m-016",
		Subject:        "Receipt: Contoso Cloud December",
		SenderName:     "Billing",
		SenderAddress:  "billing@fabrikam.com",
		To:             []string{userEmail},
		Cc:             []string{},
		ReceivedTime:   base.Add(-10 * 24 * time.Hour),
		IsRead:         true,
		Importance:     "normal",
		ConversationID: "c-016",
		FlagStatus:     "complete",
		FolderID:       folderReceiptsID,
		Body:           "Thank you for your payment. Your receipt for Contoso Cloud hosting for December is attached.",
		Attachments: []mailAttachment{
			fixtureAttachment("att-m016-0", "receipt-2026-12.txt", []byte("Receipt #R-2026-1201\nDate: 2026-12-01\nCustomer: Contoso Ltd\nAmount: 1280.00 USD\nStatus: Paid\n")),
		},
	})

	add(&mail{
		ID:             "m-017",
		Subject:        "Project Phoenix risk log",
		SenderName:     "Dana Whitfield",
		SenderAddress:  "dana.whitfield@contoso.com",
		To:             []string{userEmail},
		Cc:             []string{},
		ReceivedTime:   base.Add(-30 * time.Hour),
		IsRead:         false,
		Importance:     "normal",
		ConversationID: "c-017",
		FlagStatus:     "notFlagged",
		FolderID:       folderProjectsID,
		Body:           "Hi Avery,\n\nI started a risk log for Project Phoenix. The top risk right now is the vendor sandbox delay affecting the portal integration milestone. Could you add owners and mitigations?\n\nDana",
	})

	dayStart := time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, time.UTC)
	s.events = map[string]*calendarEvent{}
	addEvent := func(e *calendarEvent) { s.events[e.ID] = e }

	addEvent(&calendarEvent{
		ID:             "ev-001",
		Subject:        "Q1 Planning Review",
		Start:          base.Add(3 * time.Hour),
		End:            base.Add(4 * time.Hour),
		Location:       "Conference Room A",
		Body:           "Review Q1 priorities, budget, and staffing with the finance and operations leads. Please bring the latest actuals.",
		Organizer:      userEmail,
		ResponseStatus: "organizer",
		Attendees: []attendee{
			{Name: "Dana Whitfield", Address: "dana.whitfield@contoso.com", ResponseStatus: "accepted", Type: "required"},
			{Name: "Marcus Lee", Address: "marcus.lee@contoso.com", ResponseStatus: "tentative", Type: "required"},
			{Name: "Priya Nair", Address: "priya.nair@northwind.com", ResponseStatus: "none", Type: "optional"},
		},
	})
	addEvent(&calendarEvent{
		ID:             "ev-002",
		Subject:        "Design Sync",
		Start:          dayStart.Add(24*time.Hour + 10*time.Hour),
		End:            dayStart.Add(24*time.Hour + 11*time.Hour + 30*time.Minute),
		Location:       "Microsoft Teams Meeting",
		Body:           "Weekly design review for the customer portal. Agenda: onboarding flow, accessibility checklist, and open questions.",
		Organizer:      "marcus.lee@contoso.com",
		ResponseStatus: "accepted",
		Attendees: []attendee{
			{Name: userDisplayName, Address: userEmail, ResponseStatus: "accepted", Type: "required"},
			{Name: "Priya Nair", Address: "priya.nair@northwind.com", ResponseStatus: "accepted", Type: "required"},
		},
	})
	addEvent(&calendarEvent{
		ID:             "ev-003",
		Subject:        "Vendor Contract Review",
		Start:          dayStart.Add(48*time.Hour + 13*time.Hour),
		End:            dayStart.Add(48*time.Hour + 14*time.Hour + 30*time.Minute),
		Location:       "Room 12B",
		Body:           "Walk through the remaining redlines with Legal and agree on fallback positions for data residency and liability.",
		Organizer:      "elena.rossi@contoso.com",
		ResponseStatus: "tentative",
		Attendees: []attendee{
			{Name: userDisplayName, Address: userEmail, ResponseStatus: "tentative", Type: "required"},
			{Name: "Dana Whitfield", Address: "dana.whitfield@contoso.com", ResponseStatus: "none", Type: "optional"},
		},
	})
	addEvent(&calendarEvent{
		ID:             "ev-004",
		Subject:        "Customer Onboarding Kickoff",
		Start:          dayStart.Add(72*time.Hour + 14*time.Hour),
		End:            dayStart.Add(72*time.Hour + 15*time.Hour),
		Location:       "Teams",
		Body:           "Kickoff with the customer success team for the new onboarding package. We declined this slot and will reschedule.",
		Organizer:      "priya.nair@northwind.com",
		ResponseStatus: "declined",
		Attendees: []attendee{
			{Name: userDisplayName, Address: userEmail, ResponseStatus: "declined", Type: "required"},
			{Name: "Marcus Lee", Address: "marcus.lee@contoso.com", ResponseStatus: "accepted", Type: "required"},
		},
	})
	addEvent(&calendarEvent{
		ID:             "ev-005",
		Subject:        "Focus time: Q1 roadmap",
		Start:          dayStart.Add(24*time.Hour + 14*time.Hour),
		End:            dayStart.Add(24*time.Hour + 16*time.Hour),
		Location:       "",
		Body:           "Blocked time to finish the Q1 roadmap draft without interruptions.",
		Organizer:      userEmail,
		ResponseStatus: "organizer",
	})
	addEvent(&calendarEvent{
		ID:             "ev-006",
		Subject:        "1:1 with Dana",
		Start:          dayStart.Add(96*time.Hour + 11*time.Hour),
		End:            dayStart.Add(96*time.Hour + 11*time.Hour + 30*time.Minute),
		Location:       "Cafe",
		Body:           "Monthly check-in: career goals, budget team priorities, and feedback.",
		Organizer:      "dana.whitfield@contoso.com",
		ResponseStatus: "accepted",
		Attendees: []attendee{
			{Name: userDisplayName, Address: userEmail, ResponseStatus: "accepted", Type: "required"},
		},
	})
	addEvent(&calendarEvent{
		ID:             "ev-007",
		Subject:        "December Retrospective",
		Start:          dayStart.Add(-72 * time.Hour),
		End:            dayStart.Add(-72*time.Hour + 24*time.Hour),
		Location:       "Offsite",
		Body:           "All-day retrospective for December. What went well, what could improve, and actions for January.",
		Organizer:      userEmail,
		ResponseStatus: "organizer",
		IsAllDay:       true,
	})
	addEvent(&calendarEvent{
		ID:             "ev-008",
		Subject:        "All-Hands Town Hall",
		Start:          dayStart.Add(120*time.Hour + 15*time.Hour),
		End:            dayStart.Add(120*time.Hour + 16*time.Hour),
		Location:       "Auditorium",
		Body:           "Quarterly company update from leadership followed by open Q&A.",
		Organizer:      "hr@contoso.com",
		ResponseStatus: "accepted",
		Attendees: []attendee{
			{Name: userDisplayName, Address: userEmail, ResponseStatus: "accepted", Type: "required"},
			{Name: "Dana Whitfield", Address: "dana.whitfield@contoso.com", ResponseStatus: "accepted", Type: "required"},
		},
	})

	s.contacts = []*contact{
		{ID: "contact-001", Name: "Dana Whitfield", Email: "dana.whitfield@contoso.com", JobTitle: "Finance Director", Department: "Finance", CompanyName: "Contoso Ltd", MobilePhone: "+1-425-555-0101"},
		{ID: "contact-002", Name: "Marcus Lee", Email: "marcus.lee@contoso.com", JobTitle: "Program Manager", Department: "Operations", CompanyName: "Contoso Ltd", MobilePhone: "+1-425-555-0102"},
		{ID: "contact-003", Name: "Priya Nair", Email: "priya.nair@northwind.com", JobTitle: "Head of Partnerships", Department: "Partnerships", CompanyName: "Northwind Traders", MobilePhone: "+1-425-555-0103"},
		{ID: "contact-004", Name: "Elena Rossi", Email: "elena.rossi@contoso.com", JobTitle: "Legal Counsel", Department: "Legal", CompanyName: "Contoso Ltd", MobilePhone: "+1-425-555-0104"},
		{ID: "contact-005", Name: "Samira Okafor", Email: "samira.okafor@fabrikam.com", JobTitle: "Billing Manager", Department: "Accounts Receivable", CompanyName: "Fabrikam Inc", MobilePhone: "+1-425-555-0105"},
		{ID: "contact-006", Name: "Tom Becker", Email: "tom.becker@contoso.com", JobTitle: "IT Support Specialist", Department: "IT", CompanyName: "Contoso Ltd", MobilePhone: "+1-425-555-0106"},
		{ID: "contact-007", Name: "Sofia Alvarez", Email: "sofia.alvarez@contoso.com", JobTitle: "HR Business Partner", Department: "Human Resources", CompanyName: "Contoso Ltd", MobilePhone: "+1-425-555-0107"},
		{ID: "contact-008", Name: "Kenji Watanabe", Email: "kenji.watanabe@contoso.com", JobTitle: "Data Analyst", Department: "Analytics", CompanyName: "Contoso Ltd", MobilePhone: "+1-425-555-0108"},
	}

	s.rules = []*rule{
		{
			ID:          "rule-001",
			DisplayName: "Archive newsletters",
			Sequence:    1,
			IsEnabled:   true,
			Conditions:  map[string]any{"senderContains": []any{"newsletter", "digest"}},
			Actions:     map[string]any{"moveToFolder": "Archive", "markAsRead": true},
		},
		{
			ID:          "rule-002",
			DisplayName: "Prioritize leadership mail",
			Sequence:    2,
			IsEnabled:   true,
			Conditions:  map[string]any{"subjectContains": []any{"urgent", "decision required"}, "senderContains": []any{"contoso.com"}},
			Actions:     map[string]any{"markImportance": "high", "assignCategories": []any{"Priority"}},
		},
		{
			ID:          "rule-003",
			DisplayName: "Route receipts to Receipts",
			Sequence:    3,
			IsEnabled:   false,
			Conditions:  map[string]any{"senderContains": []any{"billing@fabrikam.com"}},
			Actions:     map[string]any{"moveToFolder": "Receipts"},
		},
	}

	s.draftSeq = 0
	s.replySeq = 0
	s.eventSeq = len(s.events)
	s.ruleSeq = len(s.rules)
}

func (s *Server) folderByIDLocked(id string) *folder {
	for _, f := range s.folders {
		if f.ID == id {
			return f
		}
	}
	return nil
}

func (s *Server) folderDepthLocked(f *folder) int {
	depth := 1
	seen := map[string]bool{f.ID: true}
	for f.ParentID != "" {
		if seen[f.ParentID] {
			break
		}
		seen[f.ParentID] = true
		parent := s.folderByIDLocked(f.ParentID)
		if parent == nil {
			break
		}
		f = parent
		depth++
	}
	return depth
}

func (s *Server) folderPathLocked(f *folder) string {
	parts := []string{f.Name}
	seen := map[string]bool{f.ID: true}
	for f.ParentID != "" {
		if seen[f.ParentID] {
			break
		}
		seen[f.ParentID] = true
		parent := s.folderByIDLocked(f.ParentID)
		if parent == nil {
			break
		}
		parts = append([]string{parent.Name}, parts...)
		f = parent
	}
	return strings.Join(parts, "/")
}

// resolveFolderLocked accepts a folder ID, name, full path, or well-known
// alias such as "inbox", "sent", or "drafts".
func (s *Server) resolveFolderLocked(input string) *folder {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return s.folderByIDLocked(folderInboxID)
	}
	for _, f := range s.folders {
		if strings.EqualFold(f.ID, trimmed) {
			return f
		}
	}
	for _, f := range s.folders {
		if strings.EqualFold(f.Name, trimmed) || strings.EqualFold(s.folderPathLocked(f), trimmed) {
			return f
		}
	}
	aliases := map[string]string{
		"inbox":         folderInboxID,
		"sent":          folderSentID,
		"sentitems":     folderSentID,
		"sent items":    folderSentID,
		"drafts":        folderDraftsID,
		"archive":       folderArchiveID,
		"work":          folderWorkID,
		"projects":      folderProjectsID,
		"receipts":      folderReceiptsID,
		"deleted":       folderDeletedID,
		"deleteditems":  folderDeletedID,
		"deleted items": folderDeletedID,
	}
	if id, ok := aliases[strings.ToLower(trimmed)]; ok {
		return s.folderByIDLocked(id)
	}
	return nil
}

func (s *Server) folderCountsLocked(id string) (total, unread int) {
	for _, m := range s.mails {
		if m.FolderID == id {
			total++
			if !m.IsRead {
				unread++
			}
		}
	}
	return total, unread
}

func (s *Server) folderMailsLocked(folderID string) []*mail {
	out := make([]*mail, 0, len(s.mails))
	for _, m := range s.mails {
		if m.FolderID == folderID {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].ReceivedTime.Equal(out[j].ReceivedTime) {
			return out[i].ReceivedTime.After(out[j].ReceivedTime)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Server) mailSummary(m *mail) map[string]any {
	to := append([]string{}, m.To...)
	if to == nil {
		to = []string{}
	}
	cc := append([]string{}, m.Cc...)
	if cc == nil {
		cc = []string{}
	}
	return map[string]any{
		"entry_id":        m.ID,
		"subject":         m.Subject,
		"sender_name":     m.SenderName,
		"sender_address":  m.SenderAddress,
		"to":              to,
		"cc":              cc,
		"received_time":   formatTime(m.ReceivedTime),
		"has_attachments": len(m.Attachments) > 0,
		"is_read":         m.IsRead,
		"importance":      m.Importance,
		"conversation_id": m.ConversationID,
	}
}

func (s *Server) eventSummary(e *calendarEvent) map[string]any {
	return map[string]any{
		"entry_id":        e.ID,
		"subject":         e.Subject,
		"start":           formatTime(e.Start),
		"end":             formatTime(e.End),
		"location":        e.Location,
		"organizer":       e.Organizer,
		"is_all_day":      e.IsAllDay,
		"response_status": e.ResponseStatus,
	}
}

func (s *Server) contactMap(c *contact) map[string]any {
	return map[string]any{
		"entry_id":     c.ID,
		"name":         c.Name,
		"email":        c.Email,
		"job_title":    c.JobTitle,
		"department":   c.Department,
		"company_name": c.CompanyName,
		"mobile_phone": c.MobilePhone,
	}
}

func (s *Server) ruleMap(r *rule) map[string]any {
	return map[string]any{
		"id":           r.ID,
		"display_name": r.DisplayName,
		"sequence":     r.Sequence,
		"is_enabled":   r.IsEnabled,
		"conditions":   r.Conditions,
		"actions":      r.Actions,
	}
}

func (s *Server) newDraftIDLocked() string {
	s.draftSeq++
	return fmt.Sprintf("draft-%03d", s.draftSeq)
}

func (s *Server) newReplyIDLocked() string {
	s.replySeq++
	return fmt.Sprintf("reply-%03d", s.replySeq)
}

func (s *Server) newEventIDLocked() string {
	s.eventSeq++
	return fmt.Sprintf("ev-%03d", s.eventSeq)
}

func (s *Server) newRuleIDLocked() string {
	s.ruleSeq++
	return fmt.Sprintf("rule-%03d", s.ruleSeq)
}
