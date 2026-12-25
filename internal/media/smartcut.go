package media

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func ListKeyframes(ctx context.Context, input string) ([]float64, error) {
	fp, hasFP := statFingerprint(input)
	if hasFP {
		if cached, ok := getCachedKeyframes(fp); ok {
			return cached, nil
		}
	}
	ffprobe, err := Resolve("ffprobe")
	if err != nil {
		return nil, err
	}
	out, err := runStdout(ctx, ffprobe,
		"-v", "error",
		"-select_streams", "v:0",
		"-skip_frame", "nokey",
		"-show_entries", "packet=pts_time,dts_time,flags",
		"-of", "csv=p=0",
		input,
	)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(out, "\n")
	kfs := make([]float64, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 3 || !strings.Contains(parts[2], "K") {
			continue
		}
		tsStr := strings.TrimSpace(parts[0])
		if tsStr == "" || tsStr == "N/A" {
			tsStr = strings.TrimSpace(parts[1])
		}
		ts, parseErr := strconv.ParseFloat(tsStr, 64)
		if parseErr != nil || math.IsNaN(ts) || math.IsInf(ts, 0) || ts < 0 {
			continue
		}
		kfs = append(kfs, ts)
	}
	if len(kfs) == 0 {
		return nil, nil
	}
	sort.Float64s(kfs)
	dedup := kfs[:0]
	for _, ts := range kfs {
		if len(dedup) == 0 || ts-dedup[len(dedup)-1] > 0.005 {
			dedup = append(dedup, ts)
		}
	}
	if hasFP {
		putCachedKeyframes(fp, dedup)
	}
	return dedup, nil
}

func ConcatFiles(ctx context.Context, inputs []string, destination, format string, totalDuration float64, progress func(float64)) error {
	if len(inputs) == 0 {
		return fmt.Errorf("没有可合并的视频片段。")
	}
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		return err
	}
	work, err := MkdirWork("acaycut-concat-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	var sb strings.Builder
	for _, p := range inputs {
		sb.WriteString("file '")
		sb.WriteString(escapeConcatPath(p))
		sb.WriteString("'\n")
	}
	listPath := filepath.Join(work, "concat.txt")
	if err := os.WriteFile(listPath, []byte(sb.String()), 0o600); err != nil {
		return err
	}

	args := []string{
		"-hide_banner", "-nostdin", "-y", "-ignore_unknown",
		"-f", "concat", "-safe", "0",
		"-i", listPath,
		"-map", "0",
		"-c", "copy",
		"-max_muxing_queue_size", "4096",
		"-avoid_negative_ts", "make_zero",
	}
	if format == "mp4" || format == "mov" {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, "-progress", "pipe:1", destination)
	return runProgress(ctx, ffmpeg, args, math.Max(0.1, totalDuration), progress)
}

func FindNextKeyframe(ctx context.Context, input string, fromSeconds, maxScanSeconds float64) (atOrBefore float64, hasAt bool, nextKF float64, hasNext bool, err error) {
	ffprobe, err := Resolve("ffprobe")
	if err != nil {
		return 0, false, 0, false, err
	}
	scanStart := math.Max(0, fromSeconds-0.05)
	scanDur := math.Max(2, maxScanSeconds)
	out, err := runStdout(ctx, ffprobe,
		"-v", "error",
		"-select_streams", "v:0",
		"-skip_frame", "nokey",
		"-read_intervals", fmt.Sprintf("%s%%+%s", numStr(scanStart), numStr(scanDur)),
		"-show_entries", "packet=pts_time,dts_time,flags",
		"-of", "csv=p=0",
		input,
	)
	if err != nil {
		return 0, false, 0, false, err
	}
	tol := 0.025
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 3 {
			continue
		}
		flags := strings.TrimSpace(parts[2])
		if !strings.Contains(flags, "K") {
			continue
		}
		tsStr := strings.TrimSpace(parts[0])
		if tsStr == "" || tsStr == "N/A" {
			tsStr = strings.TrimSpace(parts[1])
		}
		ts, parseErr := strconv.ParseFloat(tsStr, 64)
		if parseErr != nil || math.IsNaN(ts) || math.IsInf(ts, 0) {
			continue
		}
		if math.Abs(ts-fromSeconds) <= tol {
			atOrBefore = ts
			hasAt = true
			return atOrBefore, true, ts, true, nil
		}
		if ts > fromSeconds+tol {
			nextKF = ts
			hasNext = true
			return atOrBefore, hasAt, nextKF, true, nil
		}
	}
	return atOrBefore, hasAt, nextKF, hasNext, nil
}

