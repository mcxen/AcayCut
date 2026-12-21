package editor

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	kline "github.com/mcxen/AcayCut/internal/kubaiicon/line"
	appupdater "github.com/mcxen/AcayCut/internal/updater"
)

func (a *AppState) OpenSettingsWindow() {
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		return
	}

	a.AutoUpdateChecks.Set(updater.AutomaticChecks())
	a.AutoUpdateDownloads.Set(updater.AutomaticDownloads())
	src := appupdater.LoadSource()
	a.UpdateSource.Set(src)
	a.UpdateSourceLabel.Set(appupdater.SourceName(src))

	var win *mygo.Window
	win = mygo.NewWindow(mygo.WindowOptions{
		Title:             "设置",
		Parent:            a.win,
		Width:             560,
		Height:            620,
		MinWidth:          480,
		MinHeight:         460,
		StateKey:          "settings",
		DisableMaximize:   true,
		DisableFullScreen: true,
		BackgroundColor:   "light-dark(#F5F6F8, #14161A)",
		Vibrancy:          mygo.VibrancyUnderWindow,
		Content: ui.View(func() {
			a.renderSettingsWindow(win)
		}),
	})
	win.SetMenu(mygo.NewMenu(nil))
	a.settingsWin = win
	win.OnClosed(func() {
		if a.settingsWin == win {
			a.settingsWin = nil
		}
	})
}

func (a *AppState) CloseSettingsWindow() {
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		a.settingsWin.Close()
	}
}

