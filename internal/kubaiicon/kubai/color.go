package kubai

import s "github.com/egoist/mygo/style"

// DefaultColor is the accent icons take when Options.Color is unset.
var DefaultColor = s.Hex(defaultHex)

func colorRGB(c s.Color) rgb { return rgb{float64(c.R), float64(c.G), float64(c.B)} }
