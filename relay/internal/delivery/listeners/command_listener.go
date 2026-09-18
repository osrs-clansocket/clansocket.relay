package listeners

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"clansocket-go-app/internal/identity/policies"
	"clansocket-go-app/internal/ingest/constants"
	ingeststores "clansocket-go-app/internal/ingest/stores"
	"clansocket-go-app/internal/ingest/types"
)

const (
	commandMaxSkew  = 30 * time.Second
	commandBodyCap  = 1 << 16
	headerGrant     = "X-ClanSocket-Grant"
	headerTimestamp = "X-ClanSocket-Timestamp"
	headerSignature = "X-ClanSocket-Signature"
)

type Commands struct {
	authority *policies.GrantAuthority
	sessions  *ingeststores.Sessions
}

func NewCommands(authority *policies.GrantAuthority, sessions *ingeststores.Sessions) *Commands {
	return &Commands{authority: authority, sessions: sessions}
}

func (c *Commands) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	clan := types.FoldClan(r.PathValue("clanId"))
	if clan == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	grant, ok := c.authority.Verify(r.Header.Get(headerGrant), time.Now())
	if !ok || grant.ClanName != clan {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	timestamp, err := strconv.ParseInt(r.Header.Get(headerTimestamp), 10, 64)
	if err != nil || !withinSkew(timestamp, time.Now()) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, commandBodyCap))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sig, err := base64.RawURLEncoding.DecodeString(r.Header.Get(headerSignature))
	if err != nil || !policies.VerifyPossession(grant.ConsumerKey, signedRequest(timestamp, body), sig) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var cmd struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	if json.Unmarshal(body, &cmd) != nil || !constants.IsConsumerCommand(cmd.Type) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	delivered := c.sessions.Deliver(clan, types.Frame{Type: cmd.Type, Payload: cmd.Payload})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"delivered": delivered}})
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
	return delta <= commandMaxSkew.Milliseconds()
}
