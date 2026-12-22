package media

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCalibratedPresetCRF(t *testing.T) {
	cases := []struct {
		base    int
		encoder string
		w, h    int
		want    int
	}{
		{22, "libx264", 1920, 1080, 22},
		{22, "libx264", 1280, 720, 21},
		{22, "libx264", 720, 480, 20},
		{22, "libx264", 2560, 1440, 23},
		{22, "libx264", 3840, 2160, 24},
		{20, "libx265", 1920, 1080, 22},
		{20, "libx265", 3840, 2160, 24},
		{26, "libx265", 1280, 720, 27},
		// Portrait 1080x1920 still has shortEdge=1080.
		{22, "libx264", 1080, 1920, 22},
	}
	for _, tc := range cases {
		got := CalibratedPresetCRF(tc.base, tc.encoder, tc.w, tc.h)
		if got != tc.want {
			t.Errorf("CalibratedPresetCRF(%d, %s, %dx%d) = %d, want %d", tc.base, tc.encoder, tc.w, tc.h, got, tc.want)
		}
	}
}

func TestRecommendedAudioBitrateKbps(t *testing.T) {
	// Mono scales down to avoid wasting bits.
	if br, ch := RecommendedAudioBitrateKbps(160, 1, false); br != 96 || ch != 0 {
		t.Errorf("mono 160 => (%d, %d), want (96, 0)", br, ch)
	}
	if br, ch := RecommendedAudioBitrateKbps(128, 1, false); br != 80 || ch != 0 {
		t.Errorf("mono 128 => (%d, %d), want (80, 0)", br, ch)
	}
	if br, ch := RecommendedAudioBitrateKbps(96, 1, true); br != 64 || ch != 0 {
		t.Errorf("mono 96 => (%d, %d), want (64, 0)", br, ch)
	}
	// Stereo keeps target.
	if br, ch := RecommendedAudioBitrateKbps(160, 2, false); br != 160 || ch != 0 {
		t.Errorf("stereo 160 => (%d, %d), want (160, 0)", br, ch)
	}
	// 5.1 surround preserves channels at higher bitrate when downmix is off (even at 128/96 kbps).
	if br, ch := RecommendedAudioBitrateKbps(160, 6, false); br != 384 || ch != 0 {
		t.Errorf("5.1 high => (%d, %d), want (384, 0)", br, ch)
	}
	if br, ch := RecommendedAudioBitrateKbps(128, 6, false); br != 320 || ch != 0 {
		t.Errorf("5.1 128 no-downmix => (%d, %d), want (320, 0)", br, ch)
	}
	if br, ch := RecommendedAudioBitrateKbps(96, 6, false); br != 320 || ch != 0 {
		t.Errorf("5.1 96 no-downmix => (%d, %d), want (320, 0)", br, ch)
	}
	// 5.1 surround downmixes to stereo ONLY when allowDownmix is explicitly true.
	if br, ch := RecommendedAudioBitrateKbps(128, 6, true); br != 128 || ch != 2 {
		t.Errorf("5.1 explicit downmix => (%d, %d), want (128, 2)", br, ch)
	}
}

func TestNVENCNoDoubleOffset(t *testing.T) {
	// h264_nvenc: CalibratedPresetCRF=22 -> nvCQ=24 (+2).
	h264CRF := CalibratedPresetCRF(22, "libx264", 1920, 1080)
	h264Args := strings.Join(gpuEncodeArgs(GPUNVENC, "h264_nvenc", "medium", h264CRF, nil, nil), " ")
	if !strings.Contains(h264Args, "-cq 24") {
		t.Errorf("h264_nvenc expected -cq 24, got: %s", h264Args)
	}
	// hevc_nvenc: CalibratedPresetCRF=24 (+2) -> nvCQ=24 (no double +2 -> +4).
	hevcCRF := CalibratedPresetCRF(22, "libx265", 1920, 1080)
	hevcArgs := strings.Join(gpuEncodeArgs(GPUNVENC, "hevc_nvenc", "medium", hevcCRF, nil, nil), " ")
	if !strings.Contains(hevcArgs, "-cq 24") {
		t.Errorf("hevc_nvenc expected -cq 24 (no double +2), got: %s", hevcArgs)
	}
	// AMF bitrate mode should use vbr_peak rather than vbr_latency.
	br := 4000.0
	amfArgs := strings.Join(gpuEncodeArgs(GPUAMF, "h264_amf", "medium", 22, &br, nil), " ")
	if !strings.Contains(amfArgs, "-rc vbr_peak") {
		t.Errorf("AMF ABR expected -rc vbr_peak, got: %s", amfArgs)
	}
}

