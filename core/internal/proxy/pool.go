package proxy

import (
	"fmt"
	"hash/fnv"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/logx"
)

const upstreamSessionRetryDelay = 10 * time.Second

const burstIdle = 90 * time.Second

type pooledProxySession struct {
	mu      sync.Mutex
	session proxySession
	healthy bool
	retired bool
	refs    int
	lastUse time.Time
}

type proxySessionPool struct {
	create         func() (proxySession, error)
	setCreateToken func(string)
	sessions       []*pooledProxySession
	clientSlots    map[string]int
	next           atomic.Uint64
	tokenMu        sync.RWMutex
	currentToken   string

	mu        sync.Mutex
	closed    bool
	done      chan struct{}
	closeOnce sync.Once
	// With burst enabled, only slot zero is kept warm permanently. The
	// optional second slot is dialed in the background on overlapping opens.
	burst      bool
	growing    bool
	nextBurst  time.Time
	burstTimer *time.Timer
}

// Called once, before publishing a pool created with one working session.
func (p *proxySessionPool) enableBurst() {
	p.sessions = append(p.sessions, nil)
	p.burst = true
}

func (p *proxySessionPool) considerBurst(primary *pooledProxySession) {
	primary.mu.Lock()
	overlap := primary.refs > 1
	primary.mu.Unlock()
	if !overlap {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.growing || p.sessions[1] != nil || time.Now().Before(p.nextBurst) {
		return
	}
	p.growing = true
	go func() {
		defer func() {
			p.mu.Lock()
			p.growing = false
			p.nextBurst = time.Now().Add(upstreamSessionRetryDelay)
			p.mu.Unlock()
		}()
		p.replenishSlot(1)
	}()
}

// A stream already using a retiring slot is always allowed to finish. The
// timer is stopped on shutdown and never starts for idle countries.
func (p *proxySessionPool) trimBurst() {
	p.mu.Lock()
	if p.closed || p.sessions[1] == nil {
		p.mu.Unlock()
		return
	}
	spare := p.sessions[1]
	spare.mu.Lock()
	remaining := burstIdle - time.Since(spare.lastUse)
	if spare.refs > 0 {
		remaining = burstIdle
	}
	if remaining > 0 {
		spare.mu.Unlock()
		p.burstTimer.Reset(remaining)
		p.mu.Unlock()
		return
	}
	spare.retired = true
	spare.mu.Unlock()
	p.sessions[1] = nil
	p.mu.Unlock()
	spare.retire()
}

func newProxySessionPool(size int, create func() (proxySession, error), setCreateToken ...func(string)) (*proxySessionPool, error) {
	if size < 1 {
		return nil, fmt.Errorf("upstream session pool size must be at least 1")
	}

	pool := &proxySessionPool{
		create:      create,
		sessions:    make([]*pooledProxySession, size),
		clientSlots: make(map[string]int),
		done:        make(chan struct{}),
	}
	if len(setCreateToken) > 0 {
		pool.setCreateToken = setCreateToken[0]
	}
	successes := 0
	var firstErr error
	for i := 0; i < size; i++ {
		session, err := create()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			logx.Warn("creating upstream session failed slot=%d size=%d err=%s", i+1, size, logx.Err(err))
			continue
		}
		pool.sessions[i] = newPooledProxySession(session)
		successes++
	}
	if successes == 0 {
		_ = pool.Close()
		return nil, fmt.Errorf("creating upstream session pool: %w", firstErr)
	}
	if successes < size {
		logx.Warn("upstream proxy session pool partially established available=%d desired=%d affinity=client-ip failover=enabled", successes, size)
		for i := range pool.sessions {
			if pool.sessions[i] == nil {
				go pool.replenishSlot(i)
			}
		}
	} else if size > 1 {
		logx.Info("upstream proxy session pool established size=%d affinity=client-ip failover=enabled", successes)
	}
	return pool, nil
}

func newPooledProxySession(session proxySession) *pooledProxySession {
	return &pooledProxySession{
		session: session,
		healthy: true,
	}
}

func (p *proxySessionPool) OpenTunnel(authority string) (net.Conn, error) {
	return p.openTunnel(authority, "")
}

// IsAlive also retires dead slots immediately. A slot whose keepalive failed
// is replenished in the background even when no SOCKS client is making
// requests; false tells the controller to replace the whole pool when none
// of its sessions remain usable.
func (p *proxySessionPool) IsAlive() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return false
	}
	sessions := append([]*pooledProxySession(nil), p.sessions...)
	p.mu.Unlock()

	alive := false
	for i, pooled := range sessions {
		if pooled == nil {
			continue
		}
		if _, ok := pooled.acquire(); ok {
			alive = true
			pooled.release()
			continue
		}
		if pooled.needsRetire() {
			p.retireSlot(i, pooled)
		}
	}
	return alive
}

func (p *proxySessionPool) OpenTunnelForClient(authority, clientKey string) (net.Conn, error) {
	return p.openTunnel(authority, clientKey)
}

