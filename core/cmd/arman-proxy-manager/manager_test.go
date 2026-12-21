package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/accounts"
	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/proxy"
	"github.com/armanlife/arman-vpn-client/core/internal/serverlist"
)

func TestSplitCodesNormalizesAndDeduplicates(t *testing.T) {
	got := splitCodes(" de,US, DE, ,fr ")
	want := []string{"DE", "US", "FR"}
	if len(got) != len(want) {
		t.Fatalf("splitCodes returned %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("splitCodes returned %v, want %v", got, want)
		}
	}
}

func TestCountryPortsAreUniqueAndInFixedRange(t *testing.T) {
	codes := make(map[string]bool, len(torCountryPorts))
	ports := make(map[int]bool, len(torCountryPorts))
	for _, item := range torCountryPorts {
		if item.Code == "" || codes[item.Code] {
			t.Fatalf("empty or duplicate country code in port map: %+v", item)
		}
		if item.Port < firstCountryPort || item.Port > lastCountryPort || ports[item.Port] {
			t.Fatalf("out-of-range or duplicate port in map: %+v", item)
		}
		codes[item.Code], ports[item.Port] = true, true
	}
	if len(torCountryPorts) != lastCountryPort-firstCountryPort+1 {
		t.Fatalf("port map has %d entries for range %d..%d", len(torCountryPorts), firstCountryPort, lastCountryPort)
	}
}

func TestRunManagerAllowsZeroCountriesWithoutAccounts(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runManager(ctx, dir, nil, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "enabled-countries"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "\n" {
		t.Fatalf("zero-country state is %q, want an empty state", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "accounts")); !os.IsNotExist(err) {
		t.Fatalf("zero-country startup should not initialize account storage, got %v", err)
	}
}

func TestRunManagerCanPersistExplicitDisableAll(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "enabled-countries")
	if err := os.WriteFile(statePath, []byte("DE,US\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runManagerSelection(ctx, dir, "", "", nil, false, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "\n" {
		t.Fatalf("explicit disable-all kept country state %q", data)
	}
}

func TestInvalidCountrySelectionDoesNotReplacePersistedState(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "enabled-countries")
	if err := os.WriteFile(statePath, []byte("DE,US\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runManagerSelection(ctx, dir, "", "", []string{"XX"}, false, false); err == nil {
		t.Fatal("unknown country should fail")
	}
	data, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "DE,US\n" {
		t.Fatalf("invalid country selection replaced saved state with %q", data)
	}
}

func TestCountryStartupFailuresRetryIndependently(t *testing.T) {
	dir := t.TempDir()
	store, err := accounts.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	accountManager, err := accounts.NewManager(store, nil, accounts.Policy{ThresholdPercent: 90}, filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	pool := proxy.NewAccountPool(store, accountManager)
	countries := []serverlist.Country{
		{Code: "DE", Name: "Fixture DE", Cities: []serverlist.City{{Name: "Fixture", Servers: []serverlist.Server{{Hostname: "de.fixture.invalid"}}}}},
		{Code: "US", Name: "Fixture US", Cities: []serverlist.City{{Name: "Fixture", Servers: []serverlist.Server{{Hostname: "us.fixture.invalid"}}}}},
	}

	ctx, cancel := context.WithCancel(context.Background())
	m := &manager{}
	if err := m.start(ctx, dir, config.Default(), pool, countries, []string{"DE", "US"}); err != nil {
		cancel()
		t.Fatal(err)
	}
	defer func() {
		cancel()
		m.Close()
	}()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_, deErr := os.Stat(filepath.Join(dir, "countries", "DE", "status.json"))
		_, usErr := os.Stat(filepath.Join(dir, "countries", "US", "status.json"))
		if deErr == nil && usErr == nil {
			m.mu.Lock()
			active := len(m.runtimes)
			m.mu.Unlock()
			if active != 0 {
				t.Fatalf("failed countries unexpectedly opened listeners: %d", active)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("both country supervisors did not record independent startup failures")
}

func TestOneCountryStartupFailureDoesNotStopAnother(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	m := &manager{}
	m.startFn = func(_ context.Context, _ string, _ config.Config, _ *proxy.AccountPool, _ []serverlist.Country, code string, port int) (*countryRuntime, error) {
		if code == "DE" {
			return nil, errors.New("synthetic DE startup failure")
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		runtime := &countryRuntime{code: code, port: port, listener: listener, serveDone: make(chan struct{})}
		m.mu.Lock()
		m.runtimes[code] = runtime
		m.mu.Unlock()
		return runtime, nil
	}
	if err := m.start(ctx, dir, config.Default(), nil, nil, []string{"DE", "US"}); err != nil {
		cancel()
		t.Fatal(err)
	}
	defer func() {
		cancel()
		m.Close()
	}()

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		_, deActive := m.runtimes["DE"]
		_, usActive := m.runtimes["US"]
		m.mu.Unlock()
		if !deActive && usActive {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("a failed country supervisor affected the healthy country")
}
