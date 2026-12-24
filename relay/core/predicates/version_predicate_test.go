package predicates

import "testing"

func TestVersionAtLeast(t *testing.T) {
	cases := []struct {
		version string
		want    bool
	}{
		{"1.1.0", true},
		{"1.1.1", true},
		{"1.10.0", true},
		{"2.0.0", true},
		{"1.0.9", false},
		{"0.9.0", false},
		{"1.1.0-dev", true},
		{"", false},
		{"1.1", false},
		{"v1.1.0", false},
	}
	for _, c := range cases {
		if got := VersionAtLeast(c.version, "1.1.0"); got != c.want {
			t.Errorf("VersionAtLeast(%q, 1.1.0) = %v, want %v", c.version, got, c.want)
		}
	}
}
