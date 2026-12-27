package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRoundTripAndDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TAILDESK_CONFIG_DIR", dir)

	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != DefaultPort {
		t.Fatalf("default port = %d, want %d", c.Port, DefaultPort)
	}

	c.DefaultTarget = "100.0.0.2"
	c.AutoConnect = true
	c.Port = 0
	if err := Save(c); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.DefaultTarget != "100.0.0.2" || !got.AutoConnect || got.Port != DefaultPort {
		t.Fatalf("round trip = %+v", got)
	}
	if filepath.Base(dir) == "" {
		t.Fatal("unreachable")
	}
}

func TestSaveIsUserOnly(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TAILDESK_CONFIG_DIR", dir)
	if err := Save(Config{DefaultTarget: "x", Port: 0}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %o, want 600", info.Mode().Perm())
	}
}
