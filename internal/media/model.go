package media

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

type CropRect struct {
	X float64
	Y float64
	W float64
	H float64
}

func FullCrop() CropRect {
	return CropRect{X: 0, Y: 0, W: 1, H: 1}
}

func (r CropRect) Right() float64  { return r.X + r.W }
func (r CropRect) Bottom() float64 { return r.Y + r.H }

func (r CropRect) IsFull() bool {
	return r.X <= 0.0001 && r.Y <= 0.0001 && r.W >= 0.9999 && r.H >= 0.9999
}

func (r CropRect) Clamp() CropRect {
	left := clamp(r.X, 0, 1)
	top := clamp(r.Y, 0, 1)
	right := clamp(r.X+r.W, left, 1)
	bottom := clamp(r.Y+r.H, top, 1)
	return CropRect{X: left, Y: top, W: right - left, H: bottom - top}
}

type AudioStreamInfo struct {
	Index         int
	Codec         string
	Channels      int
	ChannelLayout string
	SampleRate    int
	Bitrate       *float64
	Language      string
	Title         string
}

type SubtitleStreamInfo struct {
	Index    int
	Codec    string
	Language string
	Title    string
	Forced   bool
	IsBitmap bool
}

type SlimSampleStatus int

const (
	SlimSamplePending SlimSampleStatus = iota
	SlimSampleExtracting
	SlimSampleScanning
	SlimSamplePassed
	SlimSampleFailed
)

type SlimSampleInfo struct {
	Index    int
	Start    float64
	Duration float64
	Status   SlimSampleStatus
	SSIM     float64
}

type SlimScanEvent struct {
	Phase           string
	CurrentCRF      int
	ActiveSampleIdx int
	ActiveTimestamp float64
	Samples         []SlimSampleInfo
	LatestSSIM      float64
	BestCRF         int
	BestSavingPct   float64
	PassedCRFs      []int
	FailedCRFs      []int
}

type VideoInfo struct {
	Duration                 float64
	Width                    int
	Height                   int
	FrameRate                float64
	VideoBitrate             *float64
	AudioBitrate             *float64
	VideoCodec               string
	AudioCodec               string
	VideoTimeBase            string
	VideoTimescale           int
	VideoProfile             string
	VideoPixFmt              string
	HasAudio                 bool
	AudioChannels            int
	AudioChannelLayout       string
	AudioSampleRate          int
	AudioStreams             []AudioStreamInfo
	SubtitleStreams          []SubtitleStreamInfo
	FieldOrder               string
	SourceBytes              int64
	ColorTransfer            string
	ColorPrimaries           string
	ColorSpace               string
	ColorRange               string
	DolbyVisionProfile       int
	DolbyVisionCompatibility int
	DisplayRotation          int
	SampleAspectRatio        float64
	VideoTrackCount          int
}

func (v VideoInfo) IsHDR() bool {
	return v.ColorTransfer == "arib-std-b67" || v.ColorTransfer == "smpte2084"
}

func (v VideoInfo) IsInterlaced() bool {
	switch strings.ToLower(strings.TrimSpace(v.FieldOrder)) {
	case "tt", "bb", "tb", "bt":
		return true
	default:
		return false
	}
}

// RecommendedAudioBitrateKbps scales AAC audio bitrate by channel count.
// Multichannel audio is only downmixed to stereo when allowDownmix is explicitly true,
// avoiding silent surround-to-stereo loss at default stereo bitrates (e.g. 128 kbps).
// Returns (targetBitrateKbps, outputChannels) where outputChannels == 0 keeps source layout.
func RecommendedAudioBitrateKbps(baseStereoKbps int, channels int, allowDownmix bool) (int, int) {
	if baseStereoKbps < 64 {
		baseStereoKbps = 64
	}
	if baseStereoKbps > 320 {
		baseStereoKbps = 320
	}
	if channels == 1 {
		mono := int(math.Round(float64(baseStereoKbps)*0.6/16.0)) * 16
		if mono < 64 {
			mono = 64
		}
		if mono > baseStereoKbps {
			mono = baseStereoKbps
		}
		return mono, 0
	}
	if channels > 2 {
		if allowDownmix {
			return baseStereoKbps, 2
		}
		perCh := 64
		if baseStereoKbps < 96 {
			perCh = 44
		} else if baseStereoKbps < 160 {
			perCh = 52
		}
		scaled := int(math.Round(float64(channels*perCh)/32.0)) * 32
		if scaled < baseStereoKbps {
			scaled = baseStereoKbps
		}
		if scaled > 512 {
			scaled = 512
		}
		return scaled, 0
	}
	return baseStereoKbps, 0
}

