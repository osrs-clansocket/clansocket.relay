package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"clansocket-go-app/internal/delivery/listeners"
	deliverytypes "clansocket-go-app/internal/delivery/types"
	"clansocket-go-app/internal/ingest/constants"
)

const (
	eventDocsPath = "contract/event-fields.json"
	jsonPath      = "web/assets/contract.generated.json"
)

type specEvent struct {
	Type    string              `json:"type"`
	Summary string              `json:"summary"`
	Fields  map[string]fieldDoc `json:"fields"`
	Example json.RawMessage     `json:"example"`
}

type specEndpoint struct {
	Method   string `json:"method"`
	Path     string `json:"path"`
	Auth     string `json:"auth"`
	Request  string `json:"request"`
	Response string `json:"response"`
}

type spec struct {
	Schema          int               `json:"schema"`
	ProtocolVersion int               `json:"protocolVersion"`
	Hosts           map[string]string `json:"hosts"`
	Endpoints       []specEndpoint    `json:"endpoints"`
	Statuses        []statusRow       `json:"statuses"`
	StreamFrames    []streamFrame     `json:"streamFrames"`
	Commands        []commandSpec     `json:"commands"`
	Events          []specEvent       `json:"events"`
	Shapes          map[string]string `json:"shapes"`
	Stats           []statsField      `json:"stats"`
}

func renderJSON(wire pluginWire, docs eventDocs) string {
	s := spec{Schema: 1, ProtocolVersion: wire.ProtocolVersion, Hosts: map[string]string{}, Shapes: docs.Shapes}
	for _, h := range hosts() {
		s.Hosts[h.Use] = h.Address
	}
	for _, e := range endpoints() {
		s.Endpoints = append(s.Endpoints, specEndpoint{Method: e.Method, Path: e.Path, Auth: e.Auth, Request: e.Request, Response: e.Response})
	}
	s.Statuses = statusRows()
	s.StreamFrames = streamFrames()
	s.Commands = commandSpecs()
	for _, event := range eventTypes(wire) {
		fields := map[string]fieldDoc{}
		for _, name := range wireFields(wire, event) {
			f, _ := docs.field(event, name)
			fields[name] = f
		}
		doc := docs.Events[event]
		s.Events = append(s.Events, specEvent{Type: event, Summary: doc.Summary, Fields: fields, Example: doc.Example})
	}
	s.Stats = statsFields(reflect.TypeOf(deliverytypes.Stats{}), "")
	out, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return ""
	}
	return string(out) + "\n"
}

type fieldDoc struct {
	Type    string `json:"type"`
	Meaning string `json:"meaning"`
}

type eventDoc struct {
	Summary string              `json:"summary"`
	Fields  map[string]fieldDoc `json:"fields"`
	Example json.RawMessage     `json:"example"`
}

type eventDocs struct {
	Schema int                 `json:"schema"`
	Shapes map[string]string   `json:"shapes"`
	Common map[string]fieldDoc `json:"common"`
	Events map[string]eventDoc `json:"events"`
}

func readEventDocs(path string) (eventDocs, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return eventDocs{}, err
	}
	var docs eventDocs
	return docs, json.Unmarshal(data, &docs)
}

func (d eventDocs) field(event, name string) (fieldDoc, bool) {
	if f, ok := d.Events[event].Fields[name]; ok {
		return f, true
	}
	f, ok := d.Common[name]
	return f, ok
}

type host struct {
	Use     string
	Address string
}

func hosts() []host {
	return []host{
		{Use: "HTTP requests: claim, verify, commands, revoke, data requests, stats", Address: "https://api.clansocket.com"},
		{Use: "Consumer event stream", Address: "wss://ws.clansocket.com/v1/clans/{clanId}/stream"},
		{Use: "Plugin socket", Address: "wss://ws.clansocket.com/data"},
		{Use: "This page, the status badge and the history", Address: "https://clansocket.com"},
	}
}

type scheme struct {
	Name  string
	Where string
	How   string
}

