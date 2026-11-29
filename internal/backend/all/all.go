package all

import (
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/backend/mpd"
	"github.com/stiffis/lazycider/internal/backend/mpris"
)

func Backends() []backend.Descriptor {
	return []backend.Descriptor{cider.Descriptor(), mpd.Descriptor(), mpris.Descriptor()}
}

func Lookup(kind string) (backend.Descriptor, bool) {
	for _, d := range Backends() {
		if d.Kind == kind {
			return d, true
		}
	}
	return backend.Descriptor{}, false
}
