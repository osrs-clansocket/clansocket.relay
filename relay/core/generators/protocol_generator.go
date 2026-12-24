package generators

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"relay/core/constants"
	"relay/core/factories"
	"relay/core/policies"
	"relay/core/types"
)

const (
	sampleRequestID  = 1
	sampleExpiresAt  = 2
	samplePreset     = `{"version":1,"values":{}}`
	sampleText       = "text"
	wrappedFieldNote = "the consumer's `payload` object, carried as the frame's `payload`"
)

var EndpointExamples = map[string]types.Example{
	"POST /v1/clans/{clanId}/claim": {Lang: "shell", Text: `curl -sS -X POST https://api.clansocket.com/v1/clans/iron%20foundry/claim \
  -H 'Content-Type: application/json' \
  -d '{"consumerKey":"<your base64url public key>","requestingName":"My Clan Site","requestedRsn":"Zezima"}'

{"data":{"grant":"<grant>","confirmedBy":{"rsn":"Zezima","clanRank":"Owner"},"clanProof":{"roster":{…},"titles":{…}}}}`},
	"POST /v1/verify": {Lang: "shell", Text: `curl -sS -X POST https://api.clansocket.com/v1/verify \
  -H 'Content-Type: application/json' \
  -d '{"requestedRsn":"Zezima","requestingName":"My Clan Site"}'

{"data":{"rsn":"Zezima","accountHash":"4519273648123"}}`},
	"POST /v1/clans/{clanId}/commands": {Lang: "shell", Text: `BODY='{"type":"broadcast","payload":{"message":"Clan event starts in 10 minutes."}}'
TS=$(date +%s%3N)
SIG=$(printf '%s\n%s' "$TS" "$BODY" | openssl pkeyutl -sign -inkey consumer.pem -rawin | basenc --base64url | tr -d '=\n')
curl -sS -X POST https://api.clansocket.com/v1/clans/iron%20foundry/commands \
  -H 'Content-Type: application/json' -H "X-ClanSocket-Grant: $GRANT" \
  -H "X-ClanSocket-Timestamp: $TS" -H "X-ClanSocket-Signature: $SIG" -d "$BODY"

{"data":{"delivered":3}}`},
	"POST /v1/clans/{clanId}/revoke": {Lang: "json", Text: `{"data":{"revoked":true,"closed":1}}`},
	"POST /v1/clans/{clanId}/data-requests": {Lang: "json", Text: `→ {"accountHash":"4519273648123","requestingName":"My Clan Site","requester":"Clan owner Zezima","switches":["streamSkillsSnapshot","streamBank"],"mode":"snapshot","seconds":60}

← {"data":{"items":[{"switch":"streamSkillsSnapshot","event":"stats","data":{"type":"stats","hash":"…","skills":[…]}}],"sent":["streamSkillsSnapshot"],"missing":["streamBank"]}}`},
	"GET /v1/clans/{clanId}/stream": {Lang: "text", Text: `→ {"type":"auth","grant":"<grant>"}
← {"type":"challenge","nonce":"k3n9…"}
→ {"type":"proof","signature":"<base64url signature over the nonce string>"}
← {"type":"auth_ok"}
← {"type":"event","event":"xp_gained","id":"…","accountHash":"4519273648123","data":{"type":"xp_gained","skill":"ATTACK","xp":13034431,"delta":120}}
← ping control frame
→ pong control frame, sent by your WebSocket client`},
}

func ParseWire(data []byte) (types.Wire, error) {
	var w types.Wire
	return w, json.Unmarshal(data, &w)
}

func ParseFields(data []byte) (types.EventDocs, error) {
	var docs types.EventDocs
	return docs, json.Unmarshal(data, &docs)
}

