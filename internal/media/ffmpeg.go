package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type ExportOptions struct {
	Input                 string
	Destination           string
	Info                  VideoInfo
	Segment               ClipSegment
	Quality               int
	Format                string
	VideoBitrateKbps      *float64
	MaxVideoBitrateKbps   *float64
	MaxEdge               int
	MaxFPS                float64
	AudioBitrateKbps      int
	Encoder               string
	Preset                string
	IncludeAudio          bool
	CopyAudio             bool
	PreserveSubtitles     bool
	FastCopy              bool
	UseGPU                bool
	GPU                   GPUInfo
	OutputWidth           int
	OutputHeight          int
	SquarePixels          bool
	PreserveDisplayAspect bool
	Progress              func(float64)
}

func Resolve(name string) (string, error) {
	executable := name
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	if exePath, err := os.Executable(); err == nil {
		base := filepath.Dir(exePath)
		candidates := []string{
			filepath.Join(base, "tools", executable),
			filepath.Join(base, executable),
			filepath.Join(base, "..", "Resources", "tools", executable),
		}
		for _, candidate := range candidates {
			if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
				return candidate, nil
			}
		}
	}
	if found, err := exec.LookPath(executable); err == nil {
		return found, nil
	}
	return "", fmt.Errorf("找不到 %s。请重新安装 AcayCut，或将 FFmpeg 放入应用的 tools 文件夹。", executable)
}

func UniquePath(folder, name string) string {
	candidate := filepath.Join(folder, name)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for suffix := 2; ; suffix++ {
		candidate = filepath.Join(folder, fmt.Sprintf("%s_%d%s", stem, suffix, ext))
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
}

type ffprobeOutput struct {
	Streams []ffprobeStream `json:"streams"`
	Format  ffprobeFormat   `json:"format"`
}

type ffprobeFormat struct {
	Duration string `json:"duration"`
	BitRate  string `json:"bit_rate"`
}

type ffprobeStream struct {
	CodecType      string            `json:"codec_type"`
	CodecName      string            `json:"codec_name"`
	Profile        string            `json:"profile"`
	PixFmt         string            `json:"pix_fmt"`
	TimeBase       string            `json:"time_base"`
	Width          int               `json:"width"`
	Height         int               `json:"height"`
	AvgFrameRate   string            `json:"avg_frame_rate"`
	RFrameRate     string            `json:"r_frame_rate"`
	BitRate        string            `json:"bit_rate"`
	ColorTransfer  string            `json:"color_transfer"`
	ColorPrimaries string            `json:"color_primaries"`
	ColorSpace     string            `json:"color_space"`
	ColorRange     string            `json:"color_range"`
	SAR            string            `json:"sample_aspect_ratio"`
	Tags           map[string]string `json:"tags"`
	SideDataList   []map[string]any  `json:"side_data_list"`
}

func Probe(ctx context.Context, path string) (VideoInfo, error) {
	ffprobe, err := Resolve("ffprobe")
	if err != nil {
		return VideoInfo{}, err
	}
	out, err := runStdout(ctx, ffprobe, "-v", "error", "-show_streams", "-show_format", "-of", "json", path)
	if err != nil {
		return VideoInfo{}, err
	}
	var parsed ffprobeOutput
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		return VideoInfo{}, fmt.Errorf("无法解析视频元数据：%w", err)
	}
	duration, err := strconv.ParseFloat(strings.TrimSpace(parsed.Format.Duration), 64)
	if err != nil || duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		return VideoInfo{}, errors.New("没有读取到有效的视频时长。")
	}

	var videoStreams []ffprobeStream
	var audioStream *ffprobeStream
	for i := range parsed.Streams {
		st := &parsed.Streams[i]
		switch st.CodecType {
		case "video":
			videoStreams = append(videoStreams, *st)
		case "audio":
			if audioStream == nil {
				audioStream = st
			}
		}
	}
	if len(videoStreams) == 0 {
		return VideoInfo{}, errors.New("这个文件没有视频画面。")
	}
	vs := videoStreams[0]
	fps := parseRational(vs.AvgFrameRate)
	if fps <= 0 {
		fps = parseRational(vs.RFrameRate)
	}
	if fps <= 0 {
		fps = 30
	}
	displayRotation := parseDisplayRotation(vs)
	width, height := vs.Width, vs.Height
	if displayRotation == 90 || displayRotation == 270 {
		width, height = height, width
	}
	if width <= 0 || height <= 0 {
		return VideoInfo{}, errors.New("没有读取到有效的视频画面尺寸。")
	}
	var aBitrate *float64
	audioCodec := ""
	if audioStream != nil {
		aBitrate = parseOptionalFloat(audioStream.BitRate)
		audioCodec = audioStream.CodecName
	}
	vBitrate := parseOptionalFloat(vs.BitRate)
	if vBitrate == nil {
		if fmtBitrate := parseOptionalFloat(parsed.Format.BitRate); fmtBitrate != nil {
			v := *fmtBitrate
			if audioStream != nil {
				audio := 160_000.0
				if aBitrate != nil && *aBitrate > 0 {
					audio = *aBitrate
				}
				if v > audio+64_000 {
					v -= audio
				}
			}
			vBitrate = &v
		}
	}
	var sourceBytes int64
	if st, err := os.Stat(path); err == nil {
		sourceBytes = st.Size()
	}

	transfer := vs.ColorTransfer
	dvProfile := 0
	dvCompat := 0
	for _, sd := range vs.SideDataList {
		if strVal(sd["side_data_type"]) != "DOVI configuration record" {
			continue
		}
		dvProfile = intVal(sd["dv_profile"])
		dvCompat = intVal(sd["dv_bl_signal_compatibility_id"])
		if (transfer == "" || transfer == "unknown" || transfer == "unspecified") && dvProfile == 8 && dvCompat == 4 {
			transfer = "arib-std-b67"
		}
	}

	sar := parseRational(vs.SAR)
	if sar <= 0 {
		sar = 1
	}
	if displayRotation == 90 || displayRotation == 270 {
		sar = 1.0 / sar
	}
	codec := vs.CodecName
	if codec == "" {
		codec = "unknown"
	}

	return VideoInfo{
		Duration:                 duration,
		Width:                    width,
		Height:                   height,
		FrameRate:                fps,
		VideoBitrate:             vBitrate,
		AudioBitrate:             aBitrate,
		VideoCodec:               codec,
		AudioCodec:               audioCodec,
		VideoTimeBase:            vs.TimeBase,
		VideoTimescale:           parseTimescale(vs.TimeBase),
		VideoProfile:             vs.Profile,
		VideoPixFmt:              vs.PixFmt,
		HasAudio:                 audioStream != nil,
		SourceBytes:              sourceBytes,
		ColorTransfer:            transfer,
		ColorPrimaries:           vs.ColorPrimaries,
		ColorSpace:               vs.ColorSpace,
		ColorRange:               vs.ColorRange,
		DolbyVisionProfile:       dvProfile,
		DolbyVisionCompatibility: dvCompat,
		DisplayRotation:          displayRotation,
		SampleAspectRatio:        sar,
		VideoTrackCount:          len(videoStreams),
	}, nil
}

