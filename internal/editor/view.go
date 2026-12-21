package editor

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mcxen/AcayCut/internal/media"
)

var (
	exportModeOptions    = []string{"快速复制", "精确导出"}
	exportLayoutOptions  = []string{"分别导出", "合并导出"}
	exportQualityOptions = []string{"高画质", "均衡", "更小体积"}
)

func (a *AppState) View() {
	c := ui.Current()
	a.AttachContext(c)

	light := *ui.LightTheme()
	light.TooltipDelay = 350 * time.Millisecond
	light.TooltipWarm = 400 * time.Millisecond
	dark := *ui.DarkTheme()
	dark.TooltipDelay = 350 * time.Millisecond
	dark.TooltipWarm = 400 * time.Millisecond
	c.SetThemes(&light, &dark)
	c.SetTooltipStyle(styleTooltip)

	notTyping := func() bool { return !c.FocusTakesText() }

	ui.Shortcut(ui.Cmd, ui.KeyO, a.OpenVideoDialog)
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.OpenSettingsWindow)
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
		Style(styleRoot, s.When(a.FileDragOver, s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent)))).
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
		})
}

func (a *AppState) renderHeader() {
	c := ui.Current()
	bar := c.TitleBar()

	tabs := []struct {
		mode  Mode
		label string
		icon  *ui.SVG
	}{
		{ModeEdit, "剪辑", iconScissors},
		{ModeCrop, "画面裁剪", iconCrop},
		{ModeCompress, "压缩", iconCompress},
		{ModeSlim, "瘦身", iconSlim},
	}

	ui.Row().DragWindow().Style(styleHeader, s.Dynamic(func() s.Attr {
		b := bar.Get()
		leftPad := float32(16)
		if b.Left > 0 {
			leftPad = b.Left + 12
		}
		rightPad := float32(16)
		if b.Right > 0 {
			rightPad = b.Right + 12
		} else if runtime.GOOS == "windows" {
			rightPad = 10
		}
		h := float32(56)
		if b.Height > h {
			h = b.Height
		}
		return s.Of(
			s.Height(h),
			s.Padding(0, rightPad, 0, leftPad),
		)
	})).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Box().Style(
				s.Width(28), s.Height(28), s.Radius(8),
				s.Background(s.Palette.Accent),
				s.Align(s.Center), s.Justify(s.Center),
				s.NoShrink(true),
			).Children(func() {
				ui.Icon(iconAppLogo).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.AccentText))
			})

			ui.Text("AcayCut").Style(s.FontSize(15), s.FontWeight(s.Bold), s.NoWrap(true))

			ui.Text(func() string {
				p := a.InputPath.Get()
				if p == "" {
					return ""
				}
				name := filepath.Base(p)
				if info := a.VideoInfo.Get(); info != nil {
					return fmt.Sprintf("%s · %d×%d · %s", name, info.Width, info.Height, media.FormatShortTime(info.Duration))
				}
				return name
			}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
		})

		ui.Row().Role(ui.RoleGroup).Label("工作模式").Style(styleSegTrack, s.NoShrink(true)).Children(func() {
			for _, tab := range tabs {
				t := tab
				isActive := func() bool { return a.Mode.Get() == t.mode }
				ui.Button("").
					Label(t.label).
					Style(styleSegTab, s.When(isActive, styleSegTabActive)).
					OnClick(func() { a.SetMode(t.mode) }).
					Children(func() {
						ui.Icon(t.icon).Style(s.Width(14), s.Height(14))
						ui.Text(t.label).Style(s.NoWrap(true))
					})
			}
		})

		ui.Row().Style(s.Grow(1), s.Justify(s.End), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Button("").Label("撤销").Tooltip("撤销 (Cmd/Ctrl+Z)").
					Disabled(func() bool { return !a.CanUndo.Get() }).
					Style(styleIconBtn, s.Width(28), s.Height(28)).
					OnClick(a.Undo).
					Children(func() { ui.Icon(iconUndo).Style(s.Width(15), s.Height(15)) })

				ui.Button("").Label("重做").Tooltip("重做 (Shift+Cmd/Ctrl+Z)").
					Disabled(func() bool { return !a.CanRedo.Get() }).
					Style(styleIconBtn, s.Width(28), s.Height(28)).
					OnClick(a.Redo).
					Children(func() { ui.Icon(iconRedo).Style(s.Width(15), s.Height(15)) })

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
					OnClick(a.OpenUpdateMenu).
					Children(func() {
						ui.Icon(iconUpdate).Style(s.Width(14), s.Height(14))
						ui.Show(func() bool { return a.UpdateAvailable.Get() != "" }, func() {
							ui.Text(func() string { return a.UpdateAvailable.Get() }).
								Style(s.FontSize(11), s.FontWeight(s.Semibold), s.NoWrap(true))
						})
					})

				ui.Button("").
					Label("设置").
					Tooltip("设置 (Cmd/Ctrl+,)").
					Style(styleIconBtn, s.Width(28), s.Height(28)).
					OnClick(a.OpenSettingsWindow).
					Children(func() { ui.Icon(iconSettings).Style(s.Width(15), s.Height(15)) })
			})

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
					s.Gap(5),
					s.When(func() bool { return a.GPUInfo.Get().Available() && a.UseGPU.Get() }, s.Of(
						s.Background(colorRowActive),
						s.BorderColor(s.Palette.Accent),
						s.TextColor(s.Palette.Accent),
					)),
				).
				OnClick(a.ToggleGPU).
				Children(func() {
					ui.Icon(iconBolt).Style(s.Width(13), s.Height(13))
					ui.Text(func() string {
						g := a.GPUInfo.Get()
						if !g.Available() || !a.UseGPU.Get() {
							return "CPU"
						}
						return "GPU · " + g.Name
					}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
				})

			ui.Button("").Label("打开视频").Tooltip("打开视频 (Cmd/Ctrl+O)").
				Style(stylePillButton, s.Padding(6, 14)).
				OnClick(a.OpenVideoDialog).
				Children(func() {
					ui.Icon(iconFolderOpen).Style(s.Width(14), s.Height(14))
					ui.Text("打开视频").Style(s.NoWrap(true))
				})

			if runtime.GOOS == "windows" {
				ui.Box().Style(s.Width(1), s.Height(18), s.Background(s.Palette.Border), s.Margin(0, 2))
				ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Button("").Label("最小化").Tooltip("最小化").
						Style(styleWinCtrlBtn).
						OnClick(a.MinimizeWindow).
						Children(func() { ui.Icon(iconWinMin).Style(s.Width(13), s.Height(13)) })

					ui.Button("").
						Label(func() string {
							if a.WindowMaximized.Get() {
								return "还原"
							}
							return "最大化"
						}).
						Tooltip(func() string {
							if a.WindowMaximized.Get() {
								return "还原"
							}
							return "最大化"
						}).
						MaximizeButton().
						Style(styleWinCtrlBtn).
						OnClick(a.ToggleMaximizeWindow).
						Children(func() {
							ui.Show(a.WindowMaximized, func() {
								ui.Icon(iconWinRestore).Style(s.Width(13), s.Height(13))
							}, func() {
								ui.Icon(iconWinMax).Style(s.Width(13), s.Height(13))
							})
						})

					ui.Button("").Label("关闭").Tooltip("关闭").
						Style(styleWinCloseBtn).
						OnClick(a.CloseWindow).
						Children(func() { ui.Icon(iconWinClose).Style(s.Width(13), s.Height(13)) })
				})
			}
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
				a.renderStaticPreviewPane()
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
					ui.Icon(iconAppLogo).Style(s.Width(40), s.Height(40), s.TextColor(s.RGBA(255, 255, 255, 0.35)))
					ui.PrimaryButton("打开视频").Style(stylePrimaryCTA).OnClick(a.OpenVideoDialog)
				})
			}, func() {
				ui.Image(func() ui.ImageSource {
					return a.FallbackFrame.Get()
				}).Fit(ui.Contain).Label("源视频画面").Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		})

		ui.Show(func() bool { return a.VideoInfo.Get() != nil }, func() {
			ui.Column().Style(styleCardCompact, s.Gap(3)).Children(func() {
				ui.Text(func() string {
					return filepath.Base(a.InputPath.Get())
				}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))

				ui.Text(func() string {
					if info := a.VideoInfo.Get(); info != nil {
						return media.FormatSourceInfo(*info)
					}
					return ""
				}).Style(styleMutedSmall)
			})
		})
	})
}

