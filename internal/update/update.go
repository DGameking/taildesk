// Package update checks upstream releases. It intentionally does not install
// anything automatically: TailDesk stays a thin orchestrator and tells the user
// which official client/upgrade path to use.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Info struct {
	Name    string `json:"name"`
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Update  bool   `json:"update"`
	URL     string `json:"url,omitempty"`
	Message string `json:"message,omitempty"`
}

type release struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

type Client struct {
	HTTP *http.Client
	Repo string // e.g. DGameking/taildesk
}

func NewClient(repo string) *Client {
	return &Client{
		HTTP: &http.Client{Timeout: 10 * time.Second},
		Repo: repo,
	}
}

func (c *Client) check(ctx context.Context, name, current, repo string) Info {
	info := Info{Name: name, Current: current}
	if c == nil || c.HTTP == nil {
		info.Message = "未配置 HTTP 客户端"
		return info
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		info.Message = err.Error()
		return info
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "TailDesk")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		info.Message = "无法连接 GitHub: " + err.Error()
		return info
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		info.Message = fmt.Sprintf("GitHub API 返回 %d", resp.StatusCode)
		return info
	}
	var rel release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		info.Message = "解析 GitHub release 失败: " + err.Error()
		return info
	}
	info.Latest = normalizeVersion(rel.TagName)
	info.URL = rel.HTMLURL
	if current == "" || current == "dev" {
		info.Message = "当前版本未知；以最新版为准"
		return info
	}
	info.Update = compareVersions(info.Latest, current) > 0
	if info.Update {
		info.Message = "有新版本"
	} else {
		info.Message = "已是最新（或无法判断）"
	}
	return info
}

// CheckAll checks TailDesk, Tailscale, and RustDesk. It is network I/O; callers
// should cache the result.
func (c *Client) CheckAll(ctx context.Context, taildeskCurrent, tsCurrent, rdCurrent string) ([]Info, error) {
	results := make([]Info, 0, 3)
	results = append(results, c.check(ctx, "TailDesk", taildeskCurrent, c.Repo))
	results = append(results, c.check(ctx, "Tailscale", tsCurrent, "tailscale/tailscale"))
	results = append(results, c.check(ctx, "RustDesk", rdCurrent, "rustdesk/rustdesk"))
	sort.SliceStable(results, func(i, j int) bool { return results[i].Name < results[j].Name })
	return results, nil
}

func normalizeVersion(tag string) string {
	v := strings.TrimSpace(tag)
	v = strings.TrimPrefix(v, "tailscale/")
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	return v
}

var numeric = regexp.MustCompile(`^\d+(?:\.\d+)*(?:[-+].*)?$`)

func compareVersions(a, b string) int {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" || b == "" || a == "dev" || b == "dev" {
		return 0
	}
	// Fast path for simple dotted versions; fall back to lexical for
	// pre-release/build metadata.
	if !numeric.MatchString(a) || !numeric.MatchString(b) {
		if a == b {
			return 0
		}
		return strings.Compare(a, b)
	}
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}