func ExtractPreviewJPEG(ctx context.Context, videoPath string, atSeconds float64, maxW, maxH int) ([]byte, error) {
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		return nil, err
	}
	if maxW <= 0 {
		maxW = 1280
	}
	if maxH <= 0 {
		maxH = 720
	}
	scale := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease", maxW, maxH)
	buildArgs := func(hwaccel string) []string {
		args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
		if hwaccel != "" {
			args = append(args, "-hwaccel", hwaccel)
		}
		return append(args,
			"-ss", fmt.Sprintf("%.3f", math.Max(0, atSeconds)),
			"-i", videoPath,
			"-frames:v", "1",
			"-vf", scale,
			"-f", "image2pipe", "-vcodec", "mjpeg", "-q:v", "4", "pipe:1",
		)
	}
	if hw := cachedHWAccel(); hw != "" {
		if data, err := runBytes(ctx, ffmpeg, buildArgs(hw)...); err == nil && len(data) > 0 {
			return data, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return runBytes(ctx, ffmpeg, buildArgs("")...)
}

func ExtractFilmstripJPEGs(ctx context.Context, videoPath string, duration float64, count int) ([][]byte, error) {
	if count <= 0 || duration <= 0 {
		return nil, nil
	}
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		return nil, err
	}
	fps := float64(count) / math.Max(0.25, duration)
	if fps > 4 {
		fps = 4
	}
	buildArgs := func(hwaccel string, keyframeOnly bool) []string {
		args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
		if hwaccel != "" {
			args = append(args, "-hwaccel", hwaccel)
		}
		if keyframeOnly {
			args = append(args, "-skip_frame", "nokey")
		}
		vf := fmt.Sprintf("fps=%s,scale=220:124:force_original_aspect_ratio=decrease", numStr(fps))
		if keyframeOnly {
			vf = "scale=220:124:force_original_aspect_ratio=decrease"
		}
		return append(args,
			"-i", videoPath,
			"-vf", vf,
			"-vsync", "vfr",
			"-frames:v", strconv.Itoa(count*2),
			"-an", "-f", "image2pipe", "-vcodec", "mjpeg", "-q:v", "7", "pipe:1",
		)
	}
	subsample := func(frames [][]byte) [][]byte {
		if len(frames) <= count {
			return frames
		}
		out := make([][]byte, 0, count)
		for i := 0; i < count; i++ {
			idx := int(math.Round(float64(i) * float64(len(frames)-1) / float64(count-1)))
			out = append(out, frames[idx])
		}
		return out
	}

	hw := cachedHWAccel()
	if raw, err := runBytes(ctx, ffmpeg, buildArgs(hw, true)...); err == nil && len(raw) > 0 {
		if frames := splitJPEGs(raw); len(frames) >= 2 {
			return subsample(frames), nil
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if hw != "" {
		if raw, err := runBytes(ctx, ffmpeg, buildArgs(hw, false)...); err == nil && len(raw) > 0 {
			if frames := splitJPEGs(raw); len(frames) > 0 {
				return subsample(frames), nil
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	raw, err := runBytes(ctx, ffmpeg, buildArgs("", false)...)
	if err != nil {
		return nil, err
	}
	return subsample(splitJPEGs(raw)), nil
}

func ExtractWaveform(ctx context.Context, videoPath string, buckets int) ([]float32, error) {
	if buckets <= 0 {
		buckets = 480
	}
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		return nil, err
	}
	raw, err := runBytes(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-threads", "0",
		"-i", videoPath,
		"-vn", "-ac", "1", "-ar", "400",
		"-f", "s16le", "pipe:1",
	)
	if err != nil || len(raw) < 2 {
		return nil, err
	}
	totalSamples := len(raw) / 2
	if totalSamples == 0 {
		return nil, nil
	}
	peaks := make([]float64, buckets)
	maxPeak := 0.0
	for b := 0; b < buckets; b++ {
		s0 := b * totalSamples / buckets
		s1 := (b + 1) * totalSamples / buckets
		if s1 <= s0 {
			s1 = min(totalSamples, s0+1)
		}
		peak := 0.0
		for i := s0; i < s1; i++ {
			v := int16(binary.LittleEndian.Uint16(raw[i*2:]))
			amp := math.Abs(float64(v)) / 32768.0
			if amp > peak {
				peak = amp
			}
		}
		peaks[b] = peak
		if peak > maxPeak {
			maxPeak = peak
		}
	}
	if maxPeak < 1e-5 {
		return nil, nil
	}
	out := make([]float32, buckets)
	for i, p := range peaks {
		norm := clamp(p/maxPeak, 0, 1)
		out[i] = float32(math.Pow(norm, 0.72))
	}
	return out, nil
}

func FindAdjacentFrame(ctx context.Context, videoPath string, current float64, next bool, frameRate float64) (float64, error) {
	ffprobe, err := Resolve("ffprobe")
	if err != nil {
		return math.Max(0, current+stepDir(next)/math.Max(1, frameRate)), err
	}
	from := current
	to := current + 3
	if !next {
		from = math.Max(0, current-3)
		to = current + 0.001
	}
	out, err := runStdout(ctx, ffprobe,
		"-v", "error", "-select_streams", "v:0", "-show_frames",
		"-show_entries", "frame=best_effort_timestamp_time",
		"-of", "csv=p=0",
		"-read_intervals", fmt.Sprintf("%s%%%s", numStr(from), numStr(to)),
		videoPath,
	)
	if err != nil {
		return math.Max(0, current+stepDir(next)/math.Max(1, frameRate)), nil
	}
	var adjacent []float64
	for _, line := range strings.Split(out, "\n") {
		clean := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(line), ","))
		if clean == "" {
			continue
		}
		v, err := strconv.ParseFloat(clean, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if next && v > current+1e-6 {
			adjacent = append(adjacent, v)
		} else if !next && v < current-1e-6 {
			adjacent = append(adjacent, v)
		}
	}
	if len(adjacent) > 0 {
		if next {
			return adjacent[0], nil
		}
		return adjacent[len(adjacent)-1], nil
	}
	return math.Max(0, current+stepDir(next)/math.Max(1, frameRate)), nil
}

func StreamPreviewFrames(ctx context.Context, videoPath string, startSec, durationSec, speed float64, onFrame func([]byte) bool) error {
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		return err
	}
	if speed <= 0 {
		speed = 1
	}
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-ss", numStr(math.Max(0, startSec)),
		"-i", videoPath,
		"-t", numStr(math.Max(0.04, durationSec)),
		"-vf", fmt.Sprintf("fps=%s,scale=1280:720:force_original_aspect_ratio=decrease", numStr(15.0/speed)),
		"-an", "-f", "image2pipe", "-vcodec", "mjpeg", "-q:v", "5", "pipe:1",
	}
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	configureCmd(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}

	buf := make([]byte, 32*1024)
	var pending []byte
	stopped := false
	for !stopped {
		n, readErr := stdout.Read(buf)
		if n > 0 {
			pending = append(pending, buf[:n]...)
			for {
				frame, rest, ok := takeJPEG(pending)
				if !ok {
					break
				}
				pending = rest
				if !onFrame(frame) {
					stopped = true
					break
				}
			}
			if len(pending) > 8*1024*1024 {
				pending = pending[len(pending)-2:]
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) && ctx.Err() == nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				return readErr
			}
			break
		}
	}
	if stopped {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return errors.New(msg)
		}
		return waitErr
	}
	return nil
}

