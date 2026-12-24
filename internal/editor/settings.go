package editor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	appupdater "github.com/mcxen/AcayCut/internal/updater"
)

const settingsFileName = "settings.json"

var (
	themeOptions             = []string{"跟随系统", "浅色", "深色"}
	defaultFormatOptions     = []string{"跟随源视频", "MP4", "MOV", "MKV"}
	defaultCompPresetOptions = []string{"自动档 · 高画质", "自动档 · 均衡", "自动档 · 体积优先"}
	defaultEncoderOptions    = []string{"H.264", "HEVC / H.265"}
	parallelTaskOptions      = []string{"自动", "1", "2", "3", "4"}
	updateSourceOptions      = []string{"自动", "GitHub", "tvv.tw 镜像"}
)

type AppSettings struct {
	Theme               string `json:"theme"`
	DefaultOutputDir    string `json:"default_output_dir"`
	DefaultExportFormat string `json:"default_export_format"`
	DefaultCompPreset   string `json:"default_comp_preset"`
	DefaultEncoder      string `json:"default_encoder"`
	HardwareAccel       *bool  `json:"hardware_accel"`
	MaxParallelTasks    int    `json:"max_parallel_tasks"`
	LeftDrawerPinned    bool   `json:"left_drawer_pinned,omitempty"`
	RightDrawerPinned   bool   `json:"right_drawer_pinned,omitempty"`
}

func boolPtr(v bool) *bool { return &v }

func DefaultAppSettings() AppSettings {
	return AppSettings{
		Theme:               "system",
		DefaultOutputDir:    "",
		DefaultExportFormat: "",
		DefaultCompPreset:   "medium",
		DefaultEncoder:      "h264",
		HardwareAccel:       boolPtr(true),
		MaxParallelTasks:    0,
	}
}

func (s AppSettings) HardwareAccelEnabled() bool {
	if s.HardwareAccel == nil {
		return true
	}
	return *s.HardwareAccel
}

func (s AppSettings) normalized() AppSettings {
	out := s
	out.Theme = normalizeThemeKey(out.Theme)
	out.DefaultOutputDir = strings.TrimSpace(out.DefaultOutputDir)
	out.DefaultExportFormat = normalizeFormatKey(out.DefaultExportFormat)
	out.DefaultCompPreset = normalizeCompPresetKey(out.DefaultCompPreset)
	out.DefaultEncoder = normalizeEncoderKey(out.DefaultEncoder)
	if out.HardwareAccel == nil {
		out.HardwareAccel = boolPtr(true)
	}
	if out.MaxParallelTasks < 0 {
		out.MaxParallelTasks = 0
	}
	if out.MaxParallelTasks > 4 {
		out.MaxParallelTasks = 4
	}
	return out
}

func SettingsPath() (string, error) {
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		return filepath.Join(dir, settingsFileName), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "AcayCut", settingsFileName), nil
}

func LoadAppSettings() AppSettings {
	def := DefaultAppSettings()
	p, err := SettingsPath()
	if err != nil {
		return def
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return def
	}
	var cfg AppSettings
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return def
	}
	return cfg.normalized()
}

func SaveAppSettings(cfg AppSettings) error {
	p, err := SettingsPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg.normalized(), "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err == nil {
		if renameErr := os.Rename(tmp, p); renameErr == nil {
			return nil
		}
		_ = os.Remove(tmp)
	}
	return os.WriteFile(p, raw, 0o644)
}

func ApplyThemeSetting(theme string) {
	switch normalizeThemeKey(theme) {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func normalizeThemeKey(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "light", "浅色":
		return "light"
	case "dark", "深色":
		return "dark"
	default:
		return "system"
	}
}

func themeLabel(key string) string {
	switch normalizeThemeKey(key) {
	case "light":
		return "浅色"
	case "dark":
		return "深色"
	default:
		return "跟随系统"
	}
}

func normalizeFormatKey(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "mp4":
		return "mp4"
	case "mov":
		return "mov"
	case "mkv":
		return "mkv"
	default:
		return ""
	}
}

func defaultFormatLabel(key string) string {
	switch normalizeFormatKey(key) {
	case "mp4":
		return "MP4"
	case "mov":
		return "MOV"
	case "mkv":
		return "MKV"
	default:
		return "跟随源视频"
	}
}

func normalizeCompPresetKey(v string) string {
	switch strings.TrimSpace(v) {
	case "high", "自动档 · 高画质":
		return "high"
	case "small", "自动档 · 体积优先":
		return "small"
	default:
		return "medium"
	}
}

