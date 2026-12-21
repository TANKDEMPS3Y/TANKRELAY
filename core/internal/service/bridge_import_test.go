package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/accounts"
	"github.com/armanlife/arman-vpn-client/core/internal/config"
)

// Mozilla/Guardian responses and credentials in these tests are synthetic.
func bridgeArchiveFixture(t *testing.T) []byte {
	t.Helper()
	source := newTestDaemon(t)
	id := addTestAccount(t, source, "bridge")
	if err := source.store.SetPassword(id, "fixture-local-only-password"); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := source.writeAccountBackup(&archive, id); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func assertNoBridgeTemporaryStore(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".backup-import-") {
			t.Errorf("temporary import store remains: %s", entry.Name())
		}
	}
}

func TestBridgeImportVerifiesAndPreservesNativeServerData(t *testing.T) {
	archive := bridgeArchiveFixture(t)
	paths, _, existing := accountCheckFixture(t)
	cfg, err := config.ReadForManagement(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Accounts.Order = []config.AccountRef{{ID: existing[1].ID, Enabled: false}, {ID: existing[0].ID, Enabled: true}}
	if err := config.Save(paths.Config, cfg); err != nil {
		t.Fatal(err)
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(checkRead(t, paths.Config), &document); err != nil {
		t.Fatal(err)
	}
	document["fixture_extension"] = json.RawMessage(`{"large_integer":9007199254740993,"keep":true}`)
	configBefore, _ := json.Marshal(document)
	if err := os.WriteFile(paths.Config, configBefore, 0o600); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(paths.Dir, "accounts", "secret.key")
	keyBefore := checkRead(t, keyPath)
	countryPath := filepath.Join(paths.Dir, "enabled-countries")
	writeBackupTestFile(t, countryPath, "de\nfr\n")
	unchanged := make(map[string][]byte)
	for _, acc := range existing {
		for _, name := range []string{"account.json", "credentials.json"} {
			path := filepath.Join(paths.Dir, "accounts", acc.ID, name)
			unchanged[path] = checkRead(t, path)
		}
	}
	refreshes, passes, activations := 0, 0, 0
	setCoreControlPlane(t, func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/oauth/token"):
			refreshes++
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["grant_type"] != "refresh_token" || body["refresh_token"] != "refresh-bridge" {
				t.Error("bridge did not verify the transferred refresh token")
			}
			return coreResponse(r, 200, `{"access_token":"fixture-verified-access","refresh_token":"fixture-rotated-refresh","expires_in":3600}`, nil), nil
		case r.URL.Host == "guardian.invalid" && strings.HasSuffix(r.URL.Path, "/fpn/token"):
			passes++
			if r.Header.Get("Authorization") != "Bearer fixture-verified-access" {
				t.Error("Guardian verification did not use the refreshed token")
			}
			if passes%2 == 1 {
				return coreResponse(r, http.StatusForbidden, `{"error":"Forbidden"}`, nil), nil
			}
			body, _ := json.Marshal(map[string]string{"token": lazyPassToken()})
			return coreResponse(r, 200, string(body), quotaHeader(2)), nil
		case r.URL.Host == "guardian.invalid" && strings.HasSuffix(r.URL.Path, "/fpn/activate"):
			activations++
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer fixture-verified-access" {
				t.Error("Guardian activation did not use POST with the refreshed token")
			}
			return coreResponse(r, http.StatusOK, `{}`, nil), nil
		default:
			return nil, fmt.Errorf("unexpected fixture request: %s", r.URL)
		}
	})
	for attempt := range 2 {
		result, err := ImportBridgeAccount(t.Context(), paths, archive)
		if err != nil {
			t.Fatal(err)
		}
		wantAdded, wantUpdated := 1, 0
		if attempt == 1 {
			wantAdded, wantUpdated = 0, 1
		}
		if result.Email != "bridge@example.com" || result.Added != wantAdded || result.Updated != wantUpdated {
			t.Fatalf("bridge import result = %+v", result)
		}
		assertNoBridgeTemporaryStore(t, paths.Dir)
	}
	if refreshes != 2 || passes != 4 || activations != 2 {
		t.Fatalf("verification calls: refresh=%d Guardian=%d activations=%d", refreshes, passes, activations)
	}
	store, err := accounts.OpenStore(paths.Dir)
	if err != nil {
		t.Fatal(err)
	}
	list, err := store.List()
	if err != nil || len(list) != 3 {
		t.Fatalf("reopened account store = %+v, %v", list, err)
	}
	var imported accounts.Account
	for _, acc := range list {
		if acc.Email == "bridge@example.com" {
			imported = acc
		}
	}
	creds, err := store.Credentials(imported.ID)
	if err != nil || creds.AccessToken != "fixture-verified-access" || creds.RefreshToken != "fixture-rotated-refresh" {
		t.Fatalf("verified credentials did not survive reopening: %v", err)
	}
	if store.HasPassword(imported.ID) || imported.Usage == nil || imported.Usage.UsedBytes() != 2*testGiB {
		t.Fatal("bridge imported a local password or failed to save verified quota")
	}
	onDisk := checkRead(t, filepath.Join(paths.Dir, "accounts", imported.ID, "credentials.json"))
	if bytes.Contains(onDisk, []byte(creds.AccessToken)) || bytes.Contains(onDisk, []byte(creds.RefreshToken)) {
		t.Fatal("verified bridge credentials were stored in plaintext")
	}
	if !bytes.Equal(keyBefore, checkRead(t, keyPath)) || string(checkRead(t, countryPath)) != "de\nfr\n" {
		t.Fatal("bridge replaced the server key or country state")
	}
	for path, before := range unchanged {
		if !bytes.Equal(before, checkRead(t, path)) {
			t.Errorf("bridge changed existing account file %s", path)
		}
	}
	after, err := config.ReadForManagement(paths.Config)
	if err != nil || len(after.Accounts.Order) != 3 || after.Accounts.Order[0] != cfg.Accounts.Order[0] || after.Accounts.Order[1] != cfg.Accounts.Order[1] || after.Accounts.Order[2].ID != imported.ID || !after.Accounts.Order[2].Enabled {
		t.Fatalf("account priority was not preserved and extended: %+v, %v", after.Accounts.Order, err)
	}
	// Only accounts.order may change, including when config has unknown fields.
	decodeWithoutOrder := func(data []byte) map[string]any {
		var value map[string]any
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
		delete(value["accounts"].(map[string]any), "order")
		return value
	}
	if !reflect.DeepEqual(decodeWithoutOrder(configBefore), decodeWithoutOrder(checkRead(t, paths.Config))) {
		t.Fatal("bridge import changed unrelated server config")
	}
}

