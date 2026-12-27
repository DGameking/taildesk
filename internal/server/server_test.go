package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/DGameking/taildesk/internal/config"
	"github.com/DGameking/taildesk/internal/engine"
	"github.com/DGameking/taildesk/internal/rustdesk"
	"github.com/DGameking/taildesk/internal/server"
	"github.com/DGameking/taildesk/internal/tailscale"
)

func testEngine(t *testing.T) (*engine.Engine, *string, *string, *string) {
	t.Helper()
	t.Setenv("TAILDESK_CONFIG_DIR", t.TempDir())

	status := tailscale.Status{
		Self: &tailscale.Peer{ID: "self", HostName: "self", TailscaleIPs: []string{"100.0.0.1"}, OS: "macOS", Online: true},
		Peer: map[string]tailscale.Peer{
			"p1": {ID: "p1", HostName: "target", TailscaleIPs: []string{"100.0.0.2"}, OS: "Linux", Online: true},
		},
	}
	connectIP := new(string)
	connectPW := new(string)
	setPW := new(string)
	clearPW := new(bool)

	eng := &engine.Engine{
		TS: func() (tailscale.Status, error) { return status, nil },
		TSVersion: func() (string, error) {
			return "1.2.3", nil
		},
		Bin: func() (string, error) { return "/usr/bin/rustdesk", nil },
		Version: func() string {
			return "1.0"
		},
		GetPassword: func() (string, bool, error) { return "old", true, nil },
		SetPassword: func(pw string) error {
			*setPW = pw
			return nil
		},
		ClearPassword: func() error {
			*clearPW = true
			return nil
		},
		Connect: func(ip, pw string) (rustdesk.Result, error) {
			*connectIP = ip
			*connectPW = pw
			return rustdesk.Result{PID: 42}, nil
		},
		DialPort: func(ip string, timeout time.Duration) bool { return ip == "100.0.0.2" },
	}
	_ = connectPW
	return eng, connectIP, connectPW, setPW
}

func do(t *testing.T, base, token, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	return resp.StatusCode, out
}

func TestAuthRequired(t *testing.T) {
	eng, _, _, _ := testEngine(t)
	srv := httptest.NewServer(server.New(eng, "DGameking/taildesk", "1.0.0", "test-token").Handler())
	defer srv.Close()

	code, body := do(t, srv.URL, "", http.MethodGet, "/api/status", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("code = %d, want 401: %v", code, body)
	}
	if body["ok"] != false {
		t.Fatalf("body = %v", body)
	}
}

func TestStatusAndDevices(t *testing.T) {
	eng, _, _, _ := testEngine(t)
	srv := httptest.NewServer(server.New(eng, "DGameking/taildesk", "1.0.0", "test-token").Handler())
	defer srv.Close()

	code, body := do(t, srv.URL, "test-token", http.MethodGet, "/api/status", nil)
	if code != http.StatusOK || body["ok"] != true {
		t.Fatalf("status: %d %v", code, body)
	}
	data := body["data"].(map[string]any)
	ts := data["tailscale"].(map[string]any)
	if ts["running"] != true || ts["logged_in"] != true {
		t.Fatalf("tailscale = %v", ts)
	}
	cfg := data["config"].(map[string]any)
	if cfg["password_set"] != true {
		t.Fatalf("config = %v", cfg)
	}

	code, body = do(t, srv.URL, "test-token", http.MethodGet, "/api/devices", nil)
	if code != http.StatusOK {
		t.Fatalf("devices: %d %v", code, body)
	}
	devices := body["data"].([]any)
	if len(devices) != 1 {
		t.Fatalf("devices = %v", devices)
	}
	dev := devices[0].(map[string]any)
	if dev["host_name"] != "target" || dev["ip"] != "100.0.0.2" || dev["port_open"] != true {
		t.Fatalf("device = %v", dev)
	}
}

func TestConnectSuccess(t *testing.T) {
	eng, connectIP, connectPW, _ := testEngine(t)
	srv := httptest.NewServer(server.New(eng, "DGameking/taildesk", "1.0.0", "test-token").Handler())
	defer srv.Close()

	code, body := do(t, srv.URL, "test-token", http.MethodPost, "/api/connect", map[string]string{"target": "100.0.0.2"})
	if code != http.StatusOK || body["ok"] != true {
		t.Fatalf("connect: %d %v", code, body)
	}
	data := body["data"].(map[string]any)
	if data["ip"] != "100.0.0.2" || data["pid"] != float64(42) {
		t.Fatalf("connect data = %v", data)
	}
	if *connectIP != "100.0.0.2" {
		t.Fatalf("connect IP = %q", *connectIP)
	}
	if *connectPW != "old" {
		t.Fatalf("connect password = %q", *connectPW)
	}
}

func TestConnectWithoutPassword(t *testing.T) {
	eng, _, _, _ := testEngine(t)
	eng.GetPassword = func() (string, bool, error) { return "", false, nil }
	srv := httptest.NewServer(server.New(eng, "DGameking/taildesk", "1.0.0", "test-token").Handler())
	defer srv.Close()

	code, body := do(t, srv.URL, "test-token", http.MethodPost, "/api/connect", map[string]string{"target": "100.0.0.2"})
	if code != http.StatusBadGateway {
		t.Fatalf("code = %d, want 502", code)
	}
	if body["ok"] != false {
		t.Fatalf("body = %v", body)
	}
}

func TestPasswordSetAndClear(t *testing.T) {
	eng, _, _, setPW := testEngine(t)
	srv := httptest.NewServer(server.New(eng, "DGameking/taildesk", "1.0.0", "test-token").Handler())
	defer srv.Close()

	code, body := do(t, srv.URL, "test-token", http.MethodPost, "/api/password", map[string]string{"password": "new-secret"})
	if code != http.StatusOK || body["ok"] != true {
		t.Fatalf("set: %d %v", code, body)
	}
	if *setPW != "new-secret" {
		t.Fatalf("set password = %q", *setPW)
	}

	code, body = do(t, srv.URL, "test-token", http.MethodDelete, "/api/password", nil)
	if code != http.StatusOK || body["ok"] != true {
		t.Fatalf("clear: %d %v", code, body)
	}
}

func TestAutoConnectOnStart(t *testing.T) {
	eng, connectIP, _, _ := testEngine(t)
	dir := t.TempDir()
	t.Setenv("TAILDESK_CONFIG_DIR", dir)
	if err := config.Save(config.Config{DefaultTarget: "100.0.0.2", AutoConnect: true}); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(server.New(eng, "DGameking/taildesk", "1.0.0", "test-token").Handler())
	defer srv.Close()

	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		if *connectIP == "100.0.0.2" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("auto connect did not run within 6s")
}

func TestSettingsPersists(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TAILDESK_CONFIG_DIR", dir)
	eng, _, _, _ := testEngine(t)
	srv := httptest.NewServer(server.New(eng, "DGameking/taildesk", "1.0.0", "test-token").Handler())
	defer srv.Close()

	code, body := do(t, srv.URL, "test-token", http.MethodPost, "/api/settings", map[string]any{
		"default_target": "100.0.0.2",
		"auto_connect":   false,
	})
	if code != http.StatusOK || body["ok"] != true {
		t.Fatalf("settings: %d %v", code, body)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultTarget != "100.0.0.2" || cfg.AutoConnect {
		t.Fatalf("cfg = %+v", cfg)
	}
	if filepath.Base(dir) == "" {
		t.Fatal("unreachable")
	}
}
