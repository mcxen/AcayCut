package media

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type GPUBackend string

const (
	GPUNone         GPUBackend = "cpu"
	GPUVideoToolbox GPUBackend = "videotoolbox"
	GPUNVENC        GPUBackend = "nvenc"
	GPUQSV          GPUBackend = "qsv"
	GPUVAAPI        GPUBackend = "vaapi"
	GPUAMF          GPUBackend = "amf"
	GPUMF           GPUBackend = "mf"
)

type GPUInfo struct {
	Backend         GPUBackend
	Name            string
	HWAccel         string
	H264Encoder     string
	HEVCEncoder     string
	TransposeFilter string
}

func (g GPUInfo) Available() bool {
	return g.Backend != GPUNone && (g.H264Encoder != "" || g.HEVCEncoder != "")
}

func (g GPUInfo) EncoderFor(logicalCodec string) string {
	switch logicalCodec {
	case "libx265", "hevc", "h265":
		return g.HEVCEncoder
	default:
		return g.H264Encoder
	}
}

func (g GPUInfo) ParallelEncodes() int {
	switch g.Backend {
	case GPUVideoToolbox:
		return 4
	case GPUNVENC:
		return 3
	case GPUQSV, GPUVAAPI, GPUAMF, GPUMF:
		return 2
	default:
		n := runtime.NumCPU() / 2
		if n < 1 {
			return 1
		}
		if n > 4 {
			return 4
		}
		return n
	}
}

func (g GPUInfo) Summary() string {
	if !g.Available() {
		return "CPU"
	}
	var encs []string
	if g.H264Encoder != "" {
		encs = append(encs, g.H264Encoder)
	}
	if g.HEVCEncoder != "" {
		encs = append(encs, g.HEVCEncoder)
	}
	return fmt.Sprintf("%s (%s)", g.Name, strings.Join(encs, " / "))
}

type gpuCandidate struct {
	backend         GPUBackend
	name            string
	hwaccel         string
	h264            string
	hevc            string
	transposeFilter string
}

var (
	gpuCacheMu sync.Mutex
	gpuCached  *GPUInfo
)

func DetectGPU(ctx context.Context) GPUInfo {
	gpuCacheMu.Lock()
	if gpuCached != nil {
		cp := *gpuCached
		gpuCacheMu.Unlock()
		return cp
	}
	gpuCacheMu.Unlock()

	info := probeGPU(ctx)

	gpuCacheMu.Lock()
	cp := info
	gpuCached = &cp
	gpuCacheMu.Unlock()
	return info
}

func cachedHWAccel() string {
	gpuCacheMu.Lock()
	defer gpuCacheMu.Unlock()
	if gpuCached == nil {
		return ""
	}
	return gpuCached.HWAccel
}

