package main

import (
	"strings"
	"testing"
)

// -app is a run mode of its own: it cannot be combined with another mode
// or command, nor with -plain. The check runs before the data folder is
// touched.
func TestAppModeIsExclusive(t *testing.T) {
	for name, opts := range map[string]commandOptions{
		"tray":   {app: true, tray: true},
		"status": {app: true, status: true},
		"list":   {app: true, listAccounts: true},
	} {
		err := runCommand(opts)
		if err == nil || !strings.Contains(err.Error(), "-app") {
			t.Errorf("%s: got %v, want the exclusive-mode error", name, err)
		}
	}
	if err := runCommand(commandOptions{app: true, plain: true}); err == nil || !strings.Contains(err.Error(), "-plain") {
		t.Errorf("-app -plain: got %v", err)
	}
}

func TestSOCKS5CheckIsRestrictedToLoopback(t *testing.T) {
	for _, test := range []struct {
		host string
		want bool
	}{
		{host: "127.0.0.1", want: true},
		{host: "::1", want: true},
		{host: "localhost", want: true},
		{host: "192.0.2.1", want: false},
		{host: "proxy.example", want: false},
	} {
		if got := isLoopbackSOCKS5Host(test.host); got != test.want {
			t.Errorf("isLoopbackSOCKS5Host(%q) = %t, want %t", test.host, got, test.want)
		}
	}
}

func TestCheckSOCKS5RequiresAddress(t *testing.T) {
	err := runCommand(commandOptions{checkSOCKS5Requested: true})
	if err == nil || !strings.Contains(err.Error(), "requires a host:port") {
		t.Fatalf("runCommand with empty SOCKS5 target = %v", err)
	}
}
