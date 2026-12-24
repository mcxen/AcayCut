package editor

import (
	"fmt"
	"math"
	"sort"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	kkubai "github.com/mcxen/AcayCut/internal/kubaiicon/kubai"
	"github.com/mcxen/AcayCut/internal/media"
)

func (a *AppState) renderSlimPreviewPane() {
	c := ui.Current()
	vibrant := c.Vibrancy()
	var stageEl ui.Element
	var timelineEl ui.Element

	imageRectOf := func(bounds ui.Rect, rot int) ui.Rect {
		info := a.VideoInfo.Peek()
		if info == nil || info.Width <= 0 || info.Height <= 0 || bounds.W <= 24 || bounds.H <= 24 {
			return ui.Rect{}
		}
		return previewImageRect(bounds, 12, *info, rot)
	}

	ui.Effect(func() {
		a.SlimRunning.Get()
		a.SlimScan.Get()
		a.SlimScanFrame.Get()
		a.VideoInfo.Get()
		a.Segments.Get()
		a.SelectedID.Get()
		a.CropVersion.Get()
		a.CropAspectIdx.Get()
		if stageEl.Valid() {
			stageEl.Size().Get()
		}
		stageEl.Repaint()
	})

	videoPose := ui.Transforms(func() []s.Transform {
		seg, _, ok := a.SelectedSegmentTracked()
		if !ok {
			return nil
		}
		var sz ui.Size
		if stageEl.Valid() {
			sz = stageEl.Size().Get()
		}
		return previewVideoTransforms(sz, 12, a.VideoInfo.Get(), seg.Rotation, seg.Mirror)
	})

	ui.Effect(func() {
		a.SlimRunning.Get()
		a.SlimScan.Get()
		a.SlimPlan.Get()
		a.Filmstrip.Get()
		a.VideoInfo.Get()
		timelineEl.Repaint()
	})

	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
		ui.Box().Ref(&stageEl).Style(
			styleStage,
			s.When(vibrant.Get, s.Background(s.Transparent)),
			s.Padding(12),
		).
			Draw(func(p *ui.Painter, r ui.Rect) {
				tileColor := colorCheckerB
				if vibrant.Peek() {
					tileColor = colorCheckerVibrant
				} else {
					p.Fill(r, colorCheckerA, 0)
				}
				const cell = float32(14)
				for y := r.Y; y < r.Y+r.H; y += cell {
					row := int((y - r.Y) / cell)
					for x := r.X; x < r.X+r.W; x += cell {
						col := int((x - r.X) / cell)
						if (row+col)%2 == 1 {
							cw := min(cell, r.X+r.W-x)
							ch := min(cell, r.Y+r.H-y)
							p.Fill(ui.Rect{X: x, Y: y, W: cw, H: ch}, tileColor, 0)
						}
					}
				}
			}).
			DrawOver(func(p *ui.Painter, r ui.Rect) {
				info := a.VideoInfo.Peek()
				if info == nil {
					return
				}
				running := a.SlimRunning.Peek()
				rot := 0
				if seg, _, ok := a.SelectedSegment(); ok {
					rot = seg.Rotation
					drawReadonlyCropOverlay(p, r, 12, *info, seg, a.CropAspectIdx.Peek(), !running)
				}
				if !running {
					return
				}
				img := imageRectOf(r, rot)
				if img.W <= 0 || img.H <= 0 {
					return
				}
				scan := a.SlimScan.Peek()
				reduceMotion := p.ReduceMotion()

				accent := s.Palette.Accent
				if reduceMotion {
					// Calm static highlight for users who prefer reduced motion.
					p.Fill(img, accent.Alpha(0.07), 0)
					p.Border(img, accent.Alpha(0.85), 2, 2)
				} else {
					// Smooth oscillating optical scanline over the live sampled video frame.
					sec := float64(p.Now().UnixNano()) / 1e9
					// 1.6s period smooth sine ping-pong from 0..1.
					norm := 0.5 - 0.5*math.Cos(sec*math.Pi/0.8)
					scanY := img.Y + float32(norm)*img.H
					movingDown := math.Sin(sec*math.Pi/0.8) >= 0

					bandH := float32(math.Min(56, float64(img.H)*0.22))
					if movingDown {
						by := float32(math.Max(float64(img.Y), float64(scanY-bandH)))
						bh := scanY - by
						if bh > 1 {
							p.FillGradient(ui.Rect{X: img.X, Y: by, W: img.W, H: bh}, ui.LinearGradient{
								From:  accent.Alpha(0.0),
								To:    accent.Alpha(0.28),
								Angle: 180,
							}, 0)
						}
					} else {
						bh := float32(math.Min(float64(bandH), float64(img.Y+img.H-scanY)))
						if bh > 1 {
							p.FillGradient(ui.Rect{X: img.X, Y: scanY, W: img.W, H: bh}, ui.LinearGradient{
								From:  accent.Alpha(0.28),
								To:    accent.Alpha(0.0),
								Angle: 180,
							}, 0)
						}
					}

					// Crisp scanline + bright center core.
					p.Line(img.X, scanY, img.X+img.W, scanY, 2.5, accent.Alpha(0.95))
					p.Line(img.X, scanY, img.X+img.W, scanY, 1.0, s.RGBA(255, 255, 255, 0.80))

					// Subtle frame border highlight.
					p.Border(img, accent.Alpha(0.45), 1.5, 2)
					p.AnimationFrameRate(60)
				}

				// Corner viewfinder brackets.
				const cornerLen = float32(16)
				const cornerW = float32(2.5)
				cornerCol := accent
				// Top-left
				p.Line(img.X+2, img.Y+2, img.X+2+cornerLen, img.Y+2, cornerW, cornerCol)
				p.Line(img.X+2, img.Y+2, img.X+2, img.Y+2+cornerLen, cornerW, cornerCol)
				// Top-right
				p.Line(img.X+img.W-2-cornerLen, img.Y+2, img.X+img.W-2, img.Y+2, cornerW, cornerCol)
				p.Line(img.X+img.W-2, img.Y+2, img.X+img.W-2, img.Y+2+cornerLen, cornerW, cornerCol)
				// Bottom-left
				p.Line(img.X+2, img.Y+img.H-2, img.X+2+cornerLen, img.Y+img.H-2, cornerW, cornerCol)
				p.Line(img.X+2, img.Y+img.H-2-cornerLen, img.X+2, img.Y+img.H-2, cornerW, cornerCol)
				// Bottom-right
				p.Line(img.X+img.W-2-cornerLen, img.Y+img.H-2, img.X+img.W-2, img.Y+img.H-2, cornerW, cornerCol)
				p.Line(img.X+img.W-2, img.Y+img.H-2-cornerLen, img.X+img.W-2, img.Y+img.H-2, cornerW, cornerCol)

				// Top-left live telemetry pill (clamped so it never overlaps the CRF strip on narrow windows).
				hudRight := r.X + 12
				hudText := formatSlimScanHUD(scan, r.W < 480)
				if hudText != "" {
					maxHUDW := float32(math.Max(80, float64(r.W-24)))
					tl := p.ShapeText(hudText, s.Of(s.FontSize(11), s.FontWeight(s.Semibold), styleTabular), 0)
					pw := tl.Width + 24
					if pw > maxHUDW {
						pw = maxHUDW
					}
					ph := tl.Height + 10
					px := r.X + 12
					py := r.Y + 12
					pillRect := ui.Rect{X: px, Y: py, W: pw, H: ph}
					p.Fill(pillRect, colorStagePill, 999)
					p.Clip(pillRect, 999, func() {
						p.Fill(ui.Rect{X: px + 8, Y: py + (ph-7)/2, W: 7, H: 7}, accent, 999)
						p.Text(tl, px+19, py+5, s.RGB(255, 255, 255))
					})
					hudRight = px + pw
				}

				// Top-right synchronized CRF tier strip (placed only in remaining horizontal room).
				if scan != nil && (scan.CurrentCRF > 0 || len(scan.PassedCRFs) > 0 || len(scan.FailedCRFs) > 0) {
					drawCRFLadderOverlay(p, r, hudRight, scan)
				}
			}).
			Children(func() {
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
					ui.Show(func() bool {
						return a.SlimScanFrame.Get() == nil && a.FallbackFrame.Get() == nil
					}, func() {
						ui.Column().Style(
							s.Width(s.Fill), s.Height(s.Fill),
							s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
						).Children(func() {
							ui.Text("正在加载画面预览…").Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.55)))
						})
					}, func() {
						ui.Image(func() ui.ImageSource {
							if a.SlimRunning.Get() {
								if sf := a.SlimScanFrame.Get(); sf != nil {
									return sf
								}
							}
							return a.FallbackFrame.Get()
						}).Fit(ui.Contain).Label("智能瘦身预览画面").Style(s.Width(s.Fill), s.Height(s.Fill), videoPose)
					})

					ui.Show(func() bool { return !a.SlimRunning.Get() }, func() {
						ui.Row().PassThrough(true).Style(
							s.Position(s.Absolute), s.Top(12), s.Left(12),
							s.Padding(5, 11), s.Radius(999),
							s.Background(colorStagePill),
							s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.18)),
						).Children(func() {
							ui.Text(func() string {
								seg, _, ok := a.SelectedSegmentTracked()
								if !ok {
									return ""
								}
								return FormatPreviewStatusSummary(seg, a.VideoInfo.Get(), HasRotationMismatch(a.Segments.Get()))
							}).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(s.RGB(255, 255, 255)), s.SingleLine(true), styleTabular)
						})
					})
				})
			})

		// Bottom frosted bar: Sample Scan Timeline (during & after analysis) + Source Technical Summary.
		ui.Show(func() bool { return a.VideoInfo.Get() != nil }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Padding(4, 14, 2, 14), s.NoShrink(true)).Children(func() {
				ui.Column().
					Style(
						s.Width(s.Fill), s.Padding(8, 12), s.Gap(6),
						s.Radius(14),
						s.Background(s.Transparent),
					).
					Material(glass.Glass{Style: glass.Regular, Clarity: 0.25}).
					Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(func() string {
						if a.SlimRunning.Get() {
							if scan := a.SlimScan.Get(); scan != nil {
								return slimScanTitle(scan)
							}
							return "正在分析样本区间"
						}
						if plan := a.SlimPlan.Get(); plan != nil {
							if plan.MinimumSSIM > 0 {
								return fmt.Sprintf("样本复核完成 · 建议 CRF %d", plan.CRF)
							}
							return "样本未达到所选保真标准"
						}
						return "源文件参数"
					}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true), s.NoShrink(true))

					ui.Text(func() string {
						if info := a.VideoInfo.Get(); info != nil {
							return media.FormatSourceInfo(*info)
						}
						return ""
					}).Tooltip(a.InputPath).Style(styleMutedSmall, s.SingleLine(true), s.MinWidth(0), styleTabular)
				})

				ui.Show(func() bool { return a.SlimScan.Get() != nil }, func() {
					ui.Box().Ref(&timelineEl).
						Label("瘦身采样时间轴").
						Style(s.Width(s.Fill), s.Height(42)).
						Draw(func(p *ui.Painter, r ui.Rect) {
							info := a.VideoInfo.Peek()
							scan := a.SlimScan.Peek()
							if info == nil || info.Duration <= 0 || scan == nil {
								return
							}
							track := ui.Rect{X: r.X, Y: r.Y + 4, W: r.W, H: r.H - 8}
							if track.W < 20 || track.H < 12 {
								return
							}

							p.Fill(track, s.Hex("#1E222A"), 7)
							frames := a.Filmstrip.Peek()
							p.Clip(track, 7, func() {
								if len(frames) > 0 {
									tileW := track.W / float32(len(frames))
									for i, f := range frames {
										if f.Bmp == nil {
											continue
										}
										p.Image(f.Bmp, ui.Rect{
											X: track.X + float32(i)*tileW,
											Y: track.Y,
											W: tileW + 1,
											H: track.H,
										}, ui.Cover)
									}
								}
								p.Fill(track, s.RGBA(12, 16, 24, 0.45), 0)

								// Draw each sampled interval on the timeline.
								reduceMotion := p.ReduceMotion()
								pulse := float32(1.0)
								if !reduceMotion && a.SlimRunning.Peek() {
									sec := float64(p.Now().UnixNano()) / 1e9
									pulse = float32(0.72 + 0.28*math.Sin(sec*math.Pi*3.0))
									p.AnimationFrameRate(30)
								}

								for _, sample := range scan.Samples {
									x0 := track.X + float32(sample.Start/info.Duration)*track.W
									sw := float32(sample.Duration/info.Duration) * track.W
									if sw < 18 {
										sw = 18
									}
									if x0+sw > track.X+track.W-2 {
										x0 = track.X + track.W - 2 - sw
									}
									if x0 < track.X+2 {
										x0 = track.X + 2
									}
									sr := ui.Rect{X: x0, Y: track.Y + 3, W: sw, H: track.H - 6}
									isActive := a.SlimRunning.Peek() && (sample.Index == scan.ActiveSampleIdx || sample.Status == media.SlimSampleScanning || sample.Status == media.SlimSampleExtracting)

									switch {
									case isActive:
										p.Fill(sr, s.Palette.Accent.Alpha(0.35*pulse+0.15), 5)
										p.Border(sr, s.Palette.Accent, 2, 5)
									case sample.Status == media.SlimSamplePassed:
										p.Fill(sr, s.Palette.Success.Alpha(0.32), 5)
										p.Border(sr, s.Palette.Success.Alpha(0.92), 1.5, 5)
										drawMiniCheckmark(p, sr, s.RGB(255, 255, 255))
									case sample.Status == media.SlimSampleFailed:
										p.Fill(sr, s.Palette.Danger.Alpha(0.32), 5)
										p.Border(sr, s.Palette.Danger.Alpha(0.92), 1.5, 5)
										drawMiniCross(p, sr, s.RGB(255, 255, 255))
									default:
										p.Fill(sr, s.RGBA(255, 255, 255, 0.12), 5)
										p.Border(sr, s.RGBA(255, 255, 255, 0.45), 1, 5)
									}
								}
							})

							p.Border(track, s.Palette.Border, 1, 7)

							// Active sample pointer needle on top edge.
							if a.SlimRunning.Peek() && scan.ActiveSampleIdx >= 0 && scan.ActiveSampleIdx < len(scan.Samples) {
								active := scan.Samples[scan.ActiveSampleIdx]
								ax := track.X + float32((active.Start+active.Duration*0.5)/info.Duration)*track.W
								ax = float32(clampF(float64(ax), float64(track.X+6), float64(track.X+track.W-6)))
								var tri ui.Path
								tri.MoveTo(ax-4.5, track.Y-4).LineTo(ax+4.5, track.Y-4).LineTo(ax, track.Y+2).Close()
								p.FillPath(&tri, s.Palette.Accent)
							}
						})

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(func() string {
							scan := a.SlimScan.Get()
							if scan == nil {
								return ""
							}
							passed := 0
							failed := 0
							for _, sm := range scan.Samples {
								if sm.Status == media.SlimSamplePassed {
									passed++
								} else if sm.Status == media.SlimSampleFailed {
									failed++
								}
							}
							if !a.SlimRunning.Get() {
								if failed > 0 && passed < len(scan.Samples) {
									return fmt.Sprintf("共 %d 段样本 · 通过 %d 段 · 未达标 %d 段", len(scan.Samples), passed, failed)
								}
								return fmt.Sprintf("共 %d 段样本 · 通过 %d 段 · 绿色打勾表示达到 SSIM 阈值", len(scan.Samples), passed)
							}
							if scan.Phase == "extracting" {
								return fmt.Sprintf("共 %d 段代表样本 · 正在提取参考帧", len(scan.Samples))
							}
							status := fmt.Sprintf("共 %d 段样本 · 已通过 %d", len(scan.Samples), passed)
							if failed > 0 {
								status += fmt.Sprintf(" · 未达标 %d", failed)
							}
							if scan.BestCRF > 0 {
								if scan.BestSavingPct >= 0.1 {
									status += fmt.Sprintf(" · 当前最优 CRF %d（节省 %.1f%%）", scan.BestCRF, scan.BestSavingPct)
								} else {
									status += fmt.Sprintf(" · 当前候选 CRF %d", scan.BestCRF)
								}
							}
							return status
						}).Style(styleMutedSmall, s.SingleLine(true), styleTabular)

						ui.Text(func() string {
							info := a.VideoInfo.Get()
							if info == nil {
								return ""
							}
							return "0:00 – " + media.FormatRulerTime(info.Duration)
						}).Style(styleMutedSmall, s.NoWrap(true), styleTabular)
					})
				})
			})
			})
		})
	})
}

