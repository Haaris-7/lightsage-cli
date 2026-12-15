package run

import (
	"io"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestOnInterruptCleansUpOnEachSignal(t *testing.T) {
	for _, sig := range StopSignals {
		ch := make(chan os.Signal, 2)
		var cleaned atomic.Int32
		cleanedOnce := make(chan struct{})
		stop := OnInterrupt(func() {
			cleaned.Add(1)
			close(cleanedOnce)
		}, InterruptOptions{Signals: ch, Exit: func(int) { t.Error("exited") }, Stderr: io.Discard})
		ch <- sig
		<-cleanedOnce
		stop()
		stop()
		if cleaned.Load() != 1 {
			t.Errorf("%v: cleaned %d times", sig, cleaned.Load())
		}
	}
}

func TestOnInterruptExitsOnTheSecondSignal(t *testing.T) {
	ch := make(chan os.Signal, 2)
	finish := make(chan struct{})
	exited := make(chan int, 1)
	var cleaned atomic.Int32
	OnInterrupt(func() {
		cleaned.Add(1)
		<-finish
	}, InterruptOptions{Signals: ch, Exit: func(code int) { exited <- code }, Grace: 10 * time.Second, Stderr: io.Discard})
	ch <- os.Interrupt
	ch <- os.Interrupt
	select {
	case <-exited:
		t.Fatal("exited before cleanup finished")
	case <-time.After(20 * time.Millisecond):
	}
	close(finish)
	if code := <-exited; code != 130 || cleaned.Load() != 1 {
		t.Errorf("code=%d cleaned=%d", code, cleaned.Load())
	}

	stuck := make(chan os.Signal, 2)
	forced := make(chan int, 1)
	OnInterrupt(func() { select {} }, InterruptOptions{Signals: stuck, Exit: func(code int) { forced <- code }, Grace: 5 * time.Millisecond, Stderr: io.Discard})
	stuck <- syscall.SIGHUP
	stuck <- syscall.SIGHUP
	select {
	case code := <-forced:
		if code != 130 {
			t.Errorf("code = %d", code)
		}
	case <-time.After(time.Second):
		t.Fatal("didn't exit after the grace period")
	}
}
