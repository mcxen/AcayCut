package editor

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/mcxen/AcayCut/internal/media"
)

func TestRotationMismatchAndBadgeText(t *testing.T) {
	if HasRotationMismatch(nil) || HasRotationMismatch([]media.ClipSegment{{Rotation: 90}}) {
		t.Fatal("single segment cannot mismatch")
	}
	if HasRotationMismatch([]media.ClipSegment{{Rotation: 90}, {Rotation: 90}, {Rotation: -270}}) {
		t.Fatal("equivalent normalized rotations should not mismatch")
	}
	if !HasRotationMismatch([]media.ClipSegment{{Rotation: 0}, {Rotation: 90}}) {
		t.Fatal("0 vs 90 should mismatch")
	}
	cases := map[int]string{0: "0°", 90: "⟳90°", 180: "⟳180°", 270: "⟲90°", -90: "⟲90°", 360: "0°"}
	for deg, want := range cases {
		if got := RotationBadgeText(deg); got != want {
			t.Errorf("RotationBadgeText(%d) = %q, want %q", deg, got, want)
		}
	}
}

func TestBuildSegmentBadgesPriorityAndMismatch(t *testing.T) {
	info := &media.VideoInfo{Width: 1920, Height: 1080}
	seg := media.ClipSegment{
		Rotation: 90, Crop: media.CropRect{X: 0.25, Y: 0, W: 0.5, H: 1},
		Speed: 2, Mirror: true, FadeIn: 0.5, FadeOut: 0.5,
	}
	badges := BuildSegmentBadges(seg, info, true)
	wantLabels := []string{"⟳90°", "1080×960", "2×", "镜像", "淡入/出"}
	if len(badges) != len(wantLabels) {
		t.Fatalf("badges = %+v, want %d", badges, len(wantLabels))
	}
	for i, want := range wantLabels {
		if badges[i].Label != want || badges[i].Priority != i+1 {
			t.Errorf("badge %d = %+v, want label %q priority %d", i, badges[i], want, i+1)
		}
	}
	if !badges[0].Accent {
		t.Error("rotation badge should be accented on mismatch")
	}

	plain := media.ClipSegment{Speed: 1, Crop: media.FullCrop()}
	if got := BuildSegmentBadges(plain, info, false); len(got) != 0 {
		t.Errorf("plain segment badges = %+v, want none", got)
	}
	got := BuildSegmentBadges(plain, info, true)
	if len(got) != 1 || got[0].Label != "0°" || !got[0].Muted {
		t.Errorf("mismatch contrast badge = %+v, want muted 0°", got)
	}
}

func TestFoldBadgesForWidth(t *testing.T) {
	badges := []SegmentBadge{{Label: "a"}, {Label: "b"}, {Label: "c"}}
	widths := []float32{40, 40, 40}

	vis, hidden, overflow := FoldBadgesForWidth(badges, widths, 200, 4, 24)
	if len(vis) != 3 || hidden != 0 || overflow {
		t.Errorf("wide fold = %d/%d/%v, want 3/0/false", len(vis), hidden, overflow)
	}
	vis, hidden, overflow = FoldBadgesForWidth(badges, widths, 100, 4, 24)
	if len(vis) != 1 || hidden != 2 || !overflow {
		t.Errorf("narrow fold = %d/%d/%v, want 1/2/true", len(vis), hidden, overflow)
	}
	vis, hidden, overflow = FoldBadgesForWidth(badges, widths, 30, 4, 24)
	if len(vis) != 0 || hidden != 3 || !overflow {
		t.Errorf("tiny fold = %d/%d/%v, want 0/3/true", len(vis), hidden, overflow)
	}
	vis, hidden, overflow = FoldBadgesForWidth(badges, widths, 10, 4, 24)
	if len(vis) != 0 || hidden != 3 || overflow {
		t.Errorf("impossible fold = %d/%d/%v, want 0/3/false", len(vis), hidden, overflow)
	}
}

