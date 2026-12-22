package editor

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	kkubai "github.com/mcxen/AcayCut/internal/kubaiicon/kubai"
	kline "github.com/mcxen/AcayCut/internal/kubaiicon/line"
	"github.com/mcxen/AcayCut/internal/media"
)

type cropGesture int

const (
	cropNone cropGesture = iota
	cropDraw
	cropMove
	cropTL
	cropTR
	cropBL
	cropBR
	cropLeft
	cropRight
	cropTop
	cropBottom
)

func (a *AppState) renderPreviewStage() {
	var stageEl ui.Element
	cursorSig := ui.NewSignal(s.CursorDefault)

	var (
		dragging   bool
		gesture    cropGesture
		anchor     [2]float64
		beforeCrop media.CropRect
	)

	imageRectOf := func(bounds ui.Rect) ui.Rect {
		info := a.VideoInfo.Peek()
		if info == nil || info.Width <= 0 || info.Height <= 0 || bounds.W <= 0 || bounds.H <= 0 {
			return ui.Rect{}
		}
		pad := float32(0)
		if a.Mode.Peek() == ModeCrop {
			pad = 16
		}
		availW := bounds.W - pad*2
		availH := bounds.H - pad*2
		if availW <= 0 || availH <= 0 {
			return ui.Rect{}
		}
		srcW := float64(info.Width) * info.SampleAspectRatio
		srcH := float64(info.Height)
		scale := math.Min(float64(availW)/srcW, float64(availH)/srcH)
		dw := float32(srcW * scale)
		dh := float32(srcH * scale)
		return ui.Rect{
			X: bounds.X + (bounds.W-dw)/2,
			Y: bounds.Y + (bounds.H-dh)/2,
			W: dw,
			H: dh,
		}
	}

	toSource := func(x, y float32, img ui.Rect) [2]float64 {
		if img.W <= 0 || img.H <= 0 {
			return [2]float64{0, 0}
		}
		u := clampF(float64(x-img.X)/float64(img.W), 0, 1)
		v := clampF(float64(y-img.Y)/float64(img.H), 0, 1)
		return [2]float64{u, v}
	}

	cropToScreen := func(crop media.CropRect, img ui.Rect) ui.Rect {
		return ui.Rect{
			X: img.X + float32(crop.X)*img.W,
			Y: img.Y + float32(crop.Y)*img.H,
			W: float32(crop.W) * img.W,
			H: float32(crop.H) * img.H,
		}
	}

	hitTestCrop := func(x, y float32, img ui.Rect, crop media.CropRect) cropGesture {
		if img.W <= 0 || img.H <= 0 {
			return cropNone
		}
		if crop.IsFull() {
			return cropDraw
		}
		cr := cropToScreen(crop, img)
		const tol = float32(11)
		near := func(px, py float32) bool {
			return float32(math.Abs(float64(x-px))) <= tol && float32(math.Abs(float64(y-py))) <= tol
		}
		switch {
		case near(cr.X, cr.Y):
			return cropTL
		case near(cr.X+cr.W, cr.Y):
			return cropTR
		case near(cr.X, cr.Y+cr.H):
			return cropBL
		case near(cr.X+cr.W, cr.Y+cr.H):
			return cropBR
		case near(cr.X, cr.Y+cr.H/2):
			return cropLeft
		case near(cr.X+cr.W, cr.Y+cr.H/2):
			return cropRight
		case near(cr.X+cr.W/2, cr.Y):
			return cropTop
		case near(cr.X+cr.W/2, cr.Y+cr.H):
			return cropBottom
		}
		if x >= cr.X && x <= cr.X+cr.W && y >= cr.Y && y <= cr.Y+cr.H {
			return cropMove
		}
		return cropDraw
	}

	cursorForGesture := func(g cropGesture) s.CursorShape {
		switch g {
		case cropTL, cropBR:
			return s.CursorResizeNWSE
		case cropTR, cropBL:
			return s.CursorResizeNESW
		case cropLeft, cropRight:
			return s.CursorResizeEW
		case cropTop, cropBottom:
			return s.CursorResizeNS
		case cropMove:
			return s.CursorMove
		case cropDraw:
			return s.CursorCrosshair
		default:
			return s.CursorDefault
		}
	}

	makeCropRect := func(start, end [2]float64) media.CropRect {
		x1 := math.Min(start[0], end[0])
		x2 := math.Max(start[0], end[0])
		y1 := math.Min(start[1], end[1])
		y2 := math.Max(start[1], end[1])
		ratio := a.AspectRatioValue()
		info := a.VideoInfo.Peek()
		if ratio > 0 && info != nil && info.Width > 0 && info.Height > 0 {
			normAspect := ratio * float64(info.Height) / (float64(info.Width) * info.SampleAspectRatio)
			w := math.Max(x2-x1, (y2-y1)*normAspect)
			h := w / normAspect
			if end[0] < start[0] {
				x1 = start[0] - w
				x2 = start[0]
			} else {
				x1 = start[0]
				x2 = start[0] + w
			}
			if end[1] < start[1] {
				y1 = start[1] - h
				y2 = start[1]
			} else {
				y1 = start[1]
				y2 = start[1] + h
			}
			if x1 < 0 {
				w += x1
				x1 = 0
				h = w / normAspect
				if end[1] < start[1] {
					y1 = start[1] - h
				} else {
					y2 = start[1] + h
				}
			}
			if x2 > 1 {
				w -= (x2 - 1)
				x2 = 1
				h = w / normAspect
				if end[1] < start[1] {
					y1 = start[1] - h
				} else {
					y2 = start[1] + h
				}
			}
			if y1 < 0 {
				h += y1
				y1 = 0
				w = h * normAspect
				if end[0] < start[0] {
					x1 = start[0] - w
				} else {
					x2 = start[0] + w
				}
			}
			if y2 > 1 {
				h -= (y2 - 1)
				y2 = 1
				w = h * normAspect
				if end[0] < start[0] {
					x1 = start[0] - w
				} else {
					x2 = start[0] + w
				}
			}
		}
		return media.CropRect{X: x1, Y: y1, W: math.Max(0, x2-x1), H: math.Max(0, y2-y1)}.Clamp()
	}

	resizeCrop := func(g cropGesture, cur [2]float64) media.CropRect {
		ratio := a.AspectRatioValue()
		info := a.VideoInfo.Peek()
		normAspect := 0.0
		if ratio > 0 && info != nil && info.Width > 0 && info.Height > 0 {
			normAspect = ratio * float64(info.Height) / (float64(info.Width) * info.SampleAspectRatio)
		}
		switch g {
		case cropTL:
			return makeCropRect([2]float64{beforeCrop.Right(), beforeCrop.Bottom()}, cur)
		case cropTR:
			return makeCropRect([2]float64{beforeCrop.X, beforeCrop.Bottom()}, cur)
		case cropBL:
			return makeCropRect([2]float64{beforeCrop.Right(), beforeCrop.Y}, cur)
		case cropBR:
			return makeCropRect([2]float64{beforeCrop.X, beforeCrop.Y}, cur)
		case cropLeft:
			left := clampF(cur[0], 0, beforeCrop.Right()-0.02)
			w := beforeCrop.Right() - left
			if normAspect > 0 {
				h := w / normAspect
				cy := beforeCrop.Y + beforeCrop.H/2
				return media.CropRect{X: left, Y: clampF(cy-h/2, 0, math.Max(0, 1-h)), W: w, H: math.Min(1, h)}.Clamp()
			}
			return media.CropRect{X: left, Y: beforeCrop.Y, W: w, H: beforeCrop.H}.Clamp()
		case cropRight:
			right := clampF(cur[0], beforeCrop.X+0.02, 1)
			w := right - beforeCrop.X
			if normAspect > 0 {
				h := w / normAspect
				cy := beforeCrop.Y + beforeCrop.H/2
				return media.CropRect{X: beforeCrop.X, Y: clampF(cy-h/2, 0, math.Max(0, 1-h)), W: w, H: math.Min(1, h)}.Clamp()
			}
			return media.CropRect{X: beforeCrop.X, Y: beforeCrop.Y, W: w, H: beforeCrop.H}.Clamp()
		case cropTop:
			top := clampF(cur[1], 0, beforeCrop.Bottom()-0.02)
			h := beforeCrop.Bottom() - top
			if normAspect > 0 {
				w := h * normAspect
				cx := beforeCrop.X + beforeCrop.W/2
				return media.CropRect{X: clampF(cx-w/2, 0, math.Max(0, 1-w)), Y: top, W: math.Min(1, w), H: h}.Clamp()
			}
			return media.CropRect{X: beforeCrop.X, Y: top, W: beforeCrop.W, H: h}.Clamp()
		case cropBottom:
			bottom := clampF(cur[1], beforeCrop.Y+0.02, 1)
			h := bottom - beforeCrop.Y
			if normAspect > 0 {
				w := h * normAspect
				cx := beforeCrop.X + beforeCrop.W/2
				return media.CropRect{X: clampF(cx-w/2, 0, math.Max(0, 1-w)), Y: beforeCrop.Y, W: math.Min(1, w), H: h}.Clamp()
			}
			return media.CropRect{X: beforeCrop.X, Y: beforeCrop.Y, W: beforeCrop.W, H: h}.Clamp()
		default:
			return beforeCrop
		}
	}

	ui.Effect(func() {
		if a.Mode.Get() == ModeCrop {
			a.CropVersion.Get()
			a.CropAspectIdx.Get()
			a.VideoInfo.Get()
			a.SelectedID.Get()
			a.Segments.Get()
		}
		stageEl.Repaint()
	})

	ui.Box().Ref(&stageEl).Focusable().
		Style(styleStage, s.Cursor(cursorSig)).
		OnPointerMove(func(x, y float32) {
			if a.Mode.Peek() != ModeCrop || a.VideoInfo.Peek() == nil {
				cursorSig.Set(s.CursorDefault)
				return
			}
			b := stageEl.Bounds()
			img := imageRectOf(ui.Rect{W: b.W, H: b.H})
			if x < img.X || x > img.X+img.W || y < img.Y || y > img.Y+img.H {
				cursorSig.Set(s.CursorDefault)
				return
			}
			seg, _, ok := a.SelectedSegment()
			if !ok {
				return
			}
			cursorSig.Set(cursorForGesture(hitTestCrop(x, y, img, seg.Crop)))
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if a.Mode.Peek() != ModeCrop || a.VideoInfo.Peek() == nil {
				return
			}
			b := stageEl.Bounds()
			img := imageRectOf(ui.Rect{W: b.W, H: b.H})
			if img.W <= 0 || img.H <= 0 {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 || dragging {
					return
				}
				if ev.X < img.X-12 || ev.X > img.X+img.W+12 || ev.Y < img.Y-12 || ev.Y > img.Y+img.H+12 {
					return
				}
				seg, _, ok := a.SelectedSegment()
				if !ok {
					return
				}
				stageEl.Focus()
				a.BeginEditTransaction()
				dragging = true
				beforeCrop = seg.Crop
				anchor = toSource(ev.X, ev.Y, img)
				gesture = hitTestCrop(ev.X, ev.Y, img, seg.Crop)
				cursorSig.Set(cursorForGesture(gesture))
			case ui.PointerMove:
				if !dragging {
					return
				}
				cur := toSource(ev.X, ev.Y, img)
				switch gesture {
				case cropMove:
					dx := cur[0] - anchor[0]
					dy := cur[1] - anchor[1]
					nx := clampF(beforeCrop.X+dx, 0, 1-beforeCrop.W)
					ny := clampF(beforeCrop.Y+dy, 0, 1-beforeCrop.H)
					a.SetSelectedCrop(media.CropRect{X: nx, Y: ny, W: beforeCrop.W, H: beforeCrop.H})
				case cropDraw:
					a.SetSelectedCrop(makeCropRect(anchor, cur))
				default:
					a.SetSelectedCrop(resizeCrop(gesture, cur))
				}
			case ui.PointerRelease, ui.PointerCancel:
				if dragging {
					if ev.Kind == ui.PointerCancel {
						a.SetSelectedCrop(beforeCrop)
					}
					a.EndEditTransaction(ev.Kind == ui.PointerCancel)
				}
				dragging = false
				gesture = cropNone
			}
		}).
		OnKey(func(ev ui.KeyEvent) bool {
			if a.Mode.Peek() != ModeCrop {
				return false
			}
			info := a.VideoInfo.Peek()
			seg, _, ok := a.SelectedSegment()
			if info == nil || !ok {
				return false
			}
			if ev.Key == ui.KeyEscape && dragging {
				dragging = false
				gesture = cropNone
				a.SetSelectedCrop(beforeCrop)
				a.EndEditTransaction(true)
				return true
			}
			stepPx := 1.0
			if ev.Mods&ui.Shift != 0 {
				stepPx = 10.0
			}
			dx, dy := 0.0, 0.0
			switch ev.Key {
			case ui.KeyLeft:
				dx = -stepPx / math.Max(1, float64(info.Width))
			case ui.KeyRight:
				dx = stepPx / math.Max(1, float64(info.Width))
			case ui.KeyUp:
				dy = -stepPx / math.Max(1, float64(info.Height))
			case ui.KeyDown:
				dy = stepPx / math.Max(1, float64(info.Height))
			default:
				return false
			}
			if seg.Crop.IsFull() {
				return true
			}
			nx := clampF(seg.Crop.X+dx, 0, 1-seg.Crop.W)
			ny := clampF(seg.Crop.Y+dy, 0, 1-seg.Crop.H)
			a.pushUndoTag("crop-nudge")
			a.SetSelectedCrop(media.CropRect{X: nx, Y: ny, W: seg.Crop.W, H: seg.Crop.H})
			return true
		}).
		DrawOver(func(p *ui.Painter, r ui.Rect) {
			if a.Mode.Peek() != ModeCrop {
				return
			}
			info := a.VideoInfo.Peek()
			seg, _, ok := a.SelectedSegment()
			if info == nil || !ok {
				return
			}
			img := imageRectOf(r)
			if img.W <= 0 || img.H <= 0 {
				return
			}
			crop := seg.Crop
			cr := cropToScreen(crop, img)

			if !crop.IsFull() {
				shade := s.RGBA(0, 0, 0, 0.58)
				if cr.Y > img.Y {
					p.Fill(ui.Rect{X: img.X, Y: img.Y, W: img.W, H: cr.Y - img.Y}, shade, 0)
				}
				if cr.Y+cr.H < img.Y+img.H {
					p.Fill(ui.Rect{X: img.X, Y: cr.Y + cr.H, W: img.W, H: img.Y + img.H - (cr.Y + cr.H)}, shade, 0)
				}
				if cr.X > img.X {
					p.Fill(ui.Rect{X: img.X, Y: cr.Y, W: cr.X - img.X, H: cr.H}, shade, 0)
				}
				if cr.X+cr.W < img.X+img.W {
					p.Fill(ui.Rect{X: cr.X + cr.W, Y: cr.Y, W: img.X + img.W - (cr.X + cr.W), H: cr.H}, shade, 0)
				}
			}

			gridCol := s.RGBA(255, 255, 255, 0.42)
			for i := 1; i < 3; i++ {
				gx := cr.X + cr.W*float32(i)/3
				gy := cr.Y + cr.H*float32(i)/3
				p.Line(gx, cr.Y, gx, cr.Y+cr.H, 1, gridCol)
				p.Line(cr.X, gy, cr.X+cr.W, gy, 1, gridCol)
			}

			p.Border(cr, s.RGB(255, 255, 255), 2, 1)

			handles := [8][2]float32{
				{cr.X, cr.Y},
				{cr.X + cr.W/2, cr.Y},
				{cr.X + cr.W, cr.Y},
				{cr.X, cr.Y + cr.H/2},
				{cr.X + cr.W, cr.Y + cr.H/2},
				{cr.X, cr.Y + cr.H},
				{cr.X + cr.W/2, cr.Y + cr.H},
				{cr.X + cr.W, cr.Y + cr.H},
			}
			const hs = float32(9)
			for _, h := range handles {
				hr := ui.Rect{X: h[0] - hs/2, Y: h[1] - hs/2, W: hs, H: hs}
				p.Fill(hr, s.RGB(255, 255, 255), 2.5)
				p.Border(hr, s.RGBA(0, 0, 0, 0.25), 1, 2.5)
			}

			cw, ch := media.EffectiveCropSize(crop, *info)
			ratioTag := cropRatioTag(a.CropAspectIdx.Peek())
			badgeText := fmt.Sprintf("%d × %d", cw, ch)
			if ratioTag != "" {
				badgeText += " · " + ratioTag
			}
			layout := p.ShapeText(badgeText, s.Of(s.FontSize(11), s.FontWeight(s.Semibold)), 0)
			bw := layout.Width + 16
			bh := layout.Height + 8
			bx := cr.X + 8
			by := cr.Y + 8
			if bx+bw > img.X+img.W-4 {
				bx = img.X + img.W - bw - 4
			}
			if by+bh > img.Y+img.H-4 {
				by = img.Y + img.H - bh - 4
			}
			p.Fill(ui.Rect{X: bx, Y: by, W: bw, H: bh}, s.Palette.Accent, 999)
			p.Text(layout, bx+8, by+4, s.RGB(255, 255, 255))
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
				ui.Box().Style(
					s.Width(s.Fill), s.Height(s.Fill),
					s.Align(s.Center), s.Justify(s.Center),
					s.Dynamic(func() s.Attr {
						if a.Mode.Get() == ModeCrop {
							return s.Padding(16)
						}
						return s.Padding(0)
					}),
				).Children(func() {
					videoPose := s.Dynamic(func() s.Attr {
						if a.Mode.Get() == ModeCrop {
							return s.Pose(s.Transform{})
						}
						seg, _, ok := a.SelectedSegmentTracked()
						if !ok {
							return s.Pose(s.Transform{})
						}
						sx := float32(1)
						if seg.Mirror {
							sx = -1
						}
						scale := float32(1)
						if info := a.VideoInfo.Get(); info != nil && (seg.Rotation == 90 || seg.Rotation == 270) {
							if info.Width > info.Height {
								scale = float32(info.Height) / float32(info.Width)
							} else {
								scale = float32(info.Width) / float32(info.Height)
							}
						}
						return s.Pose(s.Transform{
							Rotate: float32(seg.Rotation),
							Scale:  scale,
							ScaleX: sx,
							ScaleY: 1,
						})
					})

					ui.Show(func() bool {
						return a.UseNativePlayer.Get() && a.NativePlayer.Get() != nil
					}, func() {
						ui.Dynamic(func() {
							if p := a.NativePlayer.Get(); p != nil {
								ui.Video(p).Fit(ui.Contain).Label("视频预览").
									Style(s.Width(s.Fill), s.Height(s.Fill), videoPose)
							}
						})
					}, func() {
						ui.Show(func() bool { return a.FallbackFrame.Get() == nil }, func() {
							ui.Column().Style(
								s.Width(s.Fill), s.Height(s.Fill),
								s.Align(s.Center), s.Justify(s.Center),
							).Children(func() {
								ui.Text("正在加载画面预览…").Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.55)))
							})
						}, func() {
							ui.Image(func() ui.ImageSource {
								return a.FallbackFrame.Get()
							}).Fit(ui.Contain).Label("视频预览").
								Style(s.Width(s.Fill), s.Height(s.Fill), videoPose)
						})
					})
				})

				ui.Show(func() bool { return a.Mode.Get() == ModeEdit }, func() {
					ui.Row().PassThrough(true).Style(
						s.Position(s.Absolute), s.Top(12), s.Left(12),
						s.Padding(5, 11), s.Radius(999),
						s.Background(colorStagePill),
					).Children(func() {
						ui.Text(func() string {
							if a.PreviewResultMode.Get() && a.IsPlaying.Get() {
								plan := a.EffectiveExportSegmentsTracked()
								idx := a.PreviewSegIndex.Get()
								if len(plan) > 0 && idx >= 0 && idx < len(plan) {
									cur := plan[idx]
									return fmt.Sprintf("预览结果 %d/%d · %s – %s", idx+1, len(plan), media.FormatShortTime(cur.Start), media.FormatShortTime(cur.End))
								}
							}
							seg, _, ok := a.SelectedSegmentTracked()
							if !ok {
								return ""
							}
							return fmt.Sprintf("%s · %s – %s", seg.Name, media.FormatShortTime(seg.Start), media.FormatShortTime(seg.End))
						}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.RGB(255, 255, 255)), s.SingleLine(true), styleTabular)
					})
				})
			})
		})
}

