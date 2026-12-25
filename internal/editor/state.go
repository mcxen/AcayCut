package editor

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"github.com/mcxen/AcayCut/internal/media"
	appupdater "github.com/mcxen/AcayCut/internal/updater"
)

type Mode string

const (
	ModeEdit     Mode = "edit"
	ModeCrop     Mode = "crop"
	ModeCompress Mode = "compress"
	ModeSlim     Mode = "slim"
)

type RightDrawerKind string

const (
	DrawerNone     RightDrawerKind = ""
	DrawerSegments RightDrawerKind = "segments"
	DrawerCompress RightDrawerKind = "compress"
	DrawerSlim     RightDrawerKind = "slim"
)

type FilmFrame struct {
	At  float64
	Bmp *ui.Bitmap
}

type VideoAsset struct {
	ID            int
	Path          string
	Name          string
	Info          *media.VideoInfo
	Segments      []media.ClipSegment
	Crop          media.CropRect
	CropAspectIdx int
	Status        string
}

type TaskStatus string

const (
	TaskQueued    TaskStatus = "queued"
	TaskRunning   TaskStatus = "running"
	TaskDone      TaskStatus = "done"
	TaskFailed    TaskStatus = "failed"
	TaskCancelled TaskStatus = "cancelled"
)

type TaskItem struct {
	ID       int
	Title    string
	Path     string
	Status   TaskStatus
	Progress float64
	Detail   string
}

type editSnapshot struct {
	Segments        []media.ClipSegment
	SelectedID      int
	InvertSelection bool
}

type cachedAssetMedia struct {
	size          int64
	modTimeNano   int64
	lastUsed      time.Time
	fallbackFrame *ui.Bitmap
	filmstrip     []FilmFrame
	waveform      []float32
	keyframes     []float64
}

type CompressionSettings struct {
	Quality            int
	VideoBitrate       *float64
	MaxVideoBitrate    *float64
	MaxEdge            int
	MaxFPS             float64
	AudioBitrate       int
	AudioChannels      int
	EffectiveAudioKbps float64
	CopyAudio          bool
	AudioSummary       string
	PreserveSubtitles  bool
	SubtitleSummary    string
	Encoder            string
	Preset             string
	Tune               string
	Deinterlace        string
	TwoPass            bool
	IncludeAudio       bool
	Format             string
	EstimatedBytes     *int64
	EstimatedMaxBytes  *int64
	SourceWarning      string
}

type AppState struct {
	win         *mygo.Window
	settingsWin *mygo.Window
	ctx         *ui.Context

	Mode              *ui.Signal[Mode]
	ModeIdx           *ui.Signal[int]
	QueueDrawerOpen   *ui.Signal[bool]
	QueueDrawerPinned *ui.Signal[bool]
	CropOverlayOpen   *ui.Signal[bool]
	RightDrawer       *ui.Signal[RightDrawerKind]
	RightDrawerPinned *ui.Signal[bool]
	InputPath         *ui.Signal[string]
	OutputDirectory *ui.Signal[string]
	VideoInfo       *ui.Signal[*media.VideoInfo]
	StatusText      *ui.Signal[string]
	FileDragOver    *ui.Signal[bool]
	GPUInfo         *ui.Signal[media.GPUInfo]
	UseGPU          *ui.Signal[bool]
	UpdateAvailable *ui.Signal[string]
	UpdateSource    *ui.Signal[string]

	ThemeSetting        *ui.Signal[string]
	DefaultOutputDir    *ui.Signal[string]
	DefaultExportFormat *ui.Signal[string]
	DefaultCompPreset   *ui.Signal[string]
	DefaultEncoder      *ui.Signal[string]
	HardwareAccelPref   *ui.Signal[bool]
	MaxParallelTasks    *ui.Signal[string]
	AutoUpdateChecks    *ui.Signal[bool]
	AutoUpdateDownloads *ui.Signal[bool]
	UpdateSourceLabel   *ui.Signal[string]
	SettingsStatus      *ui.Signal[string]

	NativePlayer      *ui.Signal[*ui.VideoPlayer]
	UseNativePlayer   *ui.Signal[bool]
	FallbackFrame     *ui.Signal[*ui.Bitmap]
	Filmstrip         *ui.Signal[[]FilmFrame]
	Waveform          *ui.Signal[[]float32]
	Keyframes         *ui.Signal[[]float64]
	StartThumb        *ui.Signal[*ui.Bitmap]
	EndThumb          *ui.Signal[*ui.Bitmap]
	Playhead          *ui.Signal[float64]
	IsPlaying         *ui.Signal[bool]
	PreviewResultMode *ui.Signal[bool]
	LoopSegment       *ui.Signal[bool]
	Muted             *ui.Signal[bool]

	Assets          *ui.Signal[[]VideoAsset]
	ActiveAssetID   *ui.Signal[int]
	QueueSelectedID *ui.Signal[int]
	Tasks           *ui.Signal[[]TaskItem]
	SharedCrop      *ui.Signal[bool]

	TimelineZoom   *ui.Signal[float64]
	TimelineScroll *ui.Signal[float64]
	CropAspectIdx  *ui.Signal[int]
	CropVersion    *ui.Signal[int]
	DetectingCrop  *ui.Signal[bool]

	Segments         *ui.Signal[[]media.ClipSegment]
	SelectedID       *ui.Signal[int]
	InvertSelection  *ui.Signal[bool]
	CanUndo          *ui.Signal[bool]
	CanRedo          *ui.Signal[bool]
	PreviewSegIndex  *ui.Signal[int]
	nextSegmentID    int
	nextAssetID      int
	nextTaskID       int
	exportTaskID     int
	exportTaskStatus TaskStatus
	exportTaskDetail string
	syncingInputs    bool
	shuttleRate      float64
	lastRewindAt     time.Time
	rewindStep       float64
	undoStack        []editSnapshot
	redoStack        []editSnapshot
	lastUndoTag      string
	lastUndoAt       time.Time
	txPending        bool
	StartTimeInput   *ui.Signal[string]
	EndTimeInput     *ui.Signal[string]
	SpeedInput       *ui.Signal[string]
	RotationInput    *ui.Signal[string]
	RotationMode     *ui.Signal[string]
	FadeInInput      *ui.Signal[string]
	FadeOutInput     *ui.Signal[string]
	MirrorInput      *ui.Signal[bool]
	VolumeInput      *ui.Signal[float64]

	SplitMode    *ui.Signal[string]
	SplitValue   *ui.Signal[string]
	SplitPreview *ui.Signal[string]
	PendingSplit *ui.Signal[[]media.TimeRange]

	ExportMode    *ui.Signal[string]
	ExportLayout  *ui.Signal[string]
	ExportFormat  *ui.Signal[string]
	ExportQuality *ui.Signal[string]

	CompMode          *ui.Signal[string]
	CompValue         *ui.Signal[string]
	CompCodec         *ui.Signal[string]
	CompTune          *ui.Signal[string]
	CompDeinterlace   *ui.Signal[string]
	CompTwoPass       *ui.Signal[bool]
	CompMaxEdge       *ui.Signal[string]
	CompMaxFPS        *ui.Signal[string]
	CompAudioRate     *ui.Signal[string]
	CompAudioMixdown  *ui.Signal[string]
	CompFormat        *ui.Signal[string]
	CompKeepAudio     *ui.Signal[bool]
	CompKeepSubtitles *ui.Signal[bool]
	CompValid         *ui.Signal[bool]
	CompEstimate      *ui.Signal[string]
	CompStatus        *ui.Signal[string]

	SlimProfile      *ui.Signal[string]
	SlimCodec        *ui.Signal[string]
	SlimFormat       *ui.Signal[string]
	SlimAnalysis     *ui.Signal[string]
	SlimStatus       *ui.Signal[string]
	SlimPlan         *ui.Signal[*media.SlimmingPlan]
	SlimRunning      *ui.Signal[bool]
	SlimProgress     *ui.Signal[float64]
	SlimScan         *ui.Signal[*media.SlimScanEvent]
	SlimScanFrame    *ui.Signal[*ui.Bitmap]
	SlimConfirmOpen  *ui.Signal[bool]
	SlimConfirmTitle *ui.Signal[string]
	SlimConfirmBody  *ui.Signal[string]

	ExportRunning    *ui.Signal[bool]
	ExportProgress   *ui.Signal[float64]
	exportTitle      *ui.Signal[string]
	exportTarget     *ui.Signal[string]
	exportCancelling *ui.Signal[bool]
	lastExportPath   *ui.Signal[string]

	mu                  sync.Mutex
	loadCancel          context.CancelFunc
	frameCancel         context.CancelFunc
	filmstripCancel     context.CancelFunc
	waveformCancel      context.CancelFunc
	keyframeCancel      context.CancelFunc
	thumbCancel         context.CancelFunc
	playCancel          context.CancelFunc
	exportCancel        context.CancelFunc
	slimCancel          context.CancelFunc
	slimScanFrameCancel context.CancelFunc
	cropDetectCancel    context.CancelFunc
	tickCancel          func()
	thumbDebounceCancel func()

	mediaCache          map[string]*cachedAssetMedia
	editMediaForPath    string
	lastScrubDecode     time.Time
	lastScanFrameAt     time.Time
	lastScanFrameTs     float64
	slimRunSeq          uint64
	seekGuard           playbackSeekGuard
	activePlayEnd       float64
	activePlayLoopStart float64
	activePlaySegID     int
}

func NewAppState(win *mygo.Window) *AppState {
	cfg := LoadAppSettings()
	if win != nil {
		ApplyThemeSetting(cfg.Theme)
	}

	initExportFormat := "MP4"
	initCompFormat := "MP4"
	initSlimFormat := "MP4"
	if cfg.DefaultExportFormat != "" {
		lbl := defaultFormatLabel(cfg.DefaultExportFormat)
		initExportFormat = lbl
		initCompFormat = lbl
		if lbl == "MP4" || lbl == "MKV" {
			initSlimFormat = lbl
		}
	}
	updateSource := appupdater.LoadSource()

	a := &AppState{
		win:               win,
		Mode:              ui.NewSignal(ModeEdit),
		ModeIdx:           ui.NewSignal(0),
		QueueDrawerOpen:   ui.NewSignal(false),
		QueueDrawerPinned: ui.NewSignal(cfg.LeftDrawerPinned),
		CropOverlayOpen:   ui.NewSignal(false),
		RightDrawer:       ui.NewSignal(DrawerNone),
		RightDrawerPinned: ui.NewSignal(cfg.RightDrawerPinned),
		InputPath:         ui.NewSignal(""),
		OutputDirectory: ui.NewSignal(cfg.DefaultOutputDir),
		VideoInfo:       ui.NewSignalFunc[*media.VideoInfo](nil, nil),
		StatusText:      ui.NewSignal(""),
		FileDragOver:    ui.NewSignal(false),
		GPUInfo:         ui.NewSignal(media.GPUInfo{Backend: media.GPUNone, Name: "CPU"}),
		UseGPU:          ui.NewSignal(false),
		UpdateAvailable: ui.NewSignal(updater.AvailableVersion()),
		UpdateSource:    ui.NewSignal(updateSource),

		ThemeSetting:        ui.NewSignal(themeLabel(cfg.Theme)),
		DefaultOutputDir:    ui.NewSignal(cfg.DefaultOutputDir),
		DefaultExportFormat: ui.NewSignal(defaultFormatLabel(cfg.DefaultExportFormat)),
		DefaultCompPreset:   ui.NewSignal(compPresetLabel(cfg.DefaultCompPreset)),
		DefaultEncoder:      ui.NewSignal(encoderLabel(cfg.DefaultEncoder)),
		HardwareAccelPref:   ui.NewSignal(cfg.HardwareAccelEnabled()),
		MaxParallelTasks:    ui.NewSignal(parallelTasksLabel(cfg.MaxParallelTasks)),
		AutoUpdateChecks:    ui.NewSignal(updater.AutomaticChecks()),
		AutoUpdateDownloads: ui.NewSignal(updater.AutomaticDownloads()),
		UpdateSourceLabel:   ui.NewSignal(appupdater.SourceName(updateSource)),
		SettingsStatus:      ui.NewSignal("所有更改自动保存并即时生效"),

		NativePlayer:      ui.NewSignalFunc[*ui.VideoPlayer](nil, nil),
		UseNativePlayer:   ui.NewSignal(false),
		FallbackFrame:     ui.NewSignalFunc[*ui.Bitmap](nil, nil),
		Filmstrip:         ui.NewSignalFunc([]FilmFrame(nil), nil),
		Waveform:          ui.NewSignalFunc([]float32(nil), nil),
		Keyframes:         ui.NewSignalFunc([]float64(nil), nil),
		StartThumb:        ui.NewSignalFunc[*ui.Bitmap](nil, nil),
		EndThumb:          ui.NewSignalFunc[*ui.Bitmap](nil, nil),
		Playhead:          ui.NewSignal(0.0),
		IsPlaying:         ui.NewSignal(false),
		PreviewResultMode: ui.NewSignal(false),
		LoopSegment:       ui.NewSignal(false),
		Muted:             ui.NewSignal(false),

		Assets:          ui.NewSignalFunc([]VideoAsset(nil), nil),
		ActiveAssetID:   ui.NewSignal(0),
		QueueSelectedID: ui.NewSignal(0),
		Tasks:           ui.NewSignalFunc([]TaskItem(nil), nil),
		SharedCrop:      ui.NewSignal(true),

		TimelineZoom:   ui.NewSignal(1.0),
		TimelineScroll: ui.NewSignal(0.0),
		CropAspectIdx:  ui.NewSignal(0),
		CropVersion:    ui.NewSignal(0),
		DetectingCrop:  ui.NewSignal(false),

		Segments:        ui.NewSignalFunc([]media.ClipSegment(nil), nil),
		SelectedID:      ui.NewSignal(0),
		InvertSelection: ui.NewSignal(false),
		CanUndo:         ui.NewSignal(false),
		CanRedo:         ui.NewSignal(false),
		PreviewSegIndex: ui.NewSignal(0),
		StartTimeInput:  ui.NewSignal("00:00:00.000"),
		EndTimeInput:    ui.NewSignal("00:00:00.000"),
		SpeedInput:      ui.NewSignal("1×"),
		RotationInput:   ui.NewSignal("保持原方向"),
		RotationMode:    ui.NewSignal("自动（优先快速）"),
		FadeInInput:     ui.NewSignal("0"),
		FadeOutInput:    ui.NewSignal("0"),
		MirrorInput:     ui.NewSignal(false),
		VolumeInput:     ui.NewSignal(1.0),

		SplitMode:    ui.NewSignal("按段数等分"),
		SplitValue:   ui.NewSignal("3"),
		SplitPreview: ui.NewSignal(""),
		PendingSplit: ui.NewSignalFunc([]media.TimeRange(nil), nil),

		ExportMode:    ui.NewSignal("快速复制"),
		ExportLayout:  ui.NewSignal("分别导出"),
		ExportFormat:  ui.NewSignal(initExportFormat),
		ExportQuality: ui.NewSignal("均衡"),

		CompMode:          ui.NewSignal(compPresetLabel(cfg.DefaultCompPreset)),
		CompValue:         ui.NewSignal(""),
		CompCodec:         ui.NewSignal(encoderLabel(cfg.DefaultEncoder)),
		CompTune:          ui.NewSignal("默认"),
		CompDeinterlace:   ui.NewSignal("自动"),
		CompTwoPass:       ui.NewSignal(true),
		CompMaxEdge:       ui.NewSignal("保持原尺寸"),
		CompMaxFPS:        ui.NewSignal("保持源帧率"),
		CompAudioRate:     ui.NewSignal("128 kbps"),
		CompAudioMixdown:  ui.NewSignal("保持原声道"),
		CompFormat:        ui.NewSignal(initCompFormat),
		CompKeepAudio:     ui.NewSignal(true),
		CompKeepSubtitles: ui.NewSignal(true),
		CompValid:         ui.NewSignal(true),
		CompEstimate:      ui.NewSignal(""),
		CompStatus:        ui.NewSignal(""),

		SlimProfile:      ui.NewSignal("均衡"),
		SlimCodec:        ui.NewSignal("HEVC / H.265"),
		SlimFormat:       ui.NewSignal(initSlimFormat),
		SlimAnalysis:     ui.NewSignal(""),
		SlimStatus:       ui.NewSignal(""),
		SlimPlan:         ui.NewSignalFunc[*media.SlimmingPlan](nil, nil),
		SlimRunning:      ui.NewSignal(false),
		SlimProgress:     ui.NewSignal(0.0),
		SlimScan:         ui.NewSignalFunc[*media.SlimScanEvent](nil, nil),
		SlimScanFrame:    ui.NewSignalFunc[*ui.Bitmap](nil, nil),
		SlimConfirmOpen:  ui.NewSignal(false),
		SlimConfirmTitle: ui.NewSignal(""),
		SlimConfirmBody:  ui.NewSignal(""),

		ExportRunning:    ui.NewSignal(false),
		ExportProgress:   ui.NewSignal(0.0),
		exportTitle:      ui.NewSignal(""),
		exportTarget:     ui.NewSignal(""),
		exportCancelling: ui.NewSignal(false),
		lastExportPath:   ui.NewSignal(""),
		mediaCache:       make(map[string]*cachedAssetMedia),
	}
	// Resolve the scratch root early so stale leftovers from crashed sessions are pruned.
	go media.WorkDirRoot()
	return a
}

func (a *AppState) AttachContext(c *ui.Context) {
	a.ctx = c
	offUpdate := updater.OnChange(func() {
		a.post(func() {
			a.UpdateAvailable.Set(updater.AvailableVersion())
			a.AutoUpdateChecks.Set(updater.AutomaticChecks())
			a.AutoUpdateDownloads.Set(updater.AutomaticDownloads())
		})
	})
	ui.OnCleanup(func() {
		if offUpdate != nil {
			offUpdate()
		}
		if a.win != nil {
			a.win.SetProgressBar(mygo.ProgressBar{})
		}
		a.Dispose()
	})

	ui.Effect(func() {
		exporting := a.ExportRunning.Get()
		expProg := a.ExportProgress.Get()
		slimming := a.SlimRunning.Get()
		slimProg := a.SlimProgress.Get()
		if a.win == nil {
			return
		}
		switch {
		case exporting:
			if expProg <= 0.001 {
				a.win.SetProgressBar(mygo.ProgressBar{State: mygo.ProgressIndeterminate})
			} else {
				a.win.SetProgressBar(mygo.ProgressBar{Value: expProg})
			}
		case slimming:
			if slimProg <= 0.001 {
				a.win.SetProgressBar(mygo.ProgressBar{State: mygo.ProgressIndeterminate})
			} else {
				a.win.SetProgressBar(mygo.ProgressBar{Value: slimProg})
			}
		default:
			a.win.SetProgressBar(mygo.ProgressBar{})
		}
	})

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

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		detected := media.DetectGPU(ctx)
		a.post(func() {
			a.GPUInfo.Set(detected)
			a.UseGPU.Set(detected.Available() && a.HardwareAccelPref.Peek())
		})
	}()
}

