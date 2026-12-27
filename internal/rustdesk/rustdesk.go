// Package rustdesk locates the official RustDesk client and starts a direct-IP
// connection. It never wraps or patches RustDesk: the official binary remains
// the thing that controls the screen.
package rustdesk

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// DirectIPPort is RustDesk's default direct IP/TCP port.
const DirectIPPort = "21118"

// DirectPort allows tests to point the port check at a fake listener without
// changing the production default.
func DirectPort() string {
	if v := os.Getenv("TAILDESK_DIRECT_PORT"); v != "" {
		return v
	}
	return DirectIPPort
}

// Result describes a launched connection attempt. The process may outlive the
// call (it is the remote desktop session), so only the PID and early output
// are returned.
type Result struct {
	PID    int
	Output string
}

// Bin returns the RustDesk executable, preferring PATH and then per-OS
// standard locations.
func Bin() (string, error) {
	var candidates []string
	if p, err := exec.LookPath("rustdesk"); err == nil {
		candidates = append(candidates, p)
	}
	switch runtime.GOOS {
	case "darwin":
		candidates = append(candidates, "/Applications/RustDesk.app/Contents/MacOS/RustDesk")
	case "windows":
		candidates = append(candidates, `C:\Program Files\RustDesk\rustdesk.exe`)
	default:
		candidates = append(candidates, "/usr/bin/rustdesk", "/usr/local/bin/rustdesk")
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", errors.New("未找到 rustdesk 可执行文件（请先安装官方 RustDesk）")
}

// Version is a best-effort version string. On macOS it reads the app bundle
// instead of invoking the GUI binary.
func Version() string {
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("defaults", "read",
			"/Applications/RustDesk.app/Contents/Info.plist",
			"CFBundleShortVersionString").Output(); err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}

// PortOpen checks whether a TCP port accepts connections. Use it for the
// target's 21118 port; it is a diagnostic, not proof that authentication works.
func PortOpen(ip string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", ip+":"+DirectPort(), timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// Connect starts `rustdesk --connect <ip> --password <pw>`.
//
// The password is passed as a process argument, not through a shell. That is
// the interface RustDesk exposes; the connector is local-only, and callers
// should still prefer a machine where other users cannot inspect the process
// table. The returned error includes RustDesk's output, but callers must not
// log the password itself.
func Connect(ip, password string) (Result, error) {
	if strings.TrimSpace(ip) == "" {
		return Result{}, errors.New("目标 IP 为空")
	}
	if strings.TrimSpace(password) == "" {
		return Result{}, errors.New("RustDesk 密码未设置")
	}
	bin, err := Bin()
	if err != nil {
		return Result{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, "--connect", ip, "--password", password)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	if err := cmd.Start(); err != nil {
		return Result{}, fmt.Errorf("启动 RustDesk 失败: %w", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	// Give RustDesk a moment to fail fast (bad password, missing binary,
	// unreachable port). If it stays alive, assume the session window opened.
	select {
	case err := <-done:
		out := strings.TrimSpace(buf.String())
		if err != nil {
			return Result{PID: cmd.Process.Pid, Output: out}, fmt.Errorf("RustDesk 退出: %w: %s", err, oneLine(out))
		}
		return Result{PID: cmd.Process.Pid, Output: out}, nil
	case <-time.After(3 * time.Second):
		return Result{PID: cmd.Process.Pid, Output: strings.TrimSpace(buf.String())}, nil
	}
}

func oneLine(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) > 1200 {
		s = s[:1200] + "…"
	}
	return strings.ReplaceAll(s, "\n", " ")
}
