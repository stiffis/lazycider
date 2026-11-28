package lyrics

import (
	"container/list"
	"strconv"
	"strings"
	"time"

	"github.com/stiffis/lazycider/internal/music"
)

type cacheEntry struct {
	key string
	doc music.Lyrics
}

type cache struct {
	max    int
	ttl    time.Duration
	order  *list.List
	byKey  map[string]*list.Element
	misses map[string]time.Time
}

const maxMisses = 256

func newCache(max int, ttl time.Duration) *cache {
	return &cache{max: max, ttl: ttl, order: list.New(), byKey: map[string]*list.Element{}, misses: map[string]time.Time{}}
}

func cacheKey(q Query) string {
	if id := strings.TrimSpace(q.Track.Ref.ID); id != "" {
		return "id\x00" + strconv.Itoa(int(q.Track.Ref.Kind)) + "\x00" + strconv.Itoa(int(q.Track.Ref.Origin)) + "\x00" + id
	}
	secs := int64((q.Duration + time.Second/2) / time.Second)
	norm := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
	return "meta\x00" + norm(q.Track.Title) + "\x00" + norm(q.Track.Artist) + "\x00" + norm(q.Track.Album) + "\x00" + strconv.FormatInt(secs, 10)
}

func (c *cache) get(key string) (music.Lyrics, bool) {
	if c.max <= 0 {
		return music.Lyrics{}, false
	}
	el, ok := c.byKey[key]
	if !ok {
		return music.Lyrics{}, false
	}
	c.order.MoveToFront(el)
	return el.Value.(*cacheEntry).doc, true
}

func (c *cache) put(key string, doc music.Lyrics) {
	if c.max <= 0 {
		return
	}
	delete(c.misses, key)
	if el, ok := c.byKey[key]; ok {
		el.Value.(*cacheEntry).doc = doc
		c.order.MoveToFront(el)
		return
	}
	c.byKey[key] = c.order.PushFront(&cacheEntry{key: key, doc: doc})
	for c.order.Len() > c.max {
		last := c.order.Back()
		c.order.Remove(last)
		delete(c.byKey, last.Value.(*cacheEntry).key)
	}
}

func (c *cache) missed(key string, now time.Time) bool {
	if c.ttl <= 0 {
		return false
	}
	at, ok := c.misses[key]
	if !ok {
		return false
	}
	if now.Sub(at) >= c.ttl || now.Before(at) {
		delete(c.misses, key)
		return false
	}
	return true
}

func (c *cache) miss(key string, now time.Time) {
	if c.ttl <= 0 {
		return
	}
	if len(c.misses) >= maxMisses {
		for k, at := range c.misses {
			if now.Sub(at) >= c.ttl {
				delete(c.misses, k)
			}
		}
		for k := range c.misses {
			if len(c.misses) < maxMisses {
				break
			}
			delete(c.misses, k)
		}
	}
	c.misses[key] = now
}
