package editor

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	kduotone "github.com/mcxen/AcayCut/internal/kubaiicon/duotone"
	kkubai "github.com/mcxen/AcayCut/internal/kubaiicon/kubai"
	kline "github.com/mcxen/AcayCut/internal/kubaiicon/line"
)

type lineIconOpt func(*kline.Options)

func withLineHovered(h ui.Reader[bool]) lineIconOpt {
	return func(o *kline.Options) { o.Hovered = h }
}

func withLineColor(c s.Color) lineIconOpt {
	return func(o *kline.Options) { o.Color = c }
}

func withLineColorFunc(fn func() s.Color) lineIconOpt {
	return func(o *kline.Options) { o.ColorFunc = fn }
}

func withLineVariant(v kline.Variant) lineIconOpt {
	return func(o *kline.Options) { o.Variant = v }
}

func withLineVariantFunc(fn func() kline.Variant) lineIconOpt {
	return func(o *kline.Options) { o.VariantFunc = fn }
}

func withLineStroke(w float64) lineIconOpt {
	return func(o *kline.Options) { o.StrokeWidth = w }
}

// kubaiLine renders a Kubai line icon (default Outline, theme foreground color).
func kubaiLine(ic *kline.Icon, size float32, opts ...lineIconOpt) ui.Element {
	o := kline.Options{
		Size:        size,
		Color:       s.Palette.Text,
		StrokeWidth: 1.85,
	}
	for _, fn := range opts {
		fn(&o)
	}
	return ic.View(o)
}

// kubaiLineFill renders a Kubai line icon in Fill variant (used for media transport controls).
func kubaiLineFill(ic *kline.Icon, size float32, opts ...lineIconOpt) ui.Element {
	o := kline.Options{
		Size:        size,
		Color:       s.Palette.Text,
		Variant:     kline.Fill,
		StrokeWidth: 1.85,
	}
	for _, fn := range opts {
		fn(&o)
	}
	return ic.View(o)
}

// kubaiDuo renders a Kubai duotone icon (used for section headers).
func kubaiDuo(ic *kduotone.Icon, size float32, color s.Color, hovered ui.Reader[bool]) ui.Element {
	return ic.View(kduotone.Options{
		Size:    size,
		Color:   color,
		Hovered: hovered,
	})
}

// kubaiLayered renders a Kubai layered icon (used for app brand mark and empty states).
func kubaiLayered(ic *kkubai.Icon, size float32, variant kkubai.Variant, noShadow bool, hovered ui.Reader[bool]) ui.Element {
	return ic.View(kkubai.Options{
		Size:     size,
		Color:    s.Palette.Accent,
		Variant:  variant,
		NoShadow: noShadow,
		Hovered:  hovered,
	})
}

var (
	iconPanelLeft = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><line x1="9" y1="4" x2="9" y2="20"/></svg>`))

	iconSliders = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="4" y1="21" x2="4" y2="14"/><line x1="4" y1="10" x2="4" y2="3"/><line x1="12" y1="21" x2="12" y2="12"/><line x1="12" y1="8" x2="12" y2="3"/><line x1="20" y1="21" x2="20" y2="16"/><line x1="20" y1="12" x2="20" y2="3"/><line x1="1" y1="14" x2="7" y2="14"/><line x1="9" y1="8" x2="15" y2="8"/><line x1="17" y1="16" x2="23" y2="16"/></svg>`))

	iconPin = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="12" y1="17" x2="12" y2="22"/><path d="M5 17h14v-1.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V6h1a2 2 0 0 0 0-4H8a2 2 0 0 0 0 4h1v4.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24Z"/></svg>`))

	iconClose = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>`))

	iconSetStart = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M11 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h5"/><polyline points="16 8 12 12 16 16"/><line x1="12" y1="12" x2="21" y2="12"/></svg>`))

	iconSetEnd = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M13 4h5a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-5"/><polyline points="8 8 12 12 8 16"/><line x1="3" y1="12" x2="12" y2="12"/></svg>`))

	iconReveal = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><polyline points="15 3 21 3 21 9"/><line x1="10" y1="14" x2="21" y2="3"/></svg>`))
)
