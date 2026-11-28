package music

import (
	"testing"
	"time"
)

func tracks(ids ...string) []Track {
	out := make([]Track, len(ids))
	for i, id := range ids {
		out[i] = Track{Ref: ItemRef{Kind: KindSong, ID: id}}
	}
	return out
}

func ids(ts []Track) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Ref.ID
	}
	return out
}

func sameIDs(a []Track, want ...string) bool {
	got := ids(a)
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestInvariantB15_UpcomingIsOnlyAfterTheCurrentItem(t *testing.T) {
	q := Queue{Items: tracks("a", "b", "c", "d"), Current: 1}
	if !sameIDs(q.Upcoming(), "c", "d") || !sameIDs(q.History(), "a") {
		t.Fatalf("upcoming %v history %v", ids(q.Upcoming()), ids(q.History()))
	}
	last := Queue{Items: tracks("a", "b"), Current: 1}
	if len(last.Upcoming()) != 0 || !sameIDs(last.History(), "a") {
		t.Fatalf("last item: upcoming %v history %v", ids(last.Upcoming()), ids(last.History()))
	}
}

func TestInvariantB16_UnknownCurrentInventsNoQueue(t *testing.T) {
	for _, cur := range []int{-1, 4, 99, -7} {
		q := Queue{Items: tracks("a", "b", "c", "d"), Current: cur}
		if q.Upcoming() != nil || q.History() != nil {
			t.Errorf("Current %d invented upcoming %v history %v", cur, ids(q.Upcoming()), ids(q.History()))
		}
	}
	if (Queue{Current: 0}).Upcoming() != nil {
		t.Error("an empty queue has upcoming items")
	}
}

func TestInvariantB16_ResolveCurrentFallsBackToTheNowPlayingID(t *testing.T) {
	items := tracks("a", " b ", "c", "b")
	if q := (Queue{Items: items, Current: 2}).ResolveCurrent("a"); q.Current != 2 {
		t.Errorf("a valid marker was replaced: %d", q.Current)
	}
	if q := (Queue{Items: items, Current: -1}).ResolveCurrent(" b"); q.Current != 1 {
		t.Errorf("fallback matched %d, want the first trimmed match 1", q.Current)
	}
	if q := (Queue{Items: items, Current: 9}).ResolveCurrent("zz"); q.Current != -1 || q.Upcoming() != nil {
		t.Errorf("no match resolved to %d", q.Current)
	}
	if q := (Queue{Items: items, Current: -1}).ResolveCurrent("  "); q.Current != -1 {
		t.Errorf("a blank id matched %d", q.Current)
	}
}

func TestQueueHashCoversIDsAndCurrent(t *testing.T) {
	base := Queue{Items: tracks("a", "b", "c"), Current: 0}.ResolveCurrent("")
	if base.Hash == 0 {
		t.Fatal("hash not computed")
	}
	same := Queue{Items: tracks("a", "b", "c"), Current: 0}.ResolveCurrent("")
	if same.Hash != base.Hash {
		t.Error("hash is not deterministic")
	}
	for name, q := range map[string]Queue{
		"current":  {Items: tracks("a", "b", "c"), Current: 1},
		"order":    {Items: tracks("b", "a", "c"), Current: 0},
		"boundary": {Items: tracks("ab", "c"), Current: 0},
		"length":   {Items: tracks("a", "b"), Current: 0},
		"unknown":  {Items: tracks("a", "b", "c"), Current: -1},
	} {
		if q.ResolveCurrent("").Hash == base.Hash {
			t.Errorf("%s change kept the hash", name)
		}
	}
	titled := Queue{Items: tracks("a", "b", "c"), Current: 0}
	titled.Items[0].Title = "x"
	titled.Items[0].Duration = time.Second
	if titled.ResolveCurrent("").Hash != base.Hash {
		t.Error("hash depends on fields other than the ids")
	}
}

func TestQueueResolveCurrentDoesNotAllocate(t *testing.T) {
	q := Queue{Items: tracks("a", "b", "c"), Current: -1}
	if n := testing.AllocsPerRun(100, func() { _ = q.ResolveCurrent("c") }); n != 0 {
		t.Errorf("ResolveCurrent allocates %v times", n)
	}
}
