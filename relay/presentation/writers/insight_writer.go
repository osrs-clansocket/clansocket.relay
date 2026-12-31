package writers

import (
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"regexp"
	"strings"
)

const (
	panelSuffix   = ".asset.html"
	consumersFile = "consumer.asset.json"
	streamsFile   = "switch.asset.json"
	documentType  = "<!doctype html>\n"
	secureScheme  = "https"
	EventAddress  = "/assets/protocol.generated.html#event-"
)

var tabPattern = regexp.MustCompile(`data-tab="([a-z]+)" data-panel="([a-z]+)"`)

type stream struct {
	Group  string
	Name   string
	Sends  string
	Events []string
}

type streams struct {
	Always  []stream
	Streams []stream
}

type consumer struct {
	Name    string
	URL     string
	Summary string
	Logo    string
}

func filled(text, opening, closing, content string) (string, error) {
	if count := strings.Count(text, opening); count != 1 {
		return "", fmt.Errorf("%q stands %d times", opening, count)
	}
	before, rest, _ := strings.Cut(text, opening)
	_, after, ok := strings.Cut(rest, closing)
	if !ok {
		return "", fmt.Errorf("%q has no %q after it", opening, closing)
	}
	return before + opening + content + closing + after, nil
}

func listed(files fs.FS, name string, into any) error {
	data, err := fs.ReadFile(files, name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func consumerCards(consumers []consumer) (string, error) {
	var b strings.Builder
	for _, c := range consumers {
		address, err := url.Parse(c.URL)
		if err != nil || address.Scheme != secureScheme || address.Host == "" {
			return "", fmt.Errorf("%s: the consumer %q names no https address", consumersFile, c.Name)
		}
		words := fmt.Sprintf(`<h3><a href="%s">%s</a></h3><p>%s</p>`,
			html.EscapeString(c.URL), html.EscapeString(c.Name), html.EscapeString(c.Summary))
		if c.Logo == "" {
			fmt.Fprintf(&b, `<div class="card">%s</div>`, words)
			continue
		}
		fmt.Fprintf(&b, `<div class="card card--logo"><img class="card__logo" src="/assets/%s" width="120" height="120" alt="" loading="lazy" /><div>%s</div></div>`,
			html.EscapeString(c.Logo), words)
	}
	return b.String(), nil
}

func streamRows(held []stream, grouped bool) string {
	var b strings.Builder
	for _, s := range held {
		group := html.EscapeString(s.Group)
		fmt.Fprintf(&b, `<tr data-group="%s"><td>%s</td>`, group, html.EscapeString(s.Name))
		if grouped {
			fmt.Fprintf(&b, "<td>%s</td>", group)
		}
		links := make([]string, 0, len(s.Events))
		for _, event := range s.Events {
			name := html.EscapeString(event)
			links = append(links, fmt.Sprintf(`<a href="%s%s"><code>%s</code></a>`, EventAddress, name, name))
		}
		fmt.Fprintf(&b, "<td>%s</td><td>%s</td></tr>", html.EscapeString(s.Sends), strings.Join(links, ", "))
	}
	return b.String()
}

func fills(files fs.FS) ([][3]string, error) {
	var directory struct{ Consumers []consumer }
	if err := listed(files, consumersFile, &directory); err != nil {
		return nil, err
	}
	var held streams
	if err := listed(files, streamsFile, &held); err != nil {
		return nil, err
	}
	cards, err := consumerCards(directory.Consumers)
	if err != nil {
		return nil, err
	}
	switches := len(held.Streams)
	return [][3]string{
		{`data-consumers="directory">`, "</div>", cards},
		{`data-home-consumers="count">`, "</span>", fmt.Sprint(len(directory.Consumers))},
		{`<tbody data-streams="always">`, "</tbody>", streamRows(held.Always, false)},
		{`<tbody data-streams="switches">`, "</tbody>", streamRows(held.Streams, true)},
		{"data-streams-count>", "</p>", fmt.Sprintf("%d of %d streams", switches, switches)},
	}, nil
}

func InsightHTML(files fs.FS, page string) ([]byte, error) {
	frame, err := fs.ReadFile(files, page)
	if err != nil {
		return nil, err
	}
	var panels strings.Builder
	for _, tab := range tabPattern.FindAllStringSubmatch(string(frame), -1) {
		panel, err := fs.ReadFile(files, tab[2]+panelSuffix)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&panels, "<div class=\"panel\" id=\"%s\" data-view=\"%s\">\n%s</div>\n",
			tab[1], tab[1], strings.TrimPrefix(string(panel), documentType))
	}
	text, err := filled(string(frame), `<main id="panel" tabindex="-1">`, "</main>", panels.String())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", page, err)
	}
	places, err := fills(files)
	if err != nil {
		return nil, err
	}
	for _, place := range places {
		if text, err = filled(text, place[0], place[1], place[2]); err != nil {
			return nil, fmt.Errorf("%s: %w", page, err)
		}
	}
	return []byte(text), nil
}
