package decorators

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"relay/core/rules"
)

func TestHeldAnswersWhereNoRequestIsLetIn(t *testing.T) {
	served, left := 0, 0
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served++ })
	for wanted, isLetIn := range map[int]bool{http.StatusOK: true, http.StatusServiceUnavailable: false} {
		answer := httptest.NewRecorder()
		enter := func() (func(), bool) { return func() { left++ }, isLetIn }
		Held(next, enter).ServeHTTP(answer, httptest.NewRequest(http.MethodPost, "/", nil))
		if answer.Code != wanted {
			t.Errorf("the answer is %d, want %d", answer.Code, wanted)
		}
	}
	if served != 1 || left != 1 {
		t.Errorf("%d requests were served and %d left", served, left)
	}
}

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