func (a *AppState) ToggleGPU() {
	if !a.GPUInfo.Peek().Available() {
		return
	}
	next := !a.UseGPU.Peek()
	a.UseGPU.Set(next)
	a.HardwareAccelPref.Set(next)
	a.persistSettings()
	if a.SlimPlan.Peek() != nil || a.SlimRunning.Peek() {
		a.InvalidateSlimPlan()
	}
}

func (a *AppState) RevealPath(path string) {
	if path == "" {
		return
	}
	go func() {
		if err := mygo.Shell.RevealItem(path); err != nil {
			a.post(func() {
				a.StatusText.Set("无法定位文件：" + err.Error())
			})
		}
	}()
}

func (a *AppState) TriggerPrimaryExport() {
	if a.VideoInfo.Peek() == nil || a.ExportRunning.Peek() {
		return
	}
	switch a.Mode.Peek() {
	case ModeEdit, ModeCrop:
		if len(a.EffectiveExportSegments()) > 0 {
			a.ExportSegments()
		}
	case ModeCompress:
		if a.CompValid.Peek() {
			a.RunCompression()
		}
	case ModeSlim:
		if a.CanExportSlim() {
			a.RunSlimExport()
		} else if a.VideoInfo.Peek() != nil && !a.SlimRunning.Peek() && a.SlimPlan.Peek() == nil {
			msg := "请先点击“分析画面与体积”完成分析后再导出。"
			a.SlimStatus.Set(msg)
			a.StatusText.Set(msg)
		}
	}
}

func (a *AppState) Dispose() {
	a.stopAllWorkers()
	if p := a.NativePlayer.Peek(); p != nil {
		p.Close()
		a.NativePlayer.Set(nil)
	}
	media.CleanupCaches()
}

func (a *AppState) stopAllWorkers() {
	a.StopPlayback()
	if a.thumbDebounceCancel != nil {
		a.thumbDebounceCancel()
		a.thumbDebounceCancel = nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, fn := range []*context.CancelFunc{
		&a.loadCancel, &a.frameCancel, &a.filmstripCancel, &a.waveformCancel, &a.keyframeCancel, &a.thumbCancel, &a.exportCancel, &a.slimCancel, &a.slimScanFrameCancel, &a.cropDetectCancel,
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
			Title:  "添加视频",
			Filters: []mygo.FileFilter{
				{Name: "视频文件", Extensions: []string{"mp4", "mov", "mkv", "avi", "webm", "m4v", "ts", "mts", "m2ts", "mpg", "mpeg"}},
			},
			Multiple: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() { a.AddVideoAssets(paths) })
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

func canonicalAssetPath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	if abs, err := filepath.Abs(trimmed); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(trimmed)
}

func assetDisplaySubtitle(asset VideoAsset, assets []VideoAsset) string {
	sameNameCount := 0
	for _, item := range assets {
		if item.Name == asset.Name {
			sameNameCount++
			if sameNameCount > 1 {
				break
			}
		}
	}
	if sameNameCount > 1 && asset.Path != "" {
		parent := filepath.Base(filepath.Dir(asset.Path))
		if parent != "" && parent != "." && parent != string(filepath.Separator) {
			if asset.Status != "" {
				return parent + " · " + asset.Status
			}
			return parent
		}
	}
	return asset.Status
}

func (a *AppState) AddVideoAssets(paths []string) {
	if len(paths) == 0 {
		return
	}
	existingIDByKey := make(map[string]int)
	for _, asset := range a.Assets.Peek() {
		existingIDByKey[canonicalAssetPath(asset.Path)] = asset.ID
	}
	assets := append([]VideoAsset(nil), a.Assets.Peek()...)
	tasks := append([]TaskItem(nil), a.Tasks.Peek()...)
	var firstNew int
	var firstExisting int
	for _, rawPath := range paths {
		path := canonicalAssetPath(rawPath)
		if path == "" {
			continue
		}
		if existID, dup := existingIDByKey[path]; dup {
			if firstExisting == 0 {
				firstExisting = existID
			}
			continue
		}
		a.nextAssetID++
		existingIDByKey[path] = a.nextAssetID
		asset := VideoAsset{
			ID:            a.nextAssetID,
			Path:          path,
			Name:          filepath.Base(path),
			Crop:          media.FullCrop(),
			CropAspectIdx: 0,
			Status:        "待读取",
		}
		if firstNew == 0 {
			firstNew = asset.ID
		}
		assets = append(assets, asset)
		a.nextTaskID++
		tasks = append(tasks, TaskItem{
			ID:     a.nextTaskID,
			Title:  "读取视频",
			Path:   path,
			Status: TaskQueued,
		})
	}
	if len(assets) == 0 {
		return
	}
	if firstNew != 0 {
		a.Assets.Set(assets)
		a.Tasks.Set(tasks)
		if len(assets) > 1 && a.QueueDrawerOpen != nil {
			a.QueueDrawerOpen.Set(true)
		}
		a.ActivateAsset(firstNew)
		return
	}
	if firstExisting != 0 {
		if firstExisting != a.ActiveAssetID.Peek() {
			a.ActivateAsset(firstExisting)
			a.StatusText.Set("该视频已在队列中，已为你切换。")
		} else {
			a.StatusText.Set("该视频已在队列中。")
		}
	}
}

func (a *AppState) ActivateAsset(id int) {
	if id == 0 {
		return
	}
	if a.ExportRunning.Peek() && id != a.ActiveAssetID.Peek() {
		a.QueueSelectedID.Set(a.ActiveAssetID.Peek())
		a.StatusText.Set("正在导出中，请等待完成或取消后再切换视频。")
		return
	}
	for _, asset := range a.Assets.Peek() {
		if asset.ID != id {
			continue
		}
		if id == a.ActiveAssetID.Peek() && asset.Path == a.InputPath.Peek() && a.VideoInfo.Peek() != nil {
			return
		}
		a.saveActiveAsset()
		a.ActiveAssetID.Set(id)
		a.QueueSelectedID.Set(id)
		a.loadAsset(asset)
		return
	}
}

func (a *AppState) RemoveAsset(id int) {
	if id == 0 {
		return
	}
	if a.ExportRunning.Peek() && id == a.ActiveAssetID.Peek() {
		a.StatusText.Set("当前视频正在导出，暂无法从队列移除。")
		return
	}
	assets := a.Assets.Peek()
	idx := -1
	for i, asset := range assets {
		if asset.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	wasActive := id == a.ActiveAssetID.Peek()
	next := make([]VideoAsset, 0, len(assets)-1)
	next = append(next, assets[:idx]...)
	next = append(next, assets[idx+1:]...)
	a.Assets.Set(next)
	if !wasActive {
		return
	}
	if len(next) > 0 {
		pick := idx
		if pick >= len(next) {
			pick = len(next) - 1
		}
		a.ActiveAssetID.Set(0)
		a.ActivateAsset(next[pick].ID)
		return
	}
	a.clearActiveAsset()
}

func (a *AppState) clearActiveAsset() {
	a.StopPlayback()
	atomic.AddUint64(&a.slimRunSeq, 1)
	a.cancelField(&a.loadCancel)
	a.cancelField(&a.frameCancel)
	a.cancelField(&a.filmstripCancel)
	a.cancelField(&a.waveformCancel)
	a.cancelField(&a.keyframeCancel)
	a.cancelField(&a.thumbCancel)
	a.cancelField(&a.slimCancel)
	a.cancelField(&a.slimScanFrameCancel)
	a.cancelField(&a.cropDetectCancel)
	a.DetectingCrop.Set(false)
	a.SlimRunning.Set(false)
	a.SlimProgress.Set(0)
	a.SlimPlan.Set(nil)
	a.SlimScan.Set(nil)
	a.SlimScanFrame.Set(nil)
	a.SlimConfirmOpen.Set(false)
	a.SlimAnalysis.Set("")
	a.SlimStatus.Set("")
	if old := a.NativePlayer.Peek(); old != nil {
		old.Close()
		a.NativePlayer.Set(nil)
	}
	a.UseNativePlayer.Set(false)
	a.FallbackFrame.Set(nil)
	a.Filmstrip.Set(nil)
	a.Waveform.Set(nil)
	a.Keyframes.Set(nil)
	a.StartThumb.Set(nil)
	a.EndThumb.Set(nil)
	a.editMediaForPath = ""
	a.InputPath.Set("")
	a.ActiveAssetID.Set(0)
	a.QueueSelectedID.Set(0)
	a.VideoInfo.Set(nil)
	a.Segments.Set(nil)
	a.SelectedID.Set(0)
	a.Playhead.Set(0)
	a.InvertSelection.Set(false)
	a.PreviewResultMode.Set(false)
	a.resetHistory()
	a.PendingSplit.Set(nil)
	a.SplitPreview.Set("")
	a.CompEstimate.Set("")
	a.CompStatus.Set("")
	a.CompValid.Set(false)
	a.StatusText.Set("")
}

func (a *AppState) saveActiveAsset() {
	id := a.ActiveAssetID.Peek()
	if id == 0 {
		return
	}
	assets := a.Assets.Peek()
	next := make([]VideoAsset, len(assets))
	copy(next, assets)
	for i := range next {
		if next[i].ID != id {
			continue
		}
		next[i].Segments = append([]media.ClipSegment(nil), a.Segments.Peek()...)
		if seg, _, ok := a.SelectedSegment(); ok {
			next[i].Crop = seg.Crop
		}
		next[i].CropAspectIdx = a.CropAspectIdx.Peek()
		break
	}
	a.Assets.Set(next)
}

func (a *AppState) enqueueTask(title, path string) int {
	a.nextTaskID++
	task := TaskItem{ID: a.nextTaskID, Title: title, Path: path, Status: TaskQueued}
	tasks := append([]TaskItem(nil), a.Tasks.Peek()...)
	tasks = append(tasks, task)
	a.Tasks.Set(tasks)
	return task.ID
}

func (a *AppState) taskIDForPath(title, path string) int {
	for _, task := range a.Tasks.Peek() {
		if task.Title == title && task.Path == path && (task.Status == TaskQueued || task.Status == TaskRunning) {
			return task.ID
		}
	}
	return a.enqueueTask(title, path)
}

func (a *AppState) updateTask(id int, mutate func(*TaskItem)) {
	tasks := a.Tasks.Peek()
	next := make([]TaskItem, len(tasks))
	copy(next, tasks)
	for i := range next {
		if next[i].ID == id {
			mutate(&next[i])
			break
		}
	}
	a.Tasks.Set(next)
}

func (a *AppState) ClearCompletedTasks() {
	tasks := a.Tasks.Peek()
	next := make([]TaskItem, 0, len(tasks))
	for _, task := range tasks {
		if task.Status != TaskDone && task.Status != TaskFailed && task.Status != TaskCancelled {
			next = append(next, task)
		}
	}
	a.Tasks.Set(next)
}

func (a *AppState) LoadVideo(path string) {
	key := canonicalAssetPath(path)
	if key == "" {
		return
	}
	found := 0
	for _, asset := range a.Assets.Peek() {
		if canonicalAssetPath(asset.Path) == key {
			found = asset.ID
			break
		}
	}
	if found == 0 {
		a.AddVideoAssets([]string{key})
		return
	}
	a.ActivateAsset(found)
}

func (a *AppState) loadAsset(asset VideoAsset) {
	path := asset.Path
	if path == "" {
		return
	}
	a.StopPlayback()
	atomic.AddUint64(&a.slimRunSeq, 1)
	a.cancelField(&a.loadCancel)
	a.cancelField(&a.frameCancel)
	a.cancelField(&a.filmstripCancel)
	a.cancelField(&a.waveformCancel)
	a.cancelField(&a.keyframeCancel)
	a.cancelField(&a.thumbCancel)
	a.cancelField(&a.slimCancel)
	a.cancelField(&a.slimScanFrameCancel)
	a.cancelField(&a.cropDetectCancel)
	a.DetectingCrop.Set(false)
	a.SlimRunning.Set(false)
	a.SlimProgress.Set(0)
	a.SlimScan.Set(nil)
	a.SlimScanFrame.Set(nil)
	a.SlimConfirmOpen.Set(false)
	a.SlimAnalysis.Set("")
	a.SlimStatus.Set("")
	a.CompStatus.Set("")

	if old := a.NativePlayer.Peek(); old != nil {
		old.Close()
		a.NativePlayer.Set(nil)
	}
	a.UseNativePlayer.Set(false)
	a.FallbackFrame.Set(nil)
	a.Filmstrip.Set(nil)
	a.Waveform.Set(nil)
	a.Keyframes.Set(nil)
	a.StartThumb.Set(nil)
	a.EndThumb.Set(nil)
	a.editMediaForPath = ""
	a.InputPath.Set(path)
	a.ActiveAssetID.Set(asset.ID)
	a.QueueSelectedID.Set(asset.ID)
	a.lastExportPath.Set("")
	a.VideoInfo.Set(nil)
	a.Segments.Set(append([]media.ClipSegment(nil), asset.Segments...))
	a.SelectedID.Set(0)
	a.InvertSelection.Set(false)
	a.PreviewResultMode.Set(false)
	a.resetHistory()
	a.PendingSplit.Set(nil)
	a.SplitPreview.Set("")
	a.SlimPlan.Set(nil)
	a.TimelineZoom.Set(1.0)
	a.TimelineScroll.Set(0.0)
	a.StatusText.Set("正在读取视频信息…")
	if asset.CropAspectIdx >= 0 {
		a.CropAspectIdx.Set(asset.CropAspectIdx)
	} else {
		a.CropAspectIdx.Set(0)
	}
	taskID := a.taskIDForPath("读取视频", path)
	a.updateTask(taskID, func(task *TaskItem) {
		task.Status = TaskRunning
		task.Detail = "正在读取元数据"
	})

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
				a.updateTask(taskID, func(task *TaskItem) {
					task.Status = TaskFailed
					task.Detail = err.Error()
				})
				return
			}
			infoCopy := info
			a.VideoInfo.Set(&infoCopy)
			assets := a.Assets.Peek()
			assetNext := make([]VideoAsset, len(assets))
			copy(assetNext, assets)
			for i := range assetNext {
				if assetNext[i].ID == asset.ID {
					assetNext[i].Info = &infoCopy
					assetNext[i].Status = "已就绪"
					break
				}
			}
			a.Assets.Set(assetNext)
			a.nextSegmentID = 1
			segments := asset.Segments
			if len(segments) == 0 {
				seg := media.NewSegment(a.nextSegmentID, "片段 1", 0, info.Duration)
				segments = []media.ClipSegment{seg}
			} else {
				for _, seg := range segments {
					if seg.ID > a.nextSegmentID {
						a.nextSegmentID = seg.ID
					}
				}
			}
			a.Segments.Set(append([]media.ClipSegment(nil), segments...))
			selected := segments[0]
			if len(segments) > 0 {
				selected = segments[len(segments)-1]
			}
			a.SelectedID.Set(selected.ID)
			a.syncControlsFromSegment(selected)
			a.Playhead.Set(0)

			if defFmt := normalizeFormatKey(a.DefaultExportFormat.Peek()); defFmt != "" {
				a.ExportFormat.Set(defaultFormatLabel(defFmt))
			} else {
				a.ExportFormat.Set(formatForVideoPath(path))
			}
			if a.OutputDirectory.Peek() == "" {
				if defDir := strings.TrimSpace(a.DefaultOutputDir.Peek()); defDir != "" {
					a.OutputDirectory.Set(defDir)
				} else {
					a.OutputDirectory.Set(filepath.Dir(path))
				}
			}

			if p, openErr := video.Open(path); openErr == nil && p != nil {
				p.Pause()
				p.Seek(0)
				p.SetMuted(a.Muted.Peek())
				p.SetVolume(math.Min(1, selected.Volume))
				p.SetRate(selected.Speed)
				a.NativePlayer.Set(p)
				a.UseNativePlayer.Set(true)
			}

			a.UpdateCompressionEstimate()
			cached := a.cachedMediaFor(path)
			if cached != nil && cached.fallbackFrame != nil {
				a.FallbackFrame.Set(cached.fallbackFrame)
			} else {
				a.extractSingleFrame(0)
			}
			if cached != nil {
				if len(cached.filmstrip) > 0 {
					a.Filmstrip.Set(cached.filmstrip)
				}
				if len(cached.waveform) > 0 {
					a.Waveform.Set(cached.waveform)
				}
				if len(cached.keyframes) > 0 {
					a.Keyframes.Set(cached.keyframes)
				}
			}
			if a.Mode.Peek() == ModeEdit || a.Mode.Peek() == ModeCrop {
				a.ensureEditMediaLoaded()
			}
			a.updateTask(taskID, func(task *TaskItem) {
				task.Status = TaskDone
				task.Progress = 1
				task.Detail = fmt.Sprintf("%d×%d · %s · %s · 已就绪", infoCopy.Width, infoCopy.Height, media.FormatShortTime(infoCopy.Duration), strings.ToUpper(infoCopy.VideoCodec))
			})
			a.StatusText.Set("")
		})
	}()
}

func (a *AppState) cachedMediaFor(path string) *cachedAssetMedia {
	if path == "" {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil
	}
	clean := filepath.Clean(path)
	ent, ok := a.mediaCache[clean]
	if !ok || ent == nil {
		return nil
	}
	if ent.size != st.Size() || ent.modTimeNano != st.ModTime().UnixNano() {
		delete(a.mediaCache, clean)
		return nil
	}
	ent.lastUsed = time.Now()
	return ent
}

func (a *AppState) putCachedMedia(path string, mutate func(*cachedAssetMedia)) {
	if path == "" {
		return
	}
	st, err := os.Stat(path)
	if err != nil {
		return
	}
	clean := filepath.Clean(path)
	ent, ok := a.mediaCache[clean]
	if !ok || ent == nil || ent.size != st.Size() || ent.modTimeNano != st.ModTime().UnixNano() {
		const maxCachedAssets = 8
		if len(a.mediaCache) >= maxCachedAssets {
			var oldestKey string
			var oldestTime time.Time
			first := true
			for k, v := range a.mediaCache {
				if k == clean {
					continue
				}
				if first || v.lastUsed.Before(oldestTime) {
					oldestKey = k
					oldestTime = v.lastUsed
					first = false
				}
			}
			if !first {
				delete(a.mediaCache, oldestKey)
			}
		}
		ent = &cachedAssetMedia{
			size:        st.Size(),
			modTimeNano: st.ModTime().UnixNano(),
		}
		a.mediaCache[clean] = ent
	}
	ent.lastUsed = time.Now()
	mutate(ent)
}