func compPresetLabel(key string) string {
	switch normalizeCompPresetKey(key) {
	case "high":
		return "自动档 · 高画质"
	case "small":
		return "自动档 · 体积优先"
	default:
		return "自动档 · 均衡"
	}
}

func normalizeEncoderKey(v string) string {
	lower := strings.ToLower(strings.TrimSpace(v))
	if strings.Contains(lower, "265") || strings.Contains(lower, "hevc") {
		return "hevc"
	}
	return "h264"
}

func encoderLabel(key string) string {
	if normalizeEncoderKey(key) == "hevc" {
		return "HEVC / H.265"
	}
	return "H.264"
}

func parallelTasksLabel(n int) string {
	if n >= 1 && n <= 4 {
		return strconv.Itoa(n)
	}
	return "自动"
}

func parseParallelTasksLabel(label string) int {
	n, err := strconv.Atoi(strings.TrimSpace(label))
	if err != nil || n < 1 || n > 4 {
		return 0
	}
	return n
}

func updateSourceKeyFromLabel(label string) string {
	switch strings.TrimSpace(label) {
	case "GitHub":
		return appupdater.SourceGitHub
	case "tvv.tw 镜像":
		return appupdater.SourceMirror
	default:
		return appupdater.SourceAuto
	}
}

func (a *AppState) currentAppSettings() AppSettings {
	leftPinned := false
	if a.QueueDrawerPinned != nil {
		leftPinned = a.QueueDrawerPinned.Peek()
	}
	rightPinned := false
	if a.RightDrawerPinned != nil {
		rightPinned = a.RightDrawerPinned.Peek()
	}
	return AppSettings{
		Theme:               normalizeThemeKey(a.ThemeSetting.Peek()),
		DefaultOutputDir:    strings.TrimSpace(a.DefaultOutputDir.Peek()),
		DefaultExportFormat: normalizeFormatKey(a.DefaultExportFormat.Peek()),
		DefaultCompPreset:   normalizeCompPresetKey(a.DefaultCompPreset.Peek()),
		DefaultEncoder:      normalizeEncoderKey(a.DefaultEncoder.Peek()),
		HardwareAccel:       boolPtr(a.HardwareAccelPref.Peek()),
		MaxParallelTasks:    parseParallelTasksLabel(a.MaxParallelTasks.Peek()),
		LeftDrawerPinned:    leftPinned,
		RightDrawerPinned:   rightPinned,
	}.normalized()
}

func (a *AppState) persistSettings() {
	if err := SaveAppSettings(a.currentAppSettings()); err != nil {
		a.SettingsStatus.Set("保存设置失败：" + err.Error())
		return
	}
	a.SettingsStatus.Set("所有更改自动保存并即时生效")
}

func (a *AppState) OnThemeSettingChanged() {
	ApplyThemeSetting(a.ThemeSetting.Peek())
	a.persistSettings()
}

func (a *AppState) ChooseDefaultOutputDirDialog() {
	parent := a.settingsWin
	if parent == nil || parent.IsDestroyed() {
		parent = a.win
	}
	defaultPath := a.DefaultOutputDir.Peek()
	if defaultPath == "" {
		defaultPath = a.OutputDirectory.Peek()
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            parent,
			Title:             "选择默认输出目录",
			Directory:         true,
			CreateDirectories: true,
			DefaultPath:       defaultPath,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		dir := strings.TrimSpace(paths[0])
		a.post(func() {
			a.DefaultOutputDir.Set(dir)
			if dir != "" {
				a.OutputDirectory.Set(dir)
			}
			a.persistSettings()
		})
	}()
}

func (a *AppState) ClearDefaultOutputDir() {
	a.DefaultOutputDir.Set("")
	if path := a.InputPath.Peek(); path != "" {
		a.OutputDirectory.Set(filepath.Dir(path))
	} else {
		a.OutputDirectory.Set("")
	}
	a.persistSettings()
}

func (a *AppState) OnDefaultExportFormatChanged() {
	fmtKey := normalizeFormatKey(a.DefaultExportFormat.Peek())
	if fmtKey != "" {
		label := defaultFormatLabel(fmtKey)
		a.ExportFormat.Set(label)
		a.CompFormat.Set(label)
		if (label == "MP4" || label == "MKV") && a.SlimFormat.Peek() != label {
			a.SlimFormat.Set(label)
			if a.SlimPlan.Peek() != nil || a.SlimRunning.Peek() {
				a.InvalidateSlimPlan()
			}
		}
	} else if path := a.InputPath.Peek(); path != "" {
		a.ExportFormat.Set(formatForVideoPath(path))
	}
	a.UpdateCompressionEstimate()
	a.persistSettings()
}

