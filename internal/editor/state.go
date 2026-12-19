package editor

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"github.com/mcxen/AcayCut/internal/media"
)

type Mode string

const (
	ModeEdit     Mode = "edit"
	ModeCrop     Mode = "crop"
	ModeCompress Mode = "compress"
	ModeSlim     Mode = "slim"
)

type FilmFrame struct {
	At  float64
	Bmp *ui.Bitmap
}

type CompressionSettings struct {
	Quality        int
	VideoBitrate   *float64
	MaxEdge        int
	MaxFPS         float64
	AudioBitrate   int
	Encoder        string
	Preset         string
	IncludeAudio   bool
	Format         string
	EstimatedBytes *int64
}

type AppState struct {
	win *mygo.Window
	ctx *ui.Context

	Mode            *ui.Signal[Mode]
	InputPath       *ui.Signal[string]
	OutputDirectory *ui.Signal[string]
	VideoInfo       *ui.Signal[*media.VideoInfo]
	StatusText      *ui.Signal[string]
	FileDragOver    *ui.Signal[bool]

	NativePlayer    *ui.Signal[*ui.VideoPlayer]
	UseNativePlayer *ui.Signal[bool]
	FallbackFrame   *ui.Signal[*ui.Bitmap]
	Filmstrip       *ui.Signal[[]FilmFrame]
	StartThumb      *ui.Signal[*ui.Bitmap]
	EndThumb        *ui.Signal[*ui.Bitmap]
	Playhead        *ui.Signal[float64]
	IsPlaying       *ui.Signal[bool]
	LoopSegment     *ui.Signal[bool]
	Muted           *ui.Signal[bool]

	TimelineZoom   *ui.Signal[float64]
	TimelineScroll *ui.Signal[float64]
	CropAspectIdx  *ui.Signal[int]
	CropVersion    *ui.Signal[int]

	Segments       *ui.Signal[[]media.ClipSegment]
	SelectedID     *ui.Signal[int]
	nextSegmentID  int
	syncingInputs  bool
	StartTimeInput *ui.Signal[string]
	EndTimeInput   *ui.Signal[string]
	SpeedInput     *ui.Signal[string]
	RotationInput  *ui.Signal[string]
	FadeInInput    *ui.Signal[string]
	FadeOutInput   *ui.Signal[string]
	MirrorInput    *ui.Signal[bool]
	VolumeInput    *ui.Signal[float64]

	SplitMode    *ui.Signal[string]
	SplitValue   *ui.Signal[string]
	SplitPreview *ui.Signal[string]
	PendingSplit *ui.Signal[[]media.TimeRange]

	ExportMode    *ui.Signal[string]
	ExportFormat  *ui.Signal[string]
	ExportQuality *ui.Signal[string]

	CompMode      *ui.Signal[string]
	CompValue     *ui.Signal[string]
	CompCodec     *ui.Signal[string]
	CompMaxEdge   *ui.Signal[string]
	CompMaxFPS    *ui.Signal[string]
	CompAudioRate *ui.Signal[string]
	CompFormat    *ui.Signal[string]
	CompKeepAudio *ui.Signal[bool]
	CompEstimate  *ui.Signal[string]
	CompStatus    *ui.Signal[string]

	SlimProfile  *ui.Signal[string]
	SlimCodec    *ui.Signal[string]
	SlimFormat   *ui.Signal[string]
	SlimAnalysis *ui.Signal[string]
	SlimStatus   *ui.Signal[string]
	SlimPlan     *ui.Signal[*media.SlimmingPlan]
	SlimRunning  *ui.Signal[bool]
	SlimProgress *ui.Signal[float64]

	ExportRunning  *ui.Signal[bool]
	ExportProgress *ui.Signal[float64]

	mu              sync.Mutex
	loadCancel      context.CancelFunc
	frameCancel     context.CancelFunc
	filmstripCancel context.CancelFunc
	thumbCancel     context.CancelFunc
	playCancel      context.CancelFunc
	exportCancel    context.CancelFunc
	slimCancel      context.CancelFunc
	tickCancel      func()
}

func NewAppState(win *mygo.Window) *AppState {
	a := &AppState{
		win:             win,
		Mode:            ui.NewSignal(ModeEdit),
		InputPath:       ui.NewSignal(""),
		OutputDirectory: ui.NewSignal(""),
		VideoInfo:       ui.NewSignalFunc[*media.VideoInfo](nil, nil),
		StatusText:      ui.NewSignal(""),
		FileDragOver:    ui.NewSignal(false),

		NativePlayer:    ui.NewSignalFunc[*ui.VideoPlayer](nil, nil),
		UseNativePlayer: ui.NewSignal(false),
		FallbackFrame:   ui.NewSignalFunc[*ui.Bitmap](nil, nil),
		Filmstrip:       ui.NewSignalFunc([]FilmFrame(nil), nil),
		StartThumb:      ui.NewSignalFunc[*ui.Bitmap](nil, nil),
		EndThumb:        ui.NewSignalFunc[*ui.Bitmap](nil, nil),
		Playhead:        ui.NewSignal(0.0),
		IsPlaying:       ui.NewSignal(false),
		LoopSegment:     ui.NewSignal(false),
		Muted:           ui.NewSignal(false),

		TimelineZoom:   ui.NewSignal(1.0),
		TimelineScroll: ui.NewSignal(0.0),
		CropAspectIdx:  ui.NewSignal(0),
		CropVersion:    ui.NewSignal(0),

		Segments:       ui.NewSignalFunc([]media.ClipSegment(nil), nil),
		SelectedID:     ui.NewSignal(0),
		StartTimeInput: ui.NewSignal("00:00:00.000"),
		EndTimeInput:   ui.NewSignal("00:00:00.000"),
		SpeedInput:     ui.NewSignal("1×"),
		RotationInput:  ui.NewSignal("保持原方向"),
		FadeInInput:    ui.NewSignal("0"),
		FadeOutInput:   ui.NewSignal("0"),
		MirrorInput:    ui.NewSignal(false),
		VolumeInput:    ui.NewSignal(1.0),

		SplitMode:    ui.NewSignal("按段数等分"),
		SplitValue:   ui.NewSignal("3"),
		SplitPreview: ui.NewSignal(""),
		PendingSplit: ui.NewSignalFunc([]media.TimeRange(nil), nil),

		ExportMode:    ui.NewSignal("快速复制"),
		ExportFormat:  ui.NewSignal("MP4"),
		ExportQuality: ui.NewSignal("均衡"),

		CompMode:      ui.NewSignal("自动档 · 均衡"),
		CompValue:     ui.NewSignal(""),
		CompCodec:     ui.NewSignal("H.264"),
		CompMaxEdge:   ui.NewSignal("保持原尺寸"),
		CompMaxFPS:    ui.NewSignal("保持源帧率"),
		CompAudioRate: ui.NewSignal("128 kbps"),
		CompFormat:    ui.NewSignal("MP4"),
		CompKeepAudio: ui.NewSignal(true),
		CompEstimate:  ui.NewSignal(""),
		CompStatus:    ui.NewSignal(""),

		SlimProfile:  ui.NewSignal("均衡"),
		SlimCodec:    ui.NewSignal("HEVC / H.265"),
		SlimFormat:   ui.NewSignal("MP4"),
		SlimAnalysis: ui.NewSignal(""),
		SlimStatus:   ui.NewSignal(""),
		SlimPlan:     ui.NewSignalFunc[*media.SlimmingPlan](nil, nil),
		SlimRunning:  ui.NewSignal(false),
		SlimProgress: ui.NewSignal(0.0),

		ExportRunning:  ui.NewSignal(false),
		ExportProgress: ui.NewSignal(0.0),
	}
	return a
}

