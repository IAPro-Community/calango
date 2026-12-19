package main

import (
	"context"
	"time"
)

// approvalSweepInterval is how often overdue pending approvals are expired.
const approvalSweepInterval = 15 * time.Minute

// approvalSweeper expires pending approvals past their deadline. The approvals
// service implements it.
type approvalSweeper interface {
	Sweep(ctx context.Context) (int, error)
}

// runApprovalSweep expires overdue approvals at startup and then once per interval,
// so a card nobody decided turns into `expired` with its audit entry even when no
// request touches it. It stops when ctx is canceled.
func runApprovalSweep(ctx context.Context, sweeper approvalSweeper, every time.Duration, onResult func(int, error)) {
	sweep := func() {
		if ctx.Err() != nil {
			return
		}
		n, err := sweeper.Sweep(ctx)
		if onResult != nil {
			onResult(n, err)
		}
	}
	sweep()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sweep()
		}
	}
}
