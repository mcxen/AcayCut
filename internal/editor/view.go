package editor

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	kkubai "github.com/mcxen/AcayCut/internal/kubaiicon/kubai"
	kline "github.com/mcxen/AcayCut/internal/kubaiicon/line"
	"github.com/mcxen/AcayCut/internal/media"
)

var (
	exportModeOptions    = []string{"快速复制", "精确导出"}
	exportLayoutOptions  = []string{"分别导出", "合并导出"}
	exportQualityOptions = []string{"高画质", "均衡", "更小体积"}
)

func applyWindowThemes(c *ui.Context) {
	baseLight := *ui.LightTheme()
	baseLight.TooltipDelay = 350 * time.Millisecond
	baseLight.TooltipWarm = 400 * time.Millisecond
	baseDark := *ui.DarkTheme()
	baseDark.TooltipDelay = 350 * time.Millisecond
	baseDark.TooltipWarm = 400 * time.Millisecond

	ui.Effect(func() {
		prefs := c.Preferences()
		c.SetThemes(baseLight.WithPreferences(prefs), baseDark.WithPreferences(prefs))
	})
	c.SetTooltipStyle(styleTooltip)
}

func (a *AppState) View() {
	c := ui.Current()
	a.AttachContext(c)
	applyWindowThemes(c)

	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))

	notTyping := func() bool { return !c.FocusTakesText() }

	ui.Shortcut(ui.Cmd, ui.KeyO, a.OpenVideoDialog)
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.OpenSettingsWindow)
	ui.Shortcut(ui.Cmd, ui.KeyE, a.TriggerPrimaryExport)
	ui.Shortcut(ui.Cmd, ui.Key1, func() { a.SetMode(ModeEdit) })
	ui.Shortcut(ui.Cmd, ui.Key2, func() { a.SetMode(ModeCrop) })
	ui.Shortcut(ui.Cmd, ui.Key3, func() { a.SetMode(ModeCompress) })
	ui.Shortcut(ui.Cmd, ui.Key4, func() { a.SetMode(ModeSlim) })
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if notTyping() && (a.Mode.Peek() == ModeEdit || a.Mode.Peek() == ModeCrop) {
			a.Undo()
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
		if notTyping() && (a.Mode.Peek() == ModeEdit || a.Mode.Peek() == ModeCrop) {
			a.Redo()
		}
	})
	ui.Shortcut(ui.Ctrl, ui.KeyY, func() {
		if notTyping() && (a.Mode.Peek() == ModeEdit || a.Mode.Peek() == ModeCrop) {
			a.Redo()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyD, func() {
		if notTyping() && a.Mode.Peek() == ModeEdit {
			a.DuplicateSegment()
		}
	})
	ui.Shortcut(0, ui.KeySpace, func() {
		if notTyping() && (a.Mode.Peek() == ModeEdit || a.Mode.Peek() == ModeCrop) {
			a.TogglePlayback()
		}
	})
	ui.Shortcut(0, ui.KeyLeft, func() {
		if notTyping() && a.Mode.Peek() == ModeEdit {
			a.StepFrame(false)
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if notTyping() && a.Mode.Peek() == ModeEdit {
			a.StepFrame(true)
		}
	})
	ui.Shortcut(ui.Alt, ui.KeyLeft, func() {
		if notTyping() && (a.Mode.Peek() == ModeEdit || a.Mode.Peek() == ModeCrop) {
			a.JumpKeyframe(false)
		}
	})
	ui.Shortcut(ui.Alt, ui.KeyRight, func() {
		if notTyping() && (a.Mode.Peek() == ModeEdit || a.Mode.Peek() == ModeCrop) {
			a.JumpKeyframe(true)
		}
	})
	ui.Shortcut(0, ui.KeyJ, func() {
		if notTyping() && (a.Mode.Peek() == ModeEdit || a.Mode.Peek() == ModeCrop) {
			a.ShuttleBackward()
		}
	})
	ui.Shortcut(0, ui.KeyK, func() {
		if notTyping() && (a.Mode.Peek() == ModeEdit || a.Mode.Peek() == ModeCrop) {
			a.ShuttlePause()
		}
	})
	ui.Shortcut(0, ui.KeyL, func() {
		if notTyping() && (a.Mode.Peek() == ModeEdit || a.Mode.Peek() == ModeCrop) {
			a.ShuttleForward()
		}
	})
	ui.Shortcut(0, ui.KeyS, func() {
		if notTyping() && a.Mode.Peek() == ModeEdit {
			a.SplitAtPlayhead()
		}
	})
	ui.Shortcut(0, ui.KeyB, func() {
		if notTyping() && a.Mode.Peek() == ModeEdit {
			a.SplitAtPlayhead()
		}
	})
	ui.Shortcut(0, ui.KeyI, func() {
		if notTyping() && a.Mode.Peek() == ModeEdit {
			a.SetSegmentStartAtPlayhead()
		}
	})
	ui.Shortcut(0, ui.KeyO, func() {
		if notTyping() && a.Mode.Peek() == ModeEdit {
			a.SetSegmentEndAtPlayhead()
		}
	})
	ui.Shortcut(0, ui.KeyBackspace, func() {
		if notTyping() && a.Mode.Peek() == ModeEdit {
			a.RemoveSelectedSegment()
		}
	})
	ui.Shortcut(0, ui.KeyDelete, func() {
		if notTyping() && a.Mode.Peek() == ModeEdit {
			a.RemoveSelectedSegment()
		}
	})

	ui.Column().
		Style(
			styleRoot,
			s.When(vibrant.Get, s.Background(s.Transparent)),
			s.When(a.FileDragOver, s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))),
		).
		OnFileDragOver(a.FileDragOver.Set).
		OnFileDrop(func(files []string) {
			a.FileDragOver.Set(false)
			if len(files) > 0 {
				a.AddVideoAssets(files)
			}
		}).
		Children(func() {
			a.renderHeader()
			a.renderWorkspace()
			a.renderFooter()
			ui.AlertDialog(
				a.SlimConfirmOpen,
				a.SlimConfirmTitle,
				a.SlimConfirmBody,
				ui.AlertButton{Label: "取消"},
				ui.AlertButton{Label: "仍要导出", OnClick: a.ConfirmSlimExport},
			)
		})
}

