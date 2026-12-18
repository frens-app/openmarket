package marketplace

import (
	"context"
	"sync"
	"time"
)

type cacheEntry[T any] struct {
	value   T
	expires time.Time
}
type flight[T any] struct {
	done  chan struct{}
	value T
	err   error
}

// Bounded, process-local caches. Failed or canceled fetches are never cached.
type cache[T any] struct {
	mu      sync.Mutex
	entries map[string]cacheEntry[T]
	flights map[string]*flight[T]
	ttl     time.Duration
	max     int
}

func newCache[T any](ttl time.Duration, max int) *cache[T] {
	return &cache[T]{entries: make(map[string]cacheEntry[T]), flights: make(map[string]*flight[T]), ttl: ttl, max: max}
}

func (c *cache[T]) get(ctx context.Context, key string, fetch func(context.Context) (T, error)) (T, error) {
	c.mu.Lock()
	if hit, ok := c.entries[key]; ok && time.Now().Before(hit.expires) {
		c.mu.Unlock()
		return hit.value, nil
	}
	if pending, ok := c.flights[key]; ok {
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		case <-pending.done:
			return pending.value, pending.err
		}
	}
	f := &flight[T]{done: make(chan struct{})}
	c.flights[key] = f
	c.mu.Unlock()
	f.value, f.err = fetch(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if f.err == nil {
		c.storeLocked(key, f.value, time.Now().Add(c.ttl))
	}
	delete(c.flights, key)
	close(f.done)
	return f.value, f.err
}

func (c *cache[T]) storeLocked(key string, value T, expiry time.Time) {
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.max {
		var oldest string
		var expires time.Time
		for k, v := range c.entries {
			if expires.IsZero() || v.expires.Before(expires) {
				oldest, expires = k, v.expires
			}
		}
		delete(c.entries, oldest)
	}
	c.entries[key] = cacheEntry[T]{value, expiry}
}

// An observation supplied by another operation keeps its original age.
// Replaying a cached detail must not replace a newer feed observation.
func (c *cache[T]) observe(key string, value T, observed time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	expiry := observed.Add(c.ttl)
	if expiry.After(c.entries[key].expires) && time.Now().Before(expiry) {
		c.storeLocked(key, value, expiry)
	}
}

func (c *cache[T]) lookup(key string) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	hit, ok := c.entries[key]
	return hit.value, ok && time.Now().Before(hit.expires)
}
