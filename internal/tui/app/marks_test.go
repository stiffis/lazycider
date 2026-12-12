package app

import (
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/layout"
)

func openList(t *testing.T, r *rig, id string, n int) *tracklist.Model {
	t.Helper()
	ref := music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: id}
	r.a.navigate(r.a.router.Open(intent.Route{Page: intent.PagePlaylist, Ref: ref}))
	tracks := make([]music.Track, n)
	for i := range tracks {
		tracks[i] = music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: id + "-" + strconv.Itoa(i)}, Title: fmt.Sprintf("T%d", i), Artist: "A", Duration: 3 * time.Minute, Playable: true}
	}
	r.a.fanout(event.ContainerLoaded{Ref: ref, Title: id, Page: music.TrackPage{Tracks: tracks, Total: n}})
	r.a.setFocus(layout.RegPage)
	_, page := r.a.router.Current()
	list := page.(*tracklist.Model)
	if list.Selection() != nil {
		t.Fatal("a fresh playlist page does not start on its header")
	}
	r.keys("ma")
	r.expectNotice(i18n.InputMsgMarkNeedsPage)
	r.keys("j")
	if list.Selection() == nil || cursor(list) != 0 {
		t.Fatal("j did not enter the list")
	}
	return list
}

func cursor(l *tracklist.Model) int { return l.Selection().Cursor }

func TestLowercaseMarksAreLocalToThePage(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	l := openList(t, r, "p1", 40)
	r.keys("5jma")
	r.keys("20jmb")
	r.keys("gg")
	if l.Selection() != nil {
		t.Fatal("gg did not return to the header")
	}
	r.keys("'a")
	if cursor(l) != 5 || l.Selection() == nil {
		t.Fatalf("'a went to %d", cursor(l))
	}
	r.keys("`b")
	if cursor(l) != 25 {
		t.Fatalf("`b went to %d", cursor(l))
	}
	r.keys("''")
	if cursor(l) != 5 {
		t.Fatalf("'' went to %d, want 5", cursor(l))
	}
	r.keys("``")
	if cursor(l) != 25 {
		t.Fatalf("`` went to %d, want 25", cursor(l))
	}
	r.keys("G''")
	if cursor(l) != 25 {
		t.Fatalf("'' after G went to %d, want 25", cursor(l))
	}
	other := openList(t, r, "p2", 10)
	r.keys("'a")
	r.expectNotice(i18n.InputMsgMarkNotSet)
	if cursor(other) != 0 {
		t.Fatal("a mark from another page moved this one")
	}
}

func TestMarksFollowTheSongAndUndo(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	l := openList(t, r, "p1", 30)
	r.keys("7jmc")
	ref := music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: "p1"}
	tracks := make([]music.Track, 30)
	for i := range tracks {
		tracks[i] = music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "p1-" + strconv.Itoa((i+3)%30)}, Title: "x", Duration: time.Minute, Playable: true}
	}
	r.a.fanout(event.ContainerLoaded{Ref: ref, Title: "p1", Page: music.TrackPage{Tracks: tracks, Total: 30}})
	r.keys("gg'c")
	if cursor(l) != 4 {
		t.Fatalf("'c went to %d, want the song's new row 4", cursor(l))
	}
	r.keys("u")
	r.keys("'c")
	r.expectNotice(i18n.InputMsgMarkNotSet)
	r.keys("<C-r>gg'c")
	if cursor(l) != 4 {
		t.Fatalf("redo did not restore the mark: %d", cursor(l))
	}
	r.keys(":")
	r.typeText("delm c")
	r.keys("<CR>'c")
	r.expectNotice(i18n.InputMsgMarkNotSet)
	r.keys("ma:delm!<CR>'a")
	r.expectNotice(i18n.InputMsgMarkNotSet)
}