func probeGPU(ctx context.Context) GPUInfo {
	ffmpeg, err := Resolve("ffmpeg")
	if err != nil {
		return GPUInfo{Backend: GPUNone, Name: "CPU"}
	}
	encOut, err := runStdout(ctx, ffmpeg, "-hide_banner", "-encoders")
	if err != nil {
		return GPUInfo{Backend: GPUNone, Name: "CPU"}
	}
	hwOut, _ := runStdout(ctx, ffmpeg, "-hide_banner", "-hwaccels")
	filtersOut, _ := runStdout(ctx, ffmpeg, "-hide_banner", "-filters")

	hasEncoder := func(name string) bool {
		return name != "" && strings.Contains(encOut, " "+name+" ")
	}
	hasHWAccel := func(name string) bool {
		for _, line := range strings.Split(hwOut, "\n") {
			if strings.TrimSpace(line) == name {
				return true
			}
		}
		return false
	}
	hasFilter := func(name string) bool {
		if name == "" || filtersOut == "" {
			return false
		}
		re := regexp.MustCompile(`(?m)^\s*[A-Z.]{2,3}\s+` + regexp.QuoteMeta(name) + `\b`)
		return re.MatchString(filtersOut)
	}

	var candidates []gpuCandidate
	switch runtime.GOOS {
	case "darwin":
		candidates = []gpuCandidate{
			{backend: GPUVideoToolbox, name: "VideoToolbox", hwaccel: "videotoolbox", h264: "h264_videotoolbox", hevc: "hevc_videotoolbox"},
		}
	case "windows":
		candidates = []gpuCandidate{
			{backend: GPUNVENC, name: "NVIDIA NVENC", hwaccel: "d3d11va", h264: "h264_nvenc", hevc: "hevc_nvenc", transposeFilter: "transpose_cuda"},
			{backend: GPUQSV, name: "Intel QSV", hwaccel: "d3d11va", h264: "h264_qsv", hevc: "hevc_qsv", transposeFilter: "vpp_qsv"},
			{backend: GPUAMF, name: "AMD AMF", hwaccel: "d3d11va", h264: "h264_amf", hevc: "hevc_amf"},
			{backend: GPUMF, name: "Media Foundation", hwaccel: "d3d11va", h264: "h264_mf", hevc: "hevc_mf"},
		}
	default:
		candidates = []gpuCandidate{
			{backend: GPUNVENC, name: "NVIDIA NVENC", hwaccel: "cuda", h264: "h264_nvenc", hevc: "hevc_nvenc", transposeFilter: "transpose_cuda"},
			{backend: GPUQSV, name: "Intel QSV", hwaccel: "qsv", h264: "h264_qsv", hevc: "hevc_qsv", transposeFilter: "vpp_qsv"},
			{backend: GPUVAAPI, name: "VAAPI", hwaccel: "vaapi", h264: "h264_vaapi", hevc: "hevc_vaapi", transposeFilter: "transpose_vaapi"},
		}
	}

	for _, cand := range candidates {
		var h264OK, hevcOK bool
		var wg sync.WaitGroup
		if hasEncoder(cand.h264) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				h264OK = testEncoderWorks(ctx, ffmpeg, cand.h264)
			}()
		}
		if hasEncoder(cand.hevc) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				hevcOK = testEncoderWorks(ctx, ffmpeg, cand.hevc)
			}()
		}
		wg.Wait()
		if !h264OK && !hevcOK {
			continue
		}
		hw := ""
		if hasHWAccel(cand.hwaccel) {
			hw = cand.hwaccel
		}
		tf := ""
		if cand.transposeFilter != "" && hasFilter(cand.transposeFilter) {
			switch cand.transposeFilter {
			case "transpose_cuda":
				if hasHWAccel("cuda") {
					tf = cand.transposeFilter
				}
			case "vpp_qsv":
				if hasHWAccel("qsv") {
					tf = cand.transposeFilter
				}
			case "transpose_vaapi":
				if hasHWAccel("vaapi") {
					tf = cand.transposeFilter
				}
			}
		}
		info := GPUInfo{
			Backend:         cand.backend,
			Name:            cand.name,
			HWAccel:         hw,
			TransposeFilter: tf,
		}
		if h264OK {
			info.H264Encoder = cand.h264
		}
		if hevcOK {
			info.HEVCEncoder = cand.hevc
		}
		return info
	}

	return GPUInfo{Backend: GPUNone, Name: "CPU"}
}

func testEncoderWorks(parent context.Context, ffmpeg, encoder string) bool {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-f", "lavfi", "-i", "color=c=black:s=256x256:d=0.04:r=25",
		"-frames:v", "1",
		"-pix_fmt", "yuv420p",
		"-c:v", encoder,
		"-f", "null", "-",
	)
	configureCmd(cmd)
	return cmd.Run() == nil
}

func gpuSupportsCappedQuality(backend GPUBackend) bool {
	return backend == GPUNVENC
}

func GPUPrefersBitrateCap(info VideoInfo, opts ExportOptions, gpu GPUInfo) bool {
	if opts.VideoBitrateKbps != nil || opts.MaxVideoBitrateKbps == nil || !gpu.Available() {
		return false
	}
	if gpuSupportsCappedQuality(gpu.Backend) {
		return false
	}
	enc := opts.Encoder
	if enc == "" {
		enc = "libx264"
	}
	hwEncoder := gpu.EncoderFor(enc)
	if hwEncoder == "" {
		return false
	}
	estKbps := estimatedQualityBitrateKbps(info, opts, isHEVCEncoder(hwEncoder))
	return estKbps > 0 && *opts.MaxVideoBitrateKbps <= estKbps
}

