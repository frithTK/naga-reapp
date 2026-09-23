package rpc

import (
	"context"
	"sync"
	"time"
)

// Serial runs callbacks one at a time, optionally with a minimum gap
// between them. ipatool processes share cookies.json and the keyring, so
// store calls must not overlap.
type Serial struct {
	mu     sync.Mutex
	minGap time.Duration
	last   time.Time
}

func NewSerial(minGap time.Duration) *Serial {
	return &Serial{minGap: minGap}
}

func (s *Serial) Do(ctx context.Context, fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.minGap > 0 && !s.last.IsZero() {
		wait := s.minGap - time.Since(s.last)
		if wait > 0 {
			timer := time.NewTimer(wait)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	err := fn()
	s.last = time.Now()
	return err
}