func (a *AppState) renderHeader() {
	c := ui.Current()
	bar := c.TitleBar()
	vibrant := c.Vibrancy()
	winActive := c.WindowActive()

	tabs := []struct {
		mode    Mode
		label   string
		tooltip string
		icon    *kline.Icon
	}{
		{ModeEdit, "剪辑", "剪辑与分段 (Cmd/Ctrl+1)", kline.Scissors()},
		{ModeCrop, "画面裁剪", "画面裁剪与方向 (Cmd/Ctrl+2)", kline.Crop()},
		{ModeCompress, "压缩", "视频压缩 (Cmd/Ctrl+3)", kline.Shrink()},
		{ModeSlim, "瘦身", "智能画质瘦身 (Cmd/Ctrl+4)", kline.Sparkles()},
	}

	ui.Row().DragWindow().Style(
		styleHeader,
		s.When(vibrant.Get, s.Background(colorHeaderVibrant)),
		s.Dynamic(func() s.Attr {
			b := bar.Get()
			leftPad := float32(16)
			if b.Left > 0 {
				leftPad = b.Left + 12
			}
			rightPad := float32(16)
			if b.Right > 0 {
				rightPad = b.Right + 12
			}
			h := float32(56)
			if b.Height > h {
				h = b.Height
			}
			return s.Of(
				s.Height(h),
				s.Padding(0, rightPad, 0, leftPad),
			)
		}),
	).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
			kubaiLayered(kkubai.Clapperboard(), 28, kkubai.Color, false, nil)

			ui.Text("AcayCut").Style(
				s.FontSize(15), s.FontWeight(s.Bold), s.NoWrap(true),
				s.When(func() bool { return !winActive.Get() }, s.TextColor(s.Palette.TextMuted)),
			)

			ui.Text(func() string {
				info := a.VideoInfo.Get()
				if info == nil {
					if a.InputPath.Get() != "" {
						return "正在读取元数据…"
					}
					return ""
				}
				meta := fmt.Sprintf("%d×%d · %s · %s fps · %s",
					info.Width, info.Height, media.FormatShortTime(info.Duration),
					formatShortNum(info.FrameRate), strings.ToUpper(info.VideoCodec))
				if info.IsHDR() {
					meta += " · HDR"
				} else if info.DolbyVisionProfile > 0 {
					meta += " · DV"
				}
				if info.IsInterlaced() {
					meta += " · 隔行"
				}
				return meta
			}).Tooltip(a.InputPath).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0), styleTabular)
		})

		seg := ui.SegmentedBase(a.ModeIdx)
		seg.Group.Label("工作模式").
			Style(styleSegTrack, s.NoShrink(true)).
			OnChange(func() { a.SetModeByIndex(a.ModeIdx.Peek()) }).
			Children(func() {
				for _, tab := range tabs {
					t := tab
					hovered := ui.NewSignal(false)
					seg.Segment().
						Label(t.label).
						Tooltip(t.tooltip).
						Style(styleSegTab).
						OnHover(hovered.Set).
						Children(func() {
							kubaiLine(t.icon, 14,
								withLineHovered(hovered),
								withLineColorFunc(func() s.Color {
									if a.Mode.Get() == t.mode {
										return s.Palette.Accent
									}
									if hovered.Get() {
										return s.Palette.Text
									}
									return s.Palette.TextMuted
								}),
							)
							ui.Text(t.label).Style(s.NoWrap(true))
						})
				}
			})

		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.End), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				undoHovered := ui.NewSignal(false)
				ui.Button("").Label("撤销").Tooltip("撤销 (Cmd/Ctrl+Z)").
					Disabled(func() bool { return !a.CanUndo.Get() }).
					Style(styleIconBtn, s.Width(28), s.Height(28)).
					OnHover(undoHovered.Set).
					OnClick(a.Undo).
					Children(func() { kubaiLine(kline.Undo2(), 15, withLineHovered(undoHovered)) })

				redoHovered := ui.NewSignal(false)
				ui.Button("").Label("重做").Tooltip("重做 (Shift+Cmd/Ctrl+Z)").
					Disabled(func() bool { return !a.CanRedo.Get() }).
					Style(styleIconBtn, s.Width(28), s.Height(28)).
					OnHover(redoHovered.Set).
					OnClick(a.Redo).
					Children(func() { kubaiLine(kline.Redo2(), 15, withLineHovered(redoHovered)) })

				updateHovered := ui.NewSignal(false)
				ui.Button("").
					Label(func() string {
						if next := a.UpdateAvailable.Get(); next != "" {
							return "有新版本 " + next
						}
						return "检查更新"
					}).
					Tooltip(a.UpdateTooltipText).
					Style(
						styleIconBtn,
						s.Height(28),
						s.MinWidth(28),
						s.Padding(0, 6),
						s.Gap(4),
						s.When(func() bool { return a.UpdateAvailable.Get() != "" }, s.Of(
							s.Background(colorRowActive),
							s.TextColor(s.Palette.Accent),
						)),
					).
					OnHover(updateHovered.Set).
					Menu(a.BuildUpdateMenu).
					Children(func() {
						kubaiLine(kline.Sync(), 14,
							withLineHovered(updateHovered),
							withLineColorFunc(func() s.Color {
								if a.UpdateAvailable.Get() != "" {
									return s.Palette.Accent
								}
								return s.Palette.Text
							}),
						)
						ui.Show(func() bool { return a.UpdateAvailable.Get() != "" }, func() {
							ui.Text(func() string { return a.UpdateAvailable.Get() }).
								Style(s.FontSize(11), s.FontWeight(s.Semibold), s.NoWrap(true))
						})
					})

				settingsHovered := ui.NewSignal(false)
				ui.Button("").
					Label("设置").
					Tooltip("设置 (Cmd/Ctrl+,)").
					Style(styleIconBtn, s.Width(28), s.Height(28)).
					OnHover(settingsHovered.Set).
					OnClick(a.OpenSettingsWindow).
					Children(func() { kubaiLine(kline.Settings(), 15, withLineHovered(settingsHovered)) })
			})

			gpuHovered := ui.NewSignal(false)
			ui.Button("").
				Label("GPU 硬件加速").
				Tooltip(func() string {
					g := a.GPUInfo.Get()
					if !g.Available() {
						return "未检测到可用 GPU 硬件编码器，使用 CPU 编码"
					}
					if a.UseGPU.Get() {
						return "GPU 硬件加速已开启 · " + g.Summary()
					}
					return "GPU 硬件加速已关闭（点击开启 · " + g.Summary() + "）"
				}).
				Disabled(func() bool { return !a.GPUInfo.Get().Available() || a.ExportRunning.Get() || a.SlimRunning.Get() }).
				Style(
					stylePillButton,
					s.Padding(5, 11),
					s.When(func() bool { return a.GPUInfo.Get().Available() && a.UseGPU.Get() }, s.Of(
						s.Background(colorRowActive),
						s.BorderColor(s.Palette.Accent),
						s.TextColor(s.Palette.Accent),
					)),
				).
				OnHover(gpuHovered.Set).
				OnClick(a.ToggleGPU).
				Children(func() {
					kubaiLine(kline.Zap(), 13,
						withLineHovered(gpuHovered),
						withLineColorFunc(func() s.Color {
							if a.GPUInfo.Get().Available() && a.UseGPU.Get() {
								return s.Palette.Accent
							}
							return s.Palette.Text
						}),
						withLineVariantFunc(func() kline.Variant {
							if a.GPUInfo.Get().Available() && a.UseGPU.Get() {
								return kline.Fill
							}
							return kline.Outline
						}),
					)
					ui.Text(func() string {
						g := a.GPUInfo.Get()
						if !g.Available() || !a.UseGPU.Get() {
							return "CPU"
						}
						return "GPU · " + g.Name
					}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
				})

			openHovered := ui.NewSignal(false)
			ui.Button("").Label("打开视频").Tooltip("打开视频 (Cmd/Ctrl+O)").
				Style(stylePillButton, s.Padding(6, 14)).
				OnHover(openHovered.Set).
				OnClick(a.OpenVideoDialog).
				Children(func() {
					kubaiLine(kline.FolderOpen(), 14, withLineHovered(openHovered))
					ui.Text("打开视频").Style(s.NoWrap(true))
				})
		})
	})
}

