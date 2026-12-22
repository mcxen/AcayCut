// Package kubai is Kubai layered animated icons ported to MyGo 1.0 retained UI.
// Based on github.com/kubai087/kubai-icons/packages/mygo v0.30.0 (MIT).
package kubai

import (
	"image"
	"math"
	"strconv"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Variant is the look of an icon.
type Variant uint8

const (
	// Color is the default look: the accent at full strength, with white marks.
	Color Variant = iota
	// Soft is the clear look: fills lifted toward white, outlines a step deeper, white marks turned deep.
	Soft
)

// Options says how View shows an icon.
type Options struct {
	// Size is the side of the icon's canvas in DIPs; 24 when 0.
	Size float32
	// Color is the accent every colour of the icon derives from; theme Accent when unset.
	Color s.Color
	// ColorFunc, when set, dynamically supplies Color.
	ColorFunc func() s.Color
	// Variant is Color or Soft.
	Variant Variant
	// BadgeColor is the ink of a corner badge's disc; each badge's dark grey when unset.
	BadgeColor s.Color
	// SemanticBadge inks a corner badge in its own meaning's colour, green for add and red for remove.
	SemanticBadge bool
	// Hovered drives hover motion from a parent control (such as a button's OnHover signal).
	Hovered ui.Reader[bool]
	// Still keeps the icon at rest whatever the pointer does; Hovered still moves it.
	Still bool
	// Active drives toggle motion for toggleable icons.
	Active ui.Reader[bool]
	// NoShadow leaves out the drop shadow.
	NoShadow bool
	// Label names the icon for assistive technology; empty for decorative icons.
	Label string
}

// Motion is the curve every icon moves along, upstream's 460 ms on cubic-bezier(.22, 1, .36, 1).
var Motion = ui.Animation{Duration: 460 * time.Millisecond, Ease: ui.CubicBezier(0.22, 1, 0.36, 1)}

// Icon is one layered Kubai icon.
type Icon struct {
	name      string
	tone      string
	tap       bool
	templates []template
	tracks    []track

	mu      sync.Mutex
	cache   map[frameKey]*ui.SVG
	fills   map[fillKey]*template
	bitmaps map[bitmapKey]*ui.Bitmap
	last    *ui.Bitmap
}

func (ic *Icon) Name() string { return ic.name }
func (ic *Icon) Tap() bool    { return ic.tap }
func (ic *Icon) Tone() string { return ic.tone }

const (
	canvas = 31
	pad    = 2.5
	side   = canvas + 2*pad
)

const svgHead = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-2.5 -5.5 36 36" width="36" height="36" fill="none">`

type frameKey struct {
	p    paint
	v, a uint16
	out  bool
}

const cacheMax = 256

func newFrameKey(p paint, v, a float64, out bool) frameKey {
	return frameKey{p: p, v: uint16(v*1024 + 0.5), a: uint16(a*1024 + 0.5), out: out}
}

func (ic *Icon) frame(p paint, v, a float64, out bool) *ui.SVG {
	k := newFrameKey(p, v, a, out)
	ic.mu.Lock()
	svg := ic.cache[k]
	ic.mu.Unlock()
	if svg != nil {
		return svg
	}
	svg = ui.MustParseSVG([]byte(svgHead + whole(ic.markup(p, k)) + "</svg>"))
	ic.mu.Lock()
	if ic.cache == nil || len(ic.cache) >= cacheMax {
		ic.cache = make(map[frameKey]*ui.SVG)
	}
	ic.cache[k] = svg
	ic.mu.Unlock()
	return svg
}

func (ic *Icon) markup(p paint, k frameKey) string {
	v, a := float64(k.v)/1024, float64(k.a)/1024
	ps := ic.pose(v, 0, k.out)
	if ic.tap && a > 0 {
		pa := ic.pose(v, 1, k.out)
		switch {
		case a >= 1:
			ps = pa
		case pa.t == ps.t:
			ps = pose{t: ps.t, slots: lerp(ps.slots, pa.slots, a)}
		case a >= 0.5:
			ps = pa
		}
	}
	return ic.filled(p, ps.t).render(ps.slots)
}

type layerSVG struct {
	svg    *ui.SVG
	shadow bool
}

func (ic *Icon) layers(p paint, k frameKey) []layerSVG {
	defs, ls := splitLayers(ic.markup(p, k))
	out := make([]layerSVG, 0, len(ls))
	for _, l := range ls {
		if l.body == "" {
			continue
		}
		out = append(out, layerSVG{ui.MustParseSVG([]byte(svgHead + defs + l.body + "</svg>")), l.shadow})
	}
	return out
}

type bitmapKey struct {
	frameKey
	px     int
	shadow bool
}

const bitmapMax = 96

func (ic *Icon) cached(k bitmapKey) *ui.Bitmap {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	return ic.bitmaps[k]
}

var budget struct {
	mu     sync.Mutex
	window time.Time
	spent  time.Duration
}

var budgetPerFrame = 8 * time.Millisecond

const budgetWindow = 12 * time.Millisecond

func overBudget() bool {
	budget.mu.Lock()
	defer budget.mu.Unlock()
	if now := time.Now(); now.Sub(budget.window) > budgetWindow {
		budget.window, budget.spent = now, 0
	}
	return budget.spent >= budgetPerFrame
}

func spend(d time.Duration) {
	budget.mu.Lock()
	budget.spent += d
	budget.mu.Unlock()
}

func (ic *Icon) bitmap(p paint, v, a float64, out bool, px int, shadow bool) *ui.Bitmap {
	k := bitmapKey{newFrameKey(p, v, a, out), px, shadow}
	ic.mu.Lock()
	b := ic.bitmaps[k]
	ic.mu.Unlock()
	if b != nil {
		return b
	}
	var img *image.RGBA
	if shadow {
		u := float64(px) / side
		c := parseHex(tint("#8AB6FF", p.c))
		img = image.NewRGBA(image.Rect(0, 0, px, px))
		for _, l := range ic.layers(p, k.frameKey) {
			li := l.svg.Image(px, px, nil)
			if l.shadow {
				shadowOnto(img, li, c, 2*u, 2*u, 0.21)
			}
			over(img, li)
		}
	} else {
		img = ic.frame(p, v, a, out).Image(px, px, nil)
	}
	b = ui.NewBitmap(img)
	ic.mu.Lock()
	if ic.bitmaps == nil || len(ic.bitmaps) >= bitmapMax {
		ic.bitmaps = make(map[bitmapKey]*ui.Bitmap)
	}
	ic.bitmaps[k] = b
	ic.mu.Unlock()
	return b
}

func (ic *Icon) filled(p paint, t int) *template {
	k := fillKey{p, t}
	ic.mu.Lock()
	defer ic.mu.Unlock()
	if f := ic.fills[k]; f != nil {
		return f
	}
	src := &ic.templates[t]
	f := &template{Text: make([]string, len(src.Text)), Refs: src.Refs}
	for i, str := range src.Text {
		f.Text[i] = p.fill(str)
	}
	if ic.fills == nil || len(ic.fills) >= cacheMax {
		ic.fills = make(map[fillKey]*template)
	}
	ic.fills[k] = f
	return f
}

type fillKey struct {
	p paint
	t int
}

func (ic *Icon) pose(v float64, active float64, out bool) pose {
	var pick *track
	for i := range ic.tracks {
		tr := &ic.tracks[i]
		if tr.Active != (active >= 1) {
			continue
		}
		if pick == nil || tr.Out == out {
			pick = tr
		}
	}
	return pick.at(v)
}

func (ic *Icon) paintWith(accent, badgeCol s.Color, variant Variant, semanticBadge bool) paint {
	if !accent.IsSet() {
		accent = DefaultColor
	}
	badge := ""
	switch {
	case semanticBadge && ic.tone != "":
		badge = ic.tone
	case badgeCol.IsSet():
		badge = hexOf(badgeCol)
	}
	return newPaint(colorRGB(accent), variant == Soft, badge)
}

func hexOf(c s.Color) string { return colorRGB(c).hex() }

// SVG returns the icon as an SVG at rest or hovered end-pose without shadow.
func (ic *Icon) SVG(o Options, hovered bool) *ui.SVG {
	v := 0.0
	if hovered {
		v = 1
	}
	a := 0.0
	if o.Active != nil && o.Active.Peek() {
		a = 1
	}
	return ic.frame(ic.paintWith(o.Color, o.BadgeColor, o.Variant, o.SemanticBadge), v, a, false)
}

// View mounts a retained MyGo 1.0 element showing the layered Kubai icon with 460ms hover motion.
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
	isHovered := func() bool {
		if o.Hovered != nil {
			return o.Hovered.Peek()
		}
		if selfHovered != nil {
			return selfHovered.Peek()
		}
		return false
	}
	isActive := func() bool {
		if o.Active != nil {
			return o.Active.Peek()
		}
		return false
	}

	if o.Hovered != nil || selfHovered != nil || o.Active != nil || o.ColorFunc != nil {
		ui.Effect(func() {
			if o.Hovered != nil {
				o.Hovered.Get()
			}
			if selfHovered != nil {
				selfHovered.Get()
			}
			if o.Active != nil {
				o.Active.Get()
			}
			if o.ColorFunc != nil {
				curColor = o.ColorFunc()
			}
			box.Repaint()
		})
	}

	var (
		inited       bool
		hoverMotion  motion
		activeMotion *motion
	)

	return box.Draw(func(pt *ui.Painter, r ui.Rect) {
		now := pt.Now()
		still := pt.ReduceMotion()
		hovered := isHovered()
		active := isActive()

		if !inited {
			inited = true
			hoverMotion = newMotion(b2f(hovered), now)
			if ic.tap {
				m := newMotion(b2f(active), now)
				activeMotion = &m
			}
		} else {
			hoverMotion.toward(b2f(hovered), now, still)
			if activeMotion != nil {
				activeMotion.toward(b2f(active), now, still)
			}
		}

		v, moving := hoverMotion.moving(now)
		a := 0.0
		if activeMotion != nil {
			var on bool
			a, on = activeMotion.moving(now)
			moving = moving || on
		}
		if moving {
			pt.AnimationFrame()
			v, a = math.Round(v*motionSteps)/motionSteps, math.Round(a*motionSteps)/motionSteps
		}

		t := pt.Theme()
		rawAccent := curColor
		if !rawAccent.IsSet() {
			rawAccent = s.Palette.Accent
		}
		accent := t.Resolve(rawAccent)
		badgeCol := o.BadgeColor
		if badgeCol.IsSet() {
			badgeCol = t.Resolve(badgeCol)
		}
		p := ic.paintWith(accent, badgeCol, o.Variant, o.SemanticBadge)
		out := !hovered
		shadow := !o.NoShadow

		unit := r.W / canvas
		full := side * unit
		px := int(math.Ceil(float64(full * pt.Scale())))
		if px <= 0 {
			return
		}
		dst := ui.Rect{X: r.X - pad*unit, Y: r.Y - pad*unit, W: full, H: full}
		b := ic.cached(bitmapKey{newFrameKey(p, v, a, out), px, shadow})
		if b == nil {
			if overBudget() {
				ic.mu.Lock()
				last := ic.last
				ic.mu.Unlock()
				if last != nil {
					pt.Image(last, dst, ui.Contain)
				}
				pt.RepaintAfter(time.Millisecond)
				return
			}
			start := time.Now()
			b = ic.bitmap(p, v, a, out, px, shadow)
			spend(time.Since(start))
		}
		ic.mu.Lock()
		ic.last = b
		ic.mu.Unlock()
		pt.Image(b, dst, ui.Contain)
	})
}

const motionSteps = 64

type motion struct {
	from, to float64
	start    time.Time
}

func newMotion(to float32, now time.Time) motion {
	return motion{from: float64(to), to: float64(to), start: now}
}

func (m *motion) toward(to float32, now time.Time, still bool) {
	switch t := float64(to); {
	case still:
		m.from, m.to, m.start = t, t, now
	case t != m.to:
		m.from, m.to, m.start = m.at(now), t, now
	}
}

func (m *motion) at(now time.Time) float64 {
	v, _ := m.moving(now)
	return v
}

func (m *motion) moving(now time.Time) (float64, bool) {
	if m.from == m.to || Motion.Duration <= 0 {
		return m.to, false
	}
	t := float32(now.Sub(m.start)) / float32(Motion.Duration)
	if t >= 1 {
		return m.to, false
	}
	ease := Motion.Ease
	if ease == nil {
		ease = ui.EaseOut
	}
	return m.from + (m.to-m.from)*float64(ease(max(t, 0))), true
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

func (ic *Icon) String() string { return "kubai." + strconv.Quote(ic.name) }
