package editor

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mcxen/AcayCut/internal/media"
)

var (
	exportModeOptions    = []string{"快速复制", "精确导出"}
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

	ui.Shortcut(ui.Cmd, ui.KeyO, a.OpenVideoDialog)
	ui.Shortcut(ui.Cmd, ui.KeyD, func() {
		if a.Mode.Peek() == ModeEdit {
			a.DuplicateSegment()
		}
	})
	ui.Shortcut(0, ui.KeySpace, func() {
		if a.Mode.Peek() == ModeEdit || a.Mode.Peek() == ModeCrop {
			a.TogglePlayback()
		}
	})
	ui.Shortcut(0, ui.KeyLeft, func() {
		if a.Mode.Peek() == ModeEdit {
			a.StepFrame(false)
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if a.Mode.Peek() == ModeEdit {
			a.StepFrame(true)
		}
	})
	ui.Shortcut(0, ui.KeyS, func() {
		if a.Mode.Peek() == ModeEdit {
			a.SplitAtPlayhead()
		}
	})
	ui.Shortcut(0, ui.KeyI, func() {
		if a.Mode.Peek() == ModeEdit {
			a.SetSegmentStartAtPlayhead()
		}
	})
	ui.Shortcut(0, ui.KeyO, func() {
		if a.Mode.Peek() == ModeEdit {
			a.SetSegmentEndAtPlayhead()
		}
	})

	ui.Column().
		Style(styleRoot, s.When(a.FileDragOver, s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent)))).
		OnFileDragOver(a.FileDragOver.Set).
		OnFileDrop(func(files []string) {
			a.FileDragOver.Set(false)
			if len(files) > 0 {
				a.LoadVideo(files[0])
			}
		}).
		Children(func() {
			a.renderHeader()
			a.renderWorkspace()
			a.renderFooter()
		})
}

func (a *AppState) renderHeader() {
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

	ui.Row().Style(styleHeader).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Box().Style(
				s.Width(30), s.Height(30), s.Radius(8),
				s.Background(s.Palette.Accent),
				s.Align(s.Center), s.Justify(s.Center),
				s.NoShrink(true),
			).Children(func() {
				ui.Icon(iconAppLogo).Style(s.Width(17), s.Height(17), s.TextColor(s.Palette.AccentText))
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

		ui.Row().Style(s.Grow(1), s.Justify(s.End), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Button("").Label("打开视频").Tooltip("打开视频 (Cmd/Ctrl+O)").
				Style(stylePillButton, s.Padding(6, 14)).
				OnClick(a.OpenVideoDialog).
				Children(func() {
					ui.Icon(iconFolderOpen).Style(s.Width(14), s.Height(14))
					ui.Text("打开视频").Style(s.NoWrap(true))
				})
		})
	})
}

func (a *AppState) renderWorkspace() {
	ui.Row().Style(styleWorkspace).Children(func() {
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

	ui.Column().Style(styleFooter).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Button("").Label("导出位置").Tooltip("选择导出目录").
					Style(stylePillButton).
					OnClick(a.ChooseOutputDialog).
					Children(func() {
						ui.Icon(iconFolderOpen).Style(s.Width(13), s.Height(13))
						ui.Text("导出位置…").Style(s.NoWrap(true))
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
						}).Style(styleMutedSmall, s.SingleLine(true))
					})
				})
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Show(func() bool {
					m := a.Mode.Get()
					return m == ModeEdit || m == ModeCrop
				}, func() {
					ui.Select(a.ExportMode, exportModeOptions).Label("导出方式").
						Disabled(func() bool { return !hasVideo() || a.ExportRunning.Get() }).
						Style(s.Width(112))

					ui.Select(a.ExportFormat, containerOptions).Label("输出格式").
						Disabled(func() bool { return !hasVideo() || a.ExportRunning.Get() }).
						Style(s.Width(82))

					ui.Select(a.ExportQuality, exportQualityOptions).Label("导出画质").
						Disabled(func() bool {
							return !hasVideo() || a.ExportRunning.Get() || a.ExportMode.Get() == "快速复制"
						}).
						Style(s.Width(104))
				})

				ui.Show(a.ExportRunning, func() {
					ui.Button("取消").Style(stylePillButton).OnClick(a.CancelActiveJobs)
				})

				ui.Show(func() bool {
					m := a.Mode.Get()
					return m == ModeEdit || m == ModeCrop
				}, func() {
					ui.PrimaryButton("").Label("导出全部片段").
						Disabled(func() bool { return !hasVideo() || a.ExportRunning.Get() || len(a.Segments.Get()) == 0 }).
						Style(stylePrimaryCTA).
						OnClick(a.ExportSegments).
						Children(func() {
							ui.Text("导出全部片段").Style(s.NoWrap(true))
							ui.Icon(iconExport).Style(s.Width(14), s.Height(14))
						})
				})
			})
		})

		ui.Show(a.ExportRunning, func() {
			ui.ProgressBar(a.ExportProgress).Label("导出进度").Style(s.Height(5), s.Radius(3))
		})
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
