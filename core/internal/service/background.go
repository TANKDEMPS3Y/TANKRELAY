package service

import "sync"

// backgroundWork owns asynchronous daemon work across engine restarts. Closing
// the gate before waiting prevents a worker from adding work during shutdown.
type backgroundWork struct {
	mu      sync.Mutex
	closing bool
	wg      sync.WaitGroup
}

func (d *Daemon) backgroundTask(f func()) {
	b := &d.background
	b.mu.Lock()
	if b.closing {
		b.mu.Unlock()
		return
	}
	b.wg.Add(1)
	b.mu.Unlock()
	go func() {
		defer b.wg.Done()
		f()
	}()
}

func (d *Daemon) stopBackground() {
	d.stopOnce.Do(func() { close(d.stop) })
	b := &d.background
	b.mu.Lock()
	b.closing = true
	b.mu.Unlock()
	b.wg.Wait()
}
