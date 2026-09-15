// Package types holds the shapes that cross the plugin boundary.
//
// These are the canonical contract. The TypeScript declarations the panel and
// docs site consume are generated from here, so a field added in this file is
// a field the generated reference gains; a field renamed here is a drift the
// build catches rather than a reader discovers.
package types

import "encoding/json"

// Envelope is one batch as the plugin assembles it.
//
// Seq is monotonic within a single plugin session and resets on LOGIN_SCREEN.
// It orders one session's batches against each other and carries no meaning
// across sessions or across players. Two players routinely produce the same
// Seq, and one player produces the same Seq twice across a logout. Nothing
// downstream may treat it as a platform-wide ordinal.
type Envelope struct {
	Seq    int64   `json:"seq"`
	Tick   int64   `json:"tick"`
	Events []Event `json:"events"`
}

// Event is one telemetry item inside a batch. Fields carries the type-specific
// body undecoded: ingest forwards payloads rather than interpreting them, so
// decoding the body here would be work done for nobody.
type Event struct {
	Type      string          `json:"type"`
	DedupHash string          `json:"dedupHash,omitempty"`
	Fields    json.RawMessage `json:"-"`
}

// Frame is a single typed message in either direction. The plugin dispatches on
// Type and ignores anything it does not recognise, so an unknown Type is a
// silent no-op at the client rather than an error.
type Frame struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// Identity is what the plugin asserts about who is connected. Every field is a
// claim until the gate has checked it.
type Identity struct {
	AccountHash string `json:"accountHash"`
	RSN         string `json:"rsn"`
	ClanName    string `json:"clanName"`
	LoggedIn    bool   `json:"loggedIn"`
	ObservedAt  int64  `json:"observedAt"`
}

// Tagged is a payload that has passed the gate and been attributed to a clan.
// It is the only shape fan-out accepts, which is what makes it impossible to
// forward something unattributed by accident.
//
// ReceivedAt is stamped by us, not by the plugin. A client-supplied timestamp
// is a claim; this one is the fact of arrival.
type Tagged struct {
	ClanID      string
	AccountHash string
	EventType   string
	ReceivedAt  int64
	Body        json.RawMessage
}
