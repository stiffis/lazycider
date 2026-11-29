package all

import (
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/backend/mpd"
)

func Backends() []backend.Descriptor {
	return []backend.Descriptor{cider.Descriptor(), mpd.Descriptor()}
}

func Lookup(kind string) (backend.Descriptor, bool) {
	for _, d := range Backends() {
		if d.Kind == kind {
			return d, true
		}
	}
	return backend.Descriptor{}, false
}