func TestTwoPassTurboArgs(t *testing.T) {
	p1Turbo := strings.Join(buildTwoPassArgs("libx265", 1, false), " ")
	if !strings.Contains(p1Turbo, "pass=1") || !strings.Contains(p1Turbo, "no-slow-firstpass=1") {
		t.Errorf("libx265 pass 1 turbo expected no-slow-firstpass=1, got: %s", p1Turbo)
	}
	p1NoTurbo := strings.Join(buildTwoPassArgs("libx265", 1, true), " ")
	if strings.Contains(p1NoTurbo, "no-slow-firstpass=1") {
		t.Errorf("libx265 pass 1 non-turbo should omit no-slow-firstpass=1, got: %s", p1NoTurbo)
	}
	p2 := strings.Join(buildTwoPassArgs("libx265", 2, false), " ")
	if !strings.Contains(p2, "pass=2") || strings.Contains(p2, "no-slow-firstpass=1") {
		t.Errorf("libx265 pass 2 invalid: %s", p2)
	}
	x264NoTurbo := strings.Join(buildTwoPassArgs("libx264", 1, true), " ")
	if !strings.Contains(x264NoTurbo, "-fastfirstpass 0") {
		t.Errorf("libx264 pass 1 non-turbo expected -fastfirstpass 0, got: %s", x264NoTurbo)
	}
}

func TestBuildVideoFiltersNoDoubleScale(t *testing.T) {
	// Anamorphic 1440x1080 with SAR 4:3 -> display 1920x1080, plus MaxEdge 1280 and PreserveDisplayAspect.
	info := VideoInfo{Width: 1440, Height: 1080, SampleAspectRatio: 4.0 / 3.0, Duration: 10}
	seg := NewSegment(1, "seg", 0, 10)
	filters, err := buildVideoFilters(info, seg, ExportOptions{MaxEdge: 1280, PreserveDisplayAspect: true}, "")
	if err != nil {
		t.Fatalf("buildVideoFilters failed: %v", err)
	}
	joined := strings.Join(filters, ",")
	if cnt := strings.Count(joined, "scale="); cnt != 1 {
		t.Errorf("expected exactly 1 scale filter, got %d in %q", cnt, joined)
	}
	if !strings.Contains(joined, "scale=1280:720") || !strings.Contains(joined, "setsar=1") {
		t.Errorf("expected scale=1280:720 and setsar=1, got %q", joined)
	}

	// Anamorphic + 90-degree rotation + crop: dimensions must reflect crop & rotation and inverted SAR.
	segRot := seg
	segRot.Rotation = 90
	segRot.Crop = CropRect{X: 0, Y: 0, W: 0.5, H: 1.0} // 720x1080 -> rotated 1080x720, SAR becomes 3/4 -> dispW=810, dispH=720
	filtersRot, err := buildVideoFilters(info, segRot, ExportOptions{PreserveDisplayAspect: true}, "")
	if err != nil {
		t.Fatalf("buildVideoFilters rot failed: %v", err)
	}
	joinedRot := strings.Join(filtersRot, ",")
	if cnt := strings.Count(joinedRot, "scale="); cnt != 1 {
		t.Errorf("expected 1 scale after crop+rotate, got %d in %q", cnt, joinedRot)
	}
	if !strings.Contains(joinedRot, "crop=720:1080:0:0") || !strings.Contains(joinedRot, "transpose=1") || !strings.Contains(joinedRot, "scale=810:720") {
		t.Errorf("unexpected rotated anamorphic filter chain: %q", joinedRot)
	}
}

func TestMultiTrackAudioAndSubtitlesArgs(t *testing.T) {
	br51 := 448_000.0
	br20 := 128_000.0
	info := VideoInfo{
		HasAudio:      true,
		AudioCodec:    "ac3",
		AudioChannels: 6,
		AudioBitrate:  &br51,
		AudioStreams: []AudioStreamInfo{
			{Index: 1, Codec: "ac3", Channels: 6, Bitrate: &br51},
			{Index: 2, Codec: "aac", Channels: 2, Bitrate: &br20},
		},
		SubtitleStreams: []SubtitleStreamInfo{
			{Index: 3, Codec: "subrip", Language: "eng", IsBitmap: false},
			{Index: 4, Codec: "hdmv_pgs_subtitle", Language: "jpn", IsBitmap: true},
		},
	}

	// Multi-track MP4 with explicit downmix to stereo: track 0 (5.1) gets downmixed, track 1 (2.0 aac 128k) gets copied or kept 2.0 without forcing -ac on it.
	audioArgs := strings.Join(buildAudioExportArgs(info, "mp4", ExportOptions{AudioBitrateKbps: 128, AudioChannels: 2, IncludeAudio: true}, nil), " ")
	if !strings.Contains(audioArgs, "-c:a:0 aac") || !strings.Contains(audioArgs, "-ac:a:0 2") {
		t.Errorf("expected track 0 downmix to stereo, got: %s", audioArgs)
	}
	if !strings.Contains(audioArgs, "-c:a:1 copy") {
		t.Errorf("expected track 1 (2.0 aac 128k) to stream-copy, got: %s", audioArgs)
	}

	// MP4 subtitle args should map only text stream (0:3) as mov_text and skip bitmap (0:4).
	mp4Map, mp4Codec := buildSubtitleExportArgs(info, "mp4", true)
	if strings.Join(mp4Map, " ") != "-map 0:3" || strings.Join(mp4Codec, " ") != "-c:s mov_text" {
		t.Errorf("mp4 subtitle args = (%v, %v), want (-map 0:3, -c:s mov_text)", mp4Map, mp4Codec)
	}

	// MKV subtitle args should explicitly map and copy all subtitle streams (text + bitmap).
	mkvMap, mkvCodec := buildSubtitleExportArgs(info, "mkv", true)
	if strings.Join(mkvMap, " ") != "-map 0:3 -map 0:4" || strings.Join(mkvCodec, " ") != "-c:s copy" {
		t.Errorf("mkv subtitle args = (%v, %v), want (-map 0:3 -map 0:4, -c:s copy)", mkvMap, mkvCodec)
	}

	// MP4-native mov_text cannot be stored in Matroska: it must be converted to SRT per stream.
	movInfo := VideoInfo{SubtitleStreams: []SubtitleStreamInfo{
		{Index: 2, Codec: "hdmv_pgs_subtitle", IsBitmap: true},
		{Index: 3, Codec: "mov_text"},
	}}
	movMap, movCodec := buildSubtitleExportArgs(movInfo, "mkv", true)
	if strings.Join(movMap, " ") != "-map 0:2 -map 0:3" || strings.Join(movCodec, " ") != "-c:s copy -c:s:1 srt" {
		t.Errorf("mkv mov_text args = (%v, %v), want (-map 0:2 -map 0:3, -c:s copy -c:s:1 srt)", movMap, movCodec)
	}

	// Unknown subtitle layout (no probe data) falls back to optional wildcard copy.
	fbMap, fbCodec := buildSubtitleExportArgs(VideoInfo{}, "mkv", true)
	if strings.Join(fbMap, " ") != "-map 0:s?" || strings.Join(fbCodec, " ") != "-c:s copy" {
		t.Errorf("mkv fallback subtitle args = (%v, %v)", fbMap, fbCodec)
	}
}

