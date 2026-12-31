package endpoints

import (
	"net/http"
	"net/http/httputil"
	"net/url"

	"relay/core/constants"
	"relay/runtime/readers"
)

func (s *Stats) History(watchdog *url.URL) http.Handler {
	proxy := httputil.NewSingleHostReverseProxy(watchdog)
	proxy.Transport = &http.Transport{ResponseHeaderTimeout: readers.UptimeTimeout}
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) {
		readOnlyHeaders(w)
		w.WriteHeader(http.StatusBadGateway)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.allowed(r) {
			readOnlyHeaders(w)
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		r.Header.Del("Cookie")
		r.Header.Del("Authorization")
		r.Header.Set(constants.HeaderClient, s.client(r))
		proxy.ServeHTTP(w, r)
	})
}
