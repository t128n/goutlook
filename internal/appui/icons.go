package appui

import "github.com/egoist/mygo/ui"

// icon builds a 24x24 stroked icon drawn in currentColor.
func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	icMail      = icon(`<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/>`)
	icBoard     = icon(`<rect x="3" y="4" width="5" height="16" rx="1"/><rect x="9.5" y="4" width="5" height="11" rx="1"/><rect x="16" y="4" width="5" height="14" rx="1"/>`)
	icCalendar  = icon(`<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/>`)
	icContacts  = icon(`<circle cx="12" cy="8" r="3.5"/><path d="M5 20a7 7 0 0 1 14 0"/>`)
	icRules     = icon(`<path d="M4 6h16M4 12h16M4 18h10"/><circle cx="17" cy="18" r="2.5"/>`)
	icAccount   = icon(`<circle cx="12" cy="8" r="3.5"/><path d="M4.5 20a7.5 7.5 0 0 1 15 0"/>`)
	icInbox     = icon(`<path d="M3 13h5l1.5 3h5L16 13h5"/><path d="M5 5h14l2 8v6a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-6z"/>`)
	icSent      = icon(`<path d="m3 11 18-8-8 18-2-8z"/>`)
	icDrafts    = icon(`<path d="M4 20h4l11-11-4-4L4 16z"/><path d="m13 6 4 4"/>`)
	icFolder    = icon(`<path d="M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`)
	icCompose   = icon(`<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L8 18l-4 1 1-4z"/>`)
	icReply     = icon(`<path d="M9 7 4 12l5 5"/><path d="M4 12h10a6 6 0 0 1 6 6v1"/>`)
	icReplyAll  = icon(`<path d="m7 7-5 5 5 5M12 7l-5 5 5 5"/><path d="M7 12h7a6 6 0 0 1 6 6v1"/>`)
	icFlag      = icon(`<path d="M5 21V4h13l-2.5 4.5L18 13H5"/>`)
	icMove      = icon(`<path d="M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M10 13h5m-2-2 2 2-2 2"/>`)
	icRefresh   = icon(`<path d="M20 11a8 8 0 0 0-14.9-3M4 5v3h3"/><path d="M4 13a8 8 0 0 0 14.9 3M20 19v-3h-3"/>`)
	icPaperclip = icon(`<path d="M20 11.5 11.5 20a5 5 0 0 1-7-7l8.5-8.5a3.5 3.5 0 0 1 5 5L9.5 18a2 2 0 0 1-3-3l8.5-8.5"/>`)
	icDownload  = icon(`<path d="M12 3v12m0 0-4-4m4 4 4-4"/><path d="M4 19h16"/>`)
	icPlus      = icon(`<path d="M12 5v14M5 12h14"/>`)
	icTrash     = icon(`<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13"/>`)
	icAlert     = icon(`<path d="M12 3 2.5 20h19z"/><path d="M12 9v5M12 17h.01"/>`)
	icShield    = icon(`<path d="M12 3 4 6v6c0 5 3.4 8 8 9 4.6-1 8-4 8-9V6z"/><path d="m9 12 2 2 4-4"/>`)
	icClock     = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>`)
	icPin       = icon(`<path d="M12 21s7-6.2 7-11a7 7 0 1 0-14 0c0 4.8 7 11 7 11z"/><circle cx="12" cy="10" r="2.5"/>`)
	icUsers     = icon(`<circle cx="9" cy="8" r="3"/><path d="M3 20a6 6 0 0 1 12 0"/><path d="M16 5.5a3 3 0 0 1 0 5.8M17.5 14.5A6 6 0 0 1 21 20"/>`)
	icCheck     = icon(`<path d="m5 12 4.5 4.5L19 7"/>`)
	icX         = icon(`<path d="M6 6l12 12M18 6 6 18"/>`)
	icChevron   = icon(`<path d="m9 6 6 6-6 6"/>`)
	icInfo      = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5h.01"/>`)
)
