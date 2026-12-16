package appui

import s "github.com/egoist/mygo/style"

// Look shared by every screen. Colors come from s.Palette only, so the app
// follows the system light or dark theme with no extra wiring.
var (
	stRoot = s.Of(
		s.Direction(s.Horizontal),
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Stretch),
		s.Background(s.Palette.Background),
		s.FontSize(13),
		s.TextColor(s.Palette.Text),
	)

	// Left navigation rail.
	stRail = s.Of(
		s.Width(86),
		s.NoShrink(true),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
		s.Padding(12, 6, 12, 6),
		s.Gap(4),
		s.Align(s.Center),
	)
	stBrand = s.Of(
		s.Width(38), s.Height(38), s.Radius(11),
		s.Background(s.Palette.Accent),
		s.Align(s.Center), s.Justify(s.Center),
		s.Margin(0, 0, 0, 10),
	)
	stBrandText = s.Of(s.FontSize(19), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))
	stNavItem   = s.Of(
		s.Width(s.Fill),
		s.Padding(8, 4),
		s.Gap(4),
		s.Radius(9),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.FocusVisible(s.Background(s.Palette.SurfaceHover)),
	)
	stNavLabel   = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	stNavLabelOn = s.Of(s.FontSize(11), s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold), s.SingleLine(true))

	// Main column: header, banner, screen content.
	stMain   = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Background(s.Palette.Background))
	stHeader = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(10),
		s.Padding(10, 16),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
		s.NoShrink(true),
	)
	stScreenTitle = s.Of(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true))
	stProfileName = s.Of(s.FontWeight(s.Semibold), s.SingleLine(true))
	stProfileMail = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))

	stBanner = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(8, 16),
		s.Background(s.Palette.Danger.Alpha(0.12)),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Danger.Alpha(0.35)),
		s.NoShrink(true),
	)
	stBannerText = s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1), s.MinWidth(0))

	// Cards, fields, buttons.
	stCard = s.Of(
		s.Padding(16),
		s.Gap(10),
		s.Radius(10),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)
	stCardTitle  = s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.SingleLine(true))
	stMuted      = s.Of(s.TextColor(s.Palette.TextMuted))
	stSmall      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	stSmallText  = s.Of(s.FontSize(12))
	stFieldLabel = s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
	stFieldErr   = s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger))
	stHint       = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	stMono       = s.Of(s.Font("monospace"), s.FontSize(12))
	stBtnCompact = s.Of(s.Padding(4, 10), s.FontSize(12), s.Radius(6))
	stBtnDanger  = s.Of(s.Padding(4, 10), s.FontSize(12), s.Radius(6), s.TextColor(s.Palette.Danger))

	stSidebar = s.Of(
		s.Width(196),
		s.NoShrink(true),
		s.MinHeight(0),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	stListPane = s.Of(
		s.Width(310),
		s.NoShrink(true),
		s.MinHeight(0),
		s.Background(s.Palette.Background),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	stPaneHeader = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(10, 12),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
		s.NoShrink(true),
	)
	stPaneTitle = s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1), s.MinWidth(0))

	stRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(8, 10),
		s.Radius(8),
		s.MinWidth(0),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	stRowSelected = s.Of(
		s.Background(s.Palette.Accent.Alpha(0.13)),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))),
	)
	stFolderRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(6),
		s.Padding(6, 8),
		s.Radius(7),
		s.MinWidth(0),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	stEmpty = s.Of(
		s.Grow(1),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(8),
		s.Padding(24),
	)
	stEmptyTitle = s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
	stEmptyBody  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(320))

	stErrorBox = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(10, 12),
		s.Radius(8),
		s.Background(s.Palette.Danger.Alpha(0.10)),
	)
	stErrorText = s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1), s.MinWidth(0))

	stDetail    = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Background(s.Palette.Background))
	stDetailPad = s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Padding(16, 18), s.Gap(12))

	stMsgRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Start),
		s.Gap(8),
		s.Padding(8, 10),
		s.Radius(8),
		s.MinWidth(0),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	stUnreadDot = s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Palette.Accent), s.NoShrink(true), s.Margin(3, 0, 0, 0))
	stDayHeader = s.Of(
		s.Padding(8, 4, 4, 4),
		s.FontSize(11),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.TextMuted),
		s.Background(s.Palette.Background),
	)

	// Board (Kanban over mail folders).
	stBoardToolbar = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(10),
		s.Padding(8, 14),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
		s.NoShrink(true),
	)
	stBoardRow = s.Of(
		s.Direction(s.Horizontal),
		s.Grow(1),
		s.Width(s.Fill),
		s.MinWidth(0),
		s.MinHeight(0),
		s.Overflow(s.ScrollX),
		s.Gap(12),
		s.Padding(12),
		s.Align(s.Stretch),
	)
	stBoardColumn = s.Of(
		s.Width(280),
		s.MinWidth(280),
		s.Height(s.Fill),
		s.MinHeight(0),
		s.NoShrink(true),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(10),
	)
	stBoardCard = s.Of(
		s.Gap(6),
		s.Padding(10),
		s.Radius(8),
		s.MinWidth(0),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
)