func (a *AppState) ensureEditMediaLoaded() {
	path := a.InputPath.Peek()
	info := a.VideoInfo.Peek()
	if path == "" || info == nil || a.editMediaForPath == path {
		return
	}
	a.editMediaForPath = path
	cached := a.cachedMediaFor(path)
	if cached != nil && len(cached.filmstrip) > 0 {
		a.Filmstrip.Set(cached.filmstrip)
	} else {
		a.loadFilmstripAsync(path, info.Duration)
	}
	if info.HasAudio {
		if cached != nil && len(cached.waveform) > 0 {
			a.Waveform.Set(cached.waveform)
		} else {
			a.loadWaveformAsync(path)
		}
	}
	if cached != nil && len(cached.keyframes) > 0 {
		a.Keyframes.Set(cached.keyframes)
	} else {
		a.loadKeyframesAsync(path)
	}
	if seg, _, ok := a.SelectedSegment(); ok {
		a.refreshStartEndThumbs(seg.Start, seg.End)
	}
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

func (a *AppState) EffectiveExportSegments() []media.ClipSegment {
	segs := a.Segments.Peek()
	info := a.VideoInfo.Peek()
	if info == nil || len(segs) == 0 {
		return nil
	}
	if a.InvertSelection.Peek() {
		return media.InvertSegments(segs, info.Duration)
	}
	return segs
}

func (a *AppState) EffectiveExportSegmentsTracked() []media.ClipSegment {
	segs := a.Segments.Get()
	info := a.VideoInfo.Get()
	invert := a.InvertSelection.Get()
	if info == nil || len(segs) == 0 {
		return nil
	}
	if invert {
		return media.InvertSegments(segs, info.Duration)
	}
	return segs
}

func (a *AppState) captureSnapshot() editSnapshot {
	segs := a.Segments.Peek()
	cp := make([]media.ClipSegment, len(segs))
	copy(cp, segs)
	return editSnapshot{
		Segments:        cp,
		SelectedID:      a.SelectedID.Peek(),
		InvertSelection: a.InvertSelection.Peek(),
	}
}

func snapshotsEqual(x, y editSnapshot) bool {
	if x.SelectedID != y.SelectedID || x.InvertSelection != y.InvertSelection || len(x.Segments) != len(y.Segments) {
		return false
	}
	for i := range x.Segments {
		if x.Segments[i] != y.Segments[i] {
			return false
		}
	}
	return true
}

func (a *AppState) resetHistory() {
	a.undoStack = nil
	a.redoStack = nil
	a.lastUndoTag = ""
	a.txPending = false
	a.CanUndo.Set(false)
	a.CanRedo.Set(false)
}

func (a *AppState) pushSnapshot(snap editSnapshot) {
	const maxUndo = 80
	a.undoStack = append(a.undoStack, snap)
	if len(a.undoStack) > maxUndo {
		a.undoStack = a.undoStack[len(a.undoStack)-maxUndo:]
	}
	a.redoStack = nil
	a.CanUndo.Set(len(a.undoStack) > 0)
	a.CanRedo.Set(false)
}

func (a *AppState) pushUndo() {
	a.lastUndoTag = ""
	a.pushSnapshot(a.captureSnapshot())
}

func (a *AppState) pushUndoTag(tag string) {
	now := time.Now()
	if tag != "" && a.lastUndoTag == tag && now.Sub(a.lastUndoAt) < 600*time.Millisecond {
		a.lastUndoAt = now
		return
	}
	a.lastUndoTag = tag
	a.lastUndoAt = now
	a.pushSnapshot(a.captureSnapshot())
}

func (a *AppState) BeginEditTransaction() {
	if a.txPending {
		return
	}
	a.txPending = true
	a.pushUndo()
}

func (a *AppState) EndEditTransaction(cancelled bool) {
	if !a.txPending {
		return
	}
	a.txPending = false
	if len(a.undoStack) == 0 {
		return
	}
	if cancelled || snapshotsEqual(a.undoStack[len(a.undoStack)-1], a.captureSnapshot()) {
		a.undoStack = a.undoStack[:len(a.undoStack)-1]
		a.CanUndo.Set(len(a.undoStack) > 0)
	}
}

func (a *AppState) applySnapshot(snap editSnapshot) {
	a.StopPlayback()
	cp := make([]media.ClipSegment, len(snap.Segments))
	copy(cp, snap.Segments)
	a.Segments.Set(cp)
	a.SelectedID.Set(snap.SelectedID)
	a.InvertSelection.Set(snap.InvertSelection)
	a.PendingSplit.Set(nil)
	a.SplitPreview.Set("")
	if seg, _, ok := a.SelectedSegment(); ok {
		a.syncControlsFromSegment(seg)
		a.scheduleStartEndThumbs(seg.Start, seg.End)
	}
	a.CropVersion.Update(func(v int) int { return v + 1 })
}

func (a *AppState) Undo() {
	if len(a.undoStack) == 0 {
		return
	}
	a.lastUndoTag = ""
	a.txPending = false
	cur := a.captureSnapshot()
	prev := a.undoStack[len(a.undoStack)-1]
	a.undoStack = a.undoStack[:len(a.undoStack)-1]
	a.redoStack = append(a.redoStack, cur)
	a.applySnapshot(prev)
	a.CanUndo.Set(len(a.undoStack) > 0)
	a.CanRedo.Set(len(a.redoStack) > 0)
}

func (a *AppState) Redo() {
	if len(a.redoStack) == 0 {
		return
	}
	a.lastUndoTag = ""
	a.txPending = false
	cur := a.captureSnapshot()
	next := a.redoStack[len(a.redoStack)-1]
	a.redoStack = a.redoStack[:len(a.redoStack)-1]
	a.undoStack = append(a.undoStack, cur)
	a.applySnapshot(next)
	a.CanUndo.Set(len(a.undoStack) > 0)
	a.CanRedo.Set(len(a.redoStack) > 0)
}

func (a *AppState) OnInvertSelectionChanged() {
	snap := a.captureSnapshot()
	snap.InvertSelection = !snap.InvertSelection
	a.lastUndoTag = ""
	a.pushSnapshot(snap)
	if a.PreviewResultMode.Peek() {
		a.StopPlayback()
	}
}

func (a *AppState) selectSegmentNoSeek(id int) (media.ClipSegment, bool) {
	segs := a.Segments.Peek()
	for _, seg := range segs {
		if seg.ID == id {
			a.SelectedID.Set(id)
			a.syncControlsFromSegment(seg)
			a.refreshStartEndThumbs(seg.Start, seg.End)
			a.CropVersion.Update(func(v int) int { return v + 1 })
			return seg, true
		}
	}
	return media.ClipSegment{}, false
}

func (a *AppState) SelectSegment(id int) {
	a.StopPlayback()
	if seg, ok := a.selectSegmentNoSeek(id); ok {
		a.Seek(seg.Start)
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

func modeToIndex(m Mode) int {
	switch m {
	case ModeCrop:
		return 1
	case ModeCompress:
		return 2
	case ModeSlim:
		return 3
	default:
		return 0
	}
}

func indexToMode(idx int) Mode {
	switch idx {
	case 1:
		return ModeCrop
	case 2:
		return ModeCompress
	case 3:
		return ModeSlim
	default:
		return ModeEdit
	}
}

func (a *AppState) SetModeByIndex(idx int) {
	a.SetMode(indexToMode(idx))
}

func (a *AppState) RightDrawerGet() RightDrawerKind {
	if a.RightDrawer == nil {
		return DrawerNone
	}
	return a.RightDrawer.Get()
}

func (a *AppState) RightDrawerPeek() RightDrawerKind {
	if a.RightDrawer == nil {
		return DrawerNone
	}
	return a.RightDrawer.Peek()
}

func (a *AppState) IsCropActive() bool {
	if a.CropOverlayOpen == nil || !a.CropOverlayOpen.Get() {
		return false
	}
	rd := a.RightDrawerGet()
	return rd != DrawerCompress && rd != DrawerSlim
}

func (a *AppState) IsCropActivePeek() bool {
	if a.CropOverlayOpen == nil || !a.CropOverlayOpen.Peek() {
		return false
	}
	rd := a.RightDrawerPeek()
	return rd != DrawerCompress && rd != DrawerSlim
}

func (a *AppState) ToggleQueueDrawer() {
	if a.QueueDrawerOpen == nil {
		return
	}
	a.QueueDrawerOpen.Set(!a.QueueDrawerOpen.Peek())
}

func (a *AppState) ToggleQueueDrawerPinned() {
	if a.QueueDrawerPinned == nil {
		return
	}
	a.QueueDrawerPinned.Set(!a.QueueDrawerPinned.Peek())
	a.persistSettings()
}

func (a *AppState) ToggleRightDrawerPinned() {
	if a.RightDrawerPinned == nil {
		return
	}
	a.RightDrawerPinned.Set(!a.RightDrawerPinned.Peek())
	a.persistSettings()
}

func (a *AppState) ToggleCropOverlay() {
	if a.CropOverlayOpen == nil {
		return
	}
	rd := a.RightDrawerPeek()
	if rd == DrawerCompress || rd == DrawerSlim {
		a.SetMode(ModeCrop)
		return
	}
	next := !a.CropOverlayOpen.Peek()
	a.CropOverlayOpen.Set(next)
	if next {
		a.Mode.Set(ModeCrop)
		a.ModeIdx.Set(modeToIndex(ModeCrop))
		a.ensureEditMediaLoaded()
		a.CropVersion.Update(func(v int) int { return v + 1 })
	} else {
		a.Mode.Set(ModeEdit)
		a.ModeIdx.Set(modeToIndex(ModeEdit))
	}
}

func (a *AppState) ToggleRightDrawer(kind RightDrawerKind) {
	if a.RightDrawer == nil {
		return
	}
	if a.RightDrawer.Peek() == kind {
		a.RightDrawer.Set(DrawerNone)
		if kind == DrawerCompress || kind == DrawerSlim {
			a.SlimConfirmOpen.Set(false)
			if a.CropOverlayOpen != nil && a.CropOverlayOpen.Peek() {
				a.Mode.Set(ModeCrop)
				a.ModeIdx.Set(modeToIndex(ModeCrop))
			} else {
				a.Mode.Set(ModeEdit)
				a.ModeIdx.Set(modeToIndex(ModeEdit))
			}
			a.ensureEditMediaLoaded()
		}
		return
	}
	switch kind {
	case DrawerCompress:
		a.SetMode(ModeCompress)
	case DrawerSlim:
		a.SetMode(ModeSlim)
	case DrawerSegments:
		a.RightDrawer.Set(DrawerSegments)
		if a.Mode.Peek() == ModeCompress || a.Mode.Peek() == ModeSlim {
			a.SlimConfirmOpen.Set(false)
			if a.CropOverlayOpen != nil && a.CropOverlayOpen.Peek() {
				a.Mode.Set(ModeCrop)
				a.ModeIdx.Set(modeToIndex(ModeCrop))
			} else {
				a.Mode.Set(ModeEdit)
				a.ModeIdx.Set(modeToIndex(ModeEdit))
			}
			a.ensureEditMediaLoaded()
		}
	default:
		a.RightDrawer.Set(DrawerNone)
	}
}

func (a *AppState) CloseOverlayDrawers() {
	if a.QueueDrawerOpen != nil && a.QueueDrawerOpen.Peek() && (a.QueueDrawerPinned == nil || !a.QueueDrawerPinned.Peek()) {
		a.QueueDrawerOpen.Set(false)
	}
	if a.RightDrawer != nil && a.RightDrawer.Peek() != DrawerNone && (a.RightDrawerPinned == nil || !a.RightDrawerPinned.Peek()) {
		prev := a.RightDrawer.Peek()
		a.RightDrawer.Set(DrawerNone)
		if prev == DrawerCompress || prev == DrawerSlim {
			a.SlimConfirmOpen.Set(false)
			if a.CropOverlayOpen != nil && a.CropOverlayOpen.Peek() {
				a.Mode.Set(ModeCrop)
				a.ModeIdx.Set(modeToIndex(ModeCrop))
			} else {
				a.Mode.Set(ModeEdit)
				a.ModeIdx.Set(modeToIndex(ModeEdit))
			}
			a.ensureEditMediaLoaded()
		}
	}
}

func (a *AppState) SetMode(m Mode) {
	idx := modeToIndex(m)
	if a.ModeIdx.Peek() != idx {
		a.ModeIdx.Set(idx)
	}
	switch m {
	case ModeEdit:
		if a.RightDrawer != nil && (a.RightDrawer.Peek() == DrawerCompress || a.RightDrawer.Peek() == DrawerSlim) {
			a.RightDrawer.Set(DrawerNone)
		}
		if a.CropOverlayOpen != nil {
			a.CropOverlayOpen.Set(false)
		}
	case ModeCrop:
		if a.RightDrawer != nil && (a.RightDrawer.Peek() == DrawerCompress || a.RightDrawer.Peek() == DrawerSlim) {
			a.RightDrawer.Set(DrawerNone)
		}
		if a.CropOverlayOpen != nil {
			a.CropOverlayOpen.Set(true)
		}
	case ModeCompress:
		if a.RightDrawer != nil {
			a.RightDrawer.Set(DrawerCompress)
		}
	case ModeSlim:
		if a.RightDrawer != nil {
			a.RightDrawer.Set(DrawerSlim)
		}
	}
	if a.Mode.Peek() == m {
		if m == ModeCrop {
			a.CropVersion.Update(func(v int) int { return v + 1 })
		}
		return
	}
	if m == ModeCompress || m == ModeSlim {
		a.StopPlayback()
	}
	if m != ModeSlim {
		a.SlimConfirmOpen.Set(false)
	}
	a.Mode.Set(m)
	if m == ModeEdit || m == ModeCrop {
		a.ensureEditMediaLoaded()
	}
	if m == ModeCompress {
		a.UpdateCompressionEstimate()
	}
	if m == ModeSlim {
		a.ensureSlimFilmstripLoaded()
	}
	if m == ModeCrop {
		a.CropVersion.Update(func(v int) int { return v + 1 })
	}
}

func (a *AppState) ensureSlimFilmstripLoaded() {
	path := a.InputPath.Peek()
	info := a.VideoInfo.Peek()
	if path == "" || info == nil || len(a.Filmstrip.Peek()) > 0 {
		return
	}
	if cached := a.cachedMediaFor(path); cached != nil && len(cached.filmstrip) > 0 {
		a.Filmstrip.Set(cached.filmstrip)
		return
	}
	a.loadFilmstripAsync(path, info.Duration)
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

// ScrubSeek provides responsive timeline scrubbing without spawning an FFmpeg
// decode storm on every pointer-move event. In fallback mode it shows the nearest
// cached filmstrip frame immediately and throttles exact frame decoding.
func (a *AppState) ScrubSeek(seconds float64) {
	info := a.VideoInfo.Peek()
	if info == nil {
		return
	}
	seconds = clampF(seconds, 0, info.Duration)
	a.Playhead.Set(seconds)
	if a.UseNativePlayer.Peek() {
		if p := a.NativePlayer.Peek(); p != nil {
			p.Seek(time.Duration(seconds * float64(time.Second)))
			return
		}
	}
	if bmp := a.NearestFilmFrame(seconds); bmp != nil {
		a.FallbackFrame.Set(bmp)
	}
	now := time.Now()
	if now.Sub(a.lastScrubDecode) >= 75*time.Millisecond {
		a.lastScrubDecode = now
		a.extractSingleFrame(seconds)
	}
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
			if seconds <= 0.05 && a.InputPath.Peek() == path {
				a.putCachedMedia(path, func(ent *cachedAssetMedia) {
					ent.fallbackFrame = bmp
				})
			}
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

func (a *AppState) TogglePreviewResult() {
	if a.IsPlaying.Peek() && a.PreviewResultMode.Peek() {
		a.StopPlayback()
		return
	}
	a.PlayResultSequence()
}

func (a *AppState) PlayResultSequence() {
	info := a.VideoInfo.Peek()
	plan := a.EffectiveExportSegments()
	if info == nil || len(plan) == 0 {
		a.StatusText.Set("当前没有可预览的导出片段。")
		return
	}
	a.StopPlayback()

	pos := a.Playhead.Peek()
	startIdx := 0
	startPos := plan[0].Start
	for i, seg := range plan {
		if pos >= seg.Start && pos < seg.End-0.02 {
			startIdx = i
			startPos = pos
			break
		}
	}

	a.PreviewSegIndex.Set(startIdx)
	a.PreviewResultMode.Set(true)
	a.Playhead.Set(startPos)
	a.IsPlaying.Set(true)

	curSeg := plan[startIdx]
	if a.UseNativePlayer.Peek() {
		if p := a.NativePlayer.Peek(); p != nil {
			p.SetRate(curSeg.Speed)
			p.SetVolume(math.Min(1, curSeg.Volume))
			p.SetMuted(a.Muted.Peek())
			a.seekGuard.Arm(startPos, curSeg.Speed, time.Now())
			if shouldIssueNativeSeek(p.Position().Seconds(), startPos, p.Ended()) {
				p.Seek(time.Duration(startPos * float64(time.Second)))
			}
			p.Play()
			a.startNativePlaybackClock()
			return
		}
	}
	a.playFallbackSequence(plan, startIdx, startPos)
}

func (a *AppState) PlayFromCurrent() {
	info := a.VideoInfo.Peek()
	if info == nil {
		return
	}
	plan := resolvePlaybackPlan(a.Playhead.Peek(), info.Duration, a.Segments.Peek(), a.SelectedID.Peek())
	if !plan.Valid {
		return
	}
	if plan.SelectSegmentID != 0 {
		a.selectSegmentNoSeek(plan.SelectSegmentID)
	}
	a.PreviewResultMode.Set(false)
	pos := plan.StartPos
	if math.Abs(pos-a.Playhead.Peek()) > 1e-6 {
		a.Playhead.Set(pos)
	}
	a.activePlayEnd = plan.EndPos
	a.activePlayLoopStart = plan.LoopStart
	a.activePlaySegID = plan.SegmentID
	a.IsPlaying.Set(true)
	rate := plan.Speed
	if a.shuttleRate > 0 {
		rate = a.shuttleRate
	}

	if a.UseNativePlayer.Peek() {
		if p := a.NativePlayer.Peek(); p != nil {
			p.SetRate(rate)
			p.SetVolume(math.Min(1, plan.Volume))
			p.SetMuted(a.Muted.Peek())
			a.seekGuard.Arm(pos, rate, time.Now())
			if shouldIssueNativeSeek(p.Position().Seconds(), pos, p.Ended()) {
				p.Seek(time.Duration(pos * float64(time.Second)))
			}
			p.Play()
			a.startNativePlaybackClock()
			return
		}
	}

	playSeg := media.ClipSegment{
		ID:     plan.SegmentID,
		Start:  pos,
		End:    plan.EndPos,
		Speed:  rate,
		Volume: plan.Volume,
	}
	a.playFallbackSequence([]media.ClipSegment{playSeg}, 0, pos)
}

func (a *AppState) playFallbackSequence(plan []media.ClipSegment, startIdx int, startPos float64) {
	a.cancelField(&a.playCancel)
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.playCancel, cancel)
	path := a.InputPath.Peek()
	planCopy := append([]media.ClipSegment(nil), plan...)

	go func() {
		idx := startIdx
		curStart := startPos
		for idx < len(planCopy) {
			seg := planCopy[idx]
			speed := math.Max(0.25, seg.Speed)
			cur := curStart
			frameStep := speed / 15.0
			interval := time.Second / 15
			err := media.StreamPreviewFrames(ctx, path, curStart, math.Max(0.04, seg.End-curStart), speed, func(jpegBytes []byte) bool {
				if ctx.Err() != nil {
					return false
				}
				bmp, decErr := ui.DecodeBitmap(jpegBytes)
				if decErr == nil {
					nextPos := math.Min(seg.End, cur+frameStep)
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
			if ctx.Err() != nil {
				return
			}
			if err != nil && !errors.Is(err, context.Canceled) {
				a.post(func() {
					a.StatusText.Set(err.Error())
					a.StopPlayback()
				})
				return
			}
			idx++
			if idx < len(planCopy) {
				curStart = planCopy[idx].Start
				nextIdx := idx
				a.post(func() {
					a.PreviewSegIndex.Set(nextIdx)
					a.Playhead.Set(curStart)
				})
			}
		}
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			if a.LoopSegment.Peek() && a.IsPlaying.Peek() {
				if a.PreviewResultMode.Peek() {
					a.PlayResultSequence()
					return
				}
				loopStart := a.activePlayLoopStart
				a.Playhead.Set(loopStart)
				a.IsPlaying.Set(false)
				a.PlayFromCurrent()
				return
			}
			a.StopPlayback()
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
			if p == nil {
				a.StopPlayback()
				return
			}
			rawPos := p.Position().Seconds()
			rawEnded := p.Ended()
			pos, _, ignoreEnded := a.seekGuard.Resolve(rawPos, rawEnded, time.Now())
			ended := rawEnded && !ignoreEnded

			if a.PreviewResultMode.Peek() {
				plan := a.EffectiveExportSegments()
				idx := a.PreviewSegIndex.Peek()
				if len(plan) == 0 || idx < 0 || idx >= len(plan) {
					a.StopPlayback()
					return
				}
				cur := plan[idx]
				if pos >= cur.End-0.01 || ended {
					if idx+1 < len(plan) {
						nextIdx := idx + 1
						a.PreviewSegIndex.Set(nextIdx)
						next := plan[nextIdx]
						p.SetRate(next.Speed)
						p.SetVolume(math.Min(1, next.Volume))
						a.seekGuard.Arm(next.Start, next.Speed, time.Now())
						p.Seek(time.Duration(next.Start * float64(time.Second)))
						p.Play()
						a.Playhead.Set(next.Start)
						schedule()
						return
					}
					if a.LoopSegment.Peek() {
						a.PreviewSegIndex.Set(0)
						first := plan[0]
						p.SetRate(first.Speed)
						p.SetVolume(math.Min(1, first.Volume))
						a.seekGuard.Arm(first.Start, first.Speed, time.Now())
						p.Seek(time.Duration(first.Start * float64(time.Second)))
						p.Play()
						a.Playhead.Set(first.Start)
						schedule()
						return
					}
					p.Pause()
					a.seekGuard.Clear()
					a.Playhead.Set(cur.End)
					a.PreviewResultMode.Set(false)
					a.IsPlaying.Set(false)
					return
				}
				a.Playhead.Set(pos)
				schedule()
				return
			}

			endPos := a.activePlayEnd
			loopStart := a.activePlayLoopStart
			loopRate := 1.0
			if a.activePlaySegID != 0 {
				for _, seg := range a.Segments.Peek() {
					if seg.ID == a.activePlaySegID {
						endPos = seg.End
						loopStart = seg.Start
						loopRate = math.Max(0.25, seg.Speed)
						break
					}
				}
			}
			if endPos <= 0 {
				if info := a.VideoInfo.Peek(); info != nil {
					endPos = info.Duration
				}
			}
			if endPos <= 0 {
				a.StopPlayback()
				return
			}
			if a.shuttleRate > 0 {
				loopRate = a.shuttleRate
			}
			if pos >= endPos-0.01 || ended {
				if a.LoopSegment.Peek() {
					a.seekGuard.Arm(loopStart, loopRate, time.Now())
					p.Seek(time.Duration(loopStart * float64(time.Second)))
					p.Play()
					a.Playhead.Set(loopStart)
					schedule()
					return
				}
				p.Pause()
				a.seekGuard.Clear()
				a.Playhead.Set(endPos)
				a.shuttleRate = 0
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
	a.seekGuard.Clear()
	a.cancelField(&a.playCancel)
	if p := a.NativePlayer.Peek(); p != nil {
		p.Pause()
	}
	a.shuttleRate = 0
	a.PreviewResultMode.Set(false)
	a.IsPlaying.Set(false)
}

func (a *AppState) ShuttlePause() {
	a.StopPlayback()
}

func (a *AppState) ShuttleForward() {
	if a.VideoInfo.Peek() == nil {
		return
	}
	if !a.IsPlaying.Peek() || a.PreviewResultMode.Peek() {
		a.StopPlayback()
		a.shuttleRate = 1.0
		a.PlayFromCurrent()
		return
	}
	switch {
	case a.shuttleRate < 1.5:
		a.shuttleRate = 2.0
	case a.shuttleRate < 3.5:
		a.shuttleRate = 4.0
	default:
		a.shuttleRate = 4.0
	}
	if a.UseNativePlayer.Peek() {
		if p := a.NativePlayer.Peek(); p != nil {
			p.SetRate(a.shuttleRate)
			return
		}
	}
	a.PlayFromCurrent()
}

func (a *AppState) ShuttleBackward() {
	info := a.VideoInfo.Peek()
	if info == nil {
		return
	}
	a.StopPlayback()
	now := time.Now()
	if now.Sub(a.lastRewindAt) < 400*time.Millisecond {
		a.rewindStep = math.Min(4.0, a.rewindStep*1.5)
	} else {
		a.rewindStep = 1.0
	}
	a.lastRewindAt = now
	a.Seek(clampF(a.Playhead.Peek()-a.rewindStep, 0, info.Duration))
}

func (a *AppState) JumpKeyframe(next bool) {
	info := a.VideoInfo.Peek()
	if info == nil {
		return
	}
	kfs := a.Keyframes.Peek()
	if len(kfs) == 0 {
		a.StepFrame(next)
		return
	}
	a.StopPlayback()
	cur := a.Playhead.Peek()
	const eps = 0.025
	if next {
		idx := sort.SearchFloat64s(kfs, cur+eps)
		if idx < len(kfs) {
			a.Seek(kfs[idx])
			return
		}
		a.Seek(info.Duration)
		return
	}
	idx := sort.SearchFloat64s(kfs, cur-eps)
	if idx > 0 {
		a.Seek(kfs[idx-1])
		return
	}
	a.Seek(0)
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
	if info == nil {
		return
	}
	a.StopPlayback()
	fps := math.Max(1, info.FrameRate)
	cur := a.Playhead.Peek()
	frameIdx := math.Round(cur * fps)
	if next {
		frameIdx++
	} else {
		frameIdx--
	}
	target := clampF(frameIdx/fps, 0, info.Duration)
	a.Seek(target)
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
	if math.Abs(start-seg.Start) < 1e-6 && math.Abs(end-seg.End) < 1e-6 {
		return
	}
	a.pushUndoTag("nudge")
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
	if ph >= seg.End-0.04 || math.Abs(ph-seg.Start) < 1e-6 {
		return
	}
	a.pushUndo()
	a.SetSegmentRange(seg.ID, ph, seg.End)
}

func (a *AppState) SetSegmentEndAtPlayhead() {
	seg, _, ok := a.SelectedSegment()
	if !ok {
		return
	}
	ph := a.Playhead.Peek()
	if ph <= seg.Start+0.04 || math.Abs(ph-seg.End) < 1e-6 {
		return
	}
	a.pushUndo()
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
				if bmp := a.NearestFilmFrame(start); bmp != nil {
					a.StartThumb.Set(bmp)
				}
				if bmp := a.NearestFilmFrame(end); bmp != nil {
					a.EndThumb.Set(bmp)
				}
				a.scheduleStartEndThumbs(start, end)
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
	if math.Abs(st-seg.Start) < 1e-6 && math.Abs(en-seg.End) < 1e-6 {
		return
	}
	a.pushUndoTag("time-input")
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
	if cur, _, ok := a.SelectedSegment(); ok {
		if cur.Speed == sp && cur.Rotation == rot && cur.Mirror == mirror &&
			math.Abs(cur.Volume-vol) < 1e-6 && math.Abs(cur.FadeIn-fadeIn) < 1e-6 && math.Abs(cur.FadeOut-fadeOut) < 1e-6 {
			return
		}
	}
	a.pushUndoTag("settings")
	a.updateSelectedSegment(func(seg *media.ClipSegment) {
		seg.Speed = sp
		seg.Rotation = rot
		seg.Mirror = mirror
		seg.Volume = vol
		seg.FadeIn = fadeIn
		seg.FadeOut = fadeOut
	})
	a.ensureCompatibleExportMode()
}

func (a *AppState) SetSelectedCrop(crop media.CropRect) {
	crop = crop.Clamp()
	a.updateSelectedSegment(func(seg *media.ClipSegment) {
		seg.Crop = crop
	})
	a.applySharedCrop(crop, a.CropAspectIdx.Peek(), a.sharedCropAspect(crop))
	a.CropVersion.Update(func(v int) int { return v + 1 })
	if !crop.IsFull() {
		a.ensureCompatibleExportMode()
	}
}

func (a *AppState) OnRotationModeChanged() {
	a.ensureCompatibleExportMode()
}

func (a *AppState) OnExportSettingsChanged() {
	info := a.VideoInfo.Peek()
	seg, _, ok := a.SelectedSegment()
	if info == nil || !ok {
		return
	}
	if seg.Rotation != 0 || seg.HasCopyConflicts() {
		a.ensureCompatibleExportMode()
	}
}

func (a *AppState) RotationHintTracked() string {
	info := a.VideoInfo.Get()
	seg, _, ok := a.SelectedSegmentTracked()
	if info == nil || !ok || seg.Rotation == 0 {
		return ""
	}
	format := "mp4"
	if a.ExportFormat != nil {
		f := strings.ToLower(a.ExportFormat.Get())
		if f == "mov" || f == "mkv" {
			format = f
		}
	}
	fastCopy := true
	if a.ExportMode != nil {
		fastCopy = a.ExportMode.Get() == "快速复制"
	}
	rotMode := media.RotationModeAuto
	if a.RotationMode != nil {
		rotMode = parseRotationModeLabel(a.RotationMode.Get())
	}
	dec := media.EvaluateRotation(*info, seg, format, media.ExportOptions{
		FastCopy:     fastCopy,
		RotationMode: rotMode,
	})
	return dec.Reason
}

func describeSegmentCopyConflicts(seg media.ClipSegment) []string {
	var edits []string
	if !seg.Crop.IsFull() {
		edits = append(edits, "画面裁剪")
	}
	if seg.Mirror {
		edits = append(edits, "水平镜像")
	}
	if math.Abs(seg.Speed-1) > 1e-6 {
		edits = append(edits, "变速")
	}
	if seg.FadeIn > 0 || seg.FadeOut > 0 {
		edits = append(edits, "淡入淡出")
	}
	if math.Abs(seg.Volume-1) > 1e-6 {
		edits = append(edits, "音量调整")
	}
	return edits
}

func (a *AppState) ensureCompatibleExportMode() {
	info := a.VideoInfo.Peek()
	seg, _, ok := a.SelectedSegment()
	if info == nil || !ok {
		return
	}
	format := "mp4"
	if a.ExportFormat != nil {
		f := strings.ToLower(a.ExportFormat.Peek())
		if f == "mov" || f == "mkv" {
			format = f
		}
	}
	fastCopy := a.ExportMode != nil && a.ExportMode.Peek() == "快速复制"
	rotMode := media.RotationModeAuto
	if a.RotationMode != nil {
		rotMode = parseRotationModeLabel(a.RotationMode.Peek())
	}

	if seg.Rotation != 0 {
		dec := media.EvaluateRotation(*info, seg, format, media.ExportOptions{
			FastCopy:     fastCopy,
			RotationMode: rotMode,
		})
		if dec.Path == media.RotationPathMetadata {
			a.StatusText.Set(dec.Reason + "。")
			return
		}
		if fastCopy {
			a.ExportMode.Set("精确导出")
			switch dec.ReasonCode {
			case "mkv_container":
				a.StatusText.Set("MKV 容器不支持通用无损旋转标记，已切换为“精确导出”（真旋转重编码）；若需不重编码秒出，请将输出格式改为 MP4 或 MOV。")
			case "user_compat":
				a.StatusText.Set("已选择“真旋转（兼容所有播放器）”，导出方式已自动切换为“精确导出”。")
			default:
				a.StatusText.Set(dec.Reason + "，导出方式已自动切换为“精确导出”。")
			}
			return
		}
		a.StatusText.Set("当前旋转导出路径：" + dec.Reason + "。")
		return
	}

	if fastCopy && seg.HasCopyConflicts() {
		a.ExportMode.Set("精确导出")
		edits := describeSegmentCopyConflicts(seg)
		if len(edits) > 0 {
			a.StatusText.Set(fmt.Sprintf("已应用%s，导出方式已自动切换为“精确导出”。", strings.Join(edits, "、")))
		} else {
			a.StatusText.Set("当前片段需要重编码，导出方式已自动切换为“精确导出”。")
		}
	}
}

func (a *AppState) ResetCrop() {
	if seg, _, ok := a.SelectedSegment(); ok && !seg.Crop.IsFull() {
		a.pushUndo()
	}
	a.CropAspectIdx.Set(0)
	a.SetSelectedCrop(media.FullCrop())
	a.StatusText.Set("已重置当前片段裁剪选区。")
}

func (a *AppState) AutoDetectCrop() {
	if a.DetectingCrop.Peek() {
		return
	}
	path := a.InputPath.Peek()
	info := a.VideoInfo.Peek()
	if path == "" || info == nil {
		return
	}
	infoCopy := *info
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	a.setCancel(&a.cropDetectCancel, cancel)
	a.DetectingCrop.Set(true)
	a.StatusText.Set("正在自动检测黑边…")

	go func() {
		rect, detected, err := media.DetectBlackBorders(ctx, path, infoCopy)
		a.post(func() {
			a.DetectingCrop.Set(false)
			a.clearCancel(&a.cropDetectCancel)
			if a.InputPath.Peek() != path {
				return
			}
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					a.StatusText.Set("自动黑边检测失败：" + err.Error())
				}
				return
			}
			if !detected {
				a.StatusText.Set("未检测到明显黑边，保持完整画面。")
				return
			}
			a.pushUndo()
			a.CropAspectIdx.Set(0)
			a.SetSelectedCrop(rect)
			w, h := media.EffectiveCropSize(rect, infoCopy)
			a.StatusText.Set(fmt.Sprintf("已自动去除黑边：%d × %d（可拖动微调或撤销）。", w, h))
		})
	}()
}

func (a *AppState) sharedCropAspect(crop media.CropRect) float64 {
	if a.CropAspectIdx.Peek() > 0 {
		return a.AspectRatioValue()
	}
	info := a.VideoInfo.Peek()
	if info == nil {
		return 0
	}
	return media.CropAspect(crop, *info)
}

func (a *AppState) applySharedCrop(crop media.CropRect, aspectIdx int, aspect float64) {
	if !a.SharedCrop.Peek() {
		return
	}
	active := a.ActiveAssetID.Peek()
	assets := a.Assets.Peek()
	next := make([]VideoAsset, len(assets))
	copy(next, assets)
	for i := range next {
		if next[i].ID == active {
			next[i].Crop = crop
			next[i].CropAspectIdx = aspectIdx
			continue
		}
		assetCrop := crop
		if next[i].Info != nil {
			assetCrop = media.CropRectForAspect(*next[i].Info, crop, aspect)
		}
		next[i].Crop = assetCrop
		next[i].CropAspectIdx = aspectIdx
		if len(next[i].Segments) > 0 {
			segments := make([]media.ClipSegment, len(next[i].Segments))
			copy(segments, next[i].Segments)
			for j := range segments {
				segments[j].Crop = assetCrop
			}
			next[i].Segments = segments
		}
	}
	a.Assets.Set(next)
}

func (a *AppState) SyncCropNow() {
	if !a.SharedCrop.Peek() {
		return
	}
	seg, _, ok := a.SelectedSegment()
	if !ok {
		return
	}
	a.applySharedCrop(seg.Crop, a.CropAspectIdx.Peek(), a.sharedCropAspect(seg.Crop))
	a.StatusText.Set("裁剪比例已同步到视频队列。")
}

func (a *AppState) AspectRatioValue() float64 {
	idx := a.CropAspectIdx.Peek()
	info := a.VideoInfo.Peek()
	switch idx {
	case 1:
		if info != nil && info.Height > 0 {
			rot := 0
			if seg, _, ok := a.SelectedSegment(); ok {
				rot = seg.Rotation
			}
			dw, dh := previewDisplayDimensions(*info, rot)
			if dh > 0 {
				return dw / dh
			}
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
		crop := media.FullCrop()
		aspect := 0.0
		if seg, _, ok := a.SelectedSegment(); ok {
			crop = seg.Crop
			if info != nil {
				aspect = media.CropAspect(crop, *info)
			}
		}
		a.applySharedCrop(crop, idx, aspect)
		a.CropVersion.Update(func(v int) int { return v + 1 })
		return
	}
	target := a.AspectRatioValue()
	if target <= 0 {
		return
	}
	rot := 0
	mirror := false
	if seg, _, ok := a.SelectedSegment(); ok {
		rot = seg.Rotation
		mirror = seg.Mirror
	}
	dispW, dispH := previewDisplayDimensions(*info, rot)
	dispAspect := dispW / math.Max(1, dispH)
	var w, h float64
	if target > dispAspect {
		w = 1.0
		h = dispAspect / target
	} else {
		h = 1.0
		w = target / dispAspect
	}
	a.pushUndo()
	if idx == 1 {
		a.SetSelectedCrop(media.FullCrop())
		return
	}
	x := (1.0 - w) / 2.0
	y := (1.0 - h) / 2.0
	srcCrop := displayCropToSource(media.CropRect{X: x, Y: y, W: w, H: h}, rot, mirror)
	a.SetSelectedCrop(srcCrop)
}

func (a *AppState) AddSegment() {
	info := a.VideoInfo.Peek()
	segs := a.Segments.Peek()
	if info == nil || len(segs) >= 100 {
		return
	}
	a.pushUndo()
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
	a.pushUndo()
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
	a.pushUndo()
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
	a.pushUndo()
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
	a.pushUndo()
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

func (a *AppState) loadWaveformAsync(path string) {
	a.cancelField(&a.waveformCancel)
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.waveformCancel, cancel)

	go func() {
		peaks, err := media.ExtractWaveform(ctx, path, 480)
		if err != nil || ctx.Err() != nil || len(peaks) == 0 {
			return
		}
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			a.Waveform.Set(peaks)
			if a.InputPath.Peek() == path {
				a.putCachedMedia(path, func(ent *cachedAssetMedia) {
					ent.waveform = peaks
				})
			}
		})
	}()
}

func (a *AppState) loadKeyframesAsync(path string) {
	a.cancelField(&a.keyframeCancel)
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.keyframeCancel, cancel)

	go func() {
		kfs, err := media.ListKeyframes(ctx, path)
		if err != nil || ctx.Err() != nil || len(kfs) == 0 {
			return
		}
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			a.Keyframes.Set(kfs)
			if a.InputPath.Peek() == path {
				a.putCachedMedia(path, func(ent *cachedAssetMedia) {
					ent.keyframes = kfs
				})
			}
		})
	}()
}

func (a *AppState) scheduleStartEndThumbs(start, end float64) {
	if a.thumbDebounceCancel != nil {
		a.thumbDebounceCancel()
		a.thumbDebounceCancel = nil
	}
	if a.ctx == nil {
		a.refreshStartEndThumbs(start, end)
		return
	}
	a.thumbDebounceCancel = a.ctx.After(120*time.Millisecond, func() {
		a.thumbDebounceCancel = nil
		a.refreshStartEndThumbs(start, end)
	})
}

func (a *AppState) loadFilmstripAsync(path string, duration float64) {
	a.cancelField(&a.filmstripCancel)
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.filmstripCancel, cancel)

	go func() {
		const targetFrames = 18
		type yuvEntry struct {
			at  float64
			img *ui.YUVImage
		}
		if reader, err := video.NewReader(path, video.ReaderOptions{MaxWidth: 220}); err == nil {
			defer reader.Close()
			var yuvs []yuvEntry
			_ = reader.Keyframes(func(img *ui.YUVImage, at time.Duration) bool {
				if ctx.Err() != nil {
					return false
				}
				if img != nil {
					yuvs = append(yuvs, yuvEntry{at: at.Seconds(), img: img})
				}
				return true
			})
			if len(yuvs) > targetFrames {
				sampled := make([]yuvEntry, 0, targetFrames)
				for i := 0; i < targetFrames; i++ {
					idx := int(math.Round(float64(i) * float64(len(yuvs)-1) / float64(targetFrames-1)))
					sampled = append(sampled, yuvs[idx])
				}
				yuvs = sampled
			}
			if len(yuvs) < 2 && ctx.Err() == nil {
				yuvs = yuvs[:0]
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
					yuvs = append(yuvs, yuvEntry{at: t, img: img})
				}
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
					if a.InputPath.Peek() == path {
						a.putCachedMedia(path, func(ent *cachedAssetMedia) {
							ent.filmstrip = frames
						})
					}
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
				if a.InputPath.Peek() == path {
					a.putCachedMedia(path, func(ent *cachedAssetMedia) {
						ent.filmstrip = frames
					})
				}
			})
		}
	}()
}