func schemes() []scheme {
	return []scheme{
		{Name: "Grant", Where: "`" + constants.HeaderGrant + "` header, or the `" + constants.FieldGrant + "` of the stream's `" + constants.TypeAuth + "` frame", How: "Two base64url parts joined by a dot: the payload `clan name \\n consumer key \\n issued at ms \\n expires at ms`, and the relay's Ed25519 signature over it. The relay checks the signature, the expiry, the clan in the path and its revocation list."},
		{Name: "Possession proof", Where: "the stream's `" + constants.TypeProof + "` frame", How: "Your Ed25519 signature over the UTF-8 bytes of the `" + constants.FieldNonce + "` string from the `" + constants.TypeChallenge + "` frame, base64url, checked against the consumer key inside the grant."},
		{Name: "Request signature", Where: "`" + constants.HeaderTimestamp + "` and `" + constants.HeaderSignature + "` headers", How: "Your Ed25519 signature over `timestamp \\n body`, base64url. The timestamp is unix milliseconds within " + strconv.Itoa(int(listeners.CommandMaxSkew.Seconds())) + " seconds of the relay's clock, and the body is at most " + strconv.Itoa(listeners.CommandBodyCap/1024) + " KiB."},
		{Name: "In-game consent", Where: "claim, verify and data requests", How: "The relay asks the plugin and waits for a player to confirm. A claim needs an Owner or Deputy Owner, and a verify needs the player with the requested name. Neither takes a credential. A data request also needs the grant and a request signature, and the member it names confirms one prompt for every listed switch."},
	}
}

type statusRow struct {
	Route   string `json:"route"`
	Code    string `json:"status"`
	Meaning string `json:"meaning"`
}

func statusRows() []statusRow {
	consent := func(route string) []statusRow {
		return []statusRow{
			{route, "200", "confirmed in game"},
			{route, "400", "an empty clan id, a body that is not JSON, or a missing or malformed field"},
			{route, "409", "no matching player is online with the plugin"},
			{route, "429", "too many prompts for this clan or name in a short time"},
			{route, "504", "nobody confirmed in time; a rejected prompt also ends here"},
		}
	}
	signed := func(route string) []statusRow {
		return []statusRow{
			{route, "200", "accepted"},
			{route, "400", "an empty clan id or a body the route does not accept"},
			{route, "401", "the grant is invalid, expired, revoked or for another clan; the timestamp is out of range; or the signature does not verify"},
		}
	}
	rows := consent("POST /v1/clans/{clanId}/claim")
	rows = append(rows, consent("POST /v1/clans/{clanId}/verify")...)
	rows = append(rows, consent("POST /v1/verify")...)
	rows = append(rows, signed("POST /v1/clans/{clanId}/commands")...)
	rows = append(rows, signed("POST /v1/clans/{clanId}/revoke")...)
	data := "POST /v1/clans/{clanId}/data-requests"
	rows = append(rows,
		statusRow{data, "200", "the member confirmed; `items` holds what the plugin sent, `sent` and `missing` name the switches that did and did not deliver"},
		statusRow{data, "400", "an empty clan id, no `accountHash`, an empty, unknown or repeated switch, a `mode` other than snapshot or window, or `seconds` outside 1 to 300"},
		statusRow{data, "401", "the grant is invalid, expired, revoked or for another clan; the timestamp is out of range; or the signature does not verify"},
		statusRow{data, "403", "`{reason: declined}`: the member rejected the prompt, or did not answer it in time"},
		statusRow{data, "409", "`{reason: not_connected}`: the member has no plugin socket in this clan, or logged out before any item arrived"},
		statusRow{data, "426", "the member's plugin is older than the version that answers a data request"},
		statusRow{data, "429", "too many prompts for this clan or this member, or the member already has an open request"},
	)
	rows = append(rows,
		statusRow{"GET /v1/clans/{clanId}/stream", "400", "an empty clan id, before the upgrade"},
		statusRow{"public GET routes", "429", "too many requests from one address"},
		statusRow{"GET /v1/stats/stream", "503", "the reader cap is reached"},
		statusRow{"GET /v1/history, /v1/incidents", "502", "the watchdog is unreachable"},
	)
	return rows
}

