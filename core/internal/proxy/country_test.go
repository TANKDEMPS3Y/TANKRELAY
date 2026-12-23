package proxy

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/guardian"
)

func TestCountryAcceptsConnectWithinOneClockTick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &fakePingSession{}
		latency, err := measureSession(t.Context(), session)
		if err != nil || latency != 0 || session.opens.Load() != pingAttempts {
			t.Fatalf("instant CONNECT: latency=%v opens=%d err=%v", latency, session.opens.Load(), err)
		}
	})
}

func TestCountryRanksMeasuredLatencyAndClosesOtherSessions(t *testing.T) {
	// Keep the ranking independent of host load and real TCP scheduling. The
	// first server to finish dialing need not have the lowest CONNECT latency.
	synctest.Test(t, func(t *testing.T) {
		first := &fakePingSession{delay: 40 * time.Millisecond}
		fast := &fakePingSession{delay: 5 * time.Millisecond}
		other := &fakePingSession{delay: 75 * time.Millisecond}
		old := pingSessionDialer
		defer func() { pingSessionDialer = old }()
		pingSessionDialer = func(_ context.Context, u *url.URL, _ string, _ time.Duration) (proxySession, error) {
			switch u.Hostname() {
			case "first.invalid":
				return first, nil
			case "fast.invalid":
				time.Sleep(100 * time.Millisecond)
				return fast, nil
			default:
				return other, nil
			}
		}
		choices := []Candidate{{Addr: "first.invalid:443"}, {Addr: "fast.invalid:443"}, {Addr: "other.invalid:443"}}
		best := measureCountry(t.Context(), choices, "fixture", time.Second)
		if best.session != fast || best.server != choices[1] || best.latency != fast.delay {
			t.Fatalf("wrong winner or latency: %+v", best)
		}
		if !first.closed.Load() || !other.closed.Load() || fast.closed.Load() {
			t.Fatal("wrong session lifetime after ranking")
		}
		_ = best.session.Close()
	})
}

func TestCountryControllerReusesHTTP2SessionAndExpiresCache(t *testing.T) {
	roots := x509.NewCertPool()
	defer SetUpstreamRoots(nil)
	type counts struct{ dials, probes, client atomic.Int32 }
	fixture := func(code string, refuse bool, c *counts) Candidate {
		s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "CONNECT" || r.Header.Get("Proxy-Authorization") != "Bearer test-DE" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if r.Host == PingTarget {
				c.probes.Add(1)
				if refuse {
					w.WriteHeader(http.StatusForbidden)
					return
				}
			} else {
				c.client.Add(1)
			}
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			// A CONNECT stays open until the client closes its tunnel.
			<-r.Context().Done()
		}))
		s.Config.ConnState = func(_ net.Conn, state http.ConnState) {
			if state == http.StateNew {
				c.dials.Add(1)
			}
		}
		s.EnableHTTP2 = true
		s.StartTLS()
		t.Cleanup(s.Close)
		roots.AddCert(s.Certificate())
		return Candidate{CountryCode: code, Addr: s.Listener.Addr().String()}
	}
	var refused, fast, foreign counts
	a := fixture("DE", true, &refused)
	b := fixture("DE", false, &fast)
	x := fixture("US", false, &foreign)
	SetUpstreamRoots(roots)
	path := filepath.Join(t.TempDir(), "selection.json")
	// A stale entry now belongs to another country. It must never receive the pass.
	if err := SaveSelection(path, Candidate{CountryCode: "DE", Addr: x.Addr}); err != nil {
		t.Fatal(err)
	}
	cfg := ControllerConfig{Location: []Candidate{x, a, b}, Burst: true, Timeout: 3 * time.Second, Pass: &guardian.ProxyPassInfo{RawToken: "test-DE", Claims: guardian.ProxyPassClaims{Exp: time.Now().Add(time.Hour).Unix()}}}
	start := func() {
		t.Helper()
		c, err := NewCountryController(t.Context(), "DE", path, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if c.currentServer().Addr != b.Addr || len(c.location) != 2 {
			t.Fatalf("selected %v from %v", c.currentServer(), c.location)
		}
		conn, err := c.OpenTunnel("fixture.invalid:443")
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
	}
	start()
	if fast.dials.Load() != 1 || fast.client.Load() != 1 || refused.client.Load() != 0 || refused.probes.Load() != 1 || fast.probes.Load() != pingAttempts {
		t.Fatalf("HTTP/2 dials=%d client=%d rejected client=%d probes=%d/%d", fast.dials.Load(), fast.client.Load(), refused.client.Load(), refused.probes.Load(), fast.probes.Load())
	}
	if got, ok := PersistedSelection(path, "DE"); !ok || got.Addr != b.Addr {
		t.Fatalf("wrong selection cache: %+v", got)
	}
	start()
	if refused.dials.Load() != 1 || fast.probes.Load() != pingAttempts {
		t.Fatal("fresh selection triggered new measurements")
	}
	old := time.Now().Add(-2 * countrySelectionTTL)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	start()
	if refused.dials.Load() != 2 || fast.probes.Load() != 2*pingAttempts || foreign.dials.Load() != 0 {
		t.Fatal("expired selection was not reranked exclusively inside DE")
	}
}

