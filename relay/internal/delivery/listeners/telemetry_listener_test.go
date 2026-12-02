package listeners

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"clansocket-go-app/internal/delivery/registries"
	identitystores "clansocket-go-app/internal/identity/stores"
	"clansocket-go-app/internal/ingest/constants"
	ingeststores "clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/types"
)

const (
	dataClan   = "clan-1"
	dataMember = "h-1"
)

type dataFixture struct {
	t        *testing.T
	url      string
	grant    string
	priv     ed25519.PrivateKey
	sessions *ingeststores.Sessions
	registry *registries.DataRequests
}

type dataResult struct {
	status int
	body   map[string]json.RawMessage
}

func newDataFixture(t *testing.T, wait time.Duration) *dataFixture {
	t.Helper()
	authority := testAuthority(t)
	consumerKey, priv := testConsumer(t)
	f := &dataFixture{t: t, grant: grantFor(authority, consumerKey, dataClan), priv: priv, sessions: ingeststores.NewSessions(), registry: registries.NewDataRequests(1 << 10)}
	mux := http.NewServeMux()
	mux.Handle("POST /v1/clans/{clanId}/data-requests", NewDataRequests(DataRequestConfig{Wait: wait}, authority, identitystores.NewRevocations(), f.sessions, f.registry, testLimiter()))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *dataFixture) member(version string) *ingeststores.Session {
	sess := &ingeststores.Session{ID: "plugin-" + version, Out: make(chan types.Frame, 8)}
	sess.SetClan(dataClan, true)
	sess.SetAccount(dataMember, "Bane")
	sess.SetPluginVersion(version)
	f.sessions.Open(sess)
	return sess
}

func (f *dataFixture) post(ctx context.Context, body string) dataResult {
	f.t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.url+"/v1/clans/"+dataClan+"/data-requests", strings.NewReader(body))
	if err != nil {
		f.t.Fatalf("could not build the request: %v", err)
	}
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	req.Header.Set(constants.HeaderGrant, f.grant)
	req.Header.Set(constants.HeaderTimestamp, ts)
	req.Header.Set(constants.HeaderSignature, base64.RawURLEncoding.EncodeToString(ed25519.Sign(f.priv, []byte(ts+"\n"+body))))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return dataResult{}
	}
	defer func() { _ = resp.Body.Close() }()
	out := dataResult{status: resp.StatusCode}
	_ = json.NewDecoder(resp.Body).Decode(&out.body)
	return out
}

func (f *dataFixture) postAsync(ctx context.Context, body string) <-chan dataResult {
	done := make(chan dataResult, 1)
	go func() { done <- f.post(ctx, body) }()
	return done
}

func askFor(mode string, seconds int, switches ...string) string {
	body, _ := json.Marshal(map[string]any{"accountHash": dataMember, "requestingName": "OSRS Clans", "requester": "Clan owner", "switches": switches, "mode": mode, "seconds": seconds})
	return string(body)
}

func promptOf(t *testing.T, sess *ingeststores.Session) int64 {
	t.Helper()
	select {
	case f := <-sess.Out:
		if f.Type != constants.TypeDataRequest {
			t.Fatalf("the plugin received %q, want a data request", f.Type)
		}
		var id int64
		if err := json.Unmarshal(f.Field(constants.FieldRequestID), &id); err != nil {
			t.Fatalf("the data request carries no request id: %v", err)
		}
		return id
	case <-time.After(2 * time.Second):
		t.Fatal("no data request reached the plugin")
	}
	return 0
}

func reasonOf(r dataResult) string {
	var reason string
	_ = json.Unmarshal(r.body["reason"], &reason)
	return reason
}

func TestConfirmedSnapshotAnswersWithItems(t *testing.T) {
	f := newDataFixture(t, 2*time.Second)
	sess := f.member(constants.DataRequestPluginVersion)
	done := f.postAsync(context.Background(), askFor(constants.ModeSnapshot, 5, "streamSkillsSnapshot", "streamBank"))

	id := promptOf(t, sess)
	f.registry.Respond(id, dataClan, dataMember, constants.ActionConfirm)
	f.registry.Collect(id, dataClan, dataMember, "streamSkillsSnapshot", json.RawMessage(`{"type":"stats","skills":[]}`))
	f.registry.Collect(id, dataClan, dataMember, "streamSkillsSnapshot", json.RawMessage(`{"type":"stats","skills":[1]}`))
	f.registry.Collect(id, dataClan, dataMember, "streamBank", json.RawMessage(`{"type":"bank_open","items":[]}`))

	got := <-done
	var answer registries.DataAnswer
	if err := json.Unmarshal(got.body["data"], &answer); got.status != http.StatusOK || err != nil {
		t.Fatalf("the request answered %d %v, want 200 with data", got.status, err)
	}
	if len(answer.Items) != 2 || answer.Items[0].Event != "stats" || len(answer.Missing) != 0 || len(answer.Sent) != 2 {
		t.Fatalf("the snapshot answered %+v, want the first item of each switch", answer)
	}
	if end := <-sess.Out; end.Type != constants.TypeDataRequestCancelled {
		t.Fatalf("the plugin received %q after the answer, want the end of the request", end.Type)
	}
}

