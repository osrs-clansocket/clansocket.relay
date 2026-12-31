package writers

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"relay/core/constants"
	"relay/core/generators"
	"relay/core/types"
)

const (
	wireSource      = "core/declarations/wire.generated.json"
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
		fmt.Fprintf(&b, "| %s | `%s` | %s | %s | %s |\n", e.Method, cell(e.Path), cell(e.Auth), cell(e.Request), cell(e.Response))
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

func ProtocolJSON(wire types.Wire, docs types.EventDocs, words types.Vocabulary) string {
	out, err := json.MarshalIndent(generators.Spec(wire, docs, words), "", "  ")
	if err != nil {
		return ""
	}
	return string(out) + "\n"
}

func cell(text string) string {
	return strings.ReplaceAll(text, "|", `\|`)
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

func referenceMarkdown(b *strings.Builder, wire types.Wire, docs types.EventDocs) {
	b.WriteString("## hosts\n\n| use | address |\n| --- | --- |\n")
	for _, h := range generators.Hosts() {
		fmt.Fprintf(b, "| %s | `%s` |\n", h.Use, h.Address)
	}
	b.WriteString("\n## authentication\n\n| scheme | where | how |\n| --- | --- | --- |\n")
	for _, s := range generators.Schemes() {
		fmt.Fprintf(b, "| %s | %s | %s |\n", s.Name, s.Where, s.How)
	}
	b.WriteString("\n## status codes\n\nEvery error is a status code with an empty body. A refused data request also names its reason.\n\n| route | status | meaning |\n| --- | --- | --- |\n")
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
	for _, event := range generators.SortedEvents(wire) {
		doc := docs.Events[event.Type]
		fmt.Fprintf(b, "### %s\n\n%s\n\n| field | type | meaning |\n| --- | --- | --- |\n", event.Type, doc.Summary)
		for _, name := range event.Fields {
			f, _ := docs.Field(event.Type, name)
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
