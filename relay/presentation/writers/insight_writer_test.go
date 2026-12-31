package writers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"relay/presentation/assets"
)

const (
	plantedFrame = `<a data-tab="first" data-panel="one"></a><a data-tab="second" data-panel="two"></a><main id="panel" tabindex="-1"></main>`
	plantedOne   = documentType + `<div data-consumers="directory"><p>Loading.</p></div><b data-home-consumers="count">-</b></span>`
	plantedTwo   = documentType + `<tbody data-streams="always"><tr></tr></tbody><tbody data-streams="switches"></tbody><p data-streams-count></p>`
)

func composed(t *testing.T) string {
	t.Helper()
	page, err := InsightHTML(assets.Files, assets.PageFile)
	if err != nil {
		t.Fatalf("the page was not composed: %v", err)
	}
	return string(page)
}

func planted(changed map[string]string) fstest.MapFS {
	texts := map[string]string{
		"page.html":         plantedFrame,
		"one" + panelSuffix: plantedOne,
		"two" + panelSuffix: plantedTwo,
		consumersFile:       `{"consumers":[{"name":"<script>","url":"https://a.test/?a&b","summary":"\"x\""}]}`,
		streamsFile:         `{"always":[{"name":"Identity","sends":"a","events":["identity"]}],"streams":[{"group":"G","name":"S","sends":"<b>","events":["x","y"]}]}`,
	}
	maps.Copy(texts, changed)
	files := fstest.MapFS{}
	for name, text := range texts {
		if text != "absent" {
			files[name] = &fstest.MapFile{Data: []byte(text)}
		}
	}
	return files
}

func TestThePageHoldsEachSectionOnceInTheOrderOfItsTabs(t *testing.T) {
	page := composed(t)
	tabs := tabPattern.FindAllStringSubmatch(page, -1)
	if len(tabs) != 11 {
		t.Fatalf("the navigation names %d sections, want 11", len(tabs))
	}
	last := 0
	for _, tab := range tabs {
		opening := `<div class="panel" id="` + tab[1] + `"`
		at := strings.Index(page, opening)
		if strings.Count(page, opening) != 1 || at < last {
			t.Errorf("the section %q stands %d times, first at %d", tab[1], strings.Count(page, opening), at)
		}
		last = at
	}
	if strings.Count(page, "<!doctype html>") != 1 || strings.Contains(page, "Loading") {
		t.Error("the page holds a second document type or a loading text")
	}
}

func TestEachInnerLinkLeadsToAPlaceThatExists(t *testing.T) {
	page := composed(t)
	reference, err := assets.Files.ReadFile("protocol.generated.html")
	if err != nil {
		t.Fatalf("the reference is not embedded: %v", err)
	}
	link := regexp.MustCompile(`href="(#|/assets/protocol\.generated\.html#)([^"]+)"`)
	checked := map[string]int{}
	for _, found := range link.FindAllStringSubmatch(page, -1) {
		where := page
		if found[1] != "#" {
			where = string(reference)
		}
		name, _, _ := strings.Cut(found[2], "?")
		if strings.Count(where, ` id="`+name+`"`) != 1 {
			t.Errorf("the link %q leads to %d places", found[0], strings.Count(where, ` id="`+name+`"`))
		}
		checked[found[1]]++
	}
	if len(checked) != 2 {
		t.Errorf("the page holds links of %d kinds, want 2", len(checked))
	}
	hidden := regexp.MustCompile(`(?s)<nav [^>]*hidden="hidden"[^>]*>.*?</nav>`)
	if lists := len(hidden.FindAllString(page, -1)); lists != 2 {
		t.Errorf("%d lists wait for the script, want the ranges and the repositories", lists)
	}
	for _, asked := range regexp.MustCompile(`href="#[^"?]*\?[^"]*"`).FindAllString(hidden.ReplaceAllString(page, ""), -1) {
		t.Errorf("the link %q needs a script to find its place, and shows without one", asked)
	}
}

func TestTheSiteRouteAdmitsEachListedRepositoryAndNoOther(t *testing.T) {
	template, err := os.ReadFile("../../../deploy/nginx/sites-available/clansocket.template")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("the site template stands in the workspace alone")
	}
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`location ~ "(\^/v1/commits/[^"]+)"`).FindSubmatch(template)
	if found == nil {
		t.Fatal("the site template holds no route for the commits")
	}
	route := regexp.MustCompile(string(found[1]))
	listed := regexp.MustCompile(`data-repository="([^"]+)"`).FindAllStringSubmatch(composed(t), -1)
	if len(listed) != 7 {
		t.Errorf("the page lists %d repositories, want 7", len(listed))
	}
	commit := "/" + strings.Repeat("a", 40)
	for _, repository := range listed {
		for _, path := range []string{repository[1], repository[1] + commit} {
			if !route.MatchString("/v1/commits/" + path) {
				t.Errorf("the route refuses %q", path)
			}
		}
	}
	for _, path := range []string{"", "voxlab", "clansocketxrelay", "clansocket.relay/../voxlab", "clansocket.relay/abc"} {
		if route.MatchString("/v1/commits/" + path) {
			t.Errorf("the route admits %q", path)
		}
	}
}