func TestWindowStopAnswersWithItemsSoFar(t *testing.T) {
	f := newDataFixture(t, 2*time.Second)
	sess := f.member(constants.DataRequestPluginVersion)
	done := f.postAsync(context.Background(), askFor(constants.ModeWindow, 60, "streamXpGains", "streamLoot"))

	id := promptOf(t, sess)
	f.registry.Respond(id, dataClan, dataMember, constants.ActionConfirm)
	f.registry.Collect(id, dataClan, dataMember, "streamXpGains", json.RawMessage(`{"type":"xp_gained","delta":1}`))
	f.registry.Collect(id, dataClan, dataMember, "streamXpGains", json.RawMessage(`{"type":"xp_gained","delta":2}`))
	f.registry.Respond(id, dataClan, dataMember, constants.ActionStop)

	got := <-done
	var answer registries.DataAnswer
	_ = json.Unmarshal(got.body["data"], &answer)
	if got.status != http.StatusOK || len(answer.Items) != 2 || len(answer.Missing) != 1 || answer.Missing[0] != "streamLoot" {
		t.Fatalf("a stopped window answered %d %+v, want both events and streamLoot missing", got.status, answer)
	}
}

func TestRejectedOrUnansweredPromptIsDeclined(t *testing.T) {
	for name, answer := range map[string]func(f *dataFixture, id int64){
		"rejected":   func(f *dataFixture, id int64) { f.registry.Respond(id, dataClan, dataMember, constants.ActionReject) },
		"unanswered": func(*dataFixture, int64) {},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDataFixture(t, 200*time.Millisecond)
			sess := f.member(constants.DataRequestPluginVersion)
			done := f.postAsync(context.Background(), askFor(constants.ModeSnapshot, 5, "streamBank"))
			answer(f, promptOf(t, sess))
			if got := <-done; got.status != http.StatusForbidden || reasonOf(got) != constants.ReasonDeclined {
				t.Fatalf("the request answered %d %q, want 403 declined", got.status, reasonOf(got))
			}
		})
	}
}

func TestMemberWithoutPluginIsNotConnected(t *testing.T) {
	f := newDataFixture(t, time.Second)
	if got := f.post(context.Background(), askFor(constants.ModeSnapshot, 5, "streamBank")); got.status != http.StatusConflict || reasonOf(got) != constants.ReasonNotConnected {
		t.Fatalf("a request to an offline member answered %d %q, want 409 not_connected", got.status, reasonOf(got))
	}
}

func TestLogoutBeforeAnyItemIsNotConnected(t *testing.T) {
	f := newDataFixture(t, 2*time.Second)
	sess := f.member(constants.DataRequestPluginVersion)
	done := f.postAsync(context.Background(), askFor(constants.ModeWindow, 60, "streamBank"))

	id := promptOf(t, sess)
	f.registry.Respond(id, dataClan, dataMember, constants.ActionConfirm)
	f.registry.Gone(dataMember)

	if got := <-done; got.status != http.StatusConflict || reasonOf(got) != constants.ReasonNotConnected {
		t.Fatalf("a logout before any item answered %d %q, want 409 not_connected", got.status, reasonOf(got))
	}
}

func TestOlderPluginIsUpgradeRequired(t *testing.T) {
	f := newDataFixture(t, time.Second)
	f.member("1.0.0")
	if got := f.post(context.Background(), askFor(constants.ModeSnapshot, 5, "streamBank")); got.status != http.StatusUpgradeRequired {
		t.Fatalf("a request to an older plugin answered %d, want 426", got.status)
	}
}

func TestMalformedDataRequestIsRefused(t *testing.T) {
	f := newDataFixture(t, time.Second)
	f.member(constants.DataRequestPluginVersion)
	for name, body := range map[string]string{
		"no switch":       askFor(constants.ModeSnapshot, 5),
		"unknown switch":  askFor(constants.ModeSnapshot, 5, "streamEverything"),
		"repeated switch": askFor(constants.ModeSnapshot, 5, "streamBank", "streamBank"),
		"unknown mode":    askFor("forever", 5, "streamBank"),
		"zero seconds":    askFor(constants.ModeWindow, 0, "streamBank"),
		"over 300":        askFor(constants.ModeWindow, 301, "streamBank"),
		"no member":       `{"switches":["streamBank"],"mode":"snapshot","seconds":5}`,
	} {
		if got := f.post(context.Background(), body); got.status != http.StatusBadRequest {
			t.Errorf("a request with %s answered %d, want 400", name, got.status)
		}
	}
}

func TestSecondOpenRequestForAMemberIsThrottled(t *testing.T) {
	f := newDataFixture(t, 2*time.Second)
	sess := f.member(constants.DataRequestPluginVersion)
	first := f.postAsync(context.Background(), askFor(constants.ModeSnapshot, 5, "streamBank"))
	id := promptOf(t, sess)

	if got := f.post(context.Background(), askFor(constants.ModeSnapshot, 5, "streamBank")); got.status != http.StatusTooManyRequests {
		t.Fatalf("a second open request answered %d, want 429", got.status)
	}
	f.registry.Respond(id, dataClan, dataMember, constants.ActionReject)
	<-first
}

func TestClosedRequestCancelsThePrompt(t *testing.T) {
	f := newDataFixture(t, 2*time.Second)
	sess := f.member(constants.DataRequestPluginVersion)
	ctx, cancel := context.WithCancel(context.Background())
	done := f.postAsync(ctx, askFor(constants.ModeSnapshot, 5, "streamBank"))
	promptOf(t, sess)
	cancel()
	<-done

	select {
	case end := <-sess.Out:
		if end.Type != constants.TypeDataRequestCancelled {
			t.Fatalf("the plugin received %q after the close, want the end of the request", end.Type)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a closed request did not cancel the prompt")
	}
}
