package all

import (
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/cider"
)

func Backends() []backend.Descriptor { return []backend.Descriptor{cider.Descriptor()} }

func Lookup(kind string) (backend.Descriptor, bool) {
	for _, d := range Backends() {
		if d.Kind == kind {
			return d, true
		}
	}
	return backend.Descriptor{}, false
}
