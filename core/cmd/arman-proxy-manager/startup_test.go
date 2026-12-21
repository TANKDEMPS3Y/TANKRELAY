package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/accounts"
	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/controlplane"
	"github.com/armanlife/arman-vpn-client/core/internal/fxa"
	"github.com/armanlife/arman-vpn-client/core/internal/proxy"
	"github.com/armanlife/arman-vpn-client/core/internal/serverlist"
)

type startupRoundTripper func(*http.Request) (*http.Response, error)

func (f startupRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestCountryDoesNotListenWhilePassAcquisitionIsPending(t *testing.T) {
	dir := t.TempDir()
	store, err := accounts.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	// These credentials stay in the temporary test store. Every control-plane
	// request is intercepted below; no request reaches an external service.
	account, _, err := store.Add("startup@example.invalid", &fxa.SavedTokens{
		AccessToken: "local-fixture-access", RefreshToken: "local-fixture-refresh",
		ObtainedAt: time.Now(), ExpiresIn: 3600,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	accountManager, err := accounts.NewManager(store, []string{account.ID},
		accounts.Policy{ThresholdPercent: 90}, filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	pool := proxy.NewAccountPool(store, accountManager)
	entered := make(chan struct{}, 1)
	previous := controlplane.Transport()
	controlplane.SetTransport(startupRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "guardian.fixture.invalid" || r.URL.Path != "/api/v1/fpn/token" {
			return nil, errors.New("unexpected control-plane request in startup fixture")
		}
		select {
		case entered <- struct{}{}:
		default:
		}
		<-r.Context().Done()
		return nil, r.Context().Err()
	}))
	t.Cleanup(func() { controlplane.SetTransport(previous) })

	reservation, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := reservation.Addr().String()
	port := reservation.Addr().(*net.TCPAddr).Port
	if err := reservation.Close(); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Network.GuardianEndpoint = "https://guardian.fixture.invalid"
	countries := []serverlist.Country{{
		Code: "DE", Name: "Fixture DE",
		Cities: []serverlist.City{{Name: "Fixture", Servers: []serverlist.Server{{
			Hostname: "de.fixture.invalid", Port: 443,
		}}}},
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	done := make(chan struct{})
	result := make(chan error, 1)
	m := &manager{runtimes: make(map[string]*countryRuntime)}
	go func() {
		defer close(done)
		runtime, err := m.startCountry(ctx, dir, cfg, pool, countries, "DE", port)
		if runtime != nil {
			m.stopCountry(runtime)
		}
		result <- err
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	select {
	case <-entered:
	case err := <-result:
		t.Fatalf("startup returned before the pass request: %v", err)
	case <-ctx.Done():
		t.Fatal("startup did not reach the local pass fixture")
	}
	conn, err := net.DialTimeout("tcp", address, time.Second)
	if err == nil {
		_ = conn.Close()
		t.Fatal("country port accepted TCP before pass acquisition completed")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled startup returned %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled startup did not terminate")
	}
}

func TestCountrySupervisorRetriesAndReplacesListenerIndependently(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	m := &manager{}
	defer func() {
		cancel()
		m.Close()
	}()
	started := map[string]chan *countryRuntime{
		"DE": make(chan *countryRuntime, 4),
		"US": make(chan *countryRuntime, 4),
	}
	var deAttempts, usAttempts atomic.Int32
	m.startFn = func(_ context.Context, _ string, _ config.Config, _ *proxy.AccountPool,
		_ []serverlist.Country, code string, port int) (*countryRuntime, error) {
		if code == "DE" {
			if deAttempts.Add(1) == 1 {
				return nil, errors.New("local startup fixture failure")
			}
		} else {
			usAttempts.Add(1)
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		runtime := &countryRuntime{
			code: code, port: port, listener: listener, serveDone: make(chan struct{}),
		}
		m.mu.Lock()
		m.runtimes[code] = runtime
		m.mu.Unlock()
		// A local TCP marker checks listener lifecycle only, not SOCKS routing
		// or an authenticated upstream. Those have separate integration tests.
		go func() {
			defer close(runtime.serveDone)
			for {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
				_, _ = io.WriteString(conn, code)
				_ = conn.Close()
			}
		}()
		started[code] <- runtime
		return runtime, nil
	}
	if err := m.start(ctx, dir, config.Default(), nil, nil, []string{"DE", "US"}); err != nil {
		t.Fatal(err)
	}
	await := func(code string) *countryRuntime {
		t.Helper()
		select {
		case runtime := <-started[code]:
			return runtime
		case <-time.After(5 * time.Second):
			t.Fatalf("%s listener was not started", code)
			return nil
		}
	}
	probe := func(runtime *countryRuntime) {
		t.Helper()
		conn, err := net.DialTimeout("tcp", runtime.listener.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		marker := make([]byte, len(runtime.code))
		if _, err := io.ReadFull(conn, marker); err != nil || string(marker) != runtime.code {
			t.Fatal(fmt.Errorf("listener %s returned %q: %v", runtime.code, marker, err))
		}
	}
	us := await("US")
	probe(us)
	de := await("DE")
	probe(de)
	probe(us)
	if deAttempts.Load() != 2 {
		t.Fatalf("DE startup attempts = %d, want 2", deAttempts.Load())
	}
	if err := de.listener.Close(); err != nil {
		t.Fatal(err)
	}
	replacement := await("DE")
	if replacement == de {
		t.Fatal("supervisor reused the failed listener")
	}
	probe(replacement)
	probe(us)
	if deAttempts.Load() != 3 || usAttempts.Load() != 1 {
		t.Fatalf("startup counts DE=%d US=%d, want 3 and 1", deAttempts.Load(), usAttempts.Load())
	}
	cancel()
	m.Close()
	for _, runtime := range []*countryRuntime{de, replacement, us} {
		select {
		case <-runtime.serveDone:
		case <-time.After(time.Second):
			t.Fatalf("%s listener did not stop", runtime.code)
		}
	}
	m.mu.Lock()
	remaining := len(m.runtimes)
	m.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("%d country runtimes remain after shutdown", remaining)
	}
}
