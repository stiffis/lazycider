package app

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/ui/layout"
)

func queueRig(t *testing.T) (*rig, []music.Track) {
	t.Helper()
	r := newRig(t, 120, 40, fake.Options{})
	lists, err := r.be.Playlists(t.Context())
	if err != nil || len(lists) == 0 {
		t.Fatalf("fake playlists: %v", err)
	}
	page, err := r.be.Tracks(t.Context(), lists[0].Ref, "")
	if err != nil || len(page.Tracks) < 6 {
		t.Fatalf("fake tracks %d: %v", len(page.Tracks), err)
	}
	tracks := page.Tracks[:6]
	r.be.Control().SetQueue(tracks, 0)
	r.keys("R")
	if got := len(r.a.play.Queue().Items); got != 6 {
		t.Fatalf("the app sees %d queue items", got)
	}
	r.a.showRight(intent.RightUpNext)
	r.a.setFocus(layout.RegRight)
	return r, tracks
}

func order(t *testing.T, r *rig, tracks []music.Track) string {
	t.Helper()
	q, err := r.be.Queue(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, it := range q.Items {
		for i, tr := range tracks {
			if tr.Ref == it.Ref {
				b.WriteByte(byte('0' + i))
			}
		}
	}
	return b.String()
}

func TestUndoAndRedoQueueRemovalAndExchange(t *testing.T) {
	r, tracks := queueRig(t)
	steps := []struct{ keys, want string }{
		{"j2dd", "0145"},
		{"u", "012345"},
		{"<C-r>", "0145"},
		{"u", "012345"},
		{"gg]e", "021345"},
		{"2u", "012345"},
		{"2<C-r>", "021345"},
		{"gg3x", "045"},
		{"uu", "012345"},
		{"u", "012345"},
	}
	for _, s := range steps {
		r.keys(s.keys)
		if got := order(t, r, tracks); got != s.want {
			t.Fatalf("after %q the queue is %s, want %s", s.keys, got, s.want)
		}
	}
	r.expectNotice(i18n.InputMsgOldestChange)
}

func TestUndoRemovesWhatWasEnqueued(t *testing.T) {
	r, tracks := queueRig(t)
	r.keys("jyy")
	r.keys("3p")
	if got := order(t, r, tracks); got != "022212345" {
		t.Fatalf("after 3p the queue is %s", got)
	}
	r.keys("u")
	if got := order(t, r, tracks); got != "012345" {
		t.Fatalf("u after 3p left %s", got)
	}
	r.keys("<C-r>")
	if got := order(t, r, tracks); got != "022212345" {
		t.Fatalf("redo of 3p left %s", got)
	}
}

func TestFailedUndoKeepsTheChangeAndTheQueue(t *testing.T) {
	r, tracks := queueRig(t)
	r.keys("jdd")
	r.be.Control().SetQueue([]music.Track{tracks[0], tracks[5]}, 0)
	r.keys("R")
	r.keys("u")
	if got := order(t, r, tracks); got != "05" {
		t.Fatalf("an undo over a changed queue left %s", got)
	}
	if r.a.undo.Len() != 1 || len(r.a.undo.future) != 0 || len(r.a.undo.inflight) != 0 {
		t.Fatalf("failed undo: past %d future %d inflight %d", r.a.undo.Len(), len(r.a.undo.future), len(r.a.undo.inflight))
	}
	r.keys("<C-r>")
	r.expectNotice(i18n.InputMsgNewestChange)
}

func TestUndoAPinAndHistoryIsBounded(t *testing.T) {
	r, _ := queueRig(t)
	ref := music.ItemRef{Kind: music.KindPlaylist, ID: "pl-undo"}
	r.a.dispatch(intent.Pin{Ref: ref, On: true})
	r.a.dispatch(intent.Pin{Ref: ref, On: true})
	if r.a.undo.Len() != 1 {
		t.Fatalf("a pin that changed nothing was recorded: %d", r.a.undo.Len())
	}
	r.keys("u")
	if out := r.a.lib.Pin(ref, 0, false); len(out.Events) != 0 {
		t.Fatal("u did not unpin")
	}
	r.keys("<C-r>")
	if out := r.a.lib.Pin(ref, 0, true); len(out.Events) != 0 {
		t.Fatal("<C-r> did not pin again")
	}
	for range undoSteps + 10 {
		r.a.dispatch(intent.Pin{Ref: ref, On: false})
		r.a.dispatch(intent.Pin{Ref: ref, On: true})
	}
	if r.a.undo.Len() != undoSteps {
		t.Fatalf("history holds %d changes", r.a.undo.Len())
	}
}

func TestCountedRemovalIsNotCutByTheLaneCap(t *testing.T) {
	r, _ := queueRig(t)
	var many []music.Track
	for i := range laneCap + 9 {
		many = append(many, music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "n" + string(rune('a'+i))}, Title: "t"})
	}
	r.be.Control().SetQueue(many, 0)
	r.keys("R")
	r.keys(strconv.Itoa(laneCap+4) + "dd")
	q, err := r.be.Queue(t.Context())
	if err != nil || len(q.Items) != 5 {
		t.Fatalf("after %ddd the queue has %d items: %v", laneCap+4, len(q.Items), err)
	}
	r.keys("u")
	if q, _ := r.be.Queue(t.Context()); len(q.Items) != len(many) {
		t.Fatalf("undo restored %d of %d items", len(q.Items), len(many))
	}
}
