package config

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
)

func validLayer(l Layer) Layer {
	e := Resolve(l, nil)
	out := Layer{}
	for p, raw := range l {
		if v, err := Validate(p, raw, &e.Settings); err == nil {
			out[p] = v
		}
	}
	return out
}

func FuzzConfigRoundTrip(f *testing.F) {
	for _, s := range []string{
		`{"version":1,"theme":{"mode":"dark","overrides":{"accent":"#ff00aa","text":"7"}}}`,
		`{"lyrics":{"providers":[{"id":"lrclib","enabled":false},{"id":"backend"}]},"layout":{"sidebarWidth":"auto","rightWidth":30}}`,
		`{"backend":{"kind":"mpd","cider":{"apiBase":"http://127.0.0.1:10767/","storefront":"PE"},"mpd":{"address":"/run/mpd.sock"}}}`,
		`{"keys":{"timeoutlen":300,"clipboard":"off"},"artwork":{"cacheMaxMB":0}}`,
		`{"version":7}`, `[]`, `{"theme":{"mode":1}}`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		d, err := Decode(b)
		if err != nil {
			return
		}
		x := validLayer(d.Layer)
		data, err := Encode(x)
		if err != nil {
			t.Fatal(err)
		}
		back, err := Decode(data)
		if err != nil {
			t.Fatalf("Decode(Encode(x)) failed: %v\n%s", err, data)
		}
		if !sameLayer(validLayer(back.Layer), x) || len(back.Unknown) != 0 {
			t.Fatalf("round trip changed the layer\nbefore %v\nafter  %v", x, back.Layer)
		}
		again, _ := Encode(validLayer(back.Layer))
		if !bytes.Equal(again, data) {
			t.Fatal("Encode is not deterministic")
		}
	})
}

func bigConfig() []byte {
	var b strings.Builder
	b.WriteString(`{"version":1,"theme":{"mode":"dark","family":"gruvbox"},"keys":{"timeoutlen":800},"pad":{`)
	for i := 0; b.Len() < MaxBytes-64; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`"k` + strconv.Itoa(i) + `":"` + strings.Repeat("x", 40) + `"`)
	}
	b.WriteString("}}")
	return []byte(b.String())
}

func BenchmarkConfigLoad64KiB(b *testing.B) {
	data := bigConfig()
	if len(data) > MaxBytes {
		b.Fatalf("fixture is %d bytes", len(data))
	}
	b.ReportAllocs()
	for range b.N {
		d, err := Decode(data)
		if err != nil {
			b.Fatal(err)
		}
		_ = Resolve(d.Layer, nil)
	}
}

func TestConfigLoad64KiBFixtureLoads(t *testing.T) {
	d, err := Decode(bigConfig())
	if err != nil || d.Layer[PathKeysTimeoutLen] != "800" || len(d.Unknown) != 1 {
		t.Fatalf("decode: %v %v %v", err, d.Layer, d.Unknown)
	}
}