// CalibratedPresetCRF adjusts a 1080p H.264 baseline CRF for target resolution and codec,
// following resolution-adaptive RF scaling (lower RF for SD/720p, higher RF for 2K/4K,
// and a +2 size-oriented heuristic offset for HEVC/x265; hardware NVENC avoids re-adding
// this offset in gpuEncodeArgs so hevc_nvenc does not receive a double +4 shift).
func CalibratedPresetCRF(base1080pCRF int, encoder string, outWidth, outHeight int) int {
	crf := base1080pCRF
	if outWidth > 0 && outHeight > 0 {
		shortEdge := min(outWidth, outHeight)
		switch {
		case shortEdge <= 576:
			crf -= 2
		case shortEdge <= 720:
			crf -= 1
		case shortEdge >= 2160:
			crf += 2
		case shortEdge >= 1440:
			crf += 1
		}
	}
	if strings.EqualFold(encoder, "libx265") || strings.Contains(strings.ToLower(encoder), "hevc") {
		crf += 2
	}
	if crf < 1 {
		return 1
	}
	if crf > 51 {
		return 51
	}
	return crf
}

func CanCopyAudioCodec(codec, format string) bool {
	c := strings.ToLower(strings.TrimSpace(codec))
	if c == "" {
		return false
	}
	if strings.EqualFold(format, "mkv") {
		return true
	}
	switch c {
	case "apple_apac":
		// Apple's spatial audio can be remuxed even without an APAC decoder.
		return strings.EqualFold(format, "mov") || strings.EqualFold(format, "mp4")
	case "pcm_s8", "pcm_u8", "pcm_s16le", "pcm_s16be", "pcm_s24le", "pcm_s24be",
		"pcm_s32le", "pcm_s32be", "pcm_f32le", "pcm_f32be", "pcm_f64le", "pcm_f64be",
		"pcm_alaw", "pcm_mulaw":
		// Preserve QuickTime PCM instead of forcing its layout through AAC.
		return strings.EqualFold(format, "mov")
	case "aac", "mp3", "ac3", "eac3", "alac":
		return true
	default:
		return false
	}
}

func IsBitmapSubtitleCodec(codec string) bool {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "hdmv_pgs_subtitle", "pgssub", "dvd_subtitle", "dvdsub", "vobsub", "dvb_subtitle", "dvbsub", "xsub", "hdmv_text_subtitle":
		return true
	default:
		return false
	}
}

func (v VideoInfo) CanCopyAudio(format string) bool {
	if !v.HasAudio {
		return false
	}
	if len(v.AudioStreams) > 0 {
		for _, st := range v.AudioStreams {
			if !CanCopyAudioCodec(st.Codec, format) {
				return false
			}
		}
		return true
	}
	return CanCopyAudioCodec(v.AudioCodec, format)
}

func (v VideoInfo) AudioTrackCount() int {
	if len(v.AudioStreams) > 0 {
		return len(v.AudioStreams)
	}
	if v.HasAudio {
		return 1
	}
	return 0
}

func (v VideoInfo) MaxAudioChannels() int {
	best := v.AudioChannels
	for _, st := range v.AudioStreams {
		if st.Channels > best {
			best = st.Channels
		}
	}
	return best
}

func (v VideoInfo) TotalAudioBitrateBps(fallbackPerTrackKbps int) float64 {
	if !v.HasAudio {
		return 0
	}
	if fallbackPerTrackKbps <= 0 {
		fallbackPerTrackKbps = 160
	}
	if len(v.AudioStreams) > 0 {
		total := 0.0
		for _, st := range v.AudioStreams {
			if st.Bitrate != nil && *st.Bitrate > 0 {
				total += *st.Bitrate
			} else {
				rec, _ := RecommendedAudioBitrateKbps(fallbackPerTrackKbps, st.Channels, false)
				total += float64(rec) * 1000.0
			}
		}
		return total
	}
	if v.AudioBitrate != nil && *v.AudioBitrate > 0 {
		return *v.AudioBitrate
	}
	rec, _ := RecommendedAudioBitrateKbps(fallbackPerTrackKbps, v.AudioChannels, false)
	return float64(rec) * 1000.0
}

func (v VideoInfo) TextSubtitleStreams() []SubtitleStreamInfo {
	var out []SubtitleStreamInfo
	for _, st := range v.SubtitleStreams {
		if !st.IsBitmap {
			out = append(out, st)
		}
	}
	return out
}

