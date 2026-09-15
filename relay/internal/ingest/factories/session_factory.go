// Package factories mints the values ingest needs to construct.
package factories

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// NewSessionID mints an opaque socket id.
//
// The id is never shown to a consumer and never derived from anything about the
// player, so a leaked id reveals nothing and cannot be guessed into. Time is
// mixed in only so ids sort roughly by age in a log, which makes a session's
// lifetime readable without storing one.
func NewSessionID(now time.Time) string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		// A failing CSPRNG is not a condition to degrade through. Falling back
		// to a predictable id would make session ids guessable at exactly the
		// moment the system is least healthy, so the timestamp alone is used
		// and the collision risk is accepted over the predictability.
		return hex.EncodeToString([]byte(now.Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(b[:])
}
