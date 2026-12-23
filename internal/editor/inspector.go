package editor

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	kline "github.com/mcxen/AcayCut/internal/kubaiicon/line"
	"github.com/mcxen/AcayCut/internal/media"
)

// renderSegmentListBadge renders one setting pill in a segment list row.
// Added during review: agy round was interrupted before defining it.
func renderSegmentListBadge(b SegmentBadge) {
	bg, border, txt := colorBadgeNeutralBg, s.Palette.Border, s.Palette.Text
	switch {
	case b.Kind == BadgeRotation && b.Accent:
		bg, border, txt = colorBadgeAmberBg, colorBadgeAmberBorder, colorBadgeAmberText
	case b.Kind == BadgeRotation && b.Muted:
		bg, txt = colorBadgeMutedBg, s.Palette.TextMuted
	case b.Kind == BadgeCrop:
		bg, border, txt = colorBadgeCropBg, colorBadgeCropBorder, colorBadgeCropText
	}
	ui.Box().Style(
		s.Padding(1, 5), s.Radius(4),
		s.Background(bg),
		s.BorderWidth(1), s.BorderColor(border),
		s.NoShrink(true),
	).Children(func() {
		ui.Text(b.Label).Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(txt), s.NoWrap(true), styleTabular)
	})
}

var (
	speedOptions        = []string{"0.25×", "0.5×", "1×", "1.25×", "1.5×", "2×", "4×"}
	rotationOptions     = []string{"保持原方向", "顺时针 90°", "180°", "逆时针 90°"}
	rotationModeOptions = []string{"自动（优先快速）", "真旋转（兼容所有播放器）"}
	splitOptions        = []string{"按段数等分", "按每段时长", "按时间点"}
	compModeOptions     = []string{
		"自动档 · 高画质",
		"自动档 · 均衡",
		"自动档 · 体积优先",
		"手动质量 (CRF)",
		"手动视频码率 (kbps)",
		"目标大小 (MB)",
		"原体积百分比",
	}
	codecOptions       = []string{"H.264", "HEVC / H.265"}
	compTuneOptions    = []string{"默认", "实拍 / 电影", "动画 / 录屏", "胶片噪点", "轻量解码"}
	deinterlaceOptions = []string{"自动", "关闭", "强制反交错"}
	audioMixOptions    = []string{"保持原声道", "立体声 (2.0)"}
	maxEdgeOptions     = []string{"保持原尺寸", "1920", "1280", "854"}
	maxFPSOptions      = []string{"保持源帧率", "60 fps", "30 fps", "24 fps"}
	audioRateOptions   = []string{"64 kbps", "96 kbps", "128 kbps", "192 kbps"}
	containerOptions   = []string{"MP4", "MOV", "MKV"}
	slimProfileOptions = []string{"保真", "均衡", "更小体积"}
	slimFormatOptions  = []string{"MP4", "MKV"}
)