func (a *AppState) refreshStartEndThumbs(start, end float64) {
	path := a.InputPath.Peek()
	if path == "" {
		return
	}
	endThumbAt := math.Max(0, end-0.04)
	if info := a.VideoInfo.Peek(); info != nil {
		fps := info.FrameRate
		if fps <= 0 {
			fps = 25
		}
		margin := math.Max(0.04, 1.5/fps)
		if info.Duration > 0 && end >= info.Duration-0.1 {
			// Container duration can exceed the last video frame PTS (e.g. longer audio track).
			margin = math.Max(0.08, 2.0/fps)
		}
		endThumbAt = math.Max(0, end-margin)
		if endThumbAt < start {
			endThumbAt = start
		}
	}
	a.cancelField(&a.thumbCancel)
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.thumbCancel, cancel)

	go func() {
		if reader, err := video.NewReader(path, video.ReaderOptions{MaxWidth: 360}); err == nil {
			defer reader.Close()
			sImg, _, err1 := reader.Frame(time.Duration(math.Max(0, start) * float64(time.Second)))
			if ctx.Err() != nil {
				return
			}
			eImg, _, err2 := reader.Frame(time.Duration(endThumbAt * float64(time.Second)))
			if ctx.Err() != nil {
				return
			}
			if (err1 == nil && sImg != nil) || (err2 == nil && eImg != nil) {
				a.post(func() {
					if ctx.Err() != nil {
						return
					}
					if err1 == nil && sImg != nil {
						bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
						bmp.UpdateYUV(sImg)
						a.StartThumb.Set(bmp)
					}
					if err2 == nil && eImg != nil {
						bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
						bmp.UpdateYUV(eImg)
						a.EndThumb.Set(bmp)
					}
				})
				return
			}
		}

		var startData, endData []byte
		var err1, err2 error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			startData, err1 = media.ExtractPreviewJPEG(ctx, path, start, 360, 204)
		}()
		go func() {
			defer wg.Done()
			endData, err2 = media.ExtractPreviewJPEG(ctx, path, endThumbAt, 360, 204)
		}()
		wg.Wait()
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

