package main

import (
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/guardian"
	coreproxy "github.com/armanlife/arman-vpn-client/core/internal/proxy"
	netproxy "golang.org/x/net/proxy"
)

type countryFixture struct {
	code     string
	token    string
	server   *httptest.Server
	requests atomic.Int32
}

func newHTTP2CountryFixture(t testing.TB, code string) *countryFixture {
	t.Helper()

	fixture := &countryFixture{code: code, token: "fixture-pass-" + code}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	t.Helper()
	upstreamURL, err := url.Parse(fixture.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	controller, err := coreproxy.NewController(coreproxy.ControllerConfig{
		Guardian:   "https://guardian.fixture.invalid",
		ProxyURL:   upstreamURL,
		Timeout:    5 * time.Second,
		Transports: []string{coreproxy.TransportH2},
		Sessions:   1,
		Server: coreproxy.Candidate{
			Addr:        upstreamURL.Host,
			CountryCode: fixture.code,
		},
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
		go coreproxy.ServeSOCKS(listener, coreproxy.NewSOCKSServer(controller, 5*time.Second, 0, 16))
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