func (a *AppState) renderTransportBar() {
	hasVideo := func() bool { return a.VideoInfo.Get() != nil }

	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(46),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(12),
	).Children(func() {
		ui.Row().Style(s.Gap(4), s.Align(s.Baseline), s.MinWidth(176)).Children(func() {
			ui.Text(func() string {
				return media.FormatShortTime(a.Playhead.Get())
			}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), styleTabular)
			ui.Text(func() string {
				info := a.VideoInfo.Get()
				if info == nil {
					return "/ 00:00.000"
				}
				return "/ " + media.FormatShortTime(info.Duration)
			}).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), styleTabular)
		})

		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return a.Mode.Get() == ModeEdit }, func() {
				skipBackHovered := ui.NewSignal(false)
				ui.Button("").Label("跳转到起点").Tooltip("跳转到起点").
					Disabled(func() bool { return !hasVideo() }).
					Style(styleIconBtn).
					OnHover(skipBackHovered.Set).
					OnClick(func() {
						if seg, _, ok := a.SelectedSegment(); ok {
							a.StopPlayback()
							a.Seek(seg.Start)
						}
					}).Children(func() {
					kubaiLine(kline.SkipBack(), 16, withLineHovered(skipBackHovered))
				})
			})

			prevHovered := ui.NewSignal(false)
			ui.Button("").Label("上一帧").Tooltip("上一帧 (←) · 上一关键帧 (Alt+←)").
				Disabled(func() bool { return !hasVideo() }).
				Style(styleIconBtn).
				OnHover(prevHovered.Set).
				OnClick(func() { a.StepFrame(false) }).
				Children(func() {
					kubaiLine(kline.ChevronLeft(), 18, withLineHovered(prevHovered))
				})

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
						kubaiLineFill(kline.Pause(), 18, withLineHovered(playHovered), withLineColor(s.Palette.AccentText))
					}, func() {
						kubaiLineFill(kline.Play(), 18, withLineHovered(playHovered), withLineColor(s.Palette.AccentText))
					})
				})

			nextHovered := ui.NewSignal(false)
			ui.Button("").Label("下一帧").Tooltip("下一帧 (→) · 下一关键帧 (Alt+→)").
				Disabled(func() bool { return !hasVideo() }).
				Style(styleIconBtn).
				OnHover(nextHovered.Set).
				OnClick(func() { a.StepFrame(true) }).
				Children(func() {
					kubaiLine(kline.ChevronRight(), 18, withLineHovered(nextHovered))
				})

			ui.Show(func() bool { return a.Mode.Get() == ModeEdit }, func() {
				skipFwdHovered := ui.NewSignal(false)
				ui.Button("").Label("跳转到终点").Tooltip("跳转到终点").
					Disabled(func() bool { return !hasVideo() }).
					Style(styleIconBtn).
					OnHover(skipFwdHovered.Set).
					OnClick(func() {
						if seg, _, ok := a.SelectedSegment(); ok {
							a.StopPlayback()
							a.Seek(seg.End)
						}
					}).Children(func() {
					kubaiLine(kline.SkipForward(), 16, withLineHovered(skipFwdHovered))
				})

				stopHovered := ui.NewSignal(false)
				ui.Button("").Label("停止播放").Tooltip("停止").
					Disabled(func() bool { return !hasVideo() }).
					Style(styleIconBtn).
					OnHover(stopHovered.Set).
					OnClick(func() {
						a.StopPlayback()
						if seg, _, ok := a.SelectedSegment(); ok {
							a.Seek(seg.Start)
						}
					}).Children(func() {
					kubaiLineFill(kline.Stop(), 13, withLineHovered(stopHovered))
				})
			})
		})

		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Justify(s.End), s.MinWidth(176)).Children(func() {
			ui.Show(func() bool { return a.Mode.Get() == ModeCrop }, func() {
				ui.Text(func() string {
					info := a.VideoInfo.Get()
					if info == nil {
						return ""
					}
					seg, _, ok := a.SelectedSegmentTracked()
					if !ok {
						return fmt.Sprintf("源画面 %d × %d", info.Width, info.Height)
					}
					cw, ch := media.EffectiveCropSize(seg.Crop, *info)
					return fmt.Sprintf("源画面 %d × %d · 选区 %d × %d", info.Width, info.Height, cw, ch)
				}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), styleTabular)
			}, func() {
				repeatHovered := ui.NewSignal(false)
				ui.Button("").
					Label("循环播放").
					Tooltip("循环播放").
					Style(styleIconBtn, s.When(a.LoopSegment, s.Of(
						s.Background(s.Palette.Selection),
						s.TextColor(s.Palette.Accent),
					))).
					OnHover(repeatHovered.Set).
					OnClick(func() { a.LoopSegment.Set(!a.LoopSegment.Peek()) }).
					Children(func() {
						kubaiLine(kline.Repeat(), 16,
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
					Style(styleIconBtn, s.When(a.Muted, s.Of(
						s.Background(s.Palette.Selection),
						s.TextColor(s.Palette.Accent),
					))).
					OnHover(muteHovered.Set).
					OnClick(a.ToggleMute).
					Children(func() {
						ui.Show(a.Muted, func() {
							kubaiLine(kline.VolumeX(), 16, withLineHovered(muteHovered), withLineColor(s.Palette.Accent))
						}, func() {
							kubaiLine(kline.Volume2(), 16, withLineHovered(muteHovered))
						})
					})
			})
		})
	})
}

func cropRatioTag(idx int) string {
	switch idx {
	case 1:
		return "原比例"
	case 2:
		return "16:9"
	case 3:
		return "4:3"
	case 4:
		return "1:1"
	case 5:
		return "9:16"
	default:
		return ""
	}
}
