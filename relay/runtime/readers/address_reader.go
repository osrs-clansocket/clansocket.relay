package readers

import (
	"net"
	"net/http"
	"strings"

	"relay/core/rules"
)

const forwardedForHeader = "X-Forwarded-For"

func ClientIP(r *http.Request, trustForwarded bool) string {
	if trustForwarded {
		first, _, _ := strings.Cut(r.Header.Get(forwardedForHeader), ",")
		if first = strings.TrimSpace(first); first != "" {
			return rules.Network(first)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return rules.Network(host)
}
