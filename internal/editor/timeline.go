package editor

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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

	var (
		dragKind   timelineDragKind
		dragSegID  int
		dragActive bool
		dragX      float32
		dragTime   float64
		dragLabel  string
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
		a.VideoInfo.Get()
		a.Segments.Get()
		a.SelectedID.Get()
		a.Playhead.Get()
		a.Filmstrip.Get()
		a.TimelineZoom.Get()
		a.TimelineScroll.Get()
		canvasEl.Repaint()
	})

	ui.Column().Style(styleCard, s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Button("").Label("新增片段").Tooltip("新增片段").
					Disabled(func() bool { return !hasVideo() || len(a.Segments.Get()) >= 100 }).
					Style(stylePillButton).
					OnClick(a.AddSegment).
					Children(func() {
						ui.Icon(iconPlus).Style(s.Width(13), s.Height(13))
						ui.Text("新增片段").Style(s.NoWrap(true))
					})

				ui.Button("").Label("在此分割").Tooltip("在此分割 (S)").
					Disabled(func() bool { return !hasVideo() }).
					Style(stylePillButton).
					OnClick(a.SplitAtPlayhead).
					Children(func() {
						ui.Icon(iconScissors).Style(s.Width(13), s.Height(13))
						ui.Text("在此分割").Style(s.NoWrap(true))
					})

				ui.Button("设为起点").Tooltip("设为起点 (I)").
					Disabled(func() bool { return !hasVideo() }).
					Style(stylePillButton).
					OnClick(a.SetSegmentStartAtPlayhead)

				ui.Button("设为终点").Tooltip("设为终点 (O)").
					Disabled(func() bool { return !hasVideo() }).
					Style(stylePillButton).
					OnClick(a.SetSegmentEndAtPlayhead)
			})

			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.Button("").Label("缩小时间轴").Tooltip("缩小时间轴").
					Disabled(func() bool { return !hasVideo() }).
					Style(styleIconBtn, s.Width(26), s.Height(26)).
					OnClick(func() {
						a.TimelineZoom.Set(clampF(a.TimelineZoom.Peek()/1.5, 1, 10))
					}).Children(func() {
					ui.Icon(iconZoomOut).Style(s.Width(14), s.Height(14))
				})

				ui.Slider(a.TimelineZoom, 1, 10).Label("时间轴缩放").
					Disabled(func() bool { return !hasVideo() }).
					Style(s.Width(96))

				ui.Button("").Label("放大时间轴").Tooltip("放大时间轴").
					Disabled(func() bool { return !hasVideo() }).
					Style(styleIconBtn, s.Width(26), s.Height(26)).
					OnClick(func() {
						a.TimelineZoom.Set(clampF(a.TimelineZoom.Peek()*1.5, 1, 10))
					}).Children(func() {
					ui.Icon(iconZoomIn).Style(s.Width(14), s.Height(14))
				})

				ui.Text(func() string {
					return fmt.Sprintf("%.1f×", a.TimelineZoom.Get())
				}).Style(styleMutedSmall, s.Width(32), s.TextAlign(s.End))
			})
		})

		ui.Box().Ref(&canvasEl).
			Style(s.Width(s.Fill), s.Height(86), s.Cursor(cursorSig)).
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
					return
				}
				b := canvasEl.Bounds()
				track := trackRectOf(ui.Rect{W: b.W, H: b.H})
				if y < track.Y-4 || y > track.Y+track.H+4 {
					cursorSig.Set(s.CursorDefault)
					return
				}
				winStart, winDur := visibleWindow(info.Duration)
				segs := a.Segments.Peek()
				selID := a.SelectedID.Peek()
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

				applyDrag := func(px float32) {
					t := xToTime(px, track, info.Duration, winStart, winDur)
					dragX = px
					dragTime = t
					switch dragKind {
					case tlDragStart:
						for _, seg := range a.Segments.Peek() {
							if seg.ID == dragSegID {
								clamped := clampF(t, 0, seg.End-0.04)
								dragTime = clamped
								dragLabel = "起点 " + media.FormatShortTime(clamped)
								a.SetSegmentRange(seg.ID, clamped, seg.End)
								a.Seek(clamped)
								break
							}
						}
					case tlDragEnd:
						for _, seg := range a.Segments.Peek() {
							if seg.ID == dragSegID {
								clamped := clampF(t, seg.Start+0.04, info.Duration)
								dragTime = clamped
								dragLabel = "终点 " + media.FormatShortTime(clamped)
								a.SetSegmentRange(seg.ID, seg.Start, clamped)
								a.Seek(clamped)
								break
							}
						}
					default:
						dragLabel = media.FormatShortTime(t)
						a.Seek(t)
					}
					canvasEl.Repaint()
				}

				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button != 0 || dragActive {
						return
					}
					a.StopPlayback()
					dragKind = tlDragSeek
					dragSegID = 0
					dragActive = true

					segs := a.Segments.Peek()
					selID := a.SelectedID.Peek()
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
					if dragKind == tlDragSeek && ev.Y >= track.Y {
						for _, seg := range segs {
							sx := timeToX(seg.Start, track, winStart, winDur)
							ex := timeToX(seg.End, track, winStart, winDur)
							if ev.X >= sx-8 && ev.X <= ex+8 {
								if seg.ID != selID {
									a.SelectSegment(seg.ID)
								}
								if math.Abs(float64(ev.X-sx)) <= 10 {
									dragKind = tlDragStart
									dragSegID = seg.ID
								} else if math.Abs(float64(ev.X-ex)) <= 10 {
									dragKind = tlDragEnd
									dragSegID = seg.ID
								}
								break
							}
						}
					}
					applyDrag(ev.X)
				case ui.PointerMove:
					if !dragActive {
						return
					}
					applyDrag(ev.X)
				case ui.PointerRelease, ui.PointerCancel:
					dragActive = false
					dragKind = tlDragNone
					dragSegID = 0
					canvasEl.Repaint()
				}
			}).
			Draw(func(p *ui.Painter, r ui.Rect) {
				track := trackRectOf(r)
				info := a.VideoInfo.Peek()

				if info == nil || info.Duration <= 0 {
					p.Fill(track, colorCardSubBg, 8)
					p.Border(track, s.Palette.Border, 1, 8)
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
					p.Fill(track, s.RGBA(12, 16, 24, 0.28), 0)

					segs := a.Segments.Peek()
					selID := a.SelectedID.Peek()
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
						if isSel {
							p.Fill(segRect, s.Palette.Accent.Alpha(0.18), 6)
							p.Border(segRect, s.Palette.Accent, 2.5, 6)
						} else {
							p.Fill(segRect, s.RGBA(255, 255, 255, 0.14), 6)
							p.Border(segRect, s.RGBA(255, 255, 255, 0.72), 1.5, 6)
						}

						if segRect.W >= 34 {
							lbl := p.ShapeText(seg.Name, s.Of(s.FontSize(10), s.FontWeight(s.Semibold)), 0)
							pillBg := s.RGBA(15, 23, 42, 0.56)
							if isSel {
								pillBg = s.Palette.Accent.Alpha(0.88)
							}
							px := segRect.X + 8
							if px < track.X+6 {
								px = track.X + 6
							}
							if px+lbl.Width+10 <= segRect.X+segRect.W-4 {
								p.Fill(ui.Rect{X: px, Y: segRect.Y + 5, W: lbl.Width + 10, H: lbl.Height + 4}, pillBg, 4)
								p.Text(lbl, px+5, segRect.Y+7, s.RGB(255, 255, 255))
							}
						}
					}
				})

				p.Border(track, s.Palette.Border, 1, 8)

				if seg, _, ok := a.SelectedSegment(); ok {
					sx := timeToX(seg.Start, track, winStart, winDur)
					ex := timeToX(seg.End, track, winStart, winDur)
					handleH := float32(math.Max(18, float64(track.H-18)))
					handleY := track.Y + (track.H-handleH)/2
					if sx >= track.X-4 && sx <= track.X+track.W+4 {
						p.Fill(ui.Rect{X: sx - 4, Y: handleY, W: 8, H: handleH}, s.Palette.Accent, 4)
						p.Line(sx, handleY+6, sx, handleY+handleH-6, 1.2, s.RGBA(255, 255, 255, 0.85))
					}
					if ex >= track.X-4 && ex <= track.X+track.W+4 {
						p.Fill(ui.Rect{X: ex - 4, Y: handleY, W: 8, H: handleH}, s.Palette.Accent, 4)
						p.Line(ex, handleY+6, ex, handleY+handleH-6, 1.2, s.RGBA(255, 255, 255, 0.85))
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
					const popW = float32(124)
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
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					segs := a.Segments.Get()
					totalOut := 0.0
					for _, seg := range segs {
						totalOut += seg.OutputDuration()
					}
					return fmt.Sprintf("%d 个片段 · 总时长 %s", len(segs), media.FormatShortTime(totalOut))
				}).Style(styleMutedSmall)
			})
		})
	})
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
