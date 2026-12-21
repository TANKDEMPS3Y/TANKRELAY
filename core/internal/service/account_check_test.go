package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/accounts"
	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/fxa"
	"github.com/armanlife/arman-vpn-client/core/internal/proxy"
	"github.com/armanlife/arman-vpn-client/core/internal/runlock"
)

func accountCheckFixture(t *testing.T) (DataPaths, *accounts.Store, []accounts.Account) {
	t.Helper()
	paths, err := ResolveDataPaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Network.GuardianEndpoint = "https://guardian.invalid"
	cfg.Network.SharedRelayEnabled = false
	if err := config.Save(paths.Config, cfg); err != nil {
		t.Fatal(err)
	}
	store, err := accounts.OpenStore(paths.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var list []accounts.Account
	for _, name := range []string{"first", "second"} {
		acc, _, err := store.Add(name+"@example.invalid", &fxa.SavedTokens{
			AccessToken: "fixture-old-access-" + name, RefreshToken: "fixture-refresh-" + name,
			Scope: "fixture-scope", ObtainedAt: time.Now().Add(-time.Hour), ExpiresIn: 1,
		}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		acc.Label, acc.DeviceID = "label-"+name, "device-"+name
		if err := store.Save(acc); err != nil {
			t.Fatal(err)
		}
		if err := store.SetPassword(acc.ID, "fixture-password-"+name); err != nil {
			t.Fatal(err)
		}
		list = append(list, acc)
	}
	return paths, store, list
}

func checkRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCheckAccountRefreshPersistenceAndPoolCompatibility(t *testing.T) {
	for _, rotate := range []bool{false, true} {
		t.Run(fmt.Sprint("rotate=", rotate), func(t *testing.T) {
			paths, _, list := accountCheckFixture(t)
			other := filepath.Join(paths.Dir, "accounts", list[1].ID, "credentials.json")
			otherBefore, configBefore := checkRead(t, other), checkRead(t, paths.Config)
			refreshes, passes := 0, 0
			setCoreControlPlane(t, func(r *http.Request) (*http.Response, error) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/oauth/token"):
					refreshes++
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					if body["grant_type"] != "refresh_token" || body["refresh_token"] != "fixture-refresh-first" {
						t.Error("wrong refresh grant or account")
					}
					response := `{"access_token":"fixture-new-access","expires_in":3600}`
					if rotate {
						response = `{"access_token":"fixture-new-access","refresh_token":"fixture-rotated","expires_in":3600}`
					}
					return coreResponse(r, 200, response, nil), nil
				case r.URL.Host == "guardian.invalid" && strings.HasSuffix(r.URL.Path, "/fpn/token"):
					passes++
					if r.Header.Get("Authorization") != "Bearer fixture-new-access" {
						t.Error("pass did not use refreshed credentials")
					}
					body, _ := json.Marshal(map[string]string{"token": lazyPassToken()})
					return coreResponse(r, 200, string(body), quotaHeader(2)), nil
				default:
					return nil, fmt.Errorf("unexpected fixture request: %s", r.URL)
				}
			})
			acc, usage, err := CheckAccount(t.Context(), paths, strings.ToUpper(list[0].Email))
			if err != nil {
				t.Fatal(err)
			}
			if acc.ID != list[0].ID || usage == nil || usage.UsedBytes() != 2*testGiB || refreshes != 1 || passes != 1 {
				t.Fatalf("check result: account=%s usage=%v refresh=%d pass=%d", acc.ID, usage, refreshes, passes)
			}
			if !bytes.Equal(configBefore, checkRead(t, paths.Config)) || !bytes.Equal(otherBefore, checkRead(t, other)) {
				t.Fatal("checking one account changed config or another account")
			}
			// Simulate restart: reopen the store and use the normal shared pool.
			store, err := accounts.OpenStore(paths.Dir)
			if err != nil {
				t.Fatal(err)
			}
			creds, err := store.Credentials(acc.ID)
			if err != nil {
				t.Fatal(err)
			}
			wantRefresh := "fixture-refresh-first"
			if rotate {
				wantRefresh = "fixture-rotated"
			}
			if creds.AccessToken != "fixture-new-access" || creds.RefreshToken != wantRefresh || creds.Scope != "fixture-scope" {
				t.Fatal("refreshed credentials did not survive reopen")
			}
			password, err := store.Password(acc.ID)
			if err != nil || password != "fixture-password-first" {
				t.Fatal("existing password was lost")
			}
			persisted, err := store.Get(acc.ID)
			if err != nil || persisted.Label != list[0].Label || persisted.DeviceID != list[0].DeviceID || persisted.Usage == nil {
				t.Fatal("metadata or usage was lost")
			}
			file := checkRead(t, filepath.Join(paths.Dir, "accounts", acc.ID, "credentials.json"))
			if bytes.Contains(file, []byte("fixture-new-access")) || bytes.Contains(file, []byte(wantRefresh)) || bytes.Contains(file, []byte(password)) {
				t.Fatal("credentials were stored in plaintext")
			}
			mgr, err := accounts.NewManager(store, []string{acc.ID}, accounts.Policy{ThresholdPercent: 95}, paths.State)
			if err != nil {
				t.Fatal(err)
			}
			auth, err := proxy.NewAccountPool(store, mgr).AuthFor(persisted)
			if err != nil {
				t.Fatal(err)
			}
			fresh, err := proxy.FreshRuntimeAuth(t.Context(), auth)
			if err != nil || fresh.Token.AccessToken != creds.AccessToken || refreshes != 1 {
				t.Fatalf("shared pool compatibility: %v", err)
			}
		})
	}
}