func slimScanTitle(scan *media.SlimScanEvent) string {
	switch scan.Phase {
	case "extracting":
		return "正在提取参考样本"
	case "refining":
		return fmt.Sprintf("细化区间采样 · CRF %d", scan.CurrentCRF)
	case "verifying":
		return fmt.Sprintf("按导出档位复核 · CRF %d", scan.CurrentCRF)
	case "done":
		if scan.BestCRF > 0 {
			return fmt.Sprintf("样本复核完成 · CRF %d", scan.BestCRF)
		}
		return "样本分析完成"
	default:
		if scan.CurrentCRF > 0 {
			return fmt.Sprintf("正在采样评估 · CRF %d", scan.CurrentCRF)
		}
		return "正在分析样本区间"
	}
}

func formatSlimScanHUD(scan *media.SlimScanEvent, compact bool) string {
	if scan == nil {
		return "准备扫描样本…"
	}
	total := len(scan.Samples)
	samplePart := ""
	if scan.ActiveSampleIdx >= 0 && scan.ActiveSampleIdx < total {
		if compact {
			samplePart = fmt.Sprintf("样本 %d/%d", scan.ActiveSampleIdx+1, total)
		} else {
			samplePart = fmt.Sprintf("样本 %d/%d (%s)", scan.ActiveSampleIdx+1, total, media.FormatShortTime(scan.ActiveTimestamp))
		}
	}
	var prefix string
	switch scan.Phase {
	case "extracting":
		prefix = "提取参考"
	case "refining":
		prefix = fmt.Sprintf("细化 CRF %d", scan.CurrentCRF)
	case "verifying":
		prefix = fmt.Sprintf("导出复核 CRF %d", scan.CurrentCRF)
	default:
		if scan.CurrentCRF > 0 {
			prefix = fmt.Sprintf("扫描 CRF %d", scan.CurrentCRF)
		} else {
			prefix = "扫描中"
		}
	}
	out := prefix
	if samplePart != "" {
		out += " · " + samplePart
	}
	if scan.LatestSSIM > 0 && scan.Phase != "extracting" {
		out += fmt.Sprintf(" · SSIM %.4f", scan.LatestSSIM)
	}
	return out
}