func (a *AppState) renderWorkspace() {
	ui.Row().Style(styleWorkspace).Children(func() {
		a.renderQueuePanel()

		ui.Row().
			Hidden(func() bool {
				m := a.Mode.Get()
				return m != ModeEdit && m != ModeCrop
			}).
			Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(14), s.Align(s.Stretch)).
			Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(8)).Children(func() {
					a.renderPreviewStage()
					a.renderTransportBar()
					ui.Box().
						Hidden(func() bool { return a.Mode.Get() != ModeEdit }).
						Style(s.Width(s.Fill)).
						Children(a.renderTimelineCard)
				})

				ui.Box().
					Hidden(func() bool { return a.Mode.Get() != ModeEdit }).
					Style(s.Height(s.Fill)).
					Children(a.renderEditInspector)

				ui.Box().
					Hidden(func() bool { return a.Mode.Get() != ModeCrop }).
					Style(s.Height(s.Fill)).
					Children(a.renderCropInspector)
			})

		ui.Row().
			Hidden(func() bool { return a.Mode.Get() != ModeCompress }).
			Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(14), s.Align(s.Stretch)).
			Children(func() {
				a.renderStaticPreviewPane()
				a.renderCompressInspector()
			})

		ui.Row().
			Hidden(func() bool { return a.Mode.Get() != ModeSlim }).
			Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(14), s.Align(s.Stretch)).
			Children(func() {
				a.renderSlimPreviewPane()
				a.renderSlimInspector()
			})
	})
}