type RotationMode string

const (
	RotationModeAuto     RotationMode = "auto"
	RotationModeReencode RotationMode = "reencode"
)

type RotationPath string

const (
	RotationPathNone     RotationPath = "none"
	RotationPathMetadata RotationPath = "metadata"
	RotationPathReencode RotationPath = "reencode"
)

type RotationDecision struct {
	Path               RotationPath
	SourceDisplayCW    int
	UserRotationCW     int
	NetRotationCW      int
	DisplayRotationCCW int
	ReasonCode         string
	Reason             string
}

// NormalizeRotationCW snaps an angle in clockwise degrees to {0, 90, 180, 270}.
func NormalizeRotationCW(deg int) int {
	norm := ((int(math.Round(float64(deg)/90.0))*90)%360 + 360) % 360
	if norm == 90 || norm == 180 || norm == 270 {
		return norm
	}
	return 0
}

// ComposeRotationCW computes the net clockwise rotation when applying userCW on top of sourceDisplayCW.
// Both inputs and the result are in clockwise degrees ∈ {0, 90, 180, 270}.
func ComposeRotationCW(sourceDisplayCW, userCW int) int {
	return NormalizeRotationCW(NormalizeRotationCW(sourceDisplayCW) + NormalizeRotationCW(userCW))
}

// DisplayRotationCCW converts a net clockwise rotation (0/90/180/270) to FFmpeg's
// -display_rotation input option value in counter-clockwise degrees (0/270/180/90).
func DisplayRotationCCW(netClockwiseDeg int) int {
	switch NormalizeRotationCW(netClockwiseDeg) {
	case 90:
		return 270
	case 180:
		return 180
	case 270:
		return 90
	default:
		return 0
	}
}

// MapDisplayCropToRaw maps a crop rectangle (cx, cy, cw, ch) defined in post-autorotate display
// coordinates (dispW × dispH) back to stored (pre-autorotate) frame coordinates for -noautorotate pipelines.
func MapDisplayCropToRaw(sourceDisplayCW, dispW, dispH, cx, cy, cw, ch int) (rx, ry, rw, rh int) {
	if cw <= 0 || ch <= 0 {
		return 0, 0, 0, 0
	}
	switch NormalizeRotationCW(sourceDisplayCW) {
	case 90:
		// Forward 90° CW: x_d = H_r - 1 - y_r, y_d = x_r (with W_r = dispH, H_r = dispW).
		return cy, dispW - cx - cw, ch, cw
	case 180:
		// Forward 180°: x_d = W_r - 1 - x_r, y_d = H_r - 1 - y_r.
		return dispW - cx - cw, dispH - cy - ch, cw, ch
	case 270:
		// Forward 270° CW (90° CCW): x_d = y_r, y_d = W_r - 1 - x_r (with W_r = dispH, H_r = dispW).
		return dispH - cy - ch, cx, ch, cw
	default:
		return cx, cy, cw, ch
	}
}

// CanCopyVideoCodec reports whether a video stream codec can be losslessly stream-copied into format.
func CanCopyVideoCodec(codec, format string) bool {
	c := strings.ToLower(strings.TrimSpace(codec))
	if c == "" || c == "unknown" {
		return true
	}
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "mkv" {
		return true
	}
	switch c {
	case "h264", "hevc", "h265", "av1", "mpeg4", "mpeg2video", "mjpeg", "vp9":
		return true
	case "prores", "dnxhd", "qtrle":
		return f == "mov"
	default:
		return false
	}
}