func (a *AppState) OnDefaultCompPresetChanged() {
	a.CompMode.Set(compPresetLabel(a.DefaultCompPreset.Peek()))
	a.OnCompressionModeChanged()
	a.persistSettings()
}

func (a *AppState) OnDefaultEncoderChanged() {
	a.CompCodec.Set(encoderLabel(a.DefaultEncoder.Peek()))
	a.UpdateCompressionEstimate()
	a.persistSettings()
}

func (a *AppState) OnHardwareAccelChanged() {
	enabled := a.HardwareAccelPref.Peek()
	if a.GPUInfo.Peek().Available() {
		prev := a.UseGPU.Peek()
		a.UseGPU.Set(enabled)
		if prev != enabled && (a.SlimPlan.Peek() != nil || a.SlimRunning.Peek()) {
			a.InvalidateSlimPlan()
		}
	} else {
		a.UseGPU.Set(false)
	}
	a.persistSettings()
}

func (a *AppState) OnMaxParallelTasksChanged() {
	a.persistSettings()
}

func (a *AppState) OnAutoUpdateChecksChanged() {
	if !mygo.Updater.Enabled() {
		return
	}
	on := a.AutoUpdateChecks.Peek()
	updater.SetAutomaticChecks(on)
	if !on && a.AutoUpdateDownloads.Peek() {
		a.AutoUpdateDownloads.Set(false)
		updater.SetAutomaticDownloads(false)
	}
}

func (a *AppState) OnAutoUpdateDownloadsChanged() {
	if !mygo.Updater.Enabled() {
		return
	}
	updater.SetAutomaticDownloads(a.AutoUpdateDownloads.Peek())
}

func (a *AppState) OnUpdateSourceLabelChanged() {
	if !mygo.Updater.Enabled() {
		return
	}
	choice := updateSourceKeyFromLabel(a.UpdateSourceLabel.Peek())
	a.UpdateSource.Set(choice)
	_ = appupdater.SaveSource(choice)
	appupdater.ApplySource(choice)
}

func (a *AppState) ResetDefaultSettings() {
	def := DefaultAppSettings()
	a.ThemeSetting.Set(themeLabel(def.Theme))
	ApplyThemeSetting(def.Theme)

	a.DefaultOutputDir.Set(def.DefaultOutputDir)
	if path := a.InputPath.Peek(); path != "" {
		a.OutputDirectory.Set(filepath.Dir(path))
	} else {
		a.OutputDirectory.Set("")
	}

	a.DefaultExportFormat.Set(defaultFormatLabel(def.DefaultExportFormat))
	if path := a.InputPath.Peek(); path != "" {
		a.ExportFormat.Set(formatForVideoPath(path))
	} else {
		a.ExportFormat.Set("MP4")
	}
	prevSlimFormat := a.SlimFormat.Peek()
	a.CompFormat.Set("MP4")
	a.SlimFormat.Set("MP4")

	a.DefaultCompPreset.Set(compPresetLabel(def.DefaultCompPreset))
	a.CompMode.Set(compPresetLabel(def.DefaultCompPreset))
	a.OnCompressionModeChanged()

	a.DefaultEncoder.Set(encoderLabel(def.DefaultEncoder))
	a.CompCodec.Set(encoderLabel(def.DefaultEncoder))
	a.UpdateCompressionEstimate()

	prevUseGPU := a.UseGPU.Peek()
	nextUseGPU := a.GPUInfo.Peek().Available() && def.HardwareAccelEnabled()
	a.HardwareAccelPref.Set(def.HardwareAccelEnabled())
	a.UseGPU.Set(nextUseGPU)
	if (prevSlimFormat != "MP4" || prevUseGPU != nextUseGPU) && (a.SlimPlan.Peek() != nil || a.SlimRunning.Peek()) {
		a.InvalidateSlimPlan()
	}

	a.MaxParallelTasks.Set(parallelTasksLabel(def.MaxParallelTasks))

	if mygo.Updater.Enabled() {
		a.AutoUpdateChecks.Set(true)
		updater.SetAutomaticChecks(true)
		a.AutoUpdateDownloads.Set(false)
		updater.SetAutomaticDownloads(false)
		a.UpdateSource.Set(appupdater.SourceAuto)
		a.UpdateSourceLabel.Set(appupdater.SourceName(appupdater.SourceAuto))
		_ = appupdater.SaveSource(appupdater.SourceAuto)
		appupdater.ApplySource(appupdater.SourceAuto)
	}

	a.persistSettings()
}

func formatForVideoPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mov":
		return "MOV"
	case ".mkv":
		return "MKV"
	default:
		return "MP4"
	}
}
