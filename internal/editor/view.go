package editor

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	inEditingView := func() bool {
		rd := a.RightDrawerPeek()
		return rd != DrawerCompress && rd != DrawerSlim
	}

	ui.Shortcut(ui.Cmd, ui.KeyO, a.OpenVideoDialog)
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.OpenSettingsWindow)
	ui.Shortcut(ui.Cmd, ui.KeyE, a.TriggerPrimaryExport)
	ui.Shortcut(ui.Cmd, ui.Key1, func() { a.SetMode(ModeEdit) })
	ui.Shortcut(ui.Cmd, ui.Key2, a.ToggleCropOverlay)
	ui.Shortcut(ui.Cmd, ui.Key3, func() { a.ToggleRightDrawer(DrawerCompress) })
	ui.Shortcut(ui.Cmd, ui.Key4, func() { a.ToggleRightDrawer(DrawerSlim) })
	ui.Shortcut(0, ui.KeyEscape, func() {
		if notTyping() {
			a.CloseOverlayDrawers()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if notTyping() && inEditingView() {
			a.Undo()
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
		if notTyping() && inEditingView() {
			a.Redo()
		}
	})
	ui.Shortcut(ui.Ctrl, ui.KeyY, func() {
		if notTyping() && inEditingView() {
			a.Redo()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyD, func() {
		if notTyping() && inEditingView() {
			a.DuplicateSegment()
		}
	})
	ui.Shortcut(0, ui.KeySpace, func() {
		if notTyping() && inEditingView() {
			a.TogglePlayback()
		}
	})
	ui.Shortcut(0, ui.KeyLeft, func() {
		if notTyping() && inEditingView() {
			a.StepFrame(false)
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if notTyping() && inEditingView() {
			a.StepFrame(true)
		}
	})
	ui.Shortcut(ui.Alt, ui.KeyLeft, func() {
		if notTyping() && inEditingView() {
			a.JumpKeyframe(false)
		}
	})
	ui.Shortcut(ui.Alt, ui.KeyRight, func() {
		if notTyping() && inEditingView() {
			a.JumpKeyframe(true)
		}
	})
	ui.Shortcut(0, ui.KeyJ, func() {
		if notTyping() && inEditingView() {
			a.ShuttleBackward()
		}
	})
	ui.Shortcut(0, ui.KeyK, func() {
		if notTyping() && inEditingView() {
			a.ShuttlePause()
		}
	})
	ui.Shortcut(0, ui.KeyL, func() {
		if notTyping() && inEditingView() {
			a.ShuttleForward()
		}
	})
	ui.Shortcut(0, ui.KeyS, func() {
		if notTyping() && inEditingView() {
			a.SplitAtPlayhead()
		}
	})
	ui.Shortcut(0, ui.KeyB, func() {
		if notTyping() && inEditingView() {
			a.SplitAtPlayhead()
		}
	})
	ui.Shortcut(0, ui.KeyI, func() {
		if notTyping() && inEditingView() {
			a.SetSegmentStartAtPlayhead()
		}
	})
	ui.Shortcut(0, ui.KeyO, func() {
		if notTyping() && inEditingView() {
			a.SetSegmentEndAtPlayhead()
		}
	})
	ui.Shortcut(0, ui.KeyBackspace, func() {
		if notTyping() && inEditingView() {
			a.RemoveSelectedSegment()
		}
	})
	ui.Shortcut(0, ui.KeyDelete, func() {
		if notTyping() && inEditingView() {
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

	ui.Row().DragWindow().Style(
		styleHeader,
		s.When(vibrant.Get, s.Background(colorHeaderVibrant)),
		s.Dynamic(func() s.Attr {
			b := bar.Get()
			leftPad := float32(12)
			if b.Left > 0 {
				leftPad = b.Left + 10
			}
			rightPad := float32(12)
			if b.Right > 0 {
				rightPad = b.Right + 10
			}
			h := float32(44)
			if b.Height > h {
				h = b.Height
			}
			return s.Of(
				s.Height(h),
				s.Padding(0, rightPad, 0, leftPad),
			)
		}),
	).Children(func() {
		// Left: Queue drawer toggle + compact undo/redo
		ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			queueOpen := func() bool { return a.QueueDrawerOpen != nil && a.QueueDrawerOpen.Get() }
			ui.Button("").
				Label("视频队列").
				Tooltip(func() string {
					if queueOpen() {
						return "收起视频队列与任务列表"
					}
					return "展开视频队列与任务列表"
				}).
				Style(
					styleToolBtn,
					s.Height(26),
					s.Padding(0, 8),
					s.When(queueOpen, styleToolBtnActive),
				).
				OnClick(a.ToggleQueueDrawer).
				Children(func() {
					ui.Icon(iconPanelLeft).Style(s.Width(14), s.Height(14))
					ui.Text("队列").Style(s.NoWrap(true))
					ui.Show(func() bool { return len(a.Assets.Get()) > 0 }, func() {
						ui.Box().Style(
							s.Padding(1, 5), s.Radius(999),
							s.Background(s.Palette.SurfaceHover),
							s.When(queueOpen, s.Background(s.Palette.Accent.Alpha(0.18))),
						).Children(func() {
							ui.Text(func() string {
								return fmt.Sprintf("%d", len(a.Assets.Get()))
							}).Style(
								s.FontSize(10), s.FontWeight(s.Semibold), styleTabular,
								s.TextColor(s.Palette.TextMuted),
								s.When(queueOpen, s.TextColor(s.Palette.Accent)),
							)
						})
					})
				})

			ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.Palette.Border), s.Margin(0, 2))

			undoHovered := ui.NewSignal(false)
			ui.Button("").Label("撤销").Tooltip("撤销 (Cmd/Ctrl+Z)").
				Disabled(func() bool { return !a.CanUndo.Get() }).
				Style(styleIconBtn, s.Width(26), s.Height(26)).
				OnHover(undoHovered.Set).
				OnClick(a.Undo).
				Children(func() { kubaiLine(kline.Undo2(), 14, withLineHovered(undoHovered)) })

			redoHovered := ui.NewSignal(false)
			ui.Button("").Label("重做").Tooltip("重做 (Shift+Cmd/Ctrl+Z)").
				Disabled(func() bool { return !a.CanRedo.Get() }).
				Style(styleIconBtn, s.Width(26), s.Height(26)).
				OnHover(redoHovered.Set).
				OnClick(a.Redo).
				Children(func() { kubaiLine(kline.Redo2(), 14, withLineHovered(redoHovered)) })
		})

		// Center spacer (draggable window handle)
		ui.Box().Style(s.Grow(1), s.MinWidth(8))

		// Right: compact video metadata readout + open video + settings
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			ui.Text(func() string {
				path := a.InputPath.Get()
				info := a.VideoInfo.Get()
				if info == nil {
					if path != "" {
						return filepath.Base(path) + " · 正在读取元数据…"
					}
					return "AcayCut"
				}
				parts := []string{
					filepath.Base(path),
					fmt.Sprintf("%d×%d", info.Width, info.Height),
					media.FormatShortTime(info.Duration),
					formatShortNum(info.FrameRate) + " fps",
					strings.ToUpper(info.VideoCodec),
				}
				if info.SourceBytes > 0 {
					parts = append(parts, media.FormatBytes(info.SourceBytes))
				}
				if info.IsHDR() {
					parts = append(parts, "HDR")
				} else if info.DolbyVisionProfile > 0 {
					parts = append(parts, "DV")
				}
				if info.IsInterlaced() {
					parts = append(parts, "隔行")
				}
				return strings.Join(parts, " · ")
			}).Tooltip(a.InputPath).Style(
				s.FontSize(11), s.TextColor(s.Palette.TextMuted),
				s.SingleLine(true), s.MinWidth(0), styleTabular,
				s.When(func() bool { return !winActive.Get() }, s.Opacity(0.65)),
			)

			ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.Palette.Border), s.Margin(0, 2), s.NoShrink(true))

			openHovered := ui.NewSignal(false)
			ui.Button("").Label("打开视频").Tooltip("打开视频 (Cmd/Ctrl+O)").
				Style(styleIconBtn, s.Width(26), s.Height(26), s.NoShrink(true)).
				OnHover(openHovered.Set).
				OnClick(a.OpenVideoDialog).
				Children(func() { kubaiLine(kline.Plus(), 15, withLineHovered(openHovered)) })

			settingsHovered := ui.NewSignal(false)
			ui.Button("").
				Label("设置").
				Tooltip("设置 (Cmd/Ctrl+,)").
				Style(styleIconBtn, s.Width(26), s.Height(26), s.NoShrink(true)).
				OnHover(settingsHovered.Set).
				OnClick(a.OpenSettingsWindow).
				Children(func() { kubaiLine(kline.Settings(), 14, withLineHovered(settingsHovered)) })
		})
	})
}

