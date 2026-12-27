// Package tailscale reads the local Tailscale state without requiring a
// daemon-owned API. It deliberately treats the JSON as a disposable snapshot:
// callers must filter self out by IP set, not by hostname alone.
package tailscale

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strings"
)

// Peer is the subset of a Tailscale node's status JSON that TailDesk needs.
type Peer struct {
	ID           string   `json:"ID"`
	HostName     string   `json:"HostName"`
	TailscaleIPs []string `json:"TailscaleIPs"`
	OS           string   `json:"OS"`
	Online       bool     `json:"Online"`
}

// Status is the top-level tailscale status --json shape we depend on.
type Status struct {
	Self *Peer           `json:"Self"`
	Peer map[string]Peer `json:"Peer"`
}

var versionRe = regexp.MustCompile(`(\d+\.\d+\.\d+)`)

// Run runs tailscale with args and returns stdout. It is a var so tests can
// substitute a fake binary without changing package code.
var Run = func(args ...string) ([]byte, error) {
	return exec.Command("tailscale", args...).Output()
}

// Fetch returns the current tailnet status. A nil Self means Tailscale is not
// logged in / not running, which is distinct from an empty tailnet.
func Fetch() (Status, error) {
	out, err := Run("status", "--json")
	if err != nil {
		return Status{}, fmt.Errorf("tailscale status 失败（请确认 Tailscale 已安装、已运行并登录）: %w", err)
	}
	var st Status
	if err := json.Unmarshal(out, &st); err != nil {
		return Status{}, fmt.Errorf("解析 Tailscale JSON 失败: %w", err)
	}
	if st.Self == nil {
		return Status{}, fmt.Errorf("Tailscale 未登录或后端未启动")
	}
	return st, nil
}

func (s Status) SelfIPs() map[string]bool {
	ips := make(map[string]bool, len(s.Self.TailscaleIPs))
	for _, ip := range s.Self.TailscaleIPs {
		ips[ip] = true
	}
	return ips
}

func sameIPSet(a, b []string) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	set := make(map[string]struct{}, len(a))
	for _, ip := range a {
		set[ip] = struct{}{}
	}
	for _, ip := range b {
		if _, ok := set[ip]; !ok {
			return false
		}
	}
	return true
}

// Peers returns every peer except self. Self is filtered by node ID and IP set;
// hostname is only a human-readable field, never the identity check.
func (s Status) Peers() []Peer {
	if s.Self == nil {
		return nil
	}
	selfID := s.Self.ID
	seen := make(map[string]struct{}, len(s.Peer))
	out := make([]Peer, 0, len(s.Peer))

	for _, p := range s.Peer {
		if selfID != "" && p.ID != "" && p.ID == selfID {
			continue
		}
		if sameIPSet(p.TailscaleIPs, s.Self.TailscaleIPs) {
			continue
		}
		key := p.ID + "\x00" + p.HostName + "\x00" + strings.Join(p.TailscaleIPs, ",")
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, p)
	}

	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].HostName) < strings.ToLower(out[j].HostName)
	})
	return out
}

func (s Status) OnlinePeers() []Peer {
	all := s.Peers()
	out := make([]Peer, 0, len(all))
	for _, p := range all {
		if p.Online {
			out = append(out, p)
		}
	}
	return out
}

// Version returns the numeric tailscale client version, e.g. 1.106.7.
func Version() (string, error) {
	out, err := Run("version")
	if err != nil {
		return "", err
	}
	m := versionRe.FindString(string(out))
	if m == "" {
		return strings.TrimSpace(string(out)), nil
	}
	return m, nil
}