func Export(ctx context.Context, opts ExportOptions) error {
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		return err
	}
	format := strings.ToLower(opts.Format)
	if format != "mov" && format != "mkv" {
		format = "mp4"
	}
	seg := opts.Segment
	info := opts.Info

	if opts.FastCopy {
		rotCCW := 0
		if CanLosslessRotate(info, seg, format, opts) {
			rotCCW = ccwDisplayRotation(seg.Rotation)
		}
		return exportLosslessCopy(ctx, ffmpeg, format, opts, rotCCW)
	}

	if CanLosslessRotate(info, seg, format, opts) && seg.Start <= 0.02 {
		if err := exportLosslessCopy(ctx, ffmpeg, format, opts, ccwDisplayRotation(seg.Rotation)); err == nil {
			return nil
		} else if ctx.Err() != nil {
			return err
		}
		_ = os.Remove(opts.Destination)
		if opts.Progress != nil {
			opts.Progress(0)
		}
	}

	if CanSmartCut(info, seg, opts) {
		if err := exportSmartCut(ctx, ffmpeg, format, opts); err == nil {
			return nil
		} else if ctx.Err() != nil {
			return err
		}
		_ = os.Remove(opts.Destination)
		if opts.Progress != nil {
			opts.Progress(0)
		}
	}

	if info.DolbyVisionProfile == 5 {
		return errors.New("Dolby Vision Profile 5 的非标准色彩基础层不能按普通 HDR 导出；请先转为 HLG、PQ 或 SDR。")
	}
	if info.DolbyVisionProfile > 0 && !info.IsHDR() && (info.DolbyVisionProfile != 8 || info.DolbyVisionCompatibility != 4) {
		return errors.New("Dolby Vision 视频缺少可识别的基础层色彩信息，无法安全地转换为 SDR。")
	}
	if info.IsHDR() {
		avail, err := runStdout(ctx, ffmpeg, "-hide_banner", "-filters")
		if err != nil {
			return err
		}
		for _, f := range []string{"zscale", "tonemap", "sidedata"} {
			re := regexp.MustCompile(`(?m)^\s*[A-Z.]{2,3}\s+` + f + `\b`)
			if !re.MatchString(avail) {
				return errors.New("HDR 输出需要带 zscale、tonemap、sidedata 滤镜的 FFmpeg。")
			}
		}
	}

	cx, cy, cw, ch, err := CropPixels(seg.Crop, info.Width, info.Height)
	if err != nil {
		return err
	}
	outputDuration := seg.OutputDuration()
	var filters []string
	if cw > 0 && ch > 0 {
		filters = append(filters, fmt.Sprintf("crop=%d:%d:%d:%d", cw, ch, cx, cy))
	}
	filters = append(filters, colorFilters(info)...)

	if opts.MaxEdge > 0 && math.Abs(info.SampleAspectRatio-1) > 0.01 {
		displayWidth := float64(info.Width) * info.SampleAspectRatio
		scale := math.Min(1, float64(opts.MaxEdge)/math.Max(displayWidth, float64(info.Height)))
		w := max(2, int(math.Floor(displayWidth*scale/2))*2)
		h := max(2, int(math.Floor(float64(info.Height)*scale/2))*2)
		filters = append(filters, fmt.Sprintf("scale=%d:%d", w, h), "setsar=1")
	} else if opts.MaxEdge > 0 && max(info.Width, info.Height) > opts.MaxEdge {
		scale := float64(opts.MaxEdge) / float64(max(info.Width, info.Height))
		w := max(2, int(math.Floor(float64(info.Width)*scale/2))*2)
		h := max(2, int(math.Floor(float64(info.Height)*scale/2))*2)
		filters = append(filters, fmt.Sprintf("scale=%d:%d", w, h))
	}
	if opts.MaxFPS > 0 && info.FrameRate > opts.MaxFPS {
		filters = append(filters, "fps="+numStr(opts.MaxFPS))
	}
	switch seg.Rotation {
	case 90:
		filters = append(filters, "transpose=1")
	case 180:
		filters = append(filters, "hflip,vflip")
	case 270:
		filters = append(filters, "transpose=2")
	}
	if seg.Mirror {
		filters = append(filters, "hflip")
	}
	if opts.PreserveDisplayAspect && math.Abs(info.SampleAspectRatio-1) > 0.01 {
		displayWidth := float64(info.Width) * info.SampleAspectRatio
		scale := 1.0
		if opts.MaxEdge > 0 {
			scale = math.Min(1, float64(opts.MaxEdge)/math.Max(displayWidth, float64(info.Height)))
		}
		w := max(2, int(math.Floor(displayWidth*scale/2))*2)
		h := max(2, int(math.Floor(float64(info.Height)*scale/2))*2)
		filters = append(filters, fmt.Sprintf("scale=%d:%d", w, h), "setsar=1")
	}
	if opts.OutputWidth > 0 && opts.OutputHeight > 0 {
		w := max(2, opts.OutputWidth-opts.OutputWidth%2)
		h := max(2, opts.OutputHeight-opts.OutputHeight%2)
		filters = append(filters, fmt.Sprintf("scale=%d:%d", w, h))
		if opts.SquarePixels {
			filters = append(filters, "setsar=1")
		}
	}
	if math.Abs(seg.Speed-1) > 1e-6 {
		filters = append(filters, "setpts=PTS/"+numStr(seg.Speed))
	}
	if seg.FadeIn > 0 {
		filters = append(filters, fmt.Sprintf("fade=t=in:st=0:d=%s", numStr(seg.FadeIn)))
	}
	if seg.FadeOut > 0 {
		filters = append(filters, fmt.Sprintf("fade=t=out:st=%s:d=%s", numStr(math.Max(0, outputDuration-seg.FadeOut)), numStr(seg.FadeOut)))
	}

	encoder := opts.Encoder
	if encoder == "" {
		encoder = "libx264"
	}
	preset := opts.Preset
	if preset == "" {
		preset = "medium"
	}
	audioRate := opts.AudioBitrateKbps
	if audioRate <= 0 {
		audioRate = 160
	}
	if audioRate < 64 {
		audioRate = 64
	}
	if audioRate > 320 {
		audioRate = 320
	}

	hwEncoder := ""
	if opts.UseGPU && opts.GPU.Available() {
		hwEncoder = opts.GPU.EncoderFor(encoder)
	}

	buildExportArgs := func(useHW bool) []string {
		args := []string{"-hide_banner", "-nostdin", "-y", "-ignore_unknown", "-threads", "0"}
		if useHW && opts.GPU.HWAccel != "" && !info.IsHDR() {
			args = append(args, "-hwaccel", opts.GPU.HWAccel)
		}
		args = append(args,
			"-ss", numStr(seg.Start),
			"-i", opts.Input,
			"-t", numStr(outputDuration),
			"-map", "0:v:0",
		)
		if opts.IncludeAudio {
			args = append(args, "-map", "0:a?")
		}
		if opts.PreserveSubtitles && format == "mkv" {
			args = append(args, "-map", "0:s?")
		}
		if len(filters) > 0 {
			args = append(args, "-filter_threads", "0", "-vf", strings.Join(filters, ","))
		}
		activeEncoder := encoder
		if useHW && hwEncoder != "" {
			activeEncoder = hwEncoder
			args = append(args, gpuEncodeArgs(opts.GPU.Backend, hwEncoder, preset, opts.Quality, opts.VideoBitrateKbps, opts.MaxVideoBitrateKbps)...)
		} else {
			args = append(args, "-c:v", encoder, "-preset", preset, "-pix_fmt", "yuv420p")
			if opts.VideoBitrateKbps != nil {
				br := math.Max(64, *opts.VideoBitrateKbps)
				maxR := math.Max(64, br*1.35)
				if opts.MaxVideoBitrateKbps != nil && *opts.MaxVideoBitrateKbps >= 64 && *opts.MaxVideoBitrateKbps < maxR {
					maxR = math.Max(br, *opts.MaxVideoBitrateKbps)
				}
				args = append(args,
					"-b:v", fmt.Sprintf("%.0fk", br),
					"-maxrate", fmt.Sprintf("%.0fk", maxR),
					"-bufsize", fmt.Sprintf("%.0fk", math.Max(128, maxR*2)),
				)
			} else {
				q := opts.Quality
				if q < 1 {
					q = 1
				}
				if q > 51 {
					q = 51
				}
				args = append(args, "-crf", strconv.Itoa(q))
				if opts.MaxVideoBitrateKbps != nil && *opts.MaxVideoBitrateKbps >= 64 {
					capK := math.Max(64, *opts.MaxVideoBitrateKbps)
					bufK := math.Max(128, capK*2)
					args = append(args,
						"-maxrate", fmt.Sprintf("%.0fk", capK),
						"-bufsize", fmt.Sprintf("%.0fk", bufK),
					)
				}
			}
		}
		if info.IsHDR() {
			args = append(args, "-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709", "-color_range", "tv")
		}

		var audioFilters []string
		if opts.IncludeAudio && !opts.CopyAudio && math.Abs(seg.Speed-1) > 1e-6 {
			sp := seg.Speed
			for sp > 2 {
				audioFilters = append(audioFilters, "atempo=2")
				sp /= 2
			}
			for sp < 0.5 {
				audioFilters = append(audioFilters, "atempo=0.5")
				sp /= 0.5
			}
			audioFilters = append(audioFilters, "atempo="+numStr(sp))
		}
		if opts.IncludeAudio && !opts.CopyAudio && math.Abs(seg.Volume-1) > 1e-6 {
			audioFilters = append(audioFilters, "volume="+numStr(seg.Volume))
		}
		if opts.IncludeAudio && !opts.CopyAudio && seg.FadeIn > 0 {
			audioFilters = append(audioFilters, fmt.Sprintf("afade=t=in:st=0:d=%s", numStr(seg.FadeIn)))
		}
		if opts.IncludeAudio && !opts.CopyAudio && seg.FadeOut > 0 {
			audioFilters = append(audioFilters, fmt.Sprintf("afade=t=out:st=%s:d=%s", numStr(math.Max(0, outputDuration-seg.FadeOut)), numStr(seg.FadeOut)))
		}
		if opts.IncludeAudio {
			srcAudioNotHigher := info.AudioBitrate != nil && *info.AudioBitrate > 0 && (*info.AudioBitrate/1000.0) <= float64(audioRate)*1.05
			canStreamCopyAudio := opts.CopyAudio || (len(audioFilters) == 0 && info.CanCopyAudio(format) && (opts.AudioBitrateKbps == 0 || srcAudioNotHigher))
			if !canStreamCopyAudio && len(audioFilters) > 0 {
				args = append(args, "-af", strings.Join(audioFilters, ","))
			}
			if canStreamCopyAudio {
				args = append(args, "-c:a", "copy")
			} else {
				effectiveAudioRate := audioRate
				if info.AudioBitrate != nil && *info.AudioBitrate > 0 {
					codecLower := strings.ToLower(info.AudioCodec)
					if codecLower == "aac" || codecLower == "mp3" {
						srcKbps := int(math.Ceil(*info.AudioBitrate / 1000.0))
						if srcKbps >= 64 && srcKbps < effectiveAudioRate {
							effectiveAudioRate = srcKbps
						}
					}
				}
				args = append(args, "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", effectiveAudioRate))
			}
		}
		if opts.PreserveSubtitles && format == "mkv" {
			args = append(args, "-c:s", "copy")
		}
		args = append(args, "-map_metadata", "0", "-max_muxing_queue_size", "4096")
		if format == "mp4" || format == "mov" {
			if isHEVCEncoder(activeEncoder) {
				args = append(args, "-tag:v", "hvc1")
			}
			args = append(args, "-movflags", "+faststart+use_metadata_tags")
		}
		args = append(args, "-progress", "pipe:1", opts.Destination)
		return args
	}

	if hwEncoder != "" {
		if err := runProgress(ctx, ffmpeg, buildExportArgs(true), outputDuration, opts.Progress); err == nil {
			return nil
		} else if ctx.Err() != nil {
			return err
		}
		_ = os.Remove(opts.Destination)
		if opts.Progress != nil {
			opts.Progress(0)
		}
	}
	return runProgress(ctx, ffmpeg, buildExportArgs(false), outputDuration, opts.Progress)
}

