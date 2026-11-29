package all

import "testing"

func TestLookupListsAllBackends(t *testing.T) {
	for _, kind := range []string{"cider", "mpd", "mpris"} {
		d, ok := Lookup(kind)
		if !ok || d.Kind != kind || d.Open == nil {
			t.Fatalf("Lookup(%s) = %+v, %v", kind, d, ok)
		}
	}
	seen := map[string]bool{}
	for _, d := range Backends() {
		if seen[d.Kind] {
			t.Errorf("kind %q is listed twice", d.Kind)
		}
		seen[d.Kind] = true
	}
}
