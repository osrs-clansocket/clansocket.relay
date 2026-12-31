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

	"relay/core/generators"
	"relay/core/types"
)

const (
	referenceOpening = documentType + `<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>ClanSocket API reference</title>
<link rel="icon" type="image/x-icon" href="/assets/icon.asset.ico" />
<link rel="stylesheet" href="/assets/theme.asset.css" />
<link rel="stylesheet" href="/assets/insight.asset.css" />
<link rel="stylesheet" href="/assets/guide.asset.css" />
</head>
<body>
<main class="contract">
<h1>ClanSocket API reference</h1>
<p class="lead">The page of the relay is <a href="/">clansocket.com</a>.</p>
`
	referenceClosing = "</main>\n</body>\n</html>\n"
)

func ProtocolHTML(wire types.Wire, docs types.EventDocs) string {
	var b strings.Builder

	b.WriteString(referenceOpening)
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
	b.WriteString(referenceClosing)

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
	for _, message := range generators.SortedEvents(wire) {
		event := message.Type
		doc := docs.Events[event]
		fmt.Fprintf(b, "<details class=\"ref\" id=\"event-%s\" data-search><summary><code>%s</code> <span class=\"ref__note\">%s</span></summary>\n", event, event, html.EscapeString(doc.Summary))
		rows := [][]string{}
		for _, name := range message.Fields {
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
	b.WriteString("<p>Every error is a status code with an empty body. A refused data request also names its reason.</p>\n")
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
