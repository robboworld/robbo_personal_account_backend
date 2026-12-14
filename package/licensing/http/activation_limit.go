package http

import (
	"sync"
	"time"
)

// activationMisses counts unknown license keys per IP on /v1/activate. A key is 48 bits, and a
// guessed one takes a seat of someone else's license. Only misses count: a school activating many
// computers from one address with a right key is not held up. 20 misses in 10 minutes is far more
// than typos, and makes guessing hopeless from one address.
var activationMisses = newMissCounter(20, 10*time.Minute)

type missCounter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	limit  int
	window time.Duration
	swept  time.Time
}

func newMissCounter(limit int, window time.Duration) *missCounter {
	return &missCounter{hits: map[string][]time.Time{}, limit: limit, window: window}
}

// recent keeps the key's misses inside the window; caller holds mu.
func (m *missCounter) recent(key string, now time.Time) []time.Time {
	cutoff := now.Add(-m.window)
	if now.Sub(m.swept) > m.window {
		for k, ts := range m.hits {
			if len(ts) == 0 || !ts[len(ts)-1].After(cutoff) {
				delete(m.hits, k)
			}
		}
		m.swept = now
	}
	kept := m.hits[key][:0]
	for _, t := range m.hits[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	m.hits[key] = kept
	return kept
}

func (m *missCounter) full(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.recent(key, time.Now())) >= m.limit
}

func (m *missCounter) hit(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	m.hits[key] = append(m.recent(key, now), now)
}
