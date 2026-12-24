package editor

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	colorCanvasBg         = s.LightDark(s.Hex("#F3F5F8"), s.Hex("#14171E"))
	colorHeaderBg         = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#1B1F27"))
	colorHeaderVibrant    = s.LightDark(s.RGBA(255, 255, 255, 0.34), s.RGBA(20, 23, 30, 0.34))
	colorDrawerBg         = s.LightDark(s.Hex("#F8FAFC"), s.Hex("#1A1D25"))
	colorDrawerVibrant    = s.LightDark(s.RGBA(248, 250, 252, 0.46), s.RGBA(22, 25, 34, 0.48))
	colorCardBg           = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#222630"))
	colorCardSubBg        = s.LightDark(s.Hex("#F2F4F7"), s.Hex("#2A2F3B"))
	colorGlassCardBg      = s.LightDark(s.RGBA(255, 255, 255, 0.44), s.RGBA(18, 22, 32, 0.42))
	colorGlassSubBg       = s.LightDark(s.RGBA(15, 23, 42, 0.045), s.RGBA(14, 18, 26, 0.44))
	colorGlassBorder      = s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(255, 255, 255, 0.11))
	colorGlassPillBg      = s.LightDark(s.RGBA(255, 255, 255, 0.56), s.RGBA(255, 255, 255, 0.08))
	colorGlassDrawerTint  = s.LightDark(s.RGBA(255, 255, 255, 0.46), s.RGBA(14, 18, 26, 0.48))
	colorSegTrackBg       = s.LightDark(s.Hex("#EEF0F4"), s.Hex("#252932"))
	colorSegPillBg        = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#343A46"))
	colorStageBg          = s.LightDark(s.Hex("#E7EAF0"), s.Hex("#13161D"))
	colorCheckerA         = s.LightDark(s.Hex("#E7EAF0"), s.Hex("#14171F"))
	colorCheckerB         = s.LightDark(s.Hex("#EEF1F6"), s.Hex("#1B1F29"))
	colorCheckerVibrant   = s.LightDark(s.RGBA(15, 23, 42, 0.045), s.RGBA(255, 255, 255, 0.045))
	colorStagePill        = s.RGBA(14, 17, 23, 0.78)
	colorPlayhead         = s.Hex("#EF4444")
	colorTrimYellow       = s.Hex("#FACC15")
	colorTrimYellowInk    = s.RGBA(27, 23, 5, 0.62)
	colorRowActive        = s.LightDark(s.RGBA(59, 130, 246, 0.14), s.RGBA(59, 130, 246, 0.24))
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

	trDrawer = &ui.Transition{
		Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: easeOutStrong},
		Opacity:   true,
		Pose:      true,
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
		s.Height(44),
		s.Padding(0, 12),
		s.Gap(10),
		s.Align(s.Center),
		s.Background(colorHeaderBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
	)

	styleFooter = s.Of(
		s.Width(s.Fill),
		s.Padding(6, 14, 12, 14),
		s.Gap(10),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Background(s.Transparent),
		s.NoShrink(true),
	)

	styleGlassDockPill = s.Of(
		s.Padding(5, 8),
		s.Gap(3),
		s.Align(s.Center),
		s.Radius(20),
		s.Background(s.Transparent),
		s.NoShrink(true),
	)

	styleExportRing = s.Of(
		s.Width(36), s.Height(36),
		s.NoShrink(true),
		s.Background(s.Transparent),
		s.Align(s.Center), s.Justify(s.Center),
	)

	styleCancelExport = s.Of(
		stylePillButton,
		s.Width(96), s.Height(30),
		s.NoShrink(true), s.Justify(s.Center), s.Gap(4),
		s.Hover(s.Background(s.Palette.Danger.Alpha(0.08)), s.BorderColor(s.Palette.Danger.Alpha(0.4)), s.TextColor(s.Palette.Danger)),
		s.Pressed(s.Background(s.Palette.Danger.Alpha(0.15))),
	)

	styleWorkspace = s.Of(
		s.Width(s.Fill),
		s.Grow(1),
		s.MinHeight(0),
		s.Overflow(s.Clip),
	)

	styleDrawerLeft = s.Of(
		s.Width(264),
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Background(colorDrawerBg),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	)

	styleDrawerLeftOverlay = s.Of(
		s.Width(264),
		s.NoShrink(true),
		s.Position(s.Absolute),
		s.Top(8), s.Bottom(72), s.Left(8),
		s.Radius(14),
		s.Overflow(s.Clip),
		s.Background(s.Transparent),
		s.ZIndex(20),
		s.Enter(s.Opacity(0), s.X(-24)),
		s.Exit(s.Opacity(0), s.X(-24)),
		ui.Animate(trDrawer),
	)

	styleDrawerRight = s.Of(
		s.Width(332),
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Background(colorDrawerBg),
		s.BorderWidth(0, 0, 0, 1),
		s.BorderColor(s.Palette.Border),
	)

	styleDrawerRightOverlay = s.Of(
		s.Width(332),
		s.NoShrink(true),
		s.Position(s.Absolute),
		s.Top(8), s.Bottom(72), s.Right(8),
		s.Radius(14),
		s.Overflow(s.Clip),
		s.Background(s.Transparent),
		s.ZIndex(20),
		s.Enter(s.Opacity(0), s.X(24)),
		s.Exit(s.Opacity(0), s.X(24)),
		ui.Animate(trDrawer),
	)

	styleDrawerHeader = s.Of(
		s.Width(s.Fill),
		s.Height(40),
		s.Padding(0, 12),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(colorGlassBorder),
		s.NoShrink(true),
	)

	styleBottomIconBtn = s.Of(
		s.Width(28),
		s.Height(28),
		s.Padding(0),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Transparent),
		s.BorderWidth(1),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed), s.Scale(0.95)),
		s.Disabled(s.Cursor(s.CursorDefault)),
		ui.Animate(trPress),
	)

	styleToolBtn = s.Of(
		s.Height(28),
		s.Padding(0, 9),
		s.Gap(5),
		s.Align(s.Center),
		s.Radius(7),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.Background(s.Transparent),
		s.BorderWidth(1),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed), s.Scale(0.97)),
		s.Disabled(s.Cursor(s.CursorDefault)),
		ui.Animate(trPress),
	)

	styleToolBtnActive = s.Of(
		s.Background(colorRowActive),
		s.BorderColor(s.Palette.Accent.Alpha(0.45)),
		s.TextColor(s.Palette.Accent),
		s.FontWeight(s.Semibold),
		s.Hover(s.Background(colorRowActive), s.BorderColor(s.Palette.Accent.Alpha(0.65)), s.TextColor(s.Palette.Accent)),
	)

	styleFloatingCapsule = s.Of(
		s.Position(s.Absolute),
		s.Bottom(12),
		s.ZIndex(10),
		s.Padding(4, 6),
		s.Gap(3),
		s.Align(s.Center),
		s.Radius(999),
		s.Background(s.RGBA(18, 21, 28, 0.86)),
		s.BorderWidth(1),
		s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.36)}),
	)

	styleFloatingRatioBtn = s.Of(
		s.Padding(4, 9),
		s.Gap(4),
		s.Align(s.Center),
		s.Radius(999),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Scale(0.96)),
		s.Checked(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)),
		ui.Animate(trPress),
	)

	styleCard = s.Of(
		s.Width(s.Fill),
		s.Padding(11),
		s.Gap(8),
		s.Radius(10),
		s.Background(colorCardBg),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)

	styleGlassCard = s.Of(
		s.Width(s.Fill),
		s.Padding(11),
		s.Gap(8),
		s.Radius(10),
		s.Background(colorGlassCardBg),
		s.BorderWidth(1),
		s.BorderColor(colorGlassBorder),
	)

	styleCardCompact = s.Of(
		s.Width(s.Fill),
		s.Padding(9, 11),
		s.Gap(6),
		s.Radius(10),
		s.Background(colorCardBg),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)

	styleSectionTitle = s.Of(
		s.FontSize(11),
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
		s.Background(colorGlassSubBg),
	)

	styleStage = s.Of(
		s.Width(s.Fill),
		s.Grow(1),
		s.MinHeight(180),
		s.Background(colorStageBg),
		s.Overflow(s.Clip),
	)

	stylePillButton = s.Of(
		s.Padding(5, 12),
		s.Gap(5),
		s.Align(s.Center),
		s.Radius(999),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.Background(colorGlassPillBg),
		s.BorderWidth(1),
		s.BorderColor(colorGlassBorder),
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
		s.Width(28),
		s.Height(28),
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
		s.Height(28),
		s.Padding(0, 13),
		s.Gap(5),
		s.Align(s.Center),
		s.Radius(8),
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.Cursor(s.CursorPointer),
		s.Pressed(s.Scale(0.97)),
		s.Disabled(
			s.Cursor(s.CursorDefault),
			s.Background(colorCardSubBg),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.TextColor(s.Palette.TextMuted),
		),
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
		s.Width(s.Fill),
		s.MinWidth(296),
		s.Grow(1),
		s.Height(s.Fill),
		s.MinHeight(0),
	)

	styleQueuePanel = s.Of(
		s.Width(s.Fill),
		s.MinWidth(224),
		s.Grow(1),
		s.Height(s.Fill),
		s.MinHeight(0),
		s.Gap(10),
	)

	styleQueueRow = s.Of(
		s.Width(s.Fill),
		s.Padding(0, 8),
		s.Gap(8),
		s.Radius(7),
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
		s.Padding(5, 8),
		s.Radius(7),
		s.Align(s.Center),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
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