// EvaluateRotation decides whether a segment's rotation takes the lossless metadata path
// (stream copy + -display_rotation) or requires true pixel rotation (transpose re-encode),
// returning exact composed angles and a human-readable Chinese explanation.
func EvaluateRotation(info VideoInfo, seg ClipSegment, format string, opts ExportOptions) RotationDecision {
	srcCW := NormalizeRotationCW(info.DisplayRotation)
	userCW := NormalizeRotationCW(seg.Rotation)
	netCW := ComposeRotationCW(srcCW, userCW)
	dec := RotationDecision{
		SourceDisplayCW:    srcCW,
		UserRotationCW:     userCW,
		NetRotationCW:      netCW,
		DisplayRotationCCW: DisplayRotationCCW(netCW),
	}
	if userCW == 0 {
		dec.Path = RotationPathNone
		dec.ReasonCode = "none"
		return dec
	}

	f := strings.ToLower(strings.TrimSpace(format))
	if f != "mov" && f != "mkv" {
		f = "mp4"
	}

	if opts.RotationMode == RotationModeReencode {
		dec.Path = RotationPathReencode
		dec.ReasonCode = "user_compat"
		dec.Reason = "已选择真旋转（兼容所有播放器），将重编码像素"
		return dec
	}

	var pixelEdits []string
	if !seg.Crop.IsFull() {
		pixelEdits = append(pixelEdits, "画面裁剪")
	}
	if seg.Mirror {
		pixelEdits = append(pixelEdits, "水平镜像")
	}
	if math.Abs(seg.Speed-1) > 1e-6 {
		pixelEdits = append(pixelEdits, "变速")
	}
	if seg.FadeIn > 0 || seg.FadeOut > 0 {
		pixelEdits = append(pixelEdits, "淡入淡出")
	}
	if math.Abs(seg.Volume-1) > 1e-6 {
		pixelEdits = append(pixelEdits, "音量调整")
	}
	if len(pixelEdits) > 0 {
		dec.Path = RotationPathReencode
		dec.ReasonCode = "pixel_edits"
		dec.Reason = fmt.Sprintf("叠加了%s，需走真旋转重编码", strings.Join(pixelEdits, "、"))
		return dec
	}

	if opts.MaxEdge > 0 || opts.MaxFPS > 0 || opts.OutputWidth > 0 || opts.OutputHeight > 0 ||
		opts.SquarePixels || opts.PreserveDisplayAspect || opts.VideoBitrateKbps != nil ||
		opts.MaxVideoBitrateKbps != nil || strings.EqualFold(strings.TrimSpace(opts.Deinterlace), "on") {
		dec.Path = RotationPathReencode
		dec.ReasonCode = "encode_options"
		dec.Reason = "已设置缩放/帧率/码率等重编码参数，需走真旋转"
		return dec
	}

	if f == "mkv" {
		dec.Path = RotationPathReencode
		dec.ReasonCode = "mkv_container"
		dec.Reason = "MKV 容器不支持通用无损旋转标记（改用 MP4/MOV 可秒出）"
		return dec
	}

	if !CanCopyVideoCodec(info.VideoCodec, f) {
		dec.Path = RotationPathReencode
		dec.ReasonCode = "unsupported_video_codec"
		dec.Reason = fmt.Sprintf("源编码 %s 不支持直接无损写入 %s，需走真旋转重编码", strings.ToUpper(info.VideoCodec), strings.ToUpper(f))
		return dec
	}

	if !opts.FastCopy && seg.Start > 0.02 {
		dec.Path = RotationPathReencode
		dec.ReasonCode = "precise_trim_start"
		dec.Reason = "精确导出起点不在片头，非关键帧起点需走真旋转重编码（切换快速复制可秒出）"
		return dec
	}

	dec.Path = RotationPathMetadata
	if netCW == 0 {
		dec.ReasonCode = "lossless_reset_zero"
		dec.Reason = fmt.Sprintf("快速元数据旋转（源 %d° + %d° → 归零 0°）：不重编码、秒出、体积不变", srcCW, userCW)
	} else if srcCW != 0 {
		dec.ReasonCode = "lossless_metadata"
		dec.Reason = fmt.Sprintf("快速元数据旋转（源 %d° + %d° → 净 %d°）：不重编码、秒出、体积不变", srcCW, userCW, netCW)
	} else {
		dec.ReasonCode = "lossless_metadata"
		dec.Reason = fmt.Sprintf("快速元数据旋转（写入显示方向 %d°）：不重编码、秒出、体积不变", netCW)
	}
	return dec
}