func TestResolvePlaybackPlanKeepsPlayhead(t *testing.T) {
	segs := []media.ClipSegment{
		{ID: 1, Start: 0, End: 10, Speed: 1, Volume: 1},
		{ID: 2, Start: 20, End: 30, Speed: 2, Volume: 0.5},
	}
	// Inside selected: start at playhead, not segment start.
	p := resolvePlaybackPlan(6, 40, segs, 1)
	if !p.Valid || p.StartPos != 6 || p.EndPos != 10 || p.SelectSegmentID != 0 {
		t.Errorf("inside selected = %+v", p)
	}
	// Inside another segment: sync selection, keep playhead.
	p = resolvePlaybackPlan(25, 40, segs, 1)
	if p.StartPos != 25 || p.EndPos != 30 || p.SelectSegmentID != 2 || p.Speed != 2 {
		t.Errorf("inside other = %+v", p)
	}
	// Gap: play from playhead to EOF at normal speed.
	p = resolvePlaybackPlan(15, 40, segs, 1)
	if p.StartPos != 15 || p.EndPos != 40 || p.InSegment {
		t.Errorf("gap = %+v", p)
	}
	// At EOF with selected segment ending at EOF: wrap to its start.
	segs[1].End = 40
	p = resolvePlaybackPlan(40, 40, segs, 2)
	if p.StartPos != 20 || p.EndPos != 40 || p.SegmentID != 2 {
		t.Errorf("eof wrap = %+v", p)
	}
	if resolvePlaybackPlan(0, 0, segs, 1).Valid {
		t.Error("zero duration must be invalid")
	}
}

func TestPlaybackSeekGuard(t *testing.T) {
	now := time.Unix(1000, 0)
	var g playbackSeekGuard
	if pos, settled, ignore := g.Resolve(3, true, now); pos != 3 || !settled || ignore {
		t.Errorf("inactive guard = %v/%v/%v", pos, settled, ignore)
	}
	g.Arm(25, 1, now)
	// Stale report near 0 with ended=true is held at target.
	if pos, settled, ignore := g.Resolve(0, true, now.Add(100*time.Millisecond)); pos != 25 || settled || !ignore {
		t.Errorf("stale report = %v/%v/%v, want 25/false/true", pos, settled, ignore)
	}
	// Report near target settles.
	if pos, settled, _ := g.Resolve(25.1, false, now.Add(200*time.Millisecond)); pos != 25.1 || !settled || g.Active() {
		t.Errorf("settled report = %v/%v active=%v", pos, settled, g.Active())
	}
	// Timeout releases even if player never catches up.
	g.Arm(25, 1, now)
	if pos, settled, _ := g.Resolve(0, false, now.Add(2*time.Second)); pos != 0 || !settled {
		t.Errorf("timeout = %v/%v, want 0/true", pos, settled)
	}
	if shouldIssueNativeSeek(25.02, 25, false) {
		t.Error("nearby position should not re-seek")
	}
	if !shouldIssueNativeSeek(25, 25, true) || !shouldIssueNativeSeek(0, 25, false) {
		t.Error("ended or far position should seek")
	}
}

func TestCropDisplayRoundTrip(t *testing.T) {
	crop := media.CropRect{X: 0.1, Y: 0.2, W: 0.5, H: 0.4}
	for _, rot := range []int{0, 90, 180, 270} {
		for _, mirror := range []bool{false, true} {
			back := displayCropToSource(sourceCropToDisplay(crop, rot, mirror), rot, mirror)
			if math.Abs(back.X-crop.X) > 1e-9 || math.Abs(back.Y-crop.Y) > 1e-9 ||
				math.Abs(back.W-crop.W) > 1e-9 || math.Abs(back.H-crop.H) > 1e-9 {
				t.Errorf("round trip rot=%d mirror=%v: %+v -> %+v", rot, mirror, crop, back)
			}
		}
	}
	// 90° CW swaps crop axes in display space.
	disp := sourceCropToDisplay(crop, 90, false)
	if math.Abs(disp.W-crop.H) > 1e-9 || math.Abs(disp.H-crop.W) > 1e-9 {
		t.Errorf("90° display crop = %+v, want axes swapped", disp)
	}
}

func TestCropOverlayLabelAndOutputSize(t *testing.T) {
	info := &media.VideoInfo{Width: 1920, Height: 1080}
	seg := media.ClipSegment{Rotation: 90, Crop: media.CropRect{X: 0.25, Y: 0, W: 0.5, H: 1}}
	if w, h := EffectiveOutputSize(seg.Crop, info, 90); w != 1080 || h != 960 {
		t.Errorf("output size = %d×%d, want 1080×960", w, h)
	}
	label := FormatCropOverlayLabel(seg, info, 2, true)
	for _, want := range []string{"裁剪 1080 × 960", "16:9", "⟳90°"} {
		if !strings.Contains(label, want) {
			t.Errorf("label %q missing %q", label, want)
		}
	}
	if got := FormatCropOverlayLabel(seg, nil, 0, false); got != "" {
		t.Errorf("nil info label = %q, want empty", got)
	}
	tooltip := FormatSegmentTooltip(media.ClipSegment{Name: "片段 1", Start: 0, End: 10, Speed: 1, Volume: 1, Crop: media.FullCrop()}, info, false)
	if !strings.Contains(tooltip, "完整画面（1920 × 1080）") {
		t.Errorf("tooltip missing full-frame line:\n%s", tooltip)
	}
}