func TestCheckAccountFailureCancellationAndLockRelease(t *testing.T) {
	for _, mode := range []string{"busy", "cancel", "timeout", "missing", "empty-response", "quota-missing"} {
		t.Run(mode, func(t *testing.T) {
			paths, _, list := accountCheckFixture(t)
			path := filepath.Join(paths.Dir, "accounts", list[0].ID, "credentials.json")
			before := checkRead(t, path)
			calls := 0
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if mode == "timeout" {
				var timeoutCancel context.CancelFunc
				ctx, timeoutCancel = context.WithTimeout(ctx, 50*time.Millisecond)
				defer timeoutCancel()
			}
			setCoreControlPlane(t, func(r *http.Request) (*http.Response, error) {
				calls++
				if mode == "cancel" || mode == "timeout" {
					if mode == "cancel" {
						cancel()
					}
					<-r.Context().Done()
					return nil, r.Context().Err()
				}
				if strings.HasSuffix(r.URL.Path, "/oauth/token") {
					if mode == "empty-response" {
						return coreResponse(r, 200, `{}`, nil), nil
					}
					return coreResponse(r, 200, `{"access_token":"fixture-new","expires_in":3600}`, nil), nil
				}
				body, _ := json.Marshal(map[string]string{"token": lazyPassToken()})
				return coreResponse(r, 200, string(body), nil), nil
			})
			var held *os.File
			if mode == "busy" {
				var err error
				held, err = LockAccountRuntime(paths)
				if err != nil {
					t.Fatal(err)
				}
				defer held.Close()
			}
			selector := list[0].ID
			if mode == "missing" {
				selector = "missing"
			}
			_, _, err := CheckAccount(ctx, paths, selector)
			if err == nil {
				t.Fatal("expected an error")
			}
			if mode == "busy" && (!errors.Is(err, runlock.ErrBusy) || calls != 0) {
				t.Fatalf("busy check: %v calls=%d", err, calls)
			}
			if mode == "cancel" && !errors.Is(err, context.Canceled) || mode == "timeout" && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("cancellation result: %v", err)
			}
			if mode != "quota-missing" && !bytes.Equal(before, checkRead(t, path)) {
				t.Fatal("failed refresh changed stored credentials")
			}
			if held != nil {
				_ = held.Close()
			}
			lock, err := LockAccountRuntime(paths)
			if err != nil {
				t.Fatalf("runtime lock leaked: %v", err)
			}
			_ = lock.Close()
		})
	}
}