func (a *AppState) renderEditInspector() {
	hasVideo := func() bool { return a.VideoInfo.Get() != nil }

	ui.ScrollView().Style(styleInspectorCol).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 2, 8, 0)).Children(func() {
			ui.Column().Style(styleCard, s.Gap(8)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text("片段").Style(s.FontSize(13), s.FontWeight(s.Semibold))
						ui.Text(func() string {
							return fmt.Sprintf("%d", len(a.Segments.Get()))
						}).Style(styleMutedSmall, styleTabular)
						ui.Show(func() bool { return HasRotationMismatch(a.Segments.Get()) }, func() {
							ui.Box().Style(
								s.Padding(1, 6), s.Radius(999),
								s.Background(colorBadgeAmberBg),
								s.BorderWidth(1), s.BorderColor(colorBadgeAmberBorder),
							).Children(func() {
								ui.Text("旋转不一致").Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(colorBadgeAmberText), s.NoWrap(true))
							})
						})
					})
					ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
						copyHovered := ui.NewSignal(false)
						ui.Button("").Label("复制片段").Tooltip("复制片段 (Cmd/Ctrl+D)").
							Disabled(func() bool { return !hasVideo() || len(a.Segments.Get()) >= 100 }).
							Style(styleIconBtn, s.Width(26), s.Height(26)).
							OnHover(copyHovered.Set).
							OnClick(a.DuplicateSegment).
							Children(func() { kubaiLine(kline.Copy(), 14, withLineHovered(copyHovered)) })

						upHovered := ui.NewSignal(false)
						ui.Button("").Label("上移片段").Tooltip("上移").
							Disabled(func() bool {
								_, idx, ok := a.SelectedSegmentTracked()
								return !ok || idx <= 0
							}).
							Style(styleIconBtn, s.Width(26), s.Height(26)).
							OnHover(upHovered.Set).
							OnClick(func() { a.MoveSelectedSegment(-1) }).
							Children(func() { kubaiLine(kline.ArrowUp(), 14, withLineHovered(upHovered)) })

						downHovered := ui.NewSignal(false)
						ui.Button("").Label("下移片段").Tooltip("下移").
							Disabled(func() bool {
								_, idx, ok := a.SelectedSegmentTracked()
								return !ok || idx >= len(a.Segments.Get())-1
							}).
							Style(styleIconBtn, s.Width(26), s.Height(26)).
							OnHover(downHovered.Set).
							OnClick(func() { a.MoveSelectedSegment(1) }).
							Children(func() { kubaiLine(kline.ArrowDown(), 14, withLineHovered(downHovered)) })

						trashHovered := ui.NewSignal(false)
						ui.Button("").Label("删除片段").Tooltip("删除片段 (Delete)").
							Disabled(func() bool { return len(a.Segments.Get()) <= 1 }).
							Style(styleIconBtn, s.Width(26), s.Height(26)).
							OnHover(trashHovered.Set).
							OnClick(a.RemoveSelectedSegment).
							Children(func() { kubaiLine(kline.Trash(), 14, withLineHovered(trashHovered)) })
					})
				})

				ui.Show(func() bool { return len(a.Segments.Get()) > 0 }, func() {
					ui.List(a.Segments, func(seg media.ClipSegment) int { return seg.ID }, func(seg media.ClipSegment, row ui.ListRow) {
						row.Element().ContextMenu(func(m *ui.Menu) {
							segs := a.Segments.Peek()
							idx := -1
							for i, item := range segs {
								if item.ID == seg.ID {
									idx = i
									break
								}
							}
							m.Item("播放此片段").OnClick(func() {
								a.SelectSegment(seg.ID)
								a.PlaySegmentFromStart()
							})
							m.Item("跳转到起点").OnClick(func() {
								a.SelectSegment(seg.ID)
								a.StopPlayback()
								a.Seek(seg.Start)
							})
							m.Item("跳转到终点").OnClick(func() {
								a.SelectSegment(seg.ID)
								a.StopPlayback()
								a.Seek(seg.End)
							})
							m.Separator()
							m.Item("复制片段").Shortcut(ui.Cmd, ui.KeyD).Disabled(len(segs) >= 100).OnClick(func() {
								a.SelectSegment(seg.ID)
								a.DuplicateSegment()
							})
							m.Item("上移").Disabled(idx <= 0).OnClick(func() {
								a.SelectSegment(seg.ID)
								a.MoveSelectedSegment(-1)
							})
							m.Item("下移").Disabled(idx < 0 || idx >= len(segs)-1).OnClick(func() {
								a.SelectSegment(seg.ID)
								a.MoveSelectedSegment(1)
							})
							m.Separator()
							m.Item("删除片段").Danger().Shortcut(0, ui.KeyDelete).Disabled(len(segs) <= 1).OnClick(func() {
								a.SelectSegment(seg.ID)
								a.RemoveSelectedSegment()
							})
						})

						row.Element().Tooltip(func() string {
							segs := a.Segments.Get()
							return FormatSegmentTooltip(seg, a.VideoInfo.Get(), HasRotationMismatch(segs))
						})

						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Box().Style(
								s.Width(3), s.Height(38), s.Radius(999),
								s.Background(s.Palette.Border),
								s.When(row.Selected, s.Background(s.Palette.Accent)),
							)
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
									ui.Text(seg.Name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.MinWidth(0))
									ui.Text(fmt.Sprintf("%.1f s", seg.OutputDuration())).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), styleTabular)
								})
								ui.Text(fmt.Sprintf("%s – %s", media.FormatShortTime(seg.Start), media.FormatShortTime(seg.End))).
									Style(styleMutedSmall, s.SingleLine(true), styleTabular)

								ui.Dynamic(func() {
									info := a.VideoInfo.Get()
									rotMismatch := HasRotationMismatch(a.Segments.Get())
									badges := BuildSegmentBadges(seg, info, rotMismatch)
									ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
										if len(badges) == 0 {
											txt := "原画面"
											if info != nil && info.Width > 0 && info.Height > 0 {
												txt = fmt.Sprintf("原画面 %d×%d", info.Width, info.Height)
											}
											ui.Text(txt).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), styleTabular)
											return
										}
										maxShow := 3
										if len(badges) <= 4 {
											maxShow = len(badges)
										}
										for _, b := range badges[:maxShow] {
											renderSegmentListBadge(b)
										}
										if hidden := len(badges) - maxShow; hidden > 0 {
											ui.Box().Style(
												s.Padding(1, 5), s.Radius(4),
												s.Background(colorBadgeMutedBg),
												s.BorderWidth(1), s.BorderColor(s.Palette.Border),
												s.NoShrink(true),
											).Children(func() {
												ui.Text(fmt.Sprintf("+%d", hidden)).Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), styleTabular)
											})
										}
									})
								})
							})
						})
					}).Select(a.SelectedID).
						SelectionColor(colorRowActive).
						SelectionTextColor(s.Palette.Text).
						RowHeight(62).
						RowStyle(styleSegmentRow).
						Style(s.Width(s.Fill), s.MaxHeight(248), s.MinHeight(0), s.Gap(3)).
						OnChange(func() { a.SelectSegment(a.SelectedID.Peek()) })
				}, func() {
					ui.Text("打开视频后自动生成片段").Style(styleMutedSmall, s.Padding(6, 0))
				})
			})

			ui.Column().Style(styleCard, s.Gap(8)).Children(func() {
				ui.Text(func() string {
					seg, _, ok := a.SelectedSegmentTracked()
					if !ok {
						return "起点 / 终点"
					}
					return seg.Name + " · 起点 / 终点"
				}).Style(styleSectionTitle, s.SingleLine(true))

				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					a.renderBoundaryThumbCard(true)
					a.renderBoundaryThumbCard(false)
				})
			})

			ui.Column().Style(styleCard, s.Gap(6)).Children(func() {
				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("速度").Style(s.FontSize(12))
					ui.Select(a.SpeedInput, speedOptions).Label("速度").
						Disabled(func() bool { return !hasVideo() }).
						Style(s.Width(138)).
						OnChange(a.ApplySegmentSettings)
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("淡入 / 淡出").Style(s.FontSize(12))
					ui.Row().Style(s.Gap(6), s.Width(138)).Children(func() {
						ui.TextInput(a.FadeInInput).Label("淡入秒数").Placeholder("0").
							Disabled(func() bool { return !hasVideo() }).
							Style(s.Grow(1), s.MinWidth(0)).
							OnChange(a.ApplySegmentSettings)
						ui.TextInput(a.FadeOutInput).Label("淡出秒数").Placeholder("0").
							Disabled(func() bool { return !hasVideo() }).
							Style(s.Grow(1), s.MinWidth(0)).
							OnChange(a.ApplySegmentSettings)
					})
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("画面裁剪").Style(s.FontSize(12))
					cropEntryHovered := ui.NewSignal(false)
					ui.Button("").Label("画面裁剪").Tooltip("画面裁剪").
						Disabled(func() bool { return !hasVideo() }).
						Style(stylePillButton, s.Padding(4, 10), s.Gap(4)).
						OnHover(cropEntryHovered.Set).
						OnClick(func() { a.SetMode(ModeCrop) }).
						Children(func() {
							ui.Text(func() string {
								info := a.VideoInfo.Get()
								seg, _, ok := a.SelectedSegmentTracked()
								if info == nil || !ok || seg.Crop.IsFull() {
									return "完整画面"
								}
								w, h := EffectiveOutputSize(seg.Crop, info, seg.Rotation)
								return fmt.Sprintf("%d × %d", w, h)
							}).Style(s.FontSize(12), styleTabular)
							kubaiLine(kline.ChevronRight(), 12, withLineHovered(cropEntryHovered), withLineColor(s.Palette.TextMuted))
						})
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("旋转方向").Style(s.FontSize(12))
					ui.Select(a.RotationInput, rotationOptions).Label("旋转方向").
						Disabled(func() bool { return !hasVideo() }).
						Style(s.Width(138)).
						OnChange(a.ApplySegmentSettings)
				})

				ui.Show(func() bool {
					seg, _, ok := a.SelectedSegmentTracked()
					return ok && seg.Rotation != 0
				}, func() {
					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Text("旋转方式").Style(s.FontSize(12))
						ui.Select(a.RotationMode, rotationModeOptions).Label("旋转方式").
							Tooltip("自动（优先快速）：纯旋转且 MP4/MOV 时仅修改显示方向元数据，不重编码秒出；真旋转：重编码像素，兼容所有播放器").
							Disabled(func() bool { return !hasVideo() }).
							Style(s.Width(138)).
							OnChange(a.OnRotationModeChanged)
					})
					ui.Show(func() bool { return a.RotationHintTracked() != "" }, func() {
						ui.Text(a.RotationHintTracked).Style(styleMutedSmall)
					})
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("水平镜像").Style(s.FontSize(12))
					ui.Switch(a.MirrorInput, "").Label("水平镜像").
						Disabled(func() bool { return !hasVideo() }).
						OnChange(a.ApplySegmentSettings)
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text(func() string {
						return fmt.Sprintf("音量 %d%%", int(math.Round(a.VolumeInput.Get()*100)))
					}).Style(s.FontSize(12), s.Width(76), styleTabular)
					ui.Slider(a.VolumeInput, 0, 2).Label("音量").
						Disabled(func() bool { return !hasVideo() }).
						Style(s.Grow(1)).
						OnChange(a.ApplySegmentSettings)
				})

				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Margin(4, 0, 0, 0)).Children(func() {
					playSegHovered := ui.NewSignal(false)
					ui.Button("").Label("播放片段").Tooltip("从起点播放当前片段").
						Disabled(func() bool { return !hasVideo() }).
						Style(stylePillButton, s.Grow(1), s.Justify(s.Center)).
						OnHover(playSegHovered.Set).
						OnClick(a.PlaySegmentFromStart).
						Children(func() {
							kubaiLineFill(kline.Play(), 12, withLineHovered(playSegHovered))
							ui.Text("播放片段").Style(s.NoWrap(true))
						})

					previewActive := func() bool { return a.PreviewResultMode.Get() && a.IsPlaying.Get() }
					previewHovered := ui.NewSignal(false)
					ui.Button("").Label("预览结果").Tooltip("按导出顺序连续预览所有保留片段").
						Disabled(func() bool { return !hasVideo() || len(a.EffectiveExportSegmentsTracked()) == 0 }).
						Style(
							stylePillButton,
							s.Grow(1), s.Justify(s.Center),
							s.When(previewActive, stylePillActive),
						).
						OnHover(previewHovered.Set).
						OnClick(a.TogglePreviewResult).
						Children(func() {
							kubaiLine(kline.Eye(), 13,
								withLineHovered(previewHovered),
								withLineColorFunc(func() s.Color {
									if previewActive() {
										return s.Palette.AccentText
									}
									return s.Palette.Text
								}),
							)
							ui.Text("预览结果").Style(s.NoWrap(true))
						})
				})

				ui.Row().Style(s.Width(s.Fill), s.Padding(4, 0, 0, 0), s.Align(s.Center)).Children(func() {
					ui.Checkbox(a.InvertSelection, "反选：去除所选片段").
						Disabled(func() bool { return !hasVideo() }).
						Style(s.FontSize(12)).
						OnChange(a.OnInvertSelectionChanged)
				})
			})

			ui.Column().Style(styleCard, s.Gap(8)).Children(func() {
				ui.Text("分割片段").Style(styleSectionTitle)
				ui.Select(a.SplitMode, splitOptions).Label("分割方式").
					Disabled(func() bool { return !hasVideo() }).
					Style(s.Width(s.Fill))
				ui.TextInput(a.SplitValue).Label("分割参数").
					Placeholder("3").
					Disabled(func() bool { return !hasVideo() }).
					Style(s.Width(s.Fill))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Button("预览分割").
						Disabled(func() bool { return !hasVideo() }).
						Style(stylePillButton, s.Grow(1), s.Justify(s.Center)).
						OnClick(a.PreviewSplit)
					ui.PrimaryButton("应用分割").
						Disabled(func() bool { return len(a.PendingSplit.Get()) < 2 }).
						Style(stylePrimaryCTA, s.Padding(6, 12), s.FontSize(12), s.Grow(1), s.Justify(s.Center)).
						OnClick(a.ApplySplit)
				})
				ui.Show(func() bool { return a.SplitPreview.Get() != "" }, func() {
					ui.Box().Style(styleInfoBox).Children(func() {
						ui.Text(a.SplitPreview).Style(styleMutedSmall, styleTabular)
					})
				})
			})
		})
	})
}

