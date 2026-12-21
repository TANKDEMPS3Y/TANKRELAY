package service

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRelayLoginHasOnlyLocalBrowserAndTransferAPIs(t *testing.T) {
	d := newTestDaemon(t)
	done := make(chan error, 1)
	go func() { done <- d.RunRelayLogin() }()
	t.Cleanup(func() { d.ShutdownRelayLogin(); <-done })
	addressFile := filepath.Join(d.paths.Dir, "login-api.address")
	deadline := time.Now().Add(5 * time.Second)
	var address string
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(addressFile); err == nil {
			address = string(b)
			break
		}
		time.Sleep(time.Millisecond)
	}
	if address == "" {
		t.Fatal("login API was not published")
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || host != "127.0.0.1" {
		t.Fatalf("not loopback: %q", address)
	}
	token, err := os.ReadFile(d.paths.LocalToken)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path string
		token        bool
		want         int
	}{
		{"GET", "/api/status", false, 401},
		{"GET", "/api/accounts", false, 401},
		{"GET", "/api/status", true, 200},
		{"GET", "/api/accounts", true, 200},
		{"POST", "/api/signin", true, 404},
		{"POST", "/api/power", true, 404},
		{"POST", "/api/system-proxy", true, 404},
		{"PUT", "/api/settings", true, 404},
		{"POST", "/api/update/install", true, 404},
		{"GET", "/api/backup", true, 404},
		{"GET", "/app/", true, 404},
	} {
		req, _ := http.NewRequest(tc.method, "http://"+address+tc.path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		if tc.token {
			req.Header.Set("X-Local-Token", string(token))
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != tc.want {
			t.Errorf("%s %s: got %d want %d", tc.method, tc.path, res.StatusCode, tc.want)
		}
	}
	if addr, _, _ := d.ProxyEndpoint(); addr != "" {
		t.Errorf("VPN listener started: %s", addr)
	}
	d.ShutdownRelayLogin()
	if _, err := os.Stat(addressFile); !os.IsNotExist(err) {
		t.Errorf("endpoint retained: %v", err)
	}
	ln, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("login listener retained: %v", err)
	}
	ln.Close()
}

func TestRelayLoginRegistryCloseCancelsAndDrainsWorkers(t *testing.T) {
	r := newSignInRegistry(nil)
	exited := make(chan struct{})
	_, err := r.begin("fixture@example.com", func(ctx context.Context, _ *signIn) {
		<-ctx.Done()
		close(exited)
	})
	if err != nil {
		t.Fatal(err)
	}
	r.close()
	select {
	case <-exited:
	default:
		t.Fatal("worker survived close")
	}
	if _, err := r.begin("fixture@example.com", func(context.Context, *signIn) {}); err == nil {
		t.Fatal("closed registry accepted another worker")
	}
}
