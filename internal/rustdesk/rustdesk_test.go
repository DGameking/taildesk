package rustdesk

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func fakeRustdesk(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script fixtures are POSIX-only")
	}
	dir := t.TempDir()
	args := filepath.Join(dir, "args")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$FAKE_RUSTDESK_ARGS\"\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "rustdesk"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_RUSTDESK_ARGS", args)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return args
}

func TestConnectPassesArgumentsWithoutShell(t *testing.T) {
	args := fakeRustdesk(t)
	res, err := Connect("100.0.0.2", "s3cr3t")
	if err != nil {
		t.Fatal(err)
	}
	if res.PID == 0 {
		t.Fatalf("expected PID, got 0")
	}
	b, err := os.ReadFile(args)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{"--connect", "100.0.0.2", "--password", "s3cr3t"} {
		if !strings.Contains(got, want) {
			t.Fatalf("args %q missing %q", got, want)
		}
	}
	if strings.Contains(got, ";") || strings.Contains(got, "&&") {
		t.Fatalf("arguments look shell-interpolated: %q", got)
	}
}

func TestConnectRejectsEmptyPassword(t *testing.T) {
	if _, err := Connect("100.0.0.2", "   "); err == nil {
		t.Fatal("expected empty-password error")
	}
}

func TestBinUsesPATH(t *testing.T) {
	fakeRustdesk(t)
	got, err := Bin()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got, string(filepath.Separator)+"rustdesk") {
		t.Fatalf("Bin() = %q, want fake rustdesk", got)
	}
}
