package editor

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/mcxen/AcayCut/internal/media"
)

func effectiveSAR(info media.VideoInfo) float64 {
	if info.SampleAspectRatio > 0 {
		return info.SampleAspectRatio
	}
	return 1.0
}

// previewDisplayDimensions returns the aspect-corrected visual dimensions after applying rotation.
func previewDisplayDimensions(info media.VideoInfo, rotation int) (dispW, dispH float64) {
	srcW := float64(info.Width) * effectiveSAR(info)
	srcH := float64(info.Height)
	rot := media.NormalizeRotationCW(rotation)
	if rot == 90 || rot == 270 {
		return srcH, srcW
	}
	return srcW, srcH
}

// previewImageRect computes the displayed video frame rect inside bounds (with optional padding),
// accounting for segment rotation.
func previewImageRect(bounds ui.Rect, pad float32, info media.VideoInfo, rotation int) ui.Rect {
	if info.Width <= 0 || info.Height <= 0 || bounds.W <= 0 || bounds.H <= 0 {
		return ui.Rect{}
	}
	availW := float64(bounds.W - pad*2)
	availH := float64(bounds.H - pad*2)
	if availW <= 0 || availH <= 0 {
		return ui.Rect{}
	}
	dispW, dispH := previewDisplayDimensions(info, rotation)
	if dispW <= 0 || dispH <= 0 {
		return ui.Rect{}
	}
	scale := math.Min(availW/dispW, availH/dispH)
	dw := float32(dispW * scale)
	dh := float32(dispH * scale)
	return ui.Rect{
		X: bounds.X + (bounds.W-dw)/2,
		Y: bounds.Y + (bounds.H-dh)/2,
		W: dw,
		H: dh,
	}
}

// previewVideoTransforms builds the exact ordered mygo Transforms (rotate + fit-scale first,
// then post-rotation horizontal mirror) so the preview matches FFmpeg's filter order and
// aligns pixel-for-pixel with previewImageRect.
func previewVideoTransforms(stageSize ui.Size, pad float32, info *media.VideoInfo, rotation int, mirror bool) []s.Transform {
	rot := media.NormalizeRotationCW(rotation)
	if rot == 0 && !mirror {
		return nil
	}
	scale := float64(1.0)
	if info != nil && info.Width > 0 && info.Height > 0 && (rot == 90 || rot == 270) {
		srcW := float64(info.Width) * effectiveSAR(*info)
		srcH := float64(info.Height)
		availW := float64(stageSize.Width - pad*2)
		availH := float64(stageSize.Height - pad*2)
		if availW > 1 && availH > 1 && srcW > 0 && srcH > 0 {
			unrotScale := math.Min(availW/srcW, availH/srcH)
			rotFitScale := math.Min(availW/srcH, availH/srcW)
			if unrotScale > 0 {
				scale = rotFitScale / unrotScale
			}
		} else if srcW > 0 && srcH > 0 {
			scale = math.Min(srcW, srcH) / math.Max(srcW, srcH)
		}
	}
	var list []s.Transform
	if rot != 0 || math.Abs(scale-1) > 1e-4 {
		list = append(list, s.Transform{
			Rotate: float32(rot),
			Scale:  float32(scale),
		})
	}
	if mirror {
		list = append(list, s.Transform{
			ScaleX: -1,
			ScaleY: 1,
		})
	}
	return list
}

// sourcePointToDisplay maps normalized source coordinates (u,v) in [0,1]^2 through CW rotation
// and post-rotation horizontal mirror to normalized display coordinates.
func sourcePointToDisplay(u, v float64, rotation int, mirror bool) (du, dv float64) {
	var ru, rv float64
	switch media.NormalizeRotationCW(rotation) {
	case 90:
		ru, rv = 1-v, u
	case 180:
		ru, rv = 1-u, 1-v
	case 270:
		ru, rv = v, 1-u
	default:
		ru, rv = u, v
	}
	if mirror {
		ru = 1 - ru
	}
	return clampF(ru, 0, 1), clampF(rv, 0, 1)
}

// displayPointToSource is the exact inverse of sourcePointToDisplay.
func displayPointToSource(du, dv float64, rotation int, mirror bool) (u, v float64) {
	ru, rv := du, dv
	if mirror {
		ru = 1 - ru
	}
	switch media.NormalizeRotationCW(rotation) {
	case 90:
		u, v = rv, 1-ru
	case 180:
		u, v = 1-ru, 1-rv
	case 270:
		u, v = 1-rv, ru
	default:
		u, v = ru, rv
	}
	return clampF(u, 0, 1), clampF(v, 0, 1)
}

// sourceCropToDisplay transforms a CropRect from source space into rotated/mirrored display space.
func sourceCropToDisplay(crop media.CropRect, rotation int, mirror bool) media.CropRect {
	crop = crop.Clamp()
	x0, y0 := sourcePointToDisplay(crop.X, crop.Y, rotation, mirror)
	x1, y1 := sourcePointToDisplay(crop.Right(), crop.Bottom(), rotation, mirror)
	left := math.Min(x0, x1)
	top := math.Min(y0, y1)
	right := math.Max(x0, x1)
	bottom := math.Max(y0, y1)
	return media.CropRect{X: left, Y: top, W: right - left, H: bottom - top}.Clamp()
}

