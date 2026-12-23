package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/accountbridge"
	"github.com/armanlife/arman-vpn-client/core/internal/accounts"
	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/logx"
	"github.com/armanlife/arman-vpn-client/core/internal/proxy"
	"github.com/armanlife/arman-vpn-client/core/internal/securefile"
	"github.com/armanlife/arman-vpn-client/core/internal/serverlist"
	"github.com/armanlife/arman-vpn-client/core/internal/service"
)

const (
	firstCountryPort = 9080
	lastCountryPort  = 9129
)

type countryPort struct {
	Code string
	Port int
}

// torCountryPorts mirrors the fixed mapping in the supplied Tor Automate
// reference. It is intentionally data, not a runtime discovery mechanism.
var torCountryPorts = []countryPort{
	{"DE", 9080}, {"TR", 9081}, {"US", 9082}, {"FR", 9083}, {"AT", 9084}, {"BE", 9085},
	{"RO", 9086}, {"CA", 9087}, {"SG", 9088}, {"JP", 9089}, {"IE", 9090}, {"FI", 9091},
	{"ES", 9092}, {"PL", 9093}, {"NL", 9094}, {"IT", 9095}, {"CH", 9096}, {"SE", 9097},
	{"NO", 9098}, {"DK", 9099}, {"IS", 9100}, {"AU", 9101}, {"IN", 9102}, {"HK", 9103},
	{"UA", 9104}, {"CZ", 9105}, {"KR", 9106}, {"ZA", 9107}, {"MX", 9108}, {"MY", 9109},
	{"AZ", 9110}, {"CY", 9111}, {"GR", 9112}, {"PT", 9113}, {"HU", 9114}, {"LU", 9115},
	{"GB", 9116}, {"AR", 9117}, {"TW", 9118}, {"BG", 9119}, {"IL", 9120}, {"MD", 9121},
	{"RU", 9122}, {"CL", 9123}, {"CR", 9124}, {"VN", 9125}, {"ID", 9126}, {"SC", 9127},
	{"HR", 9128}, {"TN", 9129},
}

type countryRuntime struct {
	code       string
	port       int
	listener   net.Listener
	controller *proxy.Controller
	serveDone  chan struct{}
	stopOnce   sync.Once
}

type countryStarter func(context.Context, string, config.Config, *proxy.AccountPool, []serverlist.Country, string, int) (*countryRuntime, error)

type manager struct {
	runtimes  map[string]*countryRuntime
	mu        sync.Mutex
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	closeOnce sync.Once
	startFn   countryStarter
	store     *accounts.Store
	// countryPools are deliberately separate. A ProxyPass and its quota state
	// must never be selected by another country's listener.
	countryPools map[string]*proxy.AccountPool
	assignments  *countryAssignments
	configPath   string
}

func runManager(ctx context.Context, dataDir string, requested []string, verbose bool) error {
	return runManagerSelection(ctx, dataDir, "", "", requested, len(requested) == 0, verbose)
}

