package factories

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

func NewSessionID(now time.Time) string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(now.Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(b[:])
}
