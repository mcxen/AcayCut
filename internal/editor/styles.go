package editor

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	colorCanvasBg         = s.LightDark(s.Hex("#F5F6F8"), s.Hex("#14161A"))
	colorHeaderBg         = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#1B1E24"))
	colorHeaderVibrant    = s.LightDark(s.RGBA(255, 255, 255, 0.72), s.RGBA(27, 30, 36, 0.68))
	colorCardBg           = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#1D2026"))
	colorCardSubBg        = s.LightDark(s.Hex("#F2F4F7"), s.Hex("#262A33"))
	colorSegTrackBg       = s.LightDark(s.Hex("#EEF0F4"), s.Hex("#252932"))
	colorSegPillBg        = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#343A46"))
	colorStageBg          = s.Hex("#0B0D12")
	colorStagePill        = s.RGBA(14, 17, 23, 0.72)
	colorPlayhead         = s.Hex("#EF4444")
	colorRowActive        = s.LightDark(s.Hex("#EEF5FF"), s.Hex("#1C2C45"))
	colorSubtleText       = s.Palette.TextMuted
	colorBadgeAmberBg     = s.LightDark(s.Hex("#FEF3C7"), s.RGBA(245, 158, 11, 0.22))
	colorBadgeAmberBorder = s.LightDark(s.Hex("#F59E0B"), s.Hex("#F59E0B").Alpha(0.65))
	colorBadgeAmberText   = s.LightDark(s.Hex("#92400E"), s.Hex("#FCD34D"))
	colorBadgeCropBg      = s.LightDark(s.Hex("#DBEAFE"), s.RGBA(59, 130, 246, 0.22))
	colorBadgeCropBorder  = s.LightDark(s.Hex("#93C5FD"), s.Hex("#60A5FA").Alpha(0.55))
	colorBadgeCropText    = s.LightDark(s.Hex("#1D4ED8"), s.Hex("#93C5FD"))
	colorBadgeNeutralBg   = s.LightDark(s.Hex("#EEF2F6"), s.Hex("#2C323E"))
	colorBadgeMutedBg     = s.LightDark(s.Hex("#F3F4F6"), s.Hex("#242933"))
)

var (
	easeOutStrong = ui.CubicBezier(0.23, 1, 0.32, 1)

	trPress = &ui.Transition{
		Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: easeOutStrong},
		Pose:      true,
		Colors:    true,
	}

	trRow = &ui.Transition{
		Animation: ui.Snappy,
		Position:  true,
		Colors:    true,
		Opacity:   true,
		Pose:      true,
	}

	trTooltip = &ui.Transition{
		Animation: ui.Animation{Duration: 130 * time.Millisecond, Ease: easeOutStrong},
		Opacity:   true,
		Pose:      true,
	}
)