func runManagerSelection(ctx context.Context, dataDir, configDir, logDir string, requested []string, restore bool, verbose bool) error {
	if dataDir == "" {
		dataDir = filepath.Join(".", "user-data")
	}
	paths, err := service.ResolveDataPathsWithConfig(dataDir, configDir)
	if err != nil {
		return err
	}
	dataDir = paths.Dir
	runtimeLock, err := service.LockAccountRuntime(paths)
	if err != nil {
		return err
	}
	defer runtimeLock.Close()
	configLock, err := config.LockManagement(paths.Config)
	if err != nil {
		return err
	}
	defer configLock.Close()
	cfg, err := service.LoadConfig(paths, verbose)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logx.Verbose.Store(verbose || cfg.Logging.Verbose)
	if logDir != "" {
		logx.EnableFile(logDir, true)
	}
	proxy.SetUpstreamIPVersion(cfg.Proxy.IPVersion)
	statePath := filepath.Join(dataDir, "enabled-countries")
	previous, err := loadEnabledCountries(statePath)
	if err != nil {
		return err
	}
	if restore {
		requested = previous
	}
	if err := validateCountryCodes(requested); err != nil {
		return err
	}
	var store *accounts.Store
	var order []string
	var assignments countryAssignments
	if len(requested) != 0 || len(previous) != 0 {
		store, order, err = service.OpenAccounts(paths, &cfg)
		if err != nil {
			return err
		}
		assignments, err = ensureCountryAssignments(dataDir, order, previous)
		if err != nil {
			return fmt.Errorf("load country account assignments: %w", err)
		}
		var owned []string
		for _, code := range requested {
			if len(assignments.enabledOrder(code, order)) == 0 {
				if !restore {
					return fmt.Errorf("%s needs at least one enabled dedicated account", code)
				}
				logx.Warn("country disabled: no dedicated account country=%s; assign with tankrelay country-manager", code)
				continue
			}
			owned = append(owned, code)
		}
		requested = owned
	}
	if err := securefile.WritePrivate(statePath, []byte(strings.Join(requested, ",")+"\n")); err != nil {
		return fmt.Errorf("save enabled countries: %w", err)
	}
	if len(requested) == 0 {
		control, err := accountbridge.ListenReloadControl(accountbridge.ManagerControlPath(dataDir), func(context.Context) error { return nil })
		if err != nil {
			return err
		}
		defer control.Close()
		_ = configLock.Close()
		<-ctx.Done()
		return nil
	}
	_ = configLock.Close()
	countries, err := loadCountries(ctx, paths.ServerList)
	if err != nil {
		return err
	}
	m := &manager{store: store, assignments: &assignments, configPath: paths.Config}
	defer m.Close()
	// Build the immutable country pool map before accepting reload requests.
	if err := m.start(ctx, dataDir, cfg, order, countries, requested); err != nil {
		return err
	}
	control, err := accountbridge.ListenReloadControl(accountbridge.ManagerControlPath(dataDir), m.reloadAccounts)
	if err != nil {
		return err
	}
	defer control.Close()
	<-ctx.Done()
	return nil
}

func (m *manager) reloadAccounts(ctx context.Context) error {
	if m.store == nil || m.assignments == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	lock, err := config.LockManagement(m.configPath)
	if err != nil {
		return err
	}
	defer lock.Close()
	cfg, err := config.ReadForManagement(m.configPath)
	if err != nil {
		return err
	}
	list, err := m.store.List()
	if err != nil {
		return err
	}
	enabled, changed := service.ReconcileAccountOrder(&cfg, list)
	if changed {
		if err := config.SetAccountOrderLocked(m.configPath, cfg.Accounts.Order); err != nil {
			return fmt.Errorf("saving account order after import: %w", err)
		}
	}
	for code, countryPool := range m.countryPools {
		if err := countryPool.ReloadAccounts(m.assignments.enabledOrder(code, enabled)); err != nil {
			return fmt.Errorf("reloading accounts for %s: %w", code, err)
		}
	}
	return nil
}

func loadCountries(ctx context.Context, path string) ([]serverlist.Country, error) {
	fetchCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	fetched, fetchErr := serverlist.Fetch(fetchCtx)
	cancel()
	if fetchErr == nil && len(fetched) > 0 {
		if err := serverlist.SaveCache(path, fetched); err != nil {
			logx.Warn("saving current server list failed path=%s err=%s", path, logx.Err(err))
		}
		countries, _ := serverlist.Filter(fetched, serverlist.Environment{FirefoxVersion: serverlist.DefaultFirefoxVersion})
		return countries, nil
	}
	countries, _, cacheErr := serverlist.LoadCache(path)
	if cacheErr != nil {
		if fetchErr != nil {
			return nil, fmt.Errorf("fetch server list failed (%v) and no usable cache is available: %w", fetchErr, cacheErr)
		}
		return nil, fmt.Errorf("server list returned no countries and no usable cache is available: %w", cacheErr)
	}
	filtered, _ := serverlist.Filter(countries, serverlist.Environment{FirefoxVersion: serverlist.DefaultFirefoxVersion})
	return filtered, nil
}

func loadEnabledCountries(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	codes := splitCodes(string(data))
	return codes, validateCountryCodes(codes)
}

