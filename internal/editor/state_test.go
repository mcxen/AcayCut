package editor

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/mcxen/AcayCut/internal/media"
)

func TestAssetDisplaySubtitleDisambiguatesDuplicateNames(t *testing.T) {
	assets := []VideoAsset{
		{ID: 1, Path: "/tmp/cameraA/clip.mp4", Name: "clip.mp4", Status: "已就绪"},
		{ID: 2, Path: "/tmp/cameraB/clip.mp4", Name: "clip.mp4", Status: "待读取"},
		{ID: 3, Path: "/tmp/cameraA/unique.mp4", Name: "unique.mp4", Status: "已就绪"},
	}

	if got := assetDisplaySubtitle(assets[0], assets); got != "cameraA · 已就绪" {
		t.Errorf("dup asset 0 subtitle = %q, want %q", got, "cameraA · 已就绪")
	}
	if got := assetDisplaySubtitle(assets[1], assets); got != "cameraB · 待读取" {
		t.Errorf("dup asset 1 subtitle = %q, want %q", got, "cameraB · 待读取")
	}
	if got := assetDisplaySubtitle(assets[2], assets); got != "已就绪" {
		t.Errorf("unique asset subtitle = %q, want %q", got, "已就绪")
	}
}

func TestCanonicalAssetPathDeduplicatesRelativeAndCleanPaths(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sample.mp4")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	p1 := canonicalAssetPath(file)
	p2 := canonicalAssetPath(filepath.Join(dir, ".", "sub", "..", "sample.mp4"))
	if p1 == "" || p1 != p2 {
		t.Errorf("canonicalAssetPath mismatch: %q vs %q", p1, p2)
	}
}

func TestCommitPartialFileAvoidsOverwrite(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "video_compressed.mp4")
	if err := os.WriteFile(existing, []byte("original-output"), 0o644); err != nil {
		t.Fatal(err)
	}
	partial := filepath.Join(dir, ".acaycut-partial.mp4")
	if err := os.WriteFile(partial, []byte("new-output"), 0o644); err != nil {
		t.Fatal(err)
	}

	finalPath, err := commitPartialFile(partial, existing)
	if err != nil {
		t.Fatalf("commitPartialFile failed: %v", err)
	}
	if finalPath == existing {
		t.Fatalf("commitPartialFile overwrote existing file %q", existing)
	}
	if filepath.Base(finalPath) != "video_compressed_2.mp4" {
		t.Errorf("unexpected collision-resolved name: %q", filepath.Base(finalPath))
	}
	origBytes, err := os.ReadFile(existing)
	if err != nil || string(origBytes) != "original-output" {
		t.Errorf("existing file corrupted: err=%v data=%q", err, string(origBytes))
	}
	newBytes, err := os.ReadFile(finalPath)
	if err != nil || string(newBytes) != "new-output" {
		t.Errorf("new output mismatch: err=%v data=%q", err, string(newBytes))
	}
}

func TestSlimAudioMultiTrackBaseAndCopy(t *testing.T) {
	br51 := 384_000.0
	br20 := 128_000.0
	br20High := 256_000.0

	multiOK := media.VideoInfo{
		HasAudio:      true,
		AudioCodec:    "ac3",
		AudioChannels: 6,
		AudioBitrate:  &br51,
		AudioStreams: []media.AudioStreamInfo{
			{Index: 1, Codec: "ac3", Channels: 6, Bitrate: &br51},
			{Index: 2, Codec: "aac", Channels: 2, Bitrate: &br20},
		},
	}
	if got := slimAudioBaseBitrateKbps(multiOK); got != 160 {
		t.Errorf("multi-track slim base bitrate = %d, want 160 (stereo base)", got)
	}
	if !shouldCopySlimAudio(multiOK, "mp4", 160) {
		t.Errorf("expected multiOK mp4 audio to be stream-copied (384<=384 and 128<=160)")
	}

	multiTooHigh := multiOK
	multiTooHigh.AudioStreams = []media.AudioStreamInfo{
		{Index: 1, Codec: "ac3", Channels: 6, Bitrate: &br51},
		{Index: 2, Codec: "aac", Channels: 2, Bitrate: &br20High},
	}
	if shouldCopySlimAudio(multiTooHigh, "mp4", 160) {
		t.Errorf("expected multiTooHigh mp4 NOT to copy all tracks when track 1 is 256k > 160k")
	}
	if !shouldCopySlimAudio(multiTooHigh, "mkv", 160) {
		t.Errorf("expected MKV slim audio to copy compatible tracks")
	}
}