func (a *AppState) renderStaticPreviewPane() {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(10)).Children(func() {
		ui.Box().Style(styleStage).Children(func() {
			ui.Show(func() bool { return a.VideoInfo.Get() == nil }, func() {
				ui.Column().Style(
					s.Width(s.Fill), s.Height(s.Fill),
					s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
				).Children(func() {
					kubaiLayered(kkubai.Film(), 44, kkubai.Soft, true, nil)
					ui.Show(func() bool { return a.InputPath.Get() != "" }, func() {
						ui.Text("正在读取视频元数据…").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.RGBA(255, 255, 255, 0.85)))
					}, func() {
						ui.Text("拖入视频文件或点击打开").Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.55)))
						ui.PrimaryButton("打开视频").Style(stylePrimaryCTA).OnClick(a.OpenVideoDialog)
					})
				})
			}, func() {
				ui.Show(func() bool { return a.FallbackFrame.Get() == nil }, func() {
					ui.Column().Style(
						s.Width(s.Fill), s.Height(s.Fill),
						s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
					).Children(func() {
						ui.Text("正在加载画面预览…").Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.55)))
					})
				}, func() {
					ui.Image(func() ui.ImageSource {
						return a.FallbackFrame.Get()
					}).Fit(ui.Contain).Label("源视频画面").Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			})
		})

		ui.Show(func() bool { return a.VideoInfo.Get() != nil }, func() {
			ui.Column().Style(styleCardCompact, s.Gap(3)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("源文件参数").Style(s.FontSize(12), s.FontWeight(s.Semibold))
					ui.Text(func() string {
						info := a.VideoInfo.Get()
						if info == nil {
							return ""
						}
						return fmt.Sprintf("%s · %s", strings.ToUpper(info.VideoCodec), media.FormatBytes(info.SourceBytes))
					}).Style(styleMutedSmall, styleTabular)
				})

				ui.Text(func() string {
					if info := a.VideoInfo.Get(); info != nil {
						return media.FormatSourceInfo(*info)
					}
					return ""
				}).Tooltip(a.InputPath).Style(styleMutedSmall, styleTabular)
			})
		})
	})
}

