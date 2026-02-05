package distributed

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Lock provides distributed locking using Redis
type Lock struct {
	client    redis.UniversalClient
	keyPrefix string
}

// NewLock creates a new distributed lock instance
func NewLock(client redis.UniversalClient, keyPrefix string) *Lock {
	return &Lock{
		client:    client,
		keyPrefix: keyPrefix,
	}
}

// lockKey generates the full Redis key for a lock
func (l *Lock) lockKey(name string) string {
	return fmt.Sprintf("%s:lock:%s", l.keyPrefix, name)
}

// Acquire attempts to acquire a distributed lock
// Returns true if the lock was acquired, false if it's already held by another process
// The lock will automatically expire after the TTL to prevent deadlocks
func (l *Lock) Acquire(ctx context.Context, name string, ttl time.Duration) (bool, error) {
	key := l.lockKey(name)

	// Use SETNX with expiration - atomic operation
	// Returns true only if the key was set (lock acquired)
	success, err := l.client.SetNX(ctx, key, time.Now().Unix(), ttl).Result()
	if err != nil {
		return false, fmt.Errorf("failed to acquire lock %s: %w", name, err)
	}

	return success, nil
}

// Release releases a distributed lock
// Safe to call even if lock is not held (will just be a no-op)
func (l *Lock) Release(ctx context.Context, name string) error {
	key := l.lockKey(name)

	_, err := l.client.Del(ctx, key).Result()
	if err != nil {
		return fmt.Errorf("failed to release lock %s: %w", name, err)
	}

	return nil
}

// Extend extends the TTL of an existing lock
// Returns true if the lock exists and was extended, false if it doesn't exist
func (l *Lock) Extend(ctx context.Context, name string, ttl time.Duration) (bool, error) {
	key := l.lockKey(name)

	// Only extend if the key exists
	success, err := l.client.Expire(ctx, key, ttl).Result()
	if err != nil {
		return false, fmt.Errorf("failed to extend lock %s: %w", name, err)
	}

	return success, nil
}

// IsHeld checks if a lock is currently held
func (l *Lock) IsHeld(ctx context.Context, name string) (bool, error) {
	key := l.lockKey(name)

	exists, err := l.client.Exists(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("failed to check lock %s: %w", name, err)
	}

	return exists > 0, nil
}

// WithLock executes a function while holding a distributed lock
// If the lock cannot be acquired, the function is not executed and false is returned
// The lock is automatically released after the function completes (or on error)
func (l *Lock) WithLock(ctx context.Context, name string, ttl time.Duration, fn func() error) (bool, error) {
	acquired, err := l.Acquire(ctx, name, ttl)
	if err != nil {
		return false, err
	}

	if !acquired {
		return false, nil // Lock is held by another process
	}

	// Ensure lock is released even if function panics
	defer func() {
		// Use background context for release to ensure it completes
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = l.Release(releaseCtx, name)
	}()

	// Execute the function
	if err := fn(); err != nil {
		return true, err
	}

	return true, nil
}
