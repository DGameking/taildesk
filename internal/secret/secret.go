// Package secret stores the RustDesk permanent password using the macOS
// Keychain where available, and a user-only file elsewhere. It never returns
// the secret in logs or error messages.
package secret

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const service = "taildesk.rustdesk.password"

type Store struct {
	path     string
	keychain bool
}

// New returns the best available store for the current OS.
func New() Store {
	if p := os.Getenv("TAILDESK_PASSWORD_FILE"); p != "" {
		return File(p)
	}
	if runtime.GOOS == "darwin" && os.Getenv("TAILDESK_FILE_PASSWORD") == "" {
		return Store{keychain: true}
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	if v := os.Getenv("TAILDESK_CONFIG_DIR"); v != "" {
		dir = v
	}
	return Store{path: filepath.Join(dir, "taildesk", "password")}
}

// File returns a file-backed store at an explicit path (used by tests and
// for users who prefer a file on any platform).
func File(path string) Store {
	return Store{path: path}
}

func (s Store) Get() (string, bool, error) {
	if s.keychain {
		out, err := exec.Command("security", "find-generic-password",
			"-a", currentUser(), "-s", service, "-w").Output()
		if err != nil {
			if _, ok := err.(*exec.ExitError); ok {
				return "", false, nil
			}
			return "", false, fmt.Errorf("读取钥匙串失败: %w", err)
		}
		return strings.TrimSpace(string(out)), true, nil
	}
	b, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("读取密码文件失败: %w", err)
	}
	return strings.TrimRight(string(b), "\r\n"), true, nil
}

func (s Store) Set(pw string) error {
	if strings.TrimSpace(pw) == "" {
		return fmt.Errorf("密码不能为空")
	}
	if s.keychain {
		cmd := exec.Command("security", "add-generic-password",
			"-a", currentUser(), "-s", service, "-w", pw, "-U")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("写入钥匙串失败: %s: %w", strings.TrimSpace(string(out)), err)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(pw), 0o600); err != nil {
		return fmt.Errorf("写入密码文件失败: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("替换密码文件失败: %w", err)
	}
	return nil
}

func (s Store) Clear() error {
	if s.keychain {
		cmd := exec.Command("security", "delete-generic-password", "-a", currentUser(), "-s", service)
		if out, err := cmd.CombinedOutput(); err != nil {
			if strings.Contains(string(out), "could not be found") || strings.Contains(string(out), "not found") {
				return nil
			}
			return fmt.Errorf("删除钥匙串项失败: %s: %w", strings.TrimSpace(string(out)), err)
		}
		return nil
	}
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("删除密码文件失败: %w", err)
	}
	return nil
}

func currentUser() string {
	if u := os.Getenv("USER"); u != "" {
		return u
	}
	if u := os.Getenv("USERNAME"); u != "" {
		return u
	}
	return "user"
}