// displayCropToSource transforms a CropRect from rotated/mirrored display space back to source space.
func displayCropToSource(dispCrop media.CropRect, rotation int, mirror bool) media.CropRect {
	dispCrop = dispCrop.Clamp()
	x0, y0 := displayPointToSource(dispCrop.X, dispCrop.Y, rotation, mirror)
	x1, y1 := displayPointToSource(dispCrop.Right(), dispCrop.Bottom(), rotation, mirror)
	left := math.Min(x0, x1)
	top := math.Min(y0, y1)
	right := math.Max(x0, x1)
	bottom := math.Max(y0, y1)
	return media.CropRect{X: left, Y: top, W: right - left, H: bottom - top}.Clamp()
}

func cropToScreenRect(dispCrop media.CropRect, img ui.Rect) ui.Rect {
	return ui.Rect{
		X: img.X + float32(dispCrop.X)*img.W,
		Y: img.Y + float32(dispCrop.Y)*img.H,
		W: float32(dispCrop.W) * img.W,
		H: float32(dispCrop.H) * img.H,
	}
}

// FormatCropOverlayLabel formats the W×H dimension, optional aspect tag, and rotation badge
// shown on the video preview stage in both interactive Crop mode and readonly overlays.
func FormatCropOverlayLabel(seg media.ClipSegment, info *media.VideoInfo, aspectIdx int, readonly bool) string {
	outW, outH := EffectiveOutputSize(seg.Crop, info, seg.Rotation)
	if outW <= 0 || outH <= 0 {
		return ""
	}
	isCropped := !seg.Crop.IsFull()
	var label string
	if readonly {
		if isCropped {
			label = fmt.Sprintf("裁剪 %d × %d", outW, outH)
			if ratioTag := cropRatioTag(aspectIdx); ratioTag != "" {
				label += " · " + ratioTag
			}
		} else {
			label = fmt.Sprintf("%d × %d", outW, outH)
		}
	} else {
		label = fmt.Sprintf("%d × %d", outW, outH)
		if ratioTag := cropRatioTag(aspectIdx); ratioTag != "" {
			label += " · " + ratioTag
		}
	}
	if rot := media.NormalizeRotationCW(seg.Rotation); rot != 0 {
		label += " · " + RotationBadgeText(rot)
	}
	return label
}

// drawReadonlyCropOverlay paints a non-interactive visual crop frame + W×H dimension pill
// over the displayed video frame (used in Edit when cropped/rotated, and in Compress/Slim modes).
func drawReadonlyCropOverlay(p *ui.Painter, bounds ui.Rect, pad float32, info media.VideoInfo, seg media.ClipSegment, aspectIdx int, showWhenFull bool) {
	isCropped := !seg.Crop.IsFull()
	if !isCropped && !showWhenFull {
		return
	}
	img := previewImageRect(bounds, pad, info, seg.Rotation)
	if img.W <= 0 || img.H <= 0 {
		return
	}
	dispCrop := sourceCropToDisplay(seg.Crop, seg.Rotation, seg.Mirror)
	cr := cropToScreenRect(dispCrop, img)

	if isCropped {
		shade := s.RGBA(0, 0, 0, 0.50)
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

		// Subtle dark halo behind the white border so it stays readable on bright scenes.
		p.Border(cr, s.RGBA(0, 0, 0, 0.45), 3.2, 1)
		p.Border(cr, s.RGBA(255, 255, 255, 0.94), 1.6, 1)

		// Crisp accent corner brackets.
		cLen := float32(math.Min(14, math.Min(float64(cr.W), float64(cr.H))*0.25))
		if cLen >= 4 {
			cCol := s.Palette.Accent
			const cw = float32(2.5)
			p.Line(cr.X, cr.Y, cr.X+cLen, cr.Y, cw, cCol)
			p.Line(cr.X, cr.Y, cr.X, cr.Y+cLen, cw, cCol)
			p.Line(cr.X+cr.W-cLen, cr.Y, cr.X+cr.W, cr.Y, cw, cCol)
			p.Line(cr.X+cr.W, cr.Y, cr.X+cr.W, cr.Y+cLen, cw, cCol)
			p.Line(cr.X, cr.Y+cr.H, cr.X+cLen, cr.Y+cr.H, cw, cCol)
			p.Line(cr.X, cr.Y+cr.H-cLen, cr.X, cr.Y+cr.H, cw, cCol)
			p.Line(cr.X+cr.W-cLen, cr.Y+cr.H, cr.X+cr.W, cr.Y+cr.H, cw, cCol)
			p.Line(cr.X+cr.W, cr.Y+cr.H-cLen, cr.X+cr.W, cr.Y+cr.H, cw, cCol)
		}
	} else {
		p.Border(cr, s.RGBA(255, 255, 255, 0.32), 1, 1)
	}

	label := FormatCropOverlayLabel(seg, &info, aspectIdx, true)
	if label == "" {
		return
	}

	layout := p.ShapeText(label, s.Of(s.FontSize(11), s.FontWeight(s.Semibold), styleTabular), 0)
	bw := layout.Width + 16
	bh := layout.Height + 8
	bx := cr.X + cr.W - bw - 8
	by := cr.Y + cr.H - bh - 8
	if bx < img.X+6 {
		bx = img.X + 6
	}
	if by < img.Y+6 {
		by = img.Y + 6
	}
	pillBg := colorStagePill
	pillTxt := s.RGB(255, 255, 255)
	pillBorder := s.RGBA(255, 255, 255, 0.20)
	if isCropped {
		pillBg = s.Palette.Accent.Alpha(0.92)
		pillTxt = s.Palette.AccentText
		pillBorder = s.RGBA(255, 255, 255, 0.28)
	}
	pr := ui.Rect{X: bx, Y: by, W: bw, H: bh}
	p.Fill(pr, pillBg, 999)
	p.Border(pr, pillBorder, 1, 999)
	p.Text(layout, bx+8, by+4, pillTxt)
}