func (p *proxySessionPool) UpdateToken(token string) error {
	if strings.TrimSpace(token) == "" {
		return fmt.Errorf("empty proxy session token")
	}
	if p == nil {
		return ErrNoUsableSession
	}
	p.tokenMu.Lock()
	p.currentToken = token
	p.tokenMu.Unlock()
	if p.setCreateToken != nil {
		p.setCreateToken(token)
	}

	p.mu.Lock()
	sessions := append([]*pooledProxySession(nil), p.sessions...)
	p.mu.Unlock()
	updated := 0
	for _, pooled := range sessions {
		if pooled == nil {
			continue
		}
		session, ok := pooled.acquire()
		if !ok {
			continue
		}
		updater, ok := session.(proxySessionTokenUpdater)
		if !ok {
			pooled.release()
			return fmt.Errorf("upstream session does not support token update")
		}
		if err := updater.UpdateToken(token); err != nil {
			pooled.release()
			return err
		}
		pooled.release()
		updated++
	}
	if updated == 0 {
		return ErrNoUsableSession
	}
	return nil
}

func (p *proxySessionPool) applyCurrentToken(session proxySession) error {
	p.tokenMu.RLock()
	token := p.currentToken
	p.tokenMu.RUnlock()
	if token == "" {
		return nil
	}
	updater, ok := session.(proxySessionTokenUpdater)
	if !ok {
		return fmt.Errorf("upstream session does not support token update")
	}
	return updater.UpdateToken(token)
}

func (p *proxySessionPool) openTunnel(authority, clientKey string) (net.Conn, error) {
	if p == nil || len(p.sessions) == 0 {
		return nil, ErrNoUsableSession
	}

	start := p.nextSlot(clientKey)
	var lastErr error
	for i := 0; i < len(p.sessions); i++ {
		slot := (start + i) % len(p.sessions)
		pooled := p.slot(slot)
		if pooled == nil {
			continue
		}
		session, ok := pooled.acquire()
		if !ok {
			// A slot the keepalive marked unhealthy stays skipped until it is
			// retired, so retire it here to trigger background replenishment.
			if pooled.needsRetire() {
				p.setClientFallback(clientKey, start, slot, (slot+1)%len(p.sessions))
				p.retireSlot(slot, pooled)
			}
			continue
		}
		if p.burst && slot == 0 {
			p.considerBurst(pooled)
		}
		conn, err := session.OpenTunnel(authority)
		if err == nil {
			p.rememberClientSlot(clientKey, start, slot)
			release := pooled.release
			if p.burst && slot == 1 {
				release = pooled.releaseBurstTunnel
			}
			return &pooledTunnelConn{
				Conn:    conn,
				release: release,
			}, nil
		}
		pooled.release()
		lastErr = err
		if !shouldRebuildProxySession(err) {
			return nil, err
		}
		p.setClientFallback(clientKey, start, slot, (slot+1)%len(p.sessions))
		p.retireSlot(slot, pooled)
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, ErrNoUsableSession
}

func (p *proxySessionPool) nextSlot(clientKey string) int {
	if clientKey == "" {
		return int((p.next.Add(1) - 1) % uint64(len(p.sessions)))
	}

	p.mu.Lock()
	if slot, ok := p.clientSlots[clientKey]; ok {
		p.mu.Unlock()
		return slot
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(clientKey))
	slot := int(h.Sum32() % uint32(len(p.sessions)))
	p.clientSlots[clientKey] = slot
	p.mu.Unlock()
	return slot
}

func (p *proxySessionPool) rememberClientSlot(clientKey string, initialSlot, actualSlot int) {
	if clientKey == "" || initialSlot == actualSlot {
		return
	}
	p.mu.Lock()
	currentSlot, ok := p.clientSlots[clientKey]
	if !p.closed && ok && (currentSlot == initialSlot || p.sessions[currentSlot] == nil) {
		p.clientSlots[clientKey] = actualSlot
	}
	p.mu.Unlock()
}

func (p *proxySessionPool) setClientFallback(clientKey string, initialSlot, failedSlot, fallbackSlot int) {
	if clientKey == "" {
		return
	}
	p.mu.Lock()
	currentSlot, ok := p.clientSlots[clientKey]
	if !p.closed && ok && (currentSlot == initialSlot || currentSlot == failedSlot || p.sessions[currentSlot] == nil) {
		p.clientSlots[clientKey] = fallbackSlot
	}
	p.mu.Unlock()
}

func (p *proxySessionPool) Close() error {
	if p == nil {
		return nil
	}
	var sessions []*pooledProxySession
	p.closeOnce.Do(func() {
		close(p.done)
		p.mu.Lock()
		p.closed = true
		if p.burstTimer != nil {
			p.burstTimer.Stop()
		}
		sessions = append(sessions, p.sessions...)
		for i := range p.sessions {
			p.sessions[i] = nil
		}
		p.mu.Unlock()
	})
	var err error
	for _, pooled := range sessions {
		if pooled == nil {
			continue
		}
		if closeErr := pooled.closeNow(); err == nil {
			err = closeErr
		}
	}
	return err
}

func (p *proxySessionPool) slot(i int) *pooledProxySession {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || i < 0 || i >= len(p.sessions) {
		return nil
	}
	return p.sessions[i]
}

func (p *proxySessionPool) retireSlot(i int, expected *pooledProxySession) {
	expected.retire()

	p.mu.Lock()
	if p.closed || i < 0 || i >= len(p.sessions) || p.sessions[i] != expected {
		p.mu.Unlock()
		return
	}
	p.sessions[i] = nil
	if p.burst && i == 1 {
		if p.burstTimer != nil {
			p.burstTimer.Stop()
		}
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	go p.replenishSlot(i)
}

func (p *proxySessionPool) replenishSlot(i int) {
	for {
		p.mu.Lock()
		if p.closed || i < 0 || i >= len(p.sessions) || p.sessions[i] != nil {
			p.mu.Unlock()
			return
		}
		p.mu.Unlock()

		session, err := p.create()
		if err != nil {
			if p.burst && i == 1 {
				return
			}
			logx.Warn("replenishing upstream session failed slot=%d err=%s", i+1, logx.Err(err))
			if !p.waitOrClosed(upstreamSessionRetryDelay) {
				return
			}
			continue
		}
		// Serialize the final token check and publication with UpdateToken's
		// snapshot, including when a pass rotates during a background dial.
		p.mu.Lock()
		if p.closed || p.sessions[i] != nil {
			p.mu.Unlock()
			_ = session.Close()
			return
		}
		if err := p.applyCurrentToken(session); err != nil {
			p.mu.Unlock()
			_ = session.Close()
			if p.burst && i == 1 {
				return
			}
			logx.Warn("applying renewed token to replenished upstream session failed slot=%d err=%s", i+1, logx.Err(err))
			if !p.waitOrClosed(upstreamSessionRetryDelay) {
				return
			}
			continue
		}

		pooled := newPooledProxySession(session)
		p.sessions[i] = pooled
		if p.burst && i == 1 {
			pooled.lastUse = time.Now()
			p.burstTimer = time.AfterFunc(burstIdle, p.trimBurst)
		}
		p.mu.Unlock()
		logx.Info("upstream proxy session replenished slot=%d", i+1)
		return
	}
}

func (p *proxySessionPool) waitOrClosed(d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-p.done:
		return false
	}
}

func (p *pooledProxySession) acquire() (proxySession, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.healthy || p.retired || p.session == nil {
		return nil, false
	}
	if !isSessionAlive(p.session) {
		// The keepalive already saw this connection die. Mark it unhealthy so
		// openTunnel retires the slot and replenishes it in the background.
		p.healthy = false
		return nil, false
	}
	p.refs++
	return p.session, true
}

// needsRetire reports whether this slot holds a session that is unusable but
// has not been retired yet, so the caller can start a replacement.
func (p *pooledProxySession) needsRetire() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.retired && !p.healthy
}

