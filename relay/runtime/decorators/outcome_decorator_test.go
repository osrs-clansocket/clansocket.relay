package decorators

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"relay/core/rules"
)

func TestCountedRecordsTheOutcomeOfEachStatus(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		rules.OutcomeOK:         func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) },
		rules.OutcomeNoPlugin:   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusConflict) },
		rules.OutcomeTimedOut:   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusGatewayTimeout) },
		rules.OutcomeThrottled:  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
		rules.OutcomeRefused:    func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) },
		rules.OutcomeBadRequest: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) },
		rules.OutcomeDeclined:   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) },
		rules.OutcomeOutdated:   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUpgradeRequired) },
		rules.OutcomeWithdrawn:  func(http.ResponseWriter, *http.Request) {},
	}
	for want, handler := range cases {
		var got string
		Counted(handler, func(outcome string) { got = outcome }).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil))
		if got != want {
			t.Errorf("the handler for %q recorded %q", want, got)
		}
	}
}