func (a *AppState) renderWorkspace() {
	leftOpen := func() bool { return a.QueueDrawerOpen != nil && a.QueueDrawerOpen.Get() }
	leftPinned := func() bool { return a.QueueDrawerPinned != nil && a.QueueDrawerPinned.Get() }
	rightOpen := func() bool { return a.RightDrawerGet() != DrawerNone }
	rightPinned := func() bool { return a.RightDrawerPinned != nil && a.RightDrawerPinned.Get() }

	ui.Box().Style(styleWorkspace).Children(func() {
		// Main flex row: when drawers are pinned they occupy layout width and the video stage yields cleanly.
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			ui.Show(func() bool { return leftOpen() && leftPinned() }, func() {
				a.renderLeftDrawerShell(false)
			})

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				ui.Show(func() bool { return a.RightDrawerGet() == DrawerSlim }, a.renderSlimPreviewPane, func() {
					a.renderPreviewStage()
					ui.Show(func() bool { return a.RightDrawerGet() != DrawerCompress }, a.renderTimelineCard)
				})
			})

			ui.Show(func() bool { return rightOpen() && rightPinned() }, func() {
				a.renderRightDrawerShell(false)
			})
		})

		// Floating overlay drawers when unpinned (slide over the stage without resizing video).
		ui.Show(func() bool { return leftOpen() && !leftPinned() }, func() {
			a.renderLeftDrawerShell(true)
		})

		ui.Show(func() bool { return rightOpen() && !rightPinned() }, func() {
			a.renderRightDrawerShell(true)
		})
	})
}

