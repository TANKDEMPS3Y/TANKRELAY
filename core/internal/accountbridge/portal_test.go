package accountbridge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// All transfers in this file use synthetic bytes and a synthetic importer.
type portalTestOutput struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	ready chan struct{}
	once  sync.Once
}

func (o *portalTestOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	n, err := o.buf.Write(p)
	if strings.Contains(o.buf.String(), "Waiting for account transfer...\n") {
		o.once.Do(func() { close(o.ready) })
	}
	return n, err
}

func (o *portalTestOutput) text() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

func startTestPortal(t *testing.T, timeout time.Duration, importer Importer) (ClientOptions, context.CancelFunc, <-chan portalOutcome, *portalTestOutput) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	output := &portalTestOutput{ready: make(chan struct{})}
	done := make(chan portalOutcome, 1)
	go func() {
		result, err := runPortal(ctx, PortalOptions{
			PublicIP: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port,
			Timeout: timeout, Import: importer, Output: output,
		}, func(string, string) (net.Listener, error) { return listener, nil })
		done <- portalOutcome{result: result, err: err}
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("temporary portal did not stop during cleanup")
		}
		_ = listener.Close()
	})
	select {
	case <-output.ready:
	case <-time.After(5 * time.Second):
		t.Fatal("temporary portal did not become ready")
	}
	lines := strings.Split(output.text(), "\n")
	var options ClientOptions
	for i, line := range lines {
		if i+1 >= len(lines) {
			continue
		}
		switch line {
		case "Server Address:":
			options.URL = lines[i+1]
		case "Session Password:":
			options.Password = lines[i+1]
		}
	}
	if options.URL == "" || options.Password == "" {
		t.Fatal("temporary portal did not print its address and password")
	}
	options.Archive = []byte("synthetic native account ZIP")
	return options, cancel, done, output
}

func waitTestPortal(t *testing.T, done <-chan portalOutcome, address string) portalOutcome {
	t.Helper()
	var outcome portalOutcome
	select {
	case outcome = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("temporary portal did not finish")
	}
	u, _, err := parseUploadURL(address)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", u.Host, 200*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		t.Fatal("temporary upload listener remained open after exit")
	}
	listener, err := net.Listen("tcp", u.Host)
	if err != nil {
		t.Fatalf("temporary upload port could not be reused: %v", err)
	}
	_ = listener.Close()
	return outcome
}

func TestPortalLifecycleClosesListener(t *testing.T) {
	for _, mode := range []string{"success", "failure", "cancel", "expire"} {
		t.Run(mode, func(t *testing.T) {
			var imports atomic.Int32
			var imported []byte
			timeout := time.Minute
			if mode == "expire" {
				timeout = 100 * time.Millisecond
			}
			options, cancel, done, output := startTestPortal(t, timeout, func(_ context.Context, archive []byte) (TransferResult, error) {
				imports.Add(1)
				imported = archive
				if mode == "failure" {
					return TransferResult{}, &ImportError{Code: "authentication_failed", Message: "synthetic authentication rejection"}
				}
				return TransferResult{Email: "fixture@example.invalid", Added: 1}, nil
			})
			switch mode {
			case "success", "failure":
				result, err := Transfer(t.Context(), options)
				if mode == "success" && (err != nil || result.Email != "fixture@example.invalid") {
					t.Fatalf("synthetic transfer = %+v, %v", result, err)
				}
				if mode == "failure" {
					var typed *TransferError
					if !errors.As(err, &typed) || typed.Code != "authentication_failed" {
						t.Fatalf("authenticated failure = %v", err)
					}
				}
			case "cancel":
				cancel()
			}
			outcome := waitTestPortal(t, done, options.URL)
			if mode == "success" {
				if outcome.err != nil || !strings.Contains(output.text(), "ACCOUNT SUCCESSFULLY ADDED") {
					t.Fatalf("success outcome = %+v", outcome)
				}
			} else if outcome.err == nil || strings.Contains(output.text(), "ACCOUNT SUCCESSFULLY ADDED") {
				t.Fatalf("failed session reported success: %+v", outcome)
			}
			if mode == "cancel" && !errors.Is(outcome.err, context.Canceled) {
				t.Fatalf("cancellation = %v", outcome.err)
			}
			if mode == "expire" && !strings.Contains(outcome.err.Error(), "expired") {
				t.Fatalf("expiry = %v", outcome.err)
			}
			wantImports := int32(0)
			if mode == "success" || mode == "failure" {
				wantImports = 1
			}
			if imports.Load() != wantImports {
				t.Fatalf("importer calls = %d, want %d", imports.Load(), wantImports)
			}
			if imported != nil && !bytes.Equal(imported, make([]byte, len(imported))) {
				t.Fatal("decrypted archive was not erased after handler exit")
			}
		})
	}
}

