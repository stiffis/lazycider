package all

import "testing"

func TestLookupListsCider(t *testing.T) {
	d, ok := Lookup("cider")
	if !ok || d.Kind != "cider" || d.Open == nil {
		t.Fatalf("Lookup(cider) = %+v, %v", d, ok)
	}
	if _, ok := Lookup("mpd"); ok {
		t.Error("mpd is listed before M10")
	}
	seen := map[string]bool{}
	for _, d := range Backends() {
		if seen[d.Kind] {
			t.Errorf("kind %q is listed twice", d.Kind)
		}
		seen[d.Kind] = true
	}
}
