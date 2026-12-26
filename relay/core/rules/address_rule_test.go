package rules

import "testing"

func TestAnAddressCountsByItsNetworkAndItsWiderOne(t *testing.T) {
	cases := []struct{ address, near, wide string }{
		{"192.0.2.7", "192.0.2.7", "192.0.2.0/24"},
		{"::ffff:192.0.2.7", "192.0.2.7", "192.0.2.0/24"},
		{"2001:db8:1:2::1", "2001:db8:1:2::/64", "2001:db8:1::/48"},
		{"2001:db8:1:2::/64", "2001:db8:1:2::/64", "2001:db8:1::/48"},
		{"2001:db8:1:ffff::9", "2001:db8:1:ffff::/64", "2001:db8:1::/48"},
		{"unreadable", "unreadable", "unreadable"},
	}
	for _, each := range cases {
		if got := Network(each.address); got != each.near {
			t.Errorf("%s counts as %q, want %q", each.address, got, each.near)
		}
		if got := WideNetwork(each.address); got != each.wide {
			t.Errorf("%s counts widely as %q, want %q", each.address, got, each.wide)
		}
	}
}