func (a *AppState) renderFooter() {
	hasVideo := func() bool { return a.VideoInfo.Get() != nil }

	ui.Row().Style(styleFooter).Children(func() {
		ui.Show(a.ExportRunning, a.renderExportProgress, func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Button("").Label("导出位置").Tooltip("选择导出目录").
					Style(stylePillButton).
					OnClick(a.ChooseOutputDialog).
					Children(func() {
						ui.Icon(iconFolderOpen).Style(s.Width(13), s.Height(13))
						ui.Text("导出位置…").Style(s.NoWrap(true))
					})

				ui.Show(func() bool { return a.lastExportPath.Get() != "" }, func() {
					ui.Button("定位文件").Tooltip(func() string {
						return "在文件夹中显示最近导出的文件\n" + a.lastExportPath.Get()
					}).Style(stylePillButton, s.NoShrink(true)).OnClick(a.revealExport)
				})

				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(func() string {
						info := a.VideoInfo.Get()
						seg, _, ok := a.SelectedSegmentTracked()
						if info == nil || !ok {
							return a.StatusText.Get()
						}
						if a.Mode.Get() == ModeEdit || a.Mode.Get() == ModeCrop {
							return formatSegmentSummary(seg, *info)
						}
						return a.OutputDirectory.Get()
					}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))

					ui.Show(func() bool {
						return a.StatusText.Get() != "" || (a.OutputDirectory.Get() != "" && (a.Mode.Get() == ModeEdit || a.Mode.Get() == ModeCrop))
					}, func() {
						ui.Text(func() string {
							st := a.StatusText.Get()
							if st != "" {
								return st
							}
							return a.OutputDirectory.Get()
						}).Tooltip(a.StatusText).Style(styleMutedSmall, s.SingleLine(true))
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
					ui.PrimaryButton("").Label(exportLabel).
						Disabled(func() bool { return !hasVideo() || len(a.EffectiveExportSegmentsTracked()) == 0 }).
						Style(stylePrimaryCTA).
						OnClick(a.ExportSegments).
						Children(func() {
							ui.Text(exportLabel).Style(s.NoWrap(true))
							ui.Icon(iconExport).Style(s.Width(14), s.Height(14))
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
		}).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.NoWrap(true))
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
	ui.Button("").Label(cancelLabel).Tooltip("停止当前导出，保留源视频和已保存的片段").
		Disabled(a.exportCancelling).
		Style(styleCancelExport).
		OnClick(a.cancelExport).
		Children(func() {
			ui.Icon(iconStop).Style(s.Width(15), s.Height(15))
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