func (a *AppState) AttachContext(c *ui.Context) {
	a.ctx = c
	ui.OnCleanup(a.Dispose)

	ui.Watch(func() error {
		p := a.NativePlayer.Get()
		if p == nil {
			return nil
		}
		return p.Err()
	}, func(err, _ error) {
		if err != nil && a.UseNativePlayer.Peek() {
			a.UseNativePlayer.Set(false)
			a.StatusText.Set("当前视频格式已自动切换为 FFmpeg 帧预览模式。")
			a.Seek(a.Playhead.Peek())
		}
	})
}

func (a *AppState) Dispose() {
	a.stopAllWorkers()
	if p := a.NativePlayer.Peek(); p != nil {
		p.Close()
		a.NativePlayer.Set(nil)
	}
}

func (a *AppState) stopAllWorkers() {
	a.StopPlayback()
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, fn := range []*context.CancelFunc{
		&a.loadCancel, &a.frameCancel, &a.filmstripCancel, &a.thumbCancel, &a.exportCancel, &a.slimCancel,
	} {
		if *fn != nil {
			(*fn)()
			*fn = nil
		}
	}
}

func (a *AppState) post(fn func()) {
	if a.ctx != nil {
		a.ctx.Post(fn)
		return
	}
	if a.win != nil {
		a.win.Update(fn)
	}
}

func (a *AppState) OpenVideoDialog() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  "选择视频",
			Filters: []mygo.FileFilter{
				{Name: "视频文件", Extensions: []string{"mp4", "mov", "mkv", "avi", "webm", "m4v", "ts", "mts", "m2ts", "mpg", "mpeg"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() { a.LoadVideo(paths[0]) })
	}()
}

func (a *AppState) ChooseOutputDialog() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            a.win,
			Title:             "选择导出位置",
			Directory:         true,
			CreateDirectories: true,
			DefaultPath:       a.OutputDirectory.Peek(),
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() { a.OutputDirectory.Set(paths[0]) })
	}()
}

func (a *AppState) LoadVideo(path string) {
	if path == "" {
		return
	}
	a.StopPlayback()
	a.cancelField(&a.loadCancel)
	a.cancelField(&a.frameCancel)
	a.cancelField(&a.filmstripCancel)
	a.cancelField(&a.thumbCancel)

	if old := a.NativePlayer.Peek(); old != nil {
		old.Close()
		a.NativePlayer.Set(nil)
	}
	a.UseNativePlayer.Set(false)
	a.FallbackFrame.Set(nil)
	a.Filmstrip.Set(nil)
	a.StartThumb.Set(nil)
	a.EndThumb.Set(nil)
	a.InputPath.Set(path)
	a.VideoInfo.Set(nil)
	a.Segments.Set(nil)
	a.SelectedID.Set(0)
	a.PendingSplit.Set(nil)
	a.SplitPreview.Set("")
	a.SlimPlan.Set(nil)
	a.TimelineZoom.Set(1.0)
	a.TimelineScroll.Set(0.0)
	a.StatusText.Set("正在读取视频信息…")

	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.loadCancel, cancel)

	go func() {
		info, err := media.Probe(ctx, path)
		if ctx.Err() != nil {
			return
		}
		a.post(func() {
			if err != nil {
				a.StatusText.Set(err.Error())
				return
			}
			infoCopy := info
			a.VideoInfo.Set(&infoCopy)
			a.nextSegmentID = 1
			seg := media.NewSegment(a.nextSegmentID, "片段 1", 0, info.Duration)
			a.Segments.Set([]media.ClipSegment{seg})
			a.SelectedID.Set(seg.ID)
			a.syncControlsFromSegment(seg)
			a.Playhead.Set(0)

			ext := strings.ToLower(filepath.Ext(path))
			switch ext {
			case ".mov":
				a.ExportFormat.Set("MOV")
			case ".mkv":
				a.ExportFormat.Set("MKV")
			default:
				a.ExportFormat.Set("MP4")
			}
			if a.OutputDirectory.Peek() == "" {
				a.OutputDirectory.Set(filepath.Dir(path))
			}

			if p, openErr := video.Open(path); openErr == nil && p != nil {
				p.Pause()
				p.Seek(0)
				p.SetMuted(a.Muted.Peek())
				p.SetVolume(math.Min(1, seg.Volume))
				p.SetRate(seg.Speed)
				a.NativePlayer.Set(p)
				a.UseNativePlayer.Set(true)
			}

			a.UpdateCompressionEstimate()
			a.extractSingleFrame(0)
			a.loadFilmstripAsync(path, info.Duration)
			a.refreshStartEndThumbs(seg.Start, seg.End)
			a.StatusText.Set("")
		})
	}()
}

func (a *AppState) SelectedSegment() (media.ClipSegment, int, bool) {
	segs := a.Segments.Peek()
	id := a.SelectedID.Peek()
	for i, seg := range segs {
		if seg.ID == id {
			return seg, i, true
		}
	}
	if len(segs) > 0 {
		return segs[0], 0, true
	}
	return media.ClipSegment{}, -1, false
}

func (a *AppState) SelectedSegmentTracked() (media.ClipSegment, int, bool) {
	segs := a.Segments.Get()
	id := a.SelectedID.Get()
	for i, seg := range segs {
		if seg.ID == id {
			return seg, i, true
		}
	}
	if len(segs) > 0 {
		return segs[0], 0, true
	}
	return media.ClipSegment{}, -1, false
}

func (a *AppState) SelectSegment(id int) {
	segs := a.Segments.Peek()
	for _, seg := range segs {
		if seg.ID == id {
			a.StopPlayback()
			a.SelectedID.Set(id)
			a.syncControlsFromSegment(seg)
			a.Seek(seg.Start)
			a.refreshStartEndThumbs(seg.Start, seg.End)
			a.CropVersion.Update(func(v int) int { return v + 1 })
			return
		}
	}
}

func (a *AppState) updateSelectedSegment(mutate func(*media.ClipSegment)) {
	id := a.SelectedID.Peek()
	segs := a.Segments.Peek()
	if len(segs) == 0 {
		return
	}
	next := make([]media.ClipSegment, len(segs))
	copy(next, segs)
	changed := false
	var updated media.ClipSegment
	for i := range next {
		if next[i].ID == id {
			mutate(&next[i])
			updated = next[i]
			changed = true
			break
		}
	}
	if !changed {
		return
	}
	a.Segments.Set(next)
	if p := a.NativePlayer.Peek(); p != nil {
		p.SetRate(updated.Speed)
		p.SetVolume(math.Min(1, updated.Volume))
	}
}