func (a *AppState) beginExport(taskTitle, liveTitle, outDir string) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.exportCancel, cancel)
	taskID := a.enqueueTask(taskTitle, a.InputPath.Peek())
	a.mu.Lock()
	a.exportTaskID = taskID
	a.exportTaskStatus = TaskRunning
	a.exportTaskDetail = ""
	a.mu.Unlock()
	a.updateTask(taskID, func(task *TaskItem) {
		task.Status = TaskRunning
		task.Detail = "正在执行"
	})
	a.exportTitle.Set(liveTitle)
	a.exportTarget.Set(outDir)
	a.lastExportPath.Set("")
	a.ExportProgress.Set(0)
	a.ExportRunning.Set(true)
	return ctx
}

// commitPartialFile atomically moves a temporary export file to its final destination,
// re-checking for filename collisions right before renaming so existing files are never overwritten.
func commitPartialFile(partialPath, preferredDest string) (string, error) {
	finalPath, err := media.UniquePath(filepath.Dir(preferredDest), filepath.Base(preferredDest))
	if err != nil {
		_ = os.Remove(partialPath)
		return "", err
	}
	if err := os.Rename(partialPath, finalPath); err != nil {
		_ = os.Remove(partialPath)
		return "", err
	}
	return finalPath, nil
}

func (a *AppState) finishExport() {
	a.clearCancel(&a.exportCancel)
	a.ExportRunning.Set(false)
	a.exportCancelling.Set(false)
	a.ExportProgress.Set(0)
	a.mu.Lock()
	taskID := a.exportTaskID
	status := a.exportTaskStatus
	detail := a.exportTaskDetail
	a.exportTaskID = 0
	a.exportTaskStatus = ""
	a.exportTaskDetail = ""
	a.mu.Unlock()
	if taskID != 0 {
		if status == "" || status == TaskRunning {
			status = TaskDone
		}
		if detail == "" {
			detail = taskStatusText(TaskItem{Status: status})
		}
		a.updateTask(taskID, func(task *TaskItem) {
			task.Status = status
			if status == TaskDone {
				task.Progress = 1
			}
			task.Detail = detail
		})
	}
}

func (a *AppState) markExportTask(status TaskStatus, detail string) {
	a.mu.Lock()
	a.exportTaskStatus = status
	a.exportTaskDetail = detail
	a.mu.Unlock()
}

func (a *AppState) cancelExport() {
	if !a.ExportRunning.Peek() || a.exportCancelling.Peek() {
		return
	}
	a.exportCancelling.Set(true)
	a.markExportTask(TaskCancelled, "已取消")
	a.cancelField(&a.exportCancel)
}

func (a *AppState) revealExport() {
	path := a.lastExportPath.Peek()
	go func() {
		if err := mygo.Shell.RevealItem(path); err != nil {
			a.post(func() {
				if a.lastExportPath.Peek() == path {
					a.StatusText.Set("无法定位导出文件：" + err.Error())
				}
			})
		}
	}()
}

func (a *AppState) ExportSegments() {
	if a.ExportRunning.Peek() {
		return
	}
	path := a.InputPath.Peek()
	info := a.VideoInfo.Peek()
	if path == "" || info == nil || len(a.Segments.Peek()) == 0 {
		return
	}
	segs := a.EffectiveExportSegments()
	if len(segs) == 0 {
		a.StatusText.Set("反选后没有剩余可导出的片段。")
		return
	}
	for _, seg := range segs {
		if seg.Start < 0 || seg.End > info.Duration || seg.End-seg.Start < 0.04 {
			a.StatusText.Set(fmt.Sprintf("%s 的剪切范围无效。", seg.Name))
			return
		}
	}
	format := strings.ToLower(a.ExportFormat.Peek())
	if format != "mov" && format != "mkv" {
		format = "mp4"
	}
	fastCopy := a.ExportMode.Peek() == "快速复制"
	mergeOut := a.ExportLayout.Peek() == "合并导出"
	rotMode := media.RotationModeAuto
	if a.RotationMode != nil {
		rotMode = parseRotationModeLabel(a.RotationMode.Peek())
	}

	mergeNeedsUniformReencode := false
	if mergeOut && len(segs) > 1 {
		firstNetRot := media.ComposeRotationCW(info.DisplayRotation, segs[0].Rotation)
		for _, seg := range segs {
			netRot := media.ComposeRotationCW(info.DisplayRotation, seg.Rotation)
			if netRot != firstNetRot || len(describeSegmentCopyConflicts(seg)) > 0 || rotMode == media.RotationModeReencode {
				mergeNeedsUniformReencode = true
				break
			}
			if seg.Rotation != 0 {
				dec := media.EvaluateRotation(*info, seg, format, media.ExportOptions{FastCopy: fastCopy, RotationMode: rotMode})
				if dec.Path != media.RotationPathMetadata {
					mergeNeedsUniformReencode = true
					break
				}
			}
		}
	}

	if fastCopy {
		if mergeNeedsUniformReencode {
			a.StatusText.Set("合并导出包含不同旋转方向或需重编码的片段；请切换到“精确导出”统一重编码后合并。")
			return
		}
		for _, seg := range segs {
			if seg.Rotation != 0 {
				dec := media.EvaluateRotation(*info, seg, format, media.ExportOptions{FastCopy: true, RotationMode: rotMode})
				if dec.Path != media.RotationPathMetadata {
					if dec.ReasonCode == "mkv_container" {
						a.StatusText.Set(fmt.Sprintf("%s：MKV 容器不支持快速元数据旋转；请将输出格式改为 MP4/MOV 以秒出无损旋转，或切换到“精确导出”进行真旋转重编码。", seg.Name))
					} else {
						a.StatusText.Set(fmt.Sprintf("%s：%s；请切换到“精确导出”。", seg.Name, dec.Reason))
					}
					return
				}
			} else if seg.HasCopyConflicts() {
				edits := describeSegmentCopyConflicts(seg)
				a.StatusText.Set(fmt.Sprintf("%s 已应用%s，无法走快速复制；请切换到“精确导出”。", seg.Name, strings.Join(edits, "、")))
				return
			}
		}
	}

	outDir := a.OutputDirectory.Peek()
	if outDir == "" {
		outDir = filepath.Dir(path)
	}
	qualityTier := a.ExportQuality.Peek()

	a.StopPlayback()
	taskTitle := "导出片段"
	if mergeOut {
		taskTitle = "合并导出"
	}
	ctx := a.beginExport(taskTitle, "正在准备导出", outDir)

	segsCopy := append([]media.ClipSegment(nil), segs...)
	infoCopy := *info
	useGPU := a.UseGPU.Peek()
	gpuInfo := a.GPUInfo.Peek()
	configuredWorkers := parseParallelTasksLabel(a.MaxParallelTasks.Peek())

	go func() {
		defer a.post(a.finishExport)
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			a.markExportTask(TaskFailed, err.Error())
			a.post(func() { a.StatusText.Set(err.Error()) })
			return
		}
		stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		total := len(segsCopy)

		var mergeWork string
		var mergedOutPath string
		outPaths := make([]string, total)

		if mergeOut {
			var pathErr error
			mergedOutPath, pathErr = media.UniquePath(outDir, fmt.Sprintf("%s_merged.%s", stem, format))
			if pathErr != nil {
				a.markExportTask(TaskFailed, pathErr.Error())
				a.post(func() { a.StatusText.Set(pathErr.Error()) })
				return
			}
			if total == 1 {
				outPaths[0] = mergedOutPath
			} else {
				var err error
				mergeWork, err = media.MkdirWork("acaycut-merge-*")
				if err != nil {
					a.markExportTask(TaskFailed, err.Error())
					a.post(func() { a.StatusText.Set(err.Error()) })
					return
				}
				defer os.RemoveAll(mergeWork)
				for i := range segsCopy {
					outPaths[i] = filepath.Join(mergeWork, fmt.Sprintf("part_%03d.%s", i, format))
				}
			}
		} else {
			// Each base name ends with its distinct numeric segment index.
			// Collision suffixes only extend that index, so segments cannot alias.
			for i := range segsCopy {
				baseName := fmt.Sprintf("%s_%03d.%s", stem, i+1, format)
				candidate, err := media.UniquePath(outDir, baseName)
				if err != nil {
					a.markExportTask(TaskFailed, err.Error())
					a.post(func() { a.StatusText.Set(err.Error()) })
					return
				}
				outPaths[i] = candidate
			}
		}

		workers := 1
		if total > 1 {
			if configuredWorkers > 0 {
				workers = configuredWorkers
			} else if fastCopy {
				workers = 4
			} else if useGPU && gpuInfo.Available() {
				workers = gpuInfo.ParallelEncodes()
			} else {
				workers = 2
			}
			if workers > total {
				workers = total
			}
		}

		jobCtx, cancelJobs := context.WithCancel(ctx)
		defer cancelJobs()

		type segExportSummary struct {
			outPath  string
			outBytes int64
			estBytes int64
			retried  bool
			cropped  bool
			rot      media.RotationDecision
			usedMeta bool
		}

		progressPerSeg := make([]float64, total)
		summaries := make([]segExportSummary, total)
		var progMu sync.Mutex
		var doneCount int64
		var firstErr error
		var errOnce sync.Once
		var lastOut string

		partWeight := 1.0
		if mergeOut && total > 1 {
			partWeight = 0.88
		}

		sem := make(chan struct{}, workers)
		var wg sync.WaitGroup

		for i, seg := range segsCopy {
			wg.Add(1)
			go func(idx int, seg media.ClipSegment) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if jobCtx.Err() != nil {
					return
				}
				outPath := outPaths[idx]
				destDir := filepath.Dir(outPath)
				partialPath := filepath.Join(destDir, fmt.Sprintf(".acaycut-%d-%d.%s", time.Now().UnixNano(), idx, format))
				displayTarget := outPath
				if mergeOut {
					displayTarget = mergedOutPath
				}

				effRotMode := rotMode
				if mergeNeedsUniformReencode && seg.Rotation != 0 {
					effRotMode = media.RotationModeReencode
				}
				plan := media.BuildEditExportPlan(infoCopy, seg, format, qualityTier, effRotMode, fastCopy, useGPU, gpuInfo)
				usedMetaRotate := plan.Rotation.Path == media.RotationPathMetadata

				modeTag := ""
				switch {
				case usedMetaRotate:
					modeTag = " · 快速元数据旋转"
				case plan.Rotation.Path == media.RotationPathReencode:
					modeTag = " · 真旋转重编码"
				case !seg.Crop.IsFull():
					modeTag = " · 画面裁剪"
				}
				liveReason := ""
				if plan.Rotation.Path == media.RotationPathReencode {
					liveReason = plan.Rotation.Reason
				} else if usedMetaRotate {
					liveReason = plan.Rotation.Reason
				}

				a.post(func() {
					done := int(atomic.LoadInt64(&doneCount))
					a.exportTitle.Set(fmt.Sprintf("正在导出 %d / %d · %s%s", min(done+1, total), total, seg.Name, modeTag))
					a.exportTarget.Set(displayTarget)
					if liveReason != "" {
						a.StatusText.Set(liveReason + "…")
					}
				})

				updateProg := func(p float64) {
					progMu.Lock()
					progressPerSeg[idx] = p
					sum := 0.0
					for _, v := range progressPerSeg {
						sum += v
					}
					overall := (sum / float64(total)) * partWeight
					progMu.Unlock()
					a.post(func() { a.ExportProgress.Set(overall) })
				}

				exportOpts := media.ExportOptions{
					Input:             path,
					Destination:       partialPath,
					Info:              infoCopy,
					Segment:           seg,
					Quality:           plan.Quality,
					Format:            format,
					IncludeAudio:      true,
					CopyAudio:         plan.CopyAudio,
					PreserveSubtitles: len(infoCopy.SubtitleStreams) > 0,
					FastCopy:          fastCopy,
					RotationMode:      effRotMode,
					UseGPU:            useGPU,
					GPU:               gpuInfo,
					Progress:          updateProg,
				}
				if !fastCopy && !usedMetaRotate {
					exportOpts.Encoder = plan.Encoder
					exportOpts.MaxVideoBitrateKbps = plan.MaxVideoBitrateKbps
				}

				err := media.Export(jobCtx, exportOpts)
				if err != nil {
					_ = os.Remove(partialPath)
					errOnce.Do(func() {
						firstErr = err
						cancelJobs()
					})
					return
				}

				var outSize int64
				if st, statErr := os.Stat(partialPath); statErr == nil {
					outSize = st.Size()
				}
				retried := false
				if !fastCopy && !usedMetaRotate && media.ShouldRetryEditExport(seg, plan.EstimatedSourceBytes, outSize) {
					if retryOpts, ok := media.BuildEditRetryOptions(exportOpts, infoCopy, seg, gpuInfo, plan.EstimatedSourceBytes, outSize); ok {
						retryPartial := filepath.Join(destDir, fmt.Sprintf(".acaycut-retry-%d-%d.%s", time.Now().UnixNano(), idx, format))
						retryOpts.Destination = retryPartial
						retryOpts.Progress = updateProg
						a.post(func() {
							a.exportTitle.Set(fmt.Sprintf("正在收紧码率重试 · %s", seg.Name))
							a.StatusText.Set(fmt.Sprintf("%s 首次输出 %s 超过源片段估算体积 %s，正在收紧码率重试一次…",
								seg.Name, media.FormatBytes(outSize), media.FormatBytes(plan.EstimatedSourceBytes)))
						})
						if retryErr := media.Export(jobCtx, retryOpts); retryErr == nil {
							retried = true
							if rst, rStatErr := os.Stat(retryPartial); rStatErr == nil && rst.Size() > 0 && rst.Size() < outSize {
								_ = os.Remove(partialPath)
								partialPath = retryPartial
								outSize = rst.Size()
							} else {
								_ = os.Remove(retryPartial)
							}
						} else {
							_ = os.Remove(retryPartial)
							if jobCtx.Err() != nil {
								_ = os.Remove(partialPath)
								errOnce.Do(func() {
									firstErr = retryErr
									cancelJobs()
								})
								return
							}
						}
					}
				}

				finalOut, renameErr := commitPartialFile(partialPath, outPath)
				if renameErr != nil {
					errOnce.Do(func() {
						firstErr = renameErr
						cancelJobs()
					})
					return
				}
				outPath = finalOut
				atomic.AddInt64(&doneCount, 1)
				progMu.Lock()
				progressPerSeg[idx] = 1
				lastOut = outPath
				summaries[idx] = segExportSummary{
					outPath:  outPath,
					outBytes: outSize,
					estBytes: plan.EstimatedSourceBytes,
					retried:  retried,
					cropped:  !seg.Crop.IsFull(),
					rot:      plan.Rotation,
					usedMeta: usedMetaRotate,
				}
				sum := 0.0
				for _, v := range progressPerSeg {
					sum += v
				}
				overall := (sum / float64(total)) * partWeight
				progMu.Unlock()
				a.post(func() {
					a.ExportProgress.Set(overall)
					if !mergeOut {
						a.lastExportPath.Set(outPath)
					}
				})
			}(i, seg)
		}
		wg.Wait()

		if firstErr != nil {
			if errors.Is(firstErr, context.Canceled) || ctx.Err() != nil {
				a.markExportTask(TaskCancelled, "导出已取消")
			} else {
				a.markExportTask(TaskFailed, firstErr.Error())
			}
			a.post(func() {
				if errors.Is(firstErr, context.Canceled) || ctx.Err() != nil {
					a.StatusText.Set("导出已取消。源视频保持不变。")
				} else {
					a.StatusText.Set(firstErr.Error())
				}
			})
			return
		}
		if ctx.Err() != nil {
			a.markExportTask(TaskCancelled, "导出已取消")
			a.post(func() { a.StatusText.Set("导出已取消。源视频保持不变。") })
			return
		}

		if mergeOut && total > 1 {
			totalOutDur := 0.0
			for _, seg := range segsCopy {
				totalOutDur += seg.OutputDuration()
			}
			a.post(func() {
				a.exportTitle.Set(fmt.Sprintf("正在合并 %d 个片段…", total))
				a.exportTarget.Set(mergedOutPath)
			})
			partialMerged := filepath.Join(outDir, fmt.Sprintf(".acaycut-merged-%d.%s", time.Now().UnixNano(), format))
			if err := media.ConcatFiles(jobCtx, outPaths, partialMerged, format, totalOutDur, func(p float64) {
				a.post(func() { a.ExportProgress.Set(partWeight + p*(1-partWeight)) })
			}); err != nil {
				_ = os.Remove(partialMerged)
				if errors.Is(err, context.Canceled) || ctx.Err() != nil {
					a.markExportTask(TaskCancelled, "导出已取消")
				} else {
					a.markExportTask(TaskFailed, err.Error())
				}
				a.post(func() {
					if errors.Is(err, context.Canceled) || ctx.Err() != nil {
						a.StatusText.Set("导出已取消。源视频保持不变。")
					} else {
						a.StatusText.Set(err.Error())
					}
				})
				return
			}
			finalMerged, renameErr := commitPartialFile(partialMerged, mergedOutPath)
			if renameErr != nil {
				a.markExportTask(TaskFailed, renameErr.Error())
				a.post(func() { a.StatusText.Set(renameErr.Error()) })
				return
			}
			mergedOutPath = finalMerged
			lastOut = mergedOutPath
		}

		finalStatus := ""
		if mergeOut {
			finalStatus = fmt.Sprintf("合并导出完成，已保存为 %s。", filepath.Base(mergedOutPath))
		} else if total == 1 {
			sm := summaries[0]
			baseName := filepath.Base(sm.outPath)
			switch {
			case sm.usedMeta:
				if sm.rot.NetRotationCW == 0 {
					finalStatus = fmt.Sprintf("快速元数据旋转完成（未重编码，显示方向已归零 0°）：%s（%s）", media.FormatBytes(sm.outBytes), baseName)
				} else {
					finalStatus = fmt.Sprintf("快速元数据旋转完成（未重编码，写入显示方向 %d°）：%s（%s）", sm.rot.NetRotationCW, media.FormatBytes(sm.outBytes), baseName)
				}
			case sm.cropped && sm.estBytes > 0 && sm.outBytes > 0:
				if sm.outBytes < sm.estBytes {
					saved := 100.0 * (1.0 - float64(sm.outBytes)/float64(sm.estBytes))
					prefix := "裁剪导出完成"
					if sm.retried {
						prefix = "裁剪导出完成（已自动收紧码率重试）"
					}
					finalStatus = fmt.Sprintf("%s：%s（源片段约 %s，%s）· %s",
						prefix, media.FormatBytes(sm.outBytes), media.FormatBytes(sm.estBytes), formatSaved(saved), baseName)
				} else {
					growth := 100.0 * (float64(sm.outBytes)/float64(sm.estBytes) - 1.0)
					prefix := "裁剪导出完成"
					if sm.retried {
						prefix = "裁剪导出完成（已收紧重试并保留较小文件）"
					}
					finalStatus = fmt.Sprintf("%s：%s（源片段约 %s，较源大 %.1f%%；已保留输出）· %s",
						prefix, media.FormatBytes(sm.outBytes), media.FormatBytes(sm.estBytes), growth, baseName)
				}
			case sm.rot.Path == media.RotationPathReencode:
				sizeNote := media.FormatBytes(sm.outBytes)
				if sm.estBytes > 0 && sm.outBytes > 0 {
					if sm.outBytes <= sm.estBytes {
						saved := 100.0 * (1.0 - float64(sm.outBytes)/float64(sm.estBytes))
						sizeNote = fmt.Sprintf("%s（源约 %s，%s）", media.FormatBytes(sm.outBytes), media.FormatBytes(sm.estBytes), formatSaved(saved))
					} else {
						growth := 100.0 * (float64(sm.outBytes)/float64(sm.estBytes) - 1.0)
						sizeNote = fmt.Sprintf("%s（源约 %s，较源大 %.1f%%）", media.FormatBytes(sm.outBytes), media.FormatBytes(sm.estBytes), growth)
					}
				}
				finalStatus = fmt.Sprintf("真旋转导出完成（%s）：%s · %s", sm.rot.Reason, sizeNote, baseName)
			default:
				finalStatus = fmt.Sprintf("导出完成：%s（%s）", media.FormatBytes(sm.outBytes), baseName)
			}
		} else {
			finalStatus = fmt.Sprintf("导出完成，共保存 %d 个片段到 %s。", total, outDir)
		}

		a.markExportTask(TaskDone, "已完成")
		a.post(func() {
			if lastOut != "" {
				a.lastExportPath.Set(lastOut)
			}
			a.StatusText.Set(finalStatus)
		})
	}()
}

