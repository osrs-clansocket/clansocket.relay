package adapters

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"syscall"
	"time"

	"relay/core/types"
)

const (
	partBytes       = 1 << 17
	descriptorBytes = 4
)

var (
	ErrPartTooLong = errors.New("a part is longer than one packet")
	errPartCut     = errors.New("a part arrived cut")
	errDescriptors = errors.New("a part carries another count of descriptors than one")
)

type Passage struct {
	conn *net.UnixConn
}

func NewPassage(conn *net.UnixConn) *Passage {
	return &Passage{conn: conn}
}

func (p *Passage) Close() error {
	return p.conn.Close()
}

func (p *Passage) Send(part types.RelayPart, file *os.File, within time.Duration) error {
	payload, err := json.Marshal(part)
	if err != nil {
		return err
	}
	if len(payload) > partBytes {
		return ErrPartTooLong
	}
	if err := p.conn.SetWriteDeadline(time.Now().Add(within)); err != nil {
		return err
	}
	if file == nil {
		_, _, err = p.conn.WriteMsgUnix(payload, nil, nil)
		return err
	}
	raw, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var sent error
	if err := raw.Control(func(fd uintptr) {
		_, _, sent = p.conn.WriteMsgUnix(payload, syscall.UnixRights(int(fd)), nil)
	}); err != nil {
		return err
	}
	return sent
}

func (p *Passage) Receive(within time.Duration) (types.RelayPart, *os.File, error) {
	if err := p.conn.SetReadDeadline(time.Now().Add(within)); err != nil {
		return types.RelayPart{}, nil, err
	}
	payload := make([]byte, partBytes)
	rights := make([]byte, syscall.CmsgSpace(descriptorBytes))
	n, carried, flags, _, err := p.conn.ReadMsgUnix(payload, rights)
	if err != nil {
		return types.RelayPart{}, nil, err
	}
	file, err := descriptor(rights[:carried])
	if err != nil {
		return types.RelayPart{}, nil, err
	}
	var part types.RelayPart
	if flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0 {
		err = errPartCut
	} else {
		err = json.Unmarshal(payload[:n], &part)
	}
	if err != nil {
		_ = file.Close()
		return types.RelayPart{}, nil, err
	}
	return part, file, nil
}

func descriptor(rights []byte) (*os.File, error) {
	if len(rights) == 0 {
		return nil, nil
	}
	messages, err := syscall.ParseSocketControlMessage(rights)
	if err != nil {
		return nil, err
	}
	if len(messages) != 1 {
		return nil, errDescriptors
	}
	held, err := syscall.ParseUnixRights(&messages[0])
	if err != nil {
		return nil, err
	}
	if len(held) != 1 {
		return nil, errDescriptors
	}
	return os.NewFile(uintptr(held[0]), "passed"), nil
}
