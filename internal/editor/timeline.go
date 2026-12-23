package editor

import (
	"fmt"
	"math"
	"sort"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	kline "github.com/mcxen/AcayCut/internal/kubaiicon/line"
	"github.com/mcxen/AcayCut/internal/media"
)

type timelineDragKind int

const (
	tlDragNone timelineDragKind = iota
	tlDragSeek
	tlDragStart
	tlDragEnd
)

func (a *AppState) renderTimelineCard() {
	hasVideo := func() bool { return a.VideoInfo.Get() != nil }

	var canvasEl ui.Element
	cursorSig := ui.NewSignal(s.CursorDefault)
	hoverTip := ui.NewSignal("")

	var (
		dragKind   timelineDragKind
		dragSegID  int
		dragActive bool
		dragX      float32
		dragTime   float64
		dragLabel  string
		snappedKF  float64
		hasSnapKF  bool
	)

	visibleWindow := func(duration float64) (winStart, winDur float64) {
		if duration <= 0 {
			return 0, 1
		}
		zoom := clampF(a.TimelineZoom.Peek(), 1, 10)
		winDur = duration / zoom
		maxStart := math.Max(0, duration-winDur)
		winStart = clampF(a.TimelineScroll.Peek(), 0, 1) * maxStart
		return winStart, winDur
	}

	trackRectOf := func(bounds ui.Rect) ui.Rect {
		return ui.Rect{
			X: bounds.X + 8,
			Y: bounds.Y + 24,
			W: float32(math.Max(1, float64(bounds.W-16))),
			H: float32(math.Max(32, float64(bounds.H-30))),
		}
	}

	timeToX := func(t float64, track ui.Rect, winStart, winDur float64) float32 {
		return track.X + float32((t-winStart)/math.Max(0.001, winDur))*track.W
	}

	xToTime := func(x float32, track ui.Rect, duration, winStart, winDur float64) float64 {
		frac := float64(x-track.X) / math.Max(1, float64(track.W))
		return clampF(winStart+frac*winDur, 0, duration)
	}

	ui.Effect(func() {
		a.Mode.Get()
		a.VideoInfo.Get()
		a.Segments.Get()
		a.SelectedID.Get()
		a.InvertSelection.Get()
		a.Playhead.Get()
		a.Filmstrip.Get()
		a.Waveform.Get()
		a.Keyframes.Get()
		a.TimelineZoom.Get()
		a.TimelineScroll.Get()
		canvasEl.Repaint()
	})

	ui.Column().Style(styleCard, s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(func() bool { return a.Mode.Get() == ModeEdit }, func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					addSegHovered := ui.NewSignal(false)
					ui.Button("").Label("新增片段").Tooltip("新增片段").
						Disabled(func() bool { return !hasVideo() || len(a.Segments.Get()) >= 100 }).
						Style(stylePillButton).
						OnHover(addSegHovered.Set).
						OnClick(a.AddSegment).
						Children(func() {
							kubaiLine(kline.Plus(), 13, withLineHovered(addSegHovered))
							ui.Text("新增片段").Style(s.NoWrap(true))
						})

					splitHovered := ui.NewSignal(false)
					canSplit := func() bool {
						if !hasVideo() || len(a.Segments.Get()) >= 100 {
							return false
						}
						seg, _, ok := a.SelectedSegmentTracked()
						if !ok {
							return false
						}
						ph := a.Playhead.Get()
						return ph > seg.Start+0.04 && ph < seg.End-0.04
					}
					ui.Button("").Label("在此分割").
						Tooltip(func() string {
							if !canSplit() && hasVideo() {
								return "请将播放头移动到当前片段的起点与终点之间再分割 (S / B)"
							}
							return "在此分割 (S / B)"
						}).
						Disabled(func() bool { return !canSplit() }).
						Style(stylePillButton).
						OnHover(splitHovered.Set).
						OnClick(a.SplitAtPlayhead).
						Children(func() {
							kubaiLine(kline.Scissors(), 13, withLineHovered(splitHovered))
							ui.Text("在此分割").Style(s.NoWrap(true))
						})

					canSetStart := func() bool {
						if !hasVideo() {
							return false
						}
						seg, _, ok := a.SelectedSegmentTracked()
						if !ok {
							return false
						}
						ph := a.Playhead.Get()
						return ph < seg.End-0.04 && math.Abs(ph-seg.Start) >= 1e-4
					}
					ui.Button("设为起点").Tooltip("将播放头位置设为当前片段起点 (I)").
						Disabled(func() bool { return !canSetStart() }).
						Style(stylePillButton).
						OnClick(a.SetSegmentStartAtPlayhead)

					canSetEnd := func() bool {
						if !hasVideo() {
							return false
						}
						seg, _, ok := a.SelectedSegmentTracked()
						if !ok {
							return false
						}
						ph := a.Playhead.Get()
						return ph > seg.Start+0.04 && math.Abs(ph-seg.End) >= 1e-4
					}
					ui.Button("设为终点").Tooltip("将播放头位置设为当前片段终点 (O)").
						Disabled(func() bool { return !canSetEnd() }).
						Style(stylePillButton).
						OnClick(a.SetSegmentEndAtPlayhead)
				})
			}, func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(func() string {
						seg, _, ok := a.SelectedSegmentTracked()
						if !ok {
							return "时间轴"
						}
						return fmt.Sprintf("当前裁剪：%s · %s – %s", seg.Name, media.FormatShortTime(seg.Start), media.FormatShortTime(seg.End))
					}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true), styleTabular)
					ui.Text("点击片段切换，拖动指针预览帧").Style(styleMutedSmall, s.SingleLine(true), s.MinWidth(0))
				})
			})

			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				zoomOutHovered := ui.NewSignal(false)
				ui.Button("").Label("缩小时间轴").Tooltip("缩小时间轴").
					Disabled(func() bool { return !hasVideo() || a.TimelineZoom.Get() <= 1.001 }).
					Style(styleIconBtn, s.Width(26), s.Height(26)).
					OnHover(zoomOutHovered.Set).
					OnClick(func() {
						a.TimelineZoom.Set(clampF(a.TimelineZoom.Peek()/1.5, 1, 10))
					}).Children(func() {
					kubaiLine(kline.ZoomOut(), 14, withLineHovered(zoomOutHovered))
				})

				ui.Slider(a.TimelineZoom, 1, 10).Label("时间轴缩放").
					Disabled(func() bool { return !hasVideo() }).
					Style(s.Width(96))

				zoomInHovered := ui.NewSignal(false)
				ui.Button("").Label("放大时间轴").Tooltip("放大时间轴").
					Disabled(func() bool { return !hasVideo() || a.TimelineZoom.Get() >= 9.999 }).
					Style(styleIconBtn, s.Width(26), s.Height(26)).
					OnHover(zoomInHovered.Set).
					OnClick(func() {
						a.TimelineZoom.Set(clampF(a.TimelineZoom.Peek()*1.5, 1, 10))
					}).Children(func() {
					kubaiLine(kline.ZoomIn(), 14, withLineHovered(zoomInHovered))
				})

				ui.Text(func() string {
					return fmt.Sprintf("%.1f×", a.TimelineZoom.Get())
				}).Style(styleMutedSmall, s.Width(32), s.TextAlign(s.End), styleTabular)
			})
		})

		ui.Box().Ref(&canvasEl).
			Tooltip(hoverTip).
			TooltipFollowsPointer(s.Horizontal).
			Style(s.Width(s.Fill), s.Height(98), s.Cursor(cursorSig)).
			OnHover(func(in bool) {
				if !in {
					hoverTip.Set("")
				}
			}).
			OnScroll(func(ev ui.ScrollEvent) bool {
				info := a.VideoInfo.Peek()
				if info == nil {
					return false
				}
				dx, dy := ev.Distance()
				if ev.Mods&ui.Cmd != 0 || ev.Mods&ui.Ctrl != 0 {
					factor := 1.0 - float64(dy)*0.004
					a.TimelineZoom.Set(clampF(a.TimelineZoom.Peek()*factor, 1, 10))
					return true
				}
				zoom := a.TimelineZoom.Peek()
				if zoom <= 1.001 {
					return false
				}
				delta := dx
				if delta == 0 {
					delta = dy
				}
				step := float64(delta) / 600.0 / zoom
				a.TimelineScroll.Set(clampF(a.TimelineScroll.Peek()+step, 0, 1))
				return true
			}).
			OnPointerMove(func(x, y float32) {
				info := a.VideoInfo.Peek()
				if info == nil {
					cursorSig.Set(s.CursorDefault)
					hoverTip.Set("")
					return
				}
				b := canvasEl.Bounds()
				track := trackRectOf(ui.Rect{W: b.W, H: b.H})
				if y < track.Y-4 || y > track.Y+track.H+4 {
					cursorSig.Set(s.CursorDefault)
					hoverTip.Set("")
					return
				}
				winStart, winDur := visibleWindow(info.Duration)
				segs := a.Segments.Peek()
				selID := a.SelectedID.Peek()
				if !dragActive {
					var hoveredSeg *media.ClipSegment
					for i := range segs {
						sx := timeToX(segs[i].Start, track, winStart, winDur)
						ex := timeToX(segs[i].End, track, winStart, winDur)
						if x >= sx && x <= ex {
							if hoveredSeg == nil || segs[i].ID == selID {
								hoveredSeg = &segs[i]
							}
						}
					}
					if hoveredSeg != nil {
						hoverTip.Set(FormatSegmentTooltip(*hoveredSeg, info, HasRotationMismatch(segs)))
					} else {
						hoverTip.Set("")
					}
				} else {
					hoverTip.Set("")
				}
				if a.Mode.Peek() == ModeEdit {
					for _, seg := range segs {
						if seg.ID != selID {
							continue
						}
						sx := timeToX(seg.Start, track, winStart, winDur)
						ex := timeToX(seg.End, track, winStart, winDur)
						if math.Abs(float64(x-sx)) <= 9 || math.Abs(float64(x-ex)) <= 9 {
							cursorSig.Set(s.CursorResizeEW)
							return
						}
					}
				}
				cursorSig.Set(s.CursorPointer)
			}).
			OnPointer(func(ev ui.PointerEvent) {
				info := a.VideoInfo.Peek()
				if info == nil {
					return
				}
				b := canvasEl.Bounds()
				track := trackRectOf(ui.Rect{W: b.W, H: b.H})
				winStart, winDur := visibleWindow(info.Duration)

				snapKeyframe := func(t float64, px float32, mods ui.Modifiers) (float64, bool) {
					if mods&ui.Shift != 0 {
						return t, false
					}
					kfs := a.Keyframes.Peek()
					if len(kfs) == 0 {
						return t, false
					}
					idx := sort.SearchFloat64s(kfs, t)
					bestT := t
					bestDist := float32(6.0)
					found := false
					for _, candIdx := range []int{idx - 1, idx} {
						if candIdx < 0 || candIdx >= len(kfs) {
							continue
						}
						kx := timeToX(kfs[candIdx], track, winStart, winDur)
						if d := float32(math.Abs(float64(kx - px))); d < bestDist {
							bestDist = d
							bestT = kfs[candIdx]
							found = true
						}
					}
					return bestT, found
				}

				applyDrag := func(px float32, mods ui.Modifiers, final bool) {
					t := xToTime(px, track, info.Duration, winStart, winDur)
					dragX = px
					dragTime = t
					hasSnapKF = false
					seekFn := a.ScrubSeek
					if final {
						seekFn = a.Seek
					}
					switch dragKind {
					case tlDragStart:
						for _, seg := range a.Segments.Peek() {
							if seg.ID == dragSegID {
								if snapped, ok := snapKeyframe(t, px, mods); ok {
									t = snapped
									snappedKF = snapped
									hasSnapKF = true
								}
								clamped := clampF(t, 0, seg.End-0.04)
								dragTime = clamped
								dragLabel = "起点 " + media.FormatShortTime(clamped)
								if hasSnapKF {
									dragLabel += " · KF"
								}
								a.SetSegmentRange(seg.ID, clamped, seg.End)
								seekFn(clamped)
								break
							}
						}
					case tlDragEnd:
						for _, seg := range a.Segments.Peek() {
							if seg.ID == dragSegID {
								if snapped, ok := snapKeyframe(t, px, mods); ok {
									t = snapped
									snappedKF = snapped
									hasSnapKF = true
								}
								clamped := clampF(t, seg.Start+0.04, info.Duration)
								dragTime = clamped
								dragLabel = "终点 " + media.FormatShortTime(clamped)
								if hasSnapKF {
									dragLabel += " · KF"
								}
								a.SetSegmentRange(seg.ID, seg.Start, clamped)
								seekFn(clamped)
								break
							}
						}
					default:
						dragLabel = media.FormatShortTime(t)
						seekFn(t)
					}
					canvasEl.Repaint()
				}

				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button != 0 || dragActive {
						return
					}
					a.StopPlayback()
					hoverTip.Set("")
					dragKind = tlDragSeek
					dragSegID = 0
					dragActive = true
					hasSnapKF = false

					segs := a.Segments.Peek()
					selID := a.SelectedID.Peek()
					allowTrimHandles := a.Mode.Peek() == ModeEdit
					if allowTrimHandles {
						for _, seg := range segs {
							if seg.ID != selID {
								continue
							}
							sx := timeToX(seg.Start, track, winStart, winDur)
							ex := timeToX(seg.End, track, winStart, winDur)
							if math.Abs(float64(ev.X-sx)) <= 10 {
								dragKind = tlDragStart
								dragSegID = seg.ID
							} else if math.Abs(float64(ev.X-ex)) <= 10 {
								dragKind = tlDragEnd
								dragSegID = seg.ID
							}
						}
					}
					if dragKind == tlDragSeek && ev.Y >= track.Y {
						for _, seg := range segs {
							sx := timeToX(seg.Start, track, winStart, winDur)
							ex := timeToX(seg.End, track, winStart, winDur)
							if ev.X >= sx-8 && ev.X <= ex+8 {
								if seg.ID != selID {
									a.selectSegmentNoSeek(seg.ID)
								}
								if allowTrimHandles {
									if math.Abs(float64(ev.X-sx)) <= 10 {
										dragKind = tlDragStart
										dragSegID = seg.ID
									} else if math.Abs(float64(ev.X-ex)) <= 10 {
										dragKind = tlDragEnd
										dragSegID = seg.ID
									}
								}
								break
							}
						}
					}
					if dragKind == tlDragStart || dragKind == tlDragEnd {
						a.BeginEditTransaction()
					}
					applyDrag(ev.X, ev.Mods, false)
				case ui.PointerMove:
					if !dragActive {
						return
					}
					applyDrag(ev.X, ev.Mods, false)
				case ui.PointerRelease, ui.PointerCancel:
					finalTime := dragTime
					wasDrag := dragActive
					if dragKind == tlDragStart || dragKind == tlDragEnd {
						a.EndEditTransaction(ev.Kind == ui.PointerCancel)
					}
					dragActive = false
					dragKind = tlDragNone
					dragSegID = 0
					hasSnapKF = false
					if wasDrag && ev.Kind == ui.PointerRelease {
						a.Seek(finalTime)
					}
					canvasEl.Repaint()
				}
			}).
			Draw(func(p *ui.Painter, r ui.Rect) {
				track := trackRectOf(r)
				info := a.VideoInfo.Peek()

				if info == nil || info.Duration <= 0 {
					p.Fill(track, colorCardSubBg, 8)
					p.Border(track, s.Palette.Border, 1, 8)
					hint := "打开视频后可在此拖动裁切与分段"
					if a.InputPath.Peek() != "" {
						hint = "正在读取视频信息…"
					}
					hl := p.ShapeText(hint, s.FontSize(11), 0)
					p.Text(hl, track.X+(track.W-hl.Width)/2, track.Y+(track.H-hl.Height)/2, s.Palette.TextMuted)
					return
				}

				winStart, winDur := visibleWindow(info.Duration)

				tickStep := pickTickInterval(winDur, float64(track.W))
				firstTick := math.Ceil(winStart/tickStep) * tickStep
				for t := firstTick; t <= winStart+winDur+1e-6; t += tickStep {
					tx := timeToX(t, track, winStart, winDur)
					if tx < track.X-2 || tx > track.X+track.W+2 {
						continue
					}
					p.Line(tx, r.Y+16, tx, track.Y-1, 1, s.Palette.Border)
					tl := p.ShapeText(media.FormatRulerTime(t), s.FontSize(10), 0)
					lx := tx
					if lx+tl.Width > track.X+track.W {
						lx = track.X + track.W - tl.Width
					}
					p.Text(tl, lx, r.Y+2, s.Palette.TextMuted)
				}

				p.Fill(track, s.Hex("#1E222A"), 8)
				frames := a.Filmstrip.Peek()
				wave := a.Waveform.Peek()
				kfs := a.Keyframes.Peek()
				invert := a.InvertSelection.Peek()
				segs := a.Segments.Peek()
				selID := a.SelectedID.Peek()

				p.Clip(track, 8, func() {
					if len(frames) > 0 {
						fullW := track.W * float32(info.Duration/math.Max(0.001, winDur))
						tileW := fullW / float32(len(frames))
						originX := track.X - float32(winStart/math.Max(0.001, winDur))*track.W
						for i, f := range frames {
							if f.Bmp == nil {
								continue
							}
							dst := ui.Rect{
								X: originX + float32(i)*tileW,
								Y: track.Y,
								W: tileW + 1,
								H: track.H,
							}
							if dst.X+dst.W < track.X || dst.X > track.X+track.W {
								continue
							}
							p.Image(f.Bmp, dst, ui.Cover)
						}
					}
					p.Fill(track, s.RGBA(12, 16, 24, 0.30), 0)

					if len(wave) > 0 && track.W > 8 {
						const barStep = float32(3.0)
						const barW = float32(2.0)
						maxH := track.H * 0.38
						baseY := track.Y + track.H - 2
						nWave := float64(len(wave))
						waveCol := s.RGBA(255, 255, 255, 0.34)
						for x := track.X + 2; x < track.X+track.W-2; x += barStep {
							t0 := xToTime(x, track, info.Duration, winStart, winDur)
							t1 := xToTime(x+barStep, track, info.Duration, winStart, winDur)
							b0 := int(math.Floor(t0 / info.Duration * nWave))
							b1 := int(math.Ceil(t1 / info.Duration * nWave))
							if b0 < 0 {
								b0 = 0
							}
							if b1 <= b0 {
								b1 = b0 + 1
							}
							if b1 > len(wave) {
								b1 = len(wave)
							}
							var peak float32
							for bi := b0; bi < b1; bi++ {
								if wave[bi] > peak {
									peak = wave[bi]
								}
							}
							h := peak * maxH
							if h < 1.5 {
								h = 1.5
							}
							p.Fill(ui.Rect{X: x, Y: baseY - h, W: barW, H: h}, waveCol, 1)
						}
					}

					if invert {
						kept := media.InvertSegments(segs, info.Duration)
						keepCol := s.Hex("#10B981")
						for _, k := range kept {
							kx0 := timeToX(k.Start, track, winStart, winDur)
							kx1 := timeToX(k.End, track, winStart, winDur)
							if kx1 < track.X || kx0 > track.X+track.W {
								continue
							}
							kr := ui.Rect{
								X: kx0,
								Y: track.Y + 2,
								W: float32(math.Max(3, float64(kx1-kx0))),
								H: track.H - 4,
							}
							p.Fill(kr, keepCol.Alpha(0.20), 4)
							p.Fill(ui.Rect{X: kr.X, Y: track.Y, W: kr.W, H: 2.5}, keepCol.Alpha(0.88), 1)
						}
					}

					rotMismatch := HasRotationMismatch(segs)
					for _, seg := range segs {
						sx := timeToX(seg.Start, track, winStart, winDur)
						ex := timeToX(seg.End, track, winStart, winDur)
						if ex < track.X || sx > track.X+track.W {
							continue
						}
						segRect := ui.Rect{
							X: sx,
							Y: track.Y + 2,
							W: float32(math.Max(4, float64(ex-sx))),
							H: track.H - 4,
						}
						isSel := seg.ID == selID
						if invert {
							if isSel {
								p.Fill(segRect, s.Palette.Danger.Alpha(0.30), 6)
								p.Border(segRect, s.Palette.Danger, 2.5, 6)
							} else {
								p.Fill(segRect, s.Palette.Danger.Alpha(0.20), 6)
								p.Border(segRect, s.Palette.Danger.Alpha(0.70), 1.5, 6)
							}
						} else if isSel {
							p.Fill(segRect, s.Palette.Accent.Alpha(0.18), 6)
							p.Border(segRect, s.Palette.Accent, 2.5, 6)
						} else {
							p.Fill(segRect, s.RGBA(255, 255, 255, 0.14), 6)
							p.Border(segRect, s.RGBA(255, 255, 255, 0.72), 1.5, 6)
						}

						visLeft := float32(math.Max(float64(segRect.X+6), float64(track.X+6)))
						visRight := float32(math.Min(float64(segRect.X+segRect.W-6), float64(track.X+track.W-6)))
						availW := visRight - visLeft

						if segRect.W >= 34 {
							lblText := seg.Name
							if invert {
								lblText = "去除 · " + seg.Name
							}
							lbl := p.ShapeText(lblText, s.Of(s.FontSize(10), s.FontWeight(s.Semibold)), 0)
							pillBg := s.RGBA(15, 23, 42, 0.56)
							if invert {
								pillBg = s.Palette.Danger.Alpha(0.82)
							} else if isSel {
								pillBg = s.Palette.Accent.Alpha(0.88)
							}
							if lbl.Width+10 <= availW {
								p.Fill(ui.Rect{X: visLeft, Y: segRect.Y + 4, W: lbl.Width + 10, H: lbl.Height + 4}, pillBg, 4)
								p.Text(lbl, visLeft+5, segRect.Y+6, s.RGB(255, 255, 255))
							}
						}

						badges := BuildSegmentBadges(seg, info, rotMismatch)
						if len(badges) > 0 {
							badgeStyle := s.Of(s.FontSize(9.5), s.FontWeight(s.Semibold), styleTabular)
							layouts := make([]*ui.TextLayout, len(badges))
							widths := make([]float32, len(badges))
							badgeH := float32(16)
							for i, b := range badges {
								layouts[i] = p.ShapeText(b.Label, badgeStyle, 0)
								widths[i] = layouts[i].Width + 10
								if layouts[i].Height+4 > badgeH {
									badgeH = layouts[i].Height + 4
								}
							}
							sampleOverflow := p.ShapeText(fmt.Sprintf("+%d", len(badges)), badgeStyle, 0)
							overflowW := sampleOverflow.Width + 9
							visible, hidden, showOverflow := FoldBadgesForWidth(badges, widths, availW, 3.5, overflowW)

							by := segRect.Y + segRect.H - badgeH - 4
							bx := visLeft
							for i, b := range visible {
								bg, borderCol, txtCol := timelineBadgeColors(b)
								pr := ui.Rect{X: bx, Y: by, W: widths[i], H: badgeH}
								p.Fill(pr, bg, 4)
								if borderCol != (s.Color{}) {
									p.Border(pr, borderCol, 1, 4)
								}
								p.Text(layouts[i], bx+5, by+(badgeH-layouts[i].Height)/2, txtCol)
								bx += widths[i] + 3.5
							}
							if showOverflow && hidden > 0 {
								ovText := fmt.Sprintf("+%d", hidden)
								ovLayout := p.ShapeText(ovText, badgeStyle, 0)
								ow := ovLayout.Width + 9
								pr := ui.Rect{X: bx, Y: by, W: ow, H: badgeH}
								p.Fill(pr, s.RGBA(15, 23, 42, 0.80), 4)
								p.Border(pr, s.RGBA(255, 255, 255, 0.28), 1, 4)
								p.Text(ovLayout, bx+4.5, by+(badgeH-ovLayout.Height)/2, s.RGB(255, 255, 255))
							} else if len(visible) == 0 && segRect.W >= 8 {
								dotCol := s.Palette.Accent
								if rotMismatch && seg.Rotation != 0 {
									dotCol = s.Hex("#F59E0B")
								}
								dotX := segRect.X + (segRect.W-6)/2
								dotY := segRect.Y + segRect.H - 10
								p.Fill(ui.Rect{X: dotX, Y: dotY, W: 6, H: 6}, dotCol, 999)
							}
						}
					}

					if len(kfs) > 0 {
						i0 := sort.SearchFloat64s(kfs, winStart)
						i1 := sort.SearchFloat64s(kfs, winStart+winDur)
						visCount := i1 - i0
						if visCount > 0 && float64(track.W)/float64(visCount) >= 5.0 {
							kfCol := s.Hex("#F59E0B").Alpha(0.82)
							for i := i0; i < i1; i++ {
								kx := timeToX(kfs[i], track, winStart, winDur)
								if kx < track.X+1 || kx > track.X+track.W-1 {
									continue
								}
								h := float32(5)
								col := kfCol
								if hasSnapKF && math.Abs(kfs[i]-snappedKF) < 0.002 {
									h = 10
									col = s.Hex("#FBBF24")
								}
								p.Fill(ui.Rect{X: kx - 1, Y: track.Y + 1, W: 2, H: h}, col, 1)
							}
						}
					}
				})

				p.Border(track, s.Palette.Border, 1, 8)

				if a.Mode.Peek() == ModeEdit {
					if seg, _, ok := a.SelectedSegment(); ok {
						sx := timeToX(seg.Start, track, winStart, winDur)
						ex := timeToX(seg.End, track, winStart, winDur)
						handleH := float32(math.Max(18, float64(track.H-18)))
						handleY := track.Y + (track.H-handleH)/2
						handleCol := s.Palette.Accent
						if invert {
							handleCol = s.Palette.Danger
						}
						if sx >= track.X-4 && sx <= track.X+track.W+4 {
							p.Fill(ui.Rect{X: sx - 4, Y: handleY, W: 8, H: handleH}, handleCol, 4)
							p.Line(sx, handleY+6, sx, handleY+handleH-6, 1.2, s.RGBA(255, 255, 255, 0.85))
						}
						if ex >= track.X-4 && ex <= track.X+track.W+4 {
							p.Fill(ui.Rect{X: ex - 4, Y: handleY, W: 8, H: handleH}, handleCol, 4)
							p.Line(ex, handleY+6, ex, handleY+handleH-6, 1.2, s.RGBA(255, 255, 255, 0.85))
						}
					}
				}

				ph := a.Playhead.Peek()
				phX := timeToX(ph, track, winStart, winDur)
				if phX >= track.X-1 && phX <= track.X+track.W+1 {
					p.Line(phX, track.Y-6, phX, track.Y+track.H+2, 2, colorPlayhead)
					var tri ui.Path
					tri.MoveTo(phX-5, track.Y-9).LineTo(phX+5, track.Y-9).LineTo(phX, track.Y-2).Close()
					p.FillPath(&tri, colorPlayhead)
				}

				if dragActive && (dragKind == tlDragStart || dragKind == tlDragEnd) {
					const popW = float32(138)
					const popH = float32(78)
					popX := float32(clampF(float64(dragX-popW/2), float64(track.X), float64(track.X+track.W-popW)))
					popY := track.Y - popH - 12
					popRect := ui.Rect{X: popX, Y: popY, W: popW, H: popH}
					p.Shadow(popRect, 8, 0, 4, 12, 0, s.RGBA(0, 0, 0, 0.22))
					p.Fill(popRect, colorCardBg, 8)
					p.Border(popRect, s.Palette.Border, 1, 8)
					imgBox := ui.Rect{X: popX + 4, Y: popY + 4, W: popW - 8, H: 52}
					if bmp := a.NearestFilmFrame(dragTime); bmp != nil {
						p.Clip(imgBox, 5, func() {
							p.Image(bmp, imgBox, ui.Cover)
						})
					} else {
						p.Fill(imgBox, colorStageBg, 5)
					}
					tl := p.ShapeText(dragLabel, s.Of(s.FontSize(10), s.FontWeight(s.Semibold)), 0)
					p.Text(tl, popX+(popW-tl.Width)/2, popY+59, s.Palette.Text)
				}
			})

		ui.Show(func() bool { return len(a.Segments.Get()) > 0 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(func() string {
					eff := a.EffectiveExportSegmentsTracked()
					totalOut := 0.0
					for _, seg := range eff {
						totalOut += seg.OutputDuration()
					}
					if a.InvertSelection.Get() {
						return fmt.Sprintf("已去除 %d 段 · 保留 %d 段 · 总时长 %s", len(a.Segments.Get()), len(eff), media.FormatShortTime(totalOut))
					}
					return fmt.Sprintf("%d 个片段 · 总时长 %s", len(eff), media.FormatShortTime(totalOut))
				}).Style(styleMutedSmall, s.SingleLine(true), styleTabular)

				ui.Show(func() bool { return HasRotationMismatch(a.Segments.Get()) }, func() {
					ui.Box().Style(
						s.Padding(2, 7), s.Radius(999),
						s.Background(colorBadgeAmberBg),
						s.BorderWidth(1), s.BorderColor(colorBadgeAmberBorder),
					).Children(func() {
						ui.Text("片段旋转方向不一致").Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(colorBadgeAmberText), s.NoWrap(true))
					})
				})
			})
		})
	})
}