func (v VideoInfo) HasBitmapSubtitles() bool {
	for _, st := range v.SubtitleStreams {
		if st.IsBitmap {
			return true
		}
	}
	return false
}

type ClipSegment struct {
	ID       int
	Name     string
	Start    float64
	End      float64
	Speed    float64
	Crop     CropRect
	Rotation int
	Mirror   bool
	FadeIn   float64
	FadeOut  float64
	Volume   float64
}

func NewSegment(id int, name string, start, end float64) ClipSegment {
	return ClipSegment{
		ID:     id,
		Name:   name,
		Start:  start,
		End:    end,
		Speed:  1,
		Crop:   FullCrop(),
		Volume: 1,
	}
}

func (s ClipSegment) Clone(id int, start, end float64, name string) ClipSegment {
	cp := s
	cp.ID = id
	cp.Name = name
	cp.Start = start
	cp.End = end
	return cp
}

func (s ClipSegment) OutputDuration() float64 {
	return math.Max(0, s.End-s.Start) / math.Max(0.25, s.Speed)
}

func (s ClipSegment) HasCopyConflicts() bool {
	return !s.Crop.IsFull() || s.Rotation != 0 || s.Mirror ||
		math.Abs(s.Speed-1) > 1e-6 || s.FadeIn > 0 || s.FadeOut > 0 || math.Abs(s.Volume-1) > 1e-6
}

type SlimmingPlan struct {
	CRF              int
	AverageSSIM      float64
	MinimumSSIM      float64
	EstimatedBytes   int64
	ExpectedToShrink bool
	OutputWidth      int
	OutputHeight     int
	SquarePixels     bool
}

type TimeRange struct {
	Start float64
	End   float64
}

func CropPixels(crop CropRect, sourceWidth, sourceHeight int) (x, y, w, h int, err error) {
	if crop.W >= 0.999 && crop.H >= 0.999 {
		return 0, 0, 0, 0, nil
	}
	even := func(normalized float64, maxVal int) int {
		v := int(math.Floor(normalized*float64(maxVal)/2.0)) * 2
		if v < 0 {
			return 0
		}
		if v > maxVal {
			return maxVal
		}
		return v
	}
	x = even(crop.X, sourceWidth)
	y = even(crop.Y, sourceHeight)
	right := even(crop.Right(), sourceWidth)
	bottom := even(crop.Bottom(), sourceHeight)
	w = max(2, right-x)
	h = max(2, bottom-y)
	if x+w > sourceWidth {
		w = sourceWidth - x - (sourceWidth % 2)
	}
	if y+h > sourceHeight {
		h = sourceHeight - y - (sourceHeight % 2)
	}
	if w < 2 || h < 2 {
		return 0, 0, 0, 0, errors.New("画面裁剪选区太小，无法生成偶数像素视频尺寸。")
	}
	return x, y, w, h, nil
}

func EffectiveCropSize(crop CropRect, info VideoInfo) (int, int) {
	if info.Width <= 0 || info.Height <= 0 {
		return 0, 0
	}
	if crop.IsFull() {
		return info.Width, info.Height
	}
	_, _, w, h, err := CropPixels(crop, info.Width, info.Height)
	if err != nil || w <= 0 || h <= 0 {
		return info.Width, info.Height
	}
	return w, h
}

func CropRectForAspect(info VideoInfo, crop CropRect, targetAspect float64) CropRect {
	if info.Width <= 0 || info.Height <= 0 || targetAspect <= 0 {
		return crop.Clamp()
	}
	sar := info.SampleAspectRatio
	if sar <= 0 {
		sar = 1
	}
	crop = crop.Clamp()
	sourceAspect := float64(info.Width) * sar / float64(info.Height)
	normalizedAspect := targetAspect / sourceAspect
	if normalizedAspect <= 0 {
		return crop
	}
	width := crop.W
	height := crop.H
	if width <= 0 || height <= 0 {
		width = 1
		height = 1
	}
	current := width / height
	if math.Abs(current-normalizedAspect) > 1e-6 {
		if normalizedAspect > current {
			width = height * normalizedAspect
		} else {
			height = width / normalizedAspect
		}
	}
	if width > 1 {
		width = 1
		height = width / normalizedAspect
	}
	if height > 1 {
		height = 1
		width = height * normalizedAspect
	}
	centerX := crop.X + crop.W/2
	centerY := crop.Y + crop.H/2
	x := clamp(centerX-width/2, 0, 1-width)
	y := clamp(centerY-height/2, 0, 1-height)
	return CropRect{X: x, Y: y, W: width, H: height}.Clamp()
}

