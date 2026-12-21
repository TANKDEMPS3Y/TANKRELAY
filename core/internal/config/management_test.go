package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/armanlife/arman-vpn-client/core/internal/runlock"
)

func TestManagementPublicIPPreservesOtherSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	original := []byte(`{"version":2,"extension":{"large":1234567890123456789},"proxy":{"listen":"127.0.0.1:9080"},"accounts":{"order":[{"id":"a","enabled":false}],"future":true}}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	for _, ip := range []string{"8.8.8.8", "2001:4860:4860::8888", ""} {
		if err := SetPublicIP(path, ip); err != nil {
			t.Fatal(err)
		}
		cfg, err := ReadForManagement(path)
		if err != nil || cfg.PublicIP != ip {
			t.Fatalf("reload: ip=%q err=%v", cfg.PublicIP, err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var before, after map[string]json.RawMessage
		_ = json.Unmarshal(original, &before)
		_ = json.Unmarshal(got, &after)
		delete(after, "public_ip")
		for key, raw := range after {
			var compact bytes.Buffer
			if err := json.Compact(&compact, raw); err != nil {
				t.Fatal(err)
			}
			after[key] = compact.Bytes()
		}
		if !reflect.DeepEqual(before, after) {
			t.Fatal("updating public IP changed other fields")
		}
		if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatalf("config permissions: %v %v", info, err)
		}
	}
}

func TestManagementConfigRefusesCorruptionAndBusyWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	for _, data := range []string{"{broken", "null", "[]", `{"version":999}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if err := SetPublicIP(path, "8.8.8.8"); err == nil {
			t.Fatalf("accepted invalid config %q", data)
		}
		got, _ := os.ReadFile(path)
		if string(got) != data {
			t.Fatal("invalid config was modified")
		}
	}
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	lock, err := LockManagement(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := SetPublicIP(path, "8.8.8.8"); !errors.Is(err, runlock.ErrBusy) {
		t.Fatalf("concurrent writer: %v", err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "{}" {
		t.Fatal("busy config was modified")
	}
}

func TestManagementReadDoesNotCreateOrMigrate(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if _, err := ReadForManagement(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("read created a config")
	}
	original := []byte(`{"version":1,"unknown":"keep"}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadForManagement(path); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(original, got) {
		t.Fatal("read migrated config")
	}
}