func CanLosslessRotate(info VideoInfo, seg ClipSegment, format string, opts ExportOptions) bool {
	return EvaluateRotation(info, seg, format, opts).Path == RotationPathMetadata
}

func CanSmartCut(info VideoInfo, seg ClipSegment, opts ExportOptions) bool {
	if info.DisplayRotation != 0 || info.IsHDR() || info.DolbyVisionProfile > 0 || info.IsInterlaced() {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(opts.Deinterlace), "on") {
		return false
	}
	if !seg.Crop.IsFull() || seg.Rotation != 0 || seg.Mirror ||
		math.Abs(seg.Speed-1) > 1e-6 || seg.FadeIn > 0 || seg.FadeOut > 0 || math.Abs(seg.Volume-1) > 1e-6 {
		return false
	}
	if opts.MaxEdge > 0 || opts.MaxFPS > 0 || opts.OutputWidth > 0 || opts.OutputHeight > 0 ||
		opts.SquarePixels || opts.PreserveDisplayAspect || opts.VideoBitrateKbps != nil || opts.MaxVideoBitrateKbps != nil ||
		opts.Tune != "" || opts.TwoPass || opts.AudioChannels > 0 {
		return false
	}
	if opts.PreserveSubtitles && opts.Format != "mkv" && len(info.TextSubtitleStreams()) > 0 {
		return false
	}
	// The body is packet-copied; a transcoded head could have another audio codec.
	if opts.IncludeAudio && info.HasAudio && !info.CanCopyAudio(opts.Format) {
		return false
	}
	if seg.End-seg.Start < 2.0 {
		return false
	}
	codec := strings.ToLower(info.VideoCodec)
	if codec != "h264" && codec != "hevc" {
		return false
	}
	pix := strings.ToLower(info.VideoPixFmt)
	if pix != "" && pix != "yuv420p" && pix != "yuvj420p" {
		return false
	}
	return true
}

func ccwDisplayRotation(clockwiseDeg int) int {
	return DisplayRotationCCW(clockwiseDeg)
}

func buildLosslessCopyArgs(format string, opts ExportOptions, overrideDisplayRot bool, displayRotCCW int) []string {
	seg := opts.Segment
	args := []string{"-hide_banner", "-nostdin", "-y", "-ignore_unknown"}
	if overrideDisplayRot {
		args = append(args, "-display_rotation:v:0", strconv.Itoa(displayRotCCW))
	}
	args = append(args,
		"-noaccurate_seek",
		"-ss", numStr(seg.Start),
		"-i", opts.Input,
		"-t", numStr(seg.End-seg.Start),
		"-map", "0:v:0",
	)
	if opts.IncludeAudio {
		args = append(args, "-map", "0:a?")
	}
	subMapArgs, subCodecArgs := buildSubtitleExportArgs(opts.Info, format, opts.PreserveSubtitles || format == "mkv")
	args = append(args, subMapArgs...)
	args = append(args, "-c:v", "copy")
	if opts.IncludeAudio {
		if len(opts.Info.AudioStreams) > 1 && !opts.Info.CanCopyAudio(format) {
			// Convert only incompatible tracks, not a second, copyable spatial track.
			args = append(args, buildAudioExportArgs(opts.Info, format, ExportOptions{CopyAudio: true}, nil)...)
		} else if opts.Info.HasAudio && opts.Info.AudioCodec != "" && !opts.Info.CanCopyAudio(format) {
			args = append(args, "-c:a", "aac", "-b:a", "128k")
		} else {
			args = append(args, "-c:a", "copy")
		}
	}
	args = append(args, subCodecArgs...)
	args = append(args, "-map_metadata", "0")
	if overrideDisplayRot && displayRotCCW == 0 {
		args = append(args, "-metadata:s:v:0", "rotate=")
	}
	if opts.Info.Duration > 0 && seg.Start <= 0.05 && seg.End >= opts.Info.Duration-0.05 {
		args = append(args, "-map_chapters", "0")
	}
	args = append(args,
		"-max_muxing_queue_size", "4096",
		"-avoid_negative_ts", "make_zero",
	)
	if format == "mp4" || format == "mov" {
		args = append(args, "-movflags", "+faststart+use_metadata_tags")
	}
	args = append(args, "-progress", "pipe:1", opts.Destination)
	return args
}

