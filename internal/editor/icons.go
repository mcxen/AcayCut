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
