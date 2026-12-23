package main

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/guardian"
	coreproxy "github.com/armanlife/arman-vpn-client/core/internal/proxy"
	"github.com/armanlife/arman-vpn-client/core/internal/tun"
	netproxy "golang.org/x/net/proxy"
)

type countryFixture struct {
	code     string
	token    string
	server   *httptest.Server
	attempts atomic.Int32
	requests atomic.Int32
}

func newHTTP2CountryFixture(t testing.TB, code string) *countryFixture {
	t.Helper()

	fixture := &countryFixture{code: code, token: "fixture-pass-" + code}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fixture.attempts.Add(1)
		if r.Method != http.MethodConnect || r.Host != "probe.invalid:80" {
			http.Error(w, "unexpected fixture request", http.StatusBadRequest)
			return
		}
		if got := r.Header.Get("Proxy-Authorization"); got != "Bearer "+fixture.token {
			http.Error(w, "fixture pass rejected", http.StatusProxyAuthRequired)
			return
		}
		fixture.requests.Add(1)
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, code)
		w.(http.Flusher).Flush()
		_, _ = io.Copy(io.Discard, r.Body)
	})

	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	fixture.server = server
	return fixture
}

func startFixtureCountry(t testing.TB, fixture *countryFixture) (*coreproxy.Controller, net.Listener) {
	return startFixtureSessions(t, fixture, 1)
}

