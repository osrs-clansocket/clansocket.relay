package types

import "encoding/json"

type StructField struct {
	Name string
	JSON string
	Type string
}

type StructDoc struct {
	Name   string
	Note   string
	Fields []StructField
}

type Endpoint struct {
	Method      string
	Path        string
	Auth        string
	Request     string
	Response    string
	Example     string
	ExampleLang string
}

type Example struct {
	Lang string
	Text string
}

type CommandSpec struct {
	Type   string   `json:"type"`
	Fields []string `json:"payloadFields"`
}

type FieldDoc struct {
	Type    string `json:"type"`
	Meaning string `json:"meaning"`
}

type EventDoc struct {
	Summary string              `json:"summary"`
	Fields  map[string]FieldDoc `json:"fields"`
	Example json.RawMessage     `json:"example"`
}

type EventDocs struct {
	Schema int                 `json:"schema"`
	Shapes map[string]string   `json:"shapes"`
	Common map[string]FieldDoc `json:"common"`
	Events map[string]EventDoc `json:"events"`
}

const SelfEvident = "-"

func Told(text string) string {
	if text == SelfEvident {
		return ""
	}
	return text
}

func (d EventDocs) Field(event, name string) (FieldDoc, bool) {
	f, ok := d.Events[event].Fields[name]
	if !ok {
		f, ok = d.Common[name]
	}
	f.Meaning = Told(f.Meaning)
	return f, ok
}

type Host struct {
	Use     string
	Address string
}

type Scheme struct {
	Name  string
	Where string
	How   string
}

type StatusRow struct {
	Route   string `json:"route"`
	Code    string `json:"status"`
	Meaning string `json:"meaning"`
}

type CloseRow struct {
	Code   string
	Reason string
}

type StreamFrame struct {
	Frame     string `json:"frame"`
	Direction string `json:"direction"`
	Fields    string `json:"fields"`
}

type StatsField struct {
	JSON string `json:"field"`
	Type string `json:"type"`
	Note string `json:"meaning"`
}

type SpecEvent struct {
	Type    string              `json:"type"`
	Summary string              `json:"summary"`
	Fields  map[string]FieldDoc `json:"fields"`
	Example json.RawMessage     `json:"example"`
}

type SpecEndpoint struct {
	Method   string `json:"method"`
	Path     string `json:"path"`
	Auth     string `json:"auth"`
	Request  string `json:"request"`
	Response string `json:"response"`
}

type ProtocolSpec struct {
	Schema          int               `json:"schema"`
	ProtocolVersion int               `json:"protocolVersion"`
	Hosts           map[string]string `json:"hosts"`
	Endpoints       []SpecEndpoint    `json:"endpoints"`
	Statuses        []StatusRow       `json:"statuses"`
	StreamFrames    []StreamFrame     `json:"streamFrames"`
	Commands        []CommandSpec     `json:"commands"`
	Events          []SpecEvent       `json:"events"`
	Shapes          map[string]string `json:"shapes"`
	Stats           []StatsField      `json:"stats"`
	Words           []WordList        `json:"words"`
}

type Word struct {
	Word string `json:"word"`
	Text string `json:"text"`
}

type WordList struct {
	List    string `json:"list"`
	Program string `json:"program"`
	Words   []Word `json:"words"`
}

type Vocabulary struct {
	Lists []WordList `json:"lists"`
}
