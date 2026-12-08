package albertheijn

import (
	"context"
	"fmt"
	"sync"
)

// keyedLocks is a set of mutexes by key that can be abandoned when a context ends.
type keyedLocks struct {
	mu    sync.Mutex
	locks map[string]chan struct{}
}

func (k *keyedLocks) channel(key string) chan struct{} {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.locks == nil {
		k.locks = map[string]chan struct{}{}
	}

	lock, ok := k.locks[key]
	if !ok {
		lock = make(chan struct{}, 1)
		k.locks[key] = lock
	}

	return lock
}

// lock waits for the lock of key and returns its release function.
func (k *keyedLocks) lock(ctx context.Context, key string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("waiting for lock: %w", err)
	}

	lock := k.channel(key)

	select {
	case lock <- struct{}{}:
		return func() { <-lock }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("waiting for lock: %w", ctx.Err())
	}
}

// tryLock takes the lock of key without waiting and reports whether it got it.
func (k *keyedLocks) tryLock(key string) (func(), bool) {
	lock := k.channel(key)

	select {
	case lock <- struct{}{}:
		return func() { <-lock }, true
	default:
		return nil, false
	}
}
