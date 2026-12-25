package media

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestQuickTimeAudioPolicy(t *testing.T) {
	for _, c := range []string{"pcm_s24le", "pcm_s16be", "pcm_f32le", "pcm_f64be", "pcm_mulaw"} {
		if !CanCopyAudioCodec(c, "mov") || CanCopyAudioCodec(c, "mp4") {
			t.Errorf("wrong MOV/MP4 policy for %s", c)
		}
	}
	for _, format := range []string{"mov", "mp4"} {
		info := VideoInfo{HasAudio: true, VideoCodec: "h264", AudioCodec: "apple_apac", AudioStreams: []AudioStreamInfo{{Codec: "apple_apac"}, {Codec: "flac", Channels: 2}}}
		seg := NewSegment(1, "clip", 1, 5)
		opts := ExportOptions{Info: info, Segment: seg, Format: format, IncludeAudio: true}
		args := strings.Join(buildLosslessCopyArgs(format, opts, false, 0), " ")
		if !strings.Contains(args, "-c:a:0 copy") || !strings.Contains(args, "-c:a:1 aac") {
			t.Errorf("%s mixed-track args: %s", format, args)
		}
		if CanSmartCut(info, seg, opts) {
			t.Errorf("%s must not splice AAC head and FLAC body", format)
		}
	}
}

func TestQuickTimeEditExport(t *testing.T) {
	ffmpeg, e := Resolve("ffmpeg")
	if e != nil {
		t.Skip(e)
	}
	ffprobe, e := Resolve("ffprobe")
	if e != nil {
		t.Skip(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	run := func(t *testing.T, bin string, args ...string) []byte {
		t.Helper()
		out, e := exec.CommandContext(ctx, bin, args...).CombinedOutput()
		if e != nil {
			t.Fatalf("%s: %v\n%s", filepath.Base(bin), e, out)
		}
		return out
	}
	for _, kind := range []string{"pcm-22.2", "aac-plus-apac", "pcm-stereo"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "源 剪辑.mov")
			layout := "stereo"
			if kind == "pcm-22.2" {
				layout = "22.2"
			}
			args := []string{"-v", "error", "-f", "lavfi", "-i", "color=s=64x64:r=24", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=" + layout, "-t", "1", "-map", "0:v", "-map", "1:a", "-c:v", "libx264", "-threads:v", "1", "-g", "6", "-c:a", "pcm_s24le"}
			if kind == "aac-plus-apac" {
				args = append(args, "-map", "1:a", "-c:a:0", "aac", "-c:a:1", "pcm_s16le")
			}
			run(t, ffmpeg, append(args, src)...)
			if kind == "aac-plus-apac" {
				// Opaque synthetic packets, not encoded spatial sound: tests remuxing only.
				b, e := os.ReadFile(src)
				if e != nil {
					t.Fatal(e)
				}
				i := bytes.LastIndex(b, []byte("stsd"))
				if i < 0 || i+20 > len(b) || string(b[i+16:i+20]) != "sowt" {
					t.Fatal("unexpected QuickTime descriptor")
				}
				copy(b[i+16:i+20], "apac")
				if e := os.WriteFile(src, b, 0600); e != nil {
					t.Fatal(e)
				}
			}
			info, e := Probe(ctx, src)
			if e != nil {
				t.Fatal(e)
			}
			if kind == "aac-plus-apac" && (len(info.AudioStreams) != 2 || info.AudioStreams[1].Codec != "apple_apac") {
				t.Skip("installed ffprobe does not identify APAC; use bundled runtime")
			}
			fmts := []string{"mov"}
			if kind != "pcm-22.2" {
				fmts = append(fmts, "mp4")
			}
			for _, fmt := range fmts {
				for _, mode := range []string{"fast", "precise"} {
					t.Run(fmt+"/"+mode, func(t *testing.T) {
						dst := filepath.Join(dir, mode+"."+fmt)
						fast := mode == "fast"
						seg := NewSegment(1, "clip", 0.25, 0.75)
						plan := BuildEditExportPlan(info, seg, fmt, "均衡", RotationModeAuto, fast, false, GPUInfo{})
						opts := ExportOptions{Input: src, Destination: dst, Info: info, Segment: seg, Quality: plan.Quality, Format: fmt, IncludeAudio: true, CopyAudio: plan.CopyAudio, FastCopy: fast, RotationMode: RotationModeAuto}
						if !fast {
							opts.Encoder = plan.Encoder
							opts.MaxVideoBitrateKbps = plan.MaxVideoBitrateKbps
						}
						if e := Export(ctx, opts); e != nil {
							t.Fatal(e)
						}
						got, e := Probe(ctx, dst)
						if e != nil {
							t.Fatal(e)
						}
						if got.Duration < 0.4 || got.Duration > 0.9 || len(got.AudioStreams) != len(info.AudioStreams) {
							t.Fatalf("unexpected duration/tracks %f/%v", got.Duration, got.AudioStreams)
						}
						for i, st := range got.AudioStreams {
							want := info.AudioStreams[i].Codec
							if kind == "pcm-stereo" && fmt == "mp4" {
								want = "aac"
							}
							if st.Codec != want || st.Channels != info.AudioStreams[i].Channels {
								t.Fatalf("track %d: got %s/%d want %s/%d", i, st.Codec, st.Channels, want, info.AudioStreams[i].Channels)
							}
						}
						run(t, ffmpeg, "-v", "error", "-xerror", "-i", dst, "-map", "0:v:0", "-f", "null", "-")
						if kind == "aac-plus-apac" {
							// Packet side data such as Skip Samples can follow the CSV hash.
							hashPattern := regexp.MustCompile(`SHA256:[0-9a-f]{64}`)
							hashes := func(path string) []string {
								return hashPattern.FindAllString(string(run(t, ffprobe, "-v", "error", "-select_streams", "a:1", "-show_packets", "-show_entries", "packet=data_hash", "-show_data_hash", "sha256", "-of", "csv=p=0", path)), -1)
							}
							original, exported := hashes(src), hashes(dst)
							if len(exported) == 0 {
								t.Fatal("empty spatial track")
							}
							for _, h := range exported {
								if !slices.Contains(original, h) {
									t.Fatalf("changed APAC packet: %s", h)
								}
							}
						}
					})
				}
			}
		})
	}
}
