package editor

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	kkubai "github.com/mcxen/AcayCut/internal/kubaiicon/kubai"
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
	c := ui.Current()
	vibrant := c.Vibrancy()
	var stageEl ui.Element
	cursorSig := ui.NewSignal(s.CursorDefault)

	var (
		dragging       bool
		gesture        cropGesture
		anchor         [2]float64
		beforeDispCrop media.CropRect
		beforeSrcCrop  media.CropRect
		dragRot        int
		dragMirror     bool
	)

	stageInsets := func(cropActive bool) (side, top, bottom float32) {
		if cropActive {
			return 18, 18, 56
		}
		return 12, 12, 12
	}

	imageRectOf := func(bounds ui.Rect, rot int) ui.Rect {
		info := a.VideoInfo.Peek()
		if info == nil || info.Width <= 0 || info.Height <= 0 || bounds.W <= 0 || bounds.H <= 0 {
			return ui.Rect{}
		}
		padSide, padTop, padBottom := stageInsets(a.IsCropActivePeek())
		availW := bounds.W - padSide*2
		availH := bounds.H - padTop - padBottom
		if availW <= 0 || availH <= 0 {
			return ui.Rect{}
		}
		dispW, dispH := previewDisplayDimensions(*info, rot)
		if dispW <= 0 || dispH <= 0 {
			return ui.Rect{}
		}
		scale := math.Min(float64(availW)/dispW, float64(availH)/dispH)
		dw := float32(dispW * scale)
		dh := float32(dispH * scale)
		return ui.Rect{
			X: bounds.X + padSide + (availW-dw)/2,
			Y: bounds.Y + padTop + (availH-dh)/2,
			W: dw,
			H: dh,
		}
	}

	toDisplay := func(x, y float32, img ui.Rect) [2]float64 {
		if img.W <= 0 || img.H <= 0 {
			return [2]float64{0, 0}
		}
		u := clampF(float64(x-img.X)/float64(img.W), 0, 1)
		v := clampF(float64(y-img.Y)/float64(img.H), 0, 1)
		return [2]float64{u, v}
	}

	hitTestCrop := func(x, y float32, img ui.Rect, dispCrop media.CropRect) cropGesture {
		if img.W <= 0 || img.H <= 0 {
			return cropNone
		}
		if dispCrop.IsFull() {
			return cropDraw
		}
		cr := cropToScreenRect(dispCrop, img)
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

	makeCropRect := func(start, end [2]float64, rot int) media.CropRect {
		x1 := math.Min(start[0], end[0])
		x2 := math.Max(start[0], end[0])
		y1 := math.Min(start[1], end[1])
		y2 := math.Max(start[1], end[1])
		ratio := a.AspectRatioValue()
		info := a.VideoInfo.Peek()
		if ratio > 0 && info != nil && info.Width > 0 && info.Height > 0 {
			dispW, dispH := previewDisplayDimensions(*info, rot)
			normAspect := ratio * dispH / math.Max(1, dispW)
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

	resizeCrop := func(g cropGesture, cur [2]float64, rot int) media.CropRect {
		ratio := a.AspectRatioValue()
		info := a.VideoInfo.Peek()
		normAspect := 0.0
		if ratio > 0 && info != nil && info.Width > 0 && info.Height > 0 {
			dispW, dispH := previewDisplayDimensions(*info, rot)
			normAspect = ratio * dispH / math.Max(1, dispW)
		}
		switch g {
		case cropTL:
			return makeCropRect([2]float64{beforeDispCrop.Right(), beforeDispCrop.Bottom()}, cur, rot)
		case cropTR:
			return makeCropRect([2]float64{beforeDispCrop.X, beforeDispCrop.Bottom()}, cur, rot)
		case cropBL:
			return makeCropRect([2]float64{beforeDispCrop.Right(), beforeDispCrop.Y}, cur, rot)
		case cropBR:
			return makeCropRect([2]float64{beforeDispCrop.X, beforeDispCrop.Y}, cur, rot)
		case cropLeft:
			left := clampF(cur[0], 0, beforeDispCrop.Right()-0.02)
			w := beforeDispCrop.Right() - left
			if normAspect > 0 {
				h := w / normAspect
				cy := beforeDispCrop.Y + beforeDispCrop.H/2
				return media.CropRect{X: left, Y: clampF(cy-h/2, 0, math.Max(0, 1-h)), W: w, H: math.Min(1, h)}.Clamp()
			}
			return media.CropRect{X: left, Y: beforeDispCrop.Y, W: w, H: beforeDispCrop.H}.Clamp()
		case cropRight:
			right := clampF(cur[0], beforeDispCrop.X+0.02, 1)
			w := right - beforeDispCrop.X
			if normAspect > 0 {
				h := w / normAspect
				cy := beforeDispCrop.Y + beforeDispCrop.H/2
				return media.CropRect{X: beforeDispCrop.X, Y: clampF(cy-h/2, 0, math.Max(0, 1-h)), W: w, H: math.Min(1, h)}.Clamp()
			}
			return media.CropRect{X: beforeDispCrop.X, Y: beforeDispCrop.Y, W: w, H: beforeDispCrop.H}.Clamp()
		case cropTop:
			top := clampF(cur[1], 0, beforeDispCrop.Bottom()-0.02)
			h := beforeDispCrop.Bottom() - top
			if normAspect > 0 {
				w := h * normAspect
				cx := beforeDispCrop.X + beforeDispCrop.W/2
				return media.CropRect{X: clampF(cx-w/2, 0, math.Max(0, 1-w)), Y: top, W: math.Min(1, w), H: h}.Clamp()
			}
			return media.CropRect{X: beforeDispCrop.X, Y: top, W: beforeDispCrop.W, H: h}.Clamp()
		case cropBottom:
			bottom := clampF(cur[1], beforeDispCrop.Y+0.02, 1)
			h := bottom - beforeDispCrop.Y
			if normAspect > 0 {
				w := h * normAspect
				cx := beforeDispCrop.X + beforeDispCrop.W/2
				return media.CropRect{X: clampF(cx-w/2, 0, math.Max(0, 1-w)), Y: beforeDispCrop.Y, W: math.Min(1, w), H: h}.Clamp()
			}
			return media.CropRect{X: beforeDispCrop.X, Y: beforeDispCrop.Y, W: beforeDispCrop.W, H: h}.Clamp()
		default:
			return beforeDispCrop
		}
	}

	ui.Effect(func() {
		a.IsCropActive()
		a.CropVersion.Get()
		a.CropAspectIdx.Get()
		a.VideoInfo.Get()
		a.SelectedID.Get()
		a.Segments.Get()
		if stageEl.Valid() {
			stageEl.Size().Get()
		}
		stageEl.Repaint()
	})
	ui.Box().Ref(&stageEl).Focusable().
		Style(
			styleStage,
			s.When(vibrant.Get, s.Background(s.Transparent)),
			s.Cursor(cursorSig),
		).
		Draw(func(p *ui.Painter, r ui.Rect) {
			isVibrant := vibrant.Peek()
			tileColor := colorCheckerB
			if isVibrant {
				tileColor = colorCheckerVibrant
			} else {
				p.Fill(r, colorCheckerA, 0)
			}
			const cell = float32(14)
			cols := int(math.Ceil(float64(r.W / cell)))
			rows := int(math.Ceil(float64(r.H / cell)))
			for row := 0; row < rows; row++ {
				y := r.Y + float32(row)*cell
				h := min(cell, r.Y+r.H-y)
				startCol := row % 2
				for col := startCol; col < cols; col += 2 {
					x := r.X + float32(col)*cell
					w := min(cell, r.X+r.W-x)
					p.Fill(ui.Rect{X: x, Y: y, W: w, H: h}, tileColor, 0)
				}
			}
		}).
		OnPointerMove(func(x, y float32) {
			if !a.IsCropActivePeek() || a.VideoInfo.Peek() == nil {
				cursorSig.Set(s.CursorDefault)
				return
			}
			seg, _, ok := a.SelectedSegment()
			if !ok {
				cursorSig.Set(s.CursorDefault)
				return
			}
			b := stageEl.Bounds()
			img := imageRectOf(ui.Rect{W: b.W, H: b.H}, seg.Rotation)
			if x < img.X || x > img.X+img.W || y < img.Y || y > img.Y+img.H {
				cursorSig.Set(s.CursorDefault)
				return
			}
			dispCrop := sourceCropToDisplay(seg.Crop, seg.Rotation, seg.Mirror)
			cursorSig.Set(cursorForGesture(hitTestCrop(x, y, img, dispCrop)))
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if !a.IsCropActivePeek() || a.VideoInfo.Peek() == nil {
				return
			}
			b := stageEl.Bounds()
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 || dragging {
					return
				}
				seg, _, ok := a.SelectedSegment()
				if !ok {
					return
				}
				img := imageRectOf(ui.Rect{W: b.W, H: b.H}, seg.Rotation)
				if img.W <= 0 || img.H <= 0 {
					return
				}
				if ev.X < img.X-12 || ev.X > img.X+img.W+12 || ev.Y < img.Y-12 || ev.Y > img.Y+img.H+12 {
					return
				}
				a.StopPlayback()
				stageEl.Focus()
				a.BeginEditTransaction()
				dragging = true
				dragRot = seg.Rotation
				dragMirror = seg.Mirror
				beforeSrcCrop = seg.Crop
				beforeDispCrop = sourceCropToDisplay(seg.Crop, dragRot, dragMirror)
				anchor = toDisplay(ev.X, ev.Y, img)
				gesture = hitTestCrop(ev.X, ev.Y, img, beforeDispCrop)
				cursorSig.Set(cursorForGesture(gesture))
			case ui.PointerMove:
				if !dragging {
					return
				}
				img := imageRectOf(ui.Rect{W: b.W, H: b.H}, dragRot)
				if img.W <= 0 || img.H <= 0 {
					return
				}
				cur := toDisplay(ev.X, ev.Y, img)
				var nextDisp media.CropRect
				switch gesture {
				case cropMove:
					dx := cur[0] - anchor[0]
					dy := cur[1] - anchor[1]
					nx := clampF(beforeDispCrop.X+dx, 0, 1-beforeDispCrop.W)
					ny := clampF(beforeDispCrop.Y+dy, 0, 1-beforeDispCrop.H)
					nextDisp = media.CropRect{X: nx, Y: ny, W: beforeDispCrop.W, H: beforeDispCrop.H}
				case cropDraw:
					nextDisp = makeCropRect(anchor, cur, dragRot)
				default:
					nextDisp = resizeCrop(gesture, cur, dragRot)
				}
				a.SetSelectedCrop(displayCropToSource(nextDisp, dragRot, dragMirror))
			case ui.PointerRelease, ui.PointerCancel:
				if dragging {
					if ev.Kind == ui.PointerCancel {
						a.SetSelectedCrop(beforeSrcCrop)
					}
					a.EndEditTransaction(ev.Kind == ui.PointerCancel)
				}
				dragging = false
				gesture = cropNone
			}
		}).
		OnKey(func(ev ui.KeyEvent) bool {
			if !a.IsCropActivePeek() {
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
				a.SetSelectedCrop(beforeSrcCrop)
				a.EndEditTransaction(true)
				return true
			}
			stepPx := 1.0
			if ev.Mods&ui.Shift != 0 {
				stepPx = 10.0
			}
			dispW, dispH := previewDisplayDimensions(*info, seg.Rotation)
			dx, dy := 0.0, 0.0
			switch ev.Key {
			case ui.KeyLeft:
				dx = -stepPx / math.Max(1, dispW)
			case ui.KeyRight:
				dx = stepPx / math.Max(1, dispW)
			case ui.KeyUp:
				dy = -stepPx / math.Max(1, dispH)
			case ui.KeyDown:
				dy = stepPx / math.Max(1, dispH)
			default:
				return false
			}
			dispCrop := sourceCropToDisplay(seg.Crop, seg.Rotation, seg.Mirror)
			if dispCrop.IsFull() {
				return false
			}
			nx := clampF(dispCrop.X+dx, 0, 1-dispCrop.W)
			ny := clampF(dispCrop.Y+dy, 0, 1-dispCrop.H)
			a.pushUndoTag("crop-nudge")
			nextDisp := media.CropRect{X: nx, Y: ny, W: dispCrop.W, H: dispCrop.H}
			a.SetSelectedCrop(displayCropToSource(nextDisp, seg.Rotation, seg.Mirror))
			return true
		}).
		DrawOver(func(p *ui.Painter, r ui.Rect) {
			info := a.VideoInfo.Peek()
			seg, _, ok := a.SelectedSegment()
			if info == nil || !ok {
				return
			}
			if !a.IsCropActivePeek() {
				showWhenFull := seg.Rotation != 0 || a.RightDrawerPeek() == DrawerCompress
				drawReadonlyCropOverlay(p, r, 12, *info, seg, a.CropAspectIdx.Peek(), showWhenFull)
				return
			}
			img := imageRectOf(r, seg.Rotation)
			if img.W <= 0 || img.H <= 0 {
				return
			}
			dispCrop := sourceCropToDisplay(seg.Crop, seg.Rotation, seg.Mirror)
			cr := cropToScreenRect(dispCrop, img)

			if !seg.Crop.IsFull() {
				shade := s.RGBA(8, 10, 14, 0.58)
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

			gridCol := s.RGBA(255, 255, 255, 0.30)
			for i := 1; i < 3; i++ {
				gx := cr.X + cr.W*float32(i)/3
				gy := cr.Y + cr.H*float32(i)/3
				p.Line(gx, cr.Y, gx, cr.Y+cr.H, 1, gridCol)
				p.Line(cr.X, gy, cr.X+cr.W, gy, 1, gridCol)
			}

			p.Border(cr, s.RGBA(0, 0, 0, 0.45), 3.4, 1)
			p.Border(cr, s.RGB(255, 255, 255), 2, 1)

			// VidCrop-style crisp circular handles on corners + subtle edge midpoint dots
			corners := [4][2]float32{
				{cr.X, cr.Y},
				{cr.X + cr.W, cr.Y},
				{cr.X, cr.Y + cr.H},
				{cr.X + cr.W, cr.Y + cr.H},
			}
			const cornerD = float32(10)
			for _, h := range corners {
				hr := ui.Rect{X: h[0] - cornerD/2, Y: h[1] - cornerD/2, W: cornerD, H: cornerD}
				p.Fill(hr, s.RGB(255, 255, 255), 999)
				p.Border(hr, s.RGBA(18, 22, 28, 0.72), 1.5, 999)
			}
			edges := [4][2]float32{
				{cr.X + cr.W/2, cr.Y},
				{cr.X, cr.Y + cr.H/2},
				{cr.X + cr.W, cr.Y + cr.H/2},
				{cr.X + cr.W/2, cr.Y + cr.H},
			}
			const edgeD = float32(7)
			for _, h := range edges {
				hr := ui.Rect{X: h[0] - edgeD/2, Y: h[1] - edgeD/2, W: edgeD, H: edgeD}
				p.Fill(hr, s.RGBA(255, 255, 255, 0.92), 999)
				p.Border(hr, s.RGBA(18, 22, 28, 0.55), 1, 999)
			}

			badgeText := FormatCropOverlayLabel(seg, info, a.CropAspectIdx.Peek(), false)
			if badgeText == "" {
				return
			}
			layout := p.ShapeText(badgeText, s.Of(s.FontSize(11), s.FontWeight(s.Semibold), styleTabular), 0)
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
			pr := ui.Rect{X: bx, Y: by, W: bw, H: bh}
			p.Fill(pr, s.Palette.Accent.Alpha(0.94), 999)
			p.Border(pr, s.RGBA(255, 255, 255, 0.28), 1, 999)
			p.Text(layout, bx+8, by+4, s.Palette.AccentText)
		}).
		Children(func() {
			ui.Show(func() bool { return a.VideoInfo.Get() == nil }, func() {
				ui.Column().Style(
					s.Width(s.Fill), s.Height(s.Fill),
					s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
				).Children(func() {
					kubaiLayered(kkubai.Film(), 44, kkubai.Soft, true, nil)
					ui.Show(func() bool { return a.InputPath.Get() != "" }, func() {
						ui.Text("正在读取视频元数据…").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
					}, func() {
						ui.Text("拖入视频文件或点击打开").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						ui.PrimaryButton("打开视频").Style(stylePrimaryCTA).OnClick(a.OpenVideoDialog)
					})
				})
			}, func() {
				ui.Box().Style(
					s.Width(s.Fill), s.Height(s.Fill),
					s.Align(s.Center), s.Justify(s.Center),
					s.Dynamic(func() s.Attr {
						if a.IsCropActive() {
							return s.Padding(18, 18, 56, 18)
						}
						return s.Padding(12)
					}),
				).Children(func() {
					videoPose := ui.Transforms(func() []s.Transform {
						seg, _, ok := a.SelectedSegmentTracked()
						if !ok {
							return nil
						}
						var sz ui.Size
						if stageEl.Valid() {
							sz = stageEl.Size().Get()
						}
						padSide, padTop, padBottom := stageInsets(a.IsCropActive())
						inner := ui.Size{
							Width:  float32(math.Max(0, float64(sz.Width-padSide*2))),
							Height: float32(math.Max(0, float64(sz.Height-padTop-padBottom))),
						}
						return previewVideoTransforms(inner, 0, a.VideoInfo.Get(), seg.Rotation, seg.Mirror)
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
								ui.Text("正在加载画面预览…").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
							})
						}, func() {
							ui.Image(func() ui.ImageSource {
								return a.FallbackFrame.Get()
							}).Fit(ui.Contain).Label("视频预览").
								Style(s.Width(s.Fill), s.Height(s.Fill), videoPose)
						})
					})
				})

				// Contextual top-left pill only when actively previewing concatenated export result
				ui.Show(func() bool {
					return !a.IsCropActive() && a.RightDrawerGet() != DrawerCompress && a.PreviewResultMode.Get() && a.IsPlaying.Get()
				}, func() {
					ui.Row().PassThrough(true).Style(
						s.Position(s.Absolute), s.Top(12), s.Left(12),
						s.Padding(4, 10), s.Radius(999),
						s.Background(colorStagePill),
					).Children(func() {
						ui.Text(func() string {
							plan := a.EffectiveExportSegmentsTracked()
							idx := a.PreviewSegIndex.Get()
							if len(plan) > 0 && idx >= 0 && idx < len(plan) {
								cur := plan[idx]
								return fmt.Sprintf("预览结果 %d/%d · %s – %s", idx+1, len(plan), media.FormatShortTime(cur.Start), media.FormatShortTime(cur.End))
							}
							return "预览结果"
						}).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.RGB(255, 255, 255)), s.SingleLine(true), styleTabular)
					})
				})

				// Floating Crop Aspect Capsule overlaid cleanly at bottom center of the stage
				ui.Show(a.IsCropActive, func() {
					a.renderFloatingCropBar()
				})
			})
		})

	ui.Effect(func() {
		a.Mode.Get()
		a.CropVersion.Get()
		a.CropAspectIdx.Get()
		a.VideoInfo.Get()
		a.SelectedID.Get()
		a.Segments.Get()
		if stageEl.Valid() {
			stageEl.Size().Get()
		}
		stageEl.Repaint()
	})
}

