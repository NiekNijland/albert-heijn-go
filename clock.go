package albertheijn

import (
	"context"
	"fmt"
	"time"
)

// Clock is the source of time and sleeping, injectable so tests do not have to wait.
type Clock interface {
	// Sleep waits for d or until ctx is done, in which case it returns the context error.
	Sleep(ctx context.Context, d time.Duration) error
	// Now returns the current time, used for token expiry, Retry-After dates and the default
	// Bonus date.
	Now() time.Time
}

// SystemClock is the Clock backed by the time package.
type SystemClock struct{}

// Sleep waits for d or until ctx is done.
func (SystemClock) Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}

	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return fmt.Errorf("sleeping: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

// Now returns the current time.
func (SystemClock) Now() time.Time {
	return time.Now()
}