var ssimRe = regexp.MustCompile(`All:([0-9]+(?:\.[0-9]+)?)`)

func AnalyzeSlimming(ctx context.Context, input string, info VideoInfo, profile int, encoder string, copyAudio bool, useGPU bool, gpu GPUInfo, onProgress func(completed, total int)) (SlimmingPlan, error) {
	if info.IsHDR() || info.DolbyVisionProfile > 0 {
		return SlimmingPlan{}, errors.New("智能瘦身当前只分析 SDR 视频；HDR / Dolby Vision 请使用压缩工具转换为 SDR。")
	}
	if info.VideoTrackCount > 1 {
		return SlimmingPlan{}, errors.New("智能瘦身当前只分析单画面轨道视频。请先选定一个画面轨道后再继续。")
	}
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		return SlimmingPlan{}, err
	}
	threshold := 0.990
	switch profile {
	case 0:
		threshold = 0.995
	case 2:
		threshold = 0.980
	}
	crfs := []int{18, 22, 26, 30, 34, 38}
	sampleDuration := math.Min(2.5, math.Max(0.25, info.Duration/4))
	lastStart := math.Max(0, info.Duration-sampleDuration)
	fractions := []float64{0.03, 0.17, 0.31, 0.45, 0.59, 0.73, 0.91}
	seenStart := map[int64]bool{}
	var sampleStarts []float64
	for _, f := range fractions {
		st := lastStart * f
		key := int64(math.Round(st * 1000))
		if !seenStart[key] {
			seenStart[key] = true
			sampleStarts = append(sampleStarts, st)
		}
	}

	type resCand struct {
		w, h   int
		square bool
	}
	resolutions := []resCand{{}}
	squareW := int(math.Floor(float64(info.Width)/2)) * 2
	if info.SampleAspectRatio < 1 {
		squareW = int(math.Floor(float64(info.Width)*info.SampleAspectRatio/2)) * 2
	}
	squareH := int(math.Floor(float64(info.Height)/2)) * 2
	if info.SampleAspectRatio > 1 {
		squareH = int(math.Floor(float64(info.Height)/info.SampleAspectRatio/2)) * 2
	}
	if info.SampleAspectRatio > 0 && math.Abs(info.SampleAspectRatio-1) > 0.01 &&
		squareW >= 2 && squareH >= 2 &&
		float64(int64(squareW)*int64(squareH)) <= float64(int64(info.Width)*int64(info.Height))*0.9 {
		resolutions = append(resolutions, resCand{w: squareW, h: squareH, square: true})
	}

	work, err := os.MkdirTemp("", "acaycut-slim-analysis-*")
	if err != nil {
		return SlimmingPlan{}, err
	}
	defer os.RemoveAll(work)

	hwEncoder := ""
	if useGPU && gpu.Available() {
		hwEncoder = gpu.EncoderFor(encoder)
	}
	workers := runtime.NumCPU()
	if workers < 4 {
		workers = 4
	}
	if workers > len(sampleStarts) {
		workers = len(sampleStarts)
	}
	if workers < 1 {
		workers = 1
	}

	var best *SlimmingPlan
	maxStepsPerRes := 3
	total := maxStepsPerRes * len(sampleStarts) * len(resolutions)
	var completed int64

	for ri, res := range resolutions {
		sampleFilters := "fps=12,format=yuv420p"
		if res.square {
			sampleFilters = fmt.Sprintf("scale=%d:%d,setsar=1,fps=12,format=yuv420p", res.w, res.h)
		}
		type refSample struct {
			path     string
			duration float64
			start    float64
		}
		refResults := make([]refSample, len(sampleStarts))
		refErrs := make([]error, len(sampleStarts))
		sem := make(chan struct{}, workers)
		var refWG sync.WaitGroup
		for si, start := range sampleStarts {
			refWG.Add(1)
			go func(si int, start float64) {
				defer refWG.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if ctx.Err() != nil {
					refErrs[si] = ctx.Err()
					return
				}
				refPath := filepath.Join(work, fmt.Sprintf("reference-%d-%d.mkv", ri, si))
				encodeRef := func(tryHW bool) error {
					args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
					if tryHW && gpu.HWAccel != "" {
						args = append(args, "-hwaccel", gpu.HWAccel)
					}
					args = append(args,
						"-ss", numStr(start), "-i", input, "-t", numStr(sampleDuration),
						"-map", "0:v:0", "-an", "-vf", sampleFilters,
						"-c:v", "libx264", "-qp", "0", "-preset", "ultrafast", "-pix_fmt", "yuv420p", refPath,
					)
					_, err := runStdout(ctx, ffmpeg, args...)
					return err
				}
				if err := encodeRef(useGPU); err != nil {
					if useGPU && ctx.Err() == nil {
						if err2 := encodeRef(false); err2 != nil {
							refErrs[si] = err2
							return
						}
					} else {
						refErrs[si] = err
						return
					}
				}
				if st, err := os.Stat(refPath); err == nil && st.Size() > 0 {
					refResults[si] = refSample{path: refPath, duration: sampleDuration, start: start}
				}
			}(si, start)
		}
		refWG.Wait()
		var sourceSamples []refSample
		for si, rErr := range refErrs {
			if rErr != nil {
				return SlimmingPlan{}, rErr
			}
			if refResults[si].path != "" {
				sourceSamples = append(sourceSamples, refResults[si])
			}
		}
		if len(sourceSamples) < 2 {
			continue
		}

		evalCRF := func(crf int) (*SlimmingPlan, bool, error) {
			type sampleEval struct {
				ssim  float64
				bytes int64
				dur   float64
				err   error
			}
			crfCtx, cancelCRF := context.WithCancel(ctx)
			defer cancelCRF()
			evals := make([]sampleEval, len(sourceSamples))
			var failedFloor atomic.Bool
			var wg sync.WaitGroup
			for si, sample := range sourceSamples {
				wg.Add(1)
				go func(si int, sample refSample) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					if crfCtx.Err() != nil {
						evals[si].err = crfCtx.Err()
						return
					}
					candPath := filepath.Join(work, fmt.Sprintf("candidate-%d-%d-%d.mkv", ri, crf, si))
					encodeSample := func(tryHW bool) error {
						args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
						if tryHW && gpu.HWAccel != "" {
							args = append(args, "-hwaccel", gpu.HWAccel)
						}
						args = append(args,
							"-ss", numStr(sample.start), "-i", input, "-t", numStr(sample.duration),
							"-map", "0:v:0", "-an", "-vf", sampleFilters,
						)
						if tryHW && hwEncoder != "" {
							args = append(args, gpuEncodeArgs(gpu.Backend, hwEncoder, "fast", crf, nil, nil)...)
						} else {
							args = append(args, "-c:v", encoder, "-preset", "medium", "-crf", strconv.Itoa(crf))
						}
						args = append(args, candPath)
						_, err := runStdout(crfCtx, ffmpeg, args...)
						return err
					}
					if hwEncoder != "" {
						if err := encodeSample(true); err != nil {
							if crfCtx.Err() != nil {
								evals[si].err = err
								return
							}
							if err2 := encodeSample(false); err2 != nil {
								evals[si].err = err2
								return
							}
						}
					} else {
						if err := encodeSample(false); err != nil {
							evals[si].err = err
							return
						}
					}

					_, stderrText, err := runCapture(crfCtx, ffmpeg,
						"-hide_banner", "-nostdin",
						"-i", sample.path, "-i", candPath,
						"-lavfi", "ssim", "-f", "null", "-",
					)
					if err != nil {
						evals[si].err = err
						return
					}
					m := ssimRe.FindStringSubmatch(stderrText)
					if len(m) < 2 {
						evals[si].err = errors.New("FFmpeg 没有返回可用的 SSIM 样本结果。")
						return
					}
					ssim, err := strconv.ParseFloat(m[1], 64)
					if err != nil {
						evals[si].err = errors.New("FFmpeg 没有返回可用的 SSIM 样本结果。")
						return
					}
					var sz int64
					if st, err := os.Stat(candPath); err == nil {
						sz = st.Size()
					}
					evals[si] = sampleEval{ssim: ssim, bytes: sz, dur: sample.duration}
					done := int(atomic.AddInt64(&completed, 1))
					if onProgress != nil {
						if done > total {
							done = total
						}
						onProgress(done, total)
					}
					if ssim+1e-9 < threshold-0.003 {
						failedFloor.Store(true)
						cancelCRF()
					}
				}(si, sample)
			}
			wg.Wait()

			if ctx.Err() != nil {
				return nil, false, ctx.Err()
			}
			if failedFloor.Load() {
				return nil, false, nil
			}
			var sims []float64
			var encodedBytes int64
			measuredSec := 0.0
			for _, ev := range evals {
				if ev.err != nil {
					return nil, false, ev.err
				}
				sims = append(sims, ev.ssim)
				encodedBytes += ev.bytes
				measuredSec += ev.dur
			}
			avg, minS := 0.0, sims[0]
			for _, v := range sims {
				avg += v
				if v < minS {
					minS = v
				}
			}
			avg /= float64(len(sims))
			if avg+1e-9 < threshold || minS+1e-9 < threshold-0.003 {
				return nil, false, nil
			}
			videoBytes := int64(float64(encodedBytes) / math.Max(0.001, measuredSec) * info.Duration)
			audioBPS := 0.0
			if info.HasAudio {
				if copyAudio && info.AudioBitrate != nil {
					audioBPS = *info.AudioBitrate
				} else {
					audioBPS = 160_000
				}
			}
			audioBytes := int64(audioBPS / 8.0 * info.Duration)
			estimate := videoBytes + audioBytes
			plan := SlimmingPlan{
				CRF:              crf,
				AverageSSIM:      avg,
				MinimumSSIM:      minS,
				EstimatedBytes:   estimate,
				ExpectedToShrink: info.SourceBytes <= 0 || estimate < info.SourceBytes,
				OutputWidth:      res.w,
				OutputHeight:     res.h,
				SquarePixels:     res.square,
			}
			return &plan, true, nil
		}

		lo, hi := 0, len(crfs)-1
		for lo <= hi {
			mid := (lo + hi) / 2
			plan, ok, err := evalCRF(crfs[mid])
			if err != nil {
				return SlimmingPlan{}, err
			}
			if ok && plan != nil {
				if best == nil || plan.EstimatedBytes < best.EstimatedBytes {
					best = plan
				}
				lo = mid + 1
			} else {
				hi = mid - 1
			}
		}
	}

	if best != nil {
		return *best, nil
	}
	fallbackBytes := info.SourceBytes
	if info.VideoBitrate != nil {
		audioBPS := 0.0
		if info.HasAudio {
			if info.AudioBitrate != nil {
				audioBPS = *info.AudioBitrate
			} else {
				audioBPS = 160_000
			}
		}
		fallbackBytes = int64((*info.VideoBitrate + audioBPS) / 8.0 * info.Duration)
	}
	return SlimmingPlan{
		CRF:              crfs[0],
		EstimatedBytes:   fallbackBytes,
		ExpectedToShrink: fallbackBytes > 0 && fallbackBytes < info.SourceBytes,
	}, nil
}

