package secret

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFileStoreRoundTripAndPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "password")
	s := File(path)

	if _, ok, err := s.Get(); err != nil || ok {
		t.Fatalf("initial get = %q, %v, %v; want false", "", ok, err)
	}
	if err := s.Set("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.Get()
	if err != nil || !ok || got != "correct horse battery" {
		t.Fatalf("Get = %q, %v, %v", got, ok, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("password mode = %o, want 600", info.Mode().Perm())
	}
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Get(); ok {
		t.Fatal("password still present after Clear")
	}
}
