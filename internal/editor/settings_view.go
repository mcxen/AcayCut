package editor

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mcxen/AcayCut/internal/media"
	appupdater "github.com/mcxen/AcayCut/internal/updater"
)

func (a *AppState) renderSettingsWindow() {
	c := ui.Current()
	light := *ui.LightTheme()
	light.TooltipDelay = 350 * time.Millisecond
	light.TooltipWarm = 400 * time.Millisecond
	dark := *ui.DarkTheme()
	dark.TooltipDelay = 350 * time.Millisecond
	dark.TooltipWarm = 400 * time.Millisecond
	c.SetThemes(&light, &dark)
	c.SetTooltipStyle(styleTooltip)

	ui.Shortcut(ui.Cmd, ui.KeyW, a.CloseSettingsWindow)
	ui.Shortcut(0, ui.KeyEscape, func() {
		if !c.FocusTakesText() {
			a.CloseSettingsWindow()
		}
	})

	tabs := []struct {
		key   string
		label string
		icon  *ui.SVG
	}{
		{"general", "通用", iconSettings},
		{"export", "导出与压缩", iconCompress},
		{"performance", "性能与硬件", iconBolt},
		{"updates", "更新与关于", iconUpdate},
	}

	ui.Column().Style(styleRoot).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			// Left navigation sidebar
			ui.Column().Style(
				s.Width(168), s.NoShrink(true), s.Height(s.Fill),
				s.Padding(14, 10), s.Gap(4),
				s.Background(colorHeaderBg),
				s.BorderWidth(0, 1, 0, 0),
				s.BorderColor(s.Palette.Border),
			).Children(func() {
				for _, tab := range tabs {
					t := tab
					isActive := func() bool { return a.SettingsTab.Get() == t.key }
					ui.Button("").
						Label(t.label).
						Style(
							s.Width(s.Fill),
							s.Padding(8, 10),
							s.Gap(8),
							s.Radius(8),
							s.Align(s.Center),
							s.Justify(s.Start),
							s.Background(s.Transparent),
							s.BorderWidth(0),
							s.FontSize(13),
							s.FontWeight(s.Medium),
							s.TextColor(s.Palette.TextMuted),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
							s.Pressed(s.Scale(0.98)),
							s.When(isActive, s.Of(
								s.Background(colorRowActive),
								s.TextColor(s.Palette.Accent),
								s.FontWeight(s.Semibold),
							)),
							ui.Animate(trPress),
						).
						OnClick(func() { a.SettingsTab.Set(t.key) }).
						Children(func() {
							ui.Icon(t.icon).Style(s.Width(15), s.Height(15))
							ui.Text(t.label).Style(s.NoWrap(true))
						})
				}
			})

			// Right content panel
			ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(18, 20), s.Gap(14)).Children(func() {
					ui.Show(func() bool { return a.SettingsTab.Get() == "general" }, a.renderSettingsGeneral)
					ui.Show(func() bool { return a.SettingsTab.Get() == "export" }, a.renderSettingsExport)
					ui.Show(func() bool { return a.SettingsTab.Get() == "performance" }, a.renderSettingsPerformance)
					ui.Show(func() bool { return a.SettingsTab.Get() == "updates" }, a.renderSettingsUpdates)
				})
			})
		})

		// Footer bar
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(10, 16), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.Background(colorHeaderBg),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Button("恢复默认设置").
				Tooltip("将所有偏好设置恢复为出厂默认值").
				Style(stylePillButton).
				OnClick(a.ResetSettingsToDefaults)
			ui.Text("修改后自动保存").Style(styleMutedSmall)
		})
	})
}