func (a *AppState) renderBoundaryThumbCard(isStart bool) {
	hasVideo := func() bool { return a.VideoInfo.Get() != nil }
	badgeLabel := "终点"
	jumpLabel := "跳转到终点"
	inputSig := a.EndTimeInput
	thumbSig := a.EndThumb
	if isStart {
		badgeLabel = "起点"
		jumpLabel = "跳转到起点"
		inputSig = a.StartTimeInput
		thumbSig = a.StartThumb
	}

	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5), s.Align(s.Center)).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill), s.Height(74), s.Radius(8),
			s.Background(colorCardSubBg),
			s.When(hasVideo, s.Background(colorStageBg)),
			s.Overflow(s.Clip),
		).Children(func() {
			ui.Image(func() ui.ImageSource {
				return thumbSig.Get()
			}).Fit(ui.Cover).Label(badgeLabel+"预览帧").Style(s.Width(s.Fill), s.Height(s.Fill))

			ui.Box().Style(
				s.Position(s.Absolute), s.Top(5), s.Left(5),
				s.Padding(2, 6), s.Radius(4),
				s.Background(s.Palette.Accent),
			).Children(func() {
				ui.Text(badgeLabel).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.Palette.AccentText))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(2), s.Align(s.Center)).Children(func() {
			decHovered := ui.NewSignal(false)
			ui.Button("").Label(badgeLabel+"减一帧").Tooltip("减一帧").
				Disabled(func() bool { return !hasVideo() }).
				Style(styleIconBtn, s.Width(22), s.Height(24)).
				OnHover(decHovered.Set).
				OnClick(func() { a.NudgeSegmentBoundary(isStart, -1) }).
				Children(func() { kubaiLine(kline.ChevronLeft(), 13, withLineHovered(decHovered)) })

			ui.TextInput(inputSig).
				OnSubmit(a.ApplyStartEndInputs).
				Label(badgeLabel+"时间").
				Disabled(func() bool { return !hasVideo() }).
				Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.Padding(3, 5), styleTabular).
				OnChange(a.ApplyStartEndInputs)

			incHovered := ui.NewSignal(false)
			ui.Button("").Label(badgeLabel+"加一帧").Tooltip("加一帧").
				Disabled(func() bool { return !hasVideo() }).
				Style(styleIconBtn, s.Width(22), s.Height(24)).
				OnHover(incHovered.Set).
				OnClick(func() { a.NudgeSegmentBoundary(isStart, 1) }).
				Children(func() { kubaiLine(kline.ChevronRight(), 13, withLineHovered(incHovered)) })
		})

		ui.Button(jumpLabel).
			Disabled(func() bool { return !hasVideo() }).
			Style(
				s.Padding(2, 6), s.Background(s.Transparent), s.BorderWidth(0),
				s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.Accent),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Underline(true)),
				s.Pressed(s.Scale(0.97)),
				ui.Animate(trPress),
			).
			OnClick(func() {
				seg, _, ok := a.SelectedSegment()
				if !ok {
					return
				}
				a.StopPlayback()
				if isStart {
					a.Seek(seg.Start)
				} else {
					a.Seek(seg.End)
				}
			})
	})
}