func (a *AppState) syncControlsFromSegment(seg media.ClipSegment) {
	a.syncingInputs = true
	defer func() { a.syncingInputs = false }()
	a.StartTimeInput.Set(media.FormatTime(seg.Start))
	a.EndTimeInput.Set(media.FormatTime(seg.End))
	a.SpeedInput.Set(speedLabel(seg.Speed))
	a.RotationInput.Set(rotationLabel(seg.Rotation))
	a.FadeInInput.Set(formatShortNum(seg.FadeIn))
	a.FadeOutInput.Set(formatShortNum(seg.FadeOut))
	a.MirrorInput.Set(seg.Mirror)
	a.VolumeInput.Set(seg.Volume)
}

func (a *AppState) SetMode(m Mode) {
	if a.Mode.Peek() == m {
		return
	}
	if m == ModeCrop || m == ModeCompress || m == ModeSlim {
		a.StopPlayback()
	}
	a.Mode.Set(m)
	if m == ModeCompress {
		a.UpdateCompressionEstimate()
	}
	if m == ModeCrop {
		a.CropVersion.Update(func(v int) int { return v + 1 })
	}
}

func (a *AppState) Seek(seconds float64) {
	info := a.VideoInfo.Peek()
	if info == nil {
		return
	}
	if seconds < 0 {
		seconds = 0
	}
	if seconds > info.Duration {
		seconds = info.Duration
	}
	a.Playhead.Set(seconds)
	if a.UseNativePlayer.Peek() {
		if p := a.NativePlayer.Peek(); p != nil {
			p.Seek(time.Duration(seconds * float64(time.Second)))
			return
		}
	}
	a.extractSingleFrame(seconds)
}

func (a *AppState) extractSingleFrame(seconds float64) {
	path := a.InputPath.Peek()
	if path == "" {
		return
	}
	a.cancelField(&a.frameCancel)
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.frameCancel, cancel)

	go func() {
		jpegBytes, err := media.ExtractPreviewJPEG(ctx, path, seconds, 1280, 720)
		if err != nil || ctx.Err() != nil || len(jpegBytes) == 0 {
			return
		}
		bmp, err := ui.DecodeBitmap(jpegBytes)
		if err != nil || ctx.Err() != nil {
			return
		}
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			a.FallbackFrame.Set(bmp)
		})
	}()
}

func (a *AppState) TogglePlayback() {
	if a.IsPlaying.Peek() {
		a.StopPlayback()
		return
	}
	a.PlayFromCurrent()
}

func (a *AppState) PlaySegmentFromStart() {
	seg, _, ok := a.SelectedSegment()
	if !ok {
		return
	}
	a.StopPlayback()
	a.Seek(seg.Start)
	a.PlayFromCurrent()
}

func (a *AppState) PlayFromCurrent() {
	info := a.VideoInfo.Peek()
	seg, _, ok := a.SelectedSegment()
	if info == nil || !ok {
		return
	}
	pos := a.Playhead.Peek()
	if pos < seg.Start || pos >= seg.End-0.02 {
		pos = seg.Start
		a.Playhead.Set(pos)
	}
	a.IsPlaying.Set(true)

	if a.UseNativePlayer.Peek() {
		if p := a.NativePlayer.Peek(); p != nil {
			p.SetRate(seg.Speed)
			p.SetVolume(math.Min(1, seg.Volume))
			p.SetMuted(a.Muted.Peek())
			p.Seek(time.Duration(pos * float64(time.Second)))
			p.Play()
			a.startNativePlaybackClock()
			return
		}
	}

	a.cancelField(&a.playCancel)
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.playCancel, cancel)
	path := a.InputPath.Peek()
	speed := seg.Speed
	startPos := pos
	endPos := seg.End

	go func() {
		cur := startPos
		frameStep := speed / 15.0
		interval := time.Second / 15
		err := media.StreamPreviewFrames(ctx, path, startPos, math.Max(0.04, endPos-startPos), speed, func(jpegBytes []byte) bool {
			if ctx.Err() != nil {
				return false
			}
			bmp, decErr := ui.DecodeBitmap(jpegBytes)
			if decErr == nil {
				nextPos := math.Min(endPos, cur+frameStep)
				cur = nextPos
				a.post(func() {
					if !a.IsPlaying.Peek() {
						return
					}
					a.FallbackFrame.Set(bmp)
					a.Playhead.Set(nextPos)
				})
			}
			select {
			case <-ctx.Done():
				return false
			case <-time.After(interval):
				return true
			}
		})
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil && !errors.Is(err, context.Canceled) {
				a.StatusText.Set(err.Error())
			}
			if a.LoopSegment.Peek() && a.IsPlaying.Peek() {
				a.Playhead.Set(seg.Start)
				a.IsPlaying.Set(false)
				a.PlayFromCurrent()
				return
			}
			a.IsPlaying.Set(false)
		})
	}()
}

func (a *AppState) startNativePlaybackClock() {
	if a.tickCancel != nil {
		a.tickCancel()
		a.tickCancel = nil
	}
	if a.ctx == nil {
		return
	}
	var schedule func()
	schedule = func() {
		a.tickCancel = a.ctx.After(33*time.Millisecond, func() {
			if !a.IsPlaying.Peek() {
				return
			}
			p := a.NativePlayer.Peek()
			seg, _, ok := a.SelectedSegment()
			if p == nil || !ok {
				a.StopPlayback()
				return
			}
			pos := p.Position().Seconds()
			if pos >= seg.End-0.01 || p.Ended() {
				if a.LoopSegment.Peek() {
					p.Seek(time.Duration(seg.Start * float64(time.Second)))
					p.Play()
					a.Playhead.Set(seg.Start)
					schedule()
					return
				}
				p.Pause()
				a.Playhead.Set(seg.End)
				a.IsPlaying.Set(false)
				return
			}
			a.Playhead.Set(pos)
			schedule()
		})
	}
	schedule()
}

func (a *AppState) StopPlayback() {
	if a.tickCancel != nil {
		a.tickCancel()
		a.tickCancel = nil
	}
	a.cancelField(&a.playCancel)
	if p := a.NativePlayer.Peek(); p != nil {
		p.Pause()
	}
	a.IsPlaying.Set(false)
}

func (a *AppState) ToggleMute() {
	next := !a.Muted.Peek()
	a.Muted.Set(next)
	if p := a.NativePlayer.Peek(); p != nil {
		p.SetMuted(next)
	}
}

func (a *AppState) StepFrame(next bool) {
	info := a.VideoInfo.Peek()
	path := a.InputPath.Peek()
	if info == nil || path == "" {
		return
	}
	a.StopPlayback()
	cur := a.Playhead.Peek()
	fps := info.FrameRate
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		target, _ := media.FindAdjacentFrame(ctx, path, cur, next, fps)
		a.post(func() { a.Seek(target) })
	}()
}