func (a *AppState) BuildCompressionSettings() (CompressionSettings, error) {
	info := a.VideoInfo.Peek()
	if info == nil {
		return CompressionSettings{}, errors.New("请先选择视频。")
	}
	mode := compModeKey(a.CompMode.Peek())
	includeAudio := a.CompKeepAudio.Peek() && info.HasAudio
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

	crf := 22
	preset := "medium"
	edge := maxEdge
	fps := maxFPS
	actualAudio := audioRate
	isAutoMode := false
	switch mode {
	case "high":
		isAutoMode = true
		crf, preset, edge, fps, actualAudio = 20, "slow", 0, 0, 160
		if encoder == "libx265" {
			preset = "medium"
		}
	case "medium":
		isAutoMode = true
		crf, preset, edge, fps, actualAudio = 22, "medium", 1920, 30, 128
	case "small":
		isAutoMode = true
		crf, preset, edge, fps, actualAudio = 26, "medium", 1280, 30, 96
	}
	if isAutoMode {
		outW, outH := effectiveOutputDimensions(*info, edge)
		crf = media.CalibratedPresetCRF(crf, encoder, outW, outH)
	}

	copyAudio := false
	audioChannels := 0
	effectiveAudioKbps := 0.0
	var audioSummaryParts []string
	allowDownmix := a.CompAudioMixdown.Peek() == "立体声 (2.0)"
	if includeAudio {
		if len(info.AudioStreams) > 1 {
			allCopied := true
			anyDownmixed := false
			for _, st := range info.AudioStreams {
				trackRate, trackCh := media.RecommendedAudioBitrateKbps(actualAudio, st.Channels, allowDownmix)
				stKbps := 0.0
				if st.Bitrate != nil && *st.Bitrate > 0 {
					stKbps = *st.Bitrate / 1000.0
				}
				if trackCh > 0 && st.Channels > trackCh {
					anyDownmixed = true
				}
				if trackCh == 0 && media.CanCopyAudioCodec(st.Codec, format) && stKbps > 0 && stKbps <= float64(trackRate) {
					effectiveAudioKbps += stKbps
				} else {
					allCopied = false
					if stKbps > 0 && stKbps < float64(trackRate) && trackCh == 0 {
						capped := int(math.Round(stKbps))
						if capped < 64 {
							capped = 64
						}
						trackRate = min(trackRate, capped)
					}
					effectiveAudioKbps += float64(trackRate)
				}
			}
			copyAudio = allCopied
			if anyDownmixed {
				audioChannels = 2
				audioSummaryParts = append(audioSummaryParts, fmt.Sprintf("%d 条音轨（环绕声→立体声）", len(info.AudioStreams)))
			} else if allCopied {
				audioSummaryParts = append(audioSummaryParts, fmt.Sprintf("%d 条音轨透传", len(info.AudioStreams)))
			} else {
				audioSummaryParts = append(audioSummaryParts, fmt.Sprintf("%d 条音轨", len(info.AudioStreams)))
			}
		} else {
			actualAudio, audioChannels = media.RecommendedAudioBitrateKbps(actualAudio, info.AudioChannels, allowDownmix)
			srcAudioKbps := 0.0
			if info.AudioBitrate != nil && *info.AudioBitrate > 0 {
				srcAudioKbps = *info.AudioBitrate / 1000.0
			}
			if audioChannels == 0 && srcAudioKbps > 0 && srcAudioKbps <= float64(actualAudio) {
				if info.CanCopyAudio(format) {
					copyAudio = true
					effectiveAudioKbps = srcAudioKbps
					audioSummaryParts = append(audioSummaryParts, "音频透传")
				} else {
					capped := int(math.Round(srcAudioKbps))
					if capped < 64 {
						capped = 64
					}
					actualAudio = min(actualAudio, capped)
					effectiveAudioKbps = float64(actualAudio)
				}
			} else {
				if srcAudioKbps == 0 && isAutoMode && info.SourceBytes > 0 && info.Duration > 0 {
					srcTotalKbps := float64(info.SourceBytes) * 8.0 / info.Duration / 1000.0
					if float64(actualAudio) > srcTotalKbps*0.5 {
						capped := int(math.Floor(srcTotalKbps * 0.3))
						if capped < 64 {
							capped = 64
						}
						actualAudio = min(actualAudio, capped)
					}
				}
				effectiveAudioKbps = float64(actualAudio)
				if audioChannels == 2 && info.AudioChannels > 2 {
					audioSummaryParts = append(audioSummaryParts, fmt.Sprintf("%d 声道→立体声", info.AudioChannels))
				} else if info.AudioChannels > 2 {
					audioSummaryParts = append(audioSummaryParts, fmt.Sprintf("保留 %d 声道", info.AudioChannels))
				}
			}
		}
	} else {
		actualAudio = 0
	}

	preserveSubtitles := a.CompKeepSubtitles.Peek() && len(info.SubtitleStreams) > 0
	subtitleSummary := ""
	subtitleWarning := ""
	if preserveSubtitles {
		if format == "mkv" {
			subtitleSummary = fmt.Sprintf("保留 %d 条字幕", len(info.SubtitleStreams))
		} else {
			textCount := len(info.TextSubtitleStreams())
			if textCount > 0 {
				subtitleSummary = fmt.Sprintf("保留 %d 条文本字幕", textCount)
			}
			if info.HasBitmapSubtitles() {
				subtitleWarning = "提示：MP4/MOV 不支持 PGS/VOBSUB 位图软字幕，如需完整保留请选择 MKV 容器。"
			}
		}
	}

	var sourceVideoCeiling *float64
	if info.SourceBytes > 0 && info.Duration > 0 {
		srcTotalKbps := float64(info.SourceBytes) * 8.0 / info.Duration / 1000.0
		budgetFromSize := srcTotalKbps*0.97 - effectiveAudioKbps
		srcVideo := media.SourceVideoBitrateKbps(*info)
		var ceiling float64
		hasCeiling := false
		if budgetFromSize > 0 {
			ceiling = budgetFromSize
			hasCeiling = true
		}
		if srcVideo != nil && *srcVideo > 0 {
			if !hasCeiling || *srcVideo < ceiling {
				ceiling = *srcVideo
				hasCeiling = true
			}
		}
		if hasCeiling {
			c := math.Max(64, ceiling)
			sourceVideoCeiling = &c
		}
	} else if srcVideo := media.SourceVideoBitrateKbps(*info); srcVideo != nil && *srcVideo > 0 {
		c := math.Max(64, *srcVideo)
		sourceVideoCeiling = &c
	}

	var maxVideoBitrate *float64
	if sourceVideoCeiling != nil {
		factor := 0.95
		switch mode {
		case "high":
			factor = 0.88
		case "medium":
			factor = 0.80
		case "small":
			factor = 0.65
		case "crf":
			factor = 0.95
		case "bitrate", "size", "percent":
			factor = 1.0
		}
		capRate := math.Max(64, *sourceVideoCeiling*factor)
		maxVideoBitrate = &capRate
	}

	var bitrate *float64
	var estimate *int64
	var estimateMax *int64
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
		audioBPS := effectiveAudioKbps * 1000.0
		est := int64((v*1000.0 + audioBPS) / 0.97 * info.Duration / 8.0)
		if info.SourceBytes > 0 && est >= info.SourceBytes {
			return CompressionSettings{}, errors.New("目标视频码率过高，预计输出体积不小于源文件，请调低码率。")
		}
		bitrate = &v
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
		audioBPS := effectiveAudioKbps * 1000.0
		br := (totalBPS - audioBPS) / 1000.0
		if br < 64 {
			return CompressionSettings{}, errors.New("目标体积过小，无法为视频和声音保留有效码率。")
		}
		bitrate = &br
	}

	var sourceWarning string
	if estimate == nil && maxVideoBitrate != nil && info.Duration > 0 {
		upperBytes := int64(((*maxVideoBitrate + effectiveAudioKbps) * 1000.0 / 0.97) * info.Duration / 8.0)
		if upperBytes > 0 && (info.SourceBytes <= 0 || upperBytes < info.SourceBytes) {
			estimateMax = &upperBytes
		} else if info.SourceBytes > 0 && upperBytes >= info.SourceBytes {
			sourceWarning = "提示：源视频码率已很低，可能无法再减小；若输出不小于源文件将自动取消保存。"
		}
	}
	if sourceWarning == "" && estimate == nil {
		sourceWarning = compressionSourceWarning(*info, encoder, mode, edge, fps)
	}
	if subtitleWarning != "" {
		if sourceWarning != "" {
			sourceWarning += "\n" + subtitleWarning
		} else {
			sourceWarning = subtitleWarning
		}
	}

	return CompressionSettings{
		Quality:            crf,
		VideoBitrate:       bitrate,
		MaxVideoBitrate:    maxVideoBitrate,
		MaxEdge:            edge,
		MaxFPS:             fps,
		AudioBitrate:       actualAudio,
		AudioChannels:      audioChannels,
		EffectiveAudioKbps: effectiveAudioKbps,
		CopyAudio:          copyAudio,
		AudioSummary:       strings.Join(audioSummaryParts, " · "),
		PreserveSubtitles:  preserveSubtitles,
		SubtitleSummary:    subtitleSummary,
		Encoder:            encoder,
		Preset:             preset,
		Tune:               parseCompTune(a.CompTune.Peek()),
		Deinterlace:        parseDeinterlaceLabel(a.CompDeinterlace.Peek()),
		TwoPass:            bitrate != nil && a.CompTwoPass.Peek(),
		IncludeAudio:       includeAudio,
		Format:             format,
		EstimatedBytes:     estimate,
		EstimatedMaxBytes:  estimateMax,
		SourceWarning:      sourceWarning,
	}, nil
}

func compressionSourceWarning(info media.VideoInfo, encoder, mode string, maxEdge int, maxFPS float64) string {
	srcCodec := strings.ToLower(strings.TrimSpace(info.VideoCodec))
	efficientSource := srcCodec == "hevc" || srcCodec == "h265" || srcCodec == "av1" || srcCodec == "vp9"
	if efficientSource && encoder == "libx264" {
		return "提示：源视频已是高效编码，转为 H.264 压缩空间有限，建议使用 HEVC 或改用智能瘦身。"
	}
	srcVideo := media.SourceVideoBitrateKbps(info)
	if srcVideo == nil || *srcVideo <= 0 || info.Width <= 0 || info.Height <= 0 {
		return ""
	}
	srcW := float64(info.Width)
	srcH := float64(info.Height)
	srcFPS := info.FrameRate
	if srcFPS <= 0 {
		srcFPS = 30
	}
	outW, outH, outFPS := srcW, srcH, srcFPS
	if maxEdge > 0 && math.Max(outW, outH) > float64(maxEdge) {
		scale := float64(maxEdge) / math.Max(outW, outH)
		outW *= scale
		outH *= scale
	}
	if maxFPS > 0 && outFPS > maxFPS {
		outFPS = maxFPS
	}
	srcPixelRate := srcW * srcH * srcFPS
	outPixelRate := outW * outH * outFPS
	if srcPixelRate <= 0 {
		return ""
	}
	srcBpp := (*srcVideo * 1000.0) / srcPixelRate
	lowBppThreshold := 0.035
	if efficientSource {
		lowBppThreshold = 0.025
	}
	if srcBpp < lowBppThreshold && outPixelRate >= srcPixelRate*0.75 && (mode == "high" || mode == "crf" || (mode == "medium" && outPixelRate >= srcPixelRate*0.9)) {
		return "提示：源视频已高效压缩，继续压缩空间有限，可能无法再减小体积。"
	}
	return ""
}

func (a *AppState) UpdateCompressionEstimate() {
	info := a.VideoInfo.Peek()
	if info == nil {
		a.CompValid.Set(false)
		a.CompEstimate.Set("")
		return
	}
	settings, err := a.BuildCompressionSettings()
	if err != nil {
		a.CompValid.Set(false)
		a.CompEstimate.Set(err.Error())
		return
	}
	a.CompValid.Set(true)
	var base string
	gpuActive := a.UseGPU.Peek() && a.GPUInfo.Peek().Available()
	switch {
	case settings.EstimatedBytes != nil:
		passHint := ""
		if settings.VideoBitrate != nil {
			if gpuActive {
				if settings.TwoPass {
					passHint = " · GPU 单遍（回退 CPU 时 2-Pass）"
				} else {
					passHint = " · GPU 单遍"
				}
			} else if settings.TwoPass {
				passHint = " · 2-Pass"
			} else {
				passHint = " · 单遍"
			}
		}
		base = fmt.Sprintf("原文件 %s · 预计 %s%s",
			media.FormatBytes(info.SourceBytes), media.FormatBytes(*settings.EstimatedBytes), passHint)
	case settings.EstimatedMaxBytes != nil:
		base = fmt.Sprintf("原文件 %s · 预计 ≤ %s",
			media.FormatBytes(info.SourceBytes), media.FormatBytes(*settings.EstimatedMaxBytes))
	case info.SourceBytes > 0:
		base = fmt.Sprintf("原文件 %s", media.FormatBytes(info.SourceBytes))
	}
	var extras []string
	if settings.AudioSummary != "" {
		extras = append(extras, settings.AudioSummary)
	}
	if settings.SubtitleSummary != "" {
		extras = append(extras, settings.SubtitleSummary)
	}
	if len(extras) > 0 {
		if base != "" {
			base += "\n" + strings.Join(extras, " · ")
		} else {
			base = strings.Join(extras, " · ")
		}
	}
	if settings.SourceWarning != "" {
		if base != "" {
			a.CompEstimate.Set(base + "\n" + settings.SourceWarning)
		} else {
			a.CompEstimate.Set(settings.SourceWarning)
		}
		return
	}
	a.CompEstimate.Set(base)
}

func (a *AppState) OnCompressionModeChanged() {
	mode := compModeKey(a.CompMode.Peek())
	switch mode {
	case "crf":
		a.CompValue.Set("23")
	case "bitrate":
		defaultBR := 4000
		if info := a.VideoInfo.Peek(); info != nil {
			if src := media.SourceVideoBitrateKbps(*info); src != nil && *src > 0 {
				suggested := int(math.Floor(*src * 0.7))
				if suggested < 64 {
					suggested = 64
				}
				if suggested < defaultBR {
					defaultBR = suggested
				}
			}
		}
		a.CompValue.Set(strconv.Itoa(defaultBR))
	case "size":
		a.CompValue.Set("100")
	case "percent":
		a.CompValue.Set("60")
	default:
		a.CompValue.Set("")
	}
	a.UpdateCompressionEstimate()
}

