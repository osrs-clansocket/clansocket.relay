package listeners

import (
	"encoding/json"

	"clansocket-go-app/internal/ingest/stores"
)

type DataSink interface {
	Respond(id int64, clanID, accountHash, action string) bool
	Collect(id int64, clanID, accountHash, switchName string, event json.RawMessage) bool
	Gone(accountHash string)
}

func (l *Listener) handleDataResponse(sess *stores.Session, data []byte) {
	if l.data == nil {
		return
	}
	var in struct {
		RequestID int64  `json:"requestId"`
		Action    string `json:"action"`
	}
	if json.Unmarshal(data, &in) != nil {
		return
	}
	clanID, _ := sess.Clan()
	hash, _ := sess.Account()
	l.data.Respond(in.RequestID, clanID, hash, in.Action)
}

func (l *Listener) handleDataItems(sess *stores.Session, data []byte) {
	if l.data == nil {
		return
	}
	var in struct {
		RequestID int64 `json:"requestId"`
		Items     []struct {
			Switch string          `json:"switch"`
			Event  json.RawMessage `json:"event"`
		} `json:"items"`
	}
	if json.Unmarshal(data, &in) != nil {
		return
	}
	clanID, _ := sess.Clan()
	hash, _ := sess.Account()
	for _, item := range in.Items {
		l.data.Collect(in.RequestID, clanID, hash, item.Switch, item.Event)
	}
}

func (l *Listener) accountGone(hash string) {
	if l.data == nil || hash == "" || l.sessions.HoldsAccount(hash) {
		return
	}
	l.data.Gone(hash)
}

func (l *Listener) accountLoggedOut(sess *stores.Session) {
	if l.data == nil {
		return
	}
	if hash, _ := sess.Account(); hash != "" {
		l.data.Gone(hash)
	}
}
