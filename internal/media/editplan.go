package media

import (
	"math"
	"strings"
)

// CanCopySegmentAudio reports whether audio can be stream-copied for a segment export
// without modifying speed, volume, or fades, and with a container-compatible audio codec.
func CanCopySegmentAudio(info VideoInfo, seg ClipSegment, format string) bool {
	if !info.HasAudio {
		return false
	}
	if math.Abs(seg.Speed-1) > 1e-6 || math.Abs(seg.Volume-1) > 1e-6 || seg.FadeIn > 0 || seg.FadeOut > 0 {
		return false
	}
	return info.CanCopyAudio(format)
}

// CropAreaRatio returns the ratio of cropped pixel area to full source display pixel area in (0, 1].
func CropAreaRatio(crop CropRect, info VideoInfo) float64 {
	if crop.IsFull() || info.Width <= 0 || info.Height <= 0 {
		return 1.0
	}
	cw, ch := EffectiveCropSize(crop, info)
	if cw <= 0 || ch <= 0 {
		return 1.0
	}
	srcArea := float64(info.Width) * float64(info.Height)
	cropArea := float64(cw) * float64(ch)
	if srcArea <= 0 {
		return 1.0
	}
	return clamp(cropArea/srcArea, 0.01, 1.0)
}

// EstimateSourceSegmentBytes estimates the source file byte budget corresponding to seg's time range.
func EstimateSourceSegmentBytes(info VideoInfo, seg ClipSegment) int64 {
	segDur := math.Max(0.04, seg.End-seg.Start)
	if info.SourceBytes > 0 && info.Duration > 0 {
		frac := clamp(segDur/info.Duration, 0, 1)
		return int64(math.Round(float64(info.SourceBytes) * frac))
	}
	if srcVBR := SourceVideoBitrateKbps(info); srcVBR != nil && *srcVBR > 0 {
		totalBps := *srcVBR*1000.0 + info.TotalAudioBitrateBps(128)
		return int64(math.Round(totalBps / 8.0 * segDur))
	}
	return 0
}

// ChooseEditExportEncoder selects the video encoder for segment re-encoding (crop / true-rotate / effects).
// When the source uses an efficient codec (HEVC / AV1 / VP9), it prefers HEVC (libx265 or GPU HEVC)
// to avoid transcoding down to less efficient H.264 and bloating output size; if GPU is enabled and only
// supports H.264, it stays on H.264 so GPU acceleration remains available.
func ChooseEditExportEncoder(info VideoInfo, useGPU bool, gpu GPUInfo) string {
	srcCodec := strings.ToLower(strings.TrimSpace(info.VideoCodec))
	efficientSrc := srcCodec == "hevc" || srcCodec == "h265" || srcCodec == "av1" || srcCodec == "vp9"
	if !efficientSrc {
		return "libx264"
	}
	if useGPU && gpu.Available() {
		if gpu.EncoderFor("libx265") != "" {
			return "libx265"
		}
		if gpu.EncoderFor("libx264") != "" {
			return "libx264"
		}
	}
	return "libx265"
}

// CodecEfficiencyFactor returns the relative bitrate allowance between source codec and target encoder.
// Same-class or more efficient target encoders need <= 1.0x; transcoding HEVC/AV1/VP9 -> H.264 needs slightly more.
func CodecEfficiencyFactor(sourceCodec, targetEncoder string) float64 {
	src := strings.ToLower(strings.TrimSpace(sourceCodec))
	srcEfficient := src == "hevc" || src == "h265" || src == "av1" || src == "vp9"
	targetHEVC := isHEVCEncoder(targetEncoder)
	switch {
	case srcEfficient && !targetHEVC:
		return 1.20
	case !srcEfficient && targetHEVC && src != "" && src != "unknown":
		return 0.85
	default:
		return 1.0
	}
}

type EditExportPlan struct {
	Encoder              string
	Quality              int
	MaxVideoBitrateKbps  *float64
	CopyAudio            bool
	AreaRatio            float64
	OutputWidth          int
	OutputHeight         int
	EstimatedSourceBytes int64
	Rotation             RotationDecision
}

