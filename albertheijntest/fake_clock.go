package albertheijntest

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// DefaultNow is where NewFakeClock starts.
var DefaultNow = time.Date(2026, time.September, 14, 12, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // fixed test instant

// FakeClock is an albertheijn.Clock that records the requested sleeps instead of sleeping and
// advances its time by them, so retry tests never wait. It is safe for concurrent use.
type FakeClock struct {
	mu     sync.Mutex
	now    time.Time
	sleeps []time.Duration
}

// NewFakeClock creates a clock that starts at DefaultNow (2026-09-14 12:00:00 UTC).
func NewFakeClock() *FakeClock {
	return NewFakeClockAt(DefaultNow)
}

// NewFakeClockAt creates a clock that starts at the given time.
func NewFakeClockAt(now time.Time) *FakeClock {
	return &FakeClock{now: now}
}

// SetNow sets the current time.
func (c *FakeClock) SetNow(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = now
}

// Sleeps returns the requested sleeps in order.
func (c *FakeClock) Sleeps() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]time.Duration(nil), c.sleeps...)
}

// Sleep records d and advances the time by it. It returns the context error when ctx is done.
func (c *FakeClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("fake sleep: %w", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.sleeps = append(c.sleeps, d)
	c.now = c.now.Add(d)

	return nil
}

// Now returns the current fake time.
func (c *FakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}
