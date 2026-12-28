package signals

import (
	"net"
	"strings"
)

const (
	NoticeSocketVar = "NOTIFY_SOCKET"
	Ready           = "READY=1"
	abstractMark    = "@"
	abstractByte    = "\x00"
	datagram        = "unixgram"
)

func Notify(socket, state string) error {
	if socket == "" {
		return nil
	}
	name := socket
	if strings.HasPrefix(socket, abstractMark) {
		name = abstractByte + strings.TrimPrefix(socket, abstractMark)
	}
	conn, err := net.DialUnix(datagram, nil, &net.UnixAddr{Name: name, Net: datagram})
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	_, err = conn.Write([]byte(state))
	return err
}