func TestFormatSlimScanHUDCompactAndFull(t *testing.T) {
	ev := &media.SlimScanEvent{
		Phase:           "verifying",
		CurrentCRF:      26,
		ActiveSampleIdx: 2,
		ActiveTimestamp: 18.5,
		LatestSSIM:      0.9923,
		Samples:         make([]media.SlimSampleInfo, 5),
	}
	full := formatSlimScanHUD(ev, false)
	compact := formatSlimScanHUD(ev, true)
	if !strings.Contains(full, "00:18.500") || !strings.Contains(full, "0.9923") {
		t.Errorf("unexpected full HUD: %q", full)
	}
	if strings.Contains(compact, "00:18.500") || !strings.Contains(compact, "样本 3/5") {
		t.Errorf("unexpected compact HUD: %q", compact)
	}
	if got := formatSlimScanHUD(nil, false); got != "准备扫描样本…" {
		t.Errorf("nil scan HUD = %q", got)
	}
}

func TestFormatSlimFinalSummaryNoNegativeSaving(t *testing.T) {
	larger := media.SlimmingPlan{CRF: 18, AverageSSIM: 0.9926, MinimumSSIM: 0.9919, EstimatedBytes: 56_100_000, ExpectedToShrink: false}
	msgLarger := formatSlimFinalSummary(larger, 35_230_000)
	if strings.Contains(msgLarger, "-") || !strings.Contains(msgLarger, "不小于源文件") || !strings.Contains(msgLarger, "预计变大 59.2%") {
		t.Errorf("unexpected larger-than-source summary: %q", msgLarger)
	}

	smallSaving := media.SlimmingPlan{CRF: 22, AverageSSIM: 0.9910, MinimumSSIM: 0.9901, EstimatedBytes: 34_200_000, ExpectedToShrink: true}
	msgSmall := formatSlimFinalSummary(smallSaving, 35_230_000)
	if !strings.Contains(msgSmall, "不足 5%") || !strings.Contains(msgSmall, "节省 2.9%") {
		t.Errorf("unexpected <5%% saving summary: %q", msgSmall)
	}

	goodSaving := media.SlimmingPlan{CRF: 26, AverageSSIM: 0.9850, MinimumSSIM: 0.9810, EstimatedBytes: 18_000_000, ExpectedToShrink: true}
	msgGood := formatSlimFinalSummary(goodSaving, 35_230_000)
	if !strings.Contains(msgGood, "预计节省 48.9%") {
		t.Errorf("unexpected good saving summary: %q", msgGood)
	}

	fallback := media.SlimmingPlan{CRF: 18, EstimatedBytes: 40_000_000, ExpectedToShrink: false}
	msgFallback := formatSlimFinalSummary(fallback, 35_230_000)
	if !strings.Contains(msgFallback, "未达到所选保真标准") || !strings.Contains(msgFallback, "CRF 18") || !strings.Contains(msgFallback, "预计变大") {
		t.Errorf("unexpected fallback summary: %q", msgFallback)
	}
}

func newTestSlimAppState(info *media.VideoInfo, plan *media.SlimmingPlan) *AppState {
	return &AppState{
		InputPath:        ui.NewSignal("/tmp/nature-lake-mountains.mp4"),
		VideoInfo:        ui.NewSignalFunc[*media.VideoInfo](info, nil),
		StatusText:       ui.NewSignal(""),
		SlimProfile:      ui.NewSignal("均衡"),
		SlimCodec:        ui.NewSignal("HEVC / H.265"),
		SlimFormat:       ui.NewSignal("MP4"),
		SlimAnalysis:     ui.NewSignal(""),
		SlimStatus:       ui.NewSignal(""),
		SlimPlan:         ui.NewSignalFunc[*media.SlimmingPlan](plan, nil),
		SlimRunning:      ui.NewSignal(false),
		SlimProgress:     ui.NewSignal(0.0),
		SlimScan:         ui.NewSignalFunc[*media.SlimScanEvent](nil, nil),
		SlimScanFrame:    ui.NewSignalFunc[*ui.Bitmap](nil, nil),
		SlimConfirmOpen:  ui.NewSignal(false),
		SlimConfirmTitle: ui.NewSignal(""),
		SlimConfirmBody:  ui.NewSignal(""),
		ExportRunning:    ui.NewSignal(false),
	}
}