func TestWorkDirUsesConfiguredRootAndPrunesStale(t *testing.T) {
	root := t.TempDir()
	stale := filepath.Join(root, "acaycut-slim-ref-stale")
	fresh := filepath.Join(root, "acaycut-slim-ref-fresh")
	foreign := filepath.Join(root, "other-app-dir")
	for _, d := range []string{stale, fresh, foreign} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(stale, old, old)
	_ = os.Chtimes(foreign, old, old)
	pruneStaleWorkDirs(root, staleWorkDirMaxAge)
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale acaycut work dir should be pruned")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("fresh work dir must be kept: %v", err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Errorf("non-AcayCut dir must never be touched: %v", err)
	}

	// Oversized reference sets are not retained in the slim reference cache.
	bigDir := filepath.Join(root, "acaycut-slim-ref-big")
	_ = os.MkdirAll(bigDir, 0o755)
	bigFile := filepath.Join(bigDir, "reference-0-0.y4m")
	f, err := os.Create(bigFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxSlimRefCacheBytes + 1); err != nil {
		f.Close()
		t.Skip("sparse file not supported:", err)
	}
	f.Close()
	key := slimRefKey{sampleCount: 99}
	release := putAndAcquireCachedSlimRefs(key, bigDir, []slimRefSample{{path: bigFile}}, []int{0})
	if _, _, _, ok := acquireCachedSlimRefs(key); ok {
		t.Errorf("oversized reference set should not be cached")
	}
	release()
	if _, err := os.Stat(bigDir); !os.IsNotExist(err) {
		t.Errorf("oversized reference dir should be removed after release")
	}
}

func TestNormalizeTuneAndColorTags(t *testing.T) {
	if got := normalizeTuneForEncoder("libx264", "film"); got != "film" {
		t.Errorf("x264 film => %q, want film", got)
	}
	if got := normalizeTuneForEncoder("libx265", "film"); got != "" {
		t.Errorf("x265 film => %q, want empty", got)
	}
	if got := normalizeTuneForEncoder("libx265", "animation"); got != "animation" {
		t.Errorf("x265 animation => %q, want animation", got)
	}

	tags := sdrColorTagArgs(VideoInfo{
		ColorPrimaries: "bt709",
		ColorTransfer:  "bt709",
		ColorSpace:     "bt709",
		ColorRange:     "tv",
	})
	if len(tags) != 8 {
		t.Errorf("sdrColorTagArgs len = %d, want 8 (%v)", len(tags), tags)
	}
	unknownTags := sdrColorTagArgs(VideoInfo{ColorPrimaries: "unknown", ColorSpace: "unspecified"})
	if len(unknownTags) != 0 {
		t.Errorf("unknown tags should be omitted, got %v", unknownTags)
	}
}

func TestIsInterlaced(t *testing.T) {
	for _, fo := range []string{"tt", "bb", "tb", "bt"} {
		if !(VideoInfo{FieldOrder: fo}).IsInterlaced() {
			t.Errorf("FieldOrder %q should be interlaced", fo)
		}
	}
	for _, fo := range []string{"", "progressive", "unknown"} {
		if (VideoInfo{FieldOrder: fo}).IsInterlaced() {
			t.Errorf("FieldOrder %q should not be interlaced", fo)
		}
	}
}

