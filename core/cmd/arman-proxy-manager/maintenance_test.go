package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/runlock"
	"github.com/armanlife/arman-vpn-client/core/internal/service"
)

func TestManagerExcludesAccountMaintenanceUntilShutdown(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- runManagerSelection(ctx, dir, "", "", nil, false, false) }()
	t.Cleanup(cancel)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "enabled-countries")); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("manager exited during startup: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("manager did not start")
		}
		time.Sleep(time.Millisecond)
	}
	paths, err := service.ResolveDataPaths(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.CheckAccount(t.Context(), paths, "fixture"); !errors.Is(err, runlock.ErrBusy) {
		t.Fatalf("manager did not exclude maintenance: %v", err)
	}
	// Public-IP settings do not require shutting down the runtime. Startup may
	// still be releasing its short-lived config lock when its state appears.
	for {
		err = config.SetPublicIP(paths.Config, "8.8.8.8")
		if !errors.Is(err, runlock.ErrBusy) || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		t.Fatalf("maintenance interrupted the manager: %v", err)
	default:
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("manager shutdown timed out")
	}
	lock, err := service.LockAccountRuntime(paths)
	if err != nil {
		t.Fatalf("manager leaked its runtime lock: %v", err)
	}
	_ = lock.Close()
}
