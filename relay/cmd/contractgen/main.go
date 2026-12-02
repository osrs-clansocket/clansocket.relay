package main

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	deliverytypes "clansocket-go-app/internal/delivery/types"
	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/factories"
	"clansocket-go-app/internal/ingest/types"
)

const (
	relativePath     = "contract/wire-contract.generated.md"
	htmlPath         = "web/assets/contract.generated.html"
	pluginWirePath   = "contract/plugin-wire.generated.json"
	sampleRequestID  = 1
	sampleExpiresAt  = 2
	samplePreset     = `{"version":1,"values":{}}`
	sampleText       = "text"
	wrappedFieldNote = "the consumer's `payload` object, carried as the frame's `payload`"
)

type field struct {
	Name string
	JSON string
	Type string
}

type structDoc struct {
	Name   string
	Note   string
	Fields []field
}

type endpoint struct {
	Method      string
	Path        string
	Auth        string
	Request     string
	Response    string
	Example     string
	ExampleLang string
}

type example struct {
	lang string
	text string
}

var endpointExamples = map[string]example{
	"POST /v1/clans/{clanId}/claim": {"shell", `curl -sS -X POST https://api.clansocket.com/v1/clans/iron%20foundry/claim \
  -H 'Content-Type: application/json' \
  -d '{"consumerKey":"<your base64url public key>","requestingName":"My Clan Site","requestedRsn":"Zezima"}'

{"data":{"grant":"<grant>","confirmedBy":{"rsn":"Zezima","clanRank":"Owner"},"clanProof":{"roster":{…},"titles":{…}}}}`},
	"POST /v1/verify": {"shell", `curl -sS -X POST https://api.clansocket.com/v1/verify \
  -H 'Content-Type: application/json' \
  -d '{"requestedRsn":"Zezima","requestingName":"My Clan Site"}'

{"data":{"rsn":"Zezima","accountHash":"4519273648123"}}`},
	"POST /v1/clans/{clanId}/commands": {"shell", `BODY='{"type":"broadcast","payload":{"message":"Clan event starts in 10 minutes."}}'
TS=$(date +%s%3N)
SIG=$(printf '%s\n%s' "$TS" "$BODY" | openssl pkeyutl -sign -inkey consumer.pem -rawin | basenc --base64url | tr -d '=\n')
curl -sS -X POST https://api.clansocket.com/v1/clans/iron%20foundry/commands \
  -H 'Content-Type: application/json' -H "X-ClanSocket-Grant: $GRANT" \
  -H "X-ClanSocket-Timestamp: $TS" -H "X-ClanSocket-Signature: $SIG" -d "$BODY"

{"data":{"delivered":3}}`},
	"POST /v1/clans/{clanId}/revoke": {"json", `{"data":{"revoked":true,"closed":1}}`},
	"POST /v1/clans/{clanId}/data-requests": {"json", `→ {"accountHash":"4519273648123","requestingName":"My Clan Site","requester":"Clan owner Zezima","switches":["streamSkillsSnapshot","streamBank"],"mode":"snapshot","seconds":60}

← {"data":{"items":[{"switch":"streamSkillsSnapshot","event":"stats","data":{"type":"stats","hash":"…","skills":[…]}}],"sent":["streamSkillsSnapshot"],"missing":["streamBank"]}}`},
	"GET /v1/clans/{clanId}/stream": {"text", `→ {"type":"auth","grant":"<grant>"}
← {"type":"challenge","nonce":"k3n9…"}
→ {"type":"proof","signature":"<base64url signature over the nonce string>"}
← {"type":"auth_ok"}
← {"type":"event","event":"xp_gained","id":"…","accountHash":"4519273648123","data":{"type":"xp_gained","skill":"ATTACK","xp":13034431,"delta":120}}
← ping control frame
→ pong control frame, sent by your WebSocket client`},
}

type commandSpec struct {
	Type   string   `json:"type"`
	Fields []string `json:"payloadFields"`
}

type pluginMessage struct {
	Type   string   `json:"type"`
	Fields []string `json:"fields"`
}