func TestSlimEvalCacheKeyIsolation(t *testing.T) {
	fp := fileFingerprint{path: "/tmp/video.mp4", size: 12345, modTimeNano: 99}
	sk := slimSampleKey{resIdx: 0, crf: 26, sample: 0}

	kVeryfast := slimEvalKey{fp: fp, encoder: "libx265", preset: "veryfast", deinterlace: false, sampleCount: 5, sampleDurMs: 1000}
	kMedium := slimEvalKey{fp: fp, encoder: "libx265", preset: "medium", deinterlace: false, sampleCount: 5, sampleDurMs: 1000}
	kDeint := slimEvalKey{fp: fp, encoder: "libx265", preset: "medium", deinterlace: true, sampleCount: 5, sampleDurMs: 1000}

	putCachedSlimSample(kVeryfast, sk, slimSampleVal{ssim: 0.9910, bytes: 1000, dur: 1})
	putCachedSlimSample(kMedium, sk, slimSampleVal{ssim: 0.9945, bytes: 880, dur: 1})
	putCachedSlimSample(kDeint, sk, slimSampleVal{ssim: 0.9930, bytes: 910, dur: 1})

	v1, ok1 := getCachedSlimSample(kVeryfast, sk)
	v2, ok2 := getCachedSlimSample(kMedium, sk)
	v3, ok3 := getCachedSlimSample(kDeint, sk)
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("expected all 3 isolated cache entries to exist: %v %v %v", ok1, ok2, ok3)
	}
	if v1.bytes != 1000 || v2.bytes != 880 || v3.bytes != 910 {
		t.Errorf("cache entries collided: veryfast=%+v medium=%+v deint=%+v", v1, v2, v3)
	}
}

func TestAggregateBlackBorderBoxesConservative(t *testing.T) {
	// 5 samples detect 1920x800 letterbox (y=140..940); 1 outlier frame has bright subtitle invading bottom bar (y=140..1076).
	boxes := []cropDetectBox{
		{x: 0, y: 140, right: 1920, bottom: 940, valid: true},
		{x: 0, y: 140, right: 1920, bottom: 940, valid: true},
		{x: 0, y: 140, right: 1920, bottom: 1076, valid: true}, // outlier subtitle in bottom bar
		{x: 0, y: 140, right: 1920, bottom: 940, valid: true},
		{x: 0, y: 140, right: 1920, bottom: 940, valid: true},
		{x: 0, y: 160, right: 1920, bottom: 920, valid: true}, // darker scene must not over-crop
	}
	rect, detected := aggregateBlackBorderBoxes(boxes, 1920, 1080)
	if !detected {
		t.Fatalf("expected letterbox crop to be detected despite 1 outlier frame")
	}
	w, h := EffectiveCropSize(rect, VideoInfo{Width: 1920, Height: 1080})
	if w != 1920 || h != 800 {
		t.Errorf("got crop size %dx%d, want 1920x800 (rect=%+v)", w, h, rect)
	}
}

func TestParseStreamBitrateFallback(t *testing.T) {
	if v := parseStreamBitrate("128000", nil); v == nil || *v != 128000 {
		t.Errorf("direct bit_rate failed: %v", v)
	}
	if v := parseStreamBitrate("", map[string]string{"BPS": "384000"}); v == nil || *v != 384000 {
		t.Errorf("MKV BPS tag fallback failed: %v", v)
	}
	if v := parseStreamBitrate("N/A", map[string]string{"BPS-eng": "96000"}); v == nil || *v != 96000 {
		t.Errorf("MKV BPS-eng tag fallback failed: %v", v)
	}
}

