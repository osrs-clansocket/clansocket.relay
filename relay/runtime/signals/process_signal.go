package signals

import (
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const (
	NoticeSocketVar = "NOTIFY_SOCKET"
	Ready           = "READY=1"
	abstractMark    = "@"
	abstractByte    = "\x00"
	datagram        = "unixgram"
)

func Main(pid int) string {
	return "MAINPID=" + strconv.Itoa(pid) + "\n" + Ready
}

func Successor(words []string, ended func(error)) (int, error) {
	next := exec.Command(words[0], words[1:]...)
	next.Stdout, next.Stderr = os.Stdout, os.Stderr
	if err := next.Start(); err != nil {
		return 0, err
	}
	go func() { ended(next.Wait()) }()
	return next.Process.Pid, nil
}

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
