package lyrics

import "time"

type breaker struct {
	after     int
	misses    int
	openUntil time.Time
}

func (b *breaker) open(now time.Time) bool {
	return !b.openUntil.IsZero() && now.Before(b.openUntil)
}

func (b *breaker) hit() {
	b.misses = 0
	b.openUntil = time.Time{}
}

func (b *breaker) miss(now time.Time, halfOpen time.Duration) {
	b.misses++
	if b.after > 0 && b.misses >= b.after && halfOpen > 0 {
		b.openUntil = now.Add(halfOpen)
	}
}
