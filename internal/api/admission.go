package api

import "time"

// jobBudget is a token bucket. The service holds its mutex while using it.
type jobBudget struct {
	burst    int
	interval time.Duration
	credits  time.Duration
	updated  time.Time
}

func newJobBudget(burst int, interval time.Duration) jobBudget {
	return jobBudget{burst: burst, interval: interval, credits: time.Duration(burst) * interval}
}

// take returns how long the caller must wait, or zero after consuming a token.
func (b *jobBudget) take(now time.Time) time.Duration {
	if elapsed := now.Sub(b.updated); !b.updated.IsZero() && elapsed > 0 {
		capacity := time.Duration(b.burst) * b.interval
		b.credits += min(elapsed, capacity-b.credits)
	}
	b.updated = now
	if b.credits < b.interval {
		return b.interval - b.credits
	}
	b.credits -= b.interval
	return 0
}
