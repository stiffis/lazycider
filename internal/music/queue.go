package music

import "strings"

type Queue struct {
	Items   []Track
	Current int
	Hash    uint64
}

func (q Queue) valid() bool { return q.Current >= 0 && q.Current < len(q.Items) }

func (q Queue) Upcoming() []Track {
	if !q.valid() {
		return nil
	}
	return q.Items[q.Current+1:]
}

func (q Queue) History() []Track {
	if !q.valid() {
		return nil
	}
	return q.Items[:q.Current]
}

func (q Queue) ResolveCurrent(trackID string) Queue {
	if !q.valid() {
		q.Current = -1
		if id := strings.TrimSpace(trackID); id != "" {
			for i := range q.Items {
				if strings.TrimSpace(q.Items[i].Ref.ID) == id {
					q.Current = i
					break
				}
			}
		}
	}
	q.Hash = queueHash(q.Items, q.Current)
	return q
}

const (
	fnvOffset64 = 14695981039346656037
	fnvPrime64  = 1099511628211
)

func queueHash(items []Track, current int) uint64 {
	h := uint64(fnvOffset64)
	for i := range items {
		id := items[i].Ref.ID
		for j := 0; j < len(id); j++ {
			h ^= uint64(id[j])
			h *= fnvPrime64
		}
		h *= fnvPrime64
	}
	c := uint64(int64(current))
	for k := 0; k < 8; k++ {
		h ^= c & 0xff
		h *= fnvPrime64
		c >>= 8
	}
	return h
}

type PlayRequest struct {
	Item      ItemRef
	Container ItemRef
	Index     int
	Shuffle   bool
}