func (a *AppState) NudgeSegmentBoundary(isStart bool, deltaFrames int) {
	info := a.VideoInfo.Peek()
	seg, _, ok := a.SelectedSegment()
	if info == nil || !ok {
		return
	}
	step := float64(deltaFrames) / math.Max(1, info.FrameRate)
	start, end := seg.Start, seg.End
	if isStart {
		start = clampF(start+step, 0, end-0.04)
	} else {
		end = clampF(end+step, start+0.04, info.Duration)
	}
	a.SetSegmentRange(seg.ID, start, end)
	if isStart {
		a.Seek(start)
	} else {
		a.Seek(end)
	}
}

func (a *AppState) SetSegmentStartAtPlayhead() {
	seg, _, ok := a.SelectedSegment()
	if !ok {
		return
	}
	ph := a.Playhead.Peek()
	if ph >= seg.End-0.04 {
		return
	}
	a.SetSegmentRange(seg.ID, ph, seg.End)
}

func (a *AppState) SetSegmentEndAtPlayhead() {
	seg, _, ok := a.SelectedSegment()
	if !ok {
		return
	}
	ph := a.Playhead.Peek()
	if ph <= seg.Start+0.04 {
		return
	}
	a.SetSegmentRange(seg.ID, seg.Start, ph)
}

func (a *AppState) SetSegmentRange(id int, start, end float64) {
	info := a.VideoInfo.Peek()
	if info == nil || end-start < 0.04 {
		return
	}
	start = clampF(start, 0, info.Duration-0.04)
	end = clampF(end, start+0.04, info.Duration)
	segs := a.Segments.Peek()
	next := make([]media.ClipSegment, len(segs))
	copy(next, segs)
	for i := range next {
		if next[i].ID == id {
			next[i].Start = start
			next[i].End = end
			a.Segments.Set(next)
			if id == a.SelectedID.Peek() {
				a.syncingInputs = true
				a.StartTimeInput.Set(media.FormatTime(start))
				a.EndTimeInput.Set(media.FormatTime(end))
				a.syncingInputs = false
				a.refreshStartEndThumbs(start, end)
			}
			return
		}
	}
}

func (a *AppState) ApplyStartEndInputs() {
	if a.syncingInputs {
		return
	}
	info := a.VideoInfo.Peek()
	seg, _, ok := a.SelectedSegment()
	if info == nil || !ok {
		return
	}
	st, ok1 := media.ParseTime(a.StartTimeInput.Peek())
	en, ok2 := media.ParseTime(a.EndTimeInput.Peek())
	if !ok1 || !ok2 || st < 0 || en > info.Duration || en-st < 0.04 {
		return
	}
	a.SetSegmentRange(seg.ID, st, en)
}

func (a *AppState) ApplySegmentSettings() {
	if a.syncingInputs {
		return
	}
	sp := parseSpeedLabel(a.SpeedInput.Peek())
	rot := parseRotationLabel(a.RotationInput.Peek())
	mirror := a.MirrorInput.Peek()
	vol := clampF(a.VolumeInput.Peek(), 0, 2)
	fadeIn, _ := strconv.ParseFloat(strings.TrimSpace(a.FadeInInput.Peek()), 64)
	fadeOut, _ := strconv.ParseFloat(strings.TrimSpace(a.FadeOutInput.Peek()), 64)
	if fadeIn < 0 || math.IsNaN(fadeIn) {
		fadeIn = 0
	}
	if fadeOut < 0 || math.IsNaN(fadeOut) {
		fadeOut = 0
	}
	a.updateSelectedSegment(func(seg *media.ClipSegment) {
		seg.Speed = sp
		seg.Rotation = rot
		seg.Mirror = mirror
		seg.Volume = vol
		seg.FadeIn = fadeIn
		seg.FadeOut = fadeOut
	})
}

func (a *AppState) SetSelectedCrop(crop media.CropRect) {
	crop = crop.Clamp()
	a.updateSelectedSegment(func(seg *media.ClipSegment) {
		seg.Crop = crop
	})
	a.CropVersion.Update(func(v int) int { return v + 1 })
}

func (a *AppState) ResetCrop() {
	a.CropAspectIdx.Set(0)
	a.SetSelectedCrop(media.FullCrop())
	a.StatusText.Set("已重置当前片段裁剪选区。")
}

func (a *AppState) AspectRatioValue() float64 {
	idx := a.CropAspectIdx.Peek()
	info := a.VideoInfo.Peek()
	switch idx {
	case 1:
		if info != nil && info.Height > 0 {
			return float64(info.Width) * info.SampleAspectRatio / float64(info.Height)
		}
		return 0
	case 2:
		return 16.0 / 9.0
	case 3:
		return 4.0 / 3.0
	case 4:
		return 1.0
	case 5:
		return 9.0 / 16.0
	default:
		return 0
	}
}

func (a *AppState) ApplyAspectPreset(idx int) {
	a.CropAspectIdx.Set(idx)
	info := a.VideoInfo.Peek()
	if info == nil || idx == 0 {
		a.CropVersion.Update(func(v int) int { return v + 1 })
		return
	}
	target := a.AspectRatioValue()
	if target <= 0 {
		return
	}
	srcAspect := float64(info.Width) * info.SampleAspectRatio / float64(info.Height)
	var w, h float64
	if target > srcAspect {
		w = 1.0
		h = srcAspect / target
	} else {
		h = 1.0
		w = target / srcAspect
	}
	if idx == 1 {
		a.SetSelectedCrop(media.FullCrop())
		return
	}
	x := (1.0 - w) / 2.0
	y := (1.0 - h) / 2.0
	a.SetSelectedCrop(media.CropRect{X: x, Y: y, W: w, H: h})
}

func (a *AppState) AddSegment() {
	info := a.VideoInfo.Peek()
	segs := a.Segments.Peek()
	if info == nil || len(segs) >= 100 {
		return
	}
	start := clampF(a.Playhead.Peek(), 0, math.Max(0, info.Duration-0.04))
	a.nextSegmentID++
	seg := media.NewSegment(a.nextSegmentID, fmt.Sprintf("片段 %d", len(segs)+1), start, info.Duration)
	insertAt := len(segs)
	if _, idx, ok := a.SelectedSegment(); ok {
		insertAt = idx + 1
	}
	next := make([]media.ClipSegment, 0, len(segs)+1)
	next = append(next, segs[:insertAt]...)
	next = append(next, seg)
	next = append(next, segs[insertAt:]...)
	a.Segments.Set(next)
	a.SelectSegment(seg.ID)
}

func (a *AppState) DuplicateSegment() {
	seg, idx, ok := a.SelectedSegment()
	segs := a.Segments.Peek()
	if !ok || len(segs) >= 100 {
		return
	}
	a.nextSegmentID++
	cp := seg.Clone(a.nextSegmentID, seg.Start, seg.End, fmt.Sprintf("片段 %d", len(segs)+1))
	next := make([]media.ClipSegment, 0, len(segs)+1)
	next = append(next, segs[:idx+1]...)
	next = append(next, cp)
	next = append(next, segs[idx+1:]...)
	a.Segments.Set(next)
	a.SelectSegment(cp.ID)
}