func TestKeyFixesEndToEnd(t *testing.T) {
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not found:", err)
	}
	ctx := context.Background()
	tmpDir := t.TempDir()

	// 1. Construct a 3s anamorphic (320x240, SAR 4:3 -> 426x240) MKV with:
	//    - 2 audio tracks: 5.1 AC3 (384k) + 2.0 AAC (96k)
	//    - 1 SRT text subtitle track
	//    - 2 chapters
	srtPath := filepath.Join(tmpDir, "sub.srt")
	if err := os.WriteFile(srtPath, []byte("1\n00:00:00,200 --> 00:00:02,500\nAcayCut Subtitle Test\n"), 0o644); err != nil {
		t.Fatalf("write srt: %v", err)
	}
	metaPath := filepath.Join(tmpDir, "chapters.txt")
	if err := os.WriteFile(metaPath, []byte(";FFMETADATA1\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=1500\ntitle=Intro\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=1500\nEND=3000\ntitle=Body\n"), 0o644); err != nil {
		t.Fatalf("write chapters: %v", err)
	}
	srcMKV := filepath.Join(tmpDir, "multi_sub_anamorphic.mkv")
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=25:duration=3,setsar=4/3",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3,aformat=channel_layouts=5.1",
		"-f", "lavfi", "-i", "sine=frequency=880:duration=3,aformat=channel_layouts=stereo",
		"-i", srtPath,
		"-i", metaPath,
		"-map", "0:v:0", "-map", "1:a:0", "-map", "2:a:0", "-map", "3:s:0",
		"-map_metadata", "4", "-map_chapters", "4",
		"-c:v", "libx264", "-preset", "ultrafast", "-crf", "20", "-pix_fmt", "yuv420p",
		"-c:a:0", "ac3", "-b:a:0", "384k",
		"-c:a:1", "aac", "-b:a:1", "96k",
		"-c:s", "srt",
		srcMKV,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create synthetic sample mkv: %v (%s)", err, string(out))
	}

	info, err := Probe(ctx, srcMKV)
	if err != nil {
		t.Fatalf("Probe synthetic mkv: %v", err)
	}
	if len(info.AudioStreams) != 2 {
		t.Fatalf("expected 2 audio streams, got %d", len(info.AudioStreams))
	}
	if info.AudioStreams[0].Channels != 6 || info.AudioStreams[1].Channels != 2 {
		t.Fatalf("expected 5.1 + 2.0 audio streams, got %dch + %dch", info.AudioStreams[0].Channels, info.AudioStreams[1].Channels)
	}
	if len(info.SubtitleStreams) != 1 || info.SubtitleStreams[0].IsBitmap {
		t.Fatalf("expected 1 text subtitle stream, got %+v", info.SubtitleStreams)
	}

	// 2. Export to MKV at 128 kbps WITHOUT downmix: must preserve 5.1 + 2.0 audio, subtitles, chapters.
	outMKV := filepath.Join(tmpDir, "out.mkv")
	if err := Export(ctx, ExportOptions{
		Input:                 srcMKV,
		Destination:           outMKV,
		Info:                  info,
		Segment:               NewSegment(0, "full", 0, info.Duration),
		Quality:               24,
		Format:                "mkv",
		AudioBitrateKbps:      128,
		AudioChannels:         0,
		Encoder:               "libx264",
		Preset:                "ultrafast",
		IncludeAudio:          true,
		PreserveSubtitles:     true,
		PreserveDisplayAspect: true,
	}); err != nil {
		t.Fatalf("Export MKV failed: %v", err)
	}
	mkvInfo, err := Probe(ctx, outMKV)
	if err != nil {
		t.Fatalf("Probe outMKV: %v", err)
	}
	if len(mkvInfo.AudioStreams) != 2 {
		t.Errorf("outMKV audio stream count = %d, want 2", len(mkvInfo.AudioStreams))
	} else {
		if mkvInfo.AudioStreams[0].Channels != 6 {
			t.Errorf("outMKV track 0 channels = %d, want 6 (must not silently downmix at 128kbps)", mkvInfo.AudioStreams[0].Channels)
		}
		if mkvInfo.AudioStreams[1].Channels != 2 {
			t.Errorf("outMKV track 1 channels = %d, want 2", mkvInfo.AudioStreams[1].Channels)
		}
	}
	if len(mkvInfo.SubtitleStreams) != 1 {
		t.Errorf("outMKV subtitle streams = %d, want 1", len(mkvInfo.SubtitleStreams))
	}
	// Verify chapters preserved via ffprobe.
	ffprobe, _ := Resolve("ffprobe")
	chapOut, err := runStdout(ctx, ffprobe, "-v", "error", "-show_chapters", "-of", "compact", outMKV)
	if err != nil || !strings.Contains(chapOut, "Intro") || !strings.Contains(chapOut, "Body") {
		t.Errorf("outMKV chapters not preserved: err=%v out=%q", err, chapOut)
	}

	// 3. Export to MP4 with PreserveSubtitles + MaxEdge + PreserveDisplayAspect + libx265 2-Pass Turbo.
	outMP4 := filepath.Join(tmpDir, "out_x265_2pass.mp4")
	br := 350.0
	if err := Export(ctx, ExportOptions{
		Input:                 srcMKV,
		Destination:           outMP4,
		Info:                  info,
		Segment:               NewSegment(0, "full", 0, info.Duration),
		Format:                "mp4",
		VideoBitrateKbps:      &br,
		MaxEdge:               320,
		AudioBitrateKbps:      128,
		AudioChannels:         0,
		Encoder:               "libx265",
		Preset:                "ultrafast",
		TwoPass:               true,
		IncludeAudio:          true,
		PreserveSubtitles:     true,
		PreserveDisplayAspect: true,
	}); err != nil {
		t.Fatalf("Export MP4 x265 2-pass failed: %v", err)
	}
	mp4Info, err := Probe(ctx, outMP4)
	if err != nil {
		t.Fatalf("Probe outMP4: %v", err)
	}
	if len(mp4Info.AudioStreams) != 2 {
		t.Errorf("outMP4 audio stream count = %d, want 2", len(mp4Info.AudioStreams))
	}
	if len(mp4Info.SubtitleStreams) != 1 || mp4Info.SubtitleStreams[0].Codec != "mov_text" {
		t.Errorf("outMP4 expected 1 mov_text subtitle, got %+v", mp4Info.SubtitleStreams)
	}
	if math.Abs(mp4Info.SampleAspectRatio-1.0) > 0.02 {
		t.Errorf("outMP4 expected square pixels (SAR ~1), got SAR=%.3f (%dx%d)", mp4Info.SampleAspectRatio, mp4Info.Width, mp4Info.Height)
	}
	if mp4Info.Width != 320 || mp4Info.Height != 180 {
		t.Errorf("outMP4 expected 320x180 (4:3 SAR on 320x240 scaled to MaxEdge 320), got %dx%d", mp4Info.Width, mp4Info.Height)
	}

	// 3b. MP4 (mov_text + 2 audio) -> MKV compression must keep the subtitle (converted to SRT)
	//     and both audio tracks instead of failing the Matroska mux.
	mp4SrcInfo, err := Probe(ctx, outMP4)
	if err != nil {
		t.Fatalf("Probe outMP4 as source: %v", err)
	}
	outBackMKV := filepath.Join(tmpDir, "from_mp4_movtext.mkv")
	if err := Export(ctx, ExportOptions{
		Input:                 outMP4,
		Destination:           outBackMKV,
		Info:                  mp4SrcInfo,
		Segment:               NewSegment(0, "full", 0, mp4SrcInfo.Duration),
		Quality:               28,
		Format:                "mkv",
		AudioBitrateKbps:      128,
		Encoder:               "libx264",
		Preset:                "ultrafast",
		IncludeAudio:          true,
		PreserveSubtitles:     true,
		PreserveDisplayAspect: true,
	}); err != nil {
		t.Fatalf("Export MP4(mov_text)->MKV failed: %v", err)
	}
	backInfo, err := Probe(ctx, outBackMKV)
	if err != nil {
		t.Fatalf("Probe from_mp4_movtext.mkv: %v", err)
	}
	if len(backInfo.SubtitleStreams) != 1 || backInfo.SubtitleStreams[0].Codec != "subrip" {
		t.Errorf("MP4->MKV expected 1 subrip subtitle, got %+v", backInfo.SubtitleStreams)
	}
	if len(backInfo.AudioStreams) != 2 {
		t.Errorf("MP4->MKV audio stream count = %d, want 2", len(backInfo.AudioStreams))
	}

	// 4. Smart Slimming with real SlimScanEvent verification (including final "verifying" medium preset stage).
	phases := map[string]bool{}
	var passedSamplesSeen int
	plan, err := AnalyzeSlimmingWithScan(ctx, srcMKV, info, 1, "libx264", false, false, GPUInfo{}, 2, nil, nil, func(ev SlimScanEvent) {
		phases[ev.Phase] = true
		for _, sm := range ev.Samples {
			if sm.Status == SlimSamplePassed {
				passedSamplesSeen++
			}
		}
	})
	if err != nil {
		t.Fatalf("AnalyzeSlimmingWithScan failed: %v", err)
	}
	if !phases["evaluating"] || !phases["done"] {
		t.Errorf("expected evaluating & done scan phases, got %+v", phases)
	}
	if plan.MinimumSSIM > 0 && !phases["verifying"] {
		t.Errorf("expected verifying phase (medium export preset alignment), got %+v", phases)
	}
	if passedSamplesSeen == 0 {
		t.Errorf("expected at least one SlimSamplePassed scan update")
	}
	t.Logf("E2E OK: MKV(2 audio 5.1+2.0, 1 sub, 2 chapters) | MP4(x265 2-pass turbo, %dx%d SAR=%.2f, 2 audio, 1 mov_text) | Slim(CRF=%d avgSSIM=%.4f phases=%v)",
		mp4Info.Width, mp4Info.Height, mp4Info.SampleAspectRatio, plan.CRF, plan.AverageSSIM, phases)
}