func TestCanExportSlimStates(t *testing.T) {
	info := &media.VideoInfo{SourceBytes: 35_230_000, Duration: 48.4}
	largerPlan := &media.SlimmingPlan{CRF: 18, AverageSSIM: 0.9926, MinimumSSIM: 0.9919, EstimatedBytes: 56_100_000, ExpectedToShrink: false}
	smallSavingPlan := &media.SlimmingPlan{CRF: 22, AverageSSIM: 0.9910, MinimumSSIM: 0.9901, EstimatedBytes: 34_200_000, ExpectedToShrink: true}
	fallbackPlan := &media.SlimmingPlan{CRF: 18, EstimatedBytes: 40_000_000, ExpectedToShrink: false}
	goodPlan := &media.SlimmingPlan{CRF: 26, AverageSSIM: 0.9850, MinimumSSIM: 0.9810, EstimatedBytes: 18_000_000, ExpectedToShrink: true}

	tests := []struct {
		name          string
		info          *media.VideoInfo
		plan          *media.SlimmingPlan
		slimRunning   bool
		exportRunning bool
		wantCanExport bool
	}{
		{name: "no video", info: nil, plan: goodPlan, wantCanExport: false},
		{name: "no plan", info: info, plan: nil, wantCanExport: false},
		{name: "expected larger than source", info: info, plan: largerPlan, wantCanExport: true},
		{name: "saving below 5 percent", info: info, plan: smallSavingPlan, wantCanExport: true},
		{name: "quality fallback", info: info, plan: fallbackPlan, wantCanExport: true},
		{name: "recommended saving", info: info, plan: goodPlan, wantCanExport: true},
		{name: "slim analysis running", info: info, plan: goodPlan, slimRunning: true, wantCanExport: false},
		{name: "export running", info: info, plan: goodPlan, exportRunning: true, wantCanExport: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := newTestSlimAppState(tc.info, tc.plan)
			app.SlimRunning.Set(tc.slimRunning)
			app.ExportRunning.Set(tc.exportRunning)
			if got := app.CanExportSlim(); got != tc.wantCanExport {
				t.Errorf("CanExportSlim() = %v, want %v", got, tc.wantCanExport)
			}
		})
	}
}

