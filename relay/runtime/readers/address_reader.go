package readers

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"relay/core/constants"
)

const forwardedForHeader = "X-Forwarded-For"

func ClientIP(r *http.Request, trustForwarded bool) string {
	if trustForwarded {
		first, _, _ := strings.Cut(r.Header.Get(forwardedForHeader), ",")
		if first = strings.TrimSpace(first); first != "" {
			return network(first)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return network(host)
}

func network(address string) string {
	parsed, err := netip.ParseAddr(address)
	if err != nil {
		return address
	}
	parsed = parsed.Unmap().WithZone("")
	if parsed.Is4() {
		return parsed.String()
	}
	prefix, err := parsed.Prefix(constants.NetworkBits)
	if err != nil {
		return address
	}
	return prefix.String()
}
