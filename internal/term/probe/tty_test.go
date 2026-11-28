package probe

import "testing"

func TestParseReadsBackgroundPaletteAndNotify(t *testing.T) {
	reply := "\x1b]11;rgb:2828/2828/2828\x1b\\\x1b]10;rgb:eb/db/b2\x07" +
		"\x1b]4;1;rgb:cc/24/1d;9;rgb:fb/49/34\x1b\\\x1b[?2031;2$y\x1b[?62;22c"
	r := Parse([]byte(reply))
	if !r.HasBG || r.BG != (RGB{0x28, 0x28, 0x28}) || !r.Dark || r.Source != SourceOSC11 {
		t.Fatalf("bg: %+v", r)
	}
	if !r.HasFG || r.FG != (RGB{0xeb, 0xdb, 0xb2}) {
		t.Fatalf("fg: %+v", r.FG)
	}
	if !r.Has(1) || !r.Has(9) || r.Has(2) || r.Palette[9] != (RGB{0xfb, 0x49, 0x34}) {
		t.Fatalf("palette: %+v %b", r.Palette, r.PaletteMask)
	}
	if !r.SchemeNotify || !hasDA1([]byte(reply)) {
		t.Fatal("notify or DA1 missed")
	}
}

func TestParseIsStrictOnHostileReplies(t *testing.T) {
	for _, in := range []string{
		"\x1b]11;rgb:zz/00/00\x1b\\",
		"\x1b]11;rgb:ff/ff\x07",
		"\x1b]11;rgb:ff/ff/ff\n\x1b]10;?\x1b\\",
		"\x1b]4;99;rgb:ff/ff/ff\x1b\\",
		"\x1b[?2031;9$y",
		"\x1b",
	} {
		r := Parse([]byte(in))
		if r.HasBG || r.HasFG || r.PaletteMask != 0 || r.SchemeNotify {
			t.Errorf("Parse(%q) accepted %+v", in, r)
		}
	}
}

func TestLightBackgroundAndColorFGBG(t *testing.T) {
	if r := Parse([]byte("\x1b]11;rgb:fbfb/f1f1/c7c7\x1b\\")); r.Dark {
		t.Fatal("light background reported dark")
	}
	env := map[string]string{"COLORFGBG": "0;15"}
	if r := FromEnv(func(k string) string { return env[k] }); r.Dark || r.Source != SourceColorFGBG {
		t.Fatalf("COLORFGBG: %+v", r)
	}
	if r := FromEnv(func(string) string { return "" }); !r.Dark || r.Source != SourceDefault {
		t.Fatalf("default: %+v", r)
	}
}
