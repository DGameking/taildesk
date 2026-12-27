package tailscale

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPeersExcludesSelfByIDAndIPs(t *testing.T) {
	st := Status{
		Self: &Peer{ID: "self", HostName: "self", TailscaleIPs: []string{"100.0.0.1"}, Online: true},
		Peer: map[string]Peer{
			"self": {ID: "self", HostName: "self", TailscaleIPs: []string{"100.0.0.1"}, Online: true},
			// Same IP set as self but different ID: must still be filtered.
			"same-ip": {ID: "same-ip", HostName: "same-ip", TailscaleIPs: []string{"100.0.0.1"}, Online: true},
			"target":  {ID: "target", HostName: "target", TailscaleIPs: []string{"100.0.0.2"}, Online: true},
			"offline": {ID: "offline", HostName: "offline", TailscaleIPs: []string{"100.0.0.3"}, Online: false},
		},
	}

	got := st.Peers()
	if len(got) != 2 {
		t.Fatalf("Peers() length = %d, want 2: %+v", len(got), got)
	}
	names := map[string]bool{}
	for _, p := range got {
		names[p.HostName] = true
	}
	if !names["target"] || !names["offline"] {
		t.Fatalf("expected target/offline, got %v", names)
	}
	if names["same-ip"] || names["self"] {
		t.Fatalf("self/same-ip leaked: %v", names)
	}
}

func TestFetchUsesInjectedRunner(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "status.json")
	payload := `{"Self":{"ID":"self1","HostName":"mac","TailscaleIPs":["100.1.0.1"],"OS":"macOS","Online":true},"Peer":{"p1":{"ID":"p1","HostName":"laptop","TailscaleIPs":["100.1.0.2"],"OS":"Linux","Online":true}}}`
	if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	old := Run
	defer func() { Run = old }()
	Run = func(args ...string) ([]byte, error) {
		if len(args) != 2 || args[0] != "status" || args[1] != "--json" {
			t.Fatalf("unexpected args: %v", args)
		}
		return os.ReadFile(path)
	}

	st, err := Fetch()
	if err != nil {
		t.Fatal(err)
	}
	if st.Self.HostName != "mac" || len(st.Peers()) != 1 || st.Peers()[0].HostName != "laptop" {
		t.Fatalf("unexpected status: %+v", st)
	}
	if !reflect.DeepEqual(st.Peers()[0].TailscaleIPs, []string{"100.1.0.2"}) {
		t.Fatalf("unexpected IPs: %v", st.Peers()[0].TailscaleIPs)
	}
}

func TestVersion(t *testing.T) {
	old := Run
	defer func() { Run = old }()
	Run = func(args ...string) ([]byte, error) {
		return []byte("tailscale version 1.106.7-git abc\n"), nil
	}
	v, err := Version()
	if err != nil {
		t.Fatal(err)
	}
	if v != "1.106.7" {
		t.Fatalf("Version() = %q, want 1.106.7", v)
	}
}
