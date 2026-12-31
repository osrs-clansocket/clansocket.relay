package policies

import (
	"strconv"
	"time"
)

const (
	CommandMaxSkew = 30 * time.Second
	CommandBodyCap = 1 << 16
)

func SignedRequest(timestamp int64, body []byte) []byte {
	prefix := strconv.FormatInt(timestamp, 10) + "\n"
	signed := make([]byte, 0, len(prefix)+len(body))
	signed = append(signed, prefix...)
	return append(signed, body...)
}

func WithinSkew(timestamp int64, now time.Time) bool {
	delta := now.UnixMilli() - timestamp
	if delta < 0 {
		delta = -delta
	}
	return delta <= CommandMaxSkew.Milliseconds()
}
