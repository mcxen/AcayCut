package editor

import (
	"fmt"
	"math"
	"strings"

	"github.com/mcxen/AcayCut/internal/media"
)

type BadgeKind int

const (
	BadgeRotation BadgeKind = iota
	BadgeCrop
	BadgeSpeed
	BadgeMirror
	BadgeFade
)

// SegmentBadge represents one visual setting pill shown on timeline blocks and segment list rows.
type SegmentBadge struct {
	Kind     BadgeKind
	Label    string
	Priority int
	Accent   bool // emphasized when segments disagree on rotation
	Muted    bool // subdued indicator (e.g. 0° shown for contrast when another segment is rotated)
}

// HasRotationMismatch reports whether multiple segments have differing rotation angles.
func HasRotationMismatch(segments []media.ClipSegment) bool {
	if len(segments) <= 1 {
		return false
	}
	first := media.NormalizeRotationCW(segments[0].Rotation)
	for _, seg := range segments[1:] {
		if media.NormalizeRotationCW(seg.Rotation) != first {
			return true
		}
	}
	return false
}

// RotationBadgeText formats a compact rotation angle label for timeline and list badges.
func RotationBadgeText(deg int) string {
	switch media.NormalizeRotationCW(deg) {
	case 90:
		return "⟳90°"
	case 180:
		return "⟳180°"
	case 270:
		return "⟲90°"
	default:
		return "0°"
	}
}

// EffectiveOutputSize returns the visual/exported W×H after applying crop and 90°/270° rotation.
func EffectiveOutputSize(crop media.CropRect, info *media.VideoInfo, rotation int) (int, int) {
	if info == nil || info.Width <= 0 || info.Height <= 0 {
		return 0, 0
	}
	w, h := media.EffectiveCropSize(crop, *info)
	if w <= 0 || h <= 0 {
		w, h = info.Width, info.Height
	}
	rot := media.NormalizeRotationCW(rotation)
	if rot == 90 || rot == 270 {
		return h, w
	}
	return w, h
}

// BuildSegmentBadges builds the ordered priority list of setting badges for a segment.
// Priority order (kept first when space is tight): Rotation > Crop > Speed > Mirror > Fade.
func BuildSegmentBadges(seg media.ClipSegment, info *media.VideoInfo, rotMismatch bool) []SegmentBadge {
	var badges []SegmentBadge

	rot := media.NormalizeRotationCW(seg.Rotation)
	if rot != 0 {
		badges = append(badges, SegmentBadge{
			Kind:     BadgeRotation,
			Label:    RotationBadgeText(rot),
			Priority: 1,
			Accent:   rotMismatch,
		})
	} else if rotMismatch {
		badges = append(badges, SegmentBadge{
			Kind:     BadgeRotation,
			Label:    "0°",
			Priority: 1,
			Muted:    true,
		})
	}

	if !seg.Crop.IsFull() {
		w, h := EffectiveOutputSize(seg.Crop, info, rot)
		lbl := "已裁剪"
		if w > 0 && h > 0 {
			lbl = fmt.Sprintf("%d×%d", w, h)
		}
		badges = append(badges, SegmentBadge{
			Kind:     BadgeCrop,
			Label:    lbl,
			Priority: 2,
		})
	}

	if math.Abs(seg.Speed-1) > 1e-6 {
		badges = append(badges, SegmentBadge{
			Kind:     BadgeSpeed,
			Label:    speedLabel(seg.Speed),
			Priority: 3,
		})
	}

	if seg.Mirror {
		badges = append(badges, SegmentBadge{
			Kind:     BadgeMirror,
			Label:    "镜像",
			Priority: 4,
		})
	}

	if seg.FadeIn > 0 && seg.FadeOut > 0 {
		badges = append(badges, SegmentBadge{
			Kind:     BadgeFade,
			Label:    "淡入/出",
			Priority: 5,
		})
	} else if seg.FadeIn > 0 {
		badges = append(badges, SegmentBadge{
			Kind:     BadgeFade,
			Label:    "淡入",
			Priority: 5,
		})
	} else if seg.FadeOut > 0 {
		badges = append(badges, SegmentBadge{
			Kind:     BadgeFade,
			Label:    "淡出",
			Priority: 5,
		})
	}

	return badges
}

