package runlock

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLockAcrossProcessesAndExitRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runtime.lock")
	f, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	runChild := func(busy string) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestLockChild$")
		cmd.Env = append(os.Environ(), "TANK_TEST_LOCK="+path, "TANK_TEST_LOCK_BUSY="+busy)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("child lock test: %v\n%s", err, out)
		}
	}
	runChild("1")
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	runChild("0") // Child deliberately exits without closing its handle.
	again, err := Acquire(path)
	if err != nil {
		t.Fatalf("lock was not released at process exit: %v", err)
	}
	_ = again.Close()
}

func TestLockChild(t *testing.T) {
	path := os.Getenv("TANK_TEST_LOCK")
	if path == "" {
		t.Skip("subprocess helper")
	}
	f, err := Acquire(path)
	if os.Getenv("TANK_TEST_LOCK_BUSY") == "1" {
		if !errors.Is(err, ErrBusy) {
			t.Fatalf("want busy, got %v", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	// Keep the descriptor open until process termination.
	if f == nil {
		t.Fatal("missing handle")
	}
	os.Exit(0)
}
