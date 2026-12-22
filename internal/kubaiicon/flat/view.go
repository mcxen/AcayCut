package flat

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type color = s.Color

var defaultBlue = s.Hex("#5A76F2")

func rgb(c color) (int, int, int) { return int(c.R), int(c.G), int(c.B) }

func hex(c color) string { r, g, b := rgb(c); return fmt.Sprintf("#%02X%02X%02X", r, g, b) }

// Options controls how a Kubai line or duotone icon is displayed in MyGo 1.0 UI.
type Options struct {
	Size float32
	// Color is a line icon's stroke color (theme Text by default) or a duotone icon's accent (theme Accent by default).
	// Accepts concrete style.Color or theme tokens such as s.Palette.Text, s.Palette.Accent, s.LightDark(...).
	Color s.Color
	// ColorFunc, when set, dynamically supplies Color and triggers repaint when any signal it reads changes.
	ColorFunc func() s.Color
	// Light is the light tone: a duotone icon's body, or the light parts of a LineDuo icon.
	Light s.Color
	// FillColor is the fill tone for SolidTint line icons.
	FillColor s.Color
	// BadgeColor is the corner badge color; defaults to Color.
	BadgeColor s.Color
	// SemanticBadge inks a line icon's corner badge in its semantic tone (green for add, red for remove).
	SemanticBadge bool
	// Variant selects how a line icon is drawn: Outline by default.
	Variant Variant
	// VariantFunc, when set, dynamically supplies Variant and triggers repaint when any signal it reads changes.
	VariantFunc func() Variant
	// StrokeWidth sets a line icon's stroke width (> 0; defaults to 2).
	StrokeWidth float64
	// Fill is shorthand for Variant: Fill.
	Fill bool
	// Hovered drives the hover animation from a parent control (for example, a button's OnHover signal).
	Hovered ui.Reader[bool]
	// Still disables direct pointer hover on the icon itself; Hovered still drives it when provided.
	Still bool
	// Label names the icon for assistive technology; leave empty for decorative icons inside labelled controls.
	Label string
}

// SVG renders the icon as a static *ui.SVG at rest or hovered end-pose.
func (ic *Icon) SVG(o Options, hovered bool) *ui.SVG {
	var p Player
	p.Set(ic, o.variant(), o.StrokeWidth, hovered, true, time.Time{})
	svg, _ := p.Frame(time.Time{}, ic.paint(o))
	return ui.MustParseSVG(svg)
}

func (ic *Icon) resolveOptions(pt *ui.Painter, o Options, rawColor s.Color, v Variant) Options {
	t := pt.Theme()
	res := o
	res.Variant = v
	isLine := ic.scenes[0].V != ""
	if !rawColor.IsSet() {
		if isLine {
			rawColor = s.Palette.Text
		} else {
			rawColor = s.Palette.Accent
		}
	}
	res.Color = t.Resolve(rawColor)
	if res.Light.IsSet() {
		res.Light = t.Resolve(res.Light)
	}
	if res.FillColor.IsSet() {
		res.FillColor = t.Resolve(res.FillColor)
	}
	if res.BadgeColor.IsSet() {
		res.BadgeColor = t.Resolve(res.BadgeColor)
	}
	return res
}

// View mounts a retained MyGo 1.0 element that plays Kubai's motion on hover while respecting ReduceMotion.
func (ic *Icon) View(o Options) ui.Element {
	size := o.Size
	if size <= 0 {
		size = 24
	}

	var selfHovered *ui.Signal[bool]
	if o.Hovered == nil && !o.Still {
		selfHovered = ui.NewSignal(false)
	}

	box := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true))
	if o.Label != "" {
		box = box.Label(o.Label)
	}
	if selfHovered != nil {
		box = box.OnHover(selfHovered.Set)
	}

	curColor := o.Color
	curVariant := o.variant()
	isHovered := func() bool {
		if o.Hovered != nil {
			return o.Hovered.Peek()
		}
		if selfHovered != nil {
			return selfHovered.Peek()
		}
		return false
	}

	if o.Hovered != nil || selfHovered != nil || o.ColorFunc != nil || o.VariantFunc != nil {
		ui.Effect(func() {
			if o.Hovered != nil {
				o.Hovered.Get()
			}
			if selfHovered != nil {
				selfHovered.Get()
			}
			if o.ColorFunc != nil {
				curColor = o.ColorFunc()
			}
			if o.VariantFunc != nil {
				curVariant = o.VariantFunc()
			}
			box.Repaint()
		})
	}

	var (
		player      Player
		idleSVG     *ui.SVG
		idlePaint   Paint
		idleVariant Variant
		idleWidth   float64
		idleOn      bool
		hasIdleSVG  bool
	)

	return box.Draw(func(pt *ui.Painter, r ui.Rect) {
		now := pt.Now()
		still := pt.ReduceMotion()
		on := isHovered()

		width := StrokeWidth(o.StrokeWidth)
		player.Set(ic, curVariant, width, on, still, now)
		resolved := ic.resolveOptions(pt, o, curColor, curVariant)
		paint := ic.paint(resolved)

		svgBytes, more := player.Frame(now, paint)
		if more {
			hasIdleSVG = false
			pt.AnimationFrame()
			pt.Image(ui.MustParseSVG(svgBytes), r, ui.Contain)
			return
		}
		if !hasIdleSVG || idlePaint != paint || idleVariant != curVariant || idleWidth != width || idleOn != on {
			idleSVG = ui.MustParseSVG(svgBytes)
			idlePaint = paint
			idleVariant = curVariant
			idleWidth = width
			idleOn = on
			hasIdleSVG = true
		}
		pt.Image(idleSVG, r, ui.Contain)
	})
}
