package readers

import (
	"net/http"
	"testing"
)

func TestAnAddressIsReadAsItsNetwork(t *testing.T) {
	cases := []struct{ remote, forwarded, want string }{
		{"192.0.2.7:4000", "", "192.0.2.7"},
		{"[::ffff:192.0.2.7]:4000", "", "192.0.2.7"},
		{"[2001:db8:1:2::1]:4000", "", "2001:db8:1:2::/64"},
		{"[2001:db8:1:2:ffff::9]:4000", "", "2001:db8:1:2::/64"},
		{"[2001:db8:1:3::1]:4000", "", "2001:db8:1:3::/64"},
		{"127.0.0.1:4000", "2001:db8:1:2::1", "2001:db8:1:2::/64"},
		{"127.0.0.1:4000", "unreadable", "unreadable"},
	}
	for _, each := range cases {
		request := &http.Request{RemoteAddr: each.remote, Header: http.Header{}}
		if each.forwarded != "" {
			request.Header.Set(forwardedForHeader, each.forwarded)
		}
		if got := ClientIP(request, each.forwarded != ""); got != each.want {
			t.Errorf("%s forwarded for %q was read as %q, want %q", each.remote, each.forwarded, got, each.want)
		}
	}
}

func TestAForwardedAddressCountsOnlyBehindTheProxy(t *testing.T) {
	request := &http.Request{RemoteAddr: "192.0.2.7:4000", Header: http.Header{}}
	request.Header.Set(forwardedForHeader, "198.51.100.9")
	if got := ClientIP(request, false); got != "192.0.2.7" {
		t.Fatalf("a caller chose its own address: %q", got)
	}
}