func (a *AppState) renderCropInspector() {
	hasVideo := func() bool { return a.VideoInfo.Get() != nil }
	presets := []struct {
		idx   int
		label string
	}{
		{0, "自由选区"},
		{1, "原画面比例"},
		{2, "16:9"},
		{3, "4:3"},
		{4, "1:1"},
		{5, "9:16"},
	}

	ui.ScrollView().Style(styleInspectorCol).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 2, 8, 0)).Children(func() {
			ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
				ui.Text("选区比例").Style(styleSectionTitle)
				aspectSeg := ui.SegmentedBase(a.CropAspectIdx)
				aspectSeg.Group.Label("选区比例").
					Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).
					OnChange(func() { a.ApplyAspectPreset(a.CropAspectIdx.Peek()) }).
					Children(func() {
						for _, preset := range presets {
							p := preset
							aspectSeg.Segment().
								Label(p.label).
								Disabled(func() bool { return !hasVideo() }).
								Style(styleAspectPill).
								Children(func() { ui.Text(p.label).Style(s.NoWrap(true)) })
						}
					})
				ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					autoCropHovered := ui.NewSignal(false)
					ui.Button("").Label("自动去黑边").Tooltip("自动检测上下或左右黑边并生成可视化裁剪选区").
						Disabled(func() bool { return !hasVideo() || a.DetectingCrop.Get() }).
						Style(stylePillButton, s.Grow(1), s.Justify(s.Center)).
						OnHover(autoCropHovered.Set).
						OnClick(a.AutoDetectCrop).
						Children(func() {
							kubaiLine(kline.Sparkles(), 13, withLineHovered(autoCropHovered))
							ui.Text(func() string {
								if a.DetectingCrop.Get() {
									return "检测中…"
								}
								return "自动去黑边"
							}).Style(s.NoWrap(true))
						})

					resetHovered := ui.NewSignal(false)
					ui.Button("").Label("重置选区").Tooltip("重置选区为完整画面").
						Disabled(func() bool {
							if !hasVideo() || a.DetectingCrop.Get() || a.ExportRunning.Get() {
								return true
							}
							seg, _, ok := a.SelectedSegmentTracked()
							return !ok || seg.Crop.IsFull()
						}).
						Style(stylePillButton, s.Grow(1), s.Justify(s.Center)).
						OnHover(resetHovered.Set).
						OnClick(a.ResetCrop).
						Children(func() {
							kubaiLine(kline.RotateCcw(), 13, withLineHovered(resetHovered))
							ui.Text("重置选区").Style(s.NoWrap(true))
						})
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(2, 0, 0, 0)).Children(func() {
					ui.Checkbox(a.SharedCrop, "同步到其他视频").
						Label("同步到其他视频").
						Tooltip("将当前裁剪比例适配到队列中的其他视频").
						Disabled(func() bool { return len(a.Assets.Get()) < 2 }).
						Style(s.FontSize(11)).
						OnChange(a.SyncCropNow)
					ui.Text(func() string {
						if len(a.Assets.Get()) < 2 {
							return "单视频"
						}
						if a.SharedCrop.Get() {
							return "统一比例"
						}
						return "独立裁剪"
					}).Style(styleMutedSmall)
				})
			})

			ui.Column().Style(styleCard, s.Gap(6)).Children(func() {
				ui.Text("选区尺寸").Style(styleSectionTitle)
				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("源画面").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(func() string {
						info := a.VideoInfo.Get()
						if info == nil {
							return "—"
						}
						return fmt.Sprintf("%d × %d", info.Width, info.Height)
					}).Style(s.FontSize(12), s.FontWeight(s.Semibold), styleTabular)
				})
				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("选区").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(func() string {
						info := a.VideoInfo.Get()
						seg, _, ok := a.SelectedSegmentTracked()
						if info == nil || !ok {
							return "—"
						}
						w, h := EffectiveOutputSize(seg.Crop, info, seg.Rotation)
						return fmt.Sprintf("%d × %d", w, h)
					}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), styleTabular)
				})
			})

			ui.Column().Style(styleCard, s.Gap(8)).Children(func() {
				ui.Text("方向").Style(styleSectionTitle)
				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("旋转方向").Style(s.FontSize(12))
					ui.Select(a.RotationInput, rotationOptions).Label("旋转方向").
						Disabled(func() bool { return !hasVideo() }).
						Style(s.Width(138)).
						OnChange(a.ApplySegmentSettings)
				})
				ui.Show(func() bool {
					seg, _, ok := a.SelectedSegmentTracked()
					return ok && seg.Rotation != 0
				}, func() {
					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Text("旋转方式").Style(s.FontSize(12))
						ui.Select(a.RotationMode, rotationModeOptions).Label("旋转方式").
							Tooltip("自动（优先快速）：纯旋转且 MP4/MOV 时仅修改显示方向元数据，不重编码秒出；真旋转：重编码像素，兼容所有播放器").
							Disabled(func() bool { return !hasVideo() }).
							Style(s.Width(138)).
							OnChange(a.OnRotationModeChanged)
					})
					ui.Show(func() bool { return a.RotationHintTracked() != "" }, func() {
						ui.Text(a.RotationHintTracked).Style(styleMutedSmall)
					})
				})
				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("水平镜像").Style(s.FontSize(12))
					ui.Switch(a.MirrorInput, "").Label("水平镜像").
						Disabled(func() bool { return !hasVideo() }).
						OnChange(a.ApplySegmentSettings)
				})
			})
		})
	})
}