type closeRow struct {
	Code   string
	Reason string
}

func closeRows() []closeRow {
	return []closeRow{
		{strconv.Itoa(int(listeners.CloseAuthTimeout)), "no grant and proof within the auth window"},
		{"1008 auth failed", "after `" + constants.TypeAuthFail + "`: the grant or the proof was refused"},
		{"1008 grant revoked", "the grant was revoked while the stream was open"},
		{strconv.Itoa(int(listeners.ClosePongTimeout)) + " " + constants.ReasonPongTimeout, "no WebSocket pong frame answered a ping within the pong deadline"},
	}
}

type streamFrame struct {
	Frame     string `json:"frame"`
	Direction string `json:"direction"`
	Fields    string `json:"fields"`
}

func streamFrames() []streamFrame {
	return []streamFrame{
		{constants.TypeAuth, "consumer to relay", "`" + constants.FieldGrant + "`"},
		{constants.TypeChallenge, "relay to consumer", "`" + constants.FieldNonce + "`, a base64url string"},
		{constants.TypeProof, "consumer to relay", "`" + constants.FieldSignature + "`, over the nonce string as received"},
		{constants.TypeAuthOK, "relay to consumer", "none"},
		{constants.TypeAuthFail, "relay to consumer", "`" + constants.FieldReason + "`: `" + strings.Join([]string{constants.AuthFailAuthExpected, constants.AuthFailInvalidGrant, constants.AuthFailProofExpected, constants.AuthFailInvalidProof}, "`, `") + "`"},
		{constants.TypeEvent, "relay to consumer", "`" + constants.FieldEvent + "` (the event type), `" + constants.FieldID + "`, `" + constants.FieldAccountHash + "`, `" + constants.FieldData + "` (the plugin's event object)"},
		{constants.TypeSubscribe, "consumer to relay", "`" + constants.FieldEvents + "`, a list of event types that replaces the filter"},
		{constants.TypeUnsubscribe, "consumer to relay", "`" + constants.FieldEvents + "`, removed from the filter; an empty filter delivers every type"},
	}
}

func eventTypes(wire pluginWire) []string {
	out := make([]string, 0, len(wire.Events))
	for _, m := range wire.Events {
		out = append(out, m.Type)
	}
	sort.Strings(out)
	return out
}

func renderReferenceMarkdown(b *strings.Builder, wire pluginWire, docs eventDocs) {
	b.WriteString("## hosts\n\n| use | address |\n| --- | --- |\n")
	for _, h := range hosts() {
		fmt.Fprintf(b, "| %s | `%s` |\n", h.Use, h.Address)
	}
	b.WriteString("\n## authentication\n\n| scheme | where | how |\n| --- | --- | --- |\n")
	for _, s := range schemes() {
		fmt.Fprintf(b, "| %s | %s | %s |\n", s.Name, s.Where, s.How)
	}
	b.WriteString("\n## status codes\n\nEvery error is a status code with an empty body.\n\n| route | status | meaning |\n| --- | --- | --- |\n")
	for _, r := range statusRows() {
		fmt.Fprintf(b, "| `%s` | `%s` | %s |\n", r.Route, r.Code, r.Meaning)
	}
	b.WriteString("\n## stream close codes\n\n| code | reason |\n| --- | --- |\n")
	for _, c := range closeRows() {
		fmt.Fprintf(b, "| `%s` | %s |\n", c.Code, c.Reason)
	}
	b.WriteString("\n## stream frames\n\n| frame | direction | fields |\n| --- | --- | --- |\n")
	for _, f := range streamFrames() {
		fmt.Fprintf(b, "| `%s` | %s | %s |\n", f.Frame, f.Direction, f.Fields)
	}
	b.WriteString("\n## event fields\n\n")
	for _, event := range eventTypes(wire) {
		doc := docs.Events[event]
		fmt.Fprintf(b, "### %s\n\n%s\n\n| field | type | meaning |\n| --- | --- | --- |\n", event, doc.Summary)
		for _, name := range wireFields(wire, event) {
			f, _ := docs.field(event, name)
			fmt.Fprintf(b, "| `%s` | `%s` | %s |\n", name, f.Type, f.Meaning)
		}
		b.WriteString("\n")
	}
	b.WriteString("## shapes\n\n| shape | fields |\n| --- | --- |\n")
	for _, name := range sortedKeys(docs.Shapes) {
		fmt.Fprintf(b, "| `%s` | %s |\n", name, docs.Shapes[name])
	}
	b.WriteString("\n")
}