func (a *AppState) renderSettingsWindow(win *mygo.Window) {
	c := ui.Current()
	applyWindowThemes(c)

	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))

	ui.Shortcut(0, ui.KeyEscape, func() {
		if !c.FocusTakesText() && win != nil && !win.IsDestroyed() {
			win.Close()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		if win != nil && !win.IsDestroyed() {
			win.Close()
		}
	})

	updaterEnabled := mygo.Updater.Enabled()
	configPath, _ := SettingsPath()

	ui.Column().Style(styleRoot, s.When(vibrant.Get, s.Background(s.Transparent))).Children(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
				// 外观
				ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
					ui.Text("外观").Style(styleSectionTitle)

					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("主题").Style(s.FontSize(13), s.FontWeight(s.Medium))
							ui.Text("切换浅色、深色或跟随系统外观").Style(styleMutedSmall)
						})
						ui.Select(a.ThemeSetting, themeOptions).
							Label("主题").
							Style(s.Width(168)).
							OnChange(a.OnThemeSettingChanged)
					})
				})

				// 导出与输出
				ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
					ui.Text("导出与输出").Style(styleSectionTitle)

					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Row().Style(styleSettingRow).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text("默认输出目录").Style(s.FontSize(13), s.FontWeight(s.Medium))
								ui.Text(func() string {
									dir := a.DefaultOutputDir.Get()
									if dir == "" {
										return "跟随源视频所在目录"
									}
									return dir
								}).Tooltip(func() string {
									dir := a.DefaultOutputDir.Get()
									if dir == "" {
										return "未指定固定目录，默认保存到源视频所在文件夹"
									}
									return dir
								}).Style(styleMutedSmall, s.SingleLine(true))
							})
							ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
								ui.Show(func() bool { return a.DefaultOutputDir.Get() != "" }, func() {
									ui.Button("跟随源文件").
										Label("恢复跟随源视频目录").
										Tooltip("清空固定输出目录，恢复保存到源视频所在目录").
										Style(stylePillButton, s.Padding(5, 10)).
										OnClick(a.ClearDefaultOutputDir)
								})
								dirHovered := ui.NewSignal(false)
								ui.Button("").
									Label("选择默认输出目录").
									Tooltip("选择导出、压缩与瘦身的默认保存位置").
									Style(stylePillButton, s.Padding(5, 11)).
									OnHover(dirHovered.Set).
									OnClick(a.ChooseDefaultOutputDirDialog).
									Children(func() {
										kubaiLine(kline.FolderOpen(), 13, withLineHovered(dirHovered))
										ui.Text("选择目录…").Style(s.NoWrap(true))
									})
							})
						})
					})

					ui.Divider()

					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("默认导出格式").Style(s.FontSize(13), s.FontWeight(s.Medium))
							ui.Text("应用于剪辑导出与视频压缩的默认容器格式").Style(styleMutedSmall)
						})
						ui.Select(a.DefaultExportFormat, defaultFormatOptions).
							Label("默认导出格式").
							Style(s.Width(168)).
							OnChange(a.OnDefaultExportFormatChanged)
					})
				})

				// 压缩与性能
				ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
					ui.Text("压缩与性能").Style(styleSectionTitle)

					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("默认压缩预设").Style(s.FontSize(13), s.FontWeight(s.Medium))
							ui.Text("启动时压缩面板默认选中的自动档策略").Style(styleMutedSmall)
						})
						ui.Select(a.DefaultCompPreset, defaultCompPresetOptions).
							Label("默认压缩预设").
							Style(s.Width(168)).
							OnChange(a.OnDefaultCompPresetChanged)
					})

					ui.Divider()

					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("默认编码器").Style(s.FontSize(13), s.FontWeight(s.Medium))
							ui.Text("视频压缩默认使用的视频编码格式").Style(styleMutedSmall)
						})
						ui.Select(a.DefaultEncoder, defaultEncoderOptions).
							Label("默认编码器").
							Style(s.Width(168)).
							OnChange(a.OnDefaultEncoderChanged)
					})

					ui.Divider()

					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("硬件加速（GPU 编码）").Style(s.FontSize(13), s.FontWeight(s.Medium))
							ui.Text(func() string {
								g := a.GPUInfo.Get()
								if !g.Available() {
									return "当前设备未检测到可用 GPU 硬件编码器，将使用 CPU 编码"
								}
								return "已检测到 " + g.Summary()
							}).Style(styleMutedSmall)
						})
						ui.Switch(a.HardwareAccelPref, "").
							Label("硬件加速（GPU 编码）").
							Disabled(func() bool {
								return !a.GPUInfo.Get().Available() || a.ExportRunning.Get() || a.SlimRunning.Get()
							}).
							OnChange(a.OnHardwareAccelChanged)
					})

					ui.Divider()

					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("并行任务数").Style(s.FontSize(13), s.FontWeight(s.Medium))
							ui.Text("多片段导出与智能瘦身采样分析时的并发 FFmpeg 数").Style(styleMutedSmall)
						})
						ui.Select(a.MaxParallelTasks, parallelTaskOptions).
							Label("并行任务数").
							Style(s.Width(168)).
							OnChange(a.OnMaxParallelTasksChanged)
					})
				})

				// 软件更新
				ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
					ui.Text("软件更新").Style(styleSectionTitle)

					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("自动检查更新").Style(s.FontSize(13), s.FontWeight(s.Medium))
							ui.Text(func() string {
								if !updaterEnabled {
									return "当前为开发版或由包管理器安装，不支持自动更新"
								}
								return "启动后每天在后台检查一次新版本"
							}).Style(styleMutedSmall)
						})
						ui.Switch(a.AutoUpdateChecks, "").
							Label("自动检查更新").
							Disabled(!updaterEnabled).
							OnChange(a.OnAutoUpdateChecksChanged)
					})

					ui.Divider()

					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("自动下载更新").Style(s.FontSize(13), s.FontWeight(s.Medium))
							ui.Text("发现新版本时自动在后台下载安装包").Style(styleMutedSmall)
						})
						ui.Switch(a.AutoUpdateDownloads, "").
							Label("自动下载更新").
							Disabled(func() bool {
								return !updaterEnabled || !a.AutoUpdateChecks.Get()
							}).
							OnChange(a.OnAutoUpdateDownloadsChanged)
					})

					ui.Divider()

					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("更新来源").Style(s.FontSize(13), s.FontWeight(s.Medium))
							ui.Text("中文环境选择「自动」时优先使用镜像并校验签名").Style(styleMutedSmall)
						})
						ui.Select(a.UpdateSourceLabel, updateSourceOptions).
							Label("更新来源").
							Disabled(!updaterEnabled).
							Style(s.Width(168)).
							OnChange(a.OnUpdateSourceLabelChanged)
					})

					ui.Divider()

					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Text(func() string {
							ver := appupdater.VersionString()
							if next := a.UpdateAvailable.Get(); next != "" {
								return fmt.Sprintf("当前版本 %s · 发现新版本 %s", ver, next)
							}
							if t := updater.LastCheck(); !t.IsZero() {
								return fmt.Sprintf("当前版本 %s · 上次检查 %s", ver, t.Local().Format("01-02 15:04"))
							}
							return fmt.Sprintf("当前版本 %s", ver)
						}).Style(styleMutedSmall)

						ui.Button("检查更新…").
							Label("立即检查更新").
							Style(stylePillButton, s.Padding(5, 12)).
							OnClick(updater.CheckForUpdates)
					})
				})
			})
		})

		ui.Row().Style(styleFooter, s.When(vibrant.Get, s.Background(colorHeaderVibrant)), s.MinHeight(52), s.Padding(8, 16)).Children(func() {
			ui.Text(a.SettingsStatus).
				Tooltip(func() string {
					if configPath != "" {
						return "配置文件位置：" + configPath
					}
					return a.SettingsStatus.Get()
				}).
				Style(styleMutedSmall, s.Grow(1), s.MinWidth(0), s.SingleLine(true))

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Button("恢复默认").
					Label("恢复默认设置").
					Tooltip("将所有设置项恢复为默认值").
					Style(stylePillButton, s.Padding(6, 12)).
					OnClick(a.ResetDefaultSettings)

				ui.PrimaryButton("完成").
					Label("关闭设置窗口").
					Style(stylePrimaryCTA, s.Padding(6, 16), s.FontSize(12)).
					OnClick(func() {
						if win != nil && !win.IsDestroyed() {
							win.Close()
						}
					})
			})
		})
	})
}
