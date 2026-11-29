package theme

import "github.com/stiffis/lazycider/internal/term/probe"

type palette struct {
	bg0, bg1, bg2 probe.RGB
	fg, muted     probe.RGB
	accent        probe.RGB
	playing       probe.RGB
	warning, info probe.RGB
}

func hex(v uint32) probe.RGB { return probe.RGB{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v)} }

func familyPalette(f uint8, dark bool) (palette, bool) {
	switch {
	case f == FamilyGruvbox && dark:
		return palette{hex(0x282828), hex(0x3c3836), hex(0x504945), hex(0xebdbb2), hex(0x928374), hex(0xfb4934), hex(0xb8bb26), hex(0xfabd2f), hex(0x83a598)}, true
	case f == FamilyGruvbox:
		return palette{hex(0xfbf1c7), hex(0xebdbb2), hex(0xd5c4a1), hex(0x3c3836), hex(0x7c6f64), hex(0x9d0006), hex(0x79740e), hex(0xb57614), hex(0x076678)}, true
	case f == FamilyEverforest && dark:
		return palette{hex(0x2d353b), hex(0x343f44), hex(0x3d484d), hex(0xd3c6aa), hex(0x859289), hex(0xe67e80), hex(0xa7c080), hex(0xdbbc7f), hex(0x7fbbb3)}, true
	case f == FamilyEverforest:
		return palette{hex(0xfdf6e3), hex(0xf4f0d9), hex(0xefebd4), hex(0x5c6a72), hex(0x829181), hex(0xf85552), hex(0x8da101), hex(0xdfa000), hex(0x3a94c5)}, true
	case f == FamilyCider && dark:
		return palette{hex(0x1e1e1e), hex(0x2a2a2a), hex(0x3a3a3a), hex(0xf5f5f7), hex(0xa1a1a6), hex(0xfa2d48), hex(0x30d158), hex(0xffd60a), hex(0x64d2ff)}, true
	case f == FamilyCider:
		return palette{hex(0xffffff), hex(0xf2f2f7), hex(0xd1d1d6), hex(0x1d1d1f), hex(0x6e6e73), hex(0xd1102e), hex(0x248a3d), hex(0xb25000), hex(0x0071a4)}, true
	}
	return palette{}, false
}

func familyStyles(p palette, paintBG bool) [RoleCount]Style {
	fg, muted, accent := rgb(p.fg), rgb(p.muted), rgb(p.accent)
	var s [RoleCount]Style
	s[Text] = Style{FG: fg}
	s[TextStrong] = Style{FG: fg, Attr: Bold}
	s[TextMuted] = Style{FG: muted}
	s[TextDisabled] = Style{FG: muted, Attr: Faint}
	if paintBG {
		s[Surface] = Style{BG: rgb(p.bg0)}
		s[SurfaceRaised] = Style{BG: rgb(p.bg1)}
		s[SurfaceSunken] = Style{BG: rgb(p.bg0)}
	}
	s[Divider] = Style{FG: rgb(p.bg2)}
	s[FocusMark] = Style{FG: accent}
	s[SectionHeader] = Style{FG: fg, Attr: Bold}
	s[Selection] = Style{FG: rgb(p.bg0), BG: fg}
	s[SelectionInactive] = Style{FG: fg, Attr: Bold}
	s[Playing] = Style{FG: rgb(p.playing), Attr: Bold}
	s[Accent] = Style{FG: accent}
	s[OnAccent] = Style{FG: rgb(p.bg0), BG: accent, Attr: Bold}
	s[Badge] = Style{FG: rgb(p.bg0), BG: muted}
	s[TransportIcon] = Style{FG: fg}
	s[TransportActive] = Style{FG: accent}
	s[ProgressFill] = Style{FG: accent}
	s[ProgressTrack] = Style{FG: rgb(p.bg2)}
	s[VolumeFill] = Style{FG: accent}
	s[VolumeTrack] = Style{FG: rgb(p.bg2)}
	s[LyricActive] = Style{FG: fg, Attr: Bold}
	s[LyricInactive] = Style{FG: muted}
	s[LyricEmpty] = Style{FG: muted}
	s[Error] = Style{FG: accent}
	s[Warning] = Style{FG: rgb(p.warning)}
	s[Success] = Style{FG: rgb(p.playing)}
	s[Info] = Style{FG: rgb(p.info)}
	s[PendingKeys] = Style{FG: accent}
	s[FieldLabel] = Style{FG: muted}
	s[FieldValue] = Style{FG: fg}
	s[FieldValueFocused] = Style{FG: rgb(p.bg0), BG: fg}
	s[FieldSourceBadge] = Style{FG: rgb(p.bg0), BG: muted}
	s[TabActive] = Style{FG: fg, Attr: Bold | Underline}
	s[TabInactive] = Style{FG: muted}
	s[KeyHint] = Style{FG: muted, Attr: Bold}
	return s
}

func ensureFamily(s *[RoleCount]Style, p palette) {
	behind := []probe.RGB{p.bg0, p.bg1}
	for r := Role(0); r < RoleCount; r++ {
		st := &s[r]
		tier := roleTier(r)
		if st.FG.Kind != ColorRGB {
			continue
		}
		if st.BG.Kind == ColorRGB {
			if r == Badge || r == FieldSourceBadge || r == OnAccent {
				st.BG = rgb(ensureContrast(rgbOf(st.BG), []probe.RGB{rgbOf(st.FG)}, tier))
				continue
			}
			st.FG = rgb(ensureContrast(rgbOf(st.FG), []probe.RGB{rgbOf(st.BG)}, tier))
			continue
		}
		st.FG = rgb(ensureContrast(rgbOf(st.FG), behind, tier))
	}
}
