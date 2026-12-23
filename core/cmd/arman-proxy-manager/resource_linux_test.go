//go:build linux

package main

import (
	"bytes"
	"crypto/x509"
	"io"
	"net"
	"os"
	"runtime"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/config"
	coreproxy "github.com/armanlife/arman-vpn-client/core/internal/proxy"
	netproxy "golang.org/x/net/proxy"
)

// Set ARMAN_FIXTURE_COUNTRIES=0,1,2,4 to collect a repeatable local-fixture
// footprint. These numbers are for Core controller/listener wiring, not the
// production manager or Mozilla's network path.
func TestLocalFixtureResourceFootprint(t *testing.T) {
	rawCount := os.Getenv("ARMAN_FIXTURE_COUNTRIES")
	if rawCount == "" {
		t.Skip("set ARMAN_FIXTURE_COUNTRIES to 0, 1, 2, or 4 for a local-fixture sample")
	}
	count, err := strconv.Atoi(rawCount)
	if err != nil || count < 0 || count > 4 {
		t.Fatalf("ARMAN_FIXTURE_COUNTRIES must be 0..4, got %q", rawCount)
	}

	fixtures := make([]*countryFixture, 0, count)
	roots := x509.NewCertPool()
	for i := 0; i < count; i++ {
		code := []string{"DE", "US", "FR", "CA"}[i]
		fixture := newHTTP2CountryFixture(t, code)
		fixtures = append(fixtures, fixture)
		roots.AddCert(fixture.server.Certificate())
	}
	coreproxy.SetUpstreamRoots(roots)
	t.Cleanup(func() { coreproxy.SetUpstreamRoots(nil) })

	controllers := make([]*coreproxy.Controller, 0, count)
	listeners := make([]net.Listener, 0, count)
	for _, fixture := range fixtures {
		controller, listener := startFixtureCountry(t, fixture)
		controllers = append(controllers, controller)
		listeners = append(listeners, listener)
		go coreproxy.ServeSOCKS(listener, countrySOCKS(controller, config.Default()))
		go controller.RunRenewalLoop()
		go controller.RunQuotaMonitorLoop()
		go controller.RunSessionRecoveryLoop()
	}
	t.Cleanup(func() {
		for i := len(controllers) - 1; i >= 0; i-- {
			_ = listeners[i].Close()
			_ = controllers[i].Close()
		}
	})

	runtime.GC()
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	idleCPUStart := processCPUSeconds(t)
	idleStart := time.Now()
	time.Sleep(5 * time.Second)
	idleCPU := processCPUSeconds(t) - idleCPUStart
	idleSeconds := time.Since(idleStart).Seconds()
	t.Logf("fixture_idle countries=%d goroutines=%d heap_alloc_bytes=%d heap_sys_bytes=%d process_rss_kib=%d cpu_percent=%.3f", count, runtime.NumGoroutine(), memory.HeapAlloc, memory.HeapSys, processRSSKiB(t), 100*idleCPU/idleSeconds)
	if hold := os.Getenv("ARMAN_FIXTURE_HOLD_SECONDS"); hold != "" {
		duration, err := time.ParseDuration(hold + "s")
		if err != nil || duration < 0 {
			t.Fatalf("invalid ARMAN_FIXTURE_HOLD_SECONDS %q", hold)
		}
		runtime.GC()
		var before runtime.MemStats
		runtime.ReadMemStats(&before)
		beforeRSS, beforeGoroutines := processRSSKiB(t), runtime.NumGoroutine()
		time.Sleep(duration)
		runtime.GC()
		var afterHold runtime.MemStats
		runtime.ReadMemStats(&afterHold)
		t.Logf("fixture_growth countries=%d hold_seconds=%.0f heap_alloc_before=%d heap_alloc_after=%d heap_sys_before=%d heap_sys_after=%d rss_before_kib=%d rss_after_kib=%d goroutines_before=%d goroutines_after=%d", count, duration.Seconds(), before.HeapAlloc, afterHold.HeapAlloc, before.HeapSys, afterHold.HeapSys, beforeRSS, processRSSKiB(t), beforeGoroutines, runtime.NumGoroutine())
	}

	if count == 0 {
		return
	}
	const payloadSize = 8 << 20
	payload := make([]byte, payloadSize)
	for i := range payload {
		payload[i] = byte(i)
	}
	activeCPUStart := processCPUSeconds(t)
	activeStart := time.Now()
	var wg sync.WaitGroup
	for i := range fixtures {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			dialer, err := netproxy.SOCKS5("tcp", listeners[i].Addr().String(), nil, &net.Dialer{Timeout: 5 * time.Second})
			if err != nil {
				t.Errorf("creating %s fixture dialer: %v", fixtures[i].code, err)
				return
			}
			conn, err := dialer.Dial("tcp", "probe.invalid:80")
			if err != nil {
				t.Errorf("opening %s fixture tunnel: %v", fixtures[i].code, err)
				return
			}
			defer conn.Close()
			marker := make([]byte, len(fixtures[i].code))
			if _, err := io.ReadFull(conn, marker); err != nil || string(marker) != fixtures[i].code {
				t.Errorf("reading %s fixture marker: %q %v", fixtures[i].code, marker, err)
				return
			}
			if _, err := conn.Write(payload); err != nil {
				t.Errorf("sending active traffic through %s: %v", fixtures[i].code, err)
			}
		}(i)
	}
	wg.Wait()
	activeCPU := processCPUSeconds(t) - activeCPUStart
	activeSeconds := time.Since(activeStart).Seconds()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	t.Logf("fixture_active countries=%d bytes_sent=%d elapsed_seconds=%.3f process_cpu_seconds=%.3f cpu_percent=%.3f goroutines=%d heap_alloc_bytes=%d heap_sys_bytes=%d process_rss_kib=%d", count, int64(payloadSize)*int64(count), activeSeconds, activeCPU, 100*activeCPU/activeSeconds, runtime.NumGoroutine(), after.HeapAlloc, after.HeapSys, processRSSKiB(t))
	if path := os.Getenv("ARMAN_CPU_PROFILE"); path != "" {
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := pprof.StartCPUProfile(file); err != nil {
			_ = file.Close()
			t.Fatal(err)
		}
		profileStart := time.Now()
		profileDeadline := profileStart.Add(5 * time.Second)
		var profileWG sync.WaitGroup
		for i := range fixtures {
			profileWG.Add(1)
			go func(i int) {
				defer profileWG.Done()
				dialer, err := netproxy.SOCKS5("tcp", listeners[i].Addr().String(), nil, &net.Dialer{Timeout: 5 * time.Second})
				if err != nil {
					t.Errorf("creating profile dialer: %v", err)
					return
				}
				conn, err := dialer.Dial("tcp", "probe.invalid:80")
				if err != nil {
					t.Errorf("opening profile tunnel: %v", err)
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(profileDeadline)
				marker := make([]byte, len(fixtures[i].code))
				if _, err := io.ReadFull(conn, marker); err != nil || string(marker) != fixtures[i].code {
					t.Errorf("reading profile marker: %q %v", marker, err)
					return
				}
				payload := bytes.Repeat([]byte("p"), 64<<10)
				for time.Now().Before(profileDeadline) {
					if _, err := conn.Write(payload); err != nil {
						return
					}
				}
			}(i)
		}
		profileWG.Wait()
		pprof.StopCPUProfile()
		_ = file.Close()
		t.Logf("fixture_cpu_profile countries=%d duration_seconds=%.3f path=%s", count, time.Since(profileStart).Seconds(), path)
	}
}

func processCPUSeconds(t *testing.T) float64 {
	t.Helper()
	data, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		t.Fatal(err)
	}
	end := strings.LastIndexByte(string(data), ')')
	if end < 0 {
		t.Fatalf("invalid /proc/self/stat")
	}
	fields := strings.Fields(string(data)[end+1:])
	if len(fields) < 13 {
		t.Fatalf("short /proc/self/stat")
	}
	userTicks, err := strconv.ParseUint(fields[11], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	systemTicks, err := strconv.ParseUint(fields[12], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	// Linux USER_HZ is 100 on the WSL kernel used for the recorded report.
	return float64(userTicks+systemTicks) / 100
}

func processRSSKiB(t *testing.T) uint64 {
	t.Helper()
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			value, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			return value
		}
	}
	t.Fatal("VmRSS missing from /proc/self/status")
	return 0
}
