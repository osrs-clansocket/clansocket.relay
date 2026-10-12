package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/factories"
	"clansocket-go-app/internal/ingest/types"
)

const (
	relativePath     = "contract/wire-contract.generated.md"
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
	Method   string
	Path     string
	Auth     string
	Request  string
	Response string
}

type frameGroup struct {
	Title  string
	Note   string
	Frames []string
}

type commandSpec struct {
	Type   string
	Fields []string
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
		{Method: "WS", Path: "/data", Auth: "game identity (accountHash, clanName, clanRank)", Request: "hello, batch, claim_consent_response, rsn_verify_response, clan_config_request", Response: "welcome, identity_ok, reidentify, error, and relay-to-plugin commands"},
		{Method: "WS", Path: "GET /v1/clans/{clanId}/stream", Auth: "grant + possession proof, refused once revoked", Request: "auth, proof, subscribe, unsubscribe, pong", Response: "challenge, auth_ok, auth_fail, event {event, id, accountHash, data}, ping; closed on revoke"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/commands", Auth: "grant + request signature", Request: "{type, payload, accountHash?}; accountHash addresses one member's sockets", Response: "{data:{delivered}}"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/revoke", Auth: "grant + request signature", Request: "{}", Response: "{data:{revoked, closed}}; the grant is refused until its expiry, held in memory"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/claim", Auth: "in-game owner or deputy consent", Request: "{consumerKey, requestingName, requestedRsn}", Response: "{data:{grant, confirmedBy:{rsn, clanRank}, clanProof}} · 409 · 429 · 504"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/verify", Auth: "in-game rsn holder consent", Request: "{requestedRsn, requestingName}", Response: "{data:{rsn, accountHash}} · 409 · 429 · 504"},
		{Method: "POST", Path: "POST /v1/verify", Auth: "in-game rsn holder consent, any clan or none", Request: "{requestedRsn, requestingName}", Response: "{data:{rsn, accountHash}} · 409 · 429 · 504"},
		{Method: "GET", Path: "/metrics", Auth: "none", Request: "—", Response: "socket, subscriber, batch and revocation counters"},
	}
}

func frameGroups() []frameGroup {
	return []frameGroup{
		{
			Title: "relay ↔ consumer (stream)",
			Note:  "the subscribe websocket handshake and its live frames",
			Frames: []string{
				constants.TypeAuth,
				constants.TypeChallenge,
				constants.TypeProof,
				constants.TypeAuthOK,
				constants.TypeAuthFail,
				constants.TypeEvent,
				constants.TypeSubscribe,
				constants.TypeUnsubscribe,
				constants.TypePing,
				constants.TypePong,
			},
		},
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
	return t.String()
}

func render(wire pluginWire) string {
	var b strings.Builder
	b.WriteString("# ClanSocket relay — wire contract\n\n")
	b.WriteString("Generated from the Go wire types and `" + pluginWirePath + "` by `cmd/contractgen`. Do not edit; change the source and run `go run ./cmd/contractgen`.\n\n")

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

	b.WriteString("## frame vocabulary\n\n")
	for _, g := range frameGroups() {
		fmt.Fprintf(&b, "### %s\n\n%s\n\n", g.Title, g.Note)
		for _, f := range g.Frames {
			fmt.Fprintf(&b, "- `%s`\n", f)
		}
		b.WriteString("\n")
	}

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

	b.WriteString("## actions and states\n\n")
	fmt.Fprintf(&b, "- consent actions: `%s`, `%s`\n", constants.ActionConfirm, constants.ActionReject)
	fmt.Fprintf(&b, "- login states: `%s`, `%s`\n", constants.StateLoggedIn, constants.StateLoginScreen)
	fmt.Fprintf(&b, "- command headers: `%s`, `%s`, `%s`\n", constants.HeaderGrant, constants.HeaderTimestamp, constants.HeaderSignature)

	return b.String()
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
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(out, []byte(render(wire)), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote", out)
}