func (a *AppState) renderSettingsGeneral() {
	ui.Text("通用").Style(s.FontSize(16), s.FontWeight(s.Semibold))

	ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
		ui.Text("外观").Style(styleSectionTitle)
		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text("界面主题").Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text("选择浅色、深色或跟随系统外观").Style(styleMutedSmall)
			})
			ui.Select(a.SettingsTheme, themeOptions).Label("界面主题").
				Style(s.Width(148)).
				OnChange(a.OnSettingsGeneralChanged)
		})
	})

	ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
		ui.Text("文件与编辑").Style(styleSectionTitle)
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text("默认导出目录").Style(s.FontSize(13), s.FontWeight(s.Medium))
					ui.Text(func() string {
						if dir := strings.TrimSpace(a.SettingsDefaultOutputDir.Get()); dir != "" {
							return dir
						}
						return "未指定（默认保存到原视频所在文件夹）"
					}).Tooltip(func() string {
						if dir := strings.TrimSpace(a.SettingsDefaultOutputDir.Get()); dir != "" {
							return dir
						}
						return "默认保存到原视频所在文件夹"
					}).Style(styleMutedSmall, s.SingleLine(true))
				})
				ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
					ui.Button("选择目录…").Style(stylePillButton).OnClick(a.ChooseDefaultOutputDirDialog)
					ui.Show(func() bool { return strings.TrimSpace(a.SettingsDefaultOutputDir.Get()) != "" }, func() {
						ui.Button("清除").Tooltip("恢复为跟随原视频所在文件夹").
							Style(stylePillButton).
							OnClick(a.ClearDefaultOutputDir)
					})
				})
			})
		})

		ui.Divider()

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text("多视频统一裁剪比例").Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text("在视频队列中调整裁剪比例时同步适配其他视频").Style(styleMutedSmall)
			})
			ui.Switch(a.SharedCrop, "").Label("多视频统一裁剪比例").
				OnChange(func() {
					a.SyncCropNow()
					a.SaveCurrentSettings()
				})
		})
	})
}

func (a *AppState) renderSettingsExport() {
	ui.Text("导出与压缩").Style(s.FontSize(16), s.FontWeight(s.Semibold))

	ui.Column().Style(styleCard, s.Gap(8)).Children(func() {
		ui.Text("剪辑默认导出").Style(styleSectionTitle)

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Text("默认导出方式").Style(s.FontSize(13))
			ui.Select(a.SettingsDefaultExportMode, exportModeOptions).Label("默认导出方式").
				Style(s.Width(168)).
				OnChange(a.OnSettingsExportChanged)
		})

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Text("默认输出容器").Style(s.FontSize(13))
			ui.Select(a.SettingsDefaultExportFormat, defaultFormatOptions).Label("默认输出容器").
				Style(s.Width(168)).
				OnChange(a.OnSettingsExportChanged)
		})

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Text("精确导出默认画质").Style(s.FontSize(13))
			ui.Select(a.SettingsDefaultExportQuality, exportQualityOptions).Label("精确导出默认画质").
				Style(s.Width(168)).
				OnChange(a.OnSettingsExportChanged)
		})
	})

	ui.Column().Style(styleCard, s.Gap(8)).Children(func() {
		ui.Text("压缩与瘦身默认项").Style(styleSectionTitle)

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Text("默认压缩模式").Style(s.FontSize(13))
			ui.Select(a.SettingsDefaultCompMode, compModeOptions).Label("默认压缩模式").
				Style(s.Width(186)).
				OnChange(a.OnSettingsExportChanged)
		})

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Text("默认压缩编码").Style(s.FontSize(13))
			ui.Select(a.SettingsDefaultCompCodec, codecOptions).Label("默认压缩编码").
				Style(s.Width(168)).
				OnChange(a.OnSettingsExportChanged)
		})

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Text("默认瘦身编码").Style(s.FontSize(13))
			ui.Select(a.SettingsDefaultSlimCodec, codecOptions).Label("默认瘦身编码").
				Style(s.Width(168)).
				OnChange(a.OnSettingsExportChanged)
		})

		ui.Divider()

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text("防体积膨胀保护").Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text("按源视频码率动态限制编码上限；若输出未小于原文件则自动收紧重试，避免越压越大").Style(styleMutedSmall)
			})
			ui.Switch(a.SettingsPreventSizeIncrease, "").Label("防体积膨胀保护").
				OnChange(a.OnSettingsPreventSizeChanged)
		})
	})
}

