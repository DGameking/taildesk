package update

import "testing"

func TestNormalizeVersion(t *testing.T) {
	cases := map[string]string{
		"v1.2.3":             "1.2.3",
		"tailscale/v1.106.7": "1.106.7",
		"1.5.5":              "1.5.5",
	}
	for in, want := range cases {
		if got := normalizeVersion(in); got != want {
			t.Errorf("normalizeVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.106.7", "1.9.0", 1},
		{"1.9.0", "1.106.7", -1},
		{"1.2.3", "1.2.3", 0},
		{"dev", "1.2.3", 0},
		{"", "1.2.3", 0},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