func TestCountryProbeBoundsAndCancellation(t *testing.T) {
	first := Candidate{Addr: "one.invalid:443", CityCode: "a"}
	choices := countrySample(first, []Candidate{first, {Addr: "ONE.invalid:443", CityCode: "b"}, {Addr: "other.invalid:443", CityCode: "a"}, {Addr: "two.invalid:443", CityCode: "b"}, {Addr: "three.invalid:443", CityCode: "c"}, {Addr: "four.invalid:443", CityCode: "d"}})
	if len(choices) != 3 || choices[1].CityCode != "b" || choices[2].CityCode != "c" {
		t.Fatalf("sample = %v", choices)
	}
	old := pingSessionDialer
	defer func() { pingSessionDialer = old }()
	started, stopped := make(chan struct{}, len(choices)), make(chan struct{}, len(choices))
	pingSessionDialer = func(ctx context.Context, _ *url.URL, _ string, _ time.Duration) (proxySession, error) {
		started <- struct{}{}
		<-ctx.Done()
		stopped <- struct{}{}
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan countryMeasurement, 1)
	go func() { result <- measureCountry(ctx, choices, "test", time.Second) }()
	deadline := time.After(2 * time.Second)
	for range choices {
		select {
		case <-started:
		case <-deadline:
			t.Fatal("measurements did not start concurrently")
		}
	}
	cancel()
	select {
	case best := <-result:
		if best.session != nil {
			t.Fatal("canceled probe returned a session")
		}
	case <-deadline:
		t.Fatal("measurement blocked on cancellation")
	}
	for range choices {
		select {
		case <-stopped:
		case <-deadline:
			t.Fatal("probe leaked after cancellation")
		}
	}
	if _, err := NewCountryController(ctx, "DE", "", ControllerConfig{Pass: &guardian.ProxyPassInfo{RawToken: "test"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled startup: %v", err)
	}
}

func TestCountryRequiresMatchingCodeAndExclusiveRoute(t *testing.T) {
	cfg := ControllerConfig{Location: []Candidate{{CountryCode: "US", CountryName: "DE"}}, Pass: &guardian.ProxyPassInfo{RawToken: "test"}}
	for _, code := range []string{"", "DE", "REC", "US,DE", "  "} {
		if _, err := NewCountryController(t.Context(), code, "", cfg); err == nil {
			t.Fatalf("unexpected route for %q", code)
		}
	}
	cfg.Fallback = func() []Candidate { return nil }
	if _, err := NewCountryController(t.Context(), "US", "", cfg); err == nil {
		t.Fatal("cross-location fallback accepted")
	}
}
