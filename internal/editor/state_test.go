package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	if strings.Contains(msgLarger, "-") || !strings.Contains(msgLarger, "不小于源文件") {
		t.Errorf("unexpected larger-than-source summary: %q", msgLarger)
	}

	smallSaving := media.SlimmingPlan{CRF: 22, AverageSSIM: 0.9910, MinimumSSIM: 0.9901, EstimatedBytes: 34_200_000, ExpectedToShrink: true}
	msgSmall := formatSlimFinalSummary(smallSaving, 35_230_000)
	if !strings.Contains(msgSmall, "不足 5%") {
		t.Errorf("unexpected <5%% saving summary: %q", msgSmall)
	}

	goodSaving := media.SlimmingPlan{CRF: 26, AverageSSIM: 0.9850, MinimumSSIM: 0.9810, EstimatedBytes: 18_000_000, ExpectedToShrink: true}
	msgGood := formatSlimFinalSummary(goodSaving, 35_230_000)
	if !strings.Contains(msgGood, "预计节省 48.9%") {
		t.Errorf("unexpected good saving summary: %q", msgGood)
	}
}