func (a *AppState) SplitAtPlayhead() {
	seg, _, ok := a.SelectedSegment()
	segs := a.Segments.Peek()
	ph := a.Playhead.Peek()
	if !ok || len(segs) >= 100 || ph <= seg.Start+0.04 || ph >= seg.End-0.04 {
		a.StatusText.Set("请先将播放头移动到当前片段的起点和终点之间再分割。")
		return
	}
	a.applySplitRanges([]media.TimeRange{
		{Start: seg.Start, End: ph},
		{Start: ph, End: seg.End},
	})
}

func (a *AppState) RemoveSelectedSegment() {
	_, idx, ok := a.SelectedSegment()
	segs := a.Segments.Peek()
	if !ok || len(segs) <= 1 {
		return
	}
	next := make([]media.ClipSegment, 0, len(segs)-1)
	next = append(next, segs[:idx]...)
	next = append(next, segs[idx+1:]...)
	a.Segments.Set(next)
	pickIdx := idx
	if pickIdx >= len(next) {
		pickIdx = len(next) - 1
	}
	a.SelectSegment(next[pickIdx].ID)
}

func (a *AppState) MoveSelectedSegment(delta int) {
	_, idx, ok := a.SelectedSegment()
	segs := a.Segments.Peek()
	target := idx + delta
	if !ok || target < 0 || target >= len(segs) {
		return
	}
	next := make([]media.ClipSegment, len(segs))
	copy(next, segs)
	next[idx], next[target] = next[target], next[idx]
	a.Segments.Set(next)
}

func (a *AppState) PreviewSplit() {
	seg, _, ok := a.SelectedSegment()
	if !ok {
		return
	}
	modeIdx := 0
	switch a.SplitMode.Peek() {
	case "按每段时长":
		modeIdx = 1
	case "按时间点":
		modeIdx = 2
	}
	ranges, err := media.BuildSplitRanges(seg, modeIdx, a.SplitValue.Peek())
	if err != nil {
		a.PendingSplit.Set(nil)
		a.SplitPreview.Set(err.Error())
		return
	}
	if len(a.Segments.Peek())+len(ranges)-1 > 100 {
		a.PendingSplit.Set(nil)
		a.SplitPreview.Set("分割后最多允许 100 段。")
		return
	}
	var lines []string
	for i, r := range ranges {
		outDur := (r.End - r.Start) / math.Max(0.25, seg.Speed)
		lines = append(lines, fmt.Sprintf("%d. %s – %s · %s", i+1, media.FormatShortTime(r.Start), media.FormatShortTime(r.End), media.FormatShortTime(outDur)))
	}
	a.PendingSplit.Set(ranges)
	a.SplitPreview.Set(strings.Join(lines, "\n"))
}

func (a *AppState) ApplySplit() {
	ranges := a.PendingSplit.Peek()
	if len(ranges) < 2 {
		return
	}
	a.applySplitRanges(ranges)
	a.PendingSplit.Set(nil)
	a.SplitPreview.Set("")
}

func (a *AppState) applySplitRanges(ranges []media.TimeRange) {
	seg, idx, ok := a.SelectedSegment()
	segs := a.Segments.Peek()
	if !ok || len(ranges) < 2 {
		return
	}
	additions := make([]media.ClipSegment, 0, len(ranges))
	for i, r := range ranges {
		a.nextSegmentID++
		additions = append(additions, seg.Clone(a.nextSegmentID, r.Start, r.End, fmt.Sprintf("片段 %d", len(segs)-1+i+1)))
	}
	next := make([]media.ClipSegment, 0, len(segs)-1+len(additions))
	next = append(next, segs[:idx]...)
	next = append(next, additions...)
	next = append(next, segs[idx+1:]...)
	a.Segments.Set(next)
	a.SelectSegment(additions[0].ID)
}

func (a *AppState) loadFilmstripAsync(path string, duration float64) {
	a.cancelField(&a.filmstripCancel)
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.filmstripCancel, cancel)

	go func() {
		const targetFrames = 18
		if reader, err := video.NewReader(path, video.ReaderOptions{MaxWidth: 220}); err == nil {
			defer reader.Close()
			var yuvs []struct {
				at  float64
				img *ui.YUVImage
			}
			step := duration / float64(targetFrames)
			for i := 0; i < targetFrames; i++ {
				if ctx.Err() != nil {
					return
				}
				t := (float64(i) + 0.5) * step
				if t >= duration {
					t = math.Max(0, duration-0.05)
				}
				img, _, fErr := reader.Frame(time.Duration(t * float64(time.Second)))
				if fErr != nil || img == nil {
					break
				}
				yuvs = append(yuvs, struct {
					at  float64
					img *ui.YUVImage
				}{at: t, img: img})
			}
			if len(yuvs) >= 2 && ctx.Err() == nil {
				a.post(func() {
					if ctx.Err() != nil {
						return
					}
					frames := make([]FilmFrame, 0, len(yuvs))
					for _, item := range yuvs {
						bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
						bmp.UpdateYUV(item.img)
						frames = append(frames, FilmFrame{At: item.at, Bmp: bmp})
					}
					a.Filmstrip.Set(frames)
				})
				return
			}
		}

		jpegs, err := media.ExtractFilmstripJPEGs(ctx, path, duration, targetFrames)
		if err != nil || ctx.Err() != nil || len(jpegs) == 0 {
			return
		}
		var frames []FilmFrame
		for i, raw := range jpegs {
			if ctx.Err() != nil {
				return
			}
			bmp, decErr := ui.DecodeBitmap(raw)
			if decErr != nil {
				continue
			}
			at := (float64(i) + 0.5) * duration / float64(len(jpegs))
			frames = append(frames, FilmFrame{At: at, Bmp: bmp})
		}
		if len(frames) > 0 && ctx.Err() == nil {
			a.post(func() {
				if ctx.Err() != nil {
					return
				}
				a.Filmstrip.Set(frames)
			})
		}
	}()
}

func (a *AppState) refreshStartEndThumbs(start, end float64) {
	path := a.InputPath.Peek()
	if path == "" {
		return
	}
	a.cancelField(&a.thumbCancel)
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.thumbCancel, cancel)

	go func() {
		startData, err1 := media.ExtractPreviewJPEG(ctx, path, start, 360, 204)
		endData, err2 := media.ExtractPreviewJPEG(ctx, path, math.Max(0, end-0.02), 360, 204)
		if ctx.Err() != nil {
			return
		}
		var sb, eb *ui.Bitmap
		if err1 == nil && len(startData) > 0 {
			sb, _ = ui.DecodeBitmap(startData)
		}
		if err2 == nil && len(endData) > 0 {
			eb, _ = ui.DecodeBitmap(endData)
		}
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			if sb != nil {
				a.StartThumb.Set(sb)
			}
			if eb != nil {
				a.EndThumb.Set(eb)
			}
		})
	}()
}

func (a *AppState) NearestFilmFrame(t float64) *ui.Bitmap {
	frames := a.Filmstrip.Peek()
	if len(frames) == 0 {
		return a.FallbackFrame.Peek()
	}
	best := frames[0]
	bestDist := math.Abs(frames[0].At - t)
	for _, f := range frames[1:] {
		if d := math.Abs(f.At - t); d < bestDist {
			best = f
			bestDist = d
		}
	}
	return best.Bmp
}

