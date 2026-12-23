package media

import (
	"context"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRotationAngleCompositionTable(t *testing.T) {
	angles := []int{0, 90, 180, 270}
	wantCCW := map[int]int{
		0:   0,
		90:  270,
		180: 180,
		270: 90,
	}

	for _, srcCW := range angles {
		for _, userCW := range angles {
			wantNet := (srcCW + userCW) % 360
			gotNet := ComposeRotationCW(srcCW, userCW)
			if gotNet != wantNet {
				t.Errorf("ComposeRotationCW(src=%d, user=%d) = %d, want %d", srcCW, userCW, gotNet, wantNet)
			}
			gotCCW := DisplayRotationCCW(gotNet)
			if gotCCW != wantCCW[wantNet] {
				t.Errorf("DisplayRotationCCW(net=%d) = %d, want %d", gotNet, gotCCW, wantCCW[wantNet])
			}

			info := VideoInfo{
				Width:           1920,
				Height:          1080,
				Duration:        10,
				VideoCodec:      "h264",
				DisplayRotation: srcCW,
			}
			seg := NewSegment(1, "seg", 2.5, 8.5)
			seg.Rotation = userCW
			dec := EvaluateRotation(info, seg, "mp4", ExportOptions{FastCopy: true, RotationMode: RotationModeAuto})

			if userCW == 0 {
				if dec.Path != RotationPathNone {
					t.Errorf("src=%d user=0: path=%s, want none", srcCW, dec.Path)
				}
				continue
			}

			if dec.Path != RotationPathMetadata {
				t.Errorf("src=%d user=%d: path=%s (reason=%s), want metadata", srcCW, userCW, dec.Path, dec.Reason)
			}
			if dec.SourceDisplayCW != srcCW || dec.UserRotationCW != userCW || dec.NetRotationCW != wantNet || dec.DisplayRotationCCW != wantCCW[wantNet] {
				t.Errorf("src=%d user=%d: unexpected decision %+v", srcCW, userCW, dec)
			}
			if wantNet == 0 && dec.ReasonCode != "lossless_reset_zero" {
				t.Errorf("src=%d user=%d (net 0): ReasonCode=%q, want lossless_reset_zero", srcCW, userCW, dec.ReasonCode)
			}

			// Verify buildLosslessCopyArgs explicitly sets -display_rotation:v:0 even when net rotation resets to 0.
			args := strings.Join(buildLosslessCopyArgs("mp4", ExportOptions{
				Input:       "in.mp4",
				Destination: "out.mp4",
				Info:        info,
				Segment:     seg,
			}, true, dec.DisplayRotationCCW), " ")
			wantFlag := "-display_rotation:v:0 " + strings.TrimSpace(strconvItoa(dec.DisplayRotationCCW))
			if !strings.Contains(args, wantFlag) {
				t.Errorf("src=%d user=%d: args missing %q: %s", srcCW, userCW, wantFlag, args)
			}
			if wantNet == 0 && !strings.Contains(args, "-metadata:s:v:0 rotate=") {
				t.Errorf("src=%d user=%d (net 0): args should clear legacy rotate tag: %s", srcCW, userCW, args)
			}
		}
	}
}

func strconvItoa(v int) string {
	switch v {
	case 0:
		return "0"
	case 90:
		return "90"
	case 180:
		return "180"
	case 270:
		return "270"
	default:
		return ""
	}
}

func TestParseDisplayRotation(t *testing.T) {
	cases := []struct {
		name string
		st   ffprobeStream
		want int
	}{
		{
			name: "display matrix -90 means 90 CW",
			st: ffprobeStream{
				SideDataList: []map[string]any{
					{"side_data_type": "Display Matrix", "rotation": -90.0},
				},
			},
			want: 90,
		},
		{
			name: "display matrix +90 means 270 CW",
			st: ffprobeStream{
				SideDataList: []map[string]any{
					{"side_data_type": "Display Matrix", "rotation": 90.0},
				},
			},
			want: 270,
		},
		{
			name: "display matrix -180 means 180",
			st: ffprobeStream{
				SideDataList: []map[string]any{
					{"side_data_type": "Display Matrix", "rotation": -180.0},
				},
			},
			want: 180,
		},
		{
			name: "legacy rotate tag 90 means 90 CW",
			st: ffprobeStream{
				Tags: map[string]string{"rotate": "90"},
			},
			want: 90,
		},
		{
			name: "uppercase MKV ROTATE tag 270 means 270 CW",
			st: ffprobeStream{
				Tags: map[string]string{"ROTATE": "270"},
			},
			want: 270,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseDisplayRotation(tc.st); got != tc.want {
				t.Errorf("parseDisplayRotation() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestEvaluateRotationDecisionMatrix(t *testing.T) {
	baseInfo := VideoInfo{
		Width:      1920,
		Height:     1080,
		Duration:   30,
		VideoCodec: "h264",
	}
	baseSeg := NewSegment(1, "seg", 0, 10)
	baseSeg.Rotation = 90

	// 1. Source with existing DisplayRotation=90 (phone video) -> lossless metadata allowed!
	phoneInfo := baseInfo
	phoneInfo.DisplayRotation = 90
	if !CanLosslessRotate(phoneInfo, baseSeg, "mp4", ExportOptions{FastCopy: true}) {
		t.Errorf("expected phone video (DisplayRotation=90) to allow lossless metadata rotation")
	}

	// 2. HDR (PQ/HLG) and Dolby Vision -> lossless metadata allowed!
	hdrInfo := baseInfo
	hdrInfo.VideoCodec = "hevc"
	hdrInfo.ColorTransfer = "smpte2084"
	if !CanLosslessRotate(hdrInfo, baseSeg, "mp4", ExportOptions{FastCopy: true}) {
		t.Errorf("expected HDR PQ video to allow lossless metadata rotation")
	}
	dvInfo := hdrInfo
	dvInfo.DolbyVisionProfile = 5
	if !CanLosslessRotate(dvInfo, baseSeg, "mov", ExportOptions{FastCopy: true}) {
		t.Errorf("expected Dolby Vision Profile 5 video in MOV to allow lossless metadata rotation")
	}

	// 3. FastCopy mode allows arbitrary segment start!
	midSeg := baseSeg
	midSeg.Start = 12.345
	midSeg.End = 20.0
	if !CanLosslessRotate(baseInfo, midSeg, "mp4", ExportOptions{FastCopy: true}) {
		t.Errorf("expected FastCopy mode with mid-clip start to allow lossless metadata rotation")
	}

	// 4. Precise mode (FastCopy=false) with start <= 0.02 allows metadata; start > 0.02 requires re-encode unless keyframe.
	if !CanLosslessRotate(baseInfo, baseSeg, "mp4", ExportOptions{FastCopy: false}) {
		t.Errorf("expected precise mode with start=0 to allow lossless metadata rotation")
	}
	decPreciseMid := EvaluateRotation(baseInfo, midSeg, "mp4", ExportOptions{FastCopy: false})
	if decPreciseMid.Path != RotationPathReencode || decPreciseMid.ReasonCode != "precise_trim_start" {
		t.Errorf("expected precise mode mid-clip start -> precise_trim_start, got %+v", decPreciseMid)
	}

	// 5. MKV container -> true rotation with clear reason mentioning MP4/MOV.
	decMKV := EvaluateRotation(baseInfo, baseSeg, "mkv", ExportOptions{FastCopy: true})
	if decMKV.Path != RotationPathReencode || decMKV.ReasonCode != "mkv_container" || !strings.Contains(decMKV.Reason, "MP4") {
		t.Errorf("expected MKV -> mkv_container mentioning MP4, got %+v", decMKV)
	}

	// 6. User explicitly chooses compatibility mode -> true rotation.
	decCompat := EvaluateRotation(baseInfo, baseSeg, "mp4", ExportOptions{FastCopy: true, RotationMode: RotationModeReencode})
	if decCompat.Path != RotationPathReencode || decCompat.ReasonCode != "user_compat" {
		t.Errorf("expected user compat mode -> user_compat, got %+v", decCompat)
	}

	// 7. Pixel/audio edits -> true rotation listing active edits.
	cropSeg := baseSeg
	cropSeg.Crop = CropRect{X: 0.1, Y: 0.1, W: 0.8, H: 0.8}
	cropSeg.Mirror = true
	decEdits := EvaluateRotation(baseInfo, cropSeg, "mp4", ExportOptions{FastCopy: true})
	if decEdits.Path != RotationPathReencode || decEdits.ReasonCode != "pixel_edits" ||
		!strings.Contains(decEdits.Reason, "画面裁剪") || !strings.Contains(decEdits.Reason, "水平镜像") {
		t.Errorf("expected crop+mirror -> pixel_edits listing both, got %+v", decEdits)
	}

	// 8. Unsupported codec for MP4 -> true rotation.
	wmvInfo := baseInfo
	wmvInfo.VideoCodec = "wmv3"
	decCodec := EvaluateRotation(wmvInfo, baseSeg, "mp4", ExportOptions{FastCopy: true})
	if decCodec.Path != RotationPathReencode || decCodec.ReasonCode != "unsupported_video_codec" {
		t.Errorf("expected wmv3 in mp4 -> unsupported_video_codec, got %+v", decCodec)
	}
}

func TestTrueRotationNoDoubleRotationAndCropMapping(t *testing.T) {
	// Source stored 1920x1080 with DisplayRotation=90 CW => probed display dimensions 1080x1920.
	info := VideoInfo{
		Width:           1080,
		Height:          1920,
		Duration:        10,
		VideoCodec:      "h264",
		DisplayRotation: 90,
	}

	// Case 1: src 90 CW + user 270 CW = net 0 -> ZERO transpose filter, explicit -noautorotate -display_rotation:v:0 0.
	segReset := NewSegment(1, "reset", 0, 10)
	segReset.Rotation = 270
	filtersReset, err := buildVideoFilters(info, segReset, ExportOptions{}, "")
	if err != nil {
		t.Fatalf("buildVideoFilters reset failed: %v", err)
	}
	if len(filtersReset) != 0 {
		t.Errorf("src=90 user=270 (net 0) expected 0 filters, got %v", filtersReset)
	}
	argsReset := strings.Join(buildReencodeArgs(info, segReset, "mp4", ExportOptions{Quality: 23, IncludeAudio: true}, filtersReset, "libx264", "medium", "", false, false, 0, "in.mp4", "out.mp4"), " ")
	if !strings.Contains(argsReset, "-noautorotate -display_rotation:v:0 0") || !strings.Contains(argsReset, "-metadata:s:v:0 rotate=") {
		t.Errorf("reencode args must prevent autorotate and clear rotate tag: %s", argsReset)
	}

	// Case 2: src 90 CW + user 90 CW = net 180 -> single hflip,vflip (no double transpose).
	seg180 := NewSegment(1, "180", 0, 10)
	seg180.Rotation = 90
	filters180, err := buildVideoFilters(info, seg180, ExportOptions{}, "")
	if err != nil {
		t.Fatalf("buildVideoFilters 180 failed: %v", err)
	}
	if strings.Join(filters180, ",") != "hflip,vflip" {
		t.Errorf("src=90 user=90 (net 180) expected hflip,vflip, got %v", filters180)
	}

	// Case 3: MapDisplayCropToRaw for all 4 source display angles.
	// Stored 64x32 rotated 90 CW => display 32x64.
	// Top-right quadrant in display: x=16, y=0, w=16, h=32 => maps back to raw top-left (x=0, y=0, w=32, h=16)!
	rx, ry, rw, rh := MapDisplayCropToRaw(90, 32, 64, 16, 0, 16, 32)
	if rx != 0 || ry != 0 || rw != 32 || rh != 16 {
		t.Errorf("MapDisplayCropToRaw(90) = (%d,%d,%d,%d), want (0,0,32,16)", rx, ry, rw, rh)
	}
	// Stored 64x32 rotated 180 => display 64x32. Bottom-right (32,16,32,16) => raw top-left (0,0,32,16).
	rx, ry, rw, rh = MapDisplayCropToRaw(180, 64, 32, 32, 16, 32, 16)
	if rx != 0 || ry != 0 || rw != 32 || rh != 16 {
		t.Errorf("MapDisplayCropToRaw(180) = (%d,%d,%d,%d), want (0,0,32,16)", rx, ry, rw, rh)
	}
	// Stored 64x32 rotated 270 CW => display 32x64. Bottom-left (0,32,16,32) => raw top-left (0,0,32,16).
	rx, ry, rw, rh = MapDisplayCropToRaw(270, 32, 64, 0, 32, 16, 32)
	if rx != 0 || ry != 0 || rw != 32 || rh != 16 {
		t.Errorf("MapDisplayCropToRaw(270) = (%d,%d,%d,%d), want (0,0,32,16)", rx, ry, rw, rh)
	}
}

func TestHardwareTransposeArgs(t *testing.T) {
	info := VideoInfo{Width: 1920, Height: 1080, Duration: 10, VideoCodec: "h264"}
	seg := NewSegment(1, "rot", 0, 10)
	seg.Rotation = 90
	filters, err := buildVideoFilters(info, seg, ExportOptions{}, "")
	if err != nil {
		t.Fatal(err)
	}
	maxBR := 4000.0

	cases := []struct {
		name      string
		gpu       GPUInfo
		wantAccel string
		wantVF    string
		forbidPix string
	}{
		{
			name:      "NVENC transpose_cuda",
			gpu:       GPUInfo{Backend: GPUNVENC, HWAccel: "cuda", H264Encoder: "h264_nvenc", TransposeFilter: "transpose_cuda"},
			wantAccel: "-hwaccel cuda -hwaccel_output_format cuda",
			wantVF:    "-vf transpose_cuda=dir=clock",
			forbidPix: "-pix_fmt yuv420p",
		},
		{
			name:      "VAAPI transpose_vaapi",
			gpu:       GPUInfo{Backend: GPUVAAPI, HWAccel: "vaapi", H264Encoder: "h264_vaapi", TransposeFilter: "transpose_vaapi"},
			wantAccel: "-hwaccel vaapi -hwaccel_output_format vaapi",
			wantVF:    "-vf transpose_vaapi=dir=clock",
			forbidPix: "-pix_fmt",
		},
		{
			name:      "QSV vpp_qsv",
			gpu:       GPUInfo{Backend: GPUQSV, HWAccel: "qsv", H264Encoder: "h264_qsv", TransposeFilter: "vpp_qsv"},
			wantAccel: "-hwaccel qsv -hwaccel_output_format qsv",
			wantVF:    "-vf vpp_qsv=transpose=clock",
			forbidPix: "-pix_fmt nv12",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := ExportOptions{
				Quality:             23,
				MaxVideoBitrateKbps: &maxBR,
				UseGPU:              true,
				GPU:                 tc.gpu,
				IncludeAudio:        true,
			}
			args := strings.Join(buildReencodeArgs(info, seg, "mp4", opts, filters, "libx264", "medium", tc.gpu.H264Encoder, true, true, 0, "in.mp4", "out.mp4"), " ")
			if !strings.Contains(args, tc.wantAccel) {
				t.Errorf("expected %q in args: %s", tc.wantAccel, args)
			}
			if !strings.Contains(args, tc.wantVF) {
				t.Errorf("expected %q in args: %s", tc.wantVF, args)
			}
			if strings.Contains(args, tc.forbidPix) {
				t.Errorf("zero-copy hw transpose must omit %q: %s", tc.forbidPix, args)
			}
		})
	}
}

func TestBuildEditExportPlanAndRetry(t *testing.T) {
	vbr := 8_000_000.0 // 8000 kbps
	abr := 96_000.0    // 96 kbps
	h264Info := VideoInfo{
		Width:        1920,
		Height:       1080,
		Duration:     20,
		FrameRate:    30,
		VideoBitrate: &vbr,
		AudioBitrate: &abr,
		VideoCodec:   "h264",
		AudioCodec:   "aac",
		HasAudio:     true,
		SourceBytes:  20_240_000,
	}

	// Half-area crop (50% width) should scale MaxVideoBitrateKbps well below 8000 kbps and keep audio copy.
	halfCropSeg := NewSegment(1, "half", 0, 10)
	halfCropSeg.Crop = CropRect{X: 0.25, Y: 0, W: 0.5, H: 1.0}
	plan := BuildEditExportPlan(h264Info, halfCropSeg, "mp4", "均衡", RotationModeAuto, false, false, GPUInfo{})
	if plan.Encoder != "libx264" {
		t.Errorf("h264 source encoder = %s, want libx264", plan.Encoder)
	}
	if plan.MaxVideoBitrateKbps == nil {
		t.Fatalf("expected non-nil MaxVideoBitrateKbps")
	}
	// 8000 * 0.5^0.85 * 1.0 * 0.95 ≈ 4216 kbps (definitely < 5000 and > 2500).
	if *plan.MaxVideoBitrateKbps >= 5000 || *plan.MaxVideoBitrateKbps < 2500 {
		t.Errorf("half-area crop MaxVideoBitrateKbps = %.0f, want in [2500, 5000)", *plan.MaxVideoBitrateKbps)
	}
	if !plan.CopyAudio {
		t.Errorf("expected CopyAudio=true for unmodified AAC in MP4")
	}
	if math.Abs(plan.AreaRatio-0.5) > 0.01 {
		t.Errorf("AreaRatio = %.3f, want ~0.5", plan.AreaRatio)
	}

	// HEVC source prefers libx265 on CPU; uses H.264 with efficiency adjustment when GPU only has H.264.
	hevcInfo := h264Info
	hevcInfo.VideoCodec = "hevc"
	planHEVCCPU := BuildEditExportPlan(hevcInfo, halfCropSeg, "mp4", "均衡", RotationModeAuto, false, false, GPUInfo{})
	if planHEVCCPU.Encoder != "libx265" {
		t.Errorf("hevc source on CPU expected libx265, got %s", planHEVCCPU.Encoder)
	}
	gpuH264Only := GPUInfo{Backend: GPUNVENC, H264Encoder: "h264_nvenc"}
	planHEVCGPUH264 := BuildEditExportPlan(hevcInfo, halfCropSeg, "mp4", "均衡", RotationModeAuto, false, true, gpuH264Only)
	if planHEVCGPUH264.Encoder != "libx264" {
		t.Errorf("hevc source with H264-only GPU expected libx264, got %s", planHEVCGPUH264.Encoder)
	}
	if planHEVCGPUH264.MaxVideoBitrateKbps == nil || *planHEVCGPUH264.MaxVideoBitrateKbps >= 8000 {
		t.Errorf("cropped HEVC->H264 cap should stay below source 8000k, got %v", planHEVCGPUH264.MaxVideoBitrateKbps)
	}

	// Audio copy disabled when speed/volume/fade active or codec incompatible with MP4.
	speedSeg := halfCropSeg
	speedSeg.Speed = 1.5
	if CanCopySegmentAudio(h264Info, speedSeg, "mp4") {
		t.Errorf("speed change must disable audio copy")
	}
	opusInfo := h264Info
	opusInfo.AudioCodec = "opus"
	if CanCopySegmentAudio(opusInfo, halfCropSeg, "mp4") {
		t.Errorf("opus in mp4 must disable audio copy")
	}
	if !CanCopySegmentAudio(opusInfo, halfCropSeg, "mkv") {
		t.Errorf("opus in mkv should allow audio copy")
	}

	// Single-track audio re-encode with AudioBitrateKbps=0 caps to source 96k instead of 160k.
	audioArgs := strings.Join(buildAudioExportArgs(h264Info, "mp4", ExportOptions{IncludeAudio: true}, []string{"volume=1.5"}), " ")
	if !strings.Contains(audioArgs, "-b:a 96k") {
		t.Errorf("expected unspecified audio re-encode to cap at source 96k, got: %s", audioArgs)
	}

	// Retry trigger & tighter options when cropped output >= source slice estimate.
	estSrc := plan.EstimatedSourceBytes // 10s of 20.24 MB => ~10.12 MB
	if !ShouldRetryEditExport(halfCropSeg, estSrc, estSrc+500_000) {
		t.Errorf("expected ShouldRetryEditExport=true when cropped output exceeds source estimate")
	}
	if ShouldRetryEditExport(halfCropSeg, estSrc, estSrc/2) {
		t.Errorf("expected ShouldRetryEditExport=false when cropped output is half source estimate")
	}
	firstOpts := ExportOptions{
		Encoder:             plan.Encoder,
		Quality:             plan.Quality,
		MaxVideoBitrateKbps: plan.MaxVideoBitrateKbps,
		IncludeAudio:        true,
		CopyAudio:           true,
	}
	retryOpts, ok := BuildEditRetryOptions(firstOpts, h264Info, halfCropSeg, GPUInfo{}, estSrc, estSrc+500_000)
	if !ok {
		t.Fatalf("BuildEditRetryOptions returned ok=false")
	}
	if retryOpts.MaxVideoBitrateKbps == nil || *retryOpts.MaxVideoBitrateKbps >= *plan.MaxVideoBitrateKbps {
		t.Errorf("retry MaxVideoBitrateKbps should tighten: prev=%.0f retry=%v", *plan.MaxVideoBitrateKbps, retryOpts.MaxVideoBitrateKbps)
	}
	if retryOpts.Quality <= firstOpts.Quality {
		t.Errorf("retry Quality should increase CRF: prev=%d retry=%d", firstOpts.Quality, retryOpts.Quality)
	}
}

func TestRotationAndCropEndToEnd(t *testing.T) {
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not found:", err)
	}
	ctx := context.Background()
	tmpDir := t.TempDir()

	// Create 4-quadrant color video (160x80) so we can verify exact orientation pixel-by-pixel:
	// TL=RED, TR=GREEN, BL=BLUE, BR=WHITE.
	rawPath := filepath.Join(tmpDir, "raw.mp4")
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "nullsrc=s=160x80:d=3:r=25,format=rgb24,geq=r='if(lt(X,80),if(lt(Y,40),255,0),if(lt(Y,40),0,255))':g='if(lt(X,80),0,255)':b='if(lt(Y,40),0,255)'",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-c:v", "libx264", "-preset", "ultrafast", "-crf", "18", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "96k",
		rawPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create raw video: %v (%s)", err, string(out))
	}

	// Create phone-style rotated source: Display Matrix -90 (90° CW => display 80x160).
	srcRot90 := filepath.Join(tmpDir, "src_rot90.mp4")
	cmd = exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-display_rotation:v:0", "270",
		"-i", rawPath, "-map", "0", "-c", "copy",
		srcRot90,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create src_rot90: %v (%s)", err, string(out))
	}
	rot90Info, err := Probe(ctx, srcRot90)
	if err != nil {
		t.Fatalf("Probe src_rot90: %v", err)
	}
	if rot90Info.DisplayRotation != 90 || rot90Info.Width != 80 || rot90Info.Height != 160 {
		t.Fatalf("src_rot90 probe mismatch: DisplayRotation=%d %dx%d", rot90Info.DisplayRotation, rot90Info.Width, rot90Info.Height)
	}

	// Helper to decode 1 autorotated frame as raw RGB24 and classify 4 corners.
	decodeCorners := func(videoPath string) (w, h int, tl, tr, bl, br string) {
		t.Helper()
		info, err := Probe(ctx, videoPath)
		if err != nil {
			t.Fatalf("Probe %s: %v", videoPath, err)
		}
		w, h = info.Width, info.Height
		raw, err := runBytes(ctx, ffmpeg,
			"-hide_banner", "-loglevel", "error", "-nostdin",
			"-i", videoPath, "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1",
		)
		if err != nil {
			t.Fatalf("decode frame %s: %v", videoPath, err)
		}
		if len(raw) < w*h*3 {
			t.Fatalf("short frame %s: got %d bytes for %dx%d", videoPath, len(raw), w, h)
		}
		px := func(x, y int) string {
			i := (y*w + x) * 3
			r, g, b := raw[i], raw[i+1], raw[i+2]
			switch {
			case r > 170 && g < 90 && b < 90:
				return "RED"
			case r < 90 && g > 170 && b < 90:
				return "GREEN"
			case r < 90 && g < 90 && b > 170:
				return "BLUE"
			case r > 170 && g > 170 && b > 170:
				return "WHITE"
			default:
				return "OTHER"
			}
		}
		return w, h, px(6, 6), px(w-7, 6), px(6, h-7), px(w-7, h-7)
	}

	// 1. Fast metadata rotation on DisplayRotation=90 source:
	//    a) +90 CW => net 180 (160x80: TL=WHITE TR=BLUE BL=GREEN BR=RED)
	outMeta180 := filepath.Join(tmpDir, "meta_180.mp4")
	seg90 := NewSegment(1, "rot90", 0, rot90Info.Duration)
	seg90.Rotation = 90
	t0 := time.Now()
	if err := Export(ctx, ExportOptions{
		Input:        srcRot90,
		Destination:  outMeta180,
		Info:         rot90Info,
		Segment:      seg90,
		Format:       "mp4",
		IncludeAudio: true,
		FastCopy:     true,
		RotationMode: RotationModeAuto,
	}); err != nil {
		t.Fatalf("fast metadata +90 failed: %v", err)
	}
	metaElapsed := time.Since(t0)
	meta180Info, err := Probe(ctx, outMeta180)
	if err != nil {
		t.Fatalf("probe meta_180: %v", err)
	}
	if meta180Info.DisplayRotation != 180 {
		t.Errorf("meta_180 DisplayRotation = %d, want 180", meta180Info.DisplayRotation)
	}
	w, h, tl, tr, bl, br := decodeCorners(outMeta180)
	if w != 160 || h != 80 || tl != "WHITE" || tr != "BLUE" || bl != "GREEN" || br != "RED" {
		t.Errorf("meta_180 visual mismatch: %dx%d TL=%s TR=%s BL=%s BR=%s", w, h, tl, tr, bl, br)
	}
	sizeDiff := math.Abs(float64(meta180Info.SourceBytes-rot90Info.SourceBytes)) / float64(rot90Info.SourceBytes)
	if sizeDiff > 0.05 {
		t.Errorf("meta_180 size changed too much: src=%d out=%d (%.1f%%)", rot90Info.SourceBytes, meta180Info.SourceBytes, sizeDiff*100)
	}

	//    b) +270 CW on DisplayRotation=90 => net 0 (RESET! DisplayRotation=0, 160x80: TL=RED TR=GREEN BL=BLUE BR=WHITE)
	outMeta0 := filepath.Join(tmpDir, "meta_reset0.mp4")
	seg270 := NewSegment(1, "rot270", 0, rot90Info.Duration)
	seg270.Rotation = 270
	if err := Export(ctx, ExportOptions{
		Input:        srcRot90,
		Destination:  outMeta0,
		Info:         rot90Info,
		Segment:      seg270,
		Format:       "mp4",
		IncludeAudio: true,
		FastCopy:     true,
		RotationMode: RotationModeAuto,
	}); err != nil {
		t.Fatalf("fast metadata reset-to-0 failed: %v", err)
	}
	meta0Info, err := Probe(ctx, outMeta0)
	if err != nil {
		t.Fatalf("probe meta_reset0: %v", err)
	}
	if meta0Info.DisplayRotation != 0 {
		t.Errorf("meta_reset0 DisplayRotation = %d, want 0", meta0Info.DisplayRotation)
	}
	w, h, tl, tr, bl, br = decodeCorners(outMeta0)
	if w != 160 || h != 80 || tl != "RED" || tr != "GREEN" || bl != "BLUE" || br != "WHITE" {
		t.Errorf("meta_reset0 visual mismatch: %dx%d TL=%s TR=%s BL=%s BR=%s", w, h, tl, tr, bl, br)
	}

	// 2. True rotation on DisplayRotation=90 source (+90 CW => net 180 baked pixels, DisplayRotation MUST be 0!)
	outTrue180 := filepath.Join(tmpDir, "true_180.mp4")
	if err := Export(ctx, ExportOptions{
		Input:        srcRot90,
		Destination:  outTrue180,
		Info:         rot90Info,
		Segment:      seg90,
		Quality:      23,
		Format:       "mp4",
		Preset:       "ultrafast",
		IncludeAudio: true,
		CopyAudio:    true,
		RotationMode: RotationModeReencode,
	}); err != nil {
		t.Fatalf("true rotation +90 failed: %v", err)
	}
	true180Info, err := Probe(ctx, outTrue180)
	if err != nil {
		t.Fatalf("probe true_180: %v", err)
	}
	if true180Info.DisplayRotation != 0 {
		t.Errorf("true_180 must have DisplayRotation=0 (no double rotation), got %d", true180Info.DisplayRotation)
	}
	w, h, tl, tr, bl, br = decodeCorners(outTrue180)
	if w != 160 || h != 80 || tl != "WHITE" || tr != "BLUE" || bl != "GREEN" || br != "RED" {
		t.Errorf("true_180 visual mismatch: %dx%d TL=%s TR=%s BL=%s BR=%s", w, h, tl, tr, bl, br)
	}

	// 3. Crop on DisplayRotation=90 source (display 80x160, TL=BLUE TR=RED BL=WHITE BR=GREEN).
	//    Crop top-right quadrant (x=0.5, y=0, w=0.5, h=0.5) => MUST be solid RED 40x80 with DisplayRotation=0!
	outCropRot := filepath.Join(tmpDir, "crop_rot90.mp4")
	segCropRot := NewSegment(1, "crop_rot", 0, rot90Info.Duration)
	segCropRot.Crop = CropRect{X: 0.5, Y: 0, W: 0.5, H: 0.5}
	if err := Export(ctx, ExportOptions{
		Input:        srcRot90,
		Destination:  outCropRot,
		Info:         rot90Info,
		Segment:      segCropRot,
		Quality:      23,
		Format:       "mp4",
		Preset:       "ultrafast",
		IncludeAudio: true,
		CopyAudio:    true,
	}); err != nil {
		t.Fatalf("crop on rotated source failed: %v", err)
	}
	cropRotInfo, err := Probe(ctx, outCropRot)
	if err != nil {
		t.Fatalf("probe crop_rot90: %v", err)
	}
	if cropRotInfo.DisplayRotation != 0 {
		t.Errorf("crop_rot90 DisplayRotation = %d, want 0", cropRotInfo.DisplayRotation)
	}
	w, h, tl, tr, bl, br = decodeCorners(outCropRot)
	if w != 40 || h != 80 || tl != "RED" || tr != "RED" || bl != "RED" || br != "RED" {
		t.Errorf("crop_rot90 expected solid RED 40x80, got %dx%d TL=%s TR=%s BL=%s BR=%s", w, h, tl, tr, bl, br)
	}

	// 4. HDR 10-bit PQ HEVC lossless metadata rotation preserves HDR tags and pix_fmt!
	srcHDR := filepath.Join(tmpDir, "src_hdr.mp4")
	cmd = exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=s=160x90:d=1:r=25",
		"-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", "yuv420p10le",
		"-color_primaries", "bt2020", "-color_trc", "smpte2084", "-colorspace", "bt2020nc",
		"-x265-params", "log-level=error:hdr-opt=1:repeat-headers=1:colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc",
		"-tag:v", "hvc1",
		srcHDR,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create srcHDR: %v (%s)", err, string(out))
	}
	hdrInfo, err := Probe(ctx, srcHDR)
	if err != nil {
		t.Fatalf("probe srcHDR: %v", err)
	}
	outHDRRot := filepath.Join(tmpDir, "out_hdr_rot90.mp4")
	segHDR := NewSegment(1, "hdr_rot", 0, hdrInfo.Duration)
	segHDR.Rotation = 90
	if err := Export(ctx, ExportOptions{
		Input:        srcHDR,
		Destination:  outHDRRot,
		Info:         hdrInfo,
		Segment:      segHDR,
		Format:       "mp4",
		FastCopy:     true,
		RotationMode: RotationModeAuto,
	}); err != nil {
		t.Fatalf("HDR lossless rotation failed: %v", err)
	}
	hdrOutInfo, err := Probe(ctx, outHDRRot)
	if err != nil {
		t.Fatalf("probe outHDRRot: %v", err)
	}
	if hdrOutInfo.DisplayRotation != 90 || !hdrOutInfo.IsHDR() || hdrOutInfo.VideoPixFmt != "yuv420p10le" {
		t.Errorf("HDR lossless rotation lost metadata: DisplayRotation=%d IsHDR=%v pix=%s",
			hdrOutInfo.DisplayRotation, hdrOutInfo.IsHDR(), hdrOutInfo.VideoPixFmt)
	}

	// 5. Realistic cropped video size reduction test (complex noisy content, 50% area crop).
	srcComplex := filepath.Join(tmpDir, "complex_640x360.mp4")
	cmd = exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=s=640x360:d=4:r=25,noise=alls=14:allf=t",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=4",
		"-c:v", "libx264", "-preset", "fast", "-b:v", "2400k", "-maxrate", "2400k", "-bufsize", "4800k", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "96k",
		srcComplex,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create complex video: %v (%s)", err, string(out))
	}
	complexInfo, err := Probe(ctx, srcComplex)
	if err != nil {
		t.Fatalf("probe complex video: %v", err)
	}
	cropHalf := NewSegment(1, "crop_half", 0, complexInfo.Duration)
	cropHalf.Crop = CropRect{X: 0.25, Y: 0, W: 0.5, H: 1.0}
	plan := BuildEditExportPlan(complexInfo, cropHalf, "mp4", "均衡", RotationModeAuto, false, false, GPUInfo{})
	outCropHalf := filepath.Join(tmpDir, "complex_crop_half.mp4")
	if err := Export(ctx, ExportOptions{
		Input:               srcComplex,
		Destination:         outCropHalf,
		Info:                complexInfo,
		Segment:             cropHalf,
		Encoder:             plan.Encoder,
		Quality:             plan.Quality,
		MaxVideoBitrateKbps: plan.MaxVideoBitrateKbps,
		Format:              "mp4",
		IncludeAudio:        true,
		CopyAudio:           plan.CopyAudio,
	}); err != nil {
		t.Fatalf("crop half export failed: %v", err)
	}
	cropHalfInfo, err := Probe(ctx, outCropHalf)
	if err != nil {
		t.Fatalf("probe outCropHalf: %v", err)
	}
	if cropHalfInfo.Width != 320 || cropHalfInfo.Height != 360 {
		t.Errorf("cropped dimensions = %dx%d, want 320x360", cropHalfInfo.Width, cropHalfInfo.Height)
	}
	if cropHalfInfo.SourceBytes >= int64(float64(complexInfo.SourceBytes)*0.75) {
		t.Errorf("50%% area crop did not shrink noticeably: src=%d B, out=%d B (ratio=%.2f)",
			complexInfo.SourceBytes, cropHalfInfo.SourceBytes, float64(cropHalfInfo.SourceBytes)/float64(complexInfo.SourceBytes))
	}
	t.Logf("E2E OK: metaRotate=%dms (src=%dB out=%dB) | HDR10 preserved | crop50%%: src=%dB -> out=%dB (%.1f%% smaller)",
		metaElapsed.Milliseconds(), rot90Info.SourceBytes, meta180Info.SourceBytes,
		complexInfo.SourceBytes, cropHalfInfo.SourceBytes,
		100.0*(1.0-float64(cropHalfInfo.SourceBytes)/float64(complexInfo.SourceBytes)))
}
