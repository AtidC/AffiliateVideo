package server

import (
	"sync"
	"time"
)

type dailyQuotaEntry struct {
	day   string
	count int
}

// DailyRateLimiter enforces per-user daily request quotas split between free
// and paid (has topped up) users. Zero or negative limits disable enforcement.
type DailyRateLimiter struct {
	mu        sync.Mutex
	freeLimit int
	paidLimit int
	counts    map[string]dailyQuotaEntry
	now       func() time.Time
}

func NewDailyRateLimiter(freeLimit, paidLimit int) *DailyRateLimiter {
	return &DailyRateLimiter{
		freeLimit: freeLimit,
		paidLimit: paidLimit,
		counts:    map[string]dailyQuotaEntry{},
		now:       time.Now,
	}
}

// Allow checks and consumes one unit of today's UTC quota for userID.
// Returns (allowed, remaining, activeLimit). When activeLimit <= 0, the call
// is unlimited and remaining is -1.
func (l *DailyRateLimiter) Allow(userID string, isPaid bool) (bool, int, int) {
	if l == nil {
		return true, -1, 0
	}
	limit := l.freeLimit
	if isPaid {
		limit = l.paidLimit
	}
	if limit <= 0 {
		return true, -1, 0
	}
	today := l.now().UTC().Format("2006-01-02")

	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.counts) > 256 {
		for k, v := range l.counts {
			if v.day != today {
				delete(l.counts, k)
			}
		}
	}
	entry := l.counts[userID]
	if entry.day != today {
		entry = dailyQuotaEntry{day: today, count: 0}
	}
	if entry.count >= limit {
		return false, 0, limit
	}
	entry.count++
	l.counts[userID] = entry
	return true, limit - entry.count, limit
}