func (a *AppState) ExportSegments() {
	if a.ExportRunning.Peek() {
		return
	}
	path := a.InputPath.Peek()
	info := a.VideoInfo.Peek()
	segs := a.Segments.Peek()
	if path == "" || info == nil || len(segs) == 0 {
		return
	}
	for _, seg := range segs {
		if seg.Start < 0 || seg.End > info.Duration || seg.End-seg.Start < 0.04 {
			a.StatusText.Set(fmt.Sprintf("%s 的剪切范围无效。", seg.Name))
			return
		}
	}
	fastCopy := a.ExportMode.Peek() == "快速复制"
	if fastCopy {
		for _, seg := range segs {
			if seg.HasCopyConflicts() {
				a.StatusText.Set(fmt.Sprintf("%s 有画面裁剪、方向、速度或淡入淡出设置；请切换到“精确导出”。", seg.Name))
				return
			}
		}
	}

	outDir := a.OutputDirectory.Peek()
	if outDir == "" {
		outDir = filepath.Dir(path)
	}
	format := strings.ToLower(a.ExportFormat.Peek())
	if format != "mov" && format != "mkv" {
		format = "mp4"
	}
	quality := 23
	switch a.ExportQuality.Peek() {
	case "高画质":
		quality = 18
	case "更小体积":
		quality = 28
	}

	a.StopPlayback()
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.exportCancel, cancel)
	a.ExportRunning.Set(true)
	a.ExportProgress.Set(0)
	a.StatusText.Set("正在导出片段…")

	segsCopy := append([]media.ClipSegment(nil), segs...)
	infoCopy := *info

	go func() {
		defer a.post(func() {
			a.ExportRunning.Set(false)
			a.ExportProgress.Set(0)
			a.clearCancel(&a.exportCancel)
		})
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			a.post(func() { a.StatusText.Set(err.Error()) })
			return
		}
		stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		for i, seg := range segsCopy {
			if ctx.Err() != nil {
				a.post(func() { a.StatusText.Set("导出已取消。源视频保持不变。") })
				return
			}
			outPath := media.UniquePath(outDir, fmt.Sprintf("%s_%03d.%s", stem, i+1, format))
			partialPath := filepath.Join(outDir, fmt.Sprintf(".acaycut-%d-%d.%s", time.Now().UnixNano(), i, format))
			idx := i
			segName := seg.Name
			total := len(segsCopy)
			a.post(func() {
				a.StatusText.Set(fmt.Sprintf("正在导出 %s（%d/%d）…", segName, idx+1, total))
			})
			err := media.Export(ctx, media.ExportOptions{
				Input:             path,
				Destination:       partialPath,
				Info:              infoCopy,
				Segment:           seg,
				Quality:           quality,
				Format:            format,
				IncludeAudio:      true,
				PreserveSubtitles: format == "mkv",
				FastCopy:          fastCopy,
				Progress: func(p float64) {
					overall := (float64(idx) + p) / float64(total)
					a.post(func() { a.ExportProgress.Set(overall) })
				},
			})
			if err != nil {
				_ = os.Remove(partialPath)
				a.post(func() {
					if errors.Is(err, context.Canceled) {
						a.StatusText.Set("导出已取消。源视频保持不变。")
					} else {
						a.StatusText.Set(err.Error())
					}
				})
				return
			}
			if err := os.Rename(partialPath, outPath); err != nil {
				_ = os.Remove(partialPath)
				a.post(func() { a.StatusText.Set(err.Error()) })
				return
			}
		}
		a.post(func() {
			a.StatusText.Set(fmt.Sprintf("导出完成，共保存 %d 个片段到 %s。", len(segsCopy), outDir))
		})
	}()
}

func (a *AppState) BuildCompressionSettings() (CompressionSettings, error) {
	info := a.VideoInfo.Peek()
	if info == nil {
		return CompressionSettings{}, errors.New("请先选择视频。")
	}
	mode := compModeKey(a.CompMode.Peek())
	includeAudio := a.CompKeepAudio.Peek()
	audioRate := parseAudioRate(a.CompAudioRate.Peek())
	encoder := "libx264"
	if strings.Contains(a.CompCodec.Peek(), "265") || strings.Contains(a.CompCodec.Peek(), "HEVC") {
		encoder = "libx265"
	}
	format := strings.ToLower(a.CompFormat.Peek())
	if format != "mov" && format != "mkv" {
		format = "mp4"
	}
	maxEdge := parseMaxEdge(a.CompMaxEdge.Peek())
	maxFPS := parseMaxFPS(a.CompMaxFPS.Peek())

	crf := 23
	preset := "medium"
	edge := maxEdge
	fps := maxFPS
	actualAudio := audioRate
	switch mode {
	case "high":
		crf, preset, edge, fps, actualAudio = 20, "slow", 0, 0, 192
	case "medium":
		crf, preset, edge, fps, actualAudio = 23, "medium", 1920, 30, 128
	case "small":
		crf, preset, edge, fps, actualAudio = 28, "fast", 1280, 30, 96
	}

	var bitrate *float64
	var estimate *int64
	switch mode {
	case "crf":
		v, err := parseIntRange(a.CompValue.Peek(), 23, 1, 51, "CRF")
		if err != nil {
			return CompressionSettings{}, err
		}
		crf = v
	case "bitrate":
		v, err := parseFloatRange(a.CompValue.Peek(), 4000, 64, 200000, "视频码率")
		if err != nil {
			return CompressionSettings{}, err
		}
		bitrate = &v
		audioBPS := 0.0
		if includeAudio {
			audioBPS = float64(actualAudio) * 1000.0
		}
		est := int64((v*1000.0 + audioBPS) * info.Duration / 8.0)
		estimate = &est
	case "size", "percent":
		var targetBytes int64
		if mode == "percent" {
			pct, err := parseFloatRange(a.CompValue.Peek(), 60, 5, 95, "原体积百分比")
			if err != nil {
				return CompressionSettings{}, err
			}
			targetBytes = int64(float64(info.SourceBytes) * pct / 100.0)
		} else {
			maxMB := math.Max(1, float64(info.SourceBytes)/1_000_000.0)
			mb, err := parseFloatRange(a.CompValue.Peek(), 100, 1, maxMB, "目标大小 MB")
			if err != nil {
				return CompressionSettings{}, err
			}
			targetBytes = int64(mb * 1_000_000.0)
		}
		if targetBytes <= 0 || targetBytes >= info.SourceBytes {
			return CompressionSettings{}, errors.New("目标大小须小于源视频体积。")
		}
		estimate = &targetBytes
		totalBPS := float64(targetBytes) * 8.0 / info.Duration * 0.97
		audioBPS := 0.0
		if includeAudio {
			audioBPS = float64(actualAudio) * 1000.0
		}
		br := (totalBPS - audioBPS) / 1000.0
		if br < 64 {
			return CompressionSettings{}, errors.New("目标体积过小，无法为视频和声音保留有效码率。")
		}
		bitrate = &br
	}

	return CompressionSettings{
		Quality:        crf,
		VideoBitrate:   bitrate,
		MaxEdge:        edge,
		MaxFPS:         fps,
		AudioBitrate:   actualAudio,
		Encoder:        encoder,
		Preset:         preset,
		IncludeAudio:   includeAudio,
		Format:         format,
		EstimatedBytes: estimate,
	}, nil
}