func TestAssessSlimPlanAndConfirmationFlow(t *testing.T) {
	info := &media.VideoInfo{SourceBytes: 35_230_000, Duration: 48.4}

	t.Run("larger than source opens confirmation", func(t *testing.T) {
		plan := &media.SlimmingPlan{CRF: 18, AverageSSIM: 0.9926, MinimumSSIM: 0.9919, EstimatedBytes: 56_100_000, ExpectedToShrink: false}
		a := assessSlimPlan(*plan, info.SourceBytes)
		if a.Advisory != SlimAdvisoryLarger || !a.NeedsConfirm {
			t.Fatalf("unexpected assessment: %+v", a)
		}
		if !strings.Contains(a.ConfirmMessage, "59.2%") || !strings.Contains(a.InlineHint, "59.2%") {
			t.Errorf("expected growth percentage in messages: hint=%q msg=%q", a.InlineHint, a.ConfirmMessage)
		}

		app := newTestSlimAppState(info, plan)
		app.RunSlimExport()
		if !app.SlimConfirmOpen.Peek() {
			t.Fatalf("expected SlimConfirmOpen=true when clicking export on larger plan")
		}
		if app.ExportRunning.Peek() {
			t.Fatalf("export should not start before user confirms")
		}
		if !strings.Contains(app.SlimConfirmTitle.Peek(), "大于源文件") {
			t.Errorf("unexpected confirm title: %q", app.SlimConfirmTitle.Peek())
		}

		// Parameter invalidation must dismiss any open confirmation dialog.
		app.InvalidateSlimPlan()
		if app.SlimConfirmOpen.Peek() || app.SlimPlan.Peek() != nil {
			t.Errorf("InvalidateSlimPlan should close confirm dialog and clear plan")
		}
	})

	t.Run("small saving opens confirmation", func(t *testing.T) {
		plan := &media.SlimmingPlan{CRF: 22, AverageSSIM: 0.9910, MinimumSSIM: 0.9901, EstimatedBytes: 34_200_000, ExpectedToShrink: true}
		a := assessSlimPlan(*plan, info.SourceBytes)
		if a.Advisory != SlimAdvisorySmallSaving || !a.NeedsConfirm {
			t.Fatalf("unexpected assessment: %+v", a)
		}
		if !strings.Contains(a.ConfirmMessage, "2.9%") {
			t.Errorf("expected saving percentage in confirm message: %q", a.ConfirmMessage)
		}

		app := newTestSlimAppState(info, plan)
		app.RunSlimExport()
		if !app.SlimConfirmOpen.Peek() {
			t.Fatalf("expected SlimConfirmOpen=true when saving < 5%%")
		}
	})

	t.Run("quality fallback opens confirmation", func(t *testing.T) {
		plan := &media.SlimmingPlan{CRF: 18, EstimatedBytes: 40_000_000, ExpectedToShrink: false}
		a := assessSlimPlan(*plan, info.SourceBytes)
		if a.Advisory != SlimAdvisoryQualityFallback || !a.NeedsConfirm {
			t.Fatalf("unexpected assessment: %+v", a)
		}
		app := newTestSlimAppState(info, plan)
		app.RunSlimExport()
		if !app.SlimConfirmOpen.Peek() {
			t.Fatalf("expected SlimConfirmOpen=true when MinimumSSIM <= 0")
		}
	})

	t.Run("recommended plan does not need confirmation", func(t *testing.T) {
		plan := &media.SlimmingPlan{CRF: 26, AverageSSIM: 0.9850, MinimumSSIM: 0.9810, EstimatedBytes: 18_000_000, ExpectedToShrink: true}
		a := assessSlimPlan(*plan, info.SourceBytes)
		if a.Advisory != SlimAdvisoryRecommended || a.NeedsConfirm {
			t.Fatalf("unexpected assessment: %+v", a)
		}
	})

	t.Run("no plan sets helpful status message", func(t *testing.T) {
		app := newTestSlimAppState(info, nil)
		app.RunSlimExport()
		if app.SlimConfirmOpen.Peek() {
			t.Fatalf("did not expect confirm dialog without plan")
		}
		if !strings.Contains(app.SlimStatus.Peek(), "分析画面与体积") {
			t.Errorf("expected prompt to analyze first, got %q", app.SlimStatus.Peek())
		}
	})
}

func TestEvaluateSlimExportOutcome(t *testing.T) {
	const src = int64(35_230_000)

	// Forced export larger than source: MUST NOT delete output, report actual growth.
	forcedLarger := evaluateSlimExportOutcome(src, 42_000_000, "clip_slim.mp4", true)
	if forcedLarger.DeleteOutput {
		t.Errorf("forced export must not delete output file")
	}
	if !strings.Contains(forcedLarger.StatusMsg, "42 MB") || !strings.Contains(forcedLarger.StatusMsg, "大 19.2%") || !strings.Contains(forcedLarger.StatusMsg, "已保留输出") {
		t.Errorf("unexpected forced larger status: %q", forcedLarger.StatusMsg)
	}

	// Forced export with <5% saving: MUST NOT delete output, report actual saving.
	forcedSmall := evaluateSlimExportOutcome(src, 34_200_000, "clip_slim.mp4", true)
	if forcedSmall.DeleteOutput {
		t.Errorf("forced small-saving export must not delete output file")
	}
	if !strings.Contains(forcedSmall.StatusMsg, "节省 2.9%") || !strings.Contains(forcedSmall.StatusMsg, "已保留输出") {
		t.Errorf("unexpected forced small-saving status: %q", forcedSmall.StatusMsg)
	}

	// Unforced export unexpectedly <5% saving: deletes temp output and reports actual size + saving.
	unforcedSmall := evaluateSlimExportOutcome(src, 34_200_000, "clip_slim.mp4", false)
	if !unforcedSmall.DeleteOutput {
		t.Errorf("unforced <5%% saving should delete temp output")
	}
	if !strings.Contains(unforcedSmall.StatusMsg, "34.2 MB") || !strings.Contains(unforcedSmall.StatusMsg, "节省 2.9%") || !strings.Contains(unforcedSmall.StatusMsg, "与预计不符") {
		t.Errorf("unexpected unforced small-saving status: %q", unforcedSmall.StatusMsg)
	}

	// Unforced export unexpectedly larger: deletes temp output and reports actual size + growth.
	unforcedLarger := evaluateSlimExportOutcome(src, 42_000_000, "clip_slim.mp4", false)
	if !unforcedLarger.DeleteOutput {
		t.Errorf("unforced larger output should delete temp output")
	}
	if !strings.Contains(unforcedLarger.StatusMsg, "42 MB") || !strings.Contains(unforcedLarger.StatusMsg, "大 19.2%") {
		t.Errorf("unexpected unforced larger status: %q", unforcedLarger.StatusMsg)
	}

	// Good saving: keeps output and reports actual saving.
	good := evaluateSlimExportOutcome(src, 18_000_000, "clip_slim.mp4", false)
	if good.DeleteOutput || !strings.Contains(good.StatusMsg, "实际节省 48.9%") {
		t.Errorf("unexpected good export outcome: %+v", good)
	}

	// Unknown source size: does not delete output.
	unknownSrc := evaluateSlimExportOutcome(0, 18_000_000, "clip_slim.mp4", false)
	if unknownSrc.DeleteOutput {
		t.Errorf("unknown source size should not delete output")
	}
}

