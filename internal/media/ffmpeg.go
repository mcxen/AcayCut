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
	"sort"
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
	AudioChannels         int
	Encoder               string
	Preset                string
	Tune                  string
	Deinterlace           string // "", "auto", "off", "on"
	TwoPass               bool
	DisableTurboFirstPass bool
	IncludeAudio          bool
	CopyAudio             bool
	PreserveSubtitles     bool
	FastCopy              bool
	RotationMode          RotationMode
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

// UniquePath finds an unused output name. Only a real collision warrants
// trying a suffix; permission and other filesystem errors must reach the UI.
func UniquePath(folder, name string) (string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for suffix := 1; ; suffix++ {
		candidate := filepath.Join(folder, name)
		if suffix > 1 {
			candidate = filepath.Join(folder, fmt.Sprintf("%s_%d%s", stem, suffix, ext))
		}
		_, err := os.Lstat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
		if err != nil {
			return "", fmt.Errorf("无法访问导出位置，请选择其他可写文件夹：%w", err)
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
	Index          int               `json:"index"`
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
	FieldOrder     string            `json:"field_order"`
	SAR            string            `json:"sample_aspect_ratio"`
	Channels       int               `json:"channels"`
	ChannelLayout  string            `json:"channel_layout"`
	SampleRate     string            `json:"sample_rate"`
	Disposition    map[string]int    `json:"disposition"`
	Tags           map[string]string `json:"tags"`
	SideDataList   []map[string]any  `json:"side_data_list"`
}

func Probe(ctx context.Context, path string) (VideoInfo, error) {
	fp, hasFP := statFingerprint(path)
	if hasFP {
		if cached, ok := getCachedProbe(fp); ok {
			return cached, nil
		}
	}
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
	var audioStreams []AudioStreamInfo
	var subtitleStreams []SubtitleStreamInfo
	for i := range parsed.Streams {
		st := &parsed.Streams[i]
		switch st.CodecType {
		case "video":
			videoStreams = append(videoStreams, *st)
		case "audio":
			sr := 0
			if parsedSR, srErr := strconv.Atoi(strings.TrimSpace(st.SampleRate)); srErr == nil && parsedSR > 0 {
				sr = parsedSR
			}
			lang := ""
			title := ""
			if st.Tags != nil {
				lang = st.Tags["language"]
				title = st.Tags["title"]
			}
			audioBitrate := parseStreamBitrate(st.BitRate, st.Tags)
			audioStreams = append(audioStreams, AudioStreamInfo{
				Index:         st.Index,
				Codec:         st.CodecName,
				Channels:      st.Channels,
				ChannelLayout: st.ChannelLayout,
				SampleRate:    sr,
				Bitrate:       audioBitrate,
				Language:      lang,
				Title:         title,
			})
		case "subtitle":
			lang := ""
			title := ""
			if st.Tags != nil {
				lang = st.Tags["language"]
				title = st.Tags["title"]
			}
			forced := false
			if st.Disposition != nil && st.Disposition["forced"] != 0 {
				forced = true
			}
			subtitleStreams = append(subtitleStreams, SubtitleStreamInfo{
				Index:    st.Index,
				Codec:    st.CodecName,
				Language: lang,
				Title:    title,
				Forced:   forced,
				IsBitmap: IsBitmapSubtitleCodec(st.CodecName),
			})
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
	audioChannels := 0
	audioChannelLayout := ""
	audioSampleRate := 0
	if len(audioStreams) > 0 {
		firstAudio := audioStreams[0]
		aBitrate = firstAudio.Bitrate
		audioCodec = firstAudio.Codec
		audioChannels = firstAudio.Channels
		audioChannelLayout = firstAudio.ChannelLayout
		audioSampleRate = firstAudio.SampleRate
	}
	vBitrate := parseStreamBitrate(vs.BitRate, vs.Tags)
	if vBitrate == nil {
		if fmtBitrate := parseOptionalFloat(parsed.Format.BitRate); fmtBitrate != nil {
			v := *fmtBitrate
			if len(audioStreams) > 0 {
				totalAudio := 0.0
				for _, as := range audioStreams {
					if as.Bitrate != nil && *as.Bitrate > 0 {
						totalAudio += *as.Bitrate
					} else {
						rec, _ := RecommendedAudioBitrateKbps(160, as.Channels, false)
						totalAudio += float64(rec) * 1000.0
					}
				}
				if v > totalAudio+64_000 {
					v -= totalAudio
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

	info := VideoInfo{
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
		HasAudio:                 len(audioStreams) > 0,
		AudioChannels:            audioChannels,
		AudioChannelLayout:       audioChannelLayout,
		AudioSampleRate:          audioSampleRate,
		AudioStreams:             audioStreams,
		SubtitleStreams:          subtitleStreams,
		FieldOrder:               vs.FieldOrder,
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
	}
	if hasFP {
		putCachedProbe(fp, info)
	}
	return info, nil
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
			"-fps_mode", "vfr",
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

	rotDecision := EvaluateRotation(info, seg, format, opts)

	if opts.FastCopy {
		if rotDecision.Path == RotationPathMetadata {
			return exportLosslessCopy(ctx, ffmpeg, format, opts, true, rotDecision.DisplayRotationCCW)
		}
		if seg.Rotation != 0 {
			return errors.New(rotDecision.Reason)
		}
		return exportLosslessCopy(ctx, ffmpeg, format, opts, false, 0)
	}

	tryMetadataRotate := rotDecision.Path == RotationPathMetadata
	if !tryMetadataRotate && rotDecision.ReasonCode == "precise_trim_start" {
		if _, hasAt, _, _, kfErr := FindNextKeyframe(ctx, opts.Input, seg.Start, 3.0); kfErr == nil && hasAt {
			tryMetadataRotate = true
		}
	}
	if tryMetadataRotate {
		if err := exportLosslessCopy(ctx, ffmpeg, format, opts, true, rotDecision.DisplayRotationCCW); err == nil {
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

	deintFilter := ""
	switch strings.ToLower(strings.TrimSpace(opts.Deinterlace)) {
	case "off":
		deintFilter = ""
	case "on":
		deintFilter = "bwdif=mode=send_frame:parity=auto:deint=all"
	default:
		if info.IsInterlaced() {
			deintFilter = "bwdif=mode=send_frame:parity=auto:deint=interlaced"
		} else if !strings.EqualFold(strings.TrimSpace(info.FieldOrder), "progressive") {
			if detected, _ := DetectInterlaced(ctx, opts.Input, info); detected {
				deintFilter = "bwdif=mode=send_frame:parity=auto:deint=interlaced"
			}
		}
	}

	outputDuration := seg.OutputDuration()
	filters, err := buildVideoFilters(info, seg, opts, deintFilter)
	if err != nil {
		return err
	}

	encoder := opts.Encoder
	if encoder == "" {
		encoder = "libx264"
	}
	preset := opts.Preset
	if preset == "" {
		preset = "medium"
	}

	hwEncoder := ""
	if opts.UseGPU && opts.GPU.Available() {
		hwEncoder = opts.GPU.EncoderFor(encoder)
	}

	netRotCW := ComposeRotationCW(info.DisplayRotation, seg.Rotation)
	canUseHWTranspose := false
	if hwEncoder != "" && !info.IsHDR() && netRotCW != 0 && isPureRotationFilterChain(filters, netRotCW) {
		if _, _, _, ok := HardwareTransposeFilter(opts.GPU.Backend, opts.GPU.TransposeFilter, netRotCW); ok {
			canUseHWTranspose = true
		}
	}

	buildExportArgs := func(useHW, useHWTranspose bool, pass int, inputPath, destPath string) []string {
		return buildReencodeArgs(info, seg, format, opts, filters, encoder, preset, hwEncoder, useHW, useHWTranspose, pass, inputPath, destPath)
	}

	if hwEncoder != "" && canUseHWTranspose {
		if err := runProgress(ctx, ffmpeg, buildExportArgs(true, true, 0, opts.Input, opts.Destination), outputDuration, opts.Progress); err == nil {
			return nil
		} else if ctx.Err() != nil {
			return err
		}
		_ = os.Remove(opts.Destination)
		if opts.Progress != nil {
			opts.Progress(0)
		}
	}

	if hwEncoder != "" {
		if err := runProgress(ctx, ffmpeg, buildExportArgs(true, false, 0, opts.Input, opts.Destination), outputDuration, opts.Progress); err == nil {
			return nil
		} else if ctx.Err() != nil {
			return err
		}
		_ = os.Remove(opts.Destination)
		if opts.Progress != nil {
			opts.Progress(0)
		}
	}

	if opts.TwoPass && opts.VideoBitrateKbps != nil && (encoder == "libx264" || encoder == "libx265") {
		passDir, mkErr := MkdirWork("acaycut-2pass-*")
		if mkErr != nil {
			return fmt.Errorf("无法创建 2-Pass 临时目录：%w", mkErr)
		}
		defer os.RemoveAll(passDir)
		absIn, err1 := filepath.Abs(opts.Input)
		if err1 != nil {
			return fmt.Errorf("无法解析 2-Pass 输入路径：%w", err1)
		}
		absOut, err2 := filepath.Abs(opts.Destination)
		if err2 != nil {
			return fmt.Errorf("无法解析 2-Pass 输出路径：%w", err2)
		}
		p1Prog := func(p float64) {
			if opts.Progress != nil {
				opts.Progress(p * 0.30)
			}
		}
		p2Prog := func(p float64) {
			if opts.Progress != nil {
				opts.Progress(0.30 + p*0.70)
			}
		}
		if err := runProgressInDir(ctx, ffmpeg, passDir, buildExportArgs(false, false, 1, absIn, absOut), outputDuration, p1Prog); err != nil {
			return err
		}
		return runProgressInDir(ctx, ffmpeg, passDir, buildExportArgs(false, false, 2, absIn, absOut), outputDuration, p2Prog)
	}

	return runProgress(ctx, ffmpeg, buildExportArgs(false, false, 0, opts.Input, opts.Destination), outputDuration, opts.Progress)
}

func isPureRotationFilterChain(filters []string, netRotCW int) bool {
	if len(filters) != 1 {
		return false
	}
	switch NormalizeRotationCW(netRotCW) {
	case 90:
		return filters[0] == "transpose=1"
	case 180:
		return filters[0] == "hflip,vflip"
	case 270:
		return filters[0] == "transpose=2"
	default:
		return false
	}
}

func buildReencodeArgs(
	info VideoInfo,
	seg ClipSegment,
	format string,
	opts ExportOptions,
	filters []string,
	encoder, preset, hwEncoder string,
	useHW, useHWTranspose bool,
	pass int,
	inputPath, destPath string,
) []string {
	outputDuration := seg.OutputDuration()
	subMapArgs, subCodecArgs := buildSubtitleExportArgs(info, format, opts.PreserveSubtitles)
	preserveChapters := seg.Start <= 0.05 && seg.End >= info.Duration-0.05
	netRotCW := ComposeRotationCW(info.DisplayRotation, seg.Rotation)
	handleRotationExplicitly := info.DisplayRotation != 0 || seg.Rotation != 0

	args := []string{"-hide_banner", "-nostdin", "-y", "-ignore_unknown", "-threads", "0"}
	if handleRotationExplicitly {
		// Prevent FFmpeg autorotate + manual transpose double rotation and clear any inherited display matrix.
		args = append(args, "-noautorotate", "-display_rotation:v:0", "0")
	}

	activeFilters := filters
	usingHWFrames := false
	if useHW && useHWTranspose && hwEncoder != "" && !info.IsHDR() {
		if hwAccel, hwFmt, hwFilter, ok := HardwareTransposeFilter(opts.GPU.Backend, opts.GPU.TransposeFilter, netRotCW); ok {
			args = append(args, "-hwaccel", hwAccel, "-hwaccel_output_format", hwFmt)
			activeFilters = []string{hwFilter}
			usingHWFrames = true
		}
	}
	if !usingHWFrames && useHW && opts.GPU.HWAccel != "" && !info.IsHDR() {
		args = append(args, "-hwaccel", opts.GPU.HWAccel)
	}

	args = append(args,
		"-ss", numStr(seg.Start),
		"-i", inputPath,
		"-t", numStr(outputDuration),
		"-map", "0:v:0",
	)
	if pass != 1 {
		if opts.IncludeAudio {
			args = append(args, "-map", "0:a?")
		}
		args = append(args, subMapArgs...)
	}
	if len(activeFilters) > 0 {
		args = append(args, "-filter_threads", "0", "-vf", strings.Join(activeFilters, ","))
	}
	if opts.MaxFPS > 0 {
		args = append(args, "-fpsmax", numStr(opts.MaxFPS))
	}
	activeEncoder := encoder
	if useHW && hwEncoder != "" {
		activeEncoder = hwEncoder
		gpuBitrate := opts.VideoBitrateKbps
		gpuMaxBitrate := opts.MaxVideoBitrateKbps
		if gpuBitrate == nil && gpuMaxBitrate != nil && GPUPrefersBitrateCap(info, opts, opts.GPU) {
			gpuBitrate = gpuMaxBitrate
		}
		args = append(args, gpuEncodeArgsWithHWFrames(usingHWFrames, opts.GPU.Backend, hwEncoder, preset, opts.Quality, gpuBitrate, gpuMaxBitrate)...)
	} else {
		args = append(args, "-c:v", encoder, "-preset", preset, "-pix_fmt", "yuv420p")
		if tune := normalizeTuneForEncoder(encoder, opts.Tune); tune != "" {
			args = append(args, "-tune", tune)
		}
		if opts.VideoBitrateKbps != nil {
			br, maxRate := cappedBitrate(*opts.VideoBitrateKbps, opts.MaxVideoBitrateKbps)
			args = append(args,
				"-b:v", fmt.Sprintf("%.0fk", br),
				"-maxrate", fmt.Sprintf("%.0fk", maxRate),
				"-bufsize", fmt.Sprintf("%.0fk", math.Max(128, maxRate*2)),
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
			if opts.MaxVideoBitrateKbps != nil {
				capRate := math.Max(64, math.Floor(*opts.MaxVideoBitrateKbps))
				args = append(args,
					"-maxrate", fmt.Sprintf("%.0fk", capRate),
					"-bufsize", fmt.Sprintf("%.0fk", math.Max(128, capRate*2)),
				)
			}
		}
		args = append(args, buildTwoPassArgs(encoder, pass, opts.DisableTurboFirstPass)...)
	}
	if info.IsHDR() {
		args = append(args, "-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709", "-color_range", "tv")
	} else {
		args = append(args, sdrColorTagArgs(info)...)
	}

	if pass == 1 {
		args = append(args, "-an", "-sn", "-f", "null", "-progress", "pipe:1", os.DevNull)
		return args
	}

	var audioFilters []string
	if opts.IncludeAudio && math.Abs(seg.Speed-1) > 1e-6 {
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
	if opts.IncludeAudio && math.Abs(seg.Volume-1) > 1e-6 {
		audioFilters = append(audioFilters, "volume="+numStr(seg.Volume))
	}
	if opts.IncludeAudio && seg.FadeIn > 0 {
		audioFilters = append(audioFilters, fmt.Sprintf("afade=t=in:st=0:d=%s", numStr(seg.FadeIn)))
	}
	if opts.IncludeAudio && seg.FadeOut > 0 {
		audioFilters = append(audioFilters, fmt.Sprintf("afade=t=out:st=%s:d=%s", numStr(math.Max(0, outputDuration-seg.FadeOut)), numStr(seg.FadeOut)))
	}
	if opts.IncludeAudio {
		args = append(args, buildAudioExportArgs(info, format, opts, audioFilters)...)
	}
	args = append(args, subCodecArgs...)
	args = append(args, "-map_metadata", "0")
	if handleRotationExplicitly {
		args = append(args, "-metadata:s:v:0", "rotate=")
	}
	if preserveChapters {
		args = append(args, "-map_chapters", "0")
	}
	args = append(args, "-max_muxing_queue_size", "4096")
	if format == "mp4" || format == "mov" {
		if isHEVCEncoder(activeEncoder) {
			args = append(args, "-tag:v", "hvc1")
		}
		args = append(args, "-movflags", "+faststart+use_metadata_tags")
	}
	args = append(args, "-progress", "pipe:1", destPath)
	return args
}

func buildVideoFilters(info VideoInfo, seg ClipSegment, opts ExportOptions, deintFilter string) ([]string, error) {
	cx, cy, cw, ch, err := CropPixels(seg.Crop, info.Width, info.Height)
	if err != nil {
		return nil, err
	}
	outputDuration := seg.OutputDuration()
	var filters []string
	if deintFilter != "" {
		filters = append(filters, deintFilter)
	}
	curW, curH := info.Width, info.Height
	curSAR := info.SampleAspectRatio
	if curSAR <= 0 {
		curSAR = 1
	}
	if cw > 0 && ch > 0 {
		rx, ry, rw, rh := MapDisplayCropToRaw(info.DisplayRotation, info.Width, info.Height, cx, cy, cw, ch)
		filters = append(filters, fmt.Sprintf("crop=%d:%d:%d:%d", rw, rh, rx, ry))
		curW, curH = cw, ch
	}
	filters = append(filters, colorFilters(info)...)

	netRotCW := ComposeRotationCW(info.DisplayRotation, seg.Rotation)
	switch netRotCW {
	case 90:
		filters = append(filters, "transpose=1")
	case 180:
		filters = append(filters, "hflip,vflip")
	case 270:
		filters = append(filters, "transpose=2")
	}
	if seg.Rotation == 90 || seg.Rotation == 270 {
		curW, curH = curH, curW
		curSAR = 1.0 / curSAR
	}
	if seg.Mirror {
		filters = append(filters, "hflip")
	}

	if opts.OutputWidth > 0 && opts.OutputHeight > 0 {
		w := max(2, opts.OutputWidth-opts.OutputWidth%2)
		h := max(2, opts.OutputHeight-opts.OutputHeight%2)
		filters = append(filters, fmt.Sprintf("scale=%d:%d", w, h))
		if opts.SquarePixels {
			filters = append(filters, "setsar=1")
		}
	} else {
		nonSquare := math.Abs(curSAR-1) > 0.01
		needsSquare := nonSquare && (opts.PreserveDisplayAspect || opts.MaxEdge > 0)
		dispW := float64(curW)
		dispH := float64(curH)
		if needsSquare {
			dispW = float64(curW) * curSAR
		}
		scale := 1.0
		if opts.MaxEdge > 0 && math.Max(dispW, dispH) > float64(opts.MaxEdge) {
			scale = float64(opts.MaxEdge) / math.Max(dispW, dispH)
		}
		if needsSquare || scale < 0.9999 {
			w := max(2, int(math.Floor(dispW*scale/2))*2)
			h := max(2, int(math.Floor(dispH*scale/2))*2)
			filters = append(filters, fmt.Sprintf("scale=%d:%d", w, h))
			if needsSquare {
				filters = append(filters, "setsar=1")
			}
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
	return filters, nil
}

func buildTwoPassArgs(encoder string, pass int, disableTurbo bool) []string {
	if encoder == "libx265" {
		switch pass {
		case 1:
			if !disableTurbo {
				return []string{"-x265-params", "pass=1:stats=x265_2pass.log:no-slow-firstpass=1:log-level=error"}
			}
			return []string{"-x265-params", "pass=1:stats=x265_2pass.log:log-level=error"}
		case 2:
			return []string{"-x265-params", "pass=2:stats=x265_2pass.log:log-level=error"}
		default:
			return []string{"-x265-params", "log-level=error"}
		}
	}
	if encoder == "libx264" && (pass == 1 || pass == 2) {
		args := []string{"-pass", strconv.Itoa(pass), "-passlogfile", "x264_2pass"}
		if pass == 1 && disableTurbo {
			args = append(args, "-fastfirstpass", "0")
		}
		return args
	}
	return nil
}

func buildAudioExportArgs(info VideoInfo, format string, opts ExportOptions, audioFilters []string) []string {
	baseRate := opts.AudioBitrateKbps
	if baseRate <= 0 {
		baseRate = 128
	}
	if baseRate < 64 {
		baseRate = 64
	}
	allowDownmix := opts.AudioChannels == 2

	if len(info.AudioStreams) > 1 {
		var args []string
		hasFilters := len(audioFilters) > 0
		if hasFilters {
			args = append(args, "-af", strings.Join(audioFilters, ","))
		}
		for i, st := range info.AudioStreams {
			trackRate, trackCh := RecommendedAudioBitrateKbps(baseRate, st.Channels, allowDownmix)
			stKbps := 0.0
			if st.Bitrate != nil && *st.Bitrate > 0 {
				stKbps = *st.Bitrate / 1000.0
			}
			canCopyTrack := !hasFilters && CanCopyAudioCodec(st.Codec, format) && trackCh == 0 &&
				(opts.CopyAudio || opts.AudioBitrateKbps == 0 || (stKbps > 0 && stKbps <= float64(trackRate)))
			if canCopyTrack {
				args = append(args, fmt.Sprintf("-c:a:%d", i), "copy")
			} else {
				if stKbps > 0 && stKbps < float64(trackRate) && trackCh == 0 {
					capped := int(math.Round(stKbps))
					if capped < 64 {
						capped = 64
					}
					trackRate = min(trackRate, capped)
				}
				args = append(args, fmt.Sprintf("-c:a:%d", i), "aac", fmt.Sprintf("-b:a:%d", i), fmt.Sprintf("%dk", trackRate))
				if trackCh > 0 && (st.Channels == 0 || st.Channels > trackCh) {
					args = append(args, fmt.Sprintf("-ac:a:%d", i), strconv.Itoa(trackCh))
				}
			}
		}
		return args
	}

	audioRate := baseRate
	if opts.AudioBitrateKbps == 0 {
		rec, _ := RecommendedAudioBitrateKbps(128, info.AudioChannels, allowDownmix)
		audioRate = rec
		if info.AudioBitrate != nil && *info.AudioBitrate > 0 && opts.AudioChannels == 0 {
			srcKbps := int(math.Round(*info.AudioBitrate / 1000.0))
			if srcKbps < 64 {
				srcKbps = 64
			}
			if srcKbps < audioRate {
				audioRate = srcKbps
			}
		}
	}
	maxAudioRate := 320
	if info.AudioChannels > 2 && opts.AudioChannels == 0 {
		maxAudioRate = 512
	}
	if audioRate > maxAudioRate {
		audioRate = maxAudioRate
	}
	canStreamCopyAudio := len(audioFilters) == 0 &&
		((opts.CopyAudio && info.CanCopyAudio(format)) ||
			(opts.CopyAudio && info.AudioCodec == "" && len(info.AudioStreams) == 0) ||
			(opts.AudioBitrateKbps == 0 && opts.AudioChannels == 0 && info.CanCopyAudio(format)))
	var args []string
	if !canStreamCopyAudio && len(audioFilters) > 0 {
		args = append(args, "-af", strings.Join(audioFilters, ","))
	}
	if canStreamCopyAudio {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", audioRate))
		if opts.AudioChannels > 0 && (info.AudioChannels == 0 || info.AudioChannels > opts.AudioChannels) {
			args = append(args, "-ac", strconv.Itoa(opts.AudioChannels))
		}
	}
	return args
}

func buildSubtitleExportArgs(info VideoInfo, format string, preserve bool) (mapArgs []string, codecArgs []string) {
	if !preserve {
		return nil, nil
	}
	if format == "mkv" {
		if len(info.SubtitleStreams) == 0 {
			return []string{"-map", "0:s?"}, []string{"-c:s", "copy"}
		}
		// Map each subtitle explicitly so MP4-native mov_text (tx3g), which Matroska cannot
		// carry, is converted to SRT while every other track is passed through untouched.
		codecArgs = []string{"-c:s", "copy"}
		for outIdx, st := range info.SubtitleStreams {
			mapArgs = append(mapArgs, "-map", fmt.Sprintf("0:%d", st.Index))
			switch strings.ToLower(strings.TrimSpace(st.Codec)) {
			case "mov_text", "tx3g":
				codecArgs = append(codecArgs, fmt.Sprintf("-c:s:%d", outIdx), "srt")
			}
		}
		return mapArgs, codecArgs
	}
	if format == "mp4" || format == "mov" {
		textSubs := info.TextSubtitleStreams()
		if len(textSubs) == 0 {
			return nil, nil
		}
		for _, st := range textSubs {
			mapArgs = append(mapArgs, "-map", fmt.Sprintf("0:%d", st.Index))
		}
		return mapArgs, []string{"-c:s", "mov_text"}
	}
	return nil, nil
}

var (
	idetMultiRe  = regexp.MustCompile(`Multi frame detection:\s*TFF:\s*(\d+)\s*BFF:\s*(\d+)\s*Progressive:\s*(\d+)\s*Undetermined:\s*(\d+)`)
	idetSingleRe = regexp.MustCompile(`Single frame detection:\s*TFF:\s*(\d+)\s*BFF:\s*(\d+)\s*Progressive:\s*(\d+)\s*Undetermined:\s*(\d+)`)
)

// DetectInterlaced runs a fast FFmpeg idet pixel-level comb/interlace check on up to 2 short
// bursts for videos whose container field_order is missing or unknown.
func DetectInterlaced(ctx context.Context, videoPath string, info VideoInfo) (bool, error) {
	if info.IsInterlaced() {
		return true, nil
	}
	if info.Duration <= 0 || videoPath == "" {
		return false, nil
	}
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		return false, err
	}
	fractions := []float64{0.25, 0.70}
	if info.Duration < 3 {
		fractions = []float64{0.20}
	}
	var totalTFF, totalBFF, totalProg int
	for _, f := range fractions {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		ts := math.Max(0, info.Duration*f)
		_, stderr, runErr := runCapture(ctx, ffmpeg,
			"-hide_banner", "-loglevel", "info", "-nostdin",
			"-ss", numStr(ts),
			"-i", videoPath,
			"-map", "0:v:0",
			"-frames:v", "36",
			"-vf", "idet",
			"-an", "-sn", "-f", "null", os.DevNull,
		)
		if runErr != nil {
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			continue
		}
		m := idetMultiRe.FindStringSubmatch(stderr)
		if len(m) < 4 {
			m = idetSingleRe.FindStringSubmatch(stderr)
		}
		if len(m) >= 4 {
			tff, _ := strconv.Atoi(m[1])
			bff, _ := strconv.Atoi(m[2])
			prog, _ := strconv.Atoi(m[3])
			totalTFF += tff
			totalBFF += bff
			totalProg += prog
		}
	}
	interlacedFrames := totalTFF + totalBFF
	known := interlacedFrames + totalProg
	if known == 0 {
		return false, nil
	}
	return interlacedFrames >= 6 && float64(interlacedFrames)/float64(known) >= 0.35, nil
}

var (
	ssimRe      = regexp.MustCompile(`All:([0-9]+(?:\.[0-9]+)?)`)
	ssimNamedRe = regexp.MustCompile(`\[ssim@s(\d+)\s+@[^\]]+\][^\n]*All:([0-9]+(?:\.[0-9]+)?)`)
)

func AnalyzeSlimming(ctx context.Context, input string, info VideoInfo, profile int, encoder string, copyAudio bool, useGPU bool, gpu GPUInfo, maxWorkers int, onProgress func(completed, total int)) (SlimmingPlan, error) {
	return AnalyzeSlimmingWithUpdates(ctx, input, info, profile, encoder, copyAudio, useGPU, gpu, maxWorkers, onProgress, nil)
}

func AnalyzeSlimmingWithUpdates(
	ctx context.Context,
	input string,
	info VideoInfo,
	profile int,
	encoder string,
	copyAudio bool,
	useGPU bool,
	gpu GPUInfo,
	maxWorkers int,
	onProgress func(completed, total int),
	onPartial func(SlimmingPlan),
) (SlimmingPlan, error) {
	return AnalyzeSlimmingWithScan(ctx, input, info, profile, encoder, copyAudio, useGPU, gpu, maxWorkers, onProgress, onPartial, nil)
}

func AnalyzeSlimmingWithScan(
	ctx context.Context,
	input string,
	info VideoInfo,
	profile int,
	encoder string,
	copyAudio bool,
	useGPU bool,
	gpu GPUInfo,
	maxWorkers int,
	onProgress func(completed, total int),
	onPartial func(SlimmingPlan),
	onScan func(SlimScanEvent),
) (SlimmingPlan, error) {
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
	sampleDuration := math.Min(1.0, math.Max(0.25, info.Duration/5))
	lastStart := math.Max(0, info.Duration-sampleDuration)
	var fractions []float64
	switch {
	case info.Duration <= 15:
		fractions = []float64{0.10, 0.50, 0.88}
	case info.Duration <= 120:
		fractions = []float64{0.06, 0.27, 0.49, 0.71, 0.91}
	default:
		fractions = []float64{0.03, 0.17, 0.31, 0.45, 0.59, 0.73, 0.91}
	}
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
	sampleDurMs := int64(math.Round(sampleDuration * 1000))

	needDeint := info.IsInterlaced()
	if !needDeint && !strings.EqualFold(strings.TrimSpace(info.FieldOrder), "progressive") {
		if det, _ := DetectInterlaced(ctx, input, info); det {
			needDeint = true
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

	fp, hasFP := statFingerprint(input)
	hwEncoder := ""
	if useGPU && gpu.Available() {
		hwEncoder = gpu.EncoderFor(encoder)
	}
	makeEvalCacheKey := func(preset string) slimEvalKey {
		return slimEvalKey{
			fp:          fp,
			encoder:     encoder,
			preset:      preset,
			deinterlace: needDeint,
			useGPU:      useGPU && hwEncoder != "",
			hwEncoder:   hwEncoder,
			sampleCount: len(sampleStarts),
			sampleDurMs: sampleDurMs,
		}
	}

	cpuCount := runtime.NumCPU()
	if cpuCount < 1 {
		cpuCount = 1
	}
	workers := cpuCount
	if maxWorkers > 0 {
		workers = maxWorkers
	}
	if workers > len(sampleStarts) {
		workers = len(sampleStarts)
	}
	if workers < 1 {
		workers = 1
	}

	var candWork string
	ensureCandWork := func() (string, error) {
		if candWork != "" {
			return candWork, nil
		}
		dir, mkErr := MkdirWork("acaycut-slim-cand-*")
		if mkErr != nil {
			return "", mkErr
		}
		candWork = dir
		return candWork, nil
	}
	defer func() {
		if candWork != "" {
			_ = os.RemoveAll(candWork)
		}
	}()

	var best *SlimmingPlan
	var verifiedBest *SlimmingPlan
	maxStepsPerRes := 5
	total := maxStepsPerRes * len(sampleStarts) * len(resolutions)
	var completed int64
	reportDone := func(delta int64) {
		done := int(atomic.AddInt64(&completed, delta))
		if onProgress != nil {
			if done > total {
				done = total
			}
			onProgress(done, total)
		}
	}

	var scanMu sync.Mutex
	scanState := SlimScanEvent{
		Phase:           "extracting",
		ActiveSampleIdx: -1,
		Samples:         make([]SlimSampleInfo, len(sampleStarts)),
	}
	for i, st := range sampleStarts {
		scanState.Samples[i] = SlimSampleInfo{
			Index:    i,
			Start:    st,
			Duration: sampleDuration,
			Status:   SlimSamplePending,
		}
	}
	passedCRFSet := map[int]bool{}
	failedCRFSet := map[int]bool{}

	emitScan := func(mutate func(*SlimScanEvent)) {
		if onScan == nil {
			return
		}
		scanMu.Lock()
		if mutate != nil {
			mutate(&scanState)
		}
		snap := scanState
		snap.Samples = append([]SlimSampleInfo(nil), scanState.Samples...)
		if len(passedCRFSet) > 0 {
			snap.PassedCRFs = make([]int, 0, len(passedCRFSet))
			for c := range passedCRFSet {
				snap.PassedCRFs = append(snap.PassedCRFs, c)
			}
			sort.Ints(snap.PassedCRFs)
		}
		if len(failedCRFSet) > 0 {
			snap.FailedCRFs = make([]int, 0, len(failedCRFSet))
			for c := range failedCRFSet {
				snap.FailedCRFs = append(snap.FailedCRFs, c)
			}
			sort.Ints(snap.FailedCRFs)
		}
		scanMu.Unlock()
		onScan(snap)
	}

	updateBestMetrics := func(plan *SlimmingPlan) {
		if plan == nil {
			return
		}
		saving := 0.0
		if info.SourceBytes > 0 {
			saving = 100.0 * (1.0 - float64(plan.EstimatedBytes)/float64(info.SourceBytes))
		}
		emitScan(func(ev *SlimScanEvent) {
			ev.BestCRF = plan.CRF
			ev.BestSavingPct = saving
		})
	}

	for ri, res := range resolutions {
		var filterParts []string
		if needDeint {
			filterParts = append(filterParts, "bwdif=mode=send_frame:parity=auto:deint=interlaced")
		}
		effW, effH := info.Width, info.Height
		if res.square {
			filterParts = append(filterParts, fmt.Sprintf("scale=%d:%d", res.w, res.h), "setsar=1")
			effW, effH = res.w, res.h
		}
		filterParts = append(filterParts, "fps=12", "format=yuv420p")
		sampleFilters := strings.Join(filterParts, ",")
		useRawY4M := int64(effW)*int64(effH) <= 1920*1080

		var (
			refsLoaded    bool
			sourceSamples []slimRefSample
			sampleOrder   []int
			releaseRefs   func()
		)
		var ephemeralRefDir string
		defer func(dir *string, rel *func()) {
			if *rel != nil {
				(*rel)()
			}
			if *dir != "" {
				_ = os.RemoveAll(*dir)
			}
		}(&ephemeralRefDir, &releaseRefs)

		ensureRefs := func() error {
			if refsLoaded {
				return nil
			}
			refKey := slimRefKey{
				fp:          fp,
				resW:        res.w,
				resH:        res.h,
				square:      res.square,
				deinterlace: needDeint,
				sampleCount: len(sampleStarts),
				sampleDurMs: sampleDurMs,
			}
			if hasFP {
				if cachedSamples, cachedOrder, rel, ok := acquireCachedSlimRefs(refKey); ok {
					sourceSamples = cachedSamples
					sampleOrder = cachedOrder
					releaseRefs = rel
					refsLoaded = true
					return nil
				}
			}
			emitScan(func(ev *SlimScanEvent) {
				ev.Phase = "extracting"
				ev.CurrentCRF = 0
				ev.ActiveSampleIdx = 0
				if len(sampleStarts) > 0 {
					ev.ActiveTimestamp = sampleStarts[0]
				}
				for i := range ev.Samples {
					ev.Samples[i].Status = SlimSamplePending
					ev.Samples[i].SSIM = 0
				}
			})
			refDir, mkErr := MkdirWork("acaycut-slim-ref-*")
			if mkErr != nil {
				return mkErr
			}
			refResults := make([]slimRefSample, len(sampleStarts))
			refErrs := make([]error, len(sampleStarts))
			refThreads := max(1, cpuCount/workers)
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
					emitScan(func(ev *SlimScanEvent) {
						ev.Phase = "extracting"
						ev.ActiveSampleIdx = si
						ev.ActiveTimestamp = start
						if si < len(ev.Samples) {
							ev.Samples[si].Status = SlimSampleExtracting
						}
					})
					ext := ".mkv"
					if useRawY4M {
						ext = ".y4m"
					}
					refPath := filepath.Join(refDir, fmt.Sprintf("reference-%d-%d%s", ri, si, ext))
					extractRef := func(tryHW bool) error {
						args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-threads", strconv.Itoa(refThreads)}
						if tryHW && gpu.HWAccel != "" {
							args = append(args, "-hwaccel", gpu.HWAccel)
						}
						args = append(args,
							"-ss", numStr(start), "-i", input, "-t", numStr(sampleDuration),
							"-map", "0:v:0", "-an", "-vf", sampleFilters,
						)
						if useRawY4M {
							args = append(args, "-f", "yuv4mpegpipe", refPath)
						} else {
							args = append(args, "-c:v", "libx264", "-qp", "0", "-preset", "ultrafast", "-pix_fmt", "yuv420p", refPath)
						}
						_, err := runStdout(ctx, ffmpeg, args...)
						return err
					}
					if err := extractRef(useGPU); err != nil {
						if useGPU && ctx.Err() == nil {
							if err2 := extractRef(false); err2 != nil {
								refErrs[si] = err2
								return
							}
						} else {
							refErrs[si] = err
							return
						}
					}
					if st, err := os.Stat(refPath); err == nil && st.Size() > 0 {
						complexity := float64(st.Size())
						if useRawY4M {
							complexity = measureY4MComplexity(refPath)
						}
						refResults[si] = slimRefSample{
							path:       refPath,
							duration:   sampleDuration,
							start:      start,
							complexity: complexity,
							isRawY4M:   useRawY4M,
						}
						emitScan(func(ev *SlimScanEvent) {
							if si < len(ev.Samples) {
								ev.Samples[si].Status = SlimSamplePending
							}
						})
					}
				}(si, start)
			}
			refWG.Wait()
			for _, rErr := range refErrs {
				if rErr != nil {
					_ = os.RemoveAll(refDir)
					return rErr
				}
			}
			for _, r := range refResults {
				if r.path != "" {
					sourceSamples = append(sourceSamples, r)
				}
			}
			if len(sourceSamples) < 2 {
				_ = os.RemoveAll(refDir)
				refsLoaded = true
				return nil
			}
			sampleOrder = make([]int, len(sourceSamples))
			for i := range sourceSamples {
				sampleOrder[i] = i
			}
			sort.SliceStable(sampleOrder, func(i, j int) bool {
				return sourceSamples[sampleOrder[i]].complexity > sourceSamples[sampleOrder[j]].complexity
			})
			if hasFP {
				releaseRefs = putAndAcquireCachedSlimRefs(refKey, refDir, sourceSamples, sampleOrder)
			} else {
				ephemeralRefDir = refDir
			}
			refsLoaded = true
			return nil
		}

		encodeCand := func(evalCtx context.Context, sample slimRefSample, crf int, preset string, candPath string, threads int) error {
			gpuPreset := "fast"
			if preset == "medium" || preset == "slow" {
				gpuPreset = preset
			}
			runOne := func(tryHW bool) error {
				args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
				if !sample.isRawY4M && tryHW && gpu.HWAccel != "" {
					args = append(args, "-hwaccel", gpu.HWAccel)
				}
				args = append(args, "-i", sample.path, "-map", "0:v:0", "-an")
				if tryHW && hwEncoder != "" {
					args = append(args, gpuEncodeArgs(gpu.Backend, hwEncoder, gpuPreset, crf, nil, nil)...)
				} else {
					args = append(args, "-c:v", encoder, "-preset", preset, "-crf", strconv.Itoa(crf), "-pix_fmt", "yuv420p")
					if threads > 0 {
						args = append(args, "-threads", strconv.Itoa(threads))
					} else {
						args = append(args, "-threads", "0")
					}
					if encoder == "libx265" {
						x265Params := "log-level=error"
						if threads > 0 {
							x265Params += fmt.Sprintf(":pools=%d", threads)
						}
						args = append(args, "-x265-params", x265Params)
					}
				}
				args = append(args, candPath)
				_, err := runStdout(evalCtx, ffmpeg, args...)
				return err
			}
			if hwEncoder != "" {
				if err := runOne(true); err != nil {
					if evalCtx.Err() != nil {
						return err
					}
					return runOne(false)
				}
				return nil
			}
			return runOne(false)
		}

		buildPlan := func(crf int, vals []slimSampleVal) (*SlimmingPlan, bool) {
			if len(vals) == 0 {
				return nil, false
			}
			avg, minS := 0.0, vals[0].ssim
			var encodedBytes int64
			measuredSec := 0.0
			for _, v := range vals {
				avg += v.ssim
				if v.ssim < minS {
					minS = v.ssim
				}
				encodedBytes += v.bytes
				measuredSec += v.dur
			}
			avg /= float64(len(vals))
			if avg+1e-9 < threshold || minS+1e-9 < threshold-0.003 {
				return nil, false
			}
			videoBytes := int64(float64(encodedBytes) / math.Max(0.001, measuredSec) * info.Duration)
			audioBPS := 0.0
			if info.HasAudio {
				if copyAudio {
					audioBPS = info.TotalAudioBitrateBps(160)
				} else if len(info.AudioStreams) > 0 {
					for _, st := range info.AudioStreams {
						rec, _ := RecommendedAudioBitrateKbps(160, st.Channels, false)
						if st.Bitrate != nil && *st.Bitrate > 0 && *st.Bitrate < float64(rec)*1000.0 {
							audioBPS += *st.Bitrate
						} else {
							audioBPS += float64(rec) * 1000.0
						}
					}
				} else {
					targetAudioKbps, _ := RecommendedAudioBitrateKbps(160, info.AudioChannels, false)
					audioBPS = float64(targetAudioKbps) * 1000.0
				}
			}
			audioBytes := int64(audioBPS / 8.0 * info.Duration)
			estimate := videoBytes + audioBytes
			return &SlimmingPlan{
				CRF:              crf,
				AverageSSIM:      avg,
				MinimumSSIM:      minS,
				EstimatedBytes:   estimate,
				ExpectedToShrink: info.SourceBytes <= 0 || estimate < info.SourceBytes,
				OutputWidth:      res.w,
				OutputHeight:     res.h,
				SquarePixels:     res.square,
			}, true
		}

		evalCRF := func(crf int, preset, phase string) (*SlimmingPlan, bool, error) {
			evalCacheKey := makeEvalCacheKey(preset)
			nExpected := len(sampleStarts)
			if refsLoaded && len(sourceSamples) > 0 {
				nExpected = len(sourceSamples)
			}

			emitScan(func(ev *SlimScanEvent) {
				ev.Phase = phase
				ev.CurrentCRF = crf
				ev.ActiveSampleIdx = -1
				for i := range ev.Samples {
					ev.Samples[i].Status = SlimSamplePending
					ev.Samples[i].SSIM = 0
				}
			})

			// Fast path: check per-sample cache before touching ffmpeg or extracting references.
			if hasFP && nExpected >= 2 {
				cachedVals := make([]slimSampleVal, nExpected)
				hitCount := 0
				for si := 0; si < nExpected; si++ {
					if v, ok := getCachedSlimSample(evalCacheKey, slimSampleKey{resIdx: ri, crf: crf, sample: si}); ok {
						cachedVals[si] = v
						hitCount++
						passedSample := v.ssim+1e-9 >= threshold-0.003
						emitScan(func(ev *SlimScanEvent) {
							if si < len(ev.Samples) {
								ev.Samples[si].SSIM = v.ssim
								if passedSample {
									ev.Samples[si].Status = SlimSamplePassed
								} else {
									ev.Samples[si].Status = SlimSampleFailed
								}
							}
							ev.ActiveSampleIdx = si
							if si < len(sampleStarts) {
								ev.ActiveTimestamp = sampleStarts[si]
							}
							ev.LatestSSIM = v.ssim
						})
						if !passedSample {
							reportDone(int64(nExpected))
							return nil, false, nil
						}
					}
				}
				if hitCount == nExpected {
					reportDone(int64(nExpected))
					plan, ok := buildPlan(crf, cachedVals)
					return plan, ok, nil
				}
			}

			if err := ensureRefs(); err != nil {
				return nil, false, err
			}
			if len(sourceSamples) < 2 {
				return nil, false, nil
			}

			n := len(sourceSamples)
			vals := make([]slimSampleVal, n)
			have := make([]bool, n)
			var missing []int
			for _, si := range sampleOrder {
				if hasFP {
					if v, ok := getCachedSlimSample(evalCacheKey, slimSampleKey{resIdx: ri, crf: crf, sample: si}); ok {
						vals[si] = v
						have[si] = true
						passedSample := v.ssim+1e-9 >= threshold-0.003
						emitScan(func(ev *SlimScanEvent) {
							ev.Phase = phase
							ev.CurrentCRF = crf
							if si < len(ev.Samples) {
								ev.Samples[si].SSIM = v.ssim
								if passedSample {
									ev.Samples[si].Status = SlimSamplePassed
								} else {
									ev.Samples[si].Status = SlimSampleFailed
								}
							}
							ev.LatestSSIM = v.ssim
						})
						if !passedSample {
							reportDone(int64(n))
							return nil, false, nil
						}
						continue
					}
				}
				missing = append(missing, si)
			}
			if len(missing) == 0 {
				reportDone(int64(n))
				plan, ok := buildPlan(crf, vals)
				return plan, ok, nil
			}

			// Stage 1: Evaluate the single hardest uncached sample first at full CPU speed.
			// If it fails the minimum SSIM floor, reject this CRF immediately without encoding the rest.
			workDir, mkErr := ensureCandWork()
			if mkErr != nil {
				return nil, false, mkErr
			}
			anchorIdx := missing[0]
			anchorSample := sourceSamples[anchorIdx]
			emitScan(func(ev *SlimScanEvent) {
				ev.Phase = phase
				ev.CurrentCRF = crf
				ev.ActiveSampleIdx = anchorIdx
				ev.ActiveTimestamp = anchorSample.start
				if anchorIdx < len(ev.Samples) {
					ev.Samples[anchorIdx].Status = SlimSampleScanning
				}
			})

			anchorCand := filepath.Join(workDir, fmt.Sprintf("cand-%s-%d-%d-%d.mkv", preset, ri, crf, anchorIdx))
			if err := encodeCand(ctx, anchorSample, crf, preset, anchorCand, 0); err != nil {
				_ = os.Remove(anchorCand)
				return nil, false, err
			}
			anchorSSIMs, err := computeBatchSSIM(ctx, ffmpeg, []ssimPair{{idx: anchorIdx, refPath: anchorSample.path, candPath: anchorCand}})
			var anchorSize int64
			if st, statErr := os.Stat(anchorCand); statErr == nil {
				anchorSize = st.Size()
			}
			_ = os.Remove(anchorCand)
			if err != nil {
				return nil, false, err
			}
			anchorVal := slimSampleVal{ssim: anchorSSIMs[anchorIdx], bytes: anchorSize, dur: anchorSample.duration}
			vals[anchorIdx] = anchorVal
			have[anchorIdx] = true
			if hasFP {
				putCachedSlimSample(evalCacheKey, slimSampleKey{resIdx: ri, crf: crf, sample: anchorIdx}, anchorVal)
			}
			anchorPass := anchorVal.ssim+1e-9 >= threshold-0.003
			emitScan(func(ev *SlimScanEvent) {
				ev.LatestSSIM = anchorVal.ssim
				if anchorIdx < len(ev.Samples) {
					ev.Samples[anchorIdx].SSIM = anchorVal.ssim
					if anchorPass {
						ev.Samples[anchorIdx].Status = SlimSamplePassed
					} else {
						ev.Samples[anchorIdx].Status = SlimSampleFailed
					}
				}
			})
			if !anchorPass {
				reportDone(int64(n))
				return nil, false, nil
			}
			reportDone(1)

			// Stage 2: Encode remaining uncached samples in parallel with balanced per-worker threads,
			// then compute all remaining SSIM values in one batched FFmpeg invocation.
			remaining := missing[1:]
			if len(remaining) > 0 {
				remWorkers := min(len(remaining), workers)
				if remWorkers < 1 {
					remWorkers = 1
				}
				threadsPerWorker := max(1, cpuCount/remWorkers)
				candPaths := make([]string, len(remaining))
				candSizes := make([]int64, len(remaining))
				encErrs := make([]error, len(remaining))

				encCtx, cancelEnc := context.WithCancel(ctx)
				defer cancelEnc()
				sem := make(chan struct{}, remWorkers)
				var wg sync.WaitGroup
				for i, si := range remaining {
					wg.Add(1)
					go func(i, si int) {
						defer wg.Done()
						sem <- struct{}{}
						defer func() { <-sem }()
						if encCtx.Err() != nil {
							encErrs[i] = encCtx.Err()
							return
						}
						emitScan(func(ev *SlimScanEvent) {
							ev.Phase = phase
							ev.CurrentCRF = crf
							ev.ActiveSampleIdx = si
							ev.ActiveTimestamp = sourceSamples[si].start
							if si < len(ev.Samples) {
								ev.Samples[si].Status = SlimSampleScanning
							}
						})
						candPath := filepath.Join(workDir, fmt.Sprintf("cand-%s-%d-%d-%d.mkv", preset, ri, crf, si))
						if err := encodeCand(encCtx, sourceSamples[si], crf, preset, candPath, threadsPerWorker); err != nil {
							_ = os.Remove(candPath)
							encErrs[i] = err
							cancelEnc()
							return
						}
						candPaths[i] = candPath
						if st, statErr := os.Stat(candPath); statErr == nil {
							candSizes[i] = st.Size()
						}
					}(i, si)
				}
				wg.Wait()

				cleanupCands := func() {
					for _, p := range candPaths {
						if p != "" {
							_ = os.Remove(p)
						}
					}
				}
				if ctx.Err() != nil {
					cleanupCands()
					return nil, false, ctx.Err()
				}
				for _, e := range encErrs {
					if e != nil {
						cleanupCands()
						return nil, false, e
					}
				}

				pairs := make([]ssimPair, len(remaining))
				for i, si := range remaining {
					pairs[i] = ssimPair{idx: si, refPath: sourceSamples[si].path, candPath: candPaths[i]}
				}
				ssimMap, err := computeBatchSSIM(ctx, ffmpeg, pairs)
				cleanupCands()
				if err != nil {
					return nil, false, err
				}
				for i, si := range remaining {
					v := slimSampleVal{ssim: ssimMap[si], bytes: candSizes[i], dur: sourceSamples[si].duration}
					vals[si] = v
					have[si] = true
					if hasFP {
						putCachedSlimSample(evalCacheKey, slimSampleKey{resIdx: ri, crf: crf, sample: si}, v)
					}
				}
				emitScan(func(ev *SlimScanEvent) {
					var lastS float64
					for _, si := range remaining {
						v := vals[si]
						lastS = v.ssim
						if si < len(ev.Samples) {
							ev.Samples[si].SSIM = v.ssim
							if v.ssim+1e-9 >= threshold-0.003 {
								ev.Samples[si].Status = SlimSamplePassed
							} else {
								ev.Samples[si].Status = SlimSampleFailed
							}
						}
					}
					if lastS > 0 {
						ev.LatestSSIM = lastS
					}
				})
				reportDone(int64(len(remaining)))
			}

			for _, ok := range have {
				if !ok {
					return nil, false, errors.New("SSIM 采样分析未完整完成。")
				}
			}
			plan, ok := buildPlan(crf, vals)
			return plan, ok, nil
		}

		// Stage A: Fast coarse binary search with veryfast (CPU) / fast (GPU).
		var resCoarseBest *SlimmingPlan
		lo, hi := 0, len(crfs)-1
		for lo <= hi {
			mid := (lo + hi) / 2
			cVal := crfs[mid]
			plan, ok, err := evalCRF(cVal, "veryfast", "evaluating")
			if err != nil {
				return SlimmingPlan{}, err
			}
			if ok && plan != nil {
				scanMu.Lock()
				passedCRFSet[cVal] = true
				delete(failedCRFSet, cVal)
				scanMu.Unlock()
				if resCoarseBest == nil || plan.EstimatedBytes < resCoarseBest.EstimatedBytes {
					resCoarseBest = plan
				}
				if best == nil || plan.EstimatedBytes < best.EstimatedBytes {
					best = plan
					updateBestMetrics(best)
					if onPartial != nil {
						onPartial(*best)
					}
				}
				lo = mid + 1
			} else {
				scanMu.Lock()
				failedCRFSet[cVal] = true
				scanMu.Unlock()
				emitScan(nil)
				hi = mid - 1
			}
		}

		// Stage B: Fine-grained midpoint refinement (+2 CRF) between highest passing coarse CRF
		// and next failing step.
		if resCoarseBest != nil && resCoarseBest.CRF+2 <= crfs[len(crfs)-1] {
			midCRF := resCoarseBest.CRF + 2
			plan, ok, err := evalCRF(midCRF, "veryfast", "refining")
			if err != nil {
				return SlimmingPlan{}, err
			}
			if ok && plan != nil {
				scanMu.Lock()
				passedCRFSet[midCRF] = true
				delete(failedCRFSet, midCRF)
				scanMu.Unlock()
				if plan.EstimatedBytes < resCoarseBest.EstimatedBytes {
					resCoarseBest = plan
				}
				if best == nil || plan.EstimatedBytes < best.EstimatedBytes {
					best = plan
					updateBestMetrics(best)
					if onPartial != nil {
						onPartial(*best)
					}
				}
			} else {
				scanMu.Lock()
				failedCRFSet[midCRF] = true
				scanMu.Unlock()
				emitScan(nil)
			}
		}

		// Stage C: Final verification using actual export preset ("medium") so SSIM & estimated
		// output bytes align with RunSlimExport instead of being skewed by veryfast.
		if resCoarseBest != nil {
			var resVerified *SlimmingPlan
			verified, ok, err := evalCRF(resCoarseBest.CRF, "medium", "verifying")
			if err != nil {
				return SlimmingPlan{}, err
			}
			if ok && verified != nil {
				scanMu.Lock()
				passedCRFSet[resCoarseBest.CRF] = true
				delete(failedCRFSet, resCoarseBest.CRF)
				scanMu.Unlock()
				resVerified = verified
			} else {
				scanMu.Lock()
				delete(passedCRFSet, resCoarseBest.CRF)
				failedCRFSet[resCoarseBest.CRF] = true
				scanMu.Unlock()
				emitScan(nil)
				if resCoarseBest.CRF-2 >= crfs[0] {
					fallbackCRF := resCoarseBest.CRF - 2
					verified2, ok2, err2 := evalCRF(fallbackCRF, "medium", "verifying")
					if err2 != nil {
						return SlimmingPlan{}, err2
					}
					if ok2 && verified2 != nil {
						scanMu.Lock()
						passedCRFSet[fallbackCRF] = true
						delete(failedCRFSet, fallbackCRF)
						scanMu.Unlock()
						resVerified = verified2
					} else {
						scanMu.Lock()
						failedCRFSet[fallbackCRF] = true
						scanMu.Unlock()
						emitScan(nil)
					}
				}
			}
			if resVerified != nil && (verifiedBest == nil || resVerified.EstimatedBytes < verifiedBest.EstimatedBytes) {
				verifiedBest = resVerified
			}
			if verifiedBest != nil {
				// Verified plans always win over coarse veryfast estimates, across resolutions.
				best = verifiedBest
				updateBestMetrics(best)
				if onPartial != nil {
					onPartial(*best)
				}
			}
		}
	}

	emitScan(func(ev *SlimScanEvent) {
		ev.Phase = "done"
		ev.ActiveSampleIdx = -1
	})
	if onProgress != nil {
		onProgress(total, total)
	}
	if verifiedBest != nil {
		return *verifiedBest, nil
	}
	if best != nil {
		return *best, nil
	}
	fallbackBytes := info.SourceBytes
	if info.VideoBitrate != nil {
		audioBPS := info.TotalAudioBitrateBps(160)
		fallbackBytes = int64((*info.VideoBitrate + audioBPS) / 8.0 * info.Duration)
	}
	return SlimmingPlan{
		CRF:              crfs[0],
		EstimatedBytes:   fallbackBytes,
		ExpectedToShrink: fallbackBytes > 0 && fallbackBytes < info.SourceBytes,
	}, nil
}

type ssimPair struct {
	idx      int
	refPath  string
	candPath string
}

func computeBatchSSIM(ctx context.Context, ffmpeg string, pairs []ssimPair) (map[int]float64, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	if len(pairs) == 1 {
		p := pairs[0]
		_, stderrText, err := runCapture(ctx, ffmpeg,
			"-hide_banner", "-nostdin",
			"-i", p.refPath, "-i", p.candPath,
			"-lavfi", "[0:v]settb=AVTB,setpts=N[r];[1:v]settb=AVTB,setpts=N[c];[r][c]ssim",
			"-f", "null", "-",
		)
		if err != nil {
			return nil, err
		}
		m := ssimRe.FindStringSubmatch(stderrText)
		if len(m) < 2 {
			return nil, errors.New("FFmpeg 没有返回可用的 SSIM 样本结果。")
		}
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return nil, errors.New("FFmpeg 没有返回可用的 SSIM 样本结果。")
		}
		return map[int]float64{p.idx: v}, nil
	}

	args := []string{"-hide_banner", "-nostdin"}
	var fc strings.Builder
	for i, p := range pairs {
		args = append(args, "-i", p.refPath, "-i", p.candPath)
		if i > 0 {
			fc.WriteByte(';')
		}
		fmt.Fprintf(&fc, "[%d:v]settb=AVTB,setpts=N[r%d];[%d:v]settb=AVTB,setpts=N[c%d];[r%d][c%d]ssim@s%d",
			i*2, i, i*2+1, i, i, i, p.idx)
	}
	args = append(args, "-filter_complex", fc.String(), "-f", "null", "-")
	_, stderrText, err := runCapture(ctx, ffmpeg, args...)
	if err != nil {
		return nil, err
	}
	matches := ssimNamedRe.FindAllStringSubmatch(stderrText, -1)
	out := make(map[int]float64, len(pairs))
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		idx, err1 := strconv.Atoi(m[1])
		val, err2 := strconv.ParseFloat(m[2], 64)
		if err1 == nil && err2 == nil {
			out[idx] = val
		}
	}
	if len(out) < len(pairs) {
		return nil, errors.New("FFmpeg 没有返回完整的 SSIM 样本结果。")
	}
	return out, nil
}

// measureY4MComplexity estimates spatial detail on the first Y plane of a YUV4MPEG2 clip.
// Higher values indicate higher texture/detail complexity, which typically yields lower SSIM.
func measureY4MComplexity(path string) float64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 64*1024)
	header, err := r.ReadString('\n')
	if err != nil || !strings.HasPrefix(header, "YUV4MPEG2") {
		return 0
	}
	var w, h int
	for _, tok := range strings.Fields(header) {
		if len(tok) > 1 && tok[0] == 'W' {
			w, _ = strconv.Atoi(tok[1:])
		} else if len(tok) > 1 && tok[0] == 'H' {
			h, _ = strconv.Atoi(tok[1:])
		}
	}
	if w < 16 || h < 16 || int64(w)*int64(h) > 16_000_000 {
		return 0
	}
	frameHdr, err := r.ReadString('\n')
	if err != nil || !strings.HasPrefix(frameHdr, "FRAME") {
		return 0
	}
	plane := make([]byte, w*h)
	if _, err := io.ReadFull(r, plane); err != nil {
		return 0
	}
	const stride = 4
	var sum int64
	var count int64
	for y := 0; y+stride < h; y += stride {
		row := y * w
		nextRow := (y + stride) * w
		for x := 0; x+stride < w; x += stride {
			cur := int(plane[row+x])
			dx := cur - int(plane[row+x+stride])
			if dx < 0 {
				dx = -dx
			}
			dy := cur - int(plane[nextRow+x])
			if dy < 0 {
				dy = -dy
			}
			sum += int64(dx + dy)
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return float64(sum) / float64(count)
}

func runProgress(ctx context.Context, exe string, args []string, duration float64, progress func(float64)) error {
	return runProgressInDir(ctx, exe, "", args, duration, progress)
}

func runProgressInDir(ctx context.Context, exe, dir string, args []string, duration float64, progress func(float64)) error {
	cmd := exec.CommandContext(ctx, exe, args...)
	if dir != "" {
		cmd.Dir = dir
	}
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

var cropDetectRe = regexp.MustCompile(`crop=(\d+):(\d+):(\d+):(\d+)`)

type cropDetectBox struct {
	x, y, right, bottom int
	valid               bool
}

// aggregateBlackBorderBoxes applies an outlier-resistant conservative aggregation
// (inspired by HandBrake Conservative mode): sort each edge from widest to tightest,
// drop 1 extreme outlier frame when >= 4 valid samples exist (e.g. a bright subtitle,
// logo, or flash invading black bars), and snap to even pixels.
func aggregateBlackBorderBoxes(boxes []cropDetectBox, width, height int) (CropRect, bool) {
	var xs, ys, rights, bottoms []int
	for _, r := range boxes {
		if !r.valid {
			continue
		}
		xs = append(xs, r.x)
		ys = append(ys, r.y)
		rights = append(rights, r.right)
		bottoms = append(bottoms, r.bottom)
	}
	validCount := len(xs)
	if validCount == 0 {
		return FullCrop(), false
	}

	sort.Ints(xs)
	sort.Ints(ys)
	sort.Slice(rights, func(i, j int) bool { return rights[i] > rights[j] })
	sort.Slice(bottoms, func(i, j int) bool { return bottoms[i] > bottoms[j] })

	pickIdx := 0
	if validCount >= 4 {
		pickIdx = 1
	}

	minX := (xs[pickIdx] / 2) * 2
	minY := (ys[pickIdx] / 2) * 2
	maxR := min(width, ((rights[pickIdx]+1)/2)*2)
	maxB := min(height, ((bottoms[pickIdx]+1)/2)*2)
	w := maxR - minX
	h := maxB - minY
	if w < 16 || h < 16 {
		return FullCrop(), false
	}

	trimLeft := minX
	trimTop := minY
	trimRight := width - maxR
	trimBottom := height - maxB
	maxTrim := max(max(trimLeft, trimRight), max(trimTop, trimBottom))
	areaRatio := float64(w*h) / float64(width*height)
	if maxTrim < 8 || areaRatio > 0.98 {
		return FullCrop(), false
	}

	rect := CropRect{
		X: float64(minX) / float64(width),
		Y: float64(minY) / float64(height),
		W: float64(w) / float64(width),
		H: float64(h) / float64(height),
	}.Clamp()
	return rect, !rect.IsFull()
}

// DetectBlackBorders samples multiple timestamps with FFmpeg's cropdetect filter and
// aggregates per-edge bounds with an outlier-resistant conservative strategy so dark
// scenes are not over-cropped and a single frame with subtitles/logos in the bars does
// not defeat detection. Returns (cropRect, detected, err).
func DetectBlackBorders(ctx context.Context, videoPath string, info VideoInfo) (CropRect, bool, error) {
	if info.Width < 32 || info.Height < 32 || info.Duration <= 0 {
		return FullCrop(), false, nil
	}
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		return FullCrop(), false, err
	}

	var fractions []float64
	switch {
	case info.Duration <= 2:
		fractions = []float64{0.50}
	case info.Duration <= 12:
		fractions = []float64{0.15, 0.50, 0.85}
	default:
		fractions = []float64{0.10, 0.26, 0.42, 0.58, 0.74, 0.88}
	}

	results := make([]cropDetectBox, len(fractions))
	errs := make([]error, len(fractions))
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for i, frac := range fractions {
		wg.Add(1)
		go func(i int, frac float64) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				errs[i] = ctx.Err()
				return
			}
			ts := math.Max(0, info.Duration*frac)
			_, stderr, runErr := runCapture(ctx, ffmpeg,
				"-hide_banner", "-loglevel", "info", "-nostdin",
				"-ss", numStr(ts),
				"-i", videoPath,
				"-map", "0:v:0",
				"-frames:v", "4",
				"-vf", "cropdetect=limit=24:round=2:skip=0",
				"-an", "-sn", "-f", "null", os.DevNull,
			)
			if runErr != nil {
				errs[i] = runErr
				return
			}
			matches := cropDetectRe.FindAllStringSubmatch(stderr, -1)
			var box cropDetectBox
			for _, m := range matches {
				if len(m) < 5 {
					continue
				}
				w, err1 := strconv.Atoi(m[1])
				h, err2 := strconv.Atoi(m[2])
				x, err3 := strconv.Atoi(m[3])
				y, err4 := strconv.Atoi(m[4])
				if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
					continue
				}
				if w < 16 || h < 16 || x < 0 || y < 0 || x+w > info.Width || y+h > info.Height {
					continue
				}
				if !box.valid {
					box = cropDetectBox{x: x, y: y, right: x + w, bottom: y + h, valid: true}
				} else {
					if x < box.x {
						box.x = x
					}
					if y < box.y {
						box.y = y
					}
					if x+w > box.right {
						box.right = x + w
					}
					if y+h > box.bottom {
						box.bottom = y + h
					}
				}
			}
			results[i] = box
		}(i, frac)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return FullCrop(), false, ctx.Err()
	}

	validCount := 0
	var firstErr error
	for i, r := range results {
		if errs[i] != nil && firstErr == nil {
			firstErr = errs[i]
		}
		if r.valid {
			validCount++
		}
	}
	if validCount == 0 || (len(fractions) >= 3 && validCount < 2) {
		if firstErr != nil {
			return FullCrop(), false, firstErr
		}
		return FullCrop(), false, nil
	}

	rect, detected := aggregateBlackBorderBoxes(results, info.Width, info.Height)
	return rect, detected, nil
}

func normalizeTuneForEncoder(encoder, tune string) string {
	t := strings.ToLower(strings.TrimSpace(tune))
	switch t {
	case "film":
		if encoder == "libx264" {
			return "film"
		}
		return ""
	case "animation", "grain", "fastdecode":
		if encoder == "libx264" || encoder == "libx265" {
			return t
		}
		return ""
	default:
		return ""
	}
}

func sdrColorTagArgs(info VideoInfo) []string {
	var args []string
	validTag := func(v string) bool {
		s := strings.ToLower(strings.TrimSpace(v))
		return s != "" && s != "unknown" && s != "unspecified" && s != "reserved"
	}
	if validTag(info.ColorPrimaries) {
		args = append(args, "-color_primaries", info.ColorPrimaries)
	}
	if validTag(info.ColorTransfer) {
		args = append(args, "-color_trc", info.ColorTransfer)
	}
	if validTag(info.ColorSpace) {
		args = append(args, "-colorspace", info.ColorSpace)
	}
	if validTag(info.ColorRange) {
		args = append(args, "-color_range", info.ColorRange)
	}
	return args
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

func parseStreamBitrate(raw string, tags map[string]string) *float64 {
	if v := parseOptionalFloat(raw); v != nil && *v > 0 {
		return v
	}
	if len(tags) == 0 {
		return nil
	}
	for _, key := range []string{"BPS", "bps"} {
		if v := parseOptionalFloat(tags[key]); v != nil && *v > 0 {
			return v
		}
	}
	for k, val := range tags {
		upper := strings.ToUpper(strings.TrimSpace(k))
		if strings.HasPrefix(upper, "BPS-") {
			if v := parseOptionalFloat(val); v != nil && *v > 0 {
				return v
			}
		}
	}
	return nil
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
	// FFmpeg Display Matrix side_data["rotation"] is counter-clockwise (e.g. -90 means 90° clockwise).
	// Return clockwise display rotation in {0, 90, 180, 270} to match ClipSegment.Rotation.
	for _, sd := range st.SideDataList {
		if !strings.Contains(strings.ToLower(strVal(sd["side_data_type"])), "display matrix") {
			continue
		}
		if v, ok := floatVal(sd["rotation"]); ok {
			return NormalizeRotationCW(-int(math.Round(v/90.0)) * 90)
		}
	}
	// Legacy stream "rotate" tag (case-insensitive, e.g. MKV "ROTATE") uses clockwise degrees.
	for k, rot := range st.Tags {
		if !strings.EqualFold(strings.TrimSpace(k), "rotate") {
			continue
		}
		if v, err := strconv.ParseFloat(strings.TrimSpace(rot), 64); err == nil {
			return NormalizeRotationCW(int(math.Round(v/90.0)) * 90)
		}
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