func (a *AppState) UpdateCompressionEstimate() {
	info := a.VideoInfo.Peek()
	if info == nil {
		a.CompEstimate.Set("")
		return
	}
	settings, err := a.BuildCompressionSettings()
	if err != nil {
		a.CompEstimate.Set(err.Error())
		return
	}
	if settings.EstimatedBytes != nil {
		a.CompEstimate.Set(fmt.Sprintf("原文件 %s · 预计 %s",
			media.FormatBytes(info.SourceBytes), media.FormatBytes(*settings.EstimatedBytes)))
	} else {
		a.CompEstimate.Set("")
	}
}

func (a *AppState) OnCompressionModeChanged() {
	mode := compModeKey(a.CompMode.Peek())
	switch mode {
	case "crf":
		a.CompValue.Set("23")
	case "bitrate":
		a.CompValue.Set("4000")
	case "size":
		a.CompValue.Set("100")
	case "percent":
		a.CompValue.Set("60")
	default:
		a.CompValue.Set("")
	}
	a.UpdateCompressionEstimate()
}

func (a *AppState) RunCompression() {
	if a.ExportRunning.Peek() {
		return
	}
	path := a.InputPath.Peek()
	info := a.VideoInfo.Peek()
	if path == "" || info == nil {
		return
	}
	settings, err := a.BuildCompressionSettings()
	if err != nil {
		a.CompStatus.Set(err.Error())
		return
	}
	outDir := a.OutputDirectory.Peek()
	if outDir == "" {
		outDir = filepath.Dir(path)
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.exportCancel, cancel)
	a.ExportRunning.Set(true)
	a.ExportProgress.Set(0)
	a.CompStatus.Set("正在压缩视频…")
	a.StatusText.Set("正在压缩视频…")
	infoCopy := *info

	go func() {
		defer a.post(func() {
			a.ExportRunning.Set(false)
			a.ExportProgress.Set(0)
			a.clearCancel(&a.exportCancel)
		})
		outPath, size, err := a.exportFullVideo(ctx, path, outDir, "_compressed", infoCopy, media.ExportOptions{
			Quality:               settings.Quality,
			Format:                settings.Format,
			VideoBitrateKbps:      settings.VideoBitrate,
			MaxEdge:               settings.MaxEdge,
			MaxFPS:                settings.MaxFPS,
			AudioBitrateKbps:      settings.AudioBitrate,
			Encoder:               settings.Encoder,
			Preset:                settings.Preset,
			IncludeAudio:          settings.IncludeAudio,
			PreserveDisplayAspect: true,
		})
		a.post(func() {
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.CompStatus.Set("压缩已取消；源视频保持不变。")
					a.StatusText.Set("压缩已取消。")
				} else {
					a.CompStatus.Set(err.Error())
					a.StatusText.Set(err.Error())
				}
				return
			}
			saved := 0.0
			if infoCopy.SourceBytes > 0 {
				saved = 100.0 * (1.0 - float64(size)/float64(infoCopy.SourceBytes))
			}
			msg := fmt.Sprintf("完成：%s · %s（%s）", media.FormatBytes(size), formatSaved(saved), filepath.Base(outPath))
			a.CompStatus.Set(msg)
			a.StatusText.Set(msg)
		})
	}()
}

func (a *AppState) InvalidateSlimPlan() {
	a.cancelField(&a.slimCancel)
	a.SlimPlan.Set(nil)
	a.SlimRunning.Set(false)
	a.SlimAnalysis.Set("设置已更改，请重新分析。")
}

func (a *AppState) ToggleAnalyzeSlim() {
	if a.SlimRunning.Peek() {
		a.cancelField(&a.slimCancel)
		return
	}
	path := a.InputPath.Peek()
	info := a.VideoInfo.Peek()
	if path == "" || info == nil {
		return
	}
	profileIdx := 1
	switch a.SlimProfile.Peek() {
	case "保真":
		profileIdx = 0
	case "更小体积":
		profileIdx = 2
	}
	encoder := "libx265"
	if a.SlimCodec.Peek() == "H.264" {
		encoder = "libx264"
	}
	format := strings.ToLower(a.SlimFormat.Peek())

	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.slimCancel, cancel)
	a.SlimRunning.Set(true)
	a.SlimProgress.Set(0)
	a.SlimPlan.Set(nil)
	a.SlimAnalysis.Set("正在采样 7 处画面并比较 SSIM 画质…")
	infoCopy := *info

	go func() {
		plan, err := media.AnalyzeSlimming(ctx, path, infoCopy, profileIdx, encoder, format == "mkv", func(done, total int) {
			a.post(func() { a.SlimProgress.Set(float64(done) / math.Max(1, float64(total))) })
		})
		a.post(func() {
			a.SlimRunning.Set(false)
			a.SlimProgress.Set(0)
			a.clearCancel(&a.slimCancel)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.SlimAnalysis.Set("分析已取消。")
				} else {
					a.SlimAnalysis.Set(err.Error())
				}
				return
			}
			planCopy := plan
			a.SlimPlan.Set(&planCopy)
			saving := 0.0
			if infoCopy.SourceBytes > 0 {
				saving = 100.0 * (1.0 - float64(plan.EstimatedBytes)/float64(infoCopy.SourceBytes))
			}
			if plan.MinimumSSIM > 0 {
				extra := ""
				if plan.SquarePixels {
					extra = fmt.Sprintf(" · 输出 %d × %d 方形像素", plan.OutputWidth, plan.OutputHeight)
				}
				a.SlimAnalysis.Set(fmt.Sprintf("建议 CRF %d · 平均 SSIM %.4f · 最低样本 SSIM %.4f%s\n预计 %s，预计节省 %.1f%%。样本估算不保证完整视频的每一帧。",
					plan.CRF, plan.AverageSSIM, plan.MinimumSSIM, extra, media.FormatBytes(plan.EstimatedBytes), saving))
			} else {
				a.SlimAnalysis.Set("样本没有找到满足所选保真标准的设置；分析已回退到高画质候选，暂不建议导出。")
			}
		})
	}()
}

func (a *AppState) CanExportSlim() bool {
	if a.ExportRunning.Peek() || a.SlimRunning.Peek() {
		return false
	}
	info := a.VideoInfo.Get()
	plan := a.SlimPlan.Get()
	if info == nil || plan == nil || !plan.ExpectedToShrink || plan.MinimumSSIM <= 0 {
		return false
	}
	if info.SourceBytes <= 0 {
		return true
	}
	saving := 100.0 * (1.0 - float64(plan.EstimatedBytes)/float64(info.SourceBytes))
	return saving >= 5
}

