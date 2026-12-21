//go:build linux

package accountbridge

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Opt-in local portal measurement, not a Mozilla/account-backed benchmark.
func TestPortalResourceFootprint(t *testing.T) {
	if os.Getenv("TANK_PORTAL_RESOURCE_SAMPLE") != "1" {
		t.Skip("set TANK_PORTAL_RESOURCE_SAMPLE=1 for a 20-second local portal sample")
	}
	type sample struct {
		goroutines int
		heap, rss  uint64
	}
	measure := func() sample {
		t.Helper()
		runtime.GC()
		var memory runtime.MemStats
		runtime.ReadMemStats(&memory)
		status, err := os.ReadFile("/proc/self/status")
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(status), "\n") {
			if strings.HasPrefix(line, "VmRSS:") {
				rss, err := strconv.ParseUint(strings.Fields(line)[1], 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				return sample{runtime.NumGoroutine(), memory.HeapAlloc, rss}
			}
		}
		t.Fatal("VmRSS missing from /proc/self/status")
		return sample{}
	}
	cpuSeconds := func() float64 {
		t.Helper()
		var usage syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
			t.Fatal(err)
		}
		return float64(usage.Utime.Sec+usage.Stime.Sec) + float64(usage.Utime.Usec+usage.Stime.Usec)/1e6
	}
	logSample := func(stage string, s sample) {
		t.Logf("portal_resource stage=%s goroutines=%d heap_alloc_bytes=%d rss_kib=%d", stage, s.goroutines, s.heap, s.rss)
	}
	logSample("before", measure())
	start := time.Now()
	options, _, done, _ := startTestPortal(t, time.Minute, func(context.Context, []byte) (TransferResult, error) {
		return TransferResult{Email: "fixture@example.invalid", Added: 1}, nil
	})
	t.Logf("portal_startup_ms=%.3f", float64(time.Since(start).Microseconds())/1000)
	logSample("idle-start", measure())
	cpu, idle := cpuSeconds(), time.Now()
	time.Sleep(20 * time.Second)
	t.Logf("portal_idle_seconds=%.3f process_cpu_seconds=%.6f cpu_percent=%.4f", time.Since(idle).Seconds(), cpuSeconds()-cpu, 100*(cpuSeconds()-cpu)/time.Since(idle).Seconds())
	logSample("idle-end", measure())
	options.Archive = make([]byte, 1<<20) // Synthetic bytes, not account credentials.
	cpu, start = cpuSeconds(), time.Now()
	if _, err := Transfer(t.Context(), options); err != nil {
		t.Fatal(err)
	}
	if outcome := waitTestPortal(t, done, options.URL); outcome.err != nil {
		t.Fatal(outcome.err)
	}
	t.Logf("portal_synthetic_transfer_and_close_ms=%.3f process_cpu_seconds=%.6f archive_bytes=%d", float64(time.Since(start).Microseconds())/1000, cpuSeconds()-cpu, len(options.Archive))
	logSample("after-close", measure())
}
