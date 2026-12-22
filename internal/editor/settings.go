package editor

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"github.com/mcxen/AcayCut/internal/media"
	appupdater "github.com/mcxen/AcayCut/internal/updater"
)

const settingsFileName = "settings.json"

var (
	themeOptions          = []string{"跟随系统", "浅色", "深色"}
	defaultFormatOptions  = []string{"跟随源文件", "MP4", "MOV", "MKV"}
	parallelExportOptions = []string{"自动", "1", "2", "3", "4"}
	updateSourceOptions   = []string{"自动", "GitHub", "tvv.tw 镜像"}
)

type AppSettings struct {
	Theme                string `json:"theme"`
	DefaultOutputDir     string `json:"defaultOutputDir"`
	SharedCrop           bool   `json:"sharedCrop"`
	DefaultExportMode    string `json:"defaultExportMode"`
	DefaultExportFormat  string `json:"defaultExportFormat"`
	DefaultExportQuality string `json:"defaultExportQuality"`
	DefaultCompMode      string `json:"defaultCompMode"`
	DefaultCompCodec     string `json:"defaultCompCodec"`
	DefaultSlimCodec     string `json:"defaultSlimCodec"`
	PreventSizeIncrease  bool   `json:"preventSizeIncrease"`
	UseGPU               *bool  `json:"useGPU,omitempty"`
	MaxParallelExports   int    `json:"maxParallelExports"`
}

func DefaultSettings() AppSettings {
	return AppSettings{
		Theme:                "system",
		DefaultOutputDir:     "",
		SharedCrop:           true,
		DefaultExportMode:    "快速复制",
		DefaultExportFormat:  "跟随源文件",
		DefaultExportQuality: "均衡",
		DefaultCompMode:      "自动档 · 均衡",
		DefaultCompCodec:     "H.264",
		DefaultSlimCodec:     "HEVC / H.265",
		PreventSizeIncrease:  true,
		UseGPU:               nil,
		MaxParallelExports:   0,
	}
}

func settingsFilePath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("user data directory unavailable")
	}
	return filepath.Join(dir, settingsFileName), nil
}

func LoadSettings() AppSettings {
	cfg := DefaultSettings()
	p, err := settingsFilePath()
	if err != nil {
		return cfg
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return cfg
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return DefaultSettings()
	}
	return normalizeSettings(cfg)
}

func SaveSettings(cfg AppSettings) error {
	cfg = normalizeSettings(cfg)
	p, err := settingsFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return os.WriteFile(p, raw, 0o644)
	}
	return nil
}

func normalizeSettings(cfg AppSettings) AppSettings {
	def := DefaultSettings()
	switch cfg.Theme {
	case "system", "light", "dark":
	default:
		cfg.Theme = def.Theme
	}
	cfg.DefaultOutputDir = strings.TrimSpace(cfg.DefaultOutputDir)
	if !containsOption(exportModeOptions, cfg.DefaultExportMode) {
		cfg.DefaultExportMode = def.DefaultExportMode
	}
	if !containsOption(defaultFormatOptions, cfg.DefaultExportFormat) {
		cfg.DefaultExportFormat = def.DefaultExportFormat
	}
	if !containsOption(exportQualityOptions, cfg.DefaultExportQuality) {
		cfg.DefaultExportQuality = def.DefaultExportQuality
	}
	if !containsOption(compModeOptions, cfg.DefaultCompMode) {
		cfg.DefaultCompMode = def.DefaultCompMode
	}
	if !containsOption(codecOptions, cfg.DefaultCompCodec) {
		cfg.DefaultCompCodec = def.DefaultCompCodec
	}
	if !containsOption(codecOptions, cfg.DefaultSlimCodec) {
		cfg.DefaultSlimCodec = def.DefaultSlimCodec
	}
	if cfg.MaxParallelExports < 0 {
		cfg.MaxParallelExports = 0
	}
	if cfg.MaxParallelExports > 4 {
		cfg.MaxParallelExports = 4
	}
	return cfg
}

