package messaging

import (
	"context"
	"time"
)

const firstDelay = 500 * time.Millisecond

// Backoff doubles the delay between attempts up to a maximum.
type Backoff struct {
	Max  time.Duration
	next time.Duration
}

// Next returns the delay before the next attempt.
func (b *Backoff) Next() time.Duration {
	delay := min(max(b.next, firstDelay), b.Max)
	b.next = delay * 2
	return delay
}

// Reset starts again from the shortest delay.
func (b *Backoff) Reset() { b.next = 0 }

// Sleep waits and returns true, or returns false as soon as ctx is done.
func Sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}
