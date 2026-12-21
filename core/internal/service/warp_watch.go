package service

import (
	"context"
	"crypto/tls"
	"sync"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/egress"
	"github.com/armanlife/arman-vpn-client/core/internal/evasion"
	"github.com/armanlife/arman-vpn-client/core/internal/logx"
	"github.com/armanlife/arman-vpn-client/core/internal/proxy"
	"github.com/armanlife/arman-vpn-client/core/internal/warp"
)

// The way to Mozilla is watched while a session runs on it. A WARP tunnel
// that carries nothing any more, or a network that stopped letting Mozilla
// through directly (another Wi-Fi), shows as Mozilla's servers failing one
// after another; the failover would move between servers and wait, and
// never change the way (seen on a phone, 2026-12-09: another Wi-Fi, and
// no connection until the VPN was turned off and on). So each failure the
// failover would put on a server is first weighed here
// (proxy.ServerFailover.SetBlame):
//
//   - Through WARP, a request to Cloudflare through WARP alone tells
//     whether WARP carries anything. While that is not known, the server is
//     not blamed; when WARP carries nothing, it stops, and the proxy
//     connects again (connectWithWarp chooses the way anew, and a new WARP
//     starts from the gateways that answer).
//   - Directly, with WARP allowed, pathStrikes failures within pathWindow
//     make the proxy connect again the same way: directly, else through
//     WARP.

const (
	// pathStrikes failures within pathWindow of a direct way change it.
	pathStrikes = 3
	pathWindow  = 2 * time.Minute
	// pathActSpacing is the least time between two changes of the way.
	pathActSpacing = 2 * time.Minute
	// warpCheckWait bounds the request through WARP; a WARP that answered
	// is not asked again for warpCheckFresh.
	warpCheckWait  = 10 * time.Second
	warpCheckFresh = time.Minute
)

// pathWatch is what the watch keeps.
type pathWatch struct {
	mu sync.Mutex
	// fails are the direct way's recent failures.
	fails []time.Time
	// checking is set while WARP is being asked; warpOK is when it last
	// answered.
	checking bool
	warpOK   time.Time
	// changed is when the way was last changed.
	changed time.Time
}

// blameServer weighs err, a failure the failover would count against a
// Mozilla server, and reports whether the server is to blame.
func (d *Daemon) blameServer(err error) bool {
	n := d.config().Network
	if warpOnly(n) {
		return true
	}
	viaWarp := warpActive.Load() && warp.Default.Address() != ""
	if !viaWarp && (!warpWanted(n) || warpAlways(n)) {
		return true
	}
	now := time.Now()
	w := &d.pathWatch
	w.mu.Lock()
	defer w.mu.Unlock()
	if viaWarp {
		if now.Sub(w.warpOK) < warpCheckFresh {
			return true
		}
		if !w.checking && now.Sub(w.changed) >= pathActSpacing {
			w.checking = true
			d.backgroundTask(d.checkWarpWay)
		}
		return false
	}
	recent := w.fails[:0]
	for _, at := range w.fails {
		if now.Sub(at) < pathWindow {
			recent = append(recent, at)
		}
	}
	w.fails = append(recent, now)
	if len(w.fails) >= pathStrikes && now.Sub(w.changed) >= pathActSpacing && d.hasController() {
		w.fails, w.changed = nil, now
		logx.Warn("Mozilla's servers failed %d times within %s directly; connecting again, through WARP if directly does not work err=%s", pathStrikes, pathWindow, logx.Err(err))
		d.backgroundTask(func() { d.changeWay(false) })
	}
	return true
}

// checkWarpWay asks Cloudflare through WARP alone whether WARP carries
// anything, and changes the way when it does not.
func (d *Daemon) checkWarpWay() {
	ok, reason := warpCarries()
	w := &d.pathWatch
	w.mu.Lock()
	w.checking = false
	if ok {
		w.warpOK = time.Now()
	} else {
		w.changed = time.Now()
	}
	w.mu.Unlock()
	if ok {
		logx.Info("WARP: a request through it got through; the failures are Mozilla's server's")
		return
	}
	logx.Warn("WARP: a request through it did not get through (%s); starting it again", reason)
	d.changeWay(true)
}

// warpCarries reports whether a request to Cloudflare gets through the
// WARP engine now, and why not.
var warpCarries = func() (bool, string) {
	addr := warp.Default.Address()
	if addr == "" {
		return false, "the engine is not running"
	}
	ctx, cancel := context.WithTimeout(context.Background(), warpCheckWait)
	defer cancel()
	out := traceThrough(ctx, socksDial(addr))
	return out.OK, out.Error
}

// hasController reports whether the proxy has a session to change.
func (d *Daemon) hasController() bool {
	engine := d.currentEngine()
	return engine != nil && engine.currentController() != nil
}

// changeWay ends the proxy's session, and WARP with it when stopWarp, and
// connects again: connectWithWarp chooses the way.
func (d *Daemon) changeWay(stopWarp bool) {
	if stopWarp {
		resetWarp(d.config().Network, "it carries nothing")
	}
	engine := d.currentEngine()
	if engine == nil || !engine.dropController() {
		return
	}
	engine.wakeAgainNow()
	_, release, err := d.useController(engine, wakeForTest)
	if err != nil {
		return
	}
	release()
	d.autoTest(engine, "connected again")
}

// While WARP carries the connections on a network that needed it, Mozilla's
// server is asked directly now and then (directCheckEvery): a TLS handshake,
// outside WARP. Once it answers, the network's strikes are forgotten, and
// the next connection that chooses the way (another start, a network
// change, a WARP that stopped carrying) tries directly first, with WARP
// started beside it at once. A network that needed WARP once so does not
// stay on it for a day.

// directCheckEvery is how often the direct way is checked; tests shorten it.
var directCheckEvery = 30 * time.Minute

// directCheckWait bounds one check.
const directCheckWait = 8 * time.Second

// watchDirect checks the direct way to Mozilla, every directCheckEvery,
// while WARP carries the connections on the network key and it does not
// change; one watch at a time.
func (d *Daemon) watchDirect(key string) {
	if key == "" || !d.directWatch.CompareAndSwap(false, true) {
		return
	}
	change := d.networkChanges.Load()
	d.backgroundTask(func() {
		defer d.directWatch.Store(false)
		for {
			select {
			case <-d.stop:
				return
			case <-time.After(directCheckEvery):
			}
			n := d.config().Network
			if d.networkChanges.Load() != change || !warpActive.Load() || d.isOff() ||
				!warpWanted(n) || warpAlways(n) || warpOnly(n) {
				return
			}
			engine := d.currentEngine()
			if engine == nil {
				return
			}
			server, _ := engine.selection()
			if server.Addr == "" || !directReaches(server.Addr) {
				continue
			}
			logx.Info("Mozilla's server answers directly again on this network; the next connection tries directly first network=%q", key)
			evasion.NetworkMemory().Note(warpDir, key, true)
			d.directAgain.Store(&key)
			return
		}
	})
}

// directReaches reports whether a TLS handshake with the Mozilla server at
// addr gets through directly, outside WARP and the VPN.
var directReaches = func(addr string) bool {
	target, err := proxy.NormalizeURL(addr)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), directCheckWait)
	defer cancel()
	raw, err := egress.ClientDialer(0).DialContext(ctx, "tcp", target.Host)
	if err != nil {
		return false
	}
	defer raw.Close()
	conn := tls.Client(raw, &tls.Config{ServerName: target.Hostname(), NextProtos: []string{"h2"}})
	return conn.HandshakeContext(ctx) == nil
}