func runProgress(ctx context.Context, exe string, args []string, duration float64, progress func(float64)) error {
	cmd := exec.CommandContext(ctx, exe, args...)
	configureCmd(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(stdout)
	var lastReport time.Time
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "out_time_us=") {
			raw := strings.TrimPrefix(line, "out_time_us=")
			if micros, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil {
				p := clamp(float64(micros)/1_000_000.0/math.Max(0.001, duration), 0, 1)
				if progress != nil && (p >= 1 || time.Since(lastReport) >= 40*time.Millisecond) {
					lastReport = time.Now()
					progress(p)
				}
			}
		}
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = "FFmpeg 导出失败。"
		}
		return errors.New(msg)
	}
	if progress != nil {
		progress(1)
	}
	return nil
}

func runStdout(ctx context.Context, exe string, args ...string) (string, error) {
	stdout, stderr, err := runCapture(ctx, exe, args...)
	if err != nil {
		if strings.TrimSpace(stderr) != "" {
			return "", errors.New(strings.TrimSpace(stderr))
		}
		return "", err
	}
	return stdout, nil
}

func runCapture(ctx context.Context, exe string, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	configureCmd(cmd)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", errBuf.String(), ctx.Err()
	}
	if err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = "媒体文件读取失败。"
		}
		return outBuf.String(), errBuf.String(), errors.New(msg)
	}
	return outBuf.String(), errBuf.String(), nil
}

