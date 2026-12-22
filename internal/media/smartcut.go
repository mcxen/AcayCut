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

func CanLosslessRotate(info VideoInfo, seg ClipSegment, format string, opts ExportOptions) bool {
	if info.DisplayRotation != 0 || info.IsHDR() || info.DolbyVisionProfile > 0 {
		return false
	}
	if format != "mp4" && format != "mov" {
		return false
	}
	if seg.Rotation != 90 && seg.Rotation != 180 && seg.Rotation != 270 {
		return false
	}
	if !seg.Crop.IsFull() || seg.Mirror || math.Abs(seg.Speed-1) > 1e-6 ||
		seg.FadeIn > 0 || seg.FadeOut > 0 || math.Abs(seg.Volume-1) > 1e-6 {
		return false
	}
	if opts.MaxEdge > 0 || opts.MaxFPS > 0 || opts.OutputWidth > 0 || opts.OutputHeight > 0 ||
		opts.SquarePixels || opts.PreserveDisplayAspect || opts.VideoBitrateKbps != nil || opts.MaxVideoBitrateKbps != nil {
		return false
	}
	return true
}

func CanSmartCut(info VideoInfo, seg ClipSegment, opts ExportOptions) bool {
	if info.IsHDR() || info.DolbyVisionProfile > 0 || info.IsInterlaced() {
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
	switch clockwiseDeg {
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

func exportLosslessCopy(ctx context.Context, ffmpeg, format string, opts ExportOptions, displayRotCCW int) error {
	seg := opts.Segment
	args := []string{"-hide_banner", "-nostdin", "-y", "-ignore_unknown"}
	if displayRotCCW != 0 {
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
		args = append(args, "-c:a", "copy")
	}
	args = append(args, subCodecArgs...)
	args = append(args, "-map_metadata", "0")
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
	return runProgress(ctx, ffmpeg, args, seg.End-seg.Start, opts.Progress)
}

func exportSmartCut(ctx context.Context, ffmpeg, format string, opts ExportOptions) error {
	seg := opts.Segment
	info := opts.Info

	if seg.Start <= 0.02 {
		return exportLosslessCopy(ctx, ffmpeg, format, opts, 0)
	}

	scanSpan := math.Min(15.0, math.Max(3.0, seg.End-seg.Start))
	_, hasAt, nextKF, hasNext, err := FindNextKeyframe(ctx, opts.Input, seg.Start, scanSpan)
	if err != nil {
		return err
	}
	if hasAt {
		return exportLosslessCopy(ctx, ffmpeg, format, opts, 0)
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
