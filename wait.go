package viya

import (
	"context"
	"time"
)

// waitForState polls immediately, then at interval, until isDone reports true
// or the context ends. It returns the most recent value on error or timeout.
func waitForState[T any](
	ctx context.Context,
	interval time.Duration,
	get func(context.Context) (T, error),
	isDone func(T) bool,
) (T, error) {
	var current T
	if interval <= 0 {
		interval = time.Second
	}
	if err := ctx.Err(); err != nil {
		return current, err
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		next, err := get(ctx)
		if err != nil {
			return current, err
		}
		current = next
		if isDone(current) {
			return current, nil
		}

		select {
		case <-ctx.Done():
			return current, ctx.Err()
		case <-ticker.C:
		}
	}
}