func (a *AppState) renderFloatingCropBar() {
	presets := []struct {
		idx   int
		label string
	}{
		{0, "自由"},
		{1, "原比例"},
		{2, "16:9"},
		{3, "4:3"},
		{4, "1:1"},
		{5, "9:16"},
	}

	ui.Row().Style(
		s.Position(s.Absolute), s.Bottom(10), s.Left(8), s.Right(8),
		s.Justify(s.Center), s.ZIndex(10),
	).PassThrough(true).Children(func() {
		ui.Row().
			Style(
				s.MaxWidth(s.Fill), s.Wrap(true), s.Justify(s.Center),
				s.Padding(5, 8), s.Gap(2), s.Align(s.Center), s.Radius(18),
				s.Background(s.Transparent),
			).
			Material(glass.Glass{Style: glass.Regular}).
			Children(func() {
				aspectSeg := ui.SegmentedBase(a.CropAspectIdx)
				aspectSeg.Group.Label("选区比例").
					Style(s.Gap(2), s.Align(s.Center), s.Wrap(true), s.Justify(s.Center)).
					OnChange(func() { a.ApplyAspectPreset(a.CropAspectIdx.Peek()) }).
					Children(func() {
						for _, preset := range presets {
							p := preset
							aspectSeg.Segment().
								Label(p.label).
								Style(styleFloatingRatioBtn).
								Children(func() { ui.Text(p.label).Style(s.NoWrap(true)) })
						}
					})

				ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.Palette.Border), s.Margin(0, 3))

				ui.Button("").Label("自动去黑边").Tooltip("自动检测黑边并生成可视化裁剪选区").
					Disabled(func() bool { return a.DetectingCrop.Get() }).
					Style(styleFloatingRatioBtn).
					OnClick(a.AutoDetectCrop).
					Children(func() {
						ui.Text(func() string {
							if a.DetectingCrop.Get() {
								return "检测中…"
							}
							return "去黑边"
						}).Style(s.NoWrap(true))
					})

				ui.Button("重置").Label("重置选区").Tooltip("重置选区为完整画面").
					Disabled(func() bool {
						if a.DetectingCrop.Get() || a.ExportRunning.Get() {
							return true
						}
						seg, _, ok := a.SelectedSegmentTracked()
						return !ok || seg.Crop.IsFull()
					}).
					Style(styleFloatingRatioBtn).
					OnClick(a.ResetCrop)

				ui.Show(func() bool { return len(a.Assets.Get()) > 1 }, func() {
					ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.Palette.Border), s.Margin(0, 3))
					ui.Button(func() string {
						if a.SharedCrop.Get() {
							return "已同步"
						}
						return "同步比例"
					}).Label("同步裁剪比例到其他视频").Tooltip("将当前裁剪比例同步适配到队列中的其他视频").
						Style(
							styleFloatingRatioBtn,
							s.When(a.SharedCrop, s.Of(
								s.Background(s.Palette.Accent.Alpha(0.24)),
								s.TextColor(s.LightDark(s.Palette.Accent, s.Hex("#93C5FD"))),
								s.FontWeight(s.Semibold),
							)),
						).
						OnClick(func() {
							a.SharedCrop.Set(!a.SharedCrop.Peek())
							a.SyncCropNow()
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