var (
	styleRoot = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(colorCanvasBg),
	)

	styleHeader = s.Of(
		s.Width(s.Fill),
		s.Height(56),
		s.Padding(0, 16),
		s.Gap(12),
		s.Align(s.Center),
		s.Background(colorHeaderBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
	)

	styleFooter = s.Of(
		s.Width(s.Fill),
		s.MinHeight(60),
		s.Padding(7, 16),
		s.Gap(10),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Background(colorHeaderBg),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border),
	)

	styleExportRing = s.Of(
		s.Width(44), s.Height(44),
		s.NoShrink(true),
		s.Background(s.Transparent),
		s.Align(s.Center), s.Justify(s.Center),
	)

	styleCancelExport = s.Of(
		stylePillButton,
		s.Width(108), s.Height(34),
		s.NoShrink(true), s.Justify(s.Center), s.Gap(4),
		s.Hover(s.Background(s.Palette.Danger.Alpha(0.08)), s.BorderColor(s.Palette.Danger.Alpha(0.4)), s.TextColor(s.Palette.Danger)),
		s.Pressed(s.Background(s.Palette.Danger.Alpha(0.15))),
	)

	styleWorkspace = s.Of(
		s.Width(s.Fill),
		s.Grow(1),
		s.MinHeight(0),
		s.Padding(12, 16),
		s.Gap(14),
		s.Align(s.Stretch),
	)

	styleCard = s.Of(
		s.Width(s.Fill),
		s.Padding(12),
		s.Gap(8),
		s.Radius(12),
		s.Background(colorCardBg),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)

	styleCardCompact = s.Of(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Gap(6),
		s.Radius(12),
		s.Background(colorCardBg),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)

	styleSectionTitle = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.TextColor(colorSubtleText),
	)

	styleMutedSmall = s.Of(
		s.FontSize(11),
		s.TextColor(colorSubtleText),
	)

	styleTabular = s.FontFeatures("tnum")

	styleInfoBox = s.Of(
		s.Width(s.Fill),
		s.Padding(8, 10),
		s.Radius(8),
		s.Background(colorCardSubBg),
	)

	styleStage = s.Of(
		s.Width(s.Fill),
		s.Grow(1),
		s.MinHeight(180),
		s.Radius(14),
		s.Background(colorStageBg),
		s.Overflow(s.Clip),
	)

	styleSegTrack = s.Of(
		s.Padding(3),
		s.Gap(2),
		s.Radius(999),
		s.Background(colorSegTrackBg),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Align(s.Center),
	)

	styleSegTab = s.Of(
		s.Padding(5, 14),
		s.Gap(6),
		s.Align(s.Center),
		s.Radius(999),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.TextColor(s.Palette.Text)),
		s.Pressed(s.Scale(0.97)),
		s.Checked(
			s.Background(colorSegPillBg),
			s.TextColor(s.Palette.Text),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.10)}),
		),
		ui.Animate(trPress),
	)

	stylePillButton = s.Of(
		s.Padding(5, 12),
		s.Gap(5),
		s.Align(s.Center),
		s.Radius(999),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.Background(colorCardBg),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed), s.Scale(0.97)),
		s.Disabled(s.Cursor(s.CursorDefault)),
		ui.Animate(trPress),
	)

	stylePillActive = s.Of(
		s.Background(s.Palette.Accent),
		s.BorderColor(s.Palette.Accent),
		s.TextColor(s.Palette.AccentText),
		s.Hover(s.Background(s.Palette.AccentHover), s.BorderColor(s.Palette.AccentHover)),
		s.Pressed(s.Background(s.Palette.AccentPressed), s.Scale(0.97)),
	)

	styleAspectPill = s.Of(
		stylePillButton,
		s.Checked(
			s.Background(s.Palette.Accent),
			s.BorderColor(s.Palette.Accent),
			s.TextColor(s.Palette.AccentText),
		),
	)

	styleIconBtn = s.Of(
		s.Width(30),
		s.Height(30),
		s.Padding(0),
		s.Radius(999),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed), s.Scale(0.95)),
		s.Disabled(s.Cursor(s.CursorDefault)),
		ui.Animate(trPress),
	)

	stylePlayBtn = s.Of(
		s.Width(40),
		s.Height(40),
		s.Padding(0),
		s.Radius(999),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.Accent),
		s.BorderWidth(0),
		s.TextColor(s.Palette.AccentText),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.AccentHover)),
		s.Pressed(s.Background(s.Palette.AccentPressed), s.Scale(0.95)),
		s.Disabled(s.Cursor(s.CursorDefault)),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(0, 122, 255, 0.28)}),
		ui.Animate(trPress),
	)

	stylePrimaryCTA = s.Of(
		s.Padding(8, 18),
		s.Gap(6),
		s.Align(s.Center),
		s.Radius(999),
		s.FontSize(13),
		s.FontWeight(s.Semibold),
		s.Cursor(s.CursorPointer),
		s.Pressed(s.Scale(0.97)),
		s.Disabled(s.Cursor(s.CursorDefault)),
		ui.Animate(trPress),
	)

	styleSegmentRow = s.Of(
		s.Width(s.Fill),
		s.Padding(7, 8),
		s.Gap(8),
		s.Radius(8),
		s.Align(s.Center),
		s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed), s.Scale(0.985)),
		s.Checked(s.Background(colorRowActive), s.TextColor(s.Palette.Text)),
		ui.Animate(trRow),
	)

	styleTooltip = s.Of(
		s.Radius(7),
		s.Padding(4, 8),
		s.FontSize(11),
		s.Enter(s.Opacity(0), s.Scale(0.97)),
		s.Exit(s.Opacity(0), s.Scale(0.97)),
		ui.Animate(trTooltip),
	)

	styleInspectorCol = s.Of(
		s.Width(344),
		s.MinWidth(316),
		s.MaxWidth(360),
		s.Height(s.Fill),
		s.NoShrink(true),
	)

	styleQueuePanel = s.Of(
		s.Width(252),
		s.MinWidth(224),
		s.MaxWidth(282),
		s.Height(s.Fill),
		s.Gap(10),
		s.NoShrink(true),
	)

	styleQueueRow = s.Of(
		s.Width(s.Fill),
		s.Padding(8, 8),
		s.Gap(8),
		s.Radius(8),
		s.Align(s.Center),
		s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed), s.Scale(0.985)),
		s.Checked(s.Background(colorRowActive), s.TextColor(s.Palette.Text)),
		ui.Animate(trRow),
	)

	styleTaskRow = s.Of(
		s.Width(s.Fill),
		s.Padding(5, 7),
		s.Gap(8),
		s.Radius(7),
		s.Align(s.Center),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
		s.Enter(s.Opacity(0), s.Y(-4)),
		s.Exit(s.Opacity(0)),
		ui.Animate(trRow),
	)

	styleSettingRow = s.Of(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(8),
		s.Padding(3, 0),
	)
)