func containsOption(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func themeKeyToLabel(key string) string {
	switch key {
	case "light":
		return "浅色"
	case "dark":
		return "深色"
	default:
		return "跟随系统"
	}
}

func themeLabelToKey(label string) string {
	switch label {
	case "浅色":
		return "light"
	case "深色":
		return "dark"
	default:
		return "system"
	}
}

func ApplyThemeKey(key string) {
	switch key {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func parallelToLabel(n int) string {
	if n <= 0 {
		return "自动"
	}
	if n > 4 {
		n = 4
	}
	return strconv.Itoa(n)
}

func labelToParallel(label string) int {
	n, err := strconv.Atoi(strings.TrimSpace(label))
	if err != nil || n <= 0 {
		return 0
	}
	if n > 4 {
		return 4
	}
	return n
}

func updateSourceChoiceToLabel(choice string) string {
	return appupdater.SourceName(choice)
}

func updateSourceLabelToChoice(label string) string {
	switch label {
	case "GitHub":
		return appupdater.SourceGitHub
	case "tvv.tw 镜像":
		return appupdater.SourceMirror
	default:
		return appupdater.SourceAuto
	}
}

func (a *AppState) currentSettingsSnapshot() AppSettings {
	var gpuPref *bool
	if a.userSetGPU {
		v := a.UseGPU.Peek()
		gpuPref = &v
	}
	return normalizeSettings(AppSettings{
		Theme:                themeLabelToKey(a.SettingsTheme.Peek()),
		DefaultOutputDir:     strings.TrimSpace(a.SettingsDefaultOutputDir.Peek()),
		SharedCrop:           a.SharedCrop.Peek(),
		DefaultExportMode:    a.SettingsDefaultExportMode.Peek(),
		DefaultExportFormat:  a.SettingsDefaultExportFormat.Peek(),
		DefaultExportQuality: a.SettingsDefaultExportQuality.Peek(),
		DefaultCompMode:      a.SettingsDefaultCompMode.Peek(),
		DefaultCompCodec:     a.SettingsDefaultCompCodec.Peek(),
		DefaultSlimCodec:     a.SettingsDefaultSlimCodec.Peek(),
		PreventSizeIncrease:  a.SettingsPreventSizeIncrease.Peek(),
		UseGPU:               gpuPref,
		MaxParallelExports:   labelToParallel(a.SettingsParallelExports.Peek()),
	})
}

func (a *AppState) SaveCurrentSettings() {
	cfg := a.currentSettingsSnapshot()
	ApplyThemeKey(cfg.Theme)
	_ = SaveSettings(cfg)
}

func (a *AppState) OnSettingsGeneralChanged() {
	a.SaveCurrentSettings()
	if dir := strings.TrimSpace(a.SettingsDefaultOutputDir.Peek()); dir != "" && a.OutputDirectory.Peek() == "" {
		a.OutputDirectory.Set(dir)
	}
}

func (a *AppState) OnSettingsExportChanged() {
	a.ExportMode.Set(a.SettingsDefaultExportMode.Peek())
	if f := a.SettingsDefaultExportFormat.Peek(); f != "跟随源文件" {
		a.ExportFormat.Set(f)
		a.CompFormat.Set(f)
	}
	a.ExportQuality.Set(a.SettingsDefaultExportQuality.Peek())
	a.CompMode.Set(a.SettingsDefaultCompMode.Peek())
	a.OnCompressionModeChanged()
	a.CompCodec.Set(a.SettingsDefaultCompCodec.Peek())
	a.SlimCodec.Set(a.SettingsDefaultSlimCodec.Peek())
	a.SaveCurrentSettings()
	a.UpdateCompressionEstimate()
}

func (a *AppState) OnSettingsPreventSizeChanged() {
	a.SaveCurrentSettings()
	a.UpdateCompressionEstimate()
}

func (a *AppState) OnSettingsGPUChanged() {
	if !a.GPUInfo.Peek().Available() {
		a.UseGPU.Set(false)
		return
	}
	a.userSetGPU = true
	a.SaveCurrentSettings()
	if a.SlimPlan.Peek() != nil {
		a.InvalidateSlimPlan()
	}
	a.UpdateCompressionEstimate()
}

func (a *AppState) OnSettingsParallelChanged() {
	a.SaveCurrentSettings()
}

func (a *AppState) OnSettingsAutoUpdateChanged() {
	if mygo.Updater.Enabled() {
		updater.SetAutomaticChecks(a.SettingsAutoUpdate.Peek())
	}
}

func (a *AppState) OnSettingsUpdateSourceChanged() {
	choice := updateSourceLabelToChoice(a.SettingsUpdateSource.Peek())
	a.UpdateSource.Set(choice)
	_ = appupdater.SaveSource(choice)
	if mygo.Updater.Enabled() {
		appupdater.ApplySource(choice)
	}
}

func (a *AppState) ChooseDefaultOutputDirDialog() {
	parent := a.settingsWin
	if parent == nil {
		parent = a.win
	}
	defaultPath := strings.TrimSpace(a.SettingsDefaultOutputDir.Peek())
	if defaultPath == "" {
		defaultPath = a.OutputDirectory.Peek()
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            parent,
			Title:             "选择默认导出目录",
			Directory:         true,
			CreateDirectories: true,
			DefaultPath:       defaultPath,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := paths[0]
		a.post(func() {
			a.SettingsDefaultOutputDir.Set(chosen)
			a.OutputDirectory.Set(chosen)
			a.SaveCurrentSettings()
		})
	}()
}

func (a *AppState) ClearDefaultOutputDir() {
	a.SettingsDefaultOutputDir.Set("")
	a.SaveCurrentSettings()
}

func (a *AppState) ResetSettingsToDefaults() {
	def := DefaultSettings()
	a.userSetGPU = false
	a.SettingsTheme.Set(themeKeyToLabel(def.Theme))
	a.SettingsDefaultOutputDir.Set(def.DefaultOutputDir)
	a.SharedCrop.Set(def.SharedCrop)
	a.SettingsDefaultExportMode.Set(def.DefaultExportMode)
	a.SettingsDefaultExportFormat.Set(def.DefaultExportFormat)
	a.SettingsDefaultExportQuality.Set(def.DefaultExportQuality)
	a.SettingsDefaultCompMode.Set(def.DefaultCompMode)
	a.SettingsDefaultCompCodec.Set(def.DefaultCompCodec)
	a.SettingsDefaultSlimCodec.Set(def.DefaultSlimCodec)
	a.SettingsPreventSizeIncrease.Set(def.PreventSizeIncrease)
	a.SettingsParallelExports.Set(parallelToLabel(def.MaxParallelExports))
	a.UseGPU.Set(a.GPUInfo.Peek().Available())

	a.ExportMode.Set(def.DefaultExportMode)
	a.ExportQuality.Set(def.DefaultExportQuality)
	a.CompMode.Set(def.DefaultCompMode)
	a.CompCodec.Set(def.DefaultCompCodec)
	a.SlimCodec.Set(def.DefaultSlimCodec)
	a.OnCompressionModeChanged()

	a.UpdateSource.Set(appupdater.SourceAuto)
	a.SettingsUpdateSource.Set(updateSourceChoiceToLabel(appupdater.SourceAuto))
	_ = appupdater.SaveSource(appupdater.SourceAuto)
	if mygo.Updater.Enabled() {
		appupdater.ApplySource(appupdater.SourceAuto)
		updater.SetAutomaticChecks(true)
		a.SettingsAutoUpdate.Set(true)
	}

	ApplyThemeKey(def.Theme)
	_ = SaveSettings(def)
	a.UpdateCompressionEstimate()
}

func (a *AppState) OpenSettingsWindow() {
	a.mu.Lock()
	existing := a.settingsWin
	a.mu.Unlock()
	if existing != nil && !existing.IsDestroyed() {
		existing.Show()
		existing.Focus()
		return
	}

	if mygo.Updater.Enabled() {
		a.SettingsAutoUpdate.Set(updater.AutomaticChecks())
	}
	a.SettingsUpdateSource.Set(updateSourceChoiceToLabel(a.UpdateSource.Peek()))

	var sw *mygo.Window
	sw = mygo.NewWindow(mygo.WindowOptions{
		Title:     "设置",
		Width:     680,
		Height:    540,
		MinWidth:  560,
		MinHeight: 440,
		StateKey:  "settings",
		Content: ui.View(func() {
			a.renderSettingsWindow()
		}),
	})
	sw.OnClosed(func() {
		a.mu.Lock()
		if a.settingsWin == sw {
			a.settingsWin = nil
		}
		a.mu.Unlock()
	})
	a.mu.Lock()
	a.settingsWin = sw
	a.mu.Unlock()
	sw.Focus()
}

func (a *AppState) CloseSettingsWindow() {
	a.mu.Lock()
	sw := a.settingsWin
	a.settingsWin = nil
	a.mu.Unlock()
	if sw != nil && !sw.IsDestroyed() {
		sw.Close()
	}
}

func (a *AppState) ParallelExportWorkers(total int, fastCopy, useGPU bool, gpuInfo media.GPUInfo) int {
	if total <= 1 {
		return 1
	}
	if custom := labelToParallel(a.SettingsParallelExports.Peek()); custom > 0 {
		if custom > total {
			return total
		}
		return custom
	}
	workers := 2
	if fastCopy {
		workers = 4
	} else if useGPU && gpuInfo.Available() {
		workers = gpuInfo.ParallelEncodes()
	}
	if workers > total {
		workers = total
	}
	if workers < 1 {
		workers = 1
	}
	return workers
}