func exportLosslessCopy(ctx context.Context, ffmpeg, format string, opts ExportOptions, overrideDisplayRot bool, displayRotCCW int) error {
	seg := opts.Segment
	args := buildLosslessCopyArgs(format, opts, overrideDisplayRot, displayRotCCW)
	return runProgress(ctx, ffmpeg, args, seg.End-seg.Start, opts.Progress)
}

func exportSmartCut(ctx context.Context, ffmpeg, format string, opts ExportOptions) error {
	seg := opts.Segment
	info := opts.Info

	if seg.Start <= 0.02 {
		return exportLosslessCopy(ctx, ffmpeg, format, opts, false, 0)
	}

	scanSpan := math.Min(15.0, math.Max(3.0, seg.End-seg.Start))
	_, hasAt, nextKF, hasNext, err := FindNextKeyframe(ctx, opts.Input, seg.Start, scanSpan)
	if err != nil {
		return err
	}
	if hasAt {
		return exportLosslessCopy(ctx, ffmpeg, format, opts, false, 0)
	}
	if !hasNext || nextKF <= seg.Start+0.02 || nextKF >= seg.End-0.25 {
		return fmt.Errorf("smartcut: no usable split keyframe")
	}

	work, err := MkdirWork("acaycut-smartcut-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	headPath := filepath.Join(work, "head."+format)
	bodyPath := filepath.Join(work, "body."+format)
	listPath := filepath.Join(work, "concat.txt")

	logicalCodec := "libx264"
	if strings.EqualFold(info.VideoCodec, "hevc") {
		logicalCodec = "libx265"
	}
	hwEnc := ""
	if opts.UseGPU && opts.GPU.Available() {
		hwEnc = opts.GPU.EncoderFor(logicalCodec)
	}
	srcBitrate := SourceVideoBitrateKbps(info)

	headDur := nextKF - seg.Start
	buildHeadArgs := func(useHW bool) []string {
		args := []string{"-hide_banner", "-nostdin", "-y", "-ignore_unknown", "-threads", "0"}
		if useHW && opts.GPU.HWAccel != "" {
			args = append(args, "-hwaccel", opts.GPU.HWAccel)
		}
		args = append(args,
			"-ss", numStr(seg.Start),
			"-i", opts.Input,
			"-t", numStr(headDur),
			"-map", "0:v:0",
		)
		if opts.IncludeAudio {
			args = append(args, "-map", "0:a?")
		}
		activeEnc := logicalCodec
		if useHW && hwEnc != "" {
			activeEnc = hwEnc
			args = append(args, gpuEncodeArgs(opts.GPU.Backend, hwEnc, "fast", opts.Quality, srcBitrate, nil)...)
		} else {
			args = append(args, "-c:v", logicalCodec, "-preset", "fast", "-pix_fmt", "yuv420p")
			if srcBitrate != nil {
				br := math.Max(64, *srcBitrate)
				args = append(args,
					"-b:v", fmt.Sprintf("%.0fk", br),
					"-maxrate", fmt.Sprintf("%.0fk", math.Max(64, br*1.5)),
					"-bufsize", fmt.Sprintf("%.0fk", math.Max(128, br*2)),
				)
			} else {
				args = append(args, "-crf", strconv.Itoa(max(1, min(51, opts.Quality))))
			}
		}
		if info.VideoTimescale > 0 && (format == "mp4" || format == "mov") {
			args = append(args, "-video_track_timescale", strconv.Itoa(info.VideoTimescale))
		}
		if opts.IncludeAudio {
			if info.CanCopyAudio(format) {
				args = append(args, "-c:a", "copy")
			} else {
				args = append(args, "-c:a", "aac", "-b:a", "160k")
			}
		}
		if (format == "mp4" || format == "mov") && isHEVCEncoder(activeEnc) {
			args = append(args, "-tag:v", "hvc1")
		}
		args = append(args,
			"-max_muxing_queue_size", "4096",
			"-avoid_negative_ts", "make_zero",
			"-progress", "pipe:1",
			headPath,
		)
		return args
	}

	headProg := func(p float64) {
		if opts.Progress != nil {
			opts.Progress(p * 0.45)
		}
	}
	if hwEnc != "" {
		if err := runProgress(ctx, ffmpeg, buildHeadArgs(true), headDur, headProg); err != nil {
			if ctx.Err() != nil {
				return err
			}
			_ = os.Remove(headPath)
			if err2 := runProgress(ctx, ffmpeg, buildHeadArgs(false), headDur, headProg); err2 != nil {
				return err2
			}
		}
	} else {
		if err := runProgress(ctx, ffmpeg, buildHeadArgs(false), headDur, headProg); err != nil {
			return err
		}
	}

	bodyStart := math.Max(0, nextKF-0.002)
	bodyDur := seg.End - nextKF
	bodyArgs := []string{
		"-hide_banner", "-nostdin", "-y", "-ignore_unknown",
		"-noaccurate_seek",
		"-ss", numStr(bodyStart),
		"-i", opts.Input,
		"-t", numStr(bodyDur),
		"-map", "0:v:0",
	}
	if opts.IncludeAudio {
		bodyArgs = append(bodyArgs, "-map", "0:a?")
	}
	if format == "mkv" {
		subMap, subCodec := buildSubtitleExportArgs(info, format, true)
		bodyArgs = append(bodyArgs, subMap...)
		bodyArgs = append(bodyArgs, "-c", "copy")
		bodyArgs = append(bodyArgs, subCodec...)
	} else {
		bodyArgs = append(bodyArgs, "-c", "copy")
	}
	bodyArgs = append(bodyArgs,
		"-max_muxing_queue_size", "4096",
		"-avoid_negative_ts", "make_zero",
		"-progress", "pipe:1",
		bodyPath,
	)
	if err := runProgress(ctx, ffmpeg, bodyArgs, bodyDur, func(p float64) {
		if opts.Progress != nil {
			opts.Progress(0.45 + p*0.40)
		}
	}); err != nil {
		return err
	}

	concatContent := fmt.Sprintf("file '%s'\nfile '%s'\n", escapeConcatPath(headPath), escapeConcatPath(bodyPath))
	if err := os.WriteFile(listPath, []byte(concatContent), 0o600); err != nil {
		return err
	}

	concatArgs := []string{
		"-hide_banner", "-nostdin", "-y", "-ignore_unknown",
		"-f", "concat", "-safe", "0",
		"-i", listPath,
		"-map", "0",
		"-c", "copy",
		"-max_muxing_queue_size", "4096",
		"-avoid_negative_ts", "make_zero",
	}
	if format == "mp4" || format == "mov" {
		concatArgs = append(concatArgs, "-movflags", "+faststart")
	}
	concatArgs = append(concatArgs, "-progress", "pipe:1", opts.Destination)
	return runProgress(ctx, ffmpeg, concatArgs, seg.End-seg.Start, func(p float64) {
		if opts.Progress != nil {
			opts.Progress(0.85 + p*0.15)
		}
	})
}

func escapeConcatPath(p string) string {
	return strings.ReplaceAll(filepath.ToSlash(p), "'", "'\\''")
}

func parseTimescale(timeBase string) int {
	parts := strings.Split(strings.TrimSpace(timeBase), "/")
	if len(parts) != 2 {
		return 0
	}
	num, err1 := strconv.Atoi(parts[0])
	den, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || num != 1 || den <= 0 {
		return 0
	}
	return den
}
