package writers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"reflect"
	"slices"
	"strings"

	"relay/core/constants"
	"relay/core/generators"
	"relay/core/types"
)

const (
	wireSource      = "core/declarations/wire.declaration.json"
	fieldSource     = "core/declarations/field.declaration.json"
	protocolCommand = "runtime/protocol/entrypoints"
)

func ProtocolMarkdown(wire types.Wire, docs types.EventDocs) string {
	var b strings.Builder
	b.WriteString("# ClanSocket relay wire contract\n\n")
	b.WriteString("Generated from the Go wire types, `" + wireSource + "` and `" + fieldSource + "` by `" + protocolCommand + "`. Do not edit; change the source and run `go run ./" + protocolCommand + "`.\n\n")
	referenceMarkdown(&b, wire, docs)

	b.WriteString("## endpoints\n\n")
	b.WriteString("| method | path | auth | request | response |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, e := range generators.Endpoints() {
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
	for _, f := range generators.PluginFrames() {
		fmt.Fprintf(&b, "| `%s` | %s |\n", f.Type, fieldList(generators.FrameFieldNames(f)))
	}
	b.WriteString("\n")

	b.WriteString("## consumer commands\n\n")
	b.WriteString("What a consumer sends on `POST /v1/clans/{clanId}/commands` as `{type, payload}`. The relay copies the listed `payload` fields flat into the plugin frame and drops every other field.\n\n")
	b.WriteString("| command | payload fields |\n")
	b.WriteString("| --- | --- |\n")
	for _, c := range generators.CommandSpecs() {
		fmt.Fprintf(&b, "| `%s` | %s |\n", c.Type, fieldList(c.Fields))
	}
	b.WriteString("\n")

	b.WriteString("## structures\n\n")
	for _, s := range generators.StructDocs() {
		fmt.Fprintf(&b, "### %s\n\n%s\n\n", s.Name, s.Note)
		b.WriteString("| field | json | type |\n")
		b.WriteString("| --- | --- | --- |\n")
		for _, f := range s.Fields {
			fmt.Fprintf(&b, "| %s | `%s` | `%s` |\n", f.Name, f.JSON, f.Type)
		}
		b.WriteString("\n")
	}

	fmt.Fprintf(&b, "## stats\n\nThe body of `GET /v1/stats` and of each `event: stats` frame on `GET /v1/stats/stream`, schema %d. Fields are only ever added; a consumer ignores a field it does not know. Every figure is relay-wide and carries no clan, member, account or payload data.\n\n", types.StatsSchema)
	b.WriteString("| field | type | meaning |\n| --- | --- | --- |\n")
	for _, f := range generators.StatsFields(reflect.TypeOf(types.Stats{}), "") {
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

func ProtocolHTML(wire types.Wire, docs types.EventDocs) string {
	var b strings.Builder

	b.WriteString("<!doctype html>\n")
	accessHTML(&b)
	endpointsHTML(&b)

	section(&b, "api-commands", "Consumer commands")
	rows := [][]string{}
	for _, c := range generators.CommandSpecs() {
		rows = append(rows, []string{c.Type, plainList(c.Fields)})
	}
	htmlTable(&b, "Consumer commands", []string{"Command", "Payload fields"}, rows)

	eventsHTML(&b, wire, docs)

	section(&b, "api-stats", "Stats payload")
	rows = rows[:0]
	for _, f := range generators.StatsFields(reflect.TypeOf(types.Stats{}), "") {
		rows = append(rows, []string{f.JSON, f.Type, f.Note})
	}
	htmlTable(&b, "Stats payload", []string{"Field", "Type", "Meaning"}, rows)

	return b.String()
}

func ProtocolJSON(wire types.Wire, docs types.EventDocs) string {
	out, err := json.MarshalIndent(generators.Spec(wire, docs), "", "  ")
	if err != nil {
		return ""
	}
	return string(out) + "\n"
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

func endpointsHTML(b *strings.Builder) {
	section(b, "api-endpoints", "Endpoints")
	for _, e := range generators.Endpoints() {
		if ex, ok := generators.EndpointExamples[e.Path]; ok {
			e.Example, e.ExampleLang = ex.Text, ex.Lang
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

func referenceMarkdown(b *strings.Builder, wire types.Wire, docs types.EventDocs) {
	b.WriteString("## hosts\n\n| use | address |\n| --- | --- |\n")
	for _, h := range generators.Hosts() {
		fmt.Fprintf(b, "| %s | `%s` |\n", h.Use, h.Address)
	}
	b.WriteString("\n## authentication\n\n| scheme | where | how |\n| --- | --- | --- |\n")
	for _, s := range generators.Schemes() {
		fmt.Fprintf(b, "| %s | %s | %s |\n", s.Name, s.Where, s.How)
	}
	b.WriteString("\n## status codes\n\nEvery error is a status code with an empty body.\n\n| route | status | meaning |\n| --- | --- | --- |\n")
	for _, r := range generators.StatusRows() {
		fmt.Fprintf(b, "| `%s` | `%s` | %s |\n", r.Route, r.Code, r.Meaning)
	}
	b.WriteString("\n## stream close codes\n\n| code | reason |\n| --- | --- |\n")
	for _, c := range generators.CloseRows() {
		fmt.Fprintf(b, "| `%s` | %s |\n", c.Code, c.Reason)
	}
	b.WriteString("\n## stream frames\n\n| frame | direction | fields |\n| --- | --- | --- |\n")
	for _, f := range generators.StreamFrames() {
		fmt.Fprintf(b, "| `%s` | %s | %s |\n", f.Frame, f.Direction, f.Fields)
	}
	b.WriteString("\n## event fields\n\n")
	for _, event := range generators.EventTypes(wire) {
		doc := docs.Events[event]
		fmt.Fprintf(b, "### %s\n\n%s\n\n| field | type | meaning |\n| --- | --- | --- |\n", event, doc.Summary)
		for _, name := range generators.WireFields(wire, event) {
			f, _ := docs.Field(event, name)
			fmt.Fprintf(b, "| `%s` | `%s` | %s |\n", name, f.Type, f.Meaning)
		}
		b.WriteString("\n")
	}
	b.WriteString("## shapes\n\n| shape | fields |\n| --- | --- |\n")
	for _, name := range slices.Sorted(maps.Keys(docs.Shapes)) {
		fmt.Fprintf(b, "| `%s` | %s |\n", name, docs.Shapes[name])
	}
	b.WriteString("\n")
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

func eventsHTML(b *strings.Builder, wire types.Wire, docs types.EventDocs) {
	section(b, "api-events", fmt.Sprintf("Plugin events, protocol %d", wire.ProtocolVersion))
	b.WriteString("<p>Each event reaches your stream as the <code>data</code> of an <code>event</code> frame. Open an event to see its fields and an example.</p>\n")
	for _, event := range generators.EventTypes(wire) {
		doc := docs.Events[event]
		fmt.Fprintf(b, "<details class=\"ref\" id=\"event-%s\" data-search><summary><code>%s</code> <span class=\"ref__note\">%s</span></summary>\n", event, event, html.EscapeString(doc.Summary))
		rows := [][]string{}
		for _, name := range generators.WireFields(wire, event) {
			f, _ := docs.Field(event, name)
			rows = append(rows, []string{name, f.Type, f.Meaning})
		}
		htmlTable(b, event+" fields", []string{"Field", "Type", "Meaning"}, rows)
		fmt.Fprintf(b, "<pre class=\"code__single\" data-lang=\"json\"><code>%s</code></pre>\n</details>\n", html.EscapeString(prettyJSON(doc.Example)))
	}
	section(b, "api-shapes", "Shapes")
	rows := [][]string{}
	for _, name := range slices.Sorted(maps.Keys(docs.Shapes)) {
		rows = append(rows, []string{name, docs.Shapes[name]})
	}
	htmlTable(b, "Shapes", []string{"Shape", "Fields"}, rows)
}

func accessHTML(b *strings.Builder) {
	section(b, "api-hosts", "Hosts")
	rows := [][]string{}
	for _, h := range generators.Hosts() {
		rows = append(rows, []string{h.Address, h.Use})
	}
	htmlTable(b, "Hosts", []string{"Address", "Use"}, rows)

	section(b, "api-auth", "Authentication")
	rows = rows[:0]
	for _, s := range generators.Schemes() {
		rows = append(rows, []string{s.Name, s.Where, s.How})
	}
	htmlTable(b, "Authentication", []string{"Scheme", "Where", "How"}, rows)

	section(b, "api-errors", "Status codes")
	b.WriteString("<p>Every error is a status code with an empty body.</p>\n")
	rows = rows[:0]
	previous := ""
	for _, r := range generators.StatusRows() {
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
	for _, c := range generators.CloseRows() {
		rows = append(rows, []string{c.Code, c.Reason})
	}
	htmlTable(b, "Stream close codes", []string{"Code", "Reason"}, rows)

	section(b, "api-stream", "Stream frames")
	rows = rows[:0]
	for _, f := range generators.StreamFrames() {
		rows = append(rows, []string{f.Frame, f.Direction, f.Fields})
	}
	htmlTable(b, "Stream frames", []string{"Frame", "Direction", "Fields"}, rows)
}
