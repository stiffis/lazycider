package backendtest

import (
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
)

type Failure = backend.ErrKind

const (
	EndpointStatus   = "status"
	EndpointVolume   = "volume"
	EndpointAutoplay = "autoplay"
	EndpointQueue    = "queue"
	EndpointControl  = "control"
	EndpointLibrary  = "library"
	EndpointCatalog  = "catalog"
)

const Sentinel = "SENTINEL-kit-5d2e91"

type Driver interface {
	SetPlaying(t music.Track, pos time.Duration, playing bool)
	SetStopped()
	SetQueue(items []music.Track, current int)
	SetVolume(p int)
	SetHostile(on bool)
	FailNext(endpoint string, kind Failure)
	Hang(endpoint string)
	Calls() map[string]int
	MaxConcurrent() int
}

type Harness struct {
	Backend    backend.Backend
	Driver     Driver
	Serialized bool
}

type suite struct {
	name string
	run  func(t *testing.T, h Harness)
}

func suites() []suite {
	return []suite{
		{"Caps", suiteCaps},
		{"StatusKnownBits", suiteStatusKnownBits},
		{"NoInventedQueue", suiteNoInventedQueue},
		{"VolumeAtomicClamp", suiteVolumeAtomicClamp},
		{"MutationsNotRetried", suiteMutationsNotRetried},
		{"CancelPromptly", suiteCancelPromptly},
		{"RefRoundTrip", suiteRefRoundTrip},
		{"ForeignRefRejected", suiteForeignRefRejected},
		{"PaginationTerminates", suitePaginationTerminates},
		{"SerializedTransport", suiteSerializedTransport},
		{"TextBounds", suiteTextBounds},
		{"TextClean", suiteTextClean},
		{"ErrorsTyped", suiteErrorsTyped},
	}
}

func Run(t *testing.T, open func(t *testing.T) Harness) {
	t.Helper()
	for _, s := range suites() {
		t.Run(s.name, func(t *testing.T) {
			h := open(t)
			t.Cleanup(func() {
				if err := h.Backend.Close(); err != nil {
					t.Errorf("Close: %v", err)
				}
			})
			if h.Backend.Facets().Player == nil {
				t.Fatal("Player is required")
			}
			s.run(t, h)
		})
	}
}
