package accounts

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/fxa"
)

func TestPasswordIsEncryptedAndSurvivesTokenUpdates(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	acc, _, err := store.Add("user@example.com", &fxa.SavedTokens{AccessToken: "access-token-initial-plaintext", RefreshToken: "refresh-token-initial-plaintext", ObtainedAt: time.Now(), ExpiresIn: 3600}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Password(acc.ID); !errors.Is(err, ErrNoPassword) || store.HasPassword(acc.ID) {
		t.Fatalf("a new account has no password, got %v", err)
	}
	const secret = "correct horse battery staple"
	if err := store.SetPassword(acc.ID, secret); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "accounts", acc.ID, "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secret) || !strings.Contains(string(raw), `"password": "v1:`) {
		t.Fatalf("the password must be stored encrypted:\n%s", raw)
	}
	if strings.Contains(string(raw), "access-token-initial-plaintext") || strings.Contains(string(raw), "refresh-token-initial-plaintext") ||
		!strings.Contains(string(raw), `"access_token": "t1:`) || !strings.Contains(string(raw), `"refresh_token": "t1:`) {
		t.Fatalf("OAuth tokens must be stored encrypted:\n%s", raw)
	}

	// Refreshed tokens keep the password, and the tokens still read back.
	if err := store.SaveCredentials(acc.ID, &fxa.SavedTokens{AccessToken: "access-token-refreshed-plaintext", RefreshToken: "refresh-token-refreshed-plaintext", ObtainedAt: time.Now(), ExpiresIn: 3600}); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Password(acc.ID); err != nil || got != secret {
		t.Fatalf("password after a token update: %q %v", got, err)
	}
	if creds, err := store.Credentials(acc.ID); err != nil || creds.RefreshToken != "refresh-token-refreshed-plaintext" {
		t.Fatalf("tokens after setting a password: %+v %v", creds, err)
	}
	raw, err = os.ReadFile(filepath.Join(dir, "accounts", acc.ID, "credentials.json"))
	if err != nil || strings.Contains(string(raw), "access-token-refreshed-plaintext") || strings.Contains(string(raw), "refresh-token-refreshed-plaintext") {
		t.Fatalf("refreshed OAuth tokens must remain encrypted: %v\n%s", err, raw)
	}

	// Another key cannot decrypt it.
	if err := os.WriteFile(filepath.Join(dir, "accounts", secretKeyFileName), []byte(strings.Repeat("ab", 32)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Password(acc.ID); err == nil {
		t.Fatal("a different key must not decrypt the password")
	}
	if err := store.SetPassword(acc.ID, ""); err != nil || store.HasPassword(acc.ID) {
		t.Fatalf("clearing the password: %v", err)
	}
	if list, err := store.List(); err != nil || len(list) != 1 {
		t.Fatalf("the key file must not appear as an account: %v %v", list, err)
	}
}

func TestLegacyPlaintextTokensAreEncryptedOnFirstRead(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	acc, _, err := store.Add("legacy@example.com", &fxa.SavedTokens{AccessToken: "initial-access", RefreshToken: "initial-refresh"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	legacy := []byte(`{"access_token":"legacy-access-value","refresh_token":"legacy-refresh-value","scope":"profile"}`)
	path := filepath.Join(dir, "accounts", acc.ID, "credentials.json")
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := store.Credentials(acc.ID)
	if err != nil || got.AccessToken != "legacy-access-value" || got.RefreshToken != "legacy-refresh-value" {
		t.Fatalf("legacy credentials did not load: %+v %v", got, err)
	}
	stored, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stored), "legacy-access-value") || strings.Contains(string(stored), "legacy-refresh-value") ||
		!strings.Contains(string(stored), `"access_token": "t1:`) || !strings.Contains(string(stored), `"refresh_token": "t1:`) {
		t.Fatalf("legacy credentials were not migrated to encrypted form:\n%s", stored)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("credential file is accessible to group/other: mode %o", info.Mode().Perm())
	}
	keyInfo, err := os.Stat(filepath.Join(dir, "accounts", secretKeyFileName))
	if err != nil {
		t.Fatal(err)
	}
	if keyInfo.Mode().Perm()&0o077 != 0 {
		t.Fatalf("encryption key is accessible to group/other: mode %o", keyInfo.Mode().Perm())
	}
}

func TestReplacingCredentialsWithMissingKeyDoesNotDestroyStoredTokens(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	acc, _, err := store.Add("key-loss@example.com", &fxa.SavedTokens{AccessToken: "access-secret", RefreshToken: "refresh-secret"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "accounts", acc.ID, "credentials.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "accounts", secretKeyFileName)); err != nil {
		t.Fatalf("account store did not create its encryption key: %v", err)
	}
	stored, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(stored), `"access_token": "t1:`) {
		t.Fatalf("new credentials were not encrypted before key removal: %s", stored)
	}
	if err := os.Remove(filepath.Join(dir, "accounts", secretKeyFileName)); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveCredentials(acc.ID, &fxa.SavedTokens{AccessToken: "replacement-access", RefreshToken: "replacement-refresh"}); err == nil {
		t.Fatal("replacing credentials with an unavailable decryption key should fail")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("failed credential replacement changed stored data")
	}
}
