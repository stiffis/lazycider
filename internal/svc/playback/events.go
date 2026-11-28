package playback

import (
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
)

func (s *Service) apply(st music.Status, evs []event.Event) ([]event.Event, bool) {
	prev := s.status
	diff := prev.Diff(st, s.prof.SeekTol)
	s.status = prev.Merge(st)
	if diff == 0 {
		return evs, false
	}
	from, to := trackID(prev), trackID(s.status)
	changed := diff&music.FieldTrack != 0 && to != "" && to != from
	if changed {
		evs = append(evs, event.TrackChanged{From: prev.Track.Ref, To: s.status.Track.Ref, Track: s.status.Track})
	}
	evs = append(evs, event.PlaybackChanged{Changed: diff, Status: s.status})
	return evs, changed
}

func (s *Service) applyQueue(q music.Queue, err error, evs []event.Event) []event.Event {
	if err != nil {
		s.queueErr = true
		return append(evs, event.QueueFailed{Err: err})
	}
	s.queueStale = false
	q = q.ResolveCurrent(trackID(s.status))
	if s.queueKnown && !s.queueErr && q.Hash == s.queue.Hash {
		return evs
	}
	s.queue, s.queueKnown, s.queueErr = q, true, false
	s.queueRev++
	return append(evs, event.QueueChanged{Queue: q, Rev: s.queueRev})
}