func (p *pooledProxySession) release() {
	p.releaseRef(false)
}

func (p *pooledProxySession) releaseBurstTunnel() {
	p.releaseRef(true)
}

func (p *pooledProxySession) releaseRef(burstTunnel bool) {
	p.mu.Lock()
	// Count idle time from the end of real traffic. Periodic health checks
	// and token updates also take references and must not keep a spare warm.
	if burstTunnel {
		p.lastUse = time.Now()
	}
	var session proxySession
	if p.refs > 0 {
		p.refs--
	}
	if p.refs == 0 && p.retired {
		session, p.session = p.session, nil
	}
	p.mu.Unlock()
	if session != nil {
		_ = session.Close()
	}
}

func (p *pooledProxySession) retire() {
	p.mu.Lock()
	p.healthy = false
	p.retired = true
	shouldClose := p.refs == 0 && p.session != nil
	var session proxySession
	if shouldClose {
		session = p.session
		p.session = nil
	}
	p.mu.Unlock()
	if session != nil {
		_ = session.Close()
	}
}

func (p *pooledProxySession) closeNow() error {
	p.mu.Lock()
	session := p.session
	p.session = nil
	p.healthy = false
	p.retired = true
	p.mu.Unlock()
	if session == nil {
		return nil
	}
	return session.Close()
}

type pooledTunnelConn struct {
	net.Conn
	release func()
	once    sync.Once
}

func (c *pooledTunnelConn) Close() error {
	var err error
	c.once.Do(func() {
		err = c.Conn.Close()
		if c.release != nil {
			c.release()
		}
	})
	return err
}

func (c *pooledTunnelConn) CloseRead() error {
	if closeReader, ok := c.Conn.(interface{ CloseRead() error }); ok {
		return closeReader.CloseRead()
	}
	return nil
}

func (c *pooledTunnelConn) CloseWrite() error {
	if closeWriter, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return closeWriter.CloseWrite()
	}
	return nil
}
