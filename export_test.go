package albertheijn

import (
	"context"
	"time"
)

// SetLockWait shortens the profile lock timeout so the busy path can be tested.
func (a *Auth) SetLockWait(wait time.Duration) {
	a.lockWait = wait
}

// Send performs a raw API call through the transport layer, for path validation tests.
func (c *Client) Send(ctx context.Context, method, path string) error {
	_, err := c.core.send(ctx, apiCall{method: method, path: path, params: NewObject(), safe: true})

	return err
}