func timelineBadgeColors(b SegmentBadge) (bg, border, txt s.Color) {
	switch {
	case b.Kind == BadgeRotation && b.Accent:
		return s.Hex("#D97706").Alpha(0.95), s.Hex("#FDE68A").Alpha(0.85), s.RGB(255, 255, 255)
	case b.Kind == BadgeRotation && b.Muted:
		return s.RGBA(15, 23, 42, 0.72), s.RGBA(255, 255, 255, 0.30), s.RGBA(255, 255, 255, 0.80)
	case b.Kind == BadgeRotation:
		return s.Hex("#1D4ED8").Alpha(0.90), s.Hex("#93C5FD").Alpha(0.70), s.RGB(255, 255, 255)
	case b.Kind == BadgeCrop:
		return s.Hex("#2563EB").Alpha(0.88), s.Hex("#93C5FD").Alpha(0.75), s.RGB(255, 255, 255)
	default:
		return s.RGBA(15, 23, 42, 0.80), s.RGBA(255, 255, 255, 0.25), s.RGB(255, 255, 255)
	}
}

func pickTickInterval(winDur, widthPx float64) float64 {
	if winDur <= 0 || widthPx <= 0 {
		return 10
	}
	targetTicks := math.Max(3, widthPx/95.0)
	raw := winDur / targetTicks
	nice := []float64{0.5, 1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 1800, 3600}
	for _, n := range nice {
		if n >= raw {
			return n
		}
	}
	return 3600
}
