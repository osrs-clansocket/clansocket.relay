package counters

import "net/http"

const (
	OutcomeOK         = "ok"
	OutcomeNoPlugin   = "no_plugin_online"
	OutcomeTimedOut   = "timed_out"
	OutcomeThrottled  = "throttled"
	OutcomeRefused    = "unauthorized"
	OutcomeBadRequest = "bad_request"
	OutcomeWithdrawn  = "withdrawn"
	OutcomeDeclined   = "declined"
	OutcomeOutdated   = "plugin_outdated"
)

func OutcomeOf(status int) string {
	switch status {
	case http.StatusOK:
		return OutcomeOK
	case http.StatusConflict:
		return OutcomeNoPlugin
	case http.StatusGatewayTimeout:
		return OutcomeTimedOut
	case http.StatusTooManyRequests:
		return OutcomeThrottled
	case http.StatusUnauthorized:
		return OutcomeRefused
	case http.StatusBadRequest:
		return OutcomeBadRequest
	case http.StatusForbidden:
		return OutcomeDeclined
	case http.StatusUpgradeRequired:
		return OutcomeOutdated
	default:
		return OutcomeWithdrawn
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func Counted(next http.Handler, record func(outcome string)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		record(OutcomeOf(rec.status))
	})
}
