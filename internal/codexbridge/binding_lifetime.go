package codexbridge

import (
	"context"
	"io"
	"time"
)

// This is Run's actual accepted-connection lifecycle. Retire publication before
// transport close can release already-read observer frames during drain.
func runFrontendLifetime(ctx context.Context, ticks <-chan time.Time, down, up io.Closer, ended <-chan error, binding *frontendBinding) {
	var retry *time.Timer
	var retryTick <-chan time.Time
	stopRetry := func() {
		if retry != nil {
			retry.Stop()
			retry, retryTick = nil, nil
		}
	}
	defer stopRetry()
	onTick := func() {
		stopRetry()
		if ctx.Err() == nil {
			if delay := binding.tick(); delay > 0 {
				retry = time.NewTimer(delay)
				retryTick = retry.C
			}
		}
	}
	stop := func(remaining int) {
		binding.close()
		_ = down.Close()
		_ = up.Close()
		for range remaining {
			<-ended
		}
	}
	for {
		if ctx.Err() != nil {
			stop(2)
			return
		}
		select {
		case <-ended:
			stop(1)
			return
		case <-ctx.Done():
			stop(2)
			return
		case <-ticks:
			onTick()
		case <-retryTick:
			stopRetry()
			select {
			case <-ended:
				stop(1)
				return
			default:
			}
			select {
			case <-ticks:
				onTick()
			default:
				if ctx.Err() == nil {
					binding.retryHeartbeat()
				}
			}
		}
	}
}
