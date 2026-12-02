package counters

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCountedRecordsTheOutcomeOfEachStatus(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		OutcomeOK:         func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) },
		OutcomeNoPlugin:   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusConflict) },
		OutcomeTimedOut:   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusGatewayTimeout) },
		OutcomeThrottled:  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
		OutcomeRefused:    func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) },
		OutcomeBadRequest: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) },
		OutcomeDeclined:   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) },
		OutcomeOutdated:   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUpgradeRequired) },
		OutcomeWithdrawn:  func(http.ResponseWriter, *http.Request) {},
	}
	for want, handler := range cases {
		var got string
		Counted(handler, func(outcome string) { got = outcome }).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil))
		if got != want {
			t.Errorf("the handler for %q recorded %q", want, got)
		}
	}
}
