package media

import (
	"context"
	"fmt"
	"math"
	"os/exec"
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
	GPUAMF          GPUBackend = "amf"
	GPUMF           GPUBackend = "mf"
)

type GPUInfo struct {
	Backend     GPUBackend
	Name        string
	HWAccel     string
	H264Encoder string
	HEVCEncoder string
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
	case GPUQSV, GPUAMF, GPUMF:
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
	backend GPUBackend
	name    string
	hwaccel string
	h264    string
	hevc    string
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

	var candidates []gpuCandidate
	switch runtime.GOOS {
	case "darwin":
		candidates = []gpuCandidate{
			{backend: GPUVideoToolbox, name: "VideoToolbox", hwaccel: "videotoolbox", h264: "h264_videotoolbox", hevc: "hevc_videotoolbox"},
		}
	case "windows":
		candidates = []gpuCandidate{
			{backend: GPUNVENC, name: "NVIDIA NVENC", hwaccel: "d3d11va", h264: "h264_nvenc", hevc: "hevc_nvenc"},
			{backend: GPUQSV, name: "Intel QSV", hwaccel: "d3d11va", h264: "h264_qsv", hevc: "hevc_qsv"},
			{backend: GPUAMF, name: "AMD AMF", hwaccel: "d3d11va", h264: "h264_amf", hevc: "hevc_amf"},
			{backend: GPUMF, name: "Media Foundation", hwaccel: "d3d11va", h264: "h264_mf", hevc: "hevc_mf"},
		}
	default:
		candidates = []gpuCandidate{
			{backend: GPUNVENC, name: "NVIDIA NVENC", hwaccel: "cuda", h264: "h264_nvenc", hevc: "hevc_nvenc"},
			{backend: GPUQSV, name: "Intel QSV", hwaccel: "qsv", h264: "h264_qsv", hevc: "hevc_qsv"},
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
		info := GPUInfo{
			Backend: cand.backend,
			Name:    cand.name,
			HWAccel: hw,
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

func gpuEncodeArgs(backend GPUBackend, hwEncoder, preset string, quality int, videoBitrateKbps, maxVideoBitrateKbps *float64) []string {
	crf := quality
	if crf < 1 {
		crf = 1
	}
	if crf > 51 {
		crf = 51
	}

	args := []string{"-c:v", hwEncoder}

	// For hardware encoders whose constant-quality modes ignore -maxrate (VideoToolbox,
	// QSV, AMF CQP, Media Foundation), derive a constrained VBR target bitrate from the cap.
	cappedTarget := func(capKbps float64) (targetK, maxK, bufK float64) {
		maxK = math.Max(64, capKbps)
		ratio := 0.84
		switch {
		case crf >= 28:
			ratio = 0.72
		case crf >= 24:
			ratio = 0.78
		}
		targetK = math.Max(64, maxK*ratio)
		bufK = math.Max(128, maxK*2)
		return targetK, maxK, bufK
	}

	explicitRate := func(br float64) (targetK, maxK, bufK float64) {
		targetK = math.Max(64, br)
		maxK = math.Max(64, targetK*1.35)
		if maxVideoBitrateKbps != nil && *maxVideoBitrateKbps >= 64 && *maxVideoBitrateKbps < maxK {
			maxK = math.Max(targetK, *maxVideoBitrateKbps)
		}
		bufK = math.Max(128, maxK*2)
		return targetK, maxK, bufK
	}

	switch backend {
	case GPUVideoToolbox:
		args = append(args, "-pix_fmt", "yuv420p", "-allow_sw", "1", "-realtime", "0")
		if preset != "slow" {
			args = append(args, "-prio_speed", "1")
		}
		if videoBitrateKbps != nil {
			targetK, maxK, bufK := explicitRate(*videoBitrateKbps)
			args = append(args,
				"-b:v", fmt.Sprintf("%.0fk", targetK),
				"-maxrate", fmt.Sprintf("%.0fk", maxK),
				"-bufsize", fmt.Sprintf("%.0fk", bufK),
			)
		} else if maxVideoBitrateKbps != nil && *maxVideoBitrateKbps >= 64 {
			targetK, maxK, bufK := cappedTarget(*maxVideoBitrateKbps)
			args = append(args,
				"-b:v", fmt.Sprintf("%.0fk", targetK),
				"-maxrate", fmt.Sprintf("%.0fk", maxK),
				"-bufsize", fmt.Sprintf("%.0fk", bufK),
			)
		} else {
			qv := int(math.Round(100.0 - float64(crf)*1.65))
			if qv < 20 {
				qv = 20
			}
			if qv > 82 {
				qv = 82
			}
			args = append(args, "-q:v", strconv.Itoa(qv))
		}

	case GPUNVENC:
		nvPreset := "p2"
		switch preset {
		case "fast":
			nvPreset = "p1"
		case "slow":
			nvPreset = "p5"
		}
		args = append(args, "-preset", nvPreset, "-multipass", "disabled", "-pix_fmt", "yuv420p", "-rc", "vbr")
		if videoBitrateKbps != nil {
			targetK, maxK, bufK := explicitRate(*videoBitrateKbps)
			args = append(args,
				"-b:v", fmt.Sprintf("%.0fk", targetK),
				"-maxrate", fmt.Sprintf("%.0fk", maxK),
				"-bufsize", fmt.Sprintf("%.0fk", bufK),
			)
		} else if maxVideoBitrateKbps != nil && *maxVideoBitrateKbps >= 64 {
			maxK := math.Max(64, *maxVideoBitrateKbps)
			bufK := math.Max(128, maxK*2)
			args = append(args,
				"-cq", strconv.Itoa(crf),
				"-b:v", "0",
				"-maxrate", fmt.Sprintf("%.0fk", maxK),
				"-bufsize", fmt.Sprintf("%.0fk", bufK),
			)
		} else {
			args = append(args, "-cq", strconv.Itoa(crf), "-b:v", "0")
		}

	case GPUQSV:
		qsvPreset := "veryfast"
		if preset == "slow" {
			qsvPreset = "medium"
		}
		args = append(args, "-preset", qsvPreset, "-pix_fmt", "nv12")
		if videoBitrateKbps != nil {
			targetK, maxK, bufK := explicitRate(*videoBitrateKbps)
			args = append(args,
				"-b:v", fmt.Sprintf("%.0fk", targetK),
				"-maxrate", fmt.Sprintf("%.0fk", maxK),
				"-bufsize", fmt.Sprintf("%.0fk", bufK),
			)
		} else if maxVideoBitrateKbps != nil && *maxVideoBitrateKbps >= 64 {
			targetK, maxK, bufK := cappedTarget(*maxVideoBitrateKbps)
			args = append(args,
				"-b:v", fmt.Sprintf("%.0fk", targetK),
				"-maxrate", fmt.Sprintf("%.0fk", maxK),
				"-bufsize", fmt.Sprintf("%.0fk", bufK),
			)
		} else {
			args = append(args, "-global_quality", strconv.Itoa(crf))
		}

	case GPUAMF:
		amfQual := "speed"
		if preset == "slow" {
			amfQual = "balanced"
		}
		args = append(args, "-quality", amfQual, "-pix_fmt", "yuv420p")
		if videoBitrateKbps != nil {
			targetK, maxK, bufK := explicitRate(*videoBitrateKbps)
			args = append(args,
				"-rc", "vbr_latency",
				"-b:v", fmt.Sprintf("%.0fk", targetK),
				"-maxrate", fmt.Sprintf("%.0fk", maxK),
				"-bufsize", fmt.Sprintf("%.0fk", bufK),
			)
		} else if maxVideoBitrateKbps != nil && *maxVideoBitrateKbps >= 64 {
			targetK, maxK, bufK := cappedTarget(*maxVideoBitrateKbps)
			args = append(args,
				"-rc", "vbr_latency",
				"-b:v", fmt.Sprintf("%.0fk", targetK),
				"-maxrate", fmt.Sprintf("%.0fk", maxK),
				"-bufsize", fmt.Sprintf("%.0fk", bufK),
			)
		} else {
			args = append(args, "-rc", "cqp", "-qp_i", strconv.Itoa(crf), "-qp_p", strconv.Itoa(crf))
		}

	case GPUMF:
		args = append(args, "-pix_fmt", "nv12")
		if videoBitrateKbps != nil {
			br := math.Max(64, *videoBitrateKbps)
			args = append(args, "-b:v", fmt.Sprintf("%.0fk", br))
		} else if maxVideoBitrateKbps != nil && *maxVideoBitrateKbps >= 64 {
			targetK, _, _ := cappedTarget(*maxVideoBitrateKbps)
			args = append(args, "-b:v", fmt.Sprintf("%.0fk", targetK))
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