func StructDocs() []types.StructDoc {
	return []types.StructDoc{
		{Name: "Envelope", Note: "the body of the plugin's `batch` frame on `/data`", Fields: reflectFields(types.Envelope{})},
		{Name: "Event", Note: "one item inside a batch; `type` selects the shape, `hash` marks a snapshot the relay deduplicates per type and container", Fields: reflectFields(types.Event{})},
		{Name: "Identity", Note: "what the relay reads from the identity event; the clan name folds into the tenant key", Fields: reflectFields(types.Identity{})},
		{Name: "Tagged", Note: "a payload the relay fans to consumers, tagged with its resolved clan", Fields: reflectFields(types.Tagged{})},
		{Name: "Frame", Note: "a relay-to-plugin frame; its fields sit flat beside `type`", Fields: reflectFields(types.Frame{})},
	}
}

func Endpoints() []types.Endpoint {
	return []types.Endpoint{
		{Method: "WS", Path: "/data", Auth: "game identity (accountHash, clanName, clanRank)", Request: "hello, batch, claim_consent_response, rsn_verify_response, clan_config_request, data_request_response, data_request_items", Response: "welcome, identity_ok, reidentify, error, and relay-to-plugin commands"},
		{Method: "WS", Path: "GET /v1/clans/{clanId}/stream", Auth: "grant + possession proof, refused once revoked", Request: "auth, proof, subscribe, unsubscribe; pong control frames", Response: "challenge, auth_ok, auth_fail, event {event, id, accountHash, data}; ping control frames; closed on revoke"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/commands", Auth: "grant + request signature", Request: "{type, payload, accountHash?}; accountHash addresses one member's sockets", Response: "{data:{delivered}}"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/revoke", Auth: "grant + request signature", Request: "{}", Response: "{data:{revoked, closed}}; the grant is refused until its expiry, held in memory"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/claim", Auth: "in-game owner or deputy consent", Request: "{consumerKey, requestingName, requestedRsn}", Response: "{data:{grant, confirmedBy:{rsn, clanRank}, clanProof}} · 409 · 429 · 504"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/verify", Auth: "in-game rsn holder consent", Request: "{requestedRsn, requestingName}", Response: "{data:{rsn, accountHash}} · 409 · 429 · 504"},
		{Method: "POST", Path: "POST /v1/verify", Auth: "in-game rsn holder consent, any clan or none", Request: "{requestedRsn, requestingName}", Response: "{data:{rsn, accountHash}} · 409 · 429 · 504"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/data-requests", Auth: "grant + request signature, then the member's in-game consent", Request: "{accountHash, requestingName, requester, switches, mode: snapshot|window, seconds: 1..300}; one member, one prompt for every listed switch", Response: "{data:{items:[{switch, event, data}], sent, missing}} · 403 {reason:declined} · 409 {reason:not_connected} · 426 · 429; held open through the prompt and then `seconds`; nothing is stored and no item reaches a clan stream"},
		{Method: "GET", Path: "GET /v1/stats", Auth: "none, rate-limited per address", Request: "none", Response: "the relay-wide `Stats` snapshot as JSON; no clan, member or payload data"},
		{Method: "SSE", Path: "GET /v1/stats/stream", Auth: "none, rate-limited per address, capped readers (503)", Request: "none", Response: "`event: stats` frames carrying the `Stats` snapshot, sent on change and at most once per second"},
		{Method: "GET", Path: "GET /v1/history?range=24h|7d|30d|90d", Auth: "none, rate-limited per address", Request: "none", Response: "uptime share, peaks, at most 288 merged samples and one row per day for the range, from the watchdog beside the relay"},
		{Method: "GET", Path: "GET /v1/incidents", Auth: "none, rate-limited per address", Request: "none", Response: "every unreachable, slow and restart incident of the last 90 days, newest first, from the watchdog"},
		{Method: "GET", Path: "GET /v1/status.svg", Auth: "none, rate-limited per address", Request: "none", Response: "an SVG badge with the relay state, the plugins online and the 24-hour uptime from the watchdog; other sites may embed it"},
		{Method: "GET", Path: "GET /", Auth: "none", Request: "none", Response: "the relay insight page; its assets under `/assets/`, self-hosted, under a self-only content security policy and cross-origin isolation"},
		{Method: "GET", Path: "GET /.well-known/security.txt", Auth: "none", Request: "none", Response: "the security contact"},
	}
}

func CommandSpecs() []types.CommandSpec {
	specs := make([]types.CommandSpec, 0, len(constants.ConsumerCommands))
	for commandType, shape := range constants.ConsumerCommands {
		fields := shape.Fields
		if shape.Wrapped {
			fields = []string{wrappedFieldNote}
		}
		specs = append(specs, types.CommandSpec{Type: commandType, Fields: fields})
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Type < specs[j].Type })
	return specs
}

func PluginFrames() []types.Frame {
	return []types.Frame{
		factories.Welcome(sampleText),
		factories.IdentityOK(),
		factories.Reidentify(),
		factories.Error(sampleText),
		factories.Broadcast(sampleText),
		factories.ClanReminder(sampleText, sampleText),
		factories.ClanConfigPush(json.RawMessage(samplePreset)),
		factories.RSNVerifyRequest(sampleRequestID, sampleText, sampleText, sampleExpiresAt),
		factories.RSNVerifyCancelled(sampleRequestID),
		factories.ClaimConsentRequest(sampleRequestID, sampleText, sampleText, sampleText, sampleExpiresAt),
		factories.ClaimConsentCancelled(sampleRequestID),
		factories.DataRequest(sampleRequestID, factories.DataRequestAsk{RequestingName: sampleText, Requester: sampleText, Switches: []string{sampleText}, Mode: sampleText, Seconds: sampleExpiresAt, ExpiresAt: sampleExpiresAt}),
		factories.DataRequestCancelled(sampleRequestID),
	}
}

func FrameFieldNames(f types.Frame) []string {
	return slices.Sorted(maps.Keys(f.Fields))
}

func jsonName(f reflect.StructField) (string, bool) {
	name := strings.Split(f.Tag.Get("json"), ",")[0]
	return name, name != "" && name != "-"
}

func reflectFields(v any) []types.StructField {
	t := reflect.TypeOf(v)
	out := make([]types.StructField, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag, ok := jsonName(f)
		if !ok {
			continue
		}
		out = append(out, types.StructField{Name: f.Name, JSON: tag, Type: wireType(f.Type)})
	}
	return out
}

var rawJSON = reflect.TypeOf(json.RawMessage(nil))

func wireType(t reflect.Type) string {
	if t == rawJSON {
		return "json.RawMessage"
	}
	if t.Kind() == reflect.Pointer {
		return wireType(t.Elem()) + " or null"
	}
	return t.String()
}

func StatsFields(t reflect.Type, prefix string) []types.StatsField {
	out := make([]types.StatsField, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name, ok := jsonName(f)
		if !ok {
			continue
		}
		path := prefix + name
		if f.Type.Kind() == reflect.Struct {
			out = append(out, types.StatsField{JSON: path, Type: "object", Note: f.Tag.Get("desc")})
			out = append(out, StatsFields(f.Type, path+".")...)
			continue
		}
		out = append(out, types.StatsField{JSON: path, Type: wireType(f.Type), Note: f.Tag.Get("desc")})
	}
	return out
}

func Hosts() []types.Host {
	return []types.Host{
		{Use: "HTTP requests: claim, verify, commands, revoke, data requests, stats", Address: "https://api.clansocket.com"},
		{Use: "Consumer event stream", Address: "wss://ws.clansocket.com/v1/clans/{clanId}/stream"},
		{Use: "Plugin socket", Address: "wss://ws.clansocket.com/data"},
		{Use: "This page, the status badge and the history", Address: "https://clansocket.com"},
	}
}

func Schemes() []types.Scheme {
	return []types.Scheme{
		{Name: "Grant", Where: "`" + constants.HeaderGrant + "` header, or the `" + constants.FieldGrant + "` of the stream's `" + constants.TypeAuth + "` frame", How: "Two base64url parts joined by a dot: the payload `clan name \\n consumer key \\n issued at ms \\n expires at ms`, and the relay's Ed25519 signature over it. The relay checks the signature, the expiry, the clan in the path and its revocation list."},
		{Name: "Possession proof", Where: "the stream's `" + constants.TypeProof + "` frame", How: "Your Ed25519 signature over the UTF-8 bytes of the `" + constants.FieldNonce + "` string from the `" + constants.TypeChallenge + "` frame, base64url, checked against the consumer key inside the grant."},
		{Name: "Request signature", Where: "`" + constants.HeaderTimestamp + "` and `" + constants.HeaderSignature + "` headers", How: "Your Ed25519 signature over `timestamp \\n body`, base64url. The timestamp is unix milliseconds within " + strconv.Itoa(int(policies.CommandMaxSkew.Seconds())) + " seconds of the relay's clock, and the body is at most " + strconv.Itoa(policies.CommandBodyCap/1024) + " KiB."},
		{Name: "In-game consent", Where: "claim, verify and data requests", How: "The relay asks the plugin and waits for a player to confirm. A claim needs an Owner or Deputy Owner, and a verify needs the player with the requested name. Neither takes a credential. A data request also needs the grant and a request signature, and the member it names confirms one prompt for every listed switch."},
	}
}

func StatusRows() []types.StatusRow {
	consent := func(route string) []types.StatusRow {
		return []types.StatusRow{
			{Route: route, Code: "200", Meaning: "confirmed in game"},
			{Route: route, Code: "400", Meaning: "an empty clan id, a body that is not JSON, or a missing or malformed field"},
			{Route: route, Code: "409", Meaning: "no matching player is online with the plugin"},
			{Route: route, Code: "429", Meaning: "too many prompts for this clan or name in a short time"},
			{Route: route, Code: "504", Meaning: "nobody confirmed in time; a rejected prompt also ends here"},
		}
	}
	signed := func(route string) []types.StatusRow {
		return []types.StatusRow{
			{Route: route, Code: "200", Meaning: "accepted"},
			{Route: route, Code: "400", Meaning: "an empty clan id or a body the route does not accept"},
			{Route: route, Code: "401", Meaning: "the grant is invalid, expired, revoked or for another clan; the timestamp is out of range; or the signature does not verify"},
		}
	}
	rows := consent("POST /v1/clans/{clanId}/claim")
	rows = append(rows, consent("POST /v1/clans/{clanId}/verify")...)
	rows = append(rows, consent("POST /v1/verify")...)
	rows = append(rows, signed("POST /v1/clans/{clanId}/commands")...)
	rows = append(rows, signed("POST /v1/clans/{clanId}/revoke")...)
	data := "POST /v1/clans/{clanId}/data-requests"
	rows = append(rows,
		types.StatusRow{Route: data, Code: "200", Meaning: "the member confirmed; `items` holds what the plugin sent, `sent` and `missing` name the switches that did and did not deliver"},
		types.StatusRow{Route: data, Code: "400", Meaning: "an empty clan id, no `accountHash`, an empty, unknown or repeated switch, a `mode` other than snapshot or window, or `seconds` outside 1 to 300"},
		types.StatusRow{Route: data, Code: "401", Meaning: "the grant is invalid, expired, revoked or for another clan; the timestamp is out of range; or the signature does not verify"},
		types.StatusRow{Route: data, Code: "403", Meaning: "`{reason: declined}`: the member rejected the prompt, or did not answer it in time"},
		types.StatusRow{Route: data, Code: "409", Meaning: "`{reason: not_connected}`: the member has no plugin socket in this clan, or logged out before any item arrived"},
		types.StatusRow{Route: data, Code: "426", Meaning: "the member's plugin is older than the version that answers a data request"},
		types.StatusRow{Route: data, Code: "429", Meaning: "too many prompts for this clan or this member, or the member already has an open request"},
	)
	rows = append(rows,
		types.StatusRow{Route: "GET /v1/clans/{clanId}/stream", Code: "400", Meaning: "an empty clan id, before the upgrade"},
		types.StatusRow{Route: "public GET routes", Code: "429", Meaning: "too many requests from one address"},
		types.StatusRow{Route: "GET /v1/stats/stream", Code: "503", Meaning: "the reader cap is reached"},
		types.StatusRow{Route: "GET /v1/history, /v1/incidents", Code: "502", Meaning: "the watchdog is unreachable"},
	)
	return rows
}

func CloseRows() []types.CloseRow {
	return []types.CloseRow{
		{Code: strconv.Itoa(int(constants.CloseAuthTimeout)), Reason: "no grant and proof within the auth window"},
		{Code: "1008 auth failed", Reason: "after `" + constants.TypeAuthFail + "`: the grant or the proof was refused"},
		{Code: "1008 grant revoked", Reason: "the grant was revoked while the stream was open"},
		{Code: strconv.Itoa(int(constants.ClosePongTimeout)) + " " + constants.ReasonPongTimeout, Reason: "no WebSocket pong frame answered a ping within the pong deadline"},
	}
}

func StreamFrames() []types.StreamFrame {
	return []types.StreamFrame{
		{Frame: constants.TypeAuth, Direction: "consumer to relay", Fields: "`" + constants.FieldGrant + "`"},
		{Frame: constants.TypeChallenge, Direction: "relay to consumer", Fields: "`" + constants.FieldNonce + "`, a base64url string"},
		{Frame: constants.TypeProof, Direction: "consumer to relay", Fields: "`" + constants.FieldSignature + "`, over the nonce string as received"},
		{Frame: constants.TypeAuthOK, Direction: "relay to consumer", Fields: "none"},
		{Frame: constants.TypeAuthFail, Direction: "relay to consumer", Fields: "`" + constants.FieldReason + "`: `" + strings.Join([]string{constants.AuthFailAuthExpected, constants.AuthFailInvalidGrant, constants.AuthFailProofExpected, constants.AuthFailInvalidProof}, "`, `") + "`"},
		{Frame: constants.TypeEvent, Direction: "relay to consumer", Fields: "`" + constants.FieldEvent + "` (the event type), `" + constants.FieldID + "`, `" + constants.FieldAccountHash + "`, `" + constants.FieldData + "` (the plugin's event object)"},
		{Frame: constants.TypeSubscribe, Direction: "consumer to relay", Fields: "`" + constants.FieldEvents + "`, a list of event types that replaces the filter"},
		{Frame: constants.TypeUnsubscribe, Direction: "consumer to relay", Fields: "`" + constants.FieldEvents + "`, removed from the filter; an empty filter delivers every type"},
	}
}

func EventTypes(wire types.Wire) []string {
	out := make([]string, 0, len(wire.Events))
	for _, m := range wire.Events {
		out = append(out, m.Type)
	}
	sort.Strings(out)
	return out
}

func WireFields(wire types.Wire, event string) []string {
	for _, m := range wire.Events {
		if m.Type == event {
			return m.Fields
		}
	}
	return nil
}

func Spec(wire types.Wire, docs types.EventDocs) types.ProtocolSpec {
	s := types.ProtocolSpec{Schema: 1, ProtocolVersion: wire.ProtocolVersion, Hosts: map[string]string{}, Shapes: docs.Shapes}
	for _, h := range Hosts() {
		s.Hosts[h.Use] = h.Address
	}
	for _, e := range Endpoints() {
		s.Endpoints = append(s.Endpoints, types.SpecEndpoint{Method: e.Method, Path: e.Path, Auth: e.Auth, Request: e.Request, Response: e.Response})
	}
	s.Statuses = StatusRows()
	s.StreamFrames = StreamFrames()
	s.Commands = CommandSpecs()
	for _, event := range EventTypes(wire) {
		fields := map[string]types.FieldDoc{}
		for _, name := range WireFields(wire, event) {
			f, _ := docs.Field(event, name)
			fields[name] = f
		}
		doc := docs.Events[event]
		s.Events = append(s.Events, types.SpecEvent{Type: event, Summary: doc.Summary, Fields: fields, Example: doc.Example})
	}
	s.Stats = StatsFields(reflect.TypeOf(types.Stats{}), "")
	return s
}
