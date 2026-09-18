package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"clansocket-go-app/internal/ingest/constants"
	"clansocket-go-app/internal/ingest/types"
)

const relativePath = "contract/wire-contract.generated.md"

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

func structDocs() []structDoc {
	return []structDoc{
		{Name: "Envelope", Note: "the plugin's batch frame on `/data`", Fields: reflectFields(types.Envelope{})},
		{Name: "Event", Note: "one item inside a batch; `type` selects the shape, the rest is telemetry", Fields: reflectFields(types.Event{})},
		{Name: "Identity", Note: "the identity event the game proves; folds into the tenant key", Fields: reflectFields(types.Identity{})},
		{Name: "Tagged", Note: "a payload the relay fans to consumers, tagged with its resolved clan", Fields: reflectFields(types.Tagged{})},
		{Name: "Frame", Note: "a relay-to-plugin command; `payload` carries the command's own fields", Fields: reflectFields(types.Frame{})},
	}
}

func endpoints() []endpoint {
	return []endpoint{
		{Method: "WS", Path: "/data", Auth: "game identity (accountHash, clanName, clanRank)", Request: "Envelope batches upstream", Response: "welcome, identity_ok, and relay-to-plugin commands"},
		{Method: "WS", Path: "GET /v1/clans/{clanId}/stream", Auth: "grant + possession proof", Request: "auth, proof, subscribe, unsubscribe, pong", Response: "challenge, auth_ok, auth_fail, event, ping"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/commands", Auth: "grant + request signature", Request: "{type, payload}", Response: "{data:{delivered}}"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/claim", Auth: "in-game owner or deputy consent", Request: "{consumerKey, requestingName, requestedRsn}", Response: "{data:{grant}} · 409 · 429 · 504"},
		{Method: "POST", Path: "POST /v1/clans/{clanId}/verify", Auth: "in-game rsn holder consent", Request: "{requestedRsn, requestingName}", Response: "{data:{rsn, accountHash}} · 409 · 429 · 504"},
		{Method: "GET", Path: "/metrics", Auth: "none", Request: "—", Response: "socket, subscriber and batch counters"},
	}
}

func frameGroups() []frameGroup {
	return []frameGroup{
		{
			Title: "plugin → relay",
			Note:  "control and response frames the relay reads; every other event type is opaque telemetry it fans on",
			Frames: []string{
				constants.TypeIdentity,
				constants.TypeLoginState,
				constants.TypeClaimResponse,
				constants.TypeRSNVerifyResponse,
			},
		},
		{
			Title: "relay → plugin",
			Note:  "session frames plus the consumer command set below",
			Frames: []string{
				constants.TypeWelcome,
				constants.TypeIdentityOK,
				constants.TypeReidentify,
			},
		},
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
	return []commandSpec{
		{Type: constants.TypeBroadcast, Fields: []string{constants.FieldMessage}},
		{Type: constants.TypeClanReminder, Fields: []string{constants.FieldReason, constants.FieldClanName}},
		{Type: constants.TypeClanConfigReq, Fields: nil},
		{Type: constants.TypeClanConfigPush, Fields: nil},
		{Type: constants.TypeRSNVerifyReq, Fields: []string{constants.FieldRequestID, constants.FieldRequestingName, constants.FieldRequestedRSN, constants.FieldExpiresAt}},
		{Type: constants.TypeRSNVerifyCancel, Fields: []string{constants.FieldRequestID}},
		{Type: constants.TypeClaimReq, Fields: []string{constants.FieldRequestID, constants.FieldRequestingName, constants.FieldRequestedRSN, constants.FieldRequestedClan, constants.FieldExpiresAt}},
		{Type: constants.TypeClaimCancel, Fields: []string{constants.FieldRequestID}},
	}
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
		out = append(out, field{Name: f.Name, JSON: tag, Type: f.Type.String()})
	}
	return out
}

func render() string {
	var b strings.Builder
	b.WriteString("# ClanSocket relay — wire contract\n\n")
	b.WriteString("Generated from the Go wire types by `cmd/contractgen`. Do not edit; change the source and run `go run ./cmd/contractgen`.\n\n")

	b.WriteString("## endpoints\n\n")
	b.WriteString("| method | path | auth | request | response |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, e := range endpoints() {
		fmt.Fprintf(&b, "| %s | `%s` | %s | %s | %s |\n", e.Method, e.Path, e.Auth, e.Request, e.Response)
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
	b.WriteString("The frozen plugin's closed command set; a consumer sends one on `POST /v1/clans/{clanId}/commands`.\n\n")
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
		return "opaque"
	}
	quoted := make([]string, len(fields))
	for i, f := range fields {
		quoted[i] = "`" + f + "`"
	}
	return strings.Join(quoted, ", ")
}

func main() {
	out := relativePath
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(out, []byte(render()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote", out)
}