func CropAspect(crop CropRect, info VideoInfo) float64 {
	if crop.W <= 0 || crop.H <= 0 || info.Width <= 0 || info.Height <= 0 {
		return 0
	}
	sar := info.SampleAspectRatio
	if sar <= 0 {
		sar = 1
	}
	sourceAspect := float64(info.Width) * sar / float64(info.Height)
	return crop.W / crop.H * sourceAspect
}

func SourceVideoBitrateKbps(info VideoInfo) *float64 {
	if info.VideoBitrate != nil && *info.VideoBitrate > 0 {
		kbps := *info.VideoBitrate / 1000.0
		if kbps >= 64 {
			return &kbps
		}
	}
	if info.SourceBytes > 0 && info.Duration > 0 {
		bps := float64(info.SourceBytes) * 8.0 / info.Duration
		if info.HasAudio {
			audio := info.TotalAudioBitrateBps(160)
			if bps > audio+64_000 {
				bps -= audio
			}
		}
		kbps := bps / 1000.0
		if kbps >= 64 {
			return &kbps
		}
	}
	return nil
}

func FormatTime(seconds float64) string {
	if seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		seconds = 0
	}
	totalMS := int64(math.Round(seconds * 1000))
	ms := totalMS % 1000
	totalSec := totalMS / 1000
	sec := totalSec % 60
	totalMin := totalSec / 60
	min := totalMin % 60
	hours := totalMin / 60
	return fmt.Sprintf("%02d:%02d:%02d.%03d", hours, min, sec, ms)
}

func FormatShortTime(seconds float64) string {
	if seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		seconds = 0
	}
	totalMS := int64(math.Round(seconds * 1000))
	ms := totalMS % 1000
	totalSec := totalMS / 1000
	sec := totalSec % 60
	totalMin := totalSec / 60
	min := totalMin % 60
	hours := totalMin / 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d.%03d", hours, min, sec, ms)
	}
	return fmt.Sprintf("%02d:%02d.%03d", min, sec, ms)
}

func FormatRulerTime(seconds float64) string {
	if seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		seconds = 0
	}
	totalSec := int64(math.Round(seconds))
	sec := totalSec % 60
	totalMin := totalSec / 60
	min := totalMin % 60
	hours := totalMin / 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, min, sec)
	}
	return fmt.Sprintf("%d:%02d", min, sec)
}

func FormatBytes(b int64) string {
	units := []string{"B", "KB", "MB", "GB"}
	if b < 0 {
		b = 0
	}
	val := float64(b)
	idx := 0
	for val >= 1000 && idx < len(units)-1 {
		val /= 1000
		idx++
	}
	return fmt.Sprintf("%s %s", trimFloat(val, 2), units[idx])
}

func FormatSourceInfo(info VideoInfo) string {
	s := fmt.Sprintf("%d × %d · %s · %s fps · %s · %s",
		info.Width, info.Height, FormatTime(info.Duration),
		trimFloat(info.FrameRate, 2), FormatBytes(info.SourceBytes), info.VideoCodec)
	if info.VideoTrackCount > 1 {
		s += fmt.Sprintf(" · %d 个画面轨", info.VideoTrackCount)
	}
	if ac := info.AudioTrackCount(); ac > 1 {
		s += fmt.Sprintf(" · %d 条音轨", ac)
	} else if ac == 1 && info.AudioChannels > 2 {
		s += fmt.Sprintf(" · %d 声道音频", info.AudioChannels)
	}
	if sc := len(info.SubtitleStreams); sc > 0 {
		s += fmt.Sprintf(" · %d 条字幕", sc)
	}
	if info.IsHDR() {
		s += " · HDR（重编码时转为 SDR）"
	} else if info.DolbyVisionProfile > 0 {
		s += " · Dolby Vision"
	}
	if info.IsInterlaced() {
		s += " · 隔行扫描"
	}
	return s
}

func ParseTime(text string) (float64, bool) {
	s := strings.TrimSpace(text)
	if s == "" {
		return 0, false
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v, true
		}
		return 0, false
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	var hours, mins, secs float64
	var err error
	if len(parts) == 3 {
		if hours, err = strconv.ParseFloat(parts[0], 64); err != nil {
			return 0, false
		}
		if mins, err = strconv.ParseFloat(parts[1], 64); err != nil {
			return 0, false
		}
		if secs, err = strconv.ParseFloat(parts[2], 64); err != nil {
			return 0, false
		}
	} else {
		if mins, err = strconv.ParseFloat(parts[0], 64); err != nil {
			return 0, false
		}
		if secs, err = strconv.ParseFloat(parts[1], 64); err != nil {
			return 0, false
		}
	}
	total := hours*3600 + mins*60 + secs
	if math.IsNaN(total) || math.IsInf(total, 0) || total < 0 {
		return 0, false
	}
	return total, true
}

