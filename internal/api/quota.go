package api

import (
	"slices"
	"sync"
	"time"
)

// quota limits requests that succeed (the failures are counted by Server.attempt): so many per key
// and so many in all within a window. The total also bounds the memory.
type quota struct {
	window time.Duration
	total  int

	mu   sync.Mutex
	used []*quotaUse // oldest first
}

type quotaUse struct {
	at   time.Time
	keys []string
}

type quotaKey struct {
	key string
	max int
}

// take counts a request for every key. ok is false when a key or the total is at its limit; undo
// takes the request back.
func (q *quota) take(now time.Time, keys ...quotaKey) (undo func(), ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.used = slices.DeleteFunc(q.used, func(u *quotaUse) bool { return now.Sub(u.at) >= q.window })
	if len(q.used) >= q.total {
		return nil, false
	}
	mine := &quotaUse{at: now}
	for _, k := range keys {
		n := 0
		for _, u := range q.used {
			if slices.Contains(u.keys, k.key) {
				n++
			}
		}
		if n >= k.max {
			return nil, false
		}
		mine.keys = append(mine.keys, k.key)
	}
	q.used = append(q.used, mine)
	return func() {
		q.mu.Lock()
		defer q.mu.Unlock()
		q.used = slices.DeleteFunc(q.used, func(u *quotaUse) bool { return u == mine })
	}, true
}