func newTestListReadabilityAppState() *AppState {
	info := &media.VideoInfo{
		Width:     1920,
		Height:    1080,
		Duration:  30.0,
		FrameRate: 30.0,
		HasAudio:  true,
	}
	assets := []VideoAsset{
		{ID: 1, Name: "clip-alpha.mp4", Status: "已就绪", Info: info},
		{ID: 2, Name: "clip-beta.mp4", Status: "已就绪", Info: info},
		{ID: 3, Name: "clip-gamma.mp4", Status: "待读取", Info: info},
	}
	segs := []media.ClipSegment{
		{ID: 1, Name: "片段 1", Start: 0, End: 10, Speed: 1, Volume: 1, Crop: media.FullCrop()},
		{ID: 2, Name: "片段 2", Start: 10, End: 20, Speed: 1, Volume: 1, Crop: media.FullCrop()},
		{ID: 3, Name: "片段 3", Start: 20, End: 30, Speed: 1, Volume: 1, Crop: media.FullCrop()},
	}
	return &AppState{
		InputPath:         ui.NewSignal(""),
		VideoInfo:         ui.NewSignalFunc[*media.VideoInfo](info, nil),
		StatusText:        ui.NewSignal(""),
		ExportRunning:     ui.NewSignal(false),
		Assets:            ui.NewSignalFunc(assets, nil),
		ActiveAssetID:     ui.NewSignal(1),
		QueueSelectedID:   ui.NewSignal(1),
		Tasks:             ui.NewSignalFunc([]TaskItem(nil), nil),
		SharedCrop:        ui.NewSignal(true),
		Segments:          ui.NewSignalFunc(segs, nil),
		SelectedID:        ui.NewSignal(1),
		InvertSelection:   ui.NewSignal(false),
		PreviewResultMode: ui.NewSignal(false),
		IsPlaying:         ui.NewSignal(false),
		UseNativePlayer:   ui.NewSignal(false),
		NativePlayer:      ui.NewSignalFunc[*ui.VideoPlayer](nil, nil),
		Playhead:          ui.NewSignal(0.0),
		CropAspectIdx:     ui.NewSignal(0),
		CropVersion:       ui.NewSignal(0),
		StartThumb:        ui.NewSignalFunc[*ui.Bitmap](nil, nil),
		EndThumb:          ui.NewSignalFunc[*ui.Bitmap](nil, nil),
		StartTimeInput:    ui.NewSignal("00:00:00.000"),
		EndTimeInput:      ui.NewSignal("00:00:10.000"),
		SpeedInput:        ui.NewSignal("1×"),
		RotationInput:     ui.NewSignal("保持原方向"),
		RotationMode:      ui.NewSignal("自动（优先快速）"),
		ExportMode:        ui.NewSignal("快速复制"),
		ExportFormat:      ui.NewSignal("MP4"),
		FadeInInput:       ui.NewSignal("0"),
		FadeOutInput:      ui.NewSignal("0"),
		MirrorInput:       ui.NewSignal(false),
		VolumeInput:       ui.NewSignal(1.0),
		SplitMode:         ui.NewSignal("按段数等分"),
		SplitValue:        ui.NewSignal("3"),
		SplitPreview:      ui.NewSignal(""),
		PendingSplit:      ui.NewSignalFunc([]media.TimeRange(nil), nil),
	}
}