func InvertSegments(segments []ClipSegment, duration float64) []ClipSegment {
	if duration <= 0.04 {
		return nil
	}
	var excluded []TimeRange
	for _, seg := range segments {
		st := clamp(seg.Start, 0, duration)
		en := clamp(seg.End, 0, duration)
		if en-st >= 0.001 {
			excluded = append(excluded, TimeRange{Start: st, End: en})
		}
	}
	if len(excluded) == 0 {
		return []ClipSegment{NewSegment(1, "保留 1", 0, duration)}
	}
	sort.Slice(excluded, func(i, j int) bool {
		if excluded[i].Start == excluded[j].Start {
			return excluded[i].End < excluded[j].End
		}
		return excluded[i].Start < excluded[j].Start
	})
	merged := []TimeRange{excluded[0]}
	for _, r := range excluded[1:] {
		last := &merged[len(merged)-1]
		if r.Start <= last.End+0.001 {
			if r.End > last.End {
				last.End = r.End
			}
		} else {
			merged = append(merged, r)
		}
	}
	var kept []ClipSegment
	cursor := 0.0
	for _, r := range merged {
		if r.Start-cursor >= 0.04 {
			idx := len(kept) + 1
			kept = append(kept, NewSegment(idx, fmt.Sprintf("保留 %d", idx), cursor, r.Start))
		}
		if r.End > cursor {
			cursor = r.End
		}
	}
	if duration-cursor >= 0.04 {
		idx := len(kept) + 1
		kept = append(kept, NewSegment(idx, fmt.Sprintf("保留 %d", idx), cursor, duration))
	}
	return kept
}

func BuildSplitRanges(segment ClipSegment, mode int, rawValue string) ([]TimeRange, error) {
	var ranges []TimeRange
	switch mode {
	case 0:
		count, err := strconv.Atoi(strings.TrimSpace(rawValue))
		if err != nil || count < 2 || count > 100 {
			return nil, errors.New("段数需为 2 到 100 的整数。")
		}
		length := (segment.End - segment.Start) / float64(count)
		for i := 0; i < count; i++ {
			end := segment.Start + length*float64(i+1)
			if i == count-1 {
				end = segment.End
			}
			ranges = append(ranges, TimeRange{Start: segment.Start + length*float64(i), End: end})
		}
	case 1:
		partDuration, ok := ParseTime(rawValue)
		if !ok || partDuration <= 0 {
			return nil, errors.New("请填写有效的每段时长。")
		}
		for start := segment.Start; start < segment.End-0.001; start += partDuration {
			if len(ranges) >= 100 {
				return nil, errors.New("单次最多分割为 100 段。")
			}
			ranges = append(ranges, TimeRange{Start: start, End: math.Min(segment.End, start+partDuration)})
		}
	default:
		fields := strings.FieldsFunc(rawValue, func(r rune) bool {
			return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n' || r == '\r'
		})
		var parts []string
		for _, f := range fields {
			if t := strings.TrimSpace(f); t != "" {
				parts = append(parts, t)
			}
		}
		if len(parts) == 0 || len(parts) > 99 {
			return nil, errors.New("请填写 1 到 99 个分割时间点。")
		}
		points := make([]float64, 0, len(parts))
		for _, p := range parts {
			t, ok := ParseTime(p)
			if !ok {
				return nil, fmt.Errorf("无法识别时间点：%s", p)
			}
			points = append(points, t)
		}
		sorted := append([]float64(nil), points...)
		sort.Float64s(sorted)
		for i := range points {
			if points[i] != sorted[i] || (i > 0 && points[i] == points[i-1]) {
				return nil, errors.New("时间点须严格递增且不能重复。")
			}
			if points[i] <= segment.Start+0.001 || points[i] >= segment.End-0.001 {
				return nil, errors.New("时间点必须位于当前片段的起点和终点之间。")
			}
		}
		start := segment.Start
		for _, pt := range points {
			ranges = append(ranges, TimeRange{Start: start, End: pt})
			start = pt
		}
		ranges = append(ranges, TimeRange{Start: start, End: segment.End})
	}
	for _, r := range ranges {
		if r.End-r.Start < 0.04 {
			return nil, errors.New("分割结果中有片段短于 0.04 秒。")
		}
	}
	return ranges, nil
}

func trimFloat(v float64, decimals int) string {
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