func (a *AppState) renderCompressInspector() {
	hasVideo := func() bool { return a.VideoInfo.Get() != nil }
	locked := func() bool { return !hasVideo() || a.ExportRunning.Get() }
	isAuto := func() bool { return isCompAutomatic(a.CompMode.Get()) }
	isBitrateMode := func() bool {
		k := compModeKey(a.CompMode.Get())
		return k == "bitrate" || k == "size" || k == "percent"
	}

	ui.ScrollView().Style(styleInspectorCol).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 2, 8, 0)).Children(func() {
			ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
				ui.Text("视频压缩").Style(s.FontSize(14), s.FontWeight(s.Semibold))

				ui.Select(a.CompMode, compModeOptions).Label("压缩模式").
					Disabled(locked).
					Style(s.Width(s.Fill)).
					OnChange(a.OnCompressionModeChanged)

				ui.Show(func() bool { return !isAuto() }, func() {
					ui.TextInput(a.CompValue).Label("压缩参数").
						Placeholder("输入数值").
						Disabled(locked).
						Style(s.Width(s.Fill)).
						OnChange(a.UpdateCompressionEstimate)
				})

				ui.Show(isBitrateMode, func() {
					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Text("双遍编码 (2-Pass)").
							Tooltip("开启后 CPU 编码启用 Turbo First Pass 双遍码率分配，提高目标体积命中率；GPU 硬件编码自动采用单遍").
							Style(s.FontSize(12))
						ui.Switch(a.CompTwoPass, "").Label("双遍编码 (2-Pass)").
							Disabled(locked).
							OnChange(a.UpdateCompressionEstimate)
					})
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("编码").Style(s.FontSize(12))
					ui.Select(a.CompCodec, codecOptions).Label("编码").
						Disabled(locked).
						Style(s.Width(160)).
						OnChange(a.UpdateCompressionEstimate)
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("画面优化").Style(s.FontSize(12))
					ui.Select(a.CompTune, compTuneOptions).Label("画面优化").
						Tooltip("按画面内容调优 CPU 编码（x264/x265 tune）；GPU 硬件编码时自动忽略").
						Disabled(func() bool { return locked() || (a.UseGPU.Get() && a.GPUInfo.Get().Available()) }).
						Style(s.Width(160)).
						OnChange(a.UpdateCompressionEstimate)
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("反交错").Style(s.FontSize(12))
					ui.Select(a.CompDeinterlace, deinterlaceOptions).Label("反交错").
						Tooltip("自动：检测隔行标记与像素梳状伪影并启用 bwdif；关闭：跳过反交错；强制：对所有帧反交错").
						Disabled(locked).
						Style(s.Width(160)).
						OnChange(a.UpdateCompressionEstimate)
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("最长边").Style(s.FontSize(12))
					ui.Select(a.CompMaxEdge, maxEdgeOptions).Label("最长边").
						Disabled(func() bool { return locked() || isAuto() }).
						Style(s.Width(160)).
						OnChange(a.UpdateCompressionEstimate)
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("帧率上限").Style(s.FontSize(12))
					ui.Select(a.CompMaxFPS, maxFPSOptions).Label("帧率上限").
						Disabled(func() bool { return locked() || isAuto() }).
						Style(s.Width(160)).
						OnChange(a.UpdateCompressionEstimate)
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("AAC 音频").Style(s.FontSize(12))
					ui.Select(a.CompAudioRate, audioRateOptions).Label("音频码率").
						Disabled(func() bool { return locked() || isAuto() || !a.CompKeepAudio.Get() }).
						Style(s.Width(160)).
						OnChange(a.UpdateCompressionEstimate)
				})

				ui.Show(func() bool {
					info := a.VideoInfo.Get()
					return info != nil && info.MaxAudioChannels() > 2 && a.CompKeepAudio.Get()
				}, func() {
					ui.Row().Style(styleSettingRow).Children(func() {
						ui.Text("声道策略").Style(s.FontSize(12))
						ui.Select(a.CompAudioMixdown, audioMixOptions).Label("声道策略").
							Tooltip("默认保持源多声道布局并优先透传；选择“立体声 (2.0)”时显式混缩环绕声").
							Disabled(locked).
							Style(s.Width(160)).
							OnChange(a.UpdateCompressionEstimate)
					})
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("容器").Style(s.FontSize(12))
					ui.Select(a.CompFormat, containerOptions).Label("容器").
						Disabled(locked).
						Style(s.Width(160)).
						OnChange(a.UpdateCompressionEstimate)
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("保留声音").Style(s.FontSize(12))
					ui.Switch(a.CompKeepAudio, "").Label("保留声音").
						Disabled(func() bool {
							info := a.VideoInfo.Get()
							return locked() || info == nil || !info.HasAudio
						}).
						OnChange(a.UpdateCompressionEstimate)
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text(func() string {
						info := a.VideoInfo.Get()
						if info != nil && len(info.SubtitleStreams) > 0 {
							return fmt.Sprintf("保留字幕 (%d)", len(info.SubtitleStreams))
						}
						return "保留字幕"
					}).Style(s.FontSize(12))
					ui.Switch(a.CompKeepSubtitles, "").Label("保留字幕").
						Tooltip(func() string {
							info := a.VideoInfo.Get()
							if info == nil || len(info.SubtitleStreams) == 0 {
								return "当前源视频不含字幕轨道"
							}
							return "MKV 无损透传全部字幕；MP4/MOV 自动保留文本软字幕 (mov_text)"
						}).
						Disabled(func() bool {
							info := a.VideoInfo.Get()
							return locked() || info == nil || len(info.SubtitleStreams) == 0
						}).
						OnChange(a.UpdateCompressionEstimate)
				})

				ui.Show(func() bool { return a.CompEstimate.Get() != "" }, func() {
					ui.Box().Style(styleInfoBox).Children(func() {
						ui.Text(a.CompEstimate).Style(
							s.FontSize(12), styleTabular,
							s.When(func() bool { return !a.CompValid.Get() }, s.TextColor(s.Palette.Danger)),
						)
					})
				})
				ui.Show(func() bool { return a.CompStatus.Get() != "" }, func() {
					ui.Text(a.CompStatus).Style(styleMutedSmall)
				})

				ui.PrimaryButton("压缩并另存").
					Tooltip(func() string {
						if !hasVideo() {
							return "请先打开视频"
						}
						if !a.CompValid.Get() {
							return "请修正上方参数后再开始压缩"
						}
						return "压缩视频并另存为新文件 (Cmd/Ctrl+E)"
					}).
					Disabled(func() bool { return locked() || !a.CompValid.Get() }).
					Style(stylePrimaryCTA, s.Width(s.Fill), s.Justify(s.Center)).
					OnClick(a.RunCompression)
			})
		})
	})
}

