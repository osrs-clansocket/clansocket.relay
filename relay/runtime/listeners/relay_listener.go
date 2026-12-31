package listeners

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"syscall"

	"relay/runtime/adapters"
	"relay/runtime/coordinators"
)

const (
	passageNet  = "unixpacket"
	passageMode = 0o600
)

type RelayListener struct {
	listener *net.UnixListener
	giver    coordinators.Giver
}

func RunningRelay(path string) (*adapters.Passage, error) {
	conn, err := net.DialUnix(passageNet, nil, &net.UnixAddr{Name: path, Net: passageNet})
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return adapters.NewPassage(conn), nil
}

func NewRelayListener(path string, giver coordinators.Giver) (*RelayListener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	listener, err := net.ListenUnix(passageNet, &net.UnixAddr{Name: path, Net: passageNet})
	if err != nil {
		return nil, err
	}
	listener.SetUnlinkOnClose(false)
	if err := os.Chmod(path, passageMode); err != nil {
		_ = listener.Close()
		return nil, err
	}
	return &RelayListener{listener: listener, giver: giver}, nil
}

func (l *RelayListener) Serve(failed func(error)) (coordinators.Given, error) {
	defer func() { _ = l.listener.Close() }()
	for {
		conn, err := l.listener.AcceptUnix()
		if err != nil {
			return coordinators.Given{}, err
		}
		passage := adapters.NewPassage(conn)
		given, err := l.giver.Give(passage)
		_ = passage.Close()
		if err == nil {
			return given, nil
		}
		failed(err)
	}
}
