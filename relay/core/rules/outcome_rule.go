package rules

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