func TestEachIdStandsOnce(t *testing.T) {
	counted := map[string]int{}
	for _, found := range regexp.MustCompile(`\sid="([^"]+)"`).FindAllStringSubmatch(composed(t), -1) {
		counted[found[1]]++
	}
	for name, count := range counted {
		if count != 1 {
			t.Errorf("the id %q stands %d times", name, count)
		}
	}
	if len(counted) < 30 {
		t.Errorf("the page holds %d ids", len(counted))
	}
}

func TestThePageStatesEachStreamAndConsumerOfTheLists(t *testing.T) {
	page := composed(t)
	names := 0
	for _, file := range []string{consumersFile, streamsFile} {
		data, err := assets.Files.ReadFile(file)
		if err != nil {
			t.Fatalf("%s is not embedded: %v", file, err)
		}
		var lists map[string]json.RawMessage
		if err := json.Unmarshal(data, &lists); err != nil {
			t.Fatalf("%s does not parse: %v", file, err)
		}
		for _, list := range lists {
			var rows []struct{ Name string }
			if json.Unmarshal(list, &rows) != nil {
				continue
			}
			for _, row := range rows {
				names++
				if !strings.Contains(page, ">"+row.Name+"<") {
					t.Errorf("the page lacks %q of %s", row.Name, file)
				}
			}
		}
	}
	if names < 20 {
		t.Errorf("the lists hold %d names", names)
	}
}

func TestEachPictureOfThePageIsServed(t *testing.T) {
	shown := map[string]bool{}
	for _, found := range regexp.MustCompile(`<img[^>]* src="/assets/([^"]+)"`).FindAllStringSubmatch(composed(t), -1) {
		shown[found[1]] = true
		if data, err := assets.Files.ReadFile(found[1]); err != nil || len(data) == 0 {
			t.Errorf("the page shows %q, which is not embedded (%v)", found[1], err)
		}
	}
	if !shown["consumer.asset.png"] || !shown["guild.asset.png"] {
		t.Errorf("the page shows %v, and a logo of a listed service or server is absent", shown)
	}
}

func TestTextOfAListArrivesAsText(t *testing.T) {
	page, err := InsightHTML(planted(nil), "page.html")
	if err != nil {
		t.Fatalf("the planted page was not composed: %v", err)
	}
	for _, want := range []string{
		`<a href="https://a.test/?a&amp;b">&lt;script&gt;</a></h3><p>&#34;x&#34;</p>`,
		`<td>S</td><td>G</td><td>&lt;b&gt;</td>`,
		`<code>x</code></a>, <a href="` + EventAddress + `y">`,
		`data-streams-count>1 of 1 streams</p>`,
		`data-home-consumers="count">1</span>`,
	} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Contains(string(page), "<script>") {
		t.Error("a name of the list became an element")
	}
}

func TestAnAbsentOrBrokenPartIsNamed(t *testing.T) {
	for name, c := range map[string]struct {
		changed map[string]string
		want    string
	}{
		"section":  {map[string]string{"two" + panelSuffix: "absent"}, "two" + panelSuffix},
		"list":     {map[string]string{streamsFile: "absent"}, streamsFile},
		"text":     {map[string]string{streamsFile: "{"}, streamsFile},
		"place":    {map[string]string{"two" + panelSuffix: plantedOne}, "stands 2 times"},
		"lost":     {map[string]string{"two" + panelSuffix: ""}, `data-streams=\"always\"`},
		"address":  {map[string]string{consumersFile: `{"consumers":[{"name":"A","url":"javascript:x"}]}`}, `"A" names no https address`},
		"no host":  {map[string]string{consumersFile: `{"consumers":[{"name":"A","url":"https:/x"}]}`}, `"A" names no https address`},
		"no frame": {map[string]string{"page.html": "<main></main>"}, "page.html"},
	} {
		page, err := InsightHTML(planted(c.changed), "page.html")
		if err == nil || !strings.Contains(err.Error(), c.want) || page != nil {
			t.Errorf("%s: the writer answered %v, want %q", name, err, c.want)
		}
	}
}

func TestTwoCompositionsAreEqual(t *testing.T) {
	var files fs.FS = assets.Files
	first, err := InsightHTML(files, assets.PageFile)
	if err != nil {
		t.Fatalf("the page was not composed: %v", err)
	}
	for range 5 {
		if again, err := InsightHTML(files, assets.PageFile); err != nil || !bytes.Equal(first, again) {
			t.Fatalf("a second composition differs (%v)", err)
		}
	}
}
