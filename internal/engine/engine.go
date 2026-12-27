// Package engine wires the Tailscale and RustDesk adapters together and is the
// single place the CLI and local web UI use. Function fields keep it testable
// without a real tailnet or desktop session.
package engine

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/DGameking/taildesk/internal/config"
	"github.com/DGameking/taildesk/internal/rustdesk"
	"github.com/DGameking/taildesk/internal/secret"
	"github.com/DGameking/taildesk/internal/tailscale"
)

type Engine struct {
	TS            func() (tailscale.Status, error)
	TSVersion     func() (string, error)
	Bin           func() (string, error)
	Version       func() string
	GetPassword   func() (string, bool, error)
	SetPassword   func(string) error
	ClearPassword func() error
	Connect       func(ip, password string) (rustdesk.Result, error)
	DialPort      func(ip string, timeout time.Duration) bool
}

func DefaultEngine() *Engine {
	st := secret.New()
	return &Engine{
		TS:            tailscale.Fetch,
		TSVersion:     tailscale.Version,
		Bin:           rustdesk.Bin,
		Version:       rustdesk.Version,
		GetPassword:   st.Get,
		SetPassword:   st.Set,
		ClearPassword: st.Clear,
		Connect:       rustdesk.Connect,
		DialPort:      rustdesk.PortOpen,
	}
}

type TailscaleStatus struct {
	Running  bool   `json:"running"`
	LoggedIn bool   `json:"logged_in"`
	Self     string `json:"self,omitempty"`
	SelfIP   string `json:"self_ip,omitempty"`
	Online   int    `json:"online"`
	Offline  int    `json:"offline"`
	Version  string `json:"version,omitempty"`
	Error    string `json:"error,omitempty"`
}

type RustDeskStatus struct {
	Installed  bool   `json:"installed"`
	Binary     string `json:"binary,omitempty"`
	Version    string `json:"version,omitempty"`
	DirectPort string `json:"direct_port"`
}

type ConfigStatus struct {
	DefaultTarget string `json:"default_target"`
	AutoConnect   bool   `json:"auto_connect"`
	PasswordSet   bool   `json:"password_set"`
}

type Status struct {
	Tailscale TailscaleStatus `json:"tailscale"`
	RustDesk  RustDeskStatus  `json:"rustdesk"`
	Config    ConfigStatus    `json:"config"`
}

type Device struct {
	HostName string `json:"host_name"`
	IP       string `json:"ip"`
	OS       string `json:"os"`
	Online   bool   `json:"online"`
	PortOpen bool   `json:"port_open"`
}

type ConnectResult struct {
	Target  string `json:"target"`
	IP      string `json:"ip"`
	PID     int    `json:"pid,omitempty"`
	Message string `json:"message"`
}

type Check struct {
	Name    string `json:"name"`
	Status  string `json:"status"` // ok | warn | fail
	Message string `json:"message"`
}

func (e *Engine) Status() (Status, error) {
	st := Status{RustDesk: RustDeskStatus{DirectPort: rustdesk.DirectPort()}}

	ts, err := e.TS()
	if err != nil {
		st.Tailscale = TailscaleStatus{Running: false, LoggedIn: false, Error: err.Error()}
	} else {
		online := 0
		for _, p := range ts.Peers() {
			if p.Online {
				online++
			}
		}
		st.Tailscale = TailscaleStatus{
			Running:  true,
			LoggedIn: true,
			Self:     ts.Self.HostName,
			SelfIP:   firstIP(ts.Self.TailscaleIPs),
			Online:   online,
			Offline:  len(ts.Peers()) - online,
		}
		if v, err := e.TSVersion(); err == nil {
			st.Tailscale.Version = v
		}
	}

	if bin, err := e.Bin(); err == nil {
		st.RustDesk.Installed = true
		st.RustDesk.Binary = bin
		st.RustDesk.Version = e.Version()
	}

	cfg, err := config.Load()
	if err == nil {
		st.Config.DefaultTarget = cfg.DefaultTarget
		st.Config.AutoConnect = cfg.AutoConnect
	}
	if _, ok, err := e.GetPassword(); err == nil && ok {
		st.Config.PasswordSet = true
	}
	return st, nil
}

func (e *Engine) Devices() ([]Device, error) {
	ts, err := e.TS()
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(ts.Peers()))
	for _, p := range ts.Peers() {
		ip := firstIP(p.TailscaleIPs)
		open := false
		if p.Online && ip != "" {
			open = e.DialPort(ip, 700*time.Millisecond)
		}
		out = append(out, Device{
			HostName: p.HostName,
			IP:       ip,
			OS:       p.OS,
			Online:   p.Online,
			PortOpen: open,
		})
	}
	sort.Slice(out, func(i, j int) bool { return !out[i].Online && out[j].Online })
	return out, nil
}