func estimatedQualityBitrateKbps(info VideoInfo, opts ExportOptions, hevc bool) float64 {
	w := float64(info.Width)
	h := float64(info.Height)
	if !opts.Segment.Crop.IsFull() {
		cw, ch := EffectiveCropSize(opts.Segment.Crop, info)
		if cw > 0 && ch > 0 {
			w = float64(cw)
			h = float64(ch)
		}
	}
	if w <= 0 || h <= 0 {
		return 0
	}
	if info.SampleAspectRatio > 0 && math.Abs(info.SampleAspectRatio-1) > 0.01 {
		w *= info.SampleAspectRatio
	}
	if opts.OutputWidth > 0 && opts.OutputHeight > 0 {
		w = float64(opts.OutputWidth)
		h = float64(opts.OutputHeight)
	} else if opts.MaxEdge > 0 && math.Max(w, h) > float64(opts.MaxEdge) {
		scale := float64(opts.MaxEdge) / math.Max(w, h)
		w *= scale
		h *= scale
	}
	fps := info.FrameRate
	if fps <= 0 {
		fps = 30
	}
	if opts.MaxFPS > 0 && fps > opts.MaxFPS {
		fps = opts.MaxFPS
	}
	crf := opts.Quality
	if crf < 1 {
		crf = 1
	}
	if crf > 51 {
		crf = 51
	}
	bpp := 0.12 * math.Pow(2, float64(20-crf)/6.0)
	if hevc {
		bpp *= 0.70
	}
	return w * h * fps * bpp / 1000.0
}

func cappedBitrate(targetKbps float64, maxVideoBitrateKbps *float64) (brKbps, maxRateKbps float64) {
	br := math.Max(64, math.Floor(targetKbps))
	maxRate := math.Max(br, math.Floor(br*1.5))
	if maxVideoBitrateKbps != nil {
		capRate := math.Max(64, math.Floor(*maxVideoBitrateKbps))
		if br > capRate {
			br = capRate
		}
		if maxRate > capRate {
			maxRate = math.Max(br, capRate)
		}
	}
	return br, maxRate
}

// HardwareTransposeFilter returns the FFmpeg hardware decode acceleration, surface output format,
// and filter expression for a zero-copy GPU rotation of netCW degrees (90/180/270).
func HardwareTransposeFilter(backend GPUBackend, filterName string, netCW int) (hwAccel, hwFormat, filterExpr string, ok bool) {
	dir := ""
	switch NormalizeRotationCW(netCW) {
	case 90:
		dir = "clock"
	case 180:
		dir = "reversal"
	case 270:
		dir = "cclock"
	default:
		return "", "", "", false
	}
	switch {
	case backend == GPUNVENC && filterName == "transpose_cuda":
		return "cuda", "cuda", "transpose_cuda=dir=" + dir, true
	case backend == GPUVAAPI && filterName == "transpose_vaapi":
		return "vaapi", "vaapi", "transpose_vaapi=dir=" + dir, true
	case backend == GPUQSV && filterName == "vpp_qsv":
		return "qsv", "qsv", "vpp_qsv=transpose=" + dir, true
	default:
		return "", "", "", false
	}
}

func gpuEncodeArgs(backend GPUBackend, hwEncoder, preset string, quality int, videoBitrateKbps *float64, maxVideoBitrateKbps *float64) []string {
	return gpuEncodeArgsWithHWFrames(false, backend, hwEncoder, preset, quality, videoBitrateKbps, maxVideoBitrateKbps)
}

