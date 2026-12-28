package signals

import (
	"net"
	"path/filepath"
	"testing"
	"time"
)

func listened(t *testing.T, name string) *net.UnixConn {
	t.Helper()
	conn, err := net.ListenUnixgram(datagram, &net.UnixAddr{Name: name, Net: datagram})
	if err != nil {
		t.Fatalf("the planted socket could not listen: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func received(t *testing.T, conn *net.UnixConn) string {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buffer := make([]byte, 64)
	n, err := conn.Read(buffer)
	if err != nil {
		t.Fatalf("the planted socket received nothing: %v", err)
	}
	return string(buffer[:n])
}

func TestTheReadyNoticeReachesASocketByPathAndByAbstractName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notify.sock")
	byPath := listened(t, path)
	if err := Notify(path, Ready); err != nil {
		t.Fatalf("the notice to a path failed: %v", err)
	}
	if got := received(t, byPath); got != Ready {
		t.Fatalf("the socket by path received %q, want %q", got, Ready)
	}
	abstract := "relay-notice-" + filepath.Base(t.TempDir())
	byName := listened(t, abstractByte+abstract)
	if err := Notify(abstractMark+abstract, Ready); err != nil {
		t.Fatalf("the notice to an abstract name failed: %v", err)
	}
	if got := received(t, byName); got != Ready {
		t.Fatalf("the abstract socket received %q, want %q", got, Ready)
	}
}

func TestNoSocketSendsNothingAndAMissingOneIsAnError(t *testing.T) {
	if err := Notify("", Ready); err != nil {
		t.Fatalf("an empty socket answered %v, want nothing sent", err)
	}
	if err := Notify(filepath.Join(t.TempDir(), "absent.sock"), Ready); err == nil {
		t.Fatal("a socket that does not exist took the notice")
	}
}