func (a *AppState) RunSlimExport() {
	if a.ExportRunning.Peek() {
		return
	}
	path := a.InputPath.Peek()
	info := a.VideoInfo.Peek()
	plan := a.SlimPlan.Peek()
	if path == "" || info == nil || plan == nil {
		return
	}
	outDir := a.OutputDirectory.Peek()
	if outDir == "" {
		outDir = filepath.Dir(path)
	}
	encoder := "libx265"
	if a.SlimCodec.Peek() == "H.264" {
		encoder = "libx264"
	}
	format := strings.ToLower(a.SlimFormat.Peek())
	if format != "mkv" {
		format = "mp4"
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.exportCancel, cancel)
	a.ExportRunning.Set(true)
	a.ExportProgress.Set(0)
	a.SlimStatus.Set("正在按采样建议进行瘦身…")
	a.StatusText.Set("正在进行视频瘦身…")
	infoCopy := *info
	planCopy := *plan

	go func() {
		defer a.post(func() {
			a.ExportRunning.Set(false)
			a.ExportProgress.Set(0)
			a.clearCancel(&a.exportCancel)
		})
		outPath, size, err := a.exportFullVideo(ctx, path, outDir, "_slim", infoCopy, media.ExportOptions{
			Quality:           planCopy.CRF,
			Format:            format,
			AudioBitrateKbps:  160,
			Encoder:           encoder,
			Preset:            "medium",
			IncludeAudio:      true,
			CopyAudio:         format == "mkv",
			PreserveSubtitles: format == "mkv",
			OutputWidth:       planCopy.OutputWidth,
			OutputHeight:      planCopy.OutputHeight,
			SquarePixels:      planCopy.SquarePixels,
		})
		a.post(func() {
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.SlimStatus.Set("瘦身导出已取消；源视频保持不变。")
					a.StatusText.Set("瘦身导出已取消。")
				} else {
					a.SlimStatus.Set(err.Error())
					a.StatusText.Set(err.Error())
				}
				return
			}
			saving := 0.0
			if infoCopy.SourceBytes > 0 {
				saving = 100.0 * (1.0 - float64(size)/float64(infoCopy.SourceBytes))
			}
			if saving < 5 {
				_ = os.Remove(outPath)
				msg := "实际节省不足 5%，已删除临时输出；源视频保持不变。"
				a.SlimStatus.Set(msg)
				a.StatusText.Set(msg)
				return
			}
			msg := fmt.Sprintf("瘦身完成：%s · 节省 %.1f%%（%s）", media.FormatBytes(size), saving, filepath.Base(outPath))
			a.SlimStatus.Set(msg)
			a.StatusText.Set(msg)
		})
	}()
}

func (a *AppState) CancelActiveJobs() {
	a.cancelField(&a.exportCancel)
	a.cancelField(&a.slimCancel)
}

func (a *AppState) exportFullVideo(ctx context.Context, input, outDir, suffix string, info media.VideoInfo, opts media.ExportOptions) (string, int64, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", 0, err
	}
	ext := "mp4"
	if opts.Format == "mkv" || opts.Format == "mov" {
		ext = opts.Format
	}
	stem := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
	outPath := media.UniquePath(outDir, stem+suffix+"."+ext)
	partialPath := filepath.Join(outDir, fmt.Sprintf(".acaycut-%d.%s", time.Now().UnixNano(), ext))

	opts.Input = input
	opts.Destination = partialPath
	opts.Info = info
	opts.Segment = media.NewSegment(0, "完整视频", 0, info.Duration)
	opts.Progress = func(p float64) {
		a.post(func() { a.ExportProgress.Set(p) })
	}

	if err := media.Export(ctx, opts); err != nil {
		_ = os.Remove(partialPath)
		return "", 0, err
	}
	if err := os.Rename(partialPath, outPath); err != nil {
		_ = os.Remove(partialPath)
		return "", 0, err
	}
	st, err := os.Stat(outPath)
	if err != nil {
		return outPath, 0, nil
	}
	return outPath, st.Size(), nil
}

func (a *AppState) setCancel(slot *context.CancelFunc, fn context.CancelFunc) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if *slot != nil {
		(*slot)()
	}
	*slot = fn
}

func (a *AppState) cancelField(slot *context.CancelFunc) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if *slot != nil {
		(*slot)()
		*slot = nil
	}
}

func (a *AppState) clearCancel(slot *context.CancelFunc) {
	a.mu.Lock()
	defer a.mu.Unlock()
	*slot = nil
}

func compModeKey(label string) string {
	switch label {
	case "自动档 · 高画质":
		return "high"
	case "自动档 · 均衡":
		return "medium"
	case "自动档 · 体积优先":
		return "small"
	case "手动质量 (CRF)":
		return "crf"
	case "手动视频码率 (kbps)":
		return "bitrate"
	case "目标大小 (MB)":
		return "size"
	case "原体积百分比":
		return "percent"
	default:
		return "medium"
	}
}

func isCompAutomatic(label string) bool {
	k := compModeKey(label)
	return k == "high" || k == "medium" || k == "small"
}

func parseMaxEdge(label string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(label))
	return n
}

func parseMaxFPS(label string) float64 {
	fields := strings.Fields(label)
	if len(fields) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(fields[0], 64)
	return v
}

func parseAudioRate(label string) int {
	fields := strings.Fields(label)
	if len(fields) == 0 {
		return 128
	}
	v, err := strconv.Atoi(fields[0])
	if err != nil || v <= 0 {
		return 128
	}
	return v
}

func parseIntRange(text string, fallback, minVal, maxVal int, label string) (int, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return fallback, nil
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < minVal || v > maxVal {
		return 0, fmt.Errorf("%s范围为 %d–%d。", label, minVal, maxVal)
	}
	return v, nil
}

func parseFloatRange(text string, fallback, minVal, maxVal float64, label string) (float64, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return fallback, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < minVal || v > maxVal {
		return 0, fmt.Errorf("%s范围为 %s–%s。", label, formatShortNum(minVal), formatShortNum(maxVal))
	}
	return v, nil
}

func speedLabel(v float64) string {
	switch v {
	case 0.25:
		return "0.25×"
	case 0.5:
		return "0.5×"
	case 1.25:
		return "1.25×"
	case 1.5:
		return "1.5×"
	case 2:
		return "2×"
	case 4:
		return "4×"
	default:
		return "1×"
	}
}

func parseSpeedLabel(label string) float64 {
	s := strings.TrimSuffix(strings.TrimSpace(label), "×")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 1
	}
	return v
}

func rotationLabel(deg int) string {
	switch deg {
	case 90:
		return "顺时针 90°"
	case 180:
		return "180°"
	case 270:
		return "逆时针 90°"
	default:
		return "保持原方向"
	}
}

func parseRotationLabel(label string) int {
	switch label {
	case "顺时针 90°":
		return 90
	case "180°":
		return 180
	case "逆时针 90°":
		return 270
	default:
		return 0
	}
}

func formatShortNum(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

func formatSaved(saved float64) string {
	if saved > 0 {
		return fmt.Sprintf("节省 %.1f%%", saved)
	}
	return "输出未缩小"
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