func gpuEncodeArgsWithHWFrames(hwFrames bool, backend GPUBackend, hwEncoder, preset string, quality int, videoBitrateKbps *float64, maxVideoBitrateKbps *float64) []string {
	crf := quality
	if crf < 1 {
		crf = 1
	}
	if crf > 51 {
		crf = 51
	}

	args := []string{"-c:v", hwEncoder}

	switch backend {
	case GPUVideoToolbox:
		if !hwFrames {
			args = append(args, "-pix_fmt", "yuv420p")
		}
		args = append(args, "-allow_sw", "1", "-realtime", "0")
		if preset != "slow" {
			args = append(args, "-prio_speed", "1")
		}
		if videoBitrateKbps != nil {
			br, maxRate := cappedBitrate(*videoBitrateKbps, maxVideoBitrateKbps)
			args = append(args,
				"-b:v", fmt.Sprintf("%.0fk", br),
				"-maxrate", fmt.Sprintf("%.0fk", maxRate),
				"-bufsize", fmt.Sprintf("%.0fk", math.Max(128, maxRate*2)),
			)
		} else {
			qv := int(math.Round(100.0 - float64(crf)*1.45))
			if qv < 20 {
				qv = 20
			}
			if qv > 92 {
				qv = 92
			}
			args = append(args, "-q:v", strconv.Itoa(qv))
		}

	case GPUNVENC:
		nvPreset := "p4"
		switch preset {
		case "fast":
			nvPreset = "p2"
		case "slow":
			nvPreset = "p5"
		}
		args = append(args, "-preset", nvPreset, "-multipass", "disabled")
		if !hwFrames {
			args = append(args, "-pix_fmt", "yuv420p")
		}
		args = append(args, "-rc", "vbr")
		if preset != "fast" {
			args = append(args, "-spatial-aq", "1")
		}
		if videoBitrateKbps != nil {
			br, maxRate := cappedBitrate(*videoBitrateKbps, maxVideoBitrateKbps)
			args = append(args,
				"-b:v", fmt.Sprintf("%.0fk", br),
				"-maxrate", fmt.Sprintf("%.0fk", maxRate),
				"-bufsize", fmt.Sprintf("%.0fk", math.Max(128, maxRate*2)),
			)
		} else {
			// CalibratedPresetCRF already applies the +2 HEVC offset; avoid double-offsetting hevc_nvenc.
			nvCQ := crf
			if !isHEVCEncoder(hwEncoder) {
				nvCQ = min(51, crf+2)
			}
			args = append(args, "-cq", strconv.Itoa(nvCQ), "-b:v", "0")
			if maxVideoBitrateKbps != nil {
				capRate := math.Max(64, math.Floor(*maxVideoBitrateKbps))
				args = append(args,
					"-maxrate", fmt.Sprintf("%.0fk", capRate),
					"-bufsize", fmt.Sprintf("%.0fk", math.Max(128, capRate*2)),
				)
			}
		}

	case GPUQSV:
		qsvPreset := "veryfast"
		if preset == "slow" {
			qsvPreset = "medium"
		}
		args = append(args, "-preset", qsvPreset)
		if !hwFrames {
			args = append(args, "-pix_fmt", "nv12")
		}
		if videoBitrateKbps != nil {
			br, maxRate := cappedBitrate(*videoBitrateKbps, maxVideoBitrateKbps)
			args = append(args,
				"-b:v", fmt.Sprintf("%.0fk", br),
				"-maxrate", fmt.Sprintf("%.0fk", maxRate),
				"-bufsize", fmt.Sprintf("%.0fk", math.Max(128, maxRate*2)),
			)
		} else {
			args = append(args, "-global_quality", strconv.Itoa(crf))
		}

	case GPUVAAPI:
		if videoBitrateKbps != nil {
			br, maxRate := cappedBitrate(*videoBitrateKbps, maxVideoBitrateKbps)
			args = append(args,
				"-b:v", fmt.Sprintf("%.0fk", br),
				"-maxrate", fmt.Sprintf("%.0fk", maxRate),
				"-bufsize", fmt.Sprintf("%.0fk", math.Max(128, maxRate*2)),
			)
		} else {
			args = append(args, "-rc_mode", "CQP", "-qp", strconv.Itoa(crf))
		}

	case GPUAMF:
		amfQual := "speed"
		if preset == "slow" {
			amfQual = "balanced"
		}
		args = append(args, "-quality", amfQual)
		if !hwFrames {
			args = append(args, "-pix_fmt", "yuv420p")
		}
		if videoBitrateKbps != nil {
			br, maxRate := cappedBitrate(*videoBitrateKbps, maxVideoBitrateKbps)
			args = append(args,
				"-rc", "vbr_peak",
				"-b:v", fmt.Sprintf("%.0fk", br),
				"-maxrate", fmt.Sprintf("%.0fk", maxRate),
				"-bufsize", fmt.Sprintf("%.0fk", math.Max(128, maxRate*2)),
			)
		} else {
			qpB := min(51, crf+2)
			args = append(args, "-rc", "cqp", "-qp_i", strconv.Itoa(crf), "-qp_p", strconv.Itoa(crf), "-qp_b", strconv.Itoa(qpB))
		}

	case GPUMF:
		if !hwFrames {
			args = append(args, "-pix_fmt", "nv12")
		}
		if videoBitrateKbps != nil {
			br, _ := cappedBitrate(*videoBitrateKbps, maxVideoBitrateKbps)
			args = append(args, "-b:v", fmt.Sprintf("%.0fk", br))
		} else {
			q := 100 - crf*2
			if q < 20 {
				q = 20
			}
			if q > 95 {
				q = 95
			}
			args = append(args, "-rate_control", "quality", "-quality", strconv.Itoa(q))
		}
	}

	return args
}

func isHEVCEncoder(enc string) bool {
	return enc == "libx265" || strings.HasPrefix(enc, "hevc_")
}