func wireFields(wire pluginWire, event string) []string {
	for _, m := range wire.Events {
		if m.Type == event {
			return m.Fields
		}
	}
	return nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func section(b *strings.Builder, id, title string) {
	fmt.Fprintf(b, "<h3 id=\"%s\" data-index>%s</h3>\n", id, html.EscapeString(title))
}

func prettyJSON(raw json.RawMessage) string {
	var out bytes.Buffer
	if json.Indent(&out, raw, "", "  ") != nil {
		return string(raw)
	}
	return out.String()
}

func renderEventsHTML(b *strings.Builder, wire pluginWire, docs eventDocs) {
	section(b, "api-events", fmt.Sprintf("Plugin events, protocol %d", wire.ProtocolVersion))
	b.WriteString("<p>Each event reaches your stream as the <code>data</code> of an <code>event</code> frame. Open an event to see its fields and an example.</p>\n")
	for _, event := range eventTypes(wire) {
		doc := docs.Events[event]
		fmt.Fprintf(b, "<details class=\"ref\" id=\"event-%s\" data-search><summary><code>%s</code> <span class=\"ref__note\">%s</span></summary>\n", event, event, html.EscapeString(doc.Summary))
		rows := [][]string{}
		for _, name := range wireFields(wire, event) {
			f, _ := docs.field(event, name)
			rows = append(rows, []string{name, f.Type, f.Meaning})
		}
		htmlTable(b, event+" fields", []string{"Field", "Type", "Meaning"}, rows)
		fmt.Fprintf(b, "<pre class=\"code__single\" data-lang=\"json\"><code>%s</code></pre>\n</details>\n", html.EscapeString(prettyJSON(doc.Example)))
	}
	section(b, "api-shapes", "Shapes")
	rows := [][]string{}
	for _, name := range sortedKeys(docs.Shapes) {
		rows = append(rows, []string{name, docs.Shapes[name]})
	}
	htmlTable(b, "Shapes", []string{"Shape", "Fields"}, rows)
}

func renderAccessHTML(b *strings.Builder) {
	section(b, "api-hosts", "Hosts")
	rows := [][]string{}
	for _, h := range hosts() {
		rows = append(rows, []string{h.Address, h.Use})
	}
	htmlTable(b, "Hosts", []string{"Address", "Use"}, rows)

	section(b, "api-auth", "Authentication")
	rows = rows[:0]
	for _, s := range schemes() {
		rows = append(rows, []string{s.Name, s.Where, s.How})
	}
	htmlTable(b, "Authentication", []string{"Scheme", "Where", "How"}, rows)

	section(b, "api-errors", "Status codes")
	b.WriteString("<p>Every error is a status code with an empty body.</p>\n")
	rows = rows[:0]
	previous := ""
	for _, r := range statusRows() {
		route := r.Route
		if route == previous {
			route = ""
		}
		previous = r.Route
		rows = append(rows, []string{route, r.Code, r.Meaning})
	}
	htmlTable(b, "Status codes", []string{"Route", "Status", "Meaning"}, rows)

	section(b, "api-close", "Stream close codes")
	rows = rows[:0]
	for _, c := range closeRows() {
		rows = append(rows, []string{c.Code, c.Reason})
	}
	htmlTable(b, "Stream close codes", []string{"Code", "Reason"}, rows)

	section(b, "api-stream", "Stream frames")
	rows = rows[:0]
	for _, f := range streamFrames() {
		rows = append(rows, []string{f.Frame, f.Direction, f.Fields})
	}
	htmlTable(b, "Stream frames", []string{"Frame", "Direction", "Fields"}, rows)
}