func TestBridgeImportFailureAndCancellationLeaveNoAccount(t *testing.T) {
	for _, mode := range []string{"refresh-rejected", "guardian-rejected", "cancel-refresh", "cancel-after-verification"} {
		t.Run(mode, func(t *testing.T) {
			archive := bridgeArchiveFixture(t)
			paths, _, _ := accountCheckFixture(t)
			configBefore := checkRead(t, paths.Config)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			setCoreControlPlane(t, func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "/oauth/token") {
					if mode == "refresh-rejected" {
						return coreResponse(r, 400, `{"error":"invalid_grant"}`, nil), nil
					}
					if mode == "cancel-refresh" {
						cancel()
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					return coreResponse(r, 200, `{"access_token":"fixture-access","expires_in":3600}`, nil), nil
				}
				if r.URL.Host == "guardian.invalid" && strings.HasSuffix(r.URL.Path, "/fpn/activate") {
					return coreResponse(r, http.StatusOK, `{}`, nil), nil
				}
				if r.URL.Host == "guardian.invalid" && strings.HasSuffix(r.URL.Path, "/fpn/token") {
					if mode == "guardian-rejected" {
						return coreResponse(r, http.StatusForbidden, `{"error":"Forbidden"}`, nil), nil
					}
					if mode == "cancel-after-verification" {
						cancel()
					}
					body, _ := json.Marshal(map[string]string{"token": lazyPassToken()})
					return coreResponse(r, 200, string(body), quotaHeader(2)), nil
				}
				return nil, fmt.Errorf("unexpected fixture request: %s", r.URL)
			})
			_, err := ImportBridgeAccount(ctx, paths, archive)
			if err == nil {
				t.Fatal("unverified or cancelled import reported success")
			}
			if strings.HasPrefix(mode, "cancel-") && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation = %v", err)
			}
			store, err := accounts.OpenStore(paths.Dir)
			if err != nil {
				t.Fatal(err)
			}
			list, err := store.List()
			if err != nil || len(list) != 2 || !bytes.Equal(configBefore, checkRead(t, paths.Config)) {
				t.Fatal("failed import changed server accounts or config")
			}
			assertNoBridgeTemporaryStore(t, paths.Dir)
		})
	}
}

func TestBridgeBackupRejectsAmbiguousOversizedAndMalformedZIP(t *testing.T) {
	for _, mode := range []string{"malformed", "duplicate", "oversized-entry", "too-many-entries", "traversal"} {
		t.Run(mode, func(t *testing.T) {
			var archive bytes.Buffer
			zw := zip.NewWriter(&archive)
			switch mode {
			case "duplicate":
				for range 2 {
					if err := writeZipEntry(zw, "accounts/fixture/account.json", time.Now(), strings.NewReader(`{}`)); err != nil {
						t.Fatal(err)
					}
				}
			case "oversized-entry":
				if _, err := zw.CreateRaw(&zip.FileHeader{Name: "accounts/fixture/account.json", Method: zip.Store, UncompressedSize64: maxBackupFile + 1}); err != nil {
					t.Fatal(err)
				}
			case "too-many-entries":
				for i := range 65 {
					if _, err := zw.Create(fmt.Sprintf("fixture-%d", i)); err != nil {
						t.Fatal(err)
					}
				}
			case "traversal":
				if _, err := zw.Create("accounts/../fixture/account.json"); err != nil {
					t.Fatal(err)
				}
			}
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			data := archive.Bytes()
			if mode == "malformed" {
				data = []byte("not a ZIP")
			}
			if err := validateBridgeBackup(data); err == nil {
				t.Fatal("invalid bridge ZIP was accepted")
			}
		})
	}
}