func (m *manager) start(ctx context.Context, dataDir string, cfg config.Config, enabled []string, countries []serverlist.Country, requested []string) error {
	if err := validateCountryCodes(requested); err != nil {
		return err
	}
	seen := make(map[string]bool, len(requested))
	for _, code := range requested {
		if seen[code] {
			return fmt.Errorf("country %s was requested more than once", code)
		}
		seen[code] = true
	}

	m.ctx, m.cancel = context.WithCancel(ctx)
	m.runtimes = make(map[string]*countryRuntime, len(requested))
	if m.assignments != nil {
		m.countryPools = make(map[string]*proxy.AccountPool, len(requested))
		for _, code := range requested {
			ids := m.assignments.enabledOrder(code, enabled)
			selectionDir := filepath.Join(dataDir, "countries", code)
			if err := securefile.EnsurePrivateDir(selectionDir); err != nil {
				return fmt.Errorf("create account state directory for %s: %w", code, err)
			}
			// An empty manager is intentional. Its supervisor records a closed
			// country instead of making one country's missing assignment prevent
			// every other assigned country from starting.
			countryManager, err := accounts.NewManager(m.store, ids, accounts.Policy{ThresholdPercent: cfg.Accounts.SwitchThresholdPercent}, filepath.Join(selectionDir, "account-state.json"))
			if err != nil {
				return fmt.Errorf("load account manager for %s: %w", code, err)
			}
			m.countryPools[code] = proxy.NewAccountPool(m.store, countryManager)
		}
	}
	for _, code := range requested {
		m.wg.Add(1)
		go m.superviseCountry(m.ctx, dataDir, cfg, m.countryPools[code], countries, code, fixedPort(code))
	}
	return nil
}

func validateCountryCodes(requested []string) error {
	ports := make(map[string]int, len(torCountryPorts))
	for _, item := range torCountryPorts {
		ports[item.Code] = item.Port
	}
	for _, code := range requested {
		port, ok := ports[code]
		if !ok || port < firstCountryPort || port > lastCountryPort {
			return fmt.Errorf("country %s has no fixed Tor Automate port", code)
		}
	}
	return nil
}

func fixedPort(code string) int {
	for _, item := range torCountryPorts {
		if item.Code == code {
			return item.Port
		}
	}
	return 0
}

func (m *manager) superviseCountry(ctx context.Context, dataDir string, cfg config.Config, pool *proxy.AccountPool, countries []serverlist.Country, code string, port int) {
	defer m.wg.Done()
	retry := time.Second
	start := m.startCountry
	if m.startFn != nil {
		start = m.startFn
	}
	for ctx.Err() == nil {
		runtime, err := start(ctx, dataDir, cfg, pool, countries, code, port)
		if err != nil {
			logx.Warn("country startup failed country=%s retry_in=%s err=%s", code, retry, logx.Err(err))
			_ = proxy.WriteIdleStatus(filepath.Join(dataDir, "countries", code, "status.json"), "startup_failed")
			if !waitForRetry(ctx, retry) {
				return
			}
			retry = min(retry*2, time.Minute)
			continue
		}
		retry = time.Second
		select {
		case <-ctx.Done():
			m.stopCountry(runtime)
			return
		case <-runtime.serveDone:
			logx.Warn("country SOCKS listener stopped unexpectedly country=%s; retrying", code)
		}
		m.stopCountry(runtime)
		if !waitForRetry(ctx, retry) {
			return
		}
	}
}

func waitForRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (m *manager) startCountry(ctx context.Context, dataDir string, cfg config.Config, pool *proxy.AccountPool, countries []serverlist.Country, code string, port int) (*countryRuntime, error) {
	selectionDir := filepath.Join(dataDir, "countries", code)
	if err := securefile.EnsurePrivateDir(selectionDir); err != nil {
		return nil, err
	}
	if pool == nil || len(pool.Accounts()) == 0 {
		return nil, fmt.Errorf("country %s has no dedicated account; assign one with tankrelay country-manager", code)
	}
	location := proxy.FilterTargets(proxy.ConnectCandidates(countries), []string{code})
	if len(location) == 0 {
		return nil, fmt.Errorf("no CONNECT servers for %s", code)
	}
	passCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	auth, pass, err := pool.AcquirePass(passCtx, cfg.Network.GuardianEndpoint)
	cancel()
	if err != nil {
		return nil, fmt.Errorf("acquire pass for %s: %w", code, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	controller, err := proxy.NewCountryController(ctx, code, filepath.Join(selectionDir, "selection.json"), proxy.ControllerConfig{
		Guardian:   cfg.Network.GuardianEndpoint,
		Timeout:    config.ConnectTimeout,
		Auth:       auth,
		Pass:       pass,
		Transports: proxy.TransportOrder(cfg.Proxy.Transport),
		Sessions:   cfg.Proxy.UpstreamConnections,
		Burst:      !cfg.Proxy.DisableRelayBurst,
		StatusFile: filepath.Join(selectionDir, "status.json"),
		Accounts:   pool,
		Location:   location,
	})
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", code, err)
	}
	// Publish the port only after pass acquisition and controller setup. A
	// TCP listener is also what the CLI uses to count active countries.
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", fmt.Sprint(port)))
	if err != nil {
		_ = controller.Close()
		return nil, fmt.Errorf("listen %s on 127.0.0.1:%d: %w", code, port, err)
	}
	server := countrySOCKS(controller, cfg)
	runtime := &countryRuntime{code: code, port: port, listener: listener, controller: controller, serveDone: make(chan struct{})}
	if err := ctx.Err(); err != nil {
		_ = listener.Close()
		_ = controller.Close()
		return nil, err
	}
	m.mu.Lock()
	if err := ctx.Err(); err != nil {
		m.mu.Unlock()
		_ = listener.Close()
		_ = controller.Close()
		return nil, err
	}
	m.runtimes[code] = runtime
	m.mu.Unlock()
	go func() {
		proxy.ServeSOCKS(listener, server)
		close(runtime.serveDone)
	}()
	go controller.RunRenewalLoop()
	go controller.RunQuotaMonitorLoop()
	go controller.RunSessionRecoveryLoop()
	logx.Info("country SOCKS5 started country=%s listen=127.0.0.1:%d", code, port)
	return runtime, nil
}

// Expose only this country's CONNECT and CONNECT-UDP. All clients arrive from
// loopback; per-IP affinity would pin every stream to the same pool slot.
type countryUpstream struct{ controller *proxy.Controller }

func (u countryUpstream) OpenTunnel(target string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(target)
	if err != nil || host == "" || !proxy.PortAllowed(port) {
		return nil, errors.New("destination not supported by country proxy")
	}
	return u.controller.OpenTunnel(target)
}

func (u countryUpstream) OpenUDP(target, _ string) (proxy.UDPTunnel, error) {
	host, port, err := net.SplitHostPort(target)
	if err != nil || host == "" || !proxy.UDPPortAllowed(port) {
		return nil, proxy.ErrUDPPort
	}
	return u.controller.OpenUDP(target, "")
}

func countrySOCKS(controller *proxy.Controller, cfg config.Config) *proxy.SOCKSServer {
	server := proxy.NewSOCKSServer(countryUpstream{controller}, config.HandshakeTimeout, config.IdleTimeout, cfg.Proxy.MaxConnections)
	server.Auth = proxy.SOCKSCredentials(cfg.Proxy.Username, cfg.Proxy.Password)
	server.Allow = func(_ string, port string) bool { return proxy.PortAllowed(port) }
	server.AllowUDP = func(_ string, port string) bool { return proxy.UDPPortAllowed(port) }
	return server
}

func (m *manager) stopCountry(runtime *countryRuntime) {
	runtime.stopOnce.Do(func() {
		if runtime.listener != nil {
			_ = runtime.listener.Close()
		}
		if runtime.controller != nil {
			_ = runtime.controller.Close()
		}
		m.mu.Lock()
		if m.runtimes[runtime.code] == runtime {
			delete(m.runtimes, runtime.code)
		}
		m.mu.Unlock()
	})
}

func (m *manager) Close() {
	m.closeOnce.Do(func() {
		if m.cancel != nil {
			m.cancel()
		}
		m.mu.Lock()
		runtimes := make([]*countryRuntime, 0, len(m.runtimes))
		for _, runtime := range m.runtimes {
			runtimes = append(runtimes, runtime)
		}
		m.mu.Unlock()
		for _, runtime := range runtimes {
			m.stopCountry(runtime)
		}
		if m.cancel != nil {
			m.cancel()
		}
		m.wg.Wait()
	})
}
