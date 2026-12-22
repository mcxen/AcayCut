package editor

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mcxen/AcayCut/internal/media"
)

var (
	speedOptions    = []string{"0.25×", "0.5×", "1×", "1.25×", "1.5×", "2×", "4×"}
	rotationOptions = []string{"保持原方向", "顺时针 90°", "180°", "逆时针 90°"}
	splitOptions    = []string{"按段数等分", "按每段时长", "按时间点"}
	compModeOptions = []string{
		"自动档 · 高画质",
		"自动档 · 均衡",
		"自动档 · 体积优先",
		"手动质量 (CRF)",
		"手动视频码率 (kbps)",
		"目标大小 (MB)",
		"原体积百分比",
	}
	codecOptions       = []string{"H.264", "HEVC / H.265"}
	maxEdgeOptions     = []string{"保持原尺寸", "1920", "1280", "854"}
	maxFPSOptions      = []string{"保持源帧率", "30 fps", "24 fps"}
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
						}).Style(styleMutedSmall)
					})
					ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
						ui.Button("").Label("复制片段").Tooltip("复制片段 (Cmd/Ctrl+D)").
							Disabled(func() bool { return !hasVideo() || len(a.Segments.Get()) >= 100 }).
							Style(styleIconBtn, s.Width(26), s.Height(26)).
							OnClick(a.DuplicateSegment).
							Children(func() { ui.Icon(iconCopy).Style(s.Width(14), s.Height(14)) })

						ui.Button("").Label("上移片段").Tooltip("上移").
							Disabled(func() bool {
								_, idx, ok := a.SelectedSegmentTracked()
								return !ok || idx <= 0
							}).
							Style(styleIconBtn, s.Width(26), s.Height(26)).
							OnClick(func() { a.MoveSelectedSegment(-1) }).
							Children(func() { ui.Icon(iconArrowUp).Style(s.Width(14), s.Height(14)) })

						ui.Button("").Label("下移片段").Tooltip("下移").
							Disabled(func() bool {
								_, idx, ok := a.SelectedSegmentTracked()
								return !ok || idx >= len(a.Segments.Get())-1
							}).
							Style(styleIconBtn, s.Width(26), s.Height(26)).
							OnClick(func() { a.MoveSelectedSegment(1) }).
							Children(func() { ui.Icon(iconArrowDown).Style(s.Width(14), s.Height(14)) })

						ui.Button("").Label("删除片段").Tooltip("删除片段 (Delete)").
							Disabled(func() bool { return len(a.Segments.Get()) <= 1 }).
							Style(styleIconBtn, s.Width(26), s.Height(26)).
							OnClick(a.RemoveSelectedSegment).
							Children(func() { ui.Icon(iconTrash).Style(s.Width(14), s.Height(14)) })
					})
				})

				ui.Show(func() bool { return len(a.Segments.Get()) > 0 }, func() {
					ui.List(a.Segments, func(seg media.ClipSegment) int { return seg.ID }, func(seg media.ClipSegment, row ui.ListRow) {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Box().Style(
								s.Width(3), s.Height(26), s.Radius(999),
								s.Background(s.Palette.Border),
								s.When(row.Selected, s.Background(s.Palette.Accent)),
							)
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
								ui.Text(seg.Name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true))
								ui.Text(fmt.Sprintf("%s – %s", media.FormatShortTime(seg.Start), media.FormatShortTime(seg.End))).
									Style(styleMutedSmall, s.SingleLine(true))
							})
							durText := fmt.Sprintf("%.1f s", seg.OutputDuration())
							if math.Abs(seg.Speed-1) > 1e-6 {
								durText += " · " + speedLabel(seg.Speed)
							}
							ui.Text(durText).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
						})
					}).Select(a.SelectedID).
						RowHeight(42).
						RowStyle(styleSegmentRow).
						Style(s.Width(s.Fill), s.MaxHeight(184), s.MinHeight(0)).
						OnChange(func() { a.SelectSegment(a.SelectedID.Peek()) })
				})
			})

			ui.Column().Style(styleCard, s.Gap(8)).Children(func() {
				ui.Text(func() string {
					seg, _, ok := a.SelectedSegmentTracked()
					if !ok {
						return "起点 / 终点"
					}
					return seg.Name + " · 起点 / 终点"
				}).Style(styleSectionTitle)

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
					ui.Button("").Label("画面裁剪").Tooltip("画面裁剪").
						Disabled(func() bool { return !hasVideo() }).
						Style(stylePillButton, s.Padding(4, 10)).
						OnClick(func() { a.SetMode(ModeCrop) }).
						Children(func() {
							ui.Text(func() string {
								info := a.VideoInfo.Get()
								seg, _, ok := a.SelectedSegmentTracked()
								if info == nil || !ok || seg.Crop.IsFull() {
									return "完整画面"
								}
								w, h := media.EffectiveCropSize(seg.Crop, *info)
								return fmt.Sprintf("%d × %d", w, h)
							}).Style(s.FontSize(12))
							ui.Icon(iconChevronRight).Style(s.Width(12), s.Height(12))
						})
				})

				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("旋转方向").Style(s.FontSize(12))
					ui.Select(a.RotationInput, rotationOptions).Label("旋转方向").
						Disabled(func() bool { return !hasVideo() }).
						Style(s.Width(138)).
						OnChange(a.ApplySegmentSettings)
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
					}).Style(s.FontSize(12), s.Width(76))
					ui.Slider(a.VolumeInput, 0, 2).Label("音量").
						Disabled(func() bool { return !hasVideo() }).
						Style(s.Grow(1)).
						OnChange(a.ApplySegmentSettings)
				})

				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Margin(4, 0, 0, 0)).Children(func() {
					ui.Button("").Label("播放片段").Tooltip("从起点播放当前片段").
						Disabled(func() bool { return !hasVideo() }).
						Style(stylePillButton, s.Grow(1), s.Justify(s.Center)).
						OnClick(a.PlaySegmentFromStart).
						Children(func() {
							ui.Icon(iconPlay).Style(s.Width(12), s.Height(12))
							ui.Text("播放片段").Style(s.NoWrap(true))
						})

					previewActive := func() bool { return a.PreviewResultMode.Get() && a.IsPlaying.Get() }
					ui.Button("").Label("预览结果").Tooltip("按导出顺序连续预览所有保留片段").
						Disabled(func() bool { return !hasVideo() || len(a.EffectiveExportSegmentsTracked()) == 0 }).
						Style(
							stylePillButton,
							s.Grow(1), s.Justify(s.Center),
							s.When(previewActive, stylePillActive),
						).
						OnClick(a.TogglePreviewResult).
						Children(func() {
							ui.Icon(iconEye).Style(s.Width(13), s.Height(13))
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
					ui.Text(a.SplitPreview).Style(styleMutedSmall)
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
			s.Background(colorStageBg), s.Overflow(s.Clip),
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
			ui.Button("").Label(badgeLabel+"减一帧").Tooltip("减一帧").
				Disabled(func() bool { return !hasVideo() }).
				Style(styleIconBtn, s.Width(22), s.Height(24)).
				OnClick(func() { a.NudgeSegmentBoundary(isStart, -1) }).
				Children(func() { ui.Icon(iconChevronLeft).Style(s.Width(13), s.Height(13)) })

			ui.TextInput(inputSig).
				OnSubmit(a.ApplyStartEndInputs).
				Label(badgeLabel+"时间").
				Disabled(func() bool { return !hasVideo() }).
				Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.Padding(3, 5)).
				OnChange(a.ApplyStartEndInputs)

			ui.Button("").Label(badgeLabel+"加一帧").Tooltip("加一帧").
				Disabled(func() bool { return !hasVideo() }).
				Style(styleIconBtn, s.Width(22), s.Height(24)).
				OnClick(func() { a.NudgeSegmentBoundary(isStart, 1) }).
				Children(func() { ui.Icon(iconChevronRight).Style(s.Width(13), s.Height(13)) })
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
		ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(0, 2, 8, 0)).Children(func() {
			ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
				ui.Text("选区比例").Style(styleSectionTitle)
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
					for _, preset := range presets {
						p := preset
						active := func() bool { return a.CropAspectIdx.Get() == p.idx }
						ui.Button(p.label).
							Disabled(func() bool { return !hasVideo() }).
							Style(stylePillButton, s.When(active, stylePillActive)).
							OnClick(func() { a.ApplyAspectPreset(p.idx) })
					}
				})
				ui.Button("").Label("重置选区").Tooltip("重置选区").
					Disabled(func() bool { return !hasVideo() }).
					Style(stylePillButton, s.Width(s.Fill), s.Justify(s.Center)).
					OnClick(a.ResetCrop).
					Children(func() {
						ui.Icon(iconRotate).Style(s.Width(13), s.Height(13))
						ui.Text("重置选区").Style(s.NoWrap(true))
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
					}).Style(s.FontSize(12), s.FontWeight(s.Semibold))
				})
				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("选区").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(func() string {
						info := a.VideoInfo.Get()
						seg, _, ok := a.SelectedSegmentTracked()
						if info == nil || !ok {
							return "—"
						}
						w, h := media.EffectiveCropSize(seg.Crop, *info)
						return fmt.Sprintf("%d × %d", w, h)
					}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
				})
			})

			ui.Column().Style(styleCard, s.Gap(8)).Children(func() {
				ui.Text("方向").Style(styleSectionTitle)
				ui.Row().Style(styleSettingRow).Children(func() {
					ui.Text("旋转方向").Style(s.FontSize(12))
					ui.Select(a.RotationInput, rotationOptions).Label("旋转方向").
						Disabled(func() bool { return !hasVideo() }).
						Style(s.Width(148)).
						OnChange(a.ApplySegmentSettings)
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
	isAuto := func() bool { return isCompAutomatic(a.CompMode.Get()) }

	ui.ScrollView().Style(styleInspectorCol, s.Width(360)).Children(func() {
		ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
			ui.Text("视频压缩").Style(s.FontSize(14), s.FontWeight(s.Semibold))

			ui.Select(a.CompMode, compModeOptions).Label("压缩模式").
				Disabled(func() bool { return !hasVideo() }).
				Style(s.Width(s.Fill)).
				OnChange(a.OnCompressionModeChanged)

			ui.Show(func() bool { return !isAuto() }, func() {
				ui.TextInput(a.CompValue).Label("压缩参数").
					Placeholder("输入数值").
					Disabled(func() bool { return !hasVideo() }).
					Style(s.Width(s.Fill)).
					OnChange(a.UpdateCompressionEstimate)
			})

			ui.Row().Style(styleSettingRow).Children(func() {
				ui.Text("编码").Style(s.FontSize(12))
				ui.Select(a.CompCodec, codecOptions).Label("编码").
					Disabled(func() bool { return !hasVideo() }).
					Style(s.Width(160)).
					OnChange(a.UpdateCompressionEstimate)
			})

			ui.Row().Style(styleSettingRow).Children(func() {
				ui.Text("最长边").Style(s.FontSize(12))
				ui.Select(a.CompMaxEdge, maxEdgeOptions).Label("最长边").
					Disabled(func() bool { return !hasVideo() || isAuto() }).
					Style(s.Width(160)).
					OnChange(a.UpdateCompressionEstimate)
			})

			ui.Row().Style(styleSettingRow).Children(func() {
				ui.Text("帧率上限").Style(s.FontSize(12))
				ui.Select(a.CompMaxFPS, maxFPSOptions).Label("帧率上限").
					Disabled(func() bool { return !hasVideo() || isAuto() }).
					Style(s.Width(160)).
					OnChange(a.UpdateCompressionEstimate)
			})

			ui.Row().Style(styleSettingRow).Children(func() {
				ui.Text("AAC 音频").Style(s.FontSize(12))
				ui.Select(a.CompAudioRate, audioRateOptions).Label("音频码率").
					Disabled(func() bool { return !hasVideo() || isAuto() || !a.CompKeepAudio.Get() }).
					Style(s.Width(160)).
					OnChange(a.UpdateCompressionEstimate)
			})

			ui.Row().Style(styleSettingRow).Children(func() {
				ui.Text("容器").Style(s.FontSize(12))
				ui.Select(a.CompFormat, containerOptions).Label("容器").
					Disabled(func() bool { return !hasVideo() }).
					Style(s.Width(160)).
					OnChange(a.UpdateCompressionEstimate)
			})

			ui.Row().Style(styleSettingRow).Children(func() {
				ui.Text("保留声音").Style(s.FontSize(12))
				ui.Switch(a.CompKeepAudio, "").Label("保留声音").
					Disabled(func() bool { return !hasVideo() }).
					OnChange(a.UpdateCompressionEstimate)
			})

			ui.Show(func() bool { return a.CompEstimate.Get() != "" }, func() {
				ui.Divider()
				ui.Text(a.CompEstimate).Style(s.FontSize(12))
			})
			ui.Show(func() bool { return a.CompWarning.Get() != "" }, func() {
				ui.Box().Style(
					s.Width(s.Fill),
					s.Padding(8, 10),
					s.Radius(8),
					s.Background(s.Palette.Warning.Alpha(0.12)),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Warning.Alpha(0.35)),
				).Children(func() {
					ui.Text(a.CompWarning).Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
				})
			})
			ui.Show(func() bool { return a.CompStatus.Get() != "" }, func() {
				ui.Text(a.CompStatus).Style(styleMutedSmall)
			})

			ui.PrimaryButton("压缩并另存").
				Disabled(func() bool { return !hasVideo() || a.ExportRunning.Get() }).
				Style(stylePrimaryCTA, s.Width(s.Fill), s.Justify(s.Center)).
				OnClick(a.RunCompression)
		})
	})
}