func buildCompressionRetryOptions(opts media.ExportOptions, settings CompressionSettings, info media.VideoInfo, gpu media.GPUInfo, prevSize int64) (media.ExportOptions, bool) {
	if info.SourceBytes <= 0 || info.Duration <= 0 || prevSize <= 0 {
		return opts, false
	}

	retry := opts
	retryAudioKbps := settings.EffectiveAudioKbps
	srcTotalKbps := float64(info.SourceBytes) * 8.0 / info.Duration / 1000.0
	budgetKbps := srcTotalKbps*0.92 - retryAudioKbps
	if budgetKbps < 128 && retry.IncludeAudio && retryAudioKbps > 96 {
		retry.CopyAudio = false
		retry.AudioBitrateKbps = 96
		retryAudioKbps = 96
		budgetKbps = srcTotalKbps*0.92 - retryAudioKbps
	}

	usedGPU := opts.UseGPU && gpu.Available() && gpu.EncoderFor(opts.Encoder) != ""
	usedBitrateCap := opts.VideoBitrateKbps != nil || !usedGPU || gpu.Backend == media.GPUNVENC || media.GPUPrefersBitrateCap(info, opts, gpu)

	targetKbps := budgetKbps
	if usedBitrateCap {
		scale := float64(info.SourceBytes) / float64(prevSize) * 0.90
		if opts.VideoBitrateKbps != nil {
			scaled := *opts.VideoBitrateKbps * scale
			if scaled < targetKbps {
				targetKbps = scaled
			}
		} else if opts.MaxVideoBitrateKbps != nil {
			scaled := *opts.MaxVideoBitrateKbps * scale
			if scaled < targetKbps {
				targetKbps = scaled
			}
		}
		if usedGPU {
			retry.UseGPU = false
			if retry.Preset == "slow" {
				retry.Preset = "medium"
			}
		}
	} else if opts.MaxVideoBitrateKbps != nil && *opts.MaxVideoBitrateKbps < targetKbps {
		targetKbps = *opts.MaxVideoBitrateKbps
	}

	if targetKbps < 64 && retry.IncludeAudio && retryAudioKbps > 64 {
		retry.CopyAudio = false
		retry.AudioBitrateKbps = 64
		retryAudioKbps = 64
		targetKbps = srcTotalKbps*0.92 - retryAudioKbps
	}
	if targetKbps < 64 {
		return retry, false
	}

	br := math.Floor(targetKbps)
	if br < 64 {
		br = 64
	}
	retry.VideoBitrateKbps = &br
	retry.MaxVideoBitrateKbps = &br
	if !retry.UseGPU || !gpu.Available() {
		retry.TwoPass = true
	}
	return retry, true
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

	ctx := a.beginExport("压缩视频", "正在压缩视频", outDir)
	a.CompStatus.Set("正在压缩视频…")
	infoCopy := *info
	if infoCopy.SourceBytes <= 0 {
		if st, statErr := os.Stat(path); statErr == nil && st.Size() > 0 {
			infoCopy.SourceBytes = st.Size()
		}
	}
	useGPU := a.UseGPU.Peek()
	gpuInfo := a.GPUInfo.Peek()

	go func() {
		defer a.post(a.finishExport)
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			a.markExportTask(TaskFailed, err.Error())
			a.post(func() {
				a.CompStatus.Set(err.Error())
				a.StatusText.Set(err.Error())
			})
			return
		}
		ext := "mp4"
		if settings.Format == "mkv" || settings.Format == "mov" {
			ext = settings.Format
		}
		stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		outPath, pathErr := media.UniquePath(outDir, stem+"_compressed."+ext)
		if pathErr != nil {
			a.markExportTask(TaskFailed, pathErr.Error())
			a.post(func() { a.CompStatus.Set(pathErr.Error()); a.StatusText.Set(pathErr.Error()) })
			return
		}
		a.post(func() { a.exportTarget.Set(outPath) })

		runAttempt := func(opts media.ExportOptions) (string, int64, error) {
			partialPath := filepath.Join(outDir, fmt.Sprintf(".acaycut-%d.%s", time.Now().UnixNano(), ext))
			opts.Input = path
			opts.Destination = partialPath
			opts.Info = infoCopy
			opts.Segment = media.NewSegment(0, "完整视频", 0, infoCopy.Duration)
			opts.GPU = gpuInfo
			opts.Progress = func(p float64) {
				a.post(func() { a.ExportProgress.Set(p) })
			}
			if err := media.Export(ctx, opts); err != nil {
				_ = os.Remove(partialPath)
				return "", 0, err
			}
			st, statErr := os.Stat(partialPath)
			if statErr != nil {
				_ = os.Remove(partialPath)
				return "", 0, statErr
			}
			if st.Size() <= 0 {
				_ = os.Remove(partialPath)
				return "", 0, errors.New("压缩输出文件为空。")
			}
			return partialPath, st.Size(), nil
		}

		opts := media.ExportOptions{
			Quality:               settings.Quality,
			Format:                settings.Format,
			VideoBitrateKbps:      settings.VideoBitrate,
			MaxVideoBitrateKbps:   settings.MaxVideoBitrate,
			MaxEdge:               settings.MaxEdge,
			MaxFPS:                settings.MaxFPS,
			AudioBitrateKbps:      settings.AudioBitrate,
			AudioChannels:         settings.AudioChannels,
			Encoder:               settings.Encoder,
			Preset:                settings.Preset,
			Tune:                  settings.Tune,
			Deinterlace:           settings.Deinterlace,
			TwoPass:               settings.TwoPass,
			IncludeAudio:          settings.IncludeAudio,
			CopyAudio:             settings.CopyAudio,
			PreserveSubtitles:     settings.PreserveSubtitles,
			PreserveDisplayAspect: true,
			UseGPU:                useGPU,
		}

		partialPath, size, err := runAttempt(opts)
		if err == nil && infoCopy.SourceBytes > 0 && size >= infoCopy.SourceBytes {
			_ = os.Remove(partialPath)
			partialPath = ""
			if retryOpts, ok := buildCompressionRetryOptions(opts, settings, infoCopy, gpuInfo, size); ok {
				a.post(func() {
					a.ExportProgress.Set(0)
					a.exportTitle.Set("正在收紧码率重新压缩")
					a.CompStatus.Set("首次输出未小于源文件，正在收紧码率重试…")
				})
				partialPath, size, err = runAttempt(retryOpts)
			}
		}

		if err != nil {
			if partialPath != "" {
				_ = os.Remove(partialPath)
			}
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				a.markExportTask(TaskCancelled, "压缩已取消")
			} else {
				a.markExportTask(TaskFailed, err.Error())
			}
			a.post(func() {
				if errors.Is(err, context.Canceled) || ctx.Err() != nil {
					a.CompStatus.Set("压缩已取消；源视频保持不变。")
					a.StatusText.Set("压缩已取消。")
				} else {
					a.CompStatus.Set(err.Error())
					a.StatusText.Set(err.Error())
				}
			})
			return
		}

		if infoCopy.SourceBytes > 0 && size >= infoCopy.SourceBytes {
			if partialPath != "" {
				_ = os.Remove(partialPath)
			}
			a.markExportTask(TaskDone, "输出体积未小于源文件，已删除临时输出")
			a.post(func() {
				msg := "源视频已高度压缩，压缩输出未小于源文件，已删除临时输出；源视频保持不变。可尝试“均衡”“体积优先”、指定目标大小或改用智能瘦身。"
				a.CompStatus.Set(msg)
				a.StatusText.Set(msg)
			})
			return
		}

		finalOut, renameErr := commitPartialFile(partialPath, outPath)
		if renameErr != nil {
			a.markExportTask(TaskFailed, renameErr.Error())
			a.post(func() {
				a.CompStatus.Set(renameErr.Error())
				a.StatusText.Set(renameErr.Error())
			})
			return
		}
		outPath = finalOut

		a.markExportTask(TaskDone, "已完成")
		a.post(func() {
			saved := 0.0
			if infoCopy.SourceBytes > 0 {
				saved = 100.0 * (1.0 - float64(size)/float64(infoCopy.SourceBytes))
			}
			msg := fmt.Sprintf("完成：%s · %s（%s）", media.FormatBytes(size), formatSaved(saved), filepath.Base(outPath))
			a.lastExportPath.Set(outPath)
			a.CompStatus.Set(msg)
			a.StatusText.Set(msg)
		})
	}()
}

func (a *AppState) InvalidateSlimPlan() {
	atomic.AddUint64(&a.slimRunSeq, 1)
	a.cancelField(&a.slimCancel)
	a.cancelField(&a.slimScanFrameCancel)
	a.SlimConfirmOpen.Set(false)
	a.SlimPlan.Set(nil)
	a.SlimRunning.Set(false)
	a.SlimProgress.Set(0)
	a.SlimScan.Set(nil)
	a.SlimScanFrame.Set(nil)
	a.SlimStatus.Set("")
	a.SlimAnalysis.Set("设置已更改，请重新分析。")
}

func (a *AppState) updateSlimScanPreviewFrame(runSeq uint64, path string, ts float64) {
	if atomic.LoadUint64(&a.slimRunSeq) != runSeq || !a.SlimRunning.Peek() || a.InputPath.Peek() != path {
		return
	}
	if a.SlimScanFrame.Peek() == nil || math.Abs(ts-a.lastScanFrameTs) > 0.2 {
		if bmp := a.NearestFilmFrame(ts); bmp != nil {
			a.SlimScanFrame.Set(bmp)
		}
	}
	now := time.Now()
	if math.Abs(ts-a.lastScanFrameTs) < 0.15 && now.Sub(a.lastScanFrameAt) < 250*time.Millisecond {
		return
	}
	if now.Sub(a.lastScanFrameAt) < 160*time.Millisecond {
		return
	}
	a.lastScanFrameAt = now
	a.lastScanFrameTs = ts

	a.cancelField(&a.slimScanFrameCancel)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	a.setCancel(&a.slimScanFrameCancel, cancel)

	go func() {
		jpegBytes, err := media.ExtractPreviewJPEG(ctx, path, ts, 960, 540)
		if err != nil || ctx.Err() != nil || len(jpegBytes) == 0 {
			return
		}
		bmp, err := ui.DecodeBitmap(jpegBytes)
		if err != nil || ctx.Err() != nil {
			return
		}
		a.post(func() {
			if atomic.LoadUint64(&a.slimRunSeq) != runSeq || !a.SlimRunning.Peek() || a.InputPath.Peek() != path {
				return
			}
			a.SlimScanFrame.Set(bmp)
		})
	}()
}

func (a *AppState) ToggleAnalyzeSlim() {
	a.SlimConfirmOpen.Set(false)
	if a.SlimRunning.Peek() {
		atomic.AddUint64(&a.slimRunSeq, 1)
		a.cancelField(&a.slimCancel)
		a.cancelField(&a.slimScanFrameCancel)
		a.SlimRunning.Set(false)
		a.SlimProgress.Set(0)
		a.SlimScan.Set(nil)
		a.SlimScanFrame.Set(nil)
		a.SlimAnalysis.Set("分析已取消。")
		return
	}
	if a.ExportRunning.Peek() {
		return
	}
	path := a.InputPath.Peek()
	info := a.VideoInfo.Peek()
	if path == "" || info == nil {
		return
	}
	a.ensureSlimFilmstripLoaded()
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

	runSeq := atomic.AddUint64(&a.slimRunSeq, 1)
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(&a.slimCancel, cancel)
	a.SlimRunning.Set(true)
	a.SlimProgress.Set(0)
	a.SlimPlan.Set(nil)
	a.SlimScan.Set(nil)
	a.SlimScanFrame.Set(nil)
	a.SlimStatus.Set("")
	a.lastScanFrameAt = time.Time{}
	a.lastScanFrameTs = -1
	a.SlimAnalysis.Set("正在抽样分析画面并比较 SSIM 画质…")
	infoCopy := *info
	useGPU := a.UseGPU.Peek()
	gpuInfo := a.GPUInfo.Peek()
	maxWorkers := parseParallelTasksLabel(a.MaxParallelTasks.Peek())

	slimAudioKbps := slimAudioBaseBitrateKbps(infoCopy)
	slimCopyAudio := shouldCopySlimAudio(infoCopy, format, slimAudioKbps)

	go func() {
		plan, err := media.AnalyzeSlimmingWithScan(ctx, path, infoCopy, profileIdx, encoder, slimCopyAudio, useGPU, gpuInfo, maxWorkers, func(done, total int) {
			a.post(func() {
				if atomic.LoadUint64(&a.slimRunSeq) != runSeq || !a.SlimRunning.Peek() {
					return
				}
				a.SlimProgress.Set(float64(done) / math.Max(1, float64(total)))
			})
		}, func(partial media.SlimmingPlan) {
			a.post(func() {
				if atomic.LoadUint64(&a.slimRunSeq) != runSeq || !a.SlimRunning.Peek() {
					return
				}
				a.SlimAnalysis.Set(formatSlimPartialSummary(partial, infoCopy.SourceBytes))
			})
		}, func(ev media.SlimScanEvent) {
			a.post(func() {
				if atomic.LoadUint64(&a.slimRunSeq) != runSeq || !a.SlimRunning.Peek() || a.InputPath.Peek() != path {
					return
				}
				evCopy := ev
				a.SlimScan.Set(&evCopy)
				if ev.ActiveSampleIdx >= 0 {
					a.updateSlimScanPreviewFrame(runSeq, path, ev.ActiveTimestamp)
				}
			})
		})
		a.post(func() {
			if atomic.LoadUint64(&a.slimRunSeq) != runSeq {
				return
			}
			a.SlimRunning.Set(false)
			a.SlimProgress.Set(0)
			a.clearCancel(&a.slimCancel)
			a.cancelField(&a.slimScanFrameCancel)
			// Restore normal video preview frame when scan finishes or is cancelled.
			a.SlimScanFrame.Set(nil)
			if err != nil {
				a.SlimScan.Set(nil)
				if errors.Is(err, context.Canceled) {
					a.SlimAnalysis.Set("分析已取消。")
				} else {
					a.SlimAnalysis.Set(err.Error())
				}
				return
			}
			planCopy := plan
			a.SlimPlan.Set(&planCopy)
			a.SlimAnalysis.Set(formatSlimFinalSummary(plan, infoCopy.SourceBytes))
		})
	}()
}

type SlimAdvisory int

const (
	SlimAdvisoryRecommended SlimAdvisory = iota
	SlimAdvisorySmallSaving
	SlimAdvisoryLarger
	SlimAdvisoryQualityFallback
)

type slimPlanAssessment struct {
	Advisory       SlimAdvisory
	NeedsConfirm   bool
	SavingPct      float64
	GrowthPct      float64
	InlineHint     string
	ConfirmTitle   string
	ConfirmMessage string
}

type slimExportOutcome struct {
	DeleteOutput bool
	StatusMsg    string
	TaskDetail   string
}

func assessSlimPlan(plan media.SlimmingPlan, sourceBytes int64) slimPlanAssessment {
	if plan.MinimumSSIM <= 0 {
		res := slimPlanAssessment{
			Advisory:     SlimAdvisoryQualityFallback,
			NeedsConfirm: true,
			InlineHint:   fmt.Sprintf("样本未达到所选保真标准（已回退至 CRF %d），暂不建议瘦身；仍可点击下方按钮并在确认后导出。", plan.CRF),
			ConfirmTitle: "样本未达保真标准，仍要导出？",
		}
		sizeDesc := ""
		if sourceBytes > 0 && plan.EstimatedBytes > 0 {
			res.SavingPct = 100.0 * (1.0 - float64(plan.EstimatedBytes)/float64(sourceBytes))
			switch {
			case plan.EstimatedBytes > sourceBytes:
				res.GrowthPct = 100.0 * (float64(plan.EstimatedBytes)/float64(sourceBytes) - 1.0)
				sizeDesc = fmt.Sprintf("预计输出约 %s，比源文件 %s 大 %.1f%%（约增加 %s）。",
					media.FormatBytes(plan.EstimatedBytes), media.FormatBytes(sourceBytes), res.GrowthPct, media.FormatBytes(plan.EstimatedBytes-sourceBytes))
			case plan.EstimatedBytes == sourceBytes:
				sizeDesc = fmt.Sprintf("预计输出约 %s，与源文件体积基本持平。", media.FormatBytes(plan.EstimatedBytes))
			default:
				sizeDesc = fmt.Sprintf("预计输出约 %s（源文件 %s，预计%s）。",
					media.FormatBytes(plan.EstimatedBytes), media.FormatBytes(sourceBytes), formatSaved(res.SavingPct))
			}
		} else if plan.EstimatedBytes > 0 {
			sizeDesc = fmt.Sprintf("预计输出约 %s。", media.FormatBytes(plan.EstimatedBytes))
		}
		if sizeDesc != "" {
			res.ConfirmMessage = fmt.Sprintf("所有采样档位均未达到所选画质目标的 SSIM 保真标准，分析已回退到高画质候选 CRF %d。\n%s\n\n继续导出可能导致画质未达所选保真标准，且体积可能无法明显缩小。确认后将按回退参数导出并保留输出文件（源文件保持不变）。",
				plan.CRF, sizeDesc)
		} else {
			res.ConfirmMessage = fmt.Sprintf("所有采样档位均未达到所选画质目标的 SSIM 保真标准，分析已回退到高画质候选 CRF %d。\n\n继续导出可能导致画质未达所选保真标准，且体积可能无法明显缩小。确认后将按回退参数导出并保留输出文件（源文件保持不变）。",
				plan.CRF)
		}
		return res
	}

	if sourceBytes <= 0 {
		if !plan.ExpectedToShrink {
			return slimPlanAssessment{
				Advisory:     SlimAdvisoryLarger,
				NeedsConfirm: true,
				InlineHint:   "当前方案预计不会缩小体积，暂不建议瘦身；仍可点击下方按钮并在确认后导出。",
				ConfirmTitle: "预计体积未缩小，仍要导出？",
				ConfirmMessage: fmt.Sprintf("当前样本复核参数为 CRF %d（平均 SSIM %.4f，最低 %.4f），预计输出约 %s，预计不会小于源文件。\n\n继续重编码可能无法节省空间并引入额外画质损耗。确认后将按此参数导出并保留输出文件（源文件保持不变）。",
					plan.CRF, plan.AverageSSIM, plan.MinimumSSIM, media.FormatBytes(plan.EstimatedBytes)),
			}
		}
		return slimPlanAssessment{Advisory: SlimAdvisoryRecommended}
	}

	saving := 100.0 * (1.0 - float64(plan.EstimatedBytes)/float64(sourceBytes))
	switch {
	case !plan.ExpectedToShrink || plan.EstimatedBytes >= sourceBytes:
		if plan.EstimatedBytes > sourceBytes {
			growthPct := 100.0 * (float64(plan.EstimatedBytes)/float64(sourceBytes) - 1.0)
			diffBytes := plan.EstimatedBytes - sourceBytes
			return slimPlanAssessment{
				Advisory:     SlimAdvisoryLarger,
				NeedsConfirm: true,
				SavingPct:    saving,
				GrowthPct:    growthPct,
				InlineHint:   fmt.Sprintf("当前方案预计比源文件大 %.1f%%（增加 %s），暂不建议瘦身；仍可点击下方按钮并在确认后导出。", growthPct, media.FormatBytes(diffBytes)),
				ConfirmTitle: "预计输出大于源文件，仍要导出？",
				ConfirmMessage: fmt.Sprintf("当前样本复核参数为 CRF %d（平均 SSIM %.4f，最低 %.4f）。\n预计输出约 %s，比源文件 %s 大 %.1f%%（约增加 %s）。\n\n源视频本身已高度压缩，继续重编码很可能导致体积变大并引入额外画质损耗。确认后将按此参数导出并保留输出文件（源文件保持不变）。",
					plan.CRF, plan.AverageSSIM, plan.MinimumSSIM,
					media.FormatBytes(plan.EstimatedBytes), media.FormatBytes(sourceBytes), growthPct, media.FormatBytes(diffBytes)),
			}
		}
		return slimPlanAssessment{
			Advisory:     SlimAdvisoryLarger,
			NeedsConfirm: true,
			SavingPct:    saving,
			InlineHint:   "当前方案预计与源文件体积持平，暂不建议瘦身；仍可点击下方按钮并在确认后导出。",
			ConfirmTitle: "预计体积未缩小，仍要导出？",
			ConfirmMessage: fmt.Sprintf("当前样本复核参数为 CRF %d（平均 SSIM %.4f，最低 %.4f）。\n预计输出约 %s，与源文件 %s 基本持平，无法明显节省空间。\n\n继续重编码可能几乎不省空间并引入额外画质损耗。确认后将按此参数导出并保留输出文件（源文件保持不变）。",
				plan.CRF, plan.AverageSSIM, plan.MinimumSSIM,
				media.FormatBytes(plan.EstimatedBytes), media.FormatBytes(sourceBytes)),
		}
	case saving < 5:
		savedBytes := sourceBytes - plan.EstimatedBytes
		savedText := formatSaved(saving)
		return slimPlanAssessment{
			Advisory:     SlimAdvisorySmallSaving,
			NeedsConfirm: true,
			SavingPct:    saving,
			InlineHint:   fmt.Sprintf("当前方案预计仅%s（约 %s，不足 5%%），暂不建议瘦身；仍可点击下方按钮并在确认后导出。", savedText, media.FormatBytes(savedBytes)),
			ConfirmTitle: "预计节省不足 5%，仍要导出？",
			ConfirmMessage: fmt.Sprintf("当前样本复核参数为 CRF %d（平均 SSIM %.4f，最低 %.4f）。\n预计输出约 %s（源文件 %s），预计仅%s（约减少 %s）。\n\n节省空间有限，且实际输出可能更接近源文件体积。确认后将按此参数导出并保留输出文件（源文件保持不变）。",
				plan.CRF, plan.AverageSSIM, plan.MinimumSSIM,
				media.FormatBytes(plan.EstimatedBytes), media.FormatBytes(sourceBytes), savedText, media.FormatBytes(savedBytes)),
		}
	default:
		return slimPlanAssessment{
			Advisory:  SlimAdvisoryRecommended,
			SavingPct: saving,
		}
	}
}

