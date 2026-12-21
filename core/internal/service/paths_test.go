package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveDataPathsWithSeparateConfigDir(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "var", "lib", "tank-relay")
	configDir := filepath.Join(root, "etc", "tank-relay")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}

	paths, err := ResolveDataPathsWithConfig(dataDir, configDir)
	if err != nil {
		t.Fatal(err)
	}
	if paths.Dir != dataDir {
		t.Fatalf("data dir = %q, want %q", paths.Dir, dataDir)
	}
	if paths.Config != filepath.Join(configDir, "config.json") {
		t.Fatalf("config path = %q, want %q", paths.Config, filepath.Join(configDir, "config.json"))
	}
	if paths.State != filepath.Join(dataDir, "state.json") {
		t.Fatalf("state path = %q, want data directory", paths.State)
	}
}
