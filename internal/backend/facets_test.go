package backend

import (
	"context"
	"testing"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/music"
)

type stubPlayer struct{}

func (stubPlayer) Status(context.Context, StatusRequest) (music.Status, error) {
	return music.Status{}, nil
}
func (stubPlayer) PlayPause(context.Context) error { return nil }
func (stubPlayer) Next(context.Context) error      { return nil }
func (stubPlayer) Previous(context.Context) error  { return nil }

type stubVolume struct{}

func (stubVolume) AdjustVolume(context.Context, int) (int, error) { return 0, nil }
func (stubVolume) SetVolume(context.Context, int) (int, error)    { return 0, nil }

type stubQueue struct{}

func (stubQueue) Queue(context.Context) (music.Queue, error) { return music.Queue{Current: -1}, nil }

func TestFacetsCapsFollowNonNilFacets(t *testing.T) {
	if got := (Facets{}).Caps(); got != 0 {
		t.Fatalf("empty facets have caps %v", got)
	}
	f := Facets{Player: stubPlayer{}, Volume: stubVolume{}, Queue: stubQueue{}}
	if got, want := f.Caps(), caps.Quality|caps.Volume|caps.Queue|caps.QueueHistory; got != want {
		t.Fatalf("caps = %v, want %v", got, want)
	}
}

func TestWithReadOnlyDropsMutatingFacets(t *testing.T) {
	f := WithReadOnly(Facets{Player: stubPlayer{}, Volume: stubVolume{}, Queue: stubQueue{}})
	if f.Player == nil || f.Queue == nil {
		t.Fatal("read facets were dropped")
	}
	if f.Volume != nil || f.Caps().Has(caps.Volume) {
		t.Fatal("volume survived read-only")
	}
}