func evaluateSlimExportOutcome(sourceBytes, outputBytes int64, outName string, forced bool) slimExportOutcome {
	if sourceBytes <= 0 || outputBytes <= 0 {
		if outputBytes > 0 {
			return slimExportOutcome{
				StatusMsg:  fmt.Sprintf("瘦身完成：%s（%s）", media.FormatBytes(outputBytes), outName),
				TaskDetail: "已完成",
			}
		}
		return slimExportOutcome{
			StatusMsg:  fmt.Sprintf("瘦身完成（%s）", outName),
			TaskDetail: "已完成",
		}
	}

	saving := 100.0 * (1.0 - float64(outputBytes)/float64(sourceBytes))
	if saving >= 5 {
		return slimExportOutcome{
			StatusMsg:  fmt.Sprintf("瘦身完成：%s · 实际节省 %.1f%%（%s）", media.FormatBytes(outputBytes), saving, outName),
			TaskDetail: "已完成",
		}
	}

	if forced {
		switch {
		case outputBytes > sourceBytes:
			growthPct := 100.0 * (float64(outputBytes)/float64(sourceBytes) - 1.0)
			return slimExportOutcome{
				StatusMsg:  fmt.Sprintf("已按确认导出：%s（比源文件大 %.1f%%，已保留输出：%s）", media.FormatBytes(outputBytes), growthPct, outName),
				TaskDetail: fmt.Sprintf("已保留输出（比源文件大 %.1f%%）", growthPct),
			}
		case outputBytes == sourceBytes:
			return slimExportOutcome{
				StatusMsg:  fmt.Sprintf("已按确认导出：%s（与源文件体积持平，已保留输出：%s）", media.FormatBytes(outputBytes), outName),
				TaskDetail: "已保留输出（与源文件持平）",
			}
		default:
			savedText := formatSaved(saving)
			return slimExportOutcome{
				StatusMsg:  fmt.Sprintf("已按确认导出：%s · 实际%s（不足 5%%，已保留输出：%s）", media.FormatBytes(outputBytes), savedText, outName),
				TaskDetail: fmt.Sprintf("已保留输出（实际%s）", savedText),
			}
		}
	}

	switch {
	case outputBytes > sourceBytes:
		growthPct := 100.0 * (float64(outputBytes)/float64(sourceBytes) - 1.0)
		return slimExportOutcome{
			DeleteOutput: true,
			StatusMsg:    fmt.Sprintf("实际输出 %s（比源文件大 %.1f%%，与预计不符），已删除临时输出；源视频保持不变。", media.FormatBytes(outputBytes), growthPct),
			TaskDetail:   fmt.Sprintf("实际输出 %s（比源文件大 %.1f%%），已删除临时输出", media.FormatBytes(outputBytes), growthPct),
		}
	case outputBytes == sourceBytes:
		return slimExportOutcome{
			DeleteOutput: true,
			StatusMsg:    fmt.Sprintf("实际输出 %s（与源文件持平，与预计不符），已删除临时输出；源视频保持不变。", media.FormatBytes(outputBytes)),
			TaskDetail:   fmt.Sprintf("实际输出 %s（与源文件持平），已删除临时输出", media.FormatBytes(outputBytes)),
		}
	default:
		savedText := formatSaved(saving)
		return slimExportOutcome{
			DeleteOutput: true,
			StatusMsg:    fmt.Sprintf("实际输出 %s（实际%s，不足 5%%，与预计不符），已删除临时输出；源视频保持不变。", media.FormatBytes(outputBytes), savedText),
			TaskDetail:   fmt.Sprintf("实际输出 %s（实际%s，不足 5%%），已删除临时输出", media.FormatBytes(outputBytes), savedText),
		}
	}
}

func (a *AppState) slimAssessmentTracked() (slimPlanAssessment, bool) {
	info := a.VideoInfo.Get()
	plan := a.SlimPlan.Get()
	if info == nil || plan == nil {
		return slimPlanAssessment{}, false
	}
	return assessSlimPlan(*plan, info.SourceBytes), true
}

func (a *AppState) CanExportSlim() bool {
	if a.ExportRunning.Get() || a.SlimRunning.Get() {
		return false
	}
	info := a.VideoInfo.Get()
	plan := a.SlimPlan.Get()
	return info != nil && plan != nil
}

func (a *AppState) RunSlimExport() {
	if a.ExportRunning.Peek() || a.SlimRunning.Peek() {
		return
	}
	path := a.InputPath.Peek()
	info := a.VideoInfo.Peek()
	if path == "" || info == nil {
		return
	}
	plan := a.SlimPlan.Peek()
	if plan == nil {
		msg := "请先点击“分析画面与体积”完成分析后再导出。"
		a.SlimStatus.Set(msg)
		a.StatusText.Set(msg)
		return
	}
	assessment := assessSlimPlan(*plan, info.SourceBytes)
	if assessment.NeedsConfirm {
		a.SlimConfirmTitle.Set(assessment.ConfirmTitle)
		a.SlimConfirmBody.Set(assessment.ConfirmMessage)
		a.SlimConfirmOpen.Set(true)
		return
	}
	a.startSlimExport(false)
}

func (a *AppState) ConfirmSlimExport() {
	a.SlimConfirmOpen.Set(false)
	if a.ExportRunning.Peek() || a.SlimRunning.Peek() {
		return
	}
	if a.InputPath.Peek() == "" || a.VideoInfo.Peek() == nil || a.SlimPlan.Peek() == nil {
		return
	}
	a.startSlimExport(true)
}

func (a *AppState) startSlimExport(forced bool) {
	if a.ExportRunning.Peek() || a.SlimRunning.Peek() {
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

	ctx := a.beginExport("智能瘦身", "正在进行视频瘦身", outDir)
	if forced {
		a.SlimStatus.Set("正在按已确认的参数进行瘦身导出…")
	} else {
		a.SlimStatus.Set("正在按采样建议进行瘦身…")
	}
	infoCopy := *info
	planCopy := *plan

	slimAudioKbps := slimAudioBaseBitrateKbps(infoCopy)
	slimCopyAudio := shouldCopySlimAudio(infoCopy, format, slimAudioKbps)

	go func() {
		defer a.post(a.finishExport)
		outPath, size, err := a.exportFullVideo(ctx, path, outDir, "_slim", infoCopy, media.ExportOptions{
			Quality:           planCopy.CRF,
			Format:            format,
			AudioBitrateKbps:  slimAudioKbps,
			Encoder:           encoder,
			Preset:            "medium",
			IncludeAudio:      true,
			CopyAudio:         slimCopyAudio,
			PreserveSubtitles: len(infoCopy.SubtitleStreams) > 0,
			OutputWidth:       planCopy.OutputWidth,
			OutputHeight:      planCopy.OutputHeight,
			SquarePixels:      planCopy.SquarePixels,
		})
		var outcome slimExportOutcome
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				a.markExportTask(TaskCancelled, "瘦身已取消")
			} else {
				a.markExportTask(TaskFailed, err.Error())
			}
		} else {
			outcome = evaluateSlimExportOutcome(infoCopy.SourceBytes, size, filepath.Base(outPath), forced)
			a.markExportTask(TaskDone, outcome.TaskDetail)
		}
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
			if outcome.DeleteOutput {
				_ = os.Remove(outPath)
				a.SlimStatus.Set(outcome.StatusMsg)
				a.StatusText.Set(outcome.StatusMsg)
				return
			}
			a.lastExportPath.Set(outPath)
			a.SlimStatus.Set(outcome.StatusMsg)
			a.StatusText.Set(outcome.StatusMsg)
		})
	}()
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
	outPath, err := media.UniquePath(outDir, stem+suffix+"."+ext)
	if err != nil {
		return "", 0, err
	}
	a.post(func() { a.exportTarget.Set(outPath) })
	partialPath := filepath.Join(outDir, fmt.Sprintf(".acaycut-%d.%s", time.Now().UnixNano(), ext))

	opts.Input = input
	opts.Destination = partialPath
	opts.Info = info
	opts.Segment = media.NewSegment(0, "完整视频", 0, info.Duration)
	opts.UseGPU = a.UseGPU.Peek()
	opts.GPU = a.GPUInfo.Peek()
	opts.Progress = func(p float64) {
		a.post(func() { a.ExportProgress.Set(p) })
	}

	if err := media.Export(ctx, opts); err != nil {
		_ = os.Remove(partialPath)
		return "", 0, err
	}
	finalOut, err := commitPartialFile(partialPath, outPath)
	if err != nil {
		return "", 0, err
	}
	outPath = finalOut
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

func parseCompTune(label string) string {
	switch strings.TrimSpace(label) {
	case "实拍 / 电影":
		return "film"
	case "动画 / 录屏":
		return "animation"
	case "胶片噪点":
		return "grain"
	case "轻量解码":
		return "fastdecode"
	default:
		return ""
	}
}

func parseDeinterlaceLabel(label string) string {
	switch strings.TrimSpace(label) {
	case "关闭":
		return "off"
	case "强制反交错":
		return "on"
	default:
		return "auto"
	}
}

func effectiveOutputDimensions(info media.VideoInfo, maxEdge int) (int, int) {
	w := float64(info.Width)
	h := float64(info.Height)
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	if info.SampleAspectRatio > 0 && math.Abs(info.SampleAspectRatio-1) > 0.01 {
		w *= info.SampleAspectRatio
	}
	if maxEdge > 0 && math.Max(w, h) > float64(maxEdge) {
		scale := float64(maxEdge) / math.Max(w, h)
		w *= scale
		h *= scale
	}
	outW := max(2, int(math.Floor(w/2))*2)
	outH := max(2, int(math.Floor(h/2))*2)
	return outW, outH
}

func slimAudioBaseBitrateKbps(info media.VideoInfo) int {
	// Multi-track exports scale per track inside media.buildAudioExportArgs from a stereo base rate.
	if len(info.AudioStreams) > 1 {
		return 160
	}
	rec, _ := media.RecommendedAudioBitrateKbps(160, info.AudioChannels, false)
	return rec
}

func shouldCopySlimAudio(info media.VideoInfo, format string, targetAudioKbps int) bool {
	if !info.CanCopyAudio(format) {
		return false
	}
	if format == "mkv" {
		return true
	}
	if len(info.AudioStreams) > 1 {
		for _, st := range info.AudioStreams {
			trackTarget, _ := media.RecommendedAudioBitrateKbps(160, st.Channels, false)
			if st.Bitrate == nil || *st.Bitrate <= 0 || *st.Bitrate/1000.0 > float64(trackTarget) {
				return false
			}
		}
		return true
	}
	return info.AudioBitrate != nil && *info.AudioBitrate > 0 && *info.AudioBitrate/1000.0 <= float64(targetAudioKbps)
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

func parseRotationModeLabel(label string) media.RotationMode {
	if strings.Contains(label, "真旋转") {
		return media.RotationModeReencode
	}
	return media.RotationModeAuto
}

func formatShortNum(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

func formatSlimPartialSummary(partial media.SlimmingPlan, sourceBytes int64) string {
	saving := 0.0
	if sourceBytes > 0 {
		saving = 100.0 * (1.0 - float64(partial.EstimatedBytes)/float64(sourceBytes))
	}
	if sourceBytes > 0 && saving >= 0.1 {
		return fmt.Sprintf("初步评估 CRF %d · 平均 SSIM %.4f · 预计 %s（节省 %.1f%%），正在复核导出档位…",
			partial.CRF, partial.AverageSSIM, media.FormatBytes(partial.EstimatedBytes), saving)
	}
	return fmt.Sprintf("初步评估 CRF %d · 平均 SSIM %.4f · 预计 %s，正在复核导出档位…",
		partial.CRF, partial.AverageSSIM, media.FormatBytes(partial.EstimatedBytes))
}

func formatSlimFinalSummary(plan media.SlimmingPlan, sourceBytes int64) string {
	if plan.MinimumSSIM <= 0 {
		if sourceBytes > 0 && plan.EstimatedBytes > 0 {
			switch {
			case plan.EstimatedBytes > sourceBytes:
				growthPct := 100.0 * (float64(plan.EstimatedBytes)/float64(sourceBytes) - 1.0)
				return fmt.Sprintf("样本未达到所选保真标准，已回退到高画质候选 CRF %d（暂不建议瘦身）。\n预计 %s（不小于源文件 %s，预计变大 %.1f%%，增加 %s）。",
					plan.CRF, media.FormatBytes(plan.EstimatedBytes), media.FormatBytes(sourceBytes), growthPct, media.FormatBytes(plan.EstimatedBytes-sourceBytes))
			case plan.EstimatedBytes == sourceBytes:
				return fmt.Sprintf("样本未达到所选保真标准，已回退到高画质候选 CRF %d（暂不建议瘦身）。\n预计 %s（不小于源文件，与源文件体积基本持平）。",
					plan.CRF, media.FormatBytes(plan.EstimatedBytes))
			default:
				saving := 100.0 * (1.0 - float64(plan.EstimatedBytes)/float64(sourceBytes))
				return fmt.Sprintf("样本未达到所选保真标准，已回退到高画质候选 CRF %d（暂不建议瘦身）。\n预计 %s（源文件 %s，预计%s）。",
					plan.CRF, media.FormatBytes(plan.EstimatedBytes), media.FormatBytes(sourceBytes), formatSaved(saving))
			}
		}
		return fmt.Sprintf("样本未达到所选保真标准，已回退到高画质候选 CRF %d，暂不建议瘦身。", plan.CRF)
	}
	extra := ""
	if plan.SquarePixels {
		extra = fmt.Sprintf(" · 输出 %d × %d 方形像素", plan.OutputWidth, plan.OutputHeight)
	}
	header := fmt.Sprintf("建议 CRF %d · 平均 SSIM %.4f · 最低样本 SSIM %.4f%s",
		plan.CRF, plan.AverageSSIM, plan.MinimumSSIM, extra)
	if sourceBytes <= 0 {
		if !plan.ExpectedToShrink {
			return fmt.Sprintf("%s\n预计 %s（不小于源文件，暂不建议瘦身）。已按导出档位复核样本。",
				header, media.FormatBytes(plan.EstimatedBytes))
		}
		return fmt.Sprintf("%s\n预计 %s。已按导出档位复核样本。", header, media.FormatBytes(plan.EstimatedBytes))
	}
	saving := 100.0 * (1.0 - float64(plan.EstimatedBytes)/float64(sourceBytes))
	switch {
	case !plan.ExpectedToShrink || plan.EstimatedBytes >= sourceBytes:
		if plan.EstimatedBytes > sourceBytes {
			growthPct := 100.0 * (float64(plan.EstimatedBytes)/float64(sourceBytes) - 1.0)
			return fmt.Sprintf("%s\n预计 %s（不小于源文件 %s，预计变大 %.1f%%，增加 %s，暂不建议瘦身）。已按导出档位复核样本。",
				header, media.FormatBytes(plan.EstimatedBytes), media.FormatBytes(sourceBytes), growthPct, media.FormatBytes(plan.EstimatedBytes-sourceBytes))
		}
		return fmt.Sprintf("%s\n预计 %s（不小于源文件，与源文件体积基本持平，暂不建议瘦身）。已按导出档位复核样本。",
			header, media.FormatBytes(plan.EstimatedBytes))
	case saving < 5:
		return fmt.Sprintf("%s\n预计 %s（仅%s，约减少 %s，不足 5%%，暂不建议瘦身）。已按导出档位复核样本。",
			header, media.FormatBytes(plan.EstimatedBytes), formatSaved(saving), media.FormatBytes(sourceBytes-plan.EstimatedBytes))
	default:
		return fmt.Sprintf("%s\n预计 %s，预计节省 %.1f%%（约减少 %s）。已按导出档位复核样本。",
			header, media.FormatBytes(plan.EstimatedBytes), saving, media.FormatBytes(sourceBytes-plan.EstimatedBytes))
	}
}

func formatSaved(saved float64) string {
	if saved >= 0.1 {
		return fmt.Sprintf("节省 %.1f%%", saved)
	}
	if saved > 0 {
		return "节省 <0.1%"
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
