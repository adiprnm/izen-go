package izengo

import (
	"context"
	"sync"
)

type requestCacheKey struct{}

type requestCache struct {
	mu     sync.Mutex
	values map[string]any
}

// RequestCacheBegin attaches a fresh per-request cache to ctx.
func RequestCacheBegin(ctx context.Context) context.Context {
	return context.WithValue(ctx, requestCacheKey{}, &requestCache{values: map[string]any{}})
}

// RequestCacheFetch returns the cached value for key, computing it on a miss.
// Outside a request (no cache in ctx) it just calls compute without storing.
func RequestCacheFetch(ctx context.Context, key string, compute func() any) any {
	cache, _ := ctx.Value(requestCacheKey{}).(*requestCache)
	if cache == nil {
		return compute()
	}
	cache.mu.Lock()
	if v, ok := cache.values[key]; ok {
		cache.mu.Unlock()
		return v
	}
	cache.mu.Unlock()

	// Compute outside the lock so the compute function may itself fetch.
	value := compute()
	cache.mu.Lock()
	if existing, ok := cache.values[key]; ok {
		cache.mu.Unlock()
		return existing
	}
	cache.values[key] = value
	cache.mu.Unlock()
	return value
}

// RequestCacheClear drops one key, or the whole cache when key is empty.
func RequestCacheClear(ctx context.Context, key string) {
	cache, _ := ctx.Value(requestCacheKey{}).(*requestCache)
	if cache == nil {
		return
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if key == "" {
		cache.values = map[string]any{}
	} else {
		delete(cache.values, key)
	}
}