func runBytes(ctx context.Context, exe string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	configureCmd(cmd)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = "视频帧解码失败。"
		}
		return nil, errors.New(msg)
	}
	return outBuf.Bytes(), nil
}

func colorFilters(info VideoInfo) []string {
	if !info.IsHDR() {
		if info.DolbyVisionProfile > 0 {
			return []string{"sidedata=mode=delete"}
		}
		return nil
	}
	primaries := "bt2020"
	switch info.ColorPrimaries {
	case "bt709", "bt2020", "smpte170m", "smpte240m", "smpte431", "smpte432":
		primaries = info.ColorPrimaries
	}
	matrix := "bt2020nc"
	switch info.ColorSpace {
	case "gbr", "bt709", "bt2020c":
		matrix = info.ColorSpace
	}
	cRange := "limited"
	if info.ColorRange == "pc" {
		cRange = "full"
	}
	return []string{
		fmt.Sprintf("zscale=transferin=%s:primariesin=%s:matrixin=%s:rangein=%s:transfer=linear:npl=100",
			info.ColorTransfer, primaries, matrix, cRange),
		"format=gbrpf32le",
		"zscale=primaries=bt709",
		"tonemap=tonemap=mobius:desat=2",
		"zscale=transfer=bt709:matrix=bt709:range=limited:dither=error_diffusion",
		"format=yuv420p",
		"sidedata=mode=delete",
	}
}

