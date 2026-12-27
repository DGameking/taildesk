package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/DGameking/taildesk/internal/config"
	"github.com/DGameking/taildesk/internal/engine"
	"github.com/DGameking/taildesk/internal/server"
	"github.com/DGameking/taildesk/internal/update"
	"github.com/DGameking/taildesk/internal/version"
)

const usage = `TailDesk — Tailscale + RustDesk connector

Usage:
  taildesk status [--json]
  taildesk list [--json]
  taildesk connect <ip-or-host>
  taildesk password [--set|--clear]
  taildesk set <ip-or-host> <on|off>
  taildesk auto
  taildesk doctor
  taildesk updates
  taildesk ui [--addr 127.0.0.1:7777]
  taildesk serve [--addr 127.0.0.1:7777]
  taildesk version

The local web UI is served from "ui" / "serve". It only listens on loopback.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		return
	}
	command := os.Args[1]
	args := os.Args[2:]

	var err error
	switch command {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return
	case "version", "--version", "-v":
		fmt.Printf("taildesk %s\nGo %s\nOS %s/%s\n", version.Version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
		return
	case "status":
		err = runStatus(args)
	case "list":
		err = runList(args)
	case "connect":
		err = runConnect(args)
	case "password":
		err = runPassword(args)
	case "set":
		err = runSet(args)
	case "auto":
		err = runAuto(args)
	case "doctor":
		err = runDoctor(args)
	case "updates":
		err = runUpdates(args)
	case "ui":
		err = runServer(args, true)
	case "serve":
		err = runServer(args, false)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n%s", command, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "taildesk: %v\n", err)
		os.Exit(1)
	}
}

func newEngine() *engine.Engine { return engine.DefaultEngine() }

func runStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	jsonOut := fs.Bool("json", false, "JSON output")
	fs.Parse(args)

	st, err := newEngine().Status()
	if err != nil {
		return err
	}
	if *jsonOut {
		return json.NewEncoder(os.Stdout).Encode(st)
	}
	ts := st.Tailscale
	state := "未运行"
	if ts.Running {
		state = "已运行/未登录"
		if ts.LoggedIn {
			state = "已运行/已登录"
		}
	}
	fmt.Printf("Tailscale: %s (%s)\n", state, ts.Version)
	fmt.Printf("  self: %s (%s)\n", ts.Self, ts.SelfIP)
	fmt.Printf("  online/offline: %d/%d\n", ts.Online, ts.Offline)
	rd := st.RustDesk
	if rd.Installed {
		fmt.Printf("RustDesk: 已安装 (%s), direct port %s\n", rd.Version, rd.DirectPort)
	} else {
		fmt.Printf("RustDesk: 未安装 (direct port %s)\n", rd.DirectPort)
	}
	fmt.Printf("Password: %s\n", map[bool]string{true: "已设置", false: "未设置"}[st.Config.PasswordSet])
	fmt.Printf("Default target: %s\n", map[string]string{"": "未设置"}[st.Config.DefaultTarget])
	fmt.Printf("Auto connect: %s\n", map[bool]string{true: "已开启", false: "已关闭"}[st.Config.AutoConnect])
	return nil
}

func runList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	jsonOut := fs.Bool("json", false, "JSON output")
	fs.Parse(args)

	devices, err := newEngine().Devices()
	if err != nil {
		return err
	}
	if *jsonOut {
		return json.NewEncoder(os.Stdout).Encode(devices)
	}

	sort.SliceStable(devices, func(i, j int) bool {
		if devices[i].Online != devices[j].Online {
			return devices[i].Online
		}
		return strings.ToLower(devices[i].HostName) < strings.ToLower(devices[j].HostName)
	})
	fmt.Printf("%-28s %-16s %-10s %-8s %s\n", "HOST", "TAILSCALE IP", "OS", "STATE", "21118")
	for _, d := range devices {
		state := "offline"
		if d.Online {
			state = "online"
		}
		port := "closed"
		if d.PortOpen {
			port = "open"
		}
		fmt.Printf("%-28s %-16s %-10s %-8s %s\n", truncate(d.HostName, 28), d.IP, d.OS, state, port)
	}
	return nil
}

func runConnect(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: taildesk connect <ip-or-host>")
	}
	res, err := newEngine().ConnectTarget(args[0])
	if err != nil {
		return err
	}
	fmt.Println(res.Message)
	return nil
}

func runPassword(args []string) error {
	fs := flag.NewFlagSet("password", flag.ExitOnError)
	set := fs.Bool("set", false, "set a password")
	clear := fs.Bool("clear", false, "clear the password")
	fs.Parse(args)

	st := newEngine()
	if *clear {
		if err := st.ClearPassword(); err != nil {
			return err
		}
		fmt.Println("RustDesk 密码已清除")
		return nil
	}
	if !*set {
		fmt.Print("RustDesk 永久密码（输入会回显；推荐用 UI/钥匙串）: ")
	} else {
		fmt.Print("RustDesk 永久密码: ")
	}
	pw, err := readLine()
	if err != nil {
		return err
	}
	if strings.TrimSpace(pw) == "" {
		return fmt.Errorf("密码不能为空")
	}
	if err := st.SetPassword(pw); err != nil {
		return err
	}
	fmt.Println("\n已保存")
	return nil
}

func runSet(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: taildesk set <ip-or-host> <on|off>")
	}
	target := strings.TrimSpace(args[0])
	if target == "" {
		return fmt.Errorf("目标不能为空")
	}
	auto := strings.EqualFold(args[1], "on")
	if !auto && !strings.EqualFold(args[1], "off") {
		return fmt.Errorf("开关必须是 on 或 off")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.DefaultTarget = target
	cfg.AutoConnect = auto
	if err := config.Save(cfg); err != nil {
		return err
	}
	fmt.Printf("已设置默认目标: %s (auto: %s)\n", target, map[bool]string{true: "on", false: "off"}[auto])
	return nil
}

func runAuto(args []string) error {
	res, err := newEngine().Auto()
	if err != nil {
		return err
	}
	fmt.Println(res.Message)
	return nil
}

func runDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	fs.Parse(args)
	checks, err := newEngine().Doctor()
	if err != nil {
		return err
	}
	failed := false
	for _, c := range checks {
		fmt.Printf("[%s] %-18s %s\n", strings.ToUpper(c.Status), c.Name, c.Message)
		if c.Status == "fail" {
			failed = true
		}
	}
	if failed {
		return fmt.Errorf("存在失败的检查")
	}
	return nil
}

func runUpdates(args []string) error {
	fs := flag.NewFlagSet("updates", flag.ExitOnError)
	fs.Parse(args)

	st, err := newEngine().Status()
	if err != nil {
		return err
	}
	client := update.NewClient(repoFromEnv())
	infos, err := client.CheckAll(context.Background(), version.Version, st.Tailscale.Version, st.RustDesk.Version)
	if err != nil {
		return err
	}
	for _, info := range infos {
		fmt.Printf("%-12s current=%-12s latest=%-12s %s", info.Name, info.Current, info.Latest, info.Message)
		if info.URL != "" {
			fmt.Printf(" (%s)", info.URL)
		}
		fmt.Println()
	}
	return nil
}

func runServer(args []string, openBrowser bool) error {
	fs := flag.NewFlagSet("server", flag.ExitOnError)
	addr := fs.String("addr", "", "listen address (loopback only)")
	fs.Parse(args)

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	listenAddr, err := resolveLoopbackAddr(*addr, cfg.Port)
	if err != nil {
		return err
	}

	token, err := randomToken()
	if err != nil {
		return err
	}
	srv := server.New(newEngine(), repoFromEnv(), version.Version, token)
	handler := srv.Handler()

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("监听 %s 失败: %w (尝试 --addr 127.0.0.1:0 查看实际端口)", listenAddr, err)
	}
	actual := ln.Addr().String()

	httpServer := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	fmt.Printf("TailDesk 已启动: http://%s\n", actual)
	fmt.Println("本地仅此地址可访问；按 Ctrl+C 退出。")
	if openBrowser {
		_ = openBrowserURL("http://" + actual)
	}

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	}
}

func resolveLoopbackAddr(flagAddr string, port int) (string, error) {
	if flagAddr == "" {
		if port == 0 {
			port = 7777
		}
		return fmt.Sprintf("127.0.0.1:%d", port), nil
	}
	host, p, err := net.SplitHostPort(flagAddr)
	if err != nil {
		// Allow a bare port as well.
		if _, err := strconv.Atoi(flagAddr); err == nil {
			return fmt.Sprintf("127.0.0.1:%s", flagAddr), nil
		}
		return "", fmt.Errorf("地址格式无效: %s", flagAddr)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	if host != "127.0.0.1" && host != "::1" && host != "localhost" {
		return "", fmt.Errorf("TailDesk 只允许监听回环地址，不能绑定 %s", host)
	}
	if p == "" {
		p = "7777"
	}
	return net.JoinHostPort(host, p), nil
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func repoFromEnv() string {
	if v := strings.TrimSpace(os.Getenv("TAILDESK_REPO")); v != "" {
		return v
	}
	return "DGameking/taildesk"
}

func openBrowserURL(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

func readLine() (string, error) {
	r := bufio.NewReader(os.Stdin)
	line, err := r.ReadString('\n')
	if err != nil && err.Error() != "EOF" {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
