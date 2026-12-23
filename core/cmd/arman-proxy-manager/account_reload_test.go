package main

import (
	"crypto/x509"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/accountbridge"
	"github.com/armanlife/arman-vpn-client/core/internal/accounts"
	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/fxa"
	coreproxy "github.com/armanlife/arman-vpn-client/core/internal/proxy"
	netproxy "golang.org/x/net/proxy"
)

func TestAccountReloadPreservesTwoActiveCountryListeners(t *testing.T) {
	dir := t.TempDir()
	store, err := accounts.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	add := func(email string) accounts.Account {
		t.Helper()
		acc, _, err := store.Add(email, &fxa.SavedTokens{
			AccessToken: "fixture-access", RefreshToken: "fixture-refresh", ObtainedAt: time.Now(), ExpiresIn: 3600,
		}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return acc
	}
	de, us := add("de@example.invalid"), add("us@example.invalid")
	cfg := config.Default()
	cfg.Accounts.Order = []config.AccountRef{{ID: de.ID, Enabled: true}, {ID: us.ID, Enabled: true}}
	configPath := filepath.Join(dir, "config.json")
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	countryPath := filepath.Join(dir, "enabled-countries")
	if err := os.WriteFile(countryPath, []byte("DE,US\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &manager{store: store, configPath: configPath, runtimes: make(map[string]*countryRuntime),
		assignments:  &countryAssignments{Version: 1, Countries: map[string][]string{"DE": {de.ID}, "US": {us.ID}}},
		countryPools: make(map[string]*coreproxy.AccountPool)}
	for code, ids := range m.assignments.Countries {
		mgr, err := accounts.NewManager(store, ids, accounts.Policy{ThresholdPercent: 90}, filepath.Join(dir, code+"-state.json"))
		if err != nil {
			t.Fatal(err)
		}
		m.countryPools[code] = coreproxy.NewAccountPool(store, mgr)
	}
	fixtures := []*countryFixture{newHTTP2CountryFixture(t, "DE"), newHTTP2CountryFixture(t, "US")}
	roots := x509.NewCertPool()
	for _, fixture := range fixtures {
		roots.AddCert(fixture.server.Certificate())
	}
	coreproxy.SetUpstreamRoots(roots)
	defer coreproxy.SetUpstreamRoots(nil)
	for _, fixture := range fixtures {
		controller, listener := startFixtureCountry(t, fixture)
		runtime := &countryRuntime{code: fixture.code, controller: controller, listener: listener, serveDone: make(chan struct{})}
		m.runtimes[fixture.code] = runtime
		go func() {
			defer close(runtime.serveDone)
			coreproxy.ServeSOCKS(listener, countrySOCKS(controller, cfg))
		}()
		defer func() {
			_ = listener.Close()
			_ = controller.Close()
			<-runtime.serveDone
		}()
	}
	probe := func(fixture *countryFixture) {
		t.Helper()
		dialer, err := netproxy.SOCKS5("tcp", m.runtimes[fixture.code].listener.Addr().String(), nil, &net.Dialer{Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		conn, err := dialer.Dial("tcp", "probe.invalid:80")
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		marker := make([]byte, len(fixture.code))
		if _, err := io.ReadFull(conn, marker); err != nil || string(marker) != fixture.code {
			t.Fatalf("country %s marker = %q, %v", fixture.code, marker, err)
		}
	}
	for _, fixture := range fixtures {
		probe(fixture)
	}
	deBefore, usBefore := m.runtimes["DE"], m.runtimes["US"]
	second := add("imported@example.invalid") // The native import has its own verification tests.
	controlPath := accountbridge.ManagerControlPath(dir)
	control, err := accountbridge.ListenReloadControl(controlPath, m.reloadAccounts)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	if err := accountbridge.ReloadManagerAccounts(t.Context(), controlPath); err != nil {
		t.Fatal(err)
	}
	if m.runtimes["DE"] != deBefore || m.runtimes["US"] != usBefore {
		t.Fatal("account reload failed or replaced active country runtimes")
	}
	for code, pool := range m.countryPools {
		if got := pool.Accounts(); len(got) != 1 || got[0].ID != m.assignments.Countries[code][0] {
			t.Fatalf("%s gained an unassigned or foreign account after reload: %v", code, got)
		}
		if _, err := pool.AuthFor(second); err == nil {
			t.Fatalf("%s could load credentials outside its pool", code)
		}
	}
	for _, fixture := range fixtures {
		probe(fixture)
		if fixture.requests.Load() != 2 {
			t.Fatalf("country %s did not serve before and after reload", fixture.code)
		}
	}
	if state, err := os.ReadFile(countryPath); err != nil || string(state) != "DE,US\n" {
		t.Fatal("account reload changed enabled-country state")
	}
}