// Opt-in end-to-end benchmark on a real test video.
// Run with: ACAYCUT_BENCH_VIDEO=/path/to/video.mp4 go test -v -run TestMediaCompressionBench ./internal/media
func TestMediaCompressionBench(t *testing.T) {
	videoPath := strings.TrimSpace(os.Getenv("ACAYCUT_BENCH_VIDEO"))
	if videoPath == "" {
		t.Skip("set ACAYCUT_BENCH_VIDEO to run media compression benchmark")
	}

	ctx := context.Background()
	info, err := Probe(ctx, videoPath)
	if err != nil {
		t.Fatalf("Probe failed: %v", err)
	}
	t.Logf("SOURCE: %dx%d %.2ffps dur=%.2fs size=%s (%d B) vcodec=%s vbr=%v acodec=%s ch=%d(%s) sr=%dHz field=%s color=%s/%s/%s/%s",
		info.Width, info.Height, info.FrameRate, info.Duration,
		FormatBytes(info.SourceBytes), info.SourceBytes,
		info.VideoCodec, derefFloat(info.VideoBitrate),
		info.AudioCodec, info.AudioChannels, info.AudioChannelLayout, info.AudioSampleRate,
		info.FieldOrder, info.ColorPrimaries, info.ColorTransfer, info.ColorSpace, info.ColorRange)

	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		t.Fatalf("Resolve ffmpeg: %v", err)
	}
	tmpDir := t.TempDir()

	// Create a lossless stream-copied 8s slice from the middle of the real test video for fast multi-case benchmarking,
	// while running Probe, DetectBlackBorders, and AnalyzeSlimming on the full 48.4s video.
	clipPath := filepath.Join(tmpDir, "clip8s.mp4")
	clipCmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-ss", "10", "-i", videoPath, "-t", "8", "-c", "copy", clipPath,
	)
	if out, err := clipCmd.CombinedOutput(); err != nil {
		t.Fatalf("create lossless 8s clip: %v (%s)", err, string(out))
	}
	clipInfo, err := Probe(ctx, clipPath)
	if err != nil {
		t.Fatalf("probe 8s clip: %v", err)
	}
	t.Logf("BENCH SLICE (lossless copy 8s): %dx%d %.2ffps dur=%.2fs size=%s (%d B) vbr=%v",
		clipInfo.Width, clipInfo.Height, clipInfo.FrameRate, clipInfo.Duration,
		FormatBytes(clipInfo.SourceBytes), clipInfo.SourceBytes, derefFloat(clipInfo.VideoBitrate))

	measureSSIM := func(refPath, encoded string, scaledW, scaledH int) float64 {
		refFilter := "[0:v]settb=AVTB,setpts=N[r]"
		if scaledW > 0 && scaledH > 0 {
			refFilter = fmt.Sprintf("[0:v]scale=%d:%d,settb=AVTB,setpts=N[r]", scaledW, scaledH)
		}
		_, stderr, runErr := runCapture(ctx, ffmpeg,
			"-hide_banner", "-nostdin",
			"-i", refPath, "-i", encoded,
			"-lavfi", refFilter+";[1:v]settb=AVTB,setpts=N[c];[r][c]ssim",
			"-f", "null", os.DevNull,
		)
		if runErr != nil {
			t.Logf("ssim error: %v", runErr)
			return 0
		}
		m := ssimRe.FindStringSubmatch(stderr)
		if len(m) < 2 {
			return 0
		}
		v, _ := strconv.ParseFloat(m[1], 64)
		return v
	}

	ptrFloat := func(v float64) *float64 { return &v }
	clipSrcVBR := SourceVideoBitrateKbps(clipInfo)
	ceilingFor := func(factor float64) *float64 {
		if clipSrcVBR == nil {
			return nil
		}
		return ptrFloat(math.Max(64, *clipSrcVBR*factor))
	}

	runCase := func(name string, opts ExportOptions) (int64, time.Duration, float64, VideoInfo) {
		outPath := filepath.Join(tmpDir, name+".mp4")
		opts.Input = clipPath
		opts.Destination = outPath
		opts.Info = clipInfo
		opts.Segment = NewSegment(0, "full", 0, clipInfo.Duration)
		opts.Format = "mp4"
		opts.IncludeAudio = true
		opts.PreserveDisplayAspect = true
		start := time.Now()
		if err := Export(ctx, opts); err != nil {
			t.Fatalf("Export %s failed: %v", name, err)
		}
		elapsed := time.Since(start)
		st, err := os.Stat(outPath)
		if err != nil {
			t.Fatalf("stat %s: %v", name, err)
		}
		outInfo, err := Probe(ctx, outPath)
		if err != nil {
			t.Fatalf("probe out %s: %v", name, err)
		}
		sw, sh := 0, 0
		if outInfo.Width != clipInfo.Width || outInfo.Height != clipInfo.Height {
			sw, sh = outInfo.Width, outInfo.Height
		}
		ssim := measureSSIM(clipPath, outPath, sw, sh)
		saved := 100.0 * (1.0 - float64(st.Size())/float64(clipInfo.SourceBytes))
		t.Logf("CASE %-28s | size=%8s (save %+5.1f%%) | SSIM=%.4f | time=%5.2fs | %dx%d %.2ffps | color=%s/%s/%s",
			name, FormatBytes(st.Size()), saved, ssim, elapsed.Seconds(),
			outInfo.Width, outInfo.Height, outInfo.FrameRate,
			outInfo.ColorPrimaries, outInfo.ColorTransfer, outInfo.ColorSpace)
		return st.Size(), elapsed, ssim, outInfo
	}

	// 1. Old vs New Medium H.264 (with AcayCut's 0.80x ceiling)
	runCase("old_medium_x264_crf23", ExportOptions{Encoder: "libx264", Preset: "medium", Quality: 23, MaxVideoBitrateKbps: ceilingFor(0.80), MaxEdge: 1920, MaxFPS: 30, AudioBitrateKbps: 128})
	runCase("new_medium_x264_crf22", ExportOptions{Encoder: "libx264", Preset: "medium", Quality: CalibratedPresetCRF(22, "libx264", 1920, 1080), MaxVideoBitrateKbps: ceilingFor(0.80), MaxEdge: 1920, MaxFPS: 30, AudioBitrateKbps: 128})
	runCase("new_medium_x264_film", ExportOptions{Encoder: "libx264", Preset: "medium", Quality: 22, Tune: "film", MaxVideoBitrateKbps: ceilingFor(0.80), MaxEdge: 1920, MaxFPS: 30, AudioBitrateKbps: 128})

	// 2. Old vs New Small H.264 (1280x720, 0.65x ceiling)
	runCase("old_small_x264_crf28_fast", ExportOptions{Encoder: "libx264", Preset: "fast", Quality: 28, MaxVideoBitrateKbps: ceilingFor(0.65), MaxEdge: 1280, MaxFPS: 30, AudioBitrateKbps: 96})
	runCase("new_small_x264_crf25_med", ExportOptions{Encoder: "libx264", Preset: "medium", Quality: CalibratedPresetCRF(26, "libx264", 1280, 720), MaxVideoBitrateKbps: ceilingFor(0.65), MaxEdge: 1280, MaxFPS: 30, AudioBitrateKbps: 96})

	// 3. Old vs New High HEVC (1080p, 0.88x ceiling): CRF 20 slow vs calibrated CRF 22 medium
	runCase("old_high_x265_crf20_slow", ExportOptions{Encoder: "libx265", Preset: "slow", Quality: 20, MaxVideoBitrateKbps: ceilingFor(0.88), AudioBitrateKbps: 192})
	runCase("new_high_x265_crf22_med", ExportOptions{Encoder: "libx265", Preset: "medium", Quality: CalibratedPresetCRF(20, "libx265", 1920, 1080), MaxVideoBitrateKbps: ceilingFor(0.88), AudioBitrateKbps: 160})

	// 4. Target Size (50% of slice): 1-Pass ABR vs 2-Pass ABR (Turbo first pass: x264 fastfirstpass, x265 no-slow-firstpass=1)
	targetBytes := float64(clipInfo.SourceBytes) * 0.50
	audioKbps := 128.0
	br := (targetBytes*8.0/clipInfo.Duration*0.97 - audioKbps*1000.0) / 1000.0
	sz1, _, ssim1, _ := runCase("target50pct_1pass_x264", ExportOptions{Encoder: "libx264", Preset: "medium", VideoBitrateKbps: &br, MaxVideoBitrateKbps: clipSrcVBR, AudioBitrateKbps: 128, TwoPass: false})
	sz2, _, ssim2, _ := runCase("target50pct_2pass_x264", ExportOptions{Encoder: "libx264", Preset: "medium", VideoBitrateKbps: &br, MaxVideoBitrateKbps: clipSrcVBR, AudioBitrateKbps: 128, TwoPass: true})
	sz3, _, ssim3, _ := runCase("target50pct_2pass_x265", ExportOptions{Encoder: "libx265", Preset: "medium", VideoBitrateKbps: &br, MaxVideoBitrateKbps: clipSrcVBR, AudioBitrateKbps: 128, TwoPass: true})
	err1 := (float64(sz1) - targetBytes) / targetBytes * 100
	err2 := (float64(sz2) - targetBytes) / targetBytes * 100
	err3 := (float64(sz3) - targetBytes) / targetBytes * 100
	t.Logf("TARGET 50%% (%s) ACCURACY: x264-1p err=%+.2f%% (SSIM=%.4f) | x264-2p err=%+.2f%% (SSIM=%.4f) | x265-2p err=%+.2f%% (SSIM=%.4f)",
		FormatBytes(int64(targetBytes)), err1, ssim1, err2, ssim2, err3, ssim3)

	// 5. Auto Black-Border Detection on full 48.4s source (no bars) + letterboxed clip (140px top/bottom bars)
	tCropSrc := time.Now()
	rectSrc, detectedSrc, err := DetectBlackBorders(ctx, videoPath, info)
	if err != nil {
		t.Fatalf("DetectBlackBorders source: %v", err)
	}
	t.Logf("CROP DETECT full source (no bars): detected=%v rect=%+v time=%dms", detectedSrc, rectSrc, time.Since(tCropSrc).Milliseconds())

	letterboxPath := filepath.Join(tmpDir, "letterbox.mp4")
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-ss", "2", "-t", "6", "-i", videoPath,
		"-vf", "scale=1920:800,pad=1920:1080:0:140:black",
		"-c:v", "libx264", "-preset", "ultrafast", "-crf", "23", "-an",
		letterboxPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create letterbox clip: %v (%s)", err, string(out))
	}
	lbInfo, err := Probe(ctx, letterboxPath)
	if err != nil {
		t.Fatalf("probe letterbox: %v", err)
	}
	tCrop := time.Now()
	rectLB, detectedLB, err := DetectBlackBorders(ctx, letterboxPath, lbInfo)
	if err != nil {
		t.Fatalf("DetectBlackBorders letterbox: %v", err)
	}
	lbW, lbH := EffectiveCropSize(rectLB, lbInfo)
	t.Logf("CROP DETECT letterbox (1920x800 in 1920x1080): detected=%v size=%dx%d rect=%+v time=%dms",
		detectedLB, lbW, lbH, rectLB, time.Since(tCrop).Milliseconds())

	// 6. Smart Slimming on full 48.4s source with fine-grained +2 CRF midpoint refinement
	for _, enc := range []string{"libx264", "libx265"} {
		tSlim := time.Now()
		plan, err := AnalyzeSlimming(ctx, videoPath, info, 1, enc, false, false, GPUInfo{}, 0, nil)
		if err != nil {
			t.Fatalf("AnalyzeSlimming %s: %v", enc, err)
		}
		saving := 100.0 * (1.0 - float64(plan.EstimatedBytes)/float64(info.SourceBytes))
		t.Logf("SLIMMING %-7s (balanced, full 48.4s): CRF=%d avgSSIM=%.4f minSSIM=%.4f est=%s (save %.1f%%) time=%.2fs",
			enc, plan.CRF, plan.AverageSSIM, plan.MinimumSSIM, FormatBytes(plan.EstimatedBytes), saving, time.Since(tSlim).Seconds())
	}
}

func derefFloat(p *float64) string {
	if p == nil {
		return "nil"
	}
	return fmt.Sprintf("%.0f", *p)
}