func TestPortalCancellationStopsImporter(t *testing.T) {
	started := make(chan struct{})
	var imported []byte
	options, cancel, done, _ := startTestPortal(t, time.Minute, func(ctx context.Context, archive []byte) (TransferResult, error) {
		imported = archive
		close(started)
		<-ctx.Done()
		return TransferResult{}, ctx.Err()
	})
	transferDone := make(chan error, 1)
	go func() {
		_, err := Transfer(t.Context(), options)
		transferDone <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("synthetic importer did not start")
	}
	cancel()
	outcome := waitTestPortal(t, done, options.URL)
	if !errors.Is(outcome.err, context.Canceled) {
		t.Fatalf("cancelled importer result = %v", outcome.err)
	}
	select {
	case err := <-transferDone:
		if err == nil {
			t.Fatal("cancelled transfer reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("transfer did not finish after importer cancellation")
	}
	if !bytes.Equal(imported, make([]byte, len(imported))) {
		t.Fatal("cancelled import left a decrypted archive in its buffer")
	}
}

func TestPortalCancellationClosesPartialUpload(t *testing.T) {
	options, cancel, done, _ := startTestPortal(t, time.Minute, func(context.Context, []byte) (TransferResult, error) {
		t.Error("partial upload reached importer")
		return TransferResult{}, nil
	})
	u, _, err := parseUploadURL(options.URL)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", u.Host, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: %s\r\nContent-Length: 1024\r\n\r\npartial", u.Path, u.Host); err != nil {
		t.Fatal(err)
	}
	cancel()
	if outcome := waitTestPortal(t, done, options.URL); !errors.Is(outcome.err, context.Canceled) {
		t.Fatalf("partial upload cancellation = %v", outcome.err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 1024)
	for {
		_, err := conn.Read(buf)
		if err == nil {
			continue
		}
		if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
			t.Fatal("partial upload connection remained open after portal exit")
		}
		break
	}
}

func TestPortalExpiryClosesListenerBeforeImporterFinishes(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	options, _, done, _ := startTestPortal(t, 300*time.Millisecond, func(ctx context.Context, _ []byte) (TransferResult, error) {
		close(started)
		<-release // Simulate cleanup which outlives the session deadline.
		return TransferResult{}, ctx.Err()
	})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	transferDone := make(chan error, 1)
	go func() {
		_, err := Transfer(t.Context(), options)
		transferDone <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("synthetic importer did not start")
	}
	u, _, err := parseUploadURL(options.URL)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", u.Host, 100*time.Millisecond)
		if err != nil {
			break
		}
		_ = conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("expired portal kept accepting connections while draining its importer")
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-done:
		t.Fatal("portal returned before its importer finished cleanup")
	default:
	}
	close(release)
	// Request-context cancellation can reach the importer before the parent
	// deadline notification; either cancellation error is valid during drain.
	if outcome := waitTestPortal(t, done, options.URL); !errors.Is(outcome.err, context.DeadlineExceeded) && !errors.Is(outcome.err, context.Canceled) {
		t.Fatalf("expired in-flight import = %v", outcome.err)
	}
	select {
	case err := <-transferDone:
		if err == nil {
			t.Fatal("expired in-flight transfer reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("expired transfer did not finish")
	}
}