func rectLumaRange(img *image.RGBA, r ui.Rect) (minLuma, maxLuma float64) {
	b := img.Bounds()
	x0 := max(b.Min.X, int(r.X))
	y0 := max(b.Min.Y, int(r.Y))
	x1 := min(b.Max.X, int(r.X+r.W))
	y1 := min(b.Max.Y, int(r.Y+r.H))
	minLuma, maxLuma = 255, 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			l := 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
			if l < minLuma {
				minLuma = l
			}
			if l > maxLuma {
				maxLuma = l
			}
		}
	}
	return minLuma, maxLuma
}

func TestListSelectionTextContrast(t *testing.T) {
	for _, tc := range []struct {
		name string
		dark bool
	}{
		{name: "light", dark: false},
		{name: "dark", dark: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := newTestListReadabilityAppState()
			tt := ui.NewTesterWith(func() {
				ui.Row().Style(styleRoot, s.Padding(12), s.Gap(12), s.Align(s.Stretch)).Children(func() {
					app.renderQueuePanel()
					app.renderEditInspector()
				})
			}, 720, 640, ui.TesterOptions{Dark: tc.dark})
			defer tt.Close()

			labels := []string{"clip-alpha.mp4", "clip-beta.mp4", "clip-gamma.mp4", "片段 1", "片段 2", "片段 3"}
			checkReadable := func(stage string) {
				t.Helper()
				img := tt.Image()
				for _, label := range labels {
					r, ok := tt.Find(label)
					if !ok {
						t.Fatalf("%s: could not find %q", stage, label)
					}
					minL, maxL := rectLumaRange(img, r)
					if !tc.dark {
						// Light theme: background must stay light and title glyphs must stay dark (never white-on-light).
						if maxL < 200 || minL > 120 {
							t.Errorf("%s: light theme %q poor contrast (minL=%.1f, maxL=%.1f)", stage, label, minL, maxL)
						}
					} else {
						// Dark theme: background must stay dark and title glyphs must stay bright.
						if minL > 90 || maxL < 165 {
							t.Errorf("%s: dark theme %q poor contrast (minL=%.1f, maxL=%.1f)", stage, label, minL, maxL)
						}
					}
				}
			}

			checkReadable("initial")

			// Switch queue item: verify frame 0, mid-transition, settled, and hovered states.
			if err := tt.Click("clip-beta.mp4"); err != nil {
				t.Fatal(err)
			}
			checkReadable("queue-click-immediate")
			tt.Advance(32 * time.Millisecond)
			checkReadable("queue-click-mid-32ms")
			tt.Advance(48 * time.Millisecond)
			checkReadable("queue-click-mid-80ms")
			tt.Advance(300 * time.Millisecond)
			checkReadable("queue-click-settled-hovered")

			// Hover an unselected queue row while clip-beta.mp4 stays selected.
			if err := tt.Hover("clip-alpha.mp4"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(100 * time.Millisecond)
			checkReadable("queue-hover-unselected")

			// Switch segment item (also blurs queue list): verify frame 0, mid-transition, settled, hovered.
			if err := tt.Click("片段 2"); err != nil {
				t.Fatal(err)
			}
			checkReadable("segment-click-immediate")
			tt.Advance(32 * time.Millisecond)
			checkReadable("segment-click-mid-32ms")
			tt.Advance(48 * time.Millisecond)
			checkReadable("segment-click-mid-80ms")
			tt.Advance(300 * time.Millisecond)
			checkReadable("segment-click-settled-hovered")

			// Hover unselected segment row and click a third segment.
			if err := tt.Hover("片段 3"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(100 * time.Millisecond)
			checkReadable("segment-hover-unselected")
			if err := tt.Click("片段 3"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(300 * time.Millisecond)
			checkReadable("segment-click-third-settled")
		})
	}
}

func TestRotationModeAndExportCompatibilityUI(t *testing.T) {
	newApp := func(info *media.VideoInfo) *AppState {
		seg := media.NewSegment(1, "片段 1", 0, info.Duration)
		return &AppState{
			VideoInfo:       ui.NewSignalFunc[*media.VideoInfo](info, nil),
			StatusText:      ui.NewSignal(""),
			Segments:        ui.NewSignalFunc([]media.ClipSegment{seg}, nil),
			SelectedID:      ui.NewSignal(1),
			SpeedInput:      ui.NewSignal("1×"),
			RotationInput:   ui.NewSignal("保持原方向"),
			RotationMode:    ui.NewSignal("自动（优先快速）"),
			FadeInInput:     ui.NewSignal("0"),
			FadeOutInput:    ui.NewSignal("0"),
			MirrorInput:     ui.NewSignal(false),
			VolumeInput:     ui.NewSignal(1.0),
			ExportMode:      ui.NewSignal("快速复制"),
			ExportLayout:    ui.NewSignal("分别导出"),
			ExportFormat:    ui.NewSignal("MP4"),
			ExportQuality:   ui.NewSignal("均衡"),
			InvertSelection: ui.NewSignal(false),
			CanUndo:         ui.NewSignal(false),
			CanRedo:         ui.NewSignal(false),
			NativePlayer:    ui.NewSignalFunc[*ui.VideoPlayer](nil, nil),
			StartTimeInput:  ui.NewSignal("00:00:00.000"),
			EndTimeInput:    ui.NewSignal("00:00:00.000"),
		}
	}

	// 1. Phone video (DisplayRotation=90) pure rotation in MP4 stays in 快速复制!
	phoneApp := newApp(&media.VideoInfo{
		Width:           1080,
		Height:          1920,
		Duration:        15,
		VideoCodec:      "hevc",
		DisplayRotation: 90,
		ColorTransfer:   "smpte2084", // HDR too!
	})
	phoneApp.RotationInput.Set("逆时针 90°") // +270 => net 0° reset!
	phoneApp.ApplySegmentSettings()
	if phoneApp.ExportMode.Peek() != "快速复制" {
		t.Errorf("phone HDR pure rotation in MP4 should stay in 快速复制, got %q (status=%q)",
			phoneApp.ExportMode.Peek(), phoneApp.StatusText.Peek())
	}
	if !strings.Contains(phoneApp.StatusText.Peek(), "快速元数据旋转") || !strings.Contains(phoneApp.StatusText.Peek(), "归零") {
		t.Errorf("expected fast metadata reset status, got %q", phoneApp.StatusText.Peek())
	}

	// 2. Switching output format to MKV switches to 精确导出 with clear hint mentioning MP4/MOV!
	phoneApp.ExportFormat.Set("MKV")
	phoneApp.OnExportSettingsChanged()
	if phoneApp.ExportMode.Peek() != "精确导出" {
		t.Errorf("MKV pure rotation should switch to 精确导出, got %q", phoneApp.ExportMode.Peek())
	}
	if !strings.Contains(phoneApp.StatusText.Peek(), "MKV") || !strings.Contains(phoneApp.StatusText.Peek(), "MP4") {
		t.Errorf("MKV status must mention MKV and MP4/MOV fast alternative, got %q", phoneApp.StatusText.Peek())
	}

	// 3. Explicit 真旋转 mode switches 快速复制 -> 精确导出 with clear status.
	compatApp := newApp(&media.VideoInfo{Width: 1920, Height: 1080, Duration: 10, VideoCodec: "h264"})
	compatApp.RotationInput.Set("顺时针 90°")
	compatApp.ApplySegmentSettings()
	if compatApp.ExportMode.Peek() != "快速复制" {
		t.Fatalf("auto pure rotation in MP4 should stay in 快速复制")
	}
	compatApp.RotationMode.Set("真旋转（兼容所有播放器）")
	compatApp.OnRotationModeChanged()
	if compatApp.ExportMode.Peek() != "精确导出" {
		t.Errorf("真旋转 mode should switch to 精确导出, got %q", compatApp.ExportMode.Peek())
	}
	if !strings.Contains(compatApp.StatusText.Peek(), "真旋转") {
		t.Errorf("expected 真旋转 status, got %q", compatApp.StatusText.Peek())
	}
}