func (e *Engine) resolve(target string) (tailscale.Peer, error) {
	ts, err := e.TS()
	if err != nil {
		return tailscale.Peer{}, err
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return tailscale.Peer{}, fmt.Errorf("未设置目标设备")
	}
	var matches []tailscale.Peer
	for _, p := range ts.Peers() {
		for _, ip := range p.TailscaleIPs {
			if ip == target {
				matches = append(matches, p)
				break
			}
		}
		if strings.EqualFold(p.HostName, target) {
			matches = append(matches, p)
		}
	}
	if len(matches) == 0 {
		return tailscale.Peer{}, fmt.Errorf("在 Tailscale 中找不到设备: %s", target)
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].Online && !matches[j].Online })
	return matches[0], nil
}

func (e *Engine) ConnectTarget(target string) (ConnectResult, error) {
	p, err := e.resolve(target)
	if err != nil {
		return ConnectResult{}, err
	}
	ip := firstIP(p.TailscaleIPs)
	if ip == "" {
		return ConnectResult{}, fmt.Errorf("设备 %s 没有 Tailscale IP", p.HostName)
	}
	if !p.Online {
		return ConnectResult{}, fmt.Errorf("设备 %s 离线", p.HostName)
	}
	pw, ok, err := e.GetPassword()
	if err != nil {
		return ConnectResult{}, fmt.Errorf("读取密码失败: %w", err)
	}
	if !ok || pw == "" {
		return ConnectResult{}, fmt.Errorf("未设置 RustDesk 密码：先运行 'taildesk password' 或在 UI 中设置")
	}
	if !e.DialPort(ip, 1500*time.Millisecond) {
		return ConnectResult{}, fmt.Errorf("目标 %s 的 TCP 21118 不通：检查 RustDesk Direct IP 是否开启、防火墙/ACL，以及 Tailscale 是否在线", p.HostName)
	}
	res, err := e.Connect(ip, pw)
	if err != nil {
		return ConnectResult{}, fmt.Errorf("连接 %s 失败: %w", p.HostName, err)
	}
	return ConnectResult{
		Target:  p.HostName,
		IP:      ip,
		PID:     res.PID,
		Message: fmt.Sprintf("已启动 RustDesk 连接到 %s (%s)", p.HostName, ip),
	}, nil
}

func (e *Engine) Auto() (ConnectResult, error) {
	cfg, err := config.Load()
	if err != nil {
		return ConnectResult{}, err
	}
	if strings.TrimSpace(cfg.DefaultTarget) == "" {
		return ConnectResult{}, fmt.Errorf("未设置默认目标：运行 'taildesk set <主机名|IP> true' 或在 UI 中设置")
	}
	return e.ConnectTarget(cfg.DefaultTarget)
}

func (e *Engine) Doctor() ([]Check, error) {
	checks := make([]Check, 0, 8)

	add := func(name, status, msg string) {
		checks = append(checks, Check{Name: name, Status: status, Message: msg})
	}

	if _, err := e.TS(); err != nil {
		add("Tailscale", "fail", err.Error())
	} else {
		add("Tailscale", "ok", "已运行并已登录")
	}

	if _, err := e.Bin(); err != nil {
		add("RustDesk", "fail", err.Error())
	} else {
		add("RustDesk", "ok", "已找到客户端")
	}

	if _, ok, err := e.GetPassword(); err != nil || !ok {
		add("RustDesk 密码", "warn", "未设置；自动连接会失败。运行 'taildesk password'")
	} else {
		add("RustDesk 密码", "ok", "已设置（值不显示）")
	}

	cfg, cfgErr := config.Load()
	if cfgErr != nil {
		add("配置", "warn", cfgErr.Error())
	} else if strings.TrimSpace(cfg.DefaultTarget) == "" {
		add("默认目标", "warn", "未设置；可手动连接，也可设置一个自动连接目标")
	} else {
		p, err := e.resolve(cfg.DefaultTarget)
		if err != nil {
			add("默认目标", "fail", err.Error())
		} else {
			ip := firstIP(p.TailscaleIPs)
			ok := p.Online && e.DialPort(ip, 1500*time.Millisecond)
			if ok {
				add("默认目标", "ok", fmt.Sprintf("%s (%s) 在线且 21118 开放", p.HostName, ip))
			} else {
				add("默认目标", "warn", fmt.Sprintf("%s (%s) 不在线或 21118 关闭", p.HostName, ip))
			}
		}
	}

	add("自动连接", "ok", map[bool]string{true: "已开启（只对默认目标）", false: "已关闭"}[cfg.AutoConnect])
	add("版本契约", "ok", "tailscale status --json + rustdesk --connect <ip> --password <pw> + TCP 21118")
	return checks, nil
}

func firstIP(ips []string) string {
	for _, ip := range ips {
		if ip != "" {
			return ip
		}
	}
	return ""
}