func startFixtureSessions(t testing.TB, fixture *countryFixture, sessions int) (*coreproxy.Controller, net.Listener) {
	t.Helper()
	upstreamURL, err := url.Parse(fixture.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	controller, err := coreproxy.NewCountryController(t.Context(), fixture.code, "", coreproxy.ControllerConfig{
		Guardian:   "https://guardian.fixture.invalid",
		Timeout:    5 * time.Second,
		Transports: []string{coreproxy.TransportH2},
		Sessions:   sessions,
		Burst:      sessions == 1,
		Location: []coreproxy.Candidate{{
			Addr:        upstreamURL.Host,
			CountryCode: fixture.code,
		}},
		Pass: &guardian.ProxyPassInfo{
			RawToken: fixture.token,
			Claims: guardian.ProxyPassClaims{
				Iat: now.Unix(),
				Exp: now.Add(time.Hour).Unix(),
			},
		},
	})
	if err != nil {
		t.Fatalf("constructing %s controller: %v", fixture.code, err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = controller.Close()
		t.Fatal(err)
	}
	if !listener.Addr().(*net.TCPAddr).IP.IsLoopback() {
		_ = listener.Close()
		_ = controller.Close()
		t.Fatalf("%s SOCKS listener bound outside loopback: %s", fixture.code, listener.Addr())
	}
	return controller, listener
}

func TestCountrySOCKSDoesNotFallBackToDirectAfterUpstreamFailure(t *testing.T) {
	fixture := newHTTP2CountryFixture(t, "DE")
	roots := x509.NewCertPool()
	roots.AddCert(fixture.server.Certificate())
	coreproxy.SetUpstreamRoots(roots)
	defer coreproxy.SetUpstreamRoots(nil)

	controller, listener := startFixtureCountry(t, fixture)
	defer controller.Close()
	defer listener.Close()
	go coreproxy.ServeSOCKS(listener, countrySOCKS(controller, config.Default()))

	// If the listener ever retries a failed country tunnel directly, this
	// reachable local origin would accept it and the SOCKS request would
	// succeed. The upstream fixture deliberately rejects this destination.
	// Use a supported port so the country actually tries CONNECT.
	origin, err := net.Listen("tcp", "127.0.0.2:8443")
	if err != nil {
		origin, err = net.Listen("tcp", "127.0.0.1:8080")
		if err != nil {
			t.Fatal(err)
		}
	}
	defer origin.Close()

	dialer, err := netproxy.SOCKS5("tcp", listener.Addr().String(), nil, &net.Dialer{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := dialer.Dial("tcp", origin.Addr().String())
	if err == nil {
		_ = conn.Close()
		t.Fatal("country SOCKS listener succeeded after upstream rejection; possible direct-route fallback")
	}
	if got := fixture.attempts.Load(); got != 1 {
		t.Fatalf("country upstream CONNECT attempts = %d, want 1", got)
	}
	_ = origin.(*net.TCPListener).SetDeadline(time.Now().Add(100 * time.Millisecond))
	if conn, err := origin.Accept(); err == nil {
		conn.Close()
		t.Fatal("local origin received a connection after the country upstream failed")
	} else if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestCountrySOCKSNamesIPv6AndUDPFailClosed(t *testing.T) {
	fixture := newHTTP2CountryFixture(t, "DE")
	roots := x509.NewCertPool()
	roots.AddCert(fixture.server.Certificate())
	coreproxy.SetUpstreamRoots(roots)
	defer coreproxy.SetUpstreamRoots(nil)
	controller, listener := startFixtureCountry(t, fixture)
	defer controller.Close()
	defer listener.Close()
	server := countrySOCKS(controller, config.Default())
	server.Conns = &coreproxy.Connections{}
	go coreproxy.ServeSOCKS(listener, server)
	dialer, err := netproxy.SOCKS5("tcp", listener.Addr().String(), nil, &net.Dialer{Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	// An unresolvable name must reach CONNECT unchanged. The fixture accepts
	// only this exact name and port. Raw DNS requests must fail locally.
	conn, err := dialer.Dial("tcp", "probe.invalid:80")
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	for _, dst := range []string{"dns.invalid:53", "[2001:db8::1]:53", "[2001:db8::2]:443"} {
		if conn, err := dialer.Dial("tcp", dst); err == nil {
			conn.Close()
			t.Fatalf("unexpected route to %s", dst)
		}
	}
	if fixture.attempts.Load() != 2 || fixture.requests.Load() != 1 {
		t.Fatalf("unexpected CONNECT count: %d", fixture.attempts.Load())
	}
	// A dead controller cannot open any kind of tunnel, even to a directly
	// reachable UDP endpoint. Wait for flow completion before inspecting it.
	_ = controller.Close()
	if conn, err := dialer.Dial("tcp", "probe.invalid:80"); err == nil {
		conn.Close()
		t.Fatal("CONNECT succeeded after shutdown")
	}
	var origin net.PacketConn
	for port := 52000; port < 52100; port++ {
		origin, err = net.ListenPacket("udp4", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	defer origin.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	client, err := tun.SOCKS5Associate(ctx, listener.Addr().String(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	want := map[string]string{"dns.invalid:53": coreproxy.RoutePort, "[2001:db8::1]:53": coreproxy.RoutePort, "udp.invalid:443": coreproxy.RouteFailed, origin.LocalAddr().String(): coreproxy.RouteFailed}
	for target := range want {
		if err := client.Send(target, []byte("fixture")); err != nil {
			t.Fatal(err)
		}
	}
	for len(want) > 0 {
		for _, c := range server.Conns.List() {
			if c.Network != "udp" || c.End.IsZero() {
				continue
			}
			if route, ok := want[c.Target]; ok {
				if route != c.Route {
					t.Fatalf("%s: route %s, want %s", c.Target, c.Route, route)
				}
				delete(want, c.Target)
			}
		}
		select {
		case <-ctx.Done():
			t.Fatalf("missing UDP outcomes: %v", want)
		case <-time.After(time.Millisecond):
		}
	}
	_ = origin.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, _, err := origin.ReadFrom(make([]byte, 32)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("direct UDP delivery or read failure: %v", err)
	}
}

func TestTwoCountryControllersServeIndependentLoopbackSOCKS(t *testing.T) {
	// The upstream fixtures are local and use separate proxy sessions and
	// passes. This verifies Core's concurrent controller/listener wiring, not
	// Mozilla account authentication or real exit-country attribution.
	fixtures := []*countryFixture{
		newHTTP2CountryFixture(t, "DE"),
		newHTTP2CountryFixture(t, "US"),
	}

	roots := x509.NewCertPool()
	for _, fixture := range fixtures {
		roots.AddCert(fixture.server.Certificate())
	}
	coreproxy.SetUpstreamRoots(roots)
	defer coreproxy.SetUpstreamRoots(nil)

	controllers := make([]*coreproxy.Controller, 0, len(fixtures))
	listeners := make([]net.Listener, 0, len(fixtures))
	defer func() {
		for _, controller := range controllers {
			_ = controller.Close()
		}
		for _, listener := range listeners {
			_ = listener.Close()
		}
	}()

	for _, fixture := range fixtures {
		controller, listener := startFixtureCountry(t, fixture)
		controllers = append(controllers, controller)
		listeners = append(listeners, listener)
		go coreproxy.ServeSOCKS(listener, countrySOCKS(controller, config.Default()))
	}

	connections := make([]net.Conn, 0, len(fixtures))
	defer func() {
		for _, conn := range connections {
			_ = conn.Close()
		}
	}()
	for i, fixture := range fixtures {
		dialer, err := netproxy.SOCKS5("tcp", listeners[i].Addr().String(), nil, &net.Dialer{Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		conn, err := dialer.Dial("tcp", "probe.invalid:80")
		if err != nil {
			t.Fatalf("opening %s SOCKS tunnel: %v", fixture.code, err)
		}
		connections = append(connections, conn)
		if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, len(fixture.code))
		if _, err := io.ReadFull(conn, got); err != nil {
			t.Fatalf("reading %s fixture exit marker: %v", fixture.code, err)
		}
		if string(got) != fixture.code {
			t.Fatalf("SOCKS port for %s reached fixture %q", fixture.code, got)
		}
	}

	for _, fixture := range fixtures {
		if got := fixture.requests.Load(); got != 1 {
			t.Errorf("%s upstream received %d CONNECT requests, want 1", fixture.code, got)
		}
	}
}