func (a *AppState) renderFooter() {
	c := ui.Current()
	vibrant := c.Vibrancy()
	hasVideo := func() bool { return a.VideoInfo.Get() != nil }

	ui.Row().Style(styleFooter, s.When(vibrant.Get, s.Background(colorHeaderVibrant))).Children(func() {
		ui.Show(a.ExportRunning, a.renderExportProgress, func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
				outDirHovered := ui.NewSignal(false)
				ui.Button("").Label("导出位置").Tooltip("选择导出目录").
					Style(stylePillButton).
					OnHover(outDirHovered.Set).
					OnClick(a.ChooseOutputDialog).
					Children(func() {
						kubaiLine(kline.FolderOpen(), 13, withLineHovered(outDirHovered))
						ui.Text("导出位置…").Style(s.NoWrap(true))
					})

				ui.Show(func() bool { return a.lastExportPath.Get() != "" }, func() {
					ui.Button("定位文件").Tooltip(func() string {
						return "在文件夹中显示最近导出的文件\n" + a.lastExportPath.Get()
					}).Style(stylePillButton, s.NoShrink(true)).OnClick(a.revealExport)
				})

				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					primaryFooterText := func() string {
						info := a.VideoInfo.Get()
						seg, _, ok := a.SelectedSegmentTracked()
						if info == nil || !ok {
							return a.StatusText.Get()
						}
						if a.Mode.Get() == ModeEdit || a.Mode.Get() == ModeCrop {
							return formatSegmentSummary(seg, *info)
						}
						return a.OutputDirectory.Get()
					}
					ui.Text(primaryFooterText).Tooltip(primaryFooterText).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))

					secondaryFooterText := func() string {
						if st := a.StatusText.Get(); st != "" {
							return st
						}
						return a.OutputDirectory.Get()
					}
					ui.Show(func() bool {
						return a.StatusText.Get() != "" || (a.OutputDirectory.Get() != "" && (a.Mode.Get() == ModeEdit || a.Mode.Get() == ModeCrop))
					}, func() {
						ui.Text(secondaryFooterText).Tooltip(secondaryFooterText).Style(styleMutedSmall, s.SingleLine(true))
					})
				})
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Show(func() bool {
					m := a.Mode.Get()
					return m == ModeEdit || m == ModeCrop
				}, func() {
					ui.Select(a.ExportMode, exportModeOptions).Label("导出方式").
						Disabled(func() bool { return !hasVideo() }).
						Style(s.Width(104))

					ui.Select(a.ExportLayout, exportLayoutOptions).Label("导出结构").
						Disabled(func() bool { return !hasVideo() }).
						Style(s.Width(104))

					ui.Select(a.ExportFormat, containerOptions).Label("输出格式").
						Disabled(func() bool { return !hasVideo() }).
						Style(s.Width(80))

					ui.Select(a.ExportQuality, exportQualityOptions).Label("导出画质").
						Disabled(func() bool {
							if !hasVideo() || a.ExportMode.Get() == "快速复制" {
								return true
							}
							segs := a.EffectiveExportSegmentsTracked()
							if len(segs) > 0 {
								allCropped := true
								for _, seg := range segs {
									if seg.Crop.IsFull() {
										allCropped = false
										break
									}
								}
								if allCropped {
									return true
								}
							}
							return false
						}).
						Style(s.Width(96))

					exportLabel := func() string {
						if a.ExportLayout.Get() == "合并导出" {
							return "合并导出"
						}
						return "导出全部片段"
					}
					exportHovered := ui.NewSignal(false)
					ui.PrimaryButton("").Label(exportLabel).
						Tooltip("导出视频 (Cmd/Ctrl+E)").
						Disabled(func() bool { return !hasVideo() || len(a.EffectiveExportSegmentsTracked()) == 0 }).
						Style(stylePrimaryCTA).
						OnHover(exportHovered.Set).
						OnClick(a.ExportSegments).
						Children(func() {
							ui.Text(exportLabel).Style(s.NoWrap(true))
							kubaiLine(kline.ArrowRight(), 14, withLineHovered(exportHovered), withLineColor(s.Palette.AccentText))
						})
				})
			})
		})
	})
}