func (a *AppState) renderLeftDrawerShell(overlay bool) {
	c := ui.Current()
	vibrant := c.Vibrancy()
	pinned := func() bool { return a.QueueDrawerPinned != nil && a.QueueDrawerPinned.Get() }

	shell := ui.Column()
	if overlay {
		shell.Style(
			styleDrawerLeftOverlay,
			s.When(func() bool { return a.RightDrawerGet() == DrawerCompress }, s.Bottom(8)),
		).Material(glass.Glass{Style: glass.Regular, Tint: colorGlassDrawerTint})
	} else {
		shell.Style(styleDrawerLeft, s.When(vibrant.Get, s.Background(colorDrawerVibrant)))
	}
	shell.Children(func() {
		a.renderDrawerHeader(
			func() string { return "队列与任务" },
			pinned,
			a.ToggleQueueDrawerPinned,
			a.ToggleQueueDrawer,
		)
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			a.renderQueuePanel()
		})
	})
}

func (a *AppState) renderRightDrawerShell(overlay bool) {
	c := ui.Current()
	vibrant := c.Vibrancy()
	pinned := func() bool { return a.RightDrawerPinned != nil && a.RightDrawerPinned.Get() }
	title := func() string {
		switch a.RightDrawerGet() {
		case DrawerCompress:
			return "视频压缩"
		case DrawerSlim:
			return "智能瘦身"
		case DrawerSegments:
			return "片段与参数"
		default:
			return ""
		}
	}

	shell := ui.Column()
	if overlay {
		shell.Style(
			styleDrawerRightOverlay,
			s.When(func() bool { return a.RightDrawerGet() == DrawerCompress }, s.Bottom(8)),
		).Material(glass.Glass{Style: glass.Regular, Tint: colorGlassDrawerTint})
	} else {
		shell.Style(styleDrawerRight, s.When(vibrant.Get, s.Background(colorDrawerVibrant)))
	}
	shell.Children(func() {
		a.renderDrawerHeader(
			title,
			pinned,
			a.ToggleRightDrawerPinned,
			func() { a.ToggleRightDrawer(a.RightDrawerPeek()) },
		)
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8, 10)).Children(func() {
			ui.Show(func() bool { return a.RightDrawerGet() == DrawerSegments }, a.renderEditInspector)
			ui.Show(func() bool { return a.RightDrawerGet() == DrawerCompress }, a.renderCompressInspector)
			ui.Show(func() bool { return a.RightDrawerGet() == DrawerSlim }, a.renderSlimInspector)
		})
	})
}

