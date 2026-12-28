//go:build unix

package pty

import (
	"context"
	"fmt"
	"sync"

	sdkospty "github.com/IAPro-Community/IAPro-SDK/ospty"
)

// sdkProcess wraps IAPro-SDK/ospty.Session to satisfy Calango's Process contract
// while sharing the hardened cross-platform PTY/ConPTY implementation.
type sdkProcess struct {
	session sdkospty.Session
	done    chan struct{}
	code    int

	closeOnce sync.Once
	closeErr  error
}

func start(opts Options) (Process, error) {
	// Always pass a non-nil Env slice so the child never inherits daemon secrets.
	env := make([]string, len(opts.Env))
	copy(env, opts.Env)
	session, err := sdkospty.Start(context.Background(), opts.Path, sdkospty.Options{
		Args: opts.Args,
		Env:  env,
		Dir:  opts.Dir,
		Cols: opts.Cols,
		Rows: opts.Rows,
	})
	if err != nil {
		return nil, fmt.Errorf("pty: start %s: %w", opts.Path, err)
	}
	p := &sdkProcess{
		session: session,
		done:    make(chan struct{}),
		code:    -1,
	}
	go p.wait()
	return p, nil
}

func (p *sdkProcess) wait() {
	code, _ := p.session.Wait()
	p.code = code
	close(p.done)
}

func (p *sdkProcess) Read(b []byte) (int, error)  { return p.session.Read(b) }
func (p *sdkProcess) Write(b []byte) (int, error) { return p.session.Write(b) }
func (p *sdkProcess) Pid() int                    { return p.session.PID() }
func (p *sdkProcess) Done() <-chan struct{}       { return p.done }

func (p *sdkProcess) ExitCode() int {
	<-p.done
	return p.code
}

func (p *sdkProcess) Resize(cols, rows uint16) error {
	if err := validateSize(cols, rows); err != nil {
		return err
	}
	return p.session.Resize(cols, rows)
}

// Close terminates the process tree first, then closes the underlying PTY/ConPTY.
func (p *sdkProcess) Close() error {
	p.closeOnce.Do(func() {
		killExtraTree(p.session.PID())
		_ = p.session.KillTree()
		p.closeErr = p.session.Close()
	})
	return p.closeErr
}