func (a *AppState) renderSlimInspector() {
	hasVideo := func() bool { return a.VideoInfo.Get() != nil }
	slimParamsLocked := func() bool { return !hasVideo() || a.SlimRunning.Get() || a.ExportRunning.Get() }
	smoothSlim := ui.AnimateTo(func() float32 {
		return float32(a.SlimProgress.Get())
	}, ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.Linear})

	ui.ScrollView().Style(styleInspectorCol).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 2, 8, 0)).Children(func() {
			ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
				ui.Text("智能瘦身").Style(s.FontSize(14), s.FontWeight(s.Semibold))

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("画质目标").Style(s.FontSize(12))
					ui.Select(a.SlimProfile, slimProfileOptions).Label("画质目标").
						Disabled(slimParamsLocked).
						Style(s.Width(160)).
						OnChange(a.InvalidateSlimPlan)
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("编码").Style(s.FontSize(12))
					ui.Select(a.SlimCodec, codecOptions).Label("编码").
						Disabled(slimParamsLocked).
						Style(s.Width(160)).
						OnChange(a.InvalidateSlimPlan)
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("容器").Style(s.FontSize(12))
					ui.Select(a.SlimFormat, slimFormatOptions).Label("容器").
						Disabled(slimParamsLocked).
						Style(s.Width(160)).
						OnChange(a.InvalidateSlimPlan)
				})

				ui.Button(func() string {
					if a.SlimRunning.Get() {
						return "取消分析"
					}
					return "分析画面与体积"
				}).
					Disabled(func() bool { return !hasVideo() || a.ExportRunning.Get() }).
					Style(
						stylePillButton,
						s.Width(s.Fill), s.Justify(s.Center), s.Padding(8, 12),
						s.When(a.SlimRunning, s.Of(
							s.Hover(s.Background(s.Palette.Danger.Alpha(0.08)), s.BorderColor(s.Palette.Danger.Alpha(0.4)), s.TextColor(s.Palette.Danger)),
							s.Pressed(s.Background(s.Palette.Danger.Alpha(0.15))),
						)),
					).
					OnClick(a.ToggleAnalyzeSlim)

				ui.Show(a.SlimRunning, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
							ui.Text(func() string {
								if scan := a.SlimScan.Get(); scan != nil {
									return slimScanTitle(scan)
								}
								return "分析进度"
							}).Style(styleMutedSmall, s.SingleLine(true))
							ui.Text(func() string {
								return fmt.Sprintf("%d%%", int(math.Round(a.SlimProgress.Get()*100)))
							}).Style(styleMutedSmall, styleTabular)
						})
						ui.ProgressBar(func() float64 { return float64(smoothSlim.Get()) }).Label("分析进度").Style(s.Height(6), s.Radius(3))
					})
				})

				ui.Show(func() bool { return a.SlimAnalysis.Get() != "" }, func() {
					ui.Box().Style(
						styleInfoBox,
						s.When(func() bool {
							if a.SlimRunning.Get() {
								return false
							}
							assessment, ok := a.slimAssessmentTracked()
							return ok && assessment.NeedsConfirm
						}, s.Of(
							s.Background(s.Palette.Warning.Alpha(0.10)),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Warning.Alpha(0.45)),
						)),
					).Children(func() {
						ui.Text(a.SlimAnalysis).Style(s.FontSize(12), styleTabular)
					})
				}, func() {
					ui.Text("抽样比较 SSIM 画质，按导出档位复核后给出建议 CRF 与预计节省体积").Style(styleMutedSmall)
				})
				ui.Show(func() bool { return a.SlimStatus.Get() != "" }, func() {
					ui.Text(a.SlimStatus).Style(styleMutedSmall)
				})

				ui.Show(func() bool {
					if !hasVideo() || a.SlimRunning.Get() || a.ExportRunning.Get() {
						return false
					}
					if a.SlimPlan.Get() == nil {
						return true
					}
					assessment, ok := a.slimAssessmentTracked()
					return ok && assessment.NeedsConfirm
				}, func() {
					ui.Text(func() string {
						if a.SlimPlan.Get() == nil {
							return "需先点击上方“分析画面与体积”完成分析，才能启用瘦身导出。"
						}
						if assessment, ok := a.slimAssessmentTracked(); ok && assessment.NeedsConfirm {
							return assessment.InlineHint
						}
						return ""
					}).Style(
						styleMutedSmall,
						s.When(func() bool {
							assessment, ok := a.slimAssessmentTracked()
							return ok && assessment.NeedsConfirm
						}, s.TextColor(s.Palette.Warning)),
					)
				})

				ui.PrimaryButton("按建议瘦身并另存").
					Tooltip(func() string {
						if !hasVideo() {
							return "请先打开视频"
						}
						if a.SlimRunning.Get() {
							return "正在分析样本，请等待完成"
						}
						if a.ExportRunning.Get() {
							return "正在导出中，请等待完成"
						}
						if a.SlimPlan.Get() == nil {
							return "请先点击“分析画面与体积”"
						}
						if assessment, ok := a.slimAssessmentTracked(); ok && assessment.NeedsConfirm {
							return "当前方案暂不建议瘦身，点击查看预计结果并确认是否继续导出 (Cmd/Ctrl+E)"
						}
						return "按当前建议 CRF 瘦身并另存 (Cmd/Ctrl+E)"
					}).
					Disabled(func() bool { return !a.CanExportSlim() }).
					Style(stylePrimaryCTA, s.Width(s.Fill), s.Justify(s.Center)).
					OnClick(a.RunSlimExport)
			})
		})
	})
}
