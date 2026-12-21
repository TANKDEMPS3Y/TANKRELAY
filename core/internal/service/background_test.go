package service

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBackgroundShutdownDrainsAndRejectsNewWork(t *testing.T) {
	d := &Daemon{stop: make(chan struct{})}
	started, exited := make(chan struct{}), make(chan struct{})
	d.backgroundTask(func() {
		close(started)
		<-d.stop
		close(exited)
	})
	<-started
	d.stopBackground()
	select {
	case <-exited:
	default:
		t.Fatal("background worker survived shutdown")
	}
	var ran atomic.Bool
	d.backgroundTask(func() { ran.Store(true) })
	d.stopBackground()
	if ran.Load() {
		t.Fatal("work admitted after shutdown")
	}
}

func TestBackgroundConcurrentAdmissionAndShutdown(t *testing.T) {
	d := &Daemon{stop: make(chan struct{})}
	var callers sync.WaitGroup
	var workers atomic.Int64
	for range 100 {
		callers.Add(1)
		go func() {
			defer callers.Done()
			d.backgroundTask(func() {
				workers.Add(1)
				defer workers.Add(-1)
				<-d.stop
			})
		}()
	}
	done := make(chan struct{})
	go func() { d.stopBackground(); close(done) }()
	callers.Wait()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not drain concurrent work")
	}
	if n := workers.Load(); n != 0 {
		t.Fatalf("%d workers survived shutdown", n)
	}
}
