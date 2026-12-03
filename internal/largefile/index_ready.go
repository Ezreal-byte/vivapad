package largefile

import (
	"context"
	"os"
)

// WaitInitialIndex waits on index wakeups, without polling or clock assumptions.
// Use only on a newly opened, unpublished recovery handle: it temporarily owns
// the wake callback. Normal viewer opens remain asynchronous and unchanged.
func (file *File) WaitInitialIndex(ctx context.Context) error {
	if !file.begin() {
		return os.ErrClosed
	}
	defer file.work.Done()
	wake := make(chan struct{}, 1)
	file.SetWake(func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	defer file.SetWake(nil)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := file.Progress()
		if p.Err != nil {
			return p.Err
		}
		if p.Done {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-file.ctx.Done():
			return os.ErrClosed
		case <-wake:
		}
	}
}