type pluginWire struct {
	Source          string          `json:"source"`
	ProtocolVersion int             `json:"protocolVersion"`
	Sends           []pluginMessage `json:"sends"`
	Events          []pluginMessage `json:"events"`
	Receives        []string        `json:"receives"`
	FieldNames      []string        `json:"fieldNames"`
}

func structDocs() []structDoc {
	return []structDoc{
		{Name: "Envelope", Note: "the body of the plugin's `batch` frame on `/data`", Fields: reflectFields(types.Envelope{})},
		{Name: "Event", Note: "one item inside a batch; `type` selects the shape, `hash` marks a snapshot the relay deduplicates per type and container", Fields: reflectFields(types.Event{})},
		{Name: "Identity", Note: "what the relay reads from the identity event; the clan name folds into the tenant key", Fields: reflectFields(types.Identity{})},
		{Name: "Tagged", Note: "a payload the relay fans to consumers, tagged with its resolved clan", Fields: reflectFields(types.Tagged{})},
		{Name: "Frame", Note: "a relay-to-plugin frame; its fields sit flat beside `type`", Fields: reflectFields(types.Frame{})},
	}
}

func endpoints() []endpoint {
	return []endpoint{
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

func commandSpecs() []commandSpec {
	specs := make([]commandSpec, 0, len(constants.ConsumerCommands))
	for commandType, shape := range constants.ConsumerCommands {
		fields := shape.Fields
		if shape.Wrapped {
			fields = []string{wrappedFieldNote}
		}
		specs = append(specs, commandSpec{Type: commandType, Fields: fields})
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Type < specs[j].Type })
	return specs
}

func pluginFrames() []types.Frame {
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

func frameFieldNames(f types.Frame) []string {
	names := make([]string, 0, len(f.Fields))
	for name := range f.Fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func readPluginWire(path string) (pluginWire, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return pluginWire{}, err
	}
	var w pluginWire
	return w, json.Unmarshal(data, &w)
}

func reflectFields(v any) []field {
	t := reflect.TypeOf(v)
	out := make([]field, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := strings.Split(f.Tag.Get("json"), ",")[0]
		if tag == "" || tag == "-" {
			continue
		}
		out = append(out, field{Name: f.Name, JSON: tag, Type: wireType(f.Type)})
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

func render(wire pluginWire, docs eventDocs) string {
	var b strings.Builder
	b.WriteString("# ClanSocket relay wire contract\n\n")
	b.WriteString("Generated from the Go wire types, `" + pluginWirePath + "` and `" + eventDocsPath + "` by `cmd/contractgen`. Do not edit; change the source and run `go run ./cmd/contractgen`.\n\n")
	renderReferenceMarkdown(&b, wire, docs)

	b.WriteString("## endpoints\n\n")
	b.WriteString("| method | path | auth | request | response |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, e := range endpoints() {
		fmt.Fprintf(&b, "| %s | `%s` | %s | %s | %s |\n", e.Method, e.Path, e.Auth, e.Request, e.Response)
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "## plugin → relay\n\nThe frozen plugin's frames, read from `%s`, protocol version %d. Every frame is flat: its fields sit beside `type`.\n\n", wire.Source, wire.ProtocolVersion)
	b.WriteString("| frame | fields |\n| --- | --- |\n")
	for _, m := range wire.Sends {
		fmt.Fprintf(&b, "| `%s` | %s |\n", m.Type, fieldList(m.Fields))
	}
	b.WriteString("\n### batch events\n\nEvery event the plugin batches. The relay reads `identity` and `login_state`, and fans every event to the clan's consumers as `{type:event, event, id, accountHash, data}`, with the event object as `data`.\n\n")
	b.WriteString("| event | fields |\n| --- | --- |\n")
	for _, m := range wire.Events {
		fmt.Fprintf(&b, "| `%s` | %s |\n", m.Type, fieldList(m.Fields))
	}
	b.WriteString("\n")

	b.WriteString("## relay → plugin\n\nEvery frame the relay writes to a plugin socket, flat, with the fields the plugin reads.\n\n")
	b.WriteString("| frame | fields |\n| --- | --- |\n")
	for _, f := range pluginFrames() {
		fmt.Fprintf(&b, "| `%s` | %s |\n", f.Type, fieldList(frameFieldNames(f)))
	}
	b.WriteString("\n")

	b.WriteString("## consumer commands\n\n")
	b.WriteString("What a consumer sends on `POST /v1/clans/{clanId}/commands` as `{type, payload}`. The relay copies the listed `payload` fields flat into the plugin frame and drops every other field.\n\n")
	b.WriteString("| command | payload fields |\n")
	b.WriteString("| --- | --- |\n")
	for _, c := range commandSpecs() {
		fmt.Fprintf(&b, "| `%s` | %s |\n", c.Type, fieldList(c.Fields))
	}
	b.WriteString("\n")

	b.WriteString("## structures\n\n")
	for _, s := range structDocs() {
		fmt.Fprintf(&b, "### %s\n\n%s\n\n", s.Name, s.Note)
		b.WriteString("| field | json | type |\n")
		b.WriteString("| --- | --- | --- |\n")
		for _, f := range s.Fields {
			fmt.Fprintf(&b, "| %s | `%s` | `%s` |\n", f.Name, f.JSON, f.Type)
		}
		b.WriteString("\n")
	}

	fmt.Fprintf(&b, "## stats\n\nThe body of `GET /v1/stats` and of each `event: stats` frame on `GET /v1/stats/stream`, schema %d. Fields are only ever added; a consumer ignores a field it does not know. Every figure is relay-wide and carries no clan, member, account or payload data.\n\n", deliverytypes.StatsSchema)
	b.WriteString("| field | type | meaning |\n| --- | --- | --- |\n")
	for _, f := range statsFields(reflect.TypeOf(deliverytypes.Stats{}), "") {
		fmt.Fprintf(&b, "| `%s` | `%s` | %s |\n", f.JSON, f.Type, f.Note)
	}
	b.WriteString("\n")

	b.WriteString("## actions and states\n\n")
	fmt.Fprintf(&b, "- consent actions: `%s`, `%s`; a running data request also takes `%s`\n", constants.ActionConfirm, constants.ActionReject, constants.ActionStop)
	fmt.Fprintf(&b, "- data request modes: `%s`, `%s`; the plugin version that answers a data request: `%s` or later\n", constants.ModeSnapshot, constants.ModeWindow, constants.DataRequestPluginVersion)
	fmt.Fprintf(&b, "- stream switches: `%s`\n", strings.Join(constants.StreamSwitches, "`, `"))
	fmt.Fprintf(&b, "- login states: `%s`, `%s`\n", constants.StateLoggedIn, constants.StateLoginScreen)
	fmt.Fprintf(&b, "- command headers: `%s`, `%s`, `%s`\n", constants.HeaderGrant, constants.HeaderTimestamp, constants.HeaderSignature)

	return b.String()
}

func htmlTable(b *strings.Builder, caption string, head []string, rows [][]string) {
	fmt.Fprintf(b, "<table><caption class=\"skip\">%s</caption><thead><tr>", html.EscapeString(caption))
	for _, h := range head {
		fmt.Fprintf(b, "<th scope=\"col\">%s</th>", html.EscapeString(h))
	}
	b.WriteString("</tr></thead><tbody>")
	for _, row := range rows {
		b.WriteString("<tr>")
		for i, c := range row {
			column := html.EscapeString(head[i])
			if i == 0 {
				fmt.Fprintf(b, "<td data-label=\"%s\"><code>%s</code></td>", column, html.EscapeString(c))
				continue
			}
			fmt.Fprintf(b, "<td data-label=\"%s\">%s</td>", column, inlineCode(c))
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>\n")
}

func inlineCode(s string) string {
	parts := strings.Split(s, "`")
	var b strings.Builder
	for i, part := range parts {
		escaped := html.EscapeString(part)
		if i%2 == 1 && i < len(parts)-1 {
			b.WriteString("<code>" + escaped + "</code>")
			continue
		}
		if i%2 == 1 {
			b.WriteString("`")
		}
		b.WriteString(escaped)
	}
	return b.String()
}

func plainList(fields []string) string {
	if len(fields) == 0 {
		return "none"
	}
	return strings.Join(fields, ", ")
}

func renderEndpointsHTML(b *strings.Builder) {
	section(b, "api-endpoints", "Endpoints")
	for _, e := range endpoints() {
		if ex, ok := endpointExamples[e.Path]; ok {
			e.Example, e.ExampleLang = ex.text, ex.lang
		}
		route := e.Path
		if _, after, ok := strings.Cut(e.Path, " "); ok {
			route = after
		}
		fmt.Fprintf(b, "<details class=\"ref\" data-search><summary><span class=\"ref__method\">%s</span> <code>%s</code> <span class=\"ref__note\">%s</span></summary>\n", html.EscapeString(e.Method), html.EscapeString(route), inlineCode(e.Auth))
		fmt.Fprintf(b, "<dl class=\"ref__facts\"><dt>Auth</dt><dd>%s</dd><dt>Request</dt><dd>%s</dd><dt>Response</dt><dd>%s</dd></dl>\n", inlineCode(e.Auth), inlineCode(e.Request), inlineCode(e.Response))
		if e.Example != "" {
			fmt.Fprintf(b, "<pre class=\"code__single\" data-lang=\"%s\"><code>%s</code></pre>\n", e.ExampleLang, html.EscapeString(e.Example))
		}
		b.WriteString("</details>\n")
	}
}

func renderHTML(wire pluginWire, docs eventDocs) string {
	var b strings.Builder

	b.WriteString("<!doctype html>\n")
	renderAccessHTML(&b)
	renderEndpointsHTML(&b)

	section(&b, "api-commands", "Consumer commands")
	rows := [][]string{}
	for _, c := range commandSpecs() {
		rows = append(rows, []string{c.Type, plainList(c.Fields)})
	}
	htmlTable(&b, "Consumer commands", []string{"Command", "Payload fields"}, rows)

	renderEventsHTML(&b, wire, docs)

	section(&b, "api-stats", "Stats payload")
	rows = rows[:0]
	for _, f := range statsFields(reflect.TypeOf(deliverytypes.Stats{}), "") {
		rows = append(rows, []string{f.JSON, f.Type, f.Note})
	}
	htmlTable(&b, "Stats payload", []string{"Field", "Type", "Meaning"}, rows)

	return b.String()
}

type statsField struct {
	JSON string `json:"field"`
	Type string `json:"type"`
	Note string `json:"meaning"`
}

func statsFields(t reflect.Type, prefix string) []statsField {
	out := make([]statsField, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		if name == "" || name == "-" {
			continue
		}
		path := prefix + name
		if f.Type.Kind() == reflect.Struct {
			out = append(out, statsField{JSON: path, Type: "object", Note: f.Tag.Get("desc")})
			out = append(out, statsFields(f.Type, path+".")...)
			continue
		}
		out = append(out, statsField{JSON: path, Type: wireType(f.Type), Note: f.Tag.Get("desc")})
	}
	return out
}

func fieldList(fields []string) string {
	if len(fields) == 0 {
		return "none"
	}
	quoted := make([]string, len(fields))
	for i, f := range fields {
		if strings.Contains(f, " ") {
			quoted[i] = f
			continue
		}
		quoted[i] = "`" + f + "`"
	}
	return strings.Join(quoted, ", ")
}

func main() {
	out := relativePath
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	wire, err := readPluginWire(pluginWirePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	docs, err := readEventDocs(eventDocsPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(out, []byte(render(wire, docs)), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote", out)
	if err := os.WriteFile(htmlPath, []byte(renderHTML(wire, docs)), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote", htmlPath)
	if err := os.WriteFile(jsonPath, []byte(renderJSON(wire, docs)), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote", jsonPath)
}