func parseRational(text string) float64 {
	if text == "" {
		return 0
	}
	parts := strings.FieldsFunc(text, func(r rune) bool { return r == '/' || r == ':' })
	if len(parts) != 2 {
		return 0
	}
	num, err1 := strconv.ParseFloat(parts[0], 64)
	den, err2 := strconv.ParseFloat(parts[1], 64)
	if err1 != nil || err2 != nil || den == 0 {
		return 0
	}
	return num / den
}

func parseOptionalFloat(text string) *float64 {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func parseDisplayRotation(st ffprobeStream) int {
	deg := 0.0
	for _, sd := range st.SideDataList {
		if !strings.Contains(strings.ToLower(strVal(sd["side_data_type"])), "display matrix") {
			continue
		}
		if v, ok := floatVal(sd["rotation"]); ok {
			deg = v
			break
		}
	}
	if deg == 0 && st.Tags != nil {
		if rot, ok := st.Tags["rotate"]; ok {
			if v, err := strconv.ParseFloat(strings.TrimSpace(rot), 64); err == nil {
				deg = v
			}
		}
	}
	norm := ((int(math.Round(deg/90.0))*90)%360 + 360) % 360
	if norm == 90 || norm == 180 || norm == 270 {
		return norm
	}
	return 0
}

func strVal(v any) string {
	s, _ := v.(string)
	return s
}

func intVal(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case string:
		n, _ := strconv.Atoi(x)
		return n
	default:
		return 0
	}
}

func floatVal(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func numStr(v float64) string {
	return trimFloat(v, 6)
}

func stepDir(next bool) float64 {
	if next {
		return 1
	}
	return -1
}

func takeJPEG(data []byte) (frame []byte, rest []byte, ok bool) {
	start := -1
	for i := 0; i+1 < len(data); i++ {
		if data[i] == 0xff && data[i+1] == 0xd8 {
			start = i
			break
		}
	}
	if start < 0 {
		if len(data) > 1 {
			return nil, data[len(data)-1:], false
		}
		return nil, data, false
	}
	data = data[start:]
	for i := 2; i+1 < len(data); i++ {
		if data[i] == 0xff && data[i+1] == 0xd9 {
			out := make([]byte, i+2)
			copy(out, data[:i+2])
			return out, data[i+2:], true
		}
	}
	return nil, data, false
}

func splitJPEGs(raw []byte) [][]byte {
	var frames [][]byte
	rest := raw
	for {
		frame, next, ok := takeJPEG(rest)
		if !ok {
			break
		}
		frames = append(frames, frame)
		rest = next
	}
	return frames
}