func (a *AppState) renderExportProgress() {
	sweep := ui.AnimateTo(func() float32 {
		return float32(a.ExportProgress.Get())
	}, ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.Linear})

	ring := ui.ProgressBar(a.ExportProgress).Label("导出进度").
		Style(styleExportRing).
		Draw(func(painter *ui.Painter, bounds ui.Rect) {
			const stroke = 3.5
			centerX, centerY := bounds.X+bounds.W/2, bounds.Y+bounds.H/2
			radius := (min(bounds.W, bounds.H)-stroke)/2 - 1
			var circle ui.Path
			circle.Circle(centerX, centerY, radius)
			painter.StrokePath(&circle, stroke, s.Palette.Accent.Alpha(0.16))
			painter.Transform(ui.Rotation(-90).Around(centerX, centerY), func() {
				painter.StrokePath(circle.Trim(0, sweep.Peek()), stroke, s.Palette.Accent)
			})
		})
	ui.Effect(func() {
		sweep.Get()
		ring.Repaint()
	})
	ring.Children(func() {
		ui.Text(func() string {
			return fmt.Sprintf("%d%%", int(a.ExportProgress.Get()*100))
		}).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.NoWrap(true), styleTabular)
	})

	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
		ui.Text(func() string {
			if a.exportCancelling.Get() {
				return "正在取消导出…"
			}
			if a.ExportProgress.Get() >= 1 {
				return "正在保存文件…"
			}
			return a.exportTitle.Get()
		}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
		ui.Text(a.exportTarget).Tooltip(a.exportTarget).Style(styleMutedSmall, s.SingleLine(true))
	})

	cancelLabel := func() string {
		if a.exportCancelling.Get() {
			return "取消中…"
		}
		return "取消导出"
	}
	cancelHovered := ui.NewSignal(false)
	ui.Button("").Label(cancelLabel).Tooltip("停止当前导出，保留源视频和已保存的片段").
		Disabled(a.exportCancelling).
		Style(styleCancelExport).
		OnHover(cancelHovered.Set).
		OnClick(a.cancelExport).
		Children(func() {
			kubaiLineFill(kline.Stop(), 14,
				withLineHovered(cancelHovered),
				withLineColorFunc(func() s.Color {
					if cancelHovered.Get() {
						return s.Palette.Danger
					}
					return s.Palette.Text
				}),
			)
			ui.Text(cancelLabel).Style(s.NoWrap(true))
		})
}

func formatSegmentSummary(seg media.ClipSegment, info media.VideoInfo) string {
	parts := []string{seg.Name}
	if !seg.Crop.IsFull() {
		w, h := media.EffectiveCropSize(seg.Crop, info)
		parts = append(parts, fmt.Sprintf("裁剪 %d×%d", w, h))
	}
	if seg.Rotation != 0 {
		parts = append(parts, rotationLabel(seg.Rotation))
	}
	if seg.Mirror {
		parts = append(parts, "镜像")
	}
	if math.Abs(seg.Speed-1) > 1e-6 {
		parts = append(parts, speedLabel(seg.Speed))
	}
	if seg.FadeIn > 0 || seg.FadeOut > 0 {
		parts = append(parts, fmt.Sprintf("淡入/出 %ss/%ss", formatShortNum(seg.FadeIn), formatShortNum(seg.FadeOut)))
	}
	return strings.Join(parts, " · ")
}
