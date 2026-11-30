package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type sweepRecorder struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (s *sweepRecorder) Sweep(context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return 1, s.err
}

func (s *sweepRecorder) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func TestRunApprovalSweepRunsAtStartupAndKeepsTicking(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sweeper := &sweepRecorder{}

	results := make(chan struct{}, 8)
	go runApprovalSweep(ctx, sweeper, 5*time.Millisecond, func(n int, err error) {
		if err != nil || n != 1 {
			t.Errorf("sweep result = (%d, %v), want (1, nil)", n, err)
		}
		select {
		case results <- struct{}{}:
		default:
		}
	})

	select {
	case <-results:
	case <-time.After(2 * time.Second):
		t.Fatal("sweep did not run at startup")
	}
	deadline := time.After(2 * time.Second)
	for sweeper.count() < 2 {
		select {
		case <-deadline:
			t.Fatalf("sweeps = %d, want at least two", sweeper.count())
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
}

func TestRunApprovalSweepStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	sweeper := &sweepRecorder{}
	done := make(chan struct{})
	go func() {
		runApprovalSweep(ctx, sweeper, time.Millisecond, nil)
		close(done)
	}()
	time.Sleep(10 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("sweep loop did not stop after cancel")
	}
}

func TestRunApprovalSweepReportsErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	boom := errors.New("injected sweep failure")
	sweeper := &sweepRecorder{err: boom}
	got := make(chan error, 1)
	go runApprovalSweep(ctx, sweeper, time.Hour, func(_ int, err error) {
		select {
		case got <- err:
		default:
		}
	})
	select {
	case err := <-got:
		if !errors.Is(err, boom) {
			t.Fatalf("reported error = %v, want the sweep failure", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("sweep error was not reported")
	}
}
