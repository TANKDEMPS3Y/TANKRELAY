package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/accounts"
	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/fxa"
	"github.com/armanlife/arman-vpn-client/core/internal/logx"
	"github.com/armanlife/arman-vpn-client/core/internal/runlock"
	"github.com/armanlife/arman-vpn-client/core/internal/service"
)

func commandAccounts(t *testing.T) (service.DataPaths, *accounts.Store, []accounts.Account) {
	t.Helper()
	t.Cleanup(func() { logx.SetOutput(os.Stderr) })
	paths, err := service.ResolveDataPaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store, err := accounts.OpenStore(paths.Dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	var list []accounts.Account
	for _, email := range []string{"first@example.invalid", "second@example.invalid"} {
		acc, _, err := store.Add(email, &fxa.SavedTokens{AccessToken: "fixture-access", RefreshToken: "fixture-refresh"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, acc)
		cfg.Accounts.Order = append(cfg.Accounts.Order, config.AccountRef{ID: acc.ID, Enabled: true})
	}
	data, _ := json.Marshal(cfg)
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(data, &raw)
	raw["future_extension"] = json.RawMessage(`{"keep":true}`)
	data, _ = json.Marshal(raw)
	if err := os.WriteFile(paths.Config, data, 0600); err != nil {
		t.Fatal(err)
	}
	return paths, store, list
}

func readAccountCommandFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAccountListReadOnlyAndRemovePreservesOtherAccount(t *testing.T) {
	paths, store, list := commandAccounts(t)
	before := readAccountCommandFile(t, paths.Config)
	if err := runListAccounts(paths); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, readAccountCommandFile(t, paths.Config)) {
		t.Fatal("listing rewrote config")
	}
	other := filepath.Join(paths.Dir, "accounts", list[1].ID, "credentials.json")
	otherBefore := readAccountCommandFile(t, other)
	if err := runRemoveAccount(paths, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(list[0].ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed account still exists: %v", err)
	}
	if !bytes.Equal(otherBefore, readAccountCommandFile(t, other)) {
		t.Fatal("removal modified another account")
	}
	cfg, err := config.ReadForManagement(paths.Config)
	if err != nil || len(cfg.Accounts.Order) != 1 || cfg.Accounts.Order[0].ID != list[1].ID {
		t.Fatalf("incorrect remaining order: %v %v", cfg.Accounts.Order, err)
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(readAccountCommandFile(t, paths.Config), &raw)
	if raw["future_extension"] == nil {
		t.Fatal("removal dropped unknown config fields")
	}
	if err := runRemoveAccount(paths, "../escape"); err == nil {
		t.Fatal("accepted a path as an account ID")
	}
}

func TestRemoveAccountRefusesBusyRuntimeOrConfigBeforeDeleting(t *testing.T) {
	for _, kind := range []string{"runtime", "config"} {
		t.Run(kind, func(t *testing.T) {
			paths, store, list := commandAccounts(t)
			var lock *os.File
			var err error
			if kind == "runtime" {
				lock, err = service.LockAccountRuntime(paths)
			} else {
				lock, err = config.LockManagement(paths.Config)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Close()
			before := readAccountCommandFile(t, paths.Config)
			if err := runRemoveAccount(paths, list[0].ID); !errors.Is(err, runlock.ErrBusy) {
				t.Fatalf("expected busy, got %v", err)
			}
			if _, err := store.Get(list[0].ID); err != nil {
				t.Fatal("busy removal deleted the account")
			}
			if !bytes.Equal(before, readAccountCommandFile(t, paths.Config)) {
				t.Fatal("busy removal changed config")
			}
		})
	}
}

func TestEmptyMaintenanceFlagsNeverStartDaemon(t *testing.T) {
	for _, opts := range []commandOptions{
		{removeAccountRequested: true},
		{testAccountRequested: true},
		{removeAccountRequested: true, removeAccount: " "},
	} {
		if err := runCommand(opts); err == nil {
			t.Fatal("empty maintenance selector was accepted")
		}
	}
}