func TestUppercaseMarksPinThePage(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	openList(t, r, "p1", 5)
	r.keys("mQ")
	if ref, ok := r.a.lib.Marked('Q'); !ok || ref.ID != "p1" {
		t.Fatalf("mQ pinned %+v %v", ref, ok)
	}
	openList(t, r, "p2", 5)
	r.keys("mR")
	r.keys("mQ")
	if ref, _ := r.a.lib.Marked('Q'); ref.ID != "p2" {
		t.Fatal("mQ did not move the letter")
	}
	r.keys("u")
	if ref, _ := r.a.lib.Marked('Q'); ref.ID != "p1" {
		t.Fatalf("u did not give Q back to p1: %+v", ref)
	}
	if ref, _ := r.a.lib.Marked('R'); ref.ID != "p2" {
		t.Fatalf("u lost R: %+v", ref)
	}
	r.keys("'Q")
	if rt, _ := r.a.router.Current(); rt.Ref.ID != "p1" {
		t.Fatalf("'Q opened %+v", rt)
	}
	r.keys("'Z")
	r.expectNotice(i18n.InputMsgMarkNotSet)
	r.keys(":")
	r.typeText("delm R")
	r.keys("<CR>")
	if _, ok := r.a.lib.Marked('R'); ok {
		t.Fatal(":delm R kept the pin")
	}
	r.keys(":marks<CR>")
	if !r.a.ist().overlay {
		t.Fatal(":marks did not open the list")
	}
	c, _ := r.a.marksContent("")
	if len(c.Groups) != 1 || len(c.Groups[0].Items) != 1 || c.Groups[0].Items[0].Keys != "Q" {
		t.Fatalf(":marks lists %+v", c.Groups)
	}
	r.keys("q:")
	r.typeText("marks z")
	r.keys("<CR>")
	r.expectNotice(i18n.InputMsgNoMarks)
}

func TestMarksSurviveARestart(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	openList(t, r, "p1", 20)
	r.keys("3jma9jmb")
	openList(t, r, "p2", 20)
	r.keys("mK")
	ui := r.a.snapshotUI()
	pins, letters := r.a.lib.Pinned()
	snap := persist.Snapshot{UI: ui}
	for i, p := range pins {
		snap.Pins = append(snap.Pins, p.Ref)
		snap.PinMarks = append(snap.PinMarks, letters[i])
	}
	b, err := persist.Encode(snap.Encode())
	if err != nil {
		t.Fatal(err)
	}
	st, err := persist.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	back := persist.SnapshotOf(st)
	if len(back.UI.Marks) != 2 || !slices.Equal(back.PinMarks, []rune{'K'}) {
		t.Fatalf("round trip marks %+v pins %q", back.UI.Marks, back.PinMarks)
	}
	fresh := newRig(t, 120, 40, fake.Options{})
	fresh.a.restoreUI(back.UI)
	l := openList(t, fresh, "p1", 20)
	fresh.keys("'b")
	if cursor(l) != 12 {
		t.Fatalf("'b after restart went to %d", cursor(l))
	}
}

func TestMarkStoreIsBounded(t *testing.T) {
	var b markBook
	for i := range persist.MaxMarkPages + 20 {
		rt := intent.Route{Page: intent.PagePlaylist, Ref: music.ItemRef{Kind: music.KindPlaylist, ID: "p" + strconv.Itoa(i)}}
		for n := 'a'; n <= 'z'; n++ {
			b.apply(markEdit{rt: rt, name: n, pos: markPos{idx: i}, set: true})
		}
	}
	if len(b.pages) != persist.MaxMarkPages || len(b.save()) != persist.MaxMarks {
		t.Fatalf("%d pages, %d saved marks", len(b.pages), len(b.save()))
	}
	if _, ok := b.get(intent.Route{Page: intent.PagePlaylist, Ref: music.ItemRef{Kind: music.KindPlaylist, ID: "p0"}}, 'a'); ok {
		t.Fatal("the least recently used page was kept")
	}
	b.get(intent.Route{Page: intent.PagePlaylist, Ref: music.ItemRef{Kind: music.KindPlaylist, ID: "p30"}}, 'a')
	if saved := b.save(); saved[0].ID != "p30" || saved[len(saved)-1].ID != "p20" {
		t.Fatalf("saved marks are not newest first: %s … %s", saved[0].ID, saved[len(saved)-1].ID)
	}
	_ = keymap.ActMark
}