// FoldBadgesForWidth selects as many highest-priority badges as fit in maxW,
// folding overflow into a "+N" badge when space is constrained.
func FoldBadgesForWidth(badges []SegmentBadge, widths []float32, maxW, gap, overflowW float32) (visible []SegmentBadge, hidden int, showOverflow bool) {
	n := len(badges)
	if n == 0 || len(widths) < n || maxW <= 0 {
		return nil, n, false
	}
	totalW := float32(0)
	for i := 0; i < n; i++ {
		if i > 0 {
			totalW += gap
		}
		totalW += widths[i]
	}
	if totalW <= maxW {
		return badges, 0, false
	}

	// Try fitting k badges plus the "+N" overflow pill.
	for k := n - 1; k >= 1; k-- {
		w := float32(0)
		for i := 0; i < k; i++ {
			if i > 0 {
				w += gap
			}
			w += widths[i]
		}
		if w+gap+overflowW <= maxW {
			return badges[:k], n - k, true
		}
	}

	// If "+N" cannot sit alongside the highest-priority badge, still show the top badge alone if it fits.
	if widths[0] <= maxW {
		return badges[:1], n - 1, false
	}
	if overflowW <= maxW {
		return nil, n, true
	}
	return nil, n, false
}

// FormatSegmentTooltip formats full multi-line setting details for hovering a timeline block or list row.
func FormatSegmentTooltip(seg media.ClipSegment, info *media.VideoInfo, rotMismatch bool) string {
	var lines []string
	lines = append(lines, fmt.Sprintf("%s · %s – %s（输出 %.1f s）",
		seg.Name, media.FormatShortTime(seg.Start), media.FormatShortTime(seg.End), seg.OutputDuration()))

	rot := media.NormalizeRotationCW(seg.Rotation)
	rotLine := "旋转：" + rotationLabel(rot)
	if rotMismatch {
		rotLine += "（与其他片段不一致）"
	}
	lines = append(lines, rotLine)

	if info != nil && info.Width > 0 && info.Height > 0 {
		outW, outH := EffectiveOutputSize(seg.Crop, info, rot)
		if !seg.Crop.IsFull() {
			cw, ch := media.EffectiveCropSize(seg.Crop, *info)
			if rot == 90 || rot == 270 {
				lines = append(lines, fmt.Sprintf("裁剪：%d × %d（旋转后输出 %d × %d）", cw, ch, outW, outH))
			} else {
				lines = append(lines, fmt.Sprintf("裁剪：%d × %d（源 %d × %d）", cw, ch, info.Width, info.Height))
			}
		} else {
			lines = append(lines, fmt.Sprintf("画面：完整画面（%d × %d）", outW, outH))
		}
	} else if !seg.Crop.IsFull() {
		lines = append(lines, "裁剪：已启用自定义裁剪")
	}

	if seg.Mirror {
		lines = append(lines, "镜像：水平镜像")
	}
	if math.Abs(seg.Speed-1) > 1e-6 {
		lines = append(lines, "速度："+speedLabel(seg.Speed))
	}
	if seg.FadeIn > 0 || seg.FadeOut > 0 {
		lines = append(lines, fmt.Sprintf("淡入 / 淡出：%s s / %s s", formatShortNum(seg.FadeIn), formatShortNum(seg.FadeOut)))
	}
	if math.Abs(seg.Volume-1) > 1e-6 {
		lines = append(lines, fmt.Sprintf("音量：%d%%", int(math.Round(seg.Volume*100))))
	}
	return strings.Join(lines, "\n")
}

// FormatPreviewStatusSummary builds a concise one-line status badge for preview stages
// (especially Compress and Slim modes) so crop size and rotation stay visible across modes.
func FormatPreviewStatusSummary(seg media.ClipSegment, info *media.VideoInfo, rotMismatch bool) string {
	var parts []string
	if seg.Name != "" {
		parts = append(parts, seg.Name)
	}
	rot := media.NormalizeRotationCW(seg.Rotation)
	if info != nil && info.Width > 0 && info.Height > 0 {
		outW, outH := EffectiveOutputSize(seg.Crop, info, rot)
		if !seg.Crop.IsFull() {
			parts = append(parts, fmt.Sprintf("裁剪 %d×%d", outW, outH))
		} else {
			parts = append(parts, fmt.Sprintf("完整画面 %d×%d", outW, outH))
		}
	} else if !seg.Crop.IsFull() {
		parts = append(parts, "已裁剪")
	}
	if rot != 0 {
		parts = append(parts, RotationBadgeText(rot))
	} else if rotMismatch {
		parts = append(parts, "0°")
	}
	if seg.Mirror {
		parts = append(parts, "镜像")
	}
	if math.Abs(seg.Speed-1) > 1e-6 {
		parts = append(parts, speedLabel(seg.Speed))
	}
	return strings.Join(parts, " · ")
}
