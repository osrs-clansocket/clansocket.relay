package types

import "time"

const RelayStateVersion = 1

type PartKind string

const (
	PartAsk      PartKind = "ask"
	PartRefused  PartKind = "refused"
	PartListener PartKind = "listener"
	PartMarks    PartKind = "marks"
	PartRevoked  PartKind = "revoked"
	PartFigures  PartKind = "figures"
	PartLine     PartKind = "line"
	PartWhole    PartKind = "whole"
	PartReady    PartKind = "ready"
	PartGo       PartKind = "go"
	PartStay     PartKind = "stay"
)

type RelayPart struct {
	Kind       PartKind         `json:"kind"`
	Version    int              `json:"version,omitempty"`
	Count      int              `json:"count,omitempty"`
	Marks      []BatchMark      `json:"marks,omitempty"`
	Revoked    map[string]int64 `json:"revoked,omitempty"`
	Session    *SessionState    `json:"session,omitempty"`
	Subscriber *SubscriberState `json:"subscriber,omitempty"`
	Rest       []byte           `json:"rest,omitempty"`
	Figures    *RelayFigures    `json:"figures,omitempty"`
}

type RelayFigures struct {
	StartedAtMs int64            `json:"startedAtMs"`
	Dropped     uint64           `json:"dropped"`
	Batches     BatchTotals      `json:"batches"`
	Sockets     SocketTotals     `json:"sockets"`
	Streams     SubscriberTotals `json:"streams"`
	Consents    ConsentReading   `json:"consents"`
	Commands    CommandReading   `json:"commands"`
}

type BatchTotals struct {
	Accepted   map[string]uint64 `json:"accepted"`
	Refused    map[string]uint64 `json:"refused"`
	Events     uint64            `json:"events"`
	Duplicates uint64            `json:"duplicates"`
	Throttled  uint64            `json:"throttled"`
}

type SocketTotals struct {
	Connections   uint64            `json:"connections"`
	Authenticated uint64            `json:"authenticated"`
	Disconnects   map[string]uint64 `json:"disconnects"`
	BytesIn       uint64            `json:"bytesIn"`
	BytesOut      uint64            `json:"bytesOut"`
	RecentPing    []RecentSlot      `json:"recentPing,omitempty"`
	Session       []uint64          `json:"session"`
}

type RecentSlot struct {
	Period int64    `json:"period"`
	Counts []uint64 `json:"counts"`
}

type SubscriberTotals struct {
	Sockets      SocketTotals      `json:"sockets"`
	AuthFailures map[string]uint64 `json:"authFailures"`
	Delivered    uint64            `json:"delivered"`
}

type BatchMark struct {
	Account string `json:"account"`
	Run     string `json:"run"`
	Origin  int64  `json:"origin"`
	SeenAt  int64  `json:"seenAt"`
}

type BucketState struct {
	Capacity float64   `json:"capacity"`
	Tokens   float64   `json:"tokens"`
	Refill   float64   `json:"refill"`
	Last     time.Time `json:"last"`
}

type RejectCounts struct {
	Unauthed  int `json:"unauthed"`
	Stale     int `json:"stale"`
	LoggedOut int `json:"loggedOut"`
}

type SessionState struct {
	ID              string            `json:"id"`
	Identity        Identity          `json:"identity"`
	OpenedAt        time.Time         `json:"openedAt"`
	LastSeq         int64             `json:"lastSeq"`
	Rejects         RejectCounts      `json:"rejects"`
	IsAuthenticated bool              `json:"isAuthenticated"`
	ClanID          string            `json:"clanId"`
	IsClanVerified  bool              `json:"isClanVerified"`
	AccountHash     string            `json:"accountHash"`
	FoldedRSN       string            `json:"foldedRsn"`
	PluginVersion   string            `json:"pluginVersion"`
	Run             string            `json:"run"`
	Bucket          BucketState       `json:"bucket"`
	Snapshots       map[string]string `json:"snapshots"`
	Grants          []string          `json:"grants,omitempty"`
}

type SubscriberState struct {
	ID        string    `json:"id"`
	ClanID    string    `json:"clanId"`
	GrantID   string    `json:"grantId"`
	Consumer  string    `json:"consumer"`
	Granted   []string  `json:"granted"`
	Filter    []string  `json:"filter"`
	OpenedAt  time.Time `json:"openedAt"`
	ExpiresAt int64     `json:"expiresAt,omitempty"`
}
