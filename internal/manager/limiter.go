package manager

import (
	"context"
	"sync"
)

// serverLimiter bounds the number of simultaneously active connections per
// server (host:port), across every download of a Manager.
type serverLimiter struct {
	mu    sync.Mutex
	limit int
	sems  map[string]chan struct{}
}

func newServerLimiter(limit int) *serverLimiter {
	return &serverLimiter{limit: limit, sems: make(map[string]chan struct{})}
}

// acquire blocks until a connection slot for key is free (or ctx is done).
// The returned function releases the slot.
func (l *serverLimiter) acquire(ctx context.Context, key string) (release func(), err error) {
	l.mu.Lock()
	sem, ok := l.sems[key]
	if !ok {
		sem = make(chan struct{}, l.limit)
		l.sems[key] = sem
	}
	l.mu.Unlock()

	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