func drawCRFLadderOverlay(p *ui.Painter, stageRect ui.Rect, hudRight float32, scan *media.SlimScanEvent) {
	ladderMap := map[int]bool{18: true, 22: true, 26: true, 30: true, 34: true, 38: true}
	if scan.CurrentCRF > 0 {
		ladderMap[scan.CurrentCRF] = true
	}
	for _, c := range scan.PassedCRFs {
		ladderMap[c] = true
	}
	for _, c := range scan.FailedCRFs {
		ladderMap[c] = true
	}
	tiers := make([]int, 0, len(ladderMap))
	for c := range ladderMap {
		tiers = append(tiers, c)
	}
	sort.Ints(tiers)

	passed := map[int]bool{}
	for _, c := range scan.PassedCRFs {
		passed[c] = true
	}
	failed := map[int]bool{}
	for _, c := range scan.FailedCRFs {
		failed[c] = true
	}

	const pillW = float32(28)
	const pillH = float32(20)
	const gap = float32(4)
	label := p.ShapeText("CRF", s.Of(s.FontSize(10), s.FontWeight(s.Semibold)), 0)
	totalW := label.Width + 10 + float32(len(tiers))*(pillW+gap) - gap + 14
	availW := (stageRect.X + stageRect.W - 12) - (hudRight + 10)
	if totalW > availW {
		// Narrow stage: only show compact active CRF pill if it fits without touching the HUD.
		if scan.CurrentCRF <= 0 {
			return
		}
		tl := p.ShapeText(fmt.Sprintf("CRF %d", scan.CurrentCRF), s.Of(s.FontSize(11), s.FontWeight(s.Semibold), styleTabular), 0)
		bw := tl.Width + 16
		bh := tl.Height + 8
		if bw > availW {
			return
		}
		p.Fill(ui.Rect{X: stageRect.X + stageRect.W - bw - 12, Y: stageRect.Y + 12, W: bw, H: bh}, s.Palette.Accent, 999)
		p.Text(tl, stageRect.X+stageRect.W-bw-4, stageRect.Y+16, s.RGB(255, 255, 255))
		return
	}

	px := stageRect.X + stageRect.W - totalW - 12
	py := stageRect.Y + 12
	ph := float32(28)
	p.Fill(ui.Rect{X: px, Y: py, W: totalW, H: ph}, colorStagePill, 999)
	p.Text(label, px+9, py+(ph-label.Height)/2, s.RGBA(255, 255, 255, 0.72))

	cx := px + label.Width + 15
	cy := py + (ph-pillH)/2
	for _, cVal := range tiers {
		pr := ui.Rect{X: cx, Y: cy, W: pillW, H: pillH}
		txtCol := s.RGBA(255, 255, 255, 0.65)
		switch {
		case cVal == scan.CurrentCRF:
			p.Fill(pr, s.Palette.Accent, 999)
			txtCol = s.RGB(255, 255, 255)
		case passed[cVal]:
			p.Fill(pr, s.Palette.Success.Alpha(0.32), 999)
			p.Border(pr, s.Palette.Success.Alpha(0.85), 1, 999)
			txtCol = s.RGB(255, 255, 255)
		case failed[cVal]:
			p.Fill(pr, s.RGBA(255, 255, 255, 0.06), 999)
			txtCol = s.RGBA(255, 255, 255, 0.34)
		default:
			p.Fill(pr, s.RGBA(255, 255, 255, 0.08), 999)
		}
		tl := p.ShapeText(fmt.Sprintf("%d", cVal), s.Of(s.FontSize(10), s.FontWeight(s.Semibold), styleTabular), 0)
		p.Text(tl, pr.X+(pr.W-tl.Width)/2, pr.Y+(pr.H-tl.Height)/2, txtCol)
		cx += pillW + gap
	}
}

func drawMiniCheckmark(p *ui.Painter, r ui.Rect, col s.Color) {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	sz := float32(math.Min(5.0, float64(min(r.W, r.H))*0.28))
	var path ui.Path
	path.MoveTo(cx-sz, cy).LineTo(cx-sz*0.25, cy+sz*0.75).LineTo(cx+sz*1.05, cy-sz*0.75)
	p.StrokePath(&path, 1.8, col)
}

func drawMiniCross(p *ui.Painter, r ui.Rect, col s.Color) {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	sz := float32(math.Min(4.0, float64(min(r.W, r.H))*0.24))
	p.Line(cx-sz, cy-sz, cx+sz, cy+sz, 1.6, col)
	p.Line(cx+sz, cy-sz, cx-sz, cy+sz, 1.6, col)
}
