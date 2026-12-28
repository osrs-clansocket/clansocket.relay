package parsers

import (
	"bytes"
	"testing"
)

func framed(first byte, masked bool, length int) []byte {
	mask := byte(0)
	if masked {
		mask = 0x80
	}
	var head []byte
	switch {
	case length < 126:
		head = []byte{first, mask | byte(length)}
	case length < 1<<16:
		head = []byte{first, mask | 126, byte(length >> 8), byte(length)}
	default:
		head = []byte{first, mask | 127, 0, 0, 0, 0, byte(length >> 24), byte(length >> 16), byte(length >> 8), byte(length)}
	}
	if masked {
		head = append(head, 0xFF, 0xFF, 0xFF, 0xFF)
	}
	return append(head, bytes.Repeat([]byte{0x81}, length)...)
}

func TestEachWholeMessageEndsWhereItsLastByteStands(t *testing.T) {
	split := append(framed(0x01, true, 3), framed(0x89, true, 4)...)
	split = append(split, framed(0x80, true, 5)...)
	messages := [][]byte{
		framed(0x81, true, 0), framed(0x81, true, 1), framed(0x82, false, 125), framed(0x81, true, 126),
		framed(0x81, true, 65535), framed(0x81, false, 65536), split, framed(0x8A, true, 0), framed(0x81, true, 7),
	}
	stream := bytes.Join(messages, nil)
	for _, cut := range []int{1, 2, 3, 7, 4096, len(stream)} {
		var bounds MessageBounds
		var ends []int
		for at := 0; at < len(stream); {
			taken := bounds.Next(stream[at:min(at+cut, len(stream))])
			if taken == 0 {
				t.Fatalf("a cut of %d takes nothing at byte %d", cut, at)
			}
			at += taken
			if bounds.AtEnd() {
				ends = append(ends, at)
			}
		}
		want := 0
		if len(ends) != len(messages) {
			t.Fatalf("a cut of %d finds %d ends, want %d", cut, len(ends), len(messages))
		}
		for i, message := range messages {
			want += len(message)
			if ends[i] != want {
				t.Errorf("a cut of %d ends message %d at byte %d, want %d", cut, i, ends[i], want)
			}
		}
	}
}

func TestNoEndStandsInsideAMessage(t *testing.T) {
	for name, part := range map[string][]byte{
		"one byte of a head":         {0x81},
		"a head without its payload": framed(0x81, true, 3)[:6],
		"a first part":               framed(0x01, true, 3),
		"a ping between two parts":   append(framed(0x01, true, 3), framed(0x89, true, 0)...),
	} {
		var bounds MessageBounds
		if taken := bounds.Next(part); taken != len(part) || bounds.AtEnd() {
			t.Errorf("%s: took %d of %d bytes, at an end: %v", name, taken, len(part), bounds.AtEnd())
		}
	}
}
