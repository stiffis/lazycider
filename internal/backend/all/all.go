package all

import "github.com/stiffis/lazycider/internal/backend"

func Backends() []backend.Descriptor { return nil }

func Lookup(kind string) (backend.Descriptor, bool) {
	for _, d := range Backends() {
		if d.Kind == kind {
			return d, true
		}
	}
	return backend.Descriptor{}, false
}