func (a *AppState) renderSlimInspector() {
	hasVideo := func() bool { return a.VideoInfo.Get() != nil }

	ui.ScrollView().Style(styleInspectorCol, s.Width(360)).Children(func() {
		ui.Column().Style(styleCard, s.Gap(10)).Children(func() {
			ui.Text("智能瘦身").Style(s.FontSize(14), s.FontWeight(s.Semibold))

			ui.Row().Style(styleSettingRow).Children(func() {
				ui.Text("画质目标").Style(s.FontSize(12))
				ui.Select(a.SlimProfile, slimProfileOptions).Label("画质目标").
					Disabled(func() bool { return !hasVideo() }).
					Style(s.Width(160)).
					OnChange(a.InvalidateSlimPlan)
			})

			ui.Row().Style(styleSettingRow).Children(func() {
				ui.Text("编码").Style(s.FontSize(12))
				ui.Select(a.SlimCodec, codecOptions).Label("编码").
					Disabled(func() bool { return !hasVideo() }).
					Style(s.Width(160)).
					OnChange(a.InvalidateSlimPlan)
			})

			ui.Row().Style(styleSettingRow).Children(func() {
				ui.Text("容器").Style(s.FontSize(12))
				ui.Select(a.SlimFormat, slimFormatOptions).Label("容器").
					Disabled(func() bool { return !hasVideo() }).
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
				Style(stylePillButton, s.Width(s.Fill), s.Justify(s.Center), s.Padding(8, 12)).
				OnClick(a.ToggleAnalyzeSlim)

			ui.Show(a.SlimRunning, func() {
				ui.ProgressBar(a.SlimProgress).Label("分析进度").Style(s.Height(6), s.Radius(3))
			})

			ui.Show(func() bool { return a.SlimAnalysis.Get() != "" }, func() {
				ui.Divider()
				ui.Text(a.SlimAnalysis).Style(s.FontSize(12))
			})
			ui.Show(func() bool { return a.SlimStatus.Get() != "" }, func() {
				ui.Text(a.SlimStatus).Style(styleMutedSmall)
			})

			ui.PrimaryButton("按建议瘦身并另存").
				Disabled(func() bool { return !a.CanExportSlim() }).
				Style(stylePrimaryCTA, s.Width(s.Fill), s.Justify(s.Center)).
				OnClick(a.RunSlimExport)
		})
	})
}