func (a *AppState) renderDrawerHeader(title func() string, pinned func() bool, onTogglePin func(), onClose func()) {
	ui.Row().Style(styleDrawerHeader).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
		ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Button("").
				Label(func() string {
					if pinned() {
						return "取消固定侧边栏"
					}
					return "固定侧边栏"
				}).
				Tooltip(func() string {
					if pinned() {
						return "已固定停靠（点击切换为浮层侧拉）"
					}
					return "浮层侧拉（点击固定停靠，视频窗口自动退让）"
				}).
				Style(
					styleBottomIconBtn,
					s.Width(26), s.Height(26),
					s.When(pinned, styleToolBtnActive),
				).
				OnClick(onTogglePin).
				Children(func() {
					ui.Icon(iconPin).Style(s.Width(13), s.Height(13))
				})

			ui.Button("").
				Label("收起面板").
				Tooltip("收起面板 (Esc)").
				Style(styleBottomIconBtn, s.Width(26), s.Height(26)).
				OnClick(onClose).
				Children(func() {
					ui.Icon(iconClose).Style(s.Width(13), s.Height(13))
				})
		})
	})
}

func (a *AppState) renderFooter() {
	hasVideo := func() bool { return a.VideoInfo.Get() != nil }

	ui.Row().Style(styleFooter).Children(func() {
		ui.Show(a.ExportRunning, func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Padding(6, 12), s.Gap(10), s.Align(s.Center), s.Radius(20), s.Background(s.Transparent)).
				Material(glass.Glass{Style: glass.Regular}).
				Children(a.renderExportProgress)
		}, func() {
			// Left floating Liquid Glass capsule: playback + time readout + clip edit actions + tool drawer toggles + playback options (icon-only)
			ui.Row().
				Style(styleGlassDockPill).
				Material(glass.Glass{Style: glass.Regular}).
				Children(func() {
				// Play / Pause
				playHovered := ui.NewSignal(false)
				ui.Button("").
					Label(func() string {
						if a.IsPlaying.Get() {
							return "暂停"
						}
						return "播放"
					}).
					Tooltip("播放 / 暂停 (空格 · J/K/L 变速)").
					Disabled(func() bool { return !hasVideo() }).
					Style(stylePlayBtn).
					OnHover(playHovered.Set).
					OnClick(a.TogglePlayback).
					Children(func() {
						ui.Show(a.IsPlaying, func() {
							kubaiLineFill(kline.Pause(), 14, withLineHovered(playHovered), withLineColor(s.Palette.AccentText))
						}, func() {
							kubaiLineFill(kline.Play(), 14, withLineHovered(playHovered), withLineColor(s.Palette.AccentText))
						})
					})

				// Prev / Next frame
				prevHovered := ui.NewSignal(false)
				ui.Button("").Label("上一帧").Tooltip("上一帧 (←) · 上一关键帧 (Alt+←)").
					Disabled(func() bool { return !hasVideo() }).
					Style(styleBottomIconBtn).
					OnHover(prevHovered.Set).
					OnClick(func() { a.StepFrame(false) }).
					Children(func() { kubaiLine(kline.ChevronLeft(), 16, withLineHovered(prevHovered)) })

				nextHovered := ui.NewSignal(false)
				ui.Button("").Label("下一帧").Tooltip("下一帧 (→) · 下一关键帧 (Alt+→)").
					Disabled(func() bool { return !hasVideo() }).
					Style(styleBottomIconBtn).
					OnHover(nextHovered.Set).
					OnClick(func() { a.StepFrame(true) }).
					Children(func() { kubaiLine(kline.ChevronRight(), 16, withLineHovered(nextHovered)) })

				// Compact tabular time readout
				ui.Text(func() string {
					info := a.VideoInfo.Get()
					if info == nil {
						return "00:00 / 00:00"
					}
					return media.FormatShortTime(a.Playhead.Get()) + " / " + media.FormatShortTime(info.Duration)
				}).Tooltip(func() string {
					seg, _, ok := a.SelectedSegmentTracked()
					if !ok {
						return "当前播放位置 / 总时长"
					}
					return fmt.Sprintf("当前片段 %s：%s – %s (%.2fs)",
						seg.Name, media.FormatShortTime(seg.Start), media.FormatShortTime(seg.End), seg.OutputDuration())
				}).Style(
					s.FontSize(11), s.TextColor(s.Palette.TextMuted),
					s.Padding(0, 5), s.NoWrap(true), styleTabular,
				)

				ui.Box().Style(s.Width(1), s.Height(16), s.Background(s.Palette.Border), s.Margin(0, 3))

				// Clip editing action buttons (icon-only)
				addSegHovered := ui.NewSignal(false)
				ui.Button("").Label("新增片段").Tooltip("新增片段").
					Disabled(func() bool { return !hasVideo() || len(a.Segments.Get()) >= 100 }).
					Style(styleBottomIconBtn).
					OnHover(addSegHovered.Set).
					OnClick(a.AddSegment).
					Children(func() { kubaiLine(kline.Plus(), 15, withLineHovered(addSegHovered)) })

				splitHovered := ui.NewSignal(false)
				ui.Button("").Label("在此分割").Tooltip("在当前播放头位置分割片段 (S / B)").
					Disabled(func() bool { return !hasVideo() || len(a.Segments.Get()) >= 100 }).
					Style(styleBottomIconBtn).
					OnHover(splitHovered.Set).
					OnClick(a.SplitAtPlayhead).
					Children(func() { kubaiLine(kline.Scissors(), 15, withLineHovered(splitHovered)) })

				ui.Button("").Label("设为起点").Tooltip("将当前播放头设为片段起点 (I)").
					Disabled(func() bool { return !hasVideo() }).
					Style(styleBottomIconBtn).
					OnClick(a.SetSegmentStartAtPlayhead).
					Children(func() { ui.Icon(iconSetStart).Style(s.Width(15), s.Height(15)) })

				ui.Button("").Label("设为终点").Tooltip("将当前播放头设为片段终点 (O)").
					Disabled(func() bool { return !hasVideo() }).
					Style(styleBottomIconBtn).
					OnClick(a.SetSegmentEndAtPlayhead).
					Children(func() { ui.Icon(iconSetEnd).Style(s.Width(15), s.Height(15)) })

				ui.Box().Style(s.Width(1), s.Height(16), s.Background(s.Palette.Border), s.Margin(0, 3))

				// Tool toggles: Crop / Compress / Slim / Segments drawer (icon-only)
				cropActive := func() bool { return a.IsCropActive() }
				cropHovered := ui.NewSignal(false)
				ui.Button("").
					Label("画面裁剪").
					Tooltip(func() string {
						info := a.VideoInfo.Get()
						seg, _, ok := a.SelectedSegmentTracked()
						if info != nil && ok && !seg.Crop.IsFull() {
							w, h := media.EffectiveCropSize(seg.Crop, *info)
							return fmt.Sprintf("画面裁剪 · 当前选区 %d×%d (Cmd/Ctrl+2)", w, h)
						}
						return "画面裁剪 (Cmd/Ctrl+2)"
					}).
					Disabled(func() bool { return !hasVideo() }).
					Style(styleBottomIconBtn, s.When(cropActive, styleToolBtnActive)).
					OnHover(cropHovered.Set).
					OnClick(a.ToggleCropOverlay).
					Children(func() {
						kubaiLine(kline.Crop(), 15,
							withLineHovered(cropHovered),
							withLineColorFunc(func() s.Color {
								if cropActive() {
									return s.Palette.Accent
								}
								return s.Palette.Text
							}),
						)
					})

				compActive := func() bool { return a.RightDrawerGet() == DrawerCompress }
				compHovered := ui.NewSignal(false)
				ui.Button("").
					Label("视频压缩").
					Tooltip("视频压缩 (Cmd/Ctrl+3)").
					Style(styleBottomIconBtn, s.When(compActive, styleToolBtnActive)).
					OnHover(compHovered.Set).
					OnClick(func() { a.ToggleRightDrawer(DrawerCompress) }).
					Children(func() {
						kubaiLine(kline.Shrink(), 15,
							withLineHovered(compHovered),
							withLineColorFunc(func() s.Color {
								if compActive() {
									return s.Palette.Accent
								}
								return s.Palette.Text
							}),
						)
					})

				slimActive := func() bool { return a.RightDrawerGet() == DrawerSlim }
				slimHovered := ui.NewSignal(false)
				ui.Button("").
					Label("智能瘦身").
					Tooltip("智能画质瘦身 (Cmd/Ctrl+4)").
					Style(styleBottomIconBtn, s.When(slimActive, styleToolBtnActive)).
					OnHover(slimHovered.Set).
					OnClick(func() { a.ToggleRightDrawer(DrawerSlim) }).
					Children(func() {
						kubaiLine(kline.Sparkles(), 15,
							withLineHovered(slimHovered),
							withLineColorFunc(func() s.Color {
								if slimActive() {
									return s.Palette.Accent
								}
								return s.Palette.Text
							}),
						)
					})

				segActive := func() bool { return a.RightDrawerGet() == DrawerSegments }
				ui.Button("").
					Label("片段与参数").
					Tooltip(func() string {
						n := len(a.Segments.Get())
						if n > 0 {
							return fmt.Sprintf("片段列表、画面与导出参数（共 %d 段）", n)
						}
						return "片段列表、画面与导出参数"
					}).
					Style(styleBottomIconBtn, s.When(segActive, styleToolBtnActive)).
					OnClick(func() { a.ToggleRightDrawer(DrawerSegments) }).
					Children(func() {
						ui.Icon(iconSliders).Style(s.Width(14), s.Height(14))
					})

				ui.Box().Style(s.Width(1), s.Height(16), s.Background(s.Palette.Border), s.Margin(0, 3))

				// Loop & Mute (icon-only)
				repeatHovered := ui.NewSignal(false)
				ui.Button("").
					Label("循环播放").
					Tooltip("循环播放当前片段").
					Style(styleBottomIconBtn, s.When(a.LoopSegment, styleToolBtnActive)).
					OnHover(repeatHovered.Set).
					OnClick(func() { a.LoopSegment.Set(!a.LoopSegment.Peek()) }).
					Children(func() {
						kubaiLine(kline.Repeat(), 15,
							withLineHovered(repeatHovered),
							withLineColorFunc(func() s.Color {
								if a.LoopSegment.Get() {
									return s.Palette.Accent
								}
								return s.Palette.Text
							}),
						)
					})

				muteHovered := ui.NewSignal(false)
				ui.Button("").
					Label(func() string {
						if a.Muted.Get() {
							return "取消静音"
						}
						return "静音"
					}).
					Tooltip(func() string {
						if a.Muted.Get() {
							return "取消静音"
						}
						return "静音"
					}).
					Style(styleBottomIconBtn, s.When(a.Muted, styleToolBtnActive)).
					OnHover(muteHovered.Set).
					OnClick(a.ToggleMute).
					Children(func() {
						ui.Show(a.Muted, func() {
							kubaiLine(kline.VolumeX(), 15, withLineHovered(muteHovered), withLineColor(s.Palette.Accent))
						}, func() {
							kubaiLine(kline.Volume2(), 15, withLineHovered(muteHovered))
						})
					})
			})

			// Middle flexible single-line status / segment summary
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(4), s.Padding(0, 6)).Children(func() {
				statusLine := func() string {
					switch a.RightDrawerGet() {
					case DrawerCompress:
						if st := a.CompStatus.Get(); st != "" {
							return st
						}
						return a.CompEstimate.Get()
					case DrawerSlim:
						if st := a.SlimStatus.Get(); st != "" {
							return st
						}
						if ann := a.SlimAnalysis.Get(); ann != "" {
							if line, _, ok := strings.Cut(ann, "\n"); ok {
								return line
							}
							return ann
						}
						return ""
					default:
						if st := a.StatusText.Get(); st != "" {
							return st
						}
						info := a.VideoInfo.Get()
						seg, _, ok := a.SelectedSegmentTracked()
						if info != nil && ok {
							return formatSegmentSummary(seg, *info)
						}
						return ""
					}
				}
				ui.Text(statusLine).Tooltip(statusLine).Style(styleMutedSmall, s.SingleLine(true), s.MinWidth(0), s.Grow(1))

				ui.Show(func() bool { return a.lastExportPath.Get() != "" }, func() {
					ui.Button("").
						Label("定位最近导出文件").
						Tooltip(func() string {
							return "在文件夹中显示最近导出的文件\n" + a.lastExportPath.Get()
						}).
						Style(styleBottomIconBtn, s.NoShrink(true)).
						OnClick(a.revealExport).
						Children(func() {
							ui.Icon(iconReveal).Style(s.Width(14), s.Height(14))
						})
				})
			})

			// Right floating Liquid Glass capsule: export directory icon + GPU icon + primary export CTA
			ui.Row().
				Style(styleGlassDockPill, s.Gap(5), s.Padding(5, 6, 5, 8)).
				Material(glass.Glass{Style: glass.Regular}).
				Children(func() {
				outDirHovered := ui.NewSignal(false)
				ui.Button("").
					Label("导出位置").
					Tooltip(func() string {
						if dir := a.OutputDirectory.Get(); dir != "" {
							return "导出目录：" + dir + "\n点击更改导出位置"
						}
						return "选择导出目录"
					}).
					Style(styleBottomIconBtn).
					OnHover(outDirHovered.Set).
					OnClick(a.ChooseOutputDialog).
					Children(func() {
						kubaiLine(kline.FolderOpen(), 15, withLineHovered(outDirHovered))
					})

				gpuOn := func() bool { return a.GPUInfo.Get().Available() && a.UseGPU.Get() }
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
					Style(styleBottomIconBtn, s.When(gpuOn, styleToolBtnActive)).
					OnHover(gpuHovered.Set).
					OnClick(a.ToggleGPU).
					Children(func() {
						kubaiLine(kline.Zap(), 15,
							withLineHovered(gpuHovered),
							withLineColorFunc(func() s.Color {
								if gpuOn() {
									return s.Palette.Accent
								}
								return s.Palette.Text
							}),
							withLineVariantFunc(func() kline.Variant {
								if gpuOn() {
									return kline.Fill
								}
								return kline.Outline
							}),
						)
					})

				exportLabel := func() string {
					switch a.RightDrawerGet() {
					case DrawerCompress:
						return "压缩并另存"
					case DrawerSlim:
						return "瘦身并另存"
					default:
						if a.ExportLayout.Get() == "合并导出" {
							return "合并导出"
						}
						return "导出 " + a.ExportFormat.Get()
					}
				}
				exportDisabled := func() bool {
					if !hasVideo() {
						return true
					}
					switch a.RightDrawerGet() {
					case DrawerCompress:
						return !a.CompValid.Get()
					case DrawerSlim:
						return !a.CanExportSlim()
					default:
						return len(a.EffectiveExportSegmentsTracked()) == 0
					}
				}
				exportTooltip := func() string {
					switch a.RightDrawerGet() {
					case DrawerCompress:
						return "压缩视频并另存 (Cmd/Ctrl+E)"
					case DrawerSlim:
						if a.SlimPlan.Get() == nil {
							return "请先在智能瘦身面板点击“分析画面与体积”"
						}
						return "按当前建议方案瘦身并另存 (Cmd/Ctrl+E)"
					default:
						return fmt.Sprintf("导出视频 (Cmd/Ctrl+E) · %s / %s / %s\n右键可快速切换导出格式与方式",
							a.ExportMode.Get(), a.ExportLayout.Get(), a.ExportFormat.Get())
					}
				}
				exportHovered := ui.NewSignal(false)
				ui.PrimaryButton("").
					Label(exportLabel).
					Tooltip(exportTooltip).
					Disabled(exportDisabled).
					Style(stylePrimaryCTA, s.Radius(14)).
					ContextMenu(func(m *ui.Menu) {
						curMode := a.ExportMode.Peek()
						for _, opt := range exportModeOptions {
							o := opt
							m.Item("方式：" + o).Checked(curMode == o).OnClick(func() {
								a.ExportMode.Set(o)
								a.OnExportSettingsChanged()
							})
						}
						m.Separator()
						curLayout := a.ExportLayout.Peek()
						for _, opt := range exportLayoutOptions {
							o := opt
							m.Item("结构：" + o).Checked(curLayout == o).OnClick(func() {
								a.ExportLayout.Set(o)
								a.OnExportSettingsChanged()
							})
						}
						m.Separator()
						curFmt := a.ExportFormat.Peek()
						for _, opt := range containerOptions {
							o := opt
							m.Item("格式：" + o).Checked(curFmt == o).OnClick(func() {
								a.ExportFormat.Set(o)
								a.OnExportSettingsChanged()
							})
						}
						m.Separator()
						m.Item("打开片段与导出参数面板").OnClick(func() {
							a.ToggleRightDrawer(DrawerSegments)
						})
					}).
					OnHover(exportHovered.Set).
					OnClick(a.TriggerPrimaryExport).
					Children(func() {
						ui.Text(exportLabel).Style(s.NoWrap(true))
						kubaiLine(kline.ArrowRight(), 13, withLineHovered(exportHovered), withLineColor(s.Palette.AccentText))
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
		}).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.NoWrap(true), styleTabular)
	})

	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
		ui.Text(func() string {
			if a.exportCancelling.Get() {
				return "正在取消导出…"
			}
			if a.ExportProgress.Get() >= 1 {
				return "正在保存文件…"
			}
			return a.exportTitle.Get()
		}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true))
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
			kubaiLineFill(kline.Stop(), 13,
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
		w, h := EffectiveOutputSize(seg.Crop, &info, seg.Rotation)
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
