package listeners

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"clansocket-go-app/internal/identity/policies"
	identitystores "clansocket-go-app/internal/identity/stores"
	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/factories"
	ingeststores "clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/types"
)

const (
	CommandMaxSkew = 30 * time.Second
	CommandBodyCap = 1 << 16
)

type signedGrantRequest struct {
	clan    string
	grantID string
	grant   policies.Grant
	body    []byte
}

func readSignedGrantRequest(authority *policies.GrantAuthority, revocations *identitystores.Revocations, r *http.Request) (signedGrantRequest, int) {
	clan := types.FoldClan(r.PathValue("clanId"))
	if clan == "" {
		return signedGrantRequest{}, http.StatusBadRequest
	}

	now := time.Now()
	token := r.Header.Get(constants.HeaderGrant)
	grantID := policies.GrantID(token)
	grant, ok := authority.Verify(token, now)
	if !ok || grant.ClanName != clan || revocations.Revoked(grantID, now) {
		return signedGrantRequest{}, http.StatusUnauthorized
	}

	timestamp, err := strconv.ParseInt(r.Header.Get(constants.HeaderTimestamp), 10, 64)
	if err != nil || !withinSkew(timestamp, now) {
		return signedGrantRequest{}, http.StatusUnauthorized
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, CommandBodyCap))
	if err != nil {
		return signedGrantRequest{}, http.StatusBadRequest
	}

	sig, err := base64.RawURLEncoding.Strict().DecodeString(r.Header.Get(constants.HeaderSignature))
	if err != nil || !policies.VerifyPossession(grant.ConsumerKey, signedRequest(timestamp, body), sig) {
		return signedGrantRequest{}, http.StatusUnauthorized
	}
	return signedGrantRequest{clan: clan, grantID: grantID, grant: grant, body: body}, http.StatusOK
}

type CommandCounters interface {
	Sent(commandType string, delivered int)
}

type Commands struct {
	authority   *policies.GrantAuthority
	revocations *identitystores.Revocations
	sessions    *ingeststores.Sessions
	counters    CommandCounters
}

func NewCommands(authority *policies.GrantAuthority, revocations *identitystores.Revocations, sessions *ingeststores.Sessions, counters CommandCounters) *Commands {
	return &Commands{authority: authority, revocations: revocations, sessions: sessions, counters: counters}
}

func (c *Commands) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req, status := readSignedGrantRequest(c.authority, c.revocations, r)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}

	var cmd struct {
		Type        string          `json:"type"`
		Payload     json.RawMessage `json:"payload"`
		AccountHash string          `json:"accountHash"`
	}
	if json.Unmarshal(req.body, &cmd) != nil || !constants.IsConsumerCommand(cmd.Type) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	frame, err := factories.ConsumerCommand(cmd.Type, cmd.Payload)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	delivered := 0
	if cmd.AccountHash == "" {
		delivered = c.sessions.Deliver(req.clan, frame)
	} else {
		delivered = c.sessions.DeliverToAccount(req.clan, cmd.AccountHash, frame)
	}
	c.counters.Sent(cmd.Type, delivered)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{constants.FieldDelivered: delivered}})
}

func signedRequest(timestamp int64, body []byte) []byte {
	prefix := strconv.FormatInt(timestamp, 10) + "\n"
	signed := make([]byte, 0, len(prefix)+len(body))
	signed = append(signed, prefix...)
	return append(signed, body...)
}

func withinSkew(timestamp int64, now time.Time) bool {
	delta := now.UnixMilli() - timestamp
	if delta < 0 {
		delta = -delta
	}
	return delta <= CommandMaxSkew.Milliseconds()
}