func (a *AppState) renderSettingsPerformance() {
	ui.Text("性能与硬件").Style(s.FontSize(16), s.FontWeight(s.Semibold))

	ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
		ui.Text("硬件加速").Style(styleSectionTitle)

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text("启用 GPU 硬件加速").Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text(func() string {
					g := a.GPUInfo.Get()
					if !g.Available() {
						return "当前未检测到可用硬件编码器，将使用 CPU 编码"
					}
					return "已检测到 " + g.Summary() + "（关闭后将使用 CPU 编码以获得更高压缩率）"
				}).Style(styleMutedSmall)
			})
			ui.Switch(a.UseGPU, "").Label("启用 GPU 硬件加速").
				Disabled(func() bool { return !a.GPUInfo.Get().Available() || a.ExportRunning.Get() || a.SlimRunning.Get() }).
				OnChange(a.OnSettingsGPUChanged)
		})

		ui.Divider()

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text("多片段并行导出数").Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text("自动模式会按 CPU / GPU 能力分配；调低可减少磁盘与内存占用").Style(styleMutedSmall)
			})
			ui.Select(a.SettingsParallelExports, parallelExportOptions).Label("多片段并行导出数").
				Style(s.Width(120)).
				OnChange(a.OnSettingsParallelChanged)
		})
	})
}

func (a *AppState) renderSettingsUpdates() {
	ui.Text("更新与关于").Style(s.FontSize(16), s.FontWeight(s.Semibold))

	ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
		ui.Text("软件更新").Style(styleSectionTitle)

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(fmt.Sprintf("AcayCut %s", appupdater.VersionString())).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				ui.Text(func() string {
					if !mygo.Updater.Enabled() {
						return "开发版或包管理器安装，不支持应用内自动更新"
					}
					if next := a.UpdateAvailable.Get(); next != "" {
						return fmt.Sprintf("发现新版本 %s，点击右侧按钮立即更新", next)
					}
					if t := updater.LastCheck(); !t.IsZero() {
						return "上次检查：" + t.Local().Format("2006-01-02 15:04")
					}
					return "已是最新版本"
				}).Style(styleMutedSmall)
			})
			ui.Button("检查更新…").Style(stylePillButton).OnClick(func() {
				updater.CheckForUpdates()
			})
		})

		ui.Divider()

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text("每天自动检查更新").Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text("后台静默检查新版本并在顶部显示提示").Style(styleMutedSmall)
			})
			ui.Switch(a.SettingsAutoUpdate, "").Label("每天自动检查更新").
				Disabled(func() bool { return !mygo.Updater.Enabled() }).
				OnChange(a.OnSettingsAutoUpdateChanged)
		})

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text("更新下载源").Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text("自动模式在中文环境下优先使用镜像并校验签名，失败自动回退 GitHub").Style(styleMutedSmall)
			})
			ui.Select(a.SettingsUpdateSource, updateSourceOptions).Label("更新下载源").
				Style(s.Width(148)).
				OnChange(a.OnSettingsUpdateSourceChanged)
		})
	})

	ui.Column().Style(styleCard, s.Gap(6)).Children(func() {
		ui.Text("媒体引擎状态").Style(styleSectionTitle)

		ffmpegPath, ffmpegErr := media.Resolve("ffmpeg")
		ffprobePath, ffprobeErr := media.Resolve("ffprobe")
		if ffmpegErr != nil {
			ffmpegPath = "未找到"
		}
		if ffprobeErr != nil {
			ffprobePath = "未找到"
		}

		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Text("FFmpeg").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(68))
			ui.Text(ffmpegPath).Tooltip(ffmpegPath).Style(styleMutedSmall, s.Grow(1), s.SingleLine(true))
		})
		ui.Row().Style(styleSettingRow).Children(func() {
			ui.Text("FFprobe").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(68))
			ui.Text(ffprobePath).Tooltip(ffprobePath).Style(styleMutedSmall, s.Grow(1), s.SingleLine(true))
		})
	})
}
