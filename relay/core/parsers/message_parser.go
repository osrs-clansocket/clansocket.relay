package parsers

import "encoding/binary"

const (
	shortHead   = 2
	maskBytes   = 4
	mediumBytes = 2
	longBytes   = 8
	mediumMark  = 126
	longMark    = 127
	lengthBits  = 0x7F
	maskBit     = 0x80
	finalBit    = 0x80
	codeBits    = 0x0F
	controlCode = 0x8
	longestHead = shortHead + longBytes + maskBytes
)

type MessageBounds struct {
	head   [longestHead]byte
	held   int
	left   uint64
	isOpen bool
}

func (b *MessageBounds) AtEnd() bool {
	return b.held == 0 && b.left == 0 && !b.isOpen
}

func (b *MessageBounds) Next(data []byte) int {
	taken := 0
	for taken < len(data) {
		if b.left > 0 {
			step := min(b.left, uint64(len(data)-taken))
			b.left -= step
			taken += int(step)
		} else {
			b.head[b.held] = data[taken]
			b.held++
			taken++
			if b.held < b.headLength() {
				continue
			}
			b.opened()
		}
		if b.AtEnd() {
			return taken
		}
	}
	return taken
}

func (b *MessageBounds) headLength() int {
	if b.held < shortHead {
		return shortHead
	}
	length := shortHead
	switch b.head[1] & lengthBits {
	case mediumMark:
		length += mediumBytes
	case longMark:
		length += longBytes
	}
	if b.head[1]&maskBit != 0 {
		length += maskBytes
	}
	return length
}

func (b *MessageBounds) opened() {
	switch length := b.head[1] & lengthBits; length {
	case mediumMark:
		b.left = uint64(binary.BigEndian.Uint16(b.head[shortHead:]))
	case longMark:
		b.left = binary.BigEndian.Uint64(b.head[shortHead:])
	default:
		b.left = uint64(length)
	}
	if b.head[0]&codeBits < controlCode {
		b.isOpen = b.head[0]&finalBit == 0
	}
	b.held = 0
}
