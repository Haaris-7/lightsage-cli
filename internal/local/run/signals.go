package run

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
)

var StopSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

const ForceExitGrace = 5 * time.Second

type InterruptOptions struct {
	// OnFirst is called on the first signal, before cleanup.
	OnFirst func()
	Exit    func(code int)
	Grace   time.Duration
	// Signals replaces the process's signals, for tests.
	Signals chan os.Signal
	Stderr  io.Writer
}

// OnInterrupt starts cleanup on Ctrl-C, SIGTERM or SIGHUP. A second signal waits briefly for that
// cleanup to finish, then exits with 130. The returned function stops listening.
func OnInterrupt(cleanup func(), o InterruptOptions) func() {
	if o.Exit == nil {
		o.Exit = os.Exit
	}
	if o.Grace == 0 {
		o.Grace = ForceExitGrace
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
	ch := o.Signals
	if ch == nil {
		ch = make(chan os.Signal, 2)
		signal.Notify(ch, StopSignals...)
	}
	stop := make(chan struct{})
	go func() {
		var cleaned chan struct{}
		for {
			select {
			case <-stop:
				return
			case <-ch:
			}
			if cleaned == nil {
				if o.OnFirst != nil {
					o.OnFirst()
				}
				cleaned = make(chan struct{})
				go func(done chan struct{}) {
					defer close(done)
					cleanup()
				}(cleaned)
				continue
			}
			fmt.Fprintln(o.Stderr, "Stopping now.")
			timer := time.NewTimer(o.Grace)
			select {
			case <-cleaned:
			case <-timer.C:
			}
			timer.Stop()
			o.Exit(130)
			return
		}
	}()
	var once bool
	return func() {
		if once {
			return
		}
		once = true
		if o.Signals == nil {
			signal.Stop(ch)
		}
		close(stop)
	}
}
