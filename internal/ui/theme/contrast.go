package theme

import (
	"math"

	"github.com/stiffis/lazycider/internal/term/probe"
)

const (
	tierNone      = 0.0
	tierStructure = 1.5
	tierUI        = 3.0
	tierBody      = 4.5
)

func roleTier(r Role) float64 {
	switch r {
	case Text, TextStrong, Selection, LyricActive, FieldValue, FieldValueFocused, SectionHeader:
		return tierBody
	case Accent, OnAccent, Playing, FocusMark, Badge, TextMuted, Error, Warning, Success, Info,
		TransportActive, TransportIcon, PendingKeys, ProgressFill, VolumeFill, TabActive, TabInactive,
		KeyHint, LyricInactive, LyricEmpty, FieldLabel, FieldSourceBadge, SelectionInactive:
		return tierUI
	case Divider, ProgressTrack, VolumeTrack:
		return tierStructure
	}
	return tierNone
}

func channel(c uint8) float64 {
	v := float64(c) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func luminance(c probe.RGB) float64 {
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func contrast(a, b probe.RGB) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

type oklab struct{ l, a, b float64 }

func toOKLab(c probe.RGB) oklab {
	r, g, b := channel(c.R), channel(c.G), channel(c.B)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return oklab{
		l: 0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		a: 1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		b: 0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

func encode(v float64) uint8 {
	v = max(0, min(1, v))
	if v <= 0.0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint8(math.Round(max(0, min(1, v)) * 255))
}

func fromOKLab(o oklab) probe.RGB {
	l := o.l + 0.3963377774*o.a + 0.2158037573*o.b
	m := o.l - 0.1055613458*o.a - 0.0638541728*o.b
	s := o.l - 0.0894841775*o.a - 1.2914855480*o.b
	l, m, s = l*l*l, m*m*m, s*s*s
	return probe.RGB{
		R: encode(4.0767416621*l - 3.3077115913*m + 0.2309699292*s),
		G: encode(-1.2684380046*l + 2.6097574011*m - 0.3413193965*s),
		B: encode(-0.0041960863*l - 0.7034186147*m + 1.7076147010*s),
	}
}

func ensureContrast(fg probe.RGB, bgs []probe.RGB, tier float64) probe.RGB {
	worst := func(c probe.RGB) float64 {
		w := math.Inf(1)
		for _, b := range bgs {
			w = min(w, contrast(c, b))
		}
		return w
	}
	if tier <= 0 || len(bgs) == 0 || worst(fg) >= tier {
		return fg
	}
	darker := luminance(bgs[0]) > 0.179
	o := toOKLab(fg)
	best, bestC := fg, worst(fg)
	for i := 0; i < 100; i++ {
		if darker {
			o.l -= 0.01
		} else {
			o.l += 0.01
		}
		if o.l < 0 || o.l > 1 {
			break
		}
		c := fromOKLab(o)
		if wc := worst(c); wc > bestC {
			best, bestC = c, wc
		}
		if bestC >= tier {
			break
		}
	}
	return best
}

func rgbOf(c Color) probe.RGB { return probe.RGB{R: c.R, G: c.G, B: c.B} }

func rgb(c probe.RGB) Color { return Color{Kind: ColorRGB, R: c.R, G: c.G, B: c.B} }