// BuildEditExportPlan computes capped-CRF encoding parameters for Edit/Crop segment exports.
// Unlike fixed -b:v at full source bitrate, cropped exports scale the VBV maxrate cap by cropped
// pixel area (areaRatio^0.85) adjusted for codec efficiency and quality tier, while keeping CRF active
// so simple scenes shrink naturally.
func BuildEditExportPlan(
	info VideoInfo,
	seg ClipSegment,
	format string,
	qualityTier string,
	rotMode RotationMode,
	fastCopy bool,
	useGPU bool,
	gpu GPUInfo,
) EditExportPlan {
	f := strings.ToLower(strings.TrimSpace(format))
	if f != "mov" && f != "mkv" {
		f = "mp4"
	}
	rotDec := EvaluateRotation(info, seg, f, ExportOptions{
		FastCopy:     fastCopy,
		RotationMode: rotMode,
	})
	encoder := ChooseEditExportEncoder(info, useGPU, gpu)

	outW, outH := EffectiveCropSize(seg.Crop, info)
	if outW <= 0 || outH <= 0 {
		outW, outH = info.Width, info.Height
	}
	if seg.Rotation == 90 || seg.Rotation == 270 {
		outW, outH = outH, outW
	}

	baseCRF := 23
	qualityCapFactor := 0.95
	switch qualityTier {
	case "高画质":
		baseCRF = 19
		qualityCapFactor = 1.05
	case "更小体积":
		baseCRF = 27
		qualityCapFactor = 0.72
	}
	crf := CalibratedPresetCRF(baseCRF, encoder, outW, outH)
	areaRatio := CropAreaRatio(seg.Crop, info)

	var maxBitrate *float64
	if srcVBR := SourceVideoBitrateKbps(info); srcVBR != nil && *srcVBR > 0 {
		codecFactor := CodecEfficiencyFactor(info.VideoCodec, encoder)
		areaFactor := 1.0
		if !seg.Crop.IsFull() {
			areaFactor = math.Pow(areaRatio, 0.85)
		}
		capKbps := *srcVBR * areaFactor * codecFactor * qualityCapFactor
		if !seg.Crop.IsFull() {
			// Cropped exports should never target a bitrate ceiling higher than the uncropped source video bitrate.
			hardMax := *srcVBR * 0.96
			if areaRatio <= 0.85 {
				hardMax = math.Min(hardMax, *srcVBR*math.Min(0.95, areaFactor*1.25))
			}
			if capKbps > hardMax {
				capKbps = hardMax
			}
		} else if capKbps > *srcVBR*1.12 {
			capKbps = *srcVBR * 1.12
		}
		capKbps = math.Max(64, math.Floor(capKbps))
		maxBitrate = &capKbps
	}

	return EditExportPlan{
		Encoder:              encoder,
		Quality:              crf,
		MaxVideoBitrateKbps:  maxBitrate,
		CopyAudio:            CanCopySegmentAudio(info, seg, f),
		AreaRatio:            areaRatio,
		OutputWidth:          outW,
		OutputHeight:         outH,
		EstimatedSourceBytes: EstimateSourceSegmentBytes(info, seg),
		Rotation:             rotDec,
	}
}

// ShouldRetryEditExport reports whether a re-encoded cropped or rotated segment grew unexpectedly
// compared to its estimated source slice size and warrants an automatic tighter retry.
func ShouldRetryEditExport(seg ClipSegment, estSrcBytes, actualBytes int64) bool {
	if estSrcBytes <= 0 || actualBytes <= 0 {
		return false
	}
	if !seg.Crop.IsFull() {
		return actualBytes >= estSrcBytes
	}
	if seg.Rotation != 0 {
		return actualBytes > int64(math.Round(float64(estSrcBytes)*1.15))
	}
	return false
}

// BuildEditRetryOptions constructs a tighter second-attempt ExportOptions when a cropped or rotated
// segment unexpectedly exceeds its source slice size. It lowers the bitrate ceiling proportionally
// and raises CRF (switching off GPU if GPU ignored or exceeded the cap) while preserving edits.
func BuildEditRetryOptions(
	opts ExportOptions,
	info VideoInfo,
	seg ClipSegment,
	gpu GPUInfo,
	estSrcBytes int64,
	prevBytes int64,
) (ExportOptions, bool) {
	if estSrcBytes <= 0 || prevBytes <= 0 {
		return opts, false
	}
	outDur := math.Max(0.04, seg.OutputDuration())
	estTotalKbps := float64(estSrcBytes) * 8.0 / outDur / 1000.0
	audioKbps := 0.0
	if opts.IncludeAudio && info.HasAudio {
		audioKbps = info.TotalAudioBitrateBps(128) / 1000.0
	}

	areaRatio := CropAreaRatio(seg.Crop, info)
	targetFraction := 0.90
	if !seg.Crop.IsFull() {
		targetFraction = clamp(math.Pow(areaRatio, 0.85)*0.95, 0.25, 0.88)
	}

	budgetKbps := estTotalKbps*targetFraction - audioKbps
	if budgetKbps < 64 {
		budgetKbps = estTotalKbps*0.88 - audioKbps
	}

	scale := float64(estSrcBytes) / float64(prevBytes) * 0.85
	if !seg.Crop.IsFull() {
		scale = math.Min(scale, float64(estSrcBytes)*targetFraction/float64(prevBytes))
	}

	targetKbps := budgetKbps
	if opts.MaxVideoBitrateKbps != nil && *opts.MaxVideoBitrateKbps > 0 {
		scaledPrev := *opts.MaxVideoBitrateKbps * clamp(scale, 0.35, 0.82)
		if targetKbps <= 0 || scaledPrev < targetKbps {
			targetKbps = scaledPrev
		}
	}
	if targetKbps < 64 {
		return opts, false
	}

	retry := opts
	br := math.Max(64, math.Floor(targetKbps))
	retry.Quality = min(34, max(opts.Quality+3, 24))
	retry.MaxVideoBitrateKbps = &br
	// Use capped VBR on retry so bitrate is reliably bounded below the source slice.
	retry.VideoBitrateKbps = &br

	usedGPU := opts.UseGPU && gpu.Available() && gpu.EncoderFor(opts.Encoder) != ""
	if usedGPU {
		retry.UseGPU = false
		if retry.Preset == "slow" {
			retry.Preset = "medium"
		}
	}
	return retry, true
}
