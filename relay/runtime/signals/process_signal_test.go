package signals

import (
	"fmt"
	"net"
	"os"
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

func TestASuccessorIsStartedAndItsEndIsTold(t *testing.T) {
	ended := make(chan error, 1)
	pid, err := Successor([]string{os.Args[0], "-test.run=^$"}, func(err error) { ended <- err })
	if err != nil || pid == 0 || pid == os.Getpid() {
		t.Fatalf("the successor is process %d: %v", pid, err)
	}
	if want := fmt.Sprintf("MAINPID=%d\nREADY=1", pid); Main(pid) != want {
		t.Fatalf("the notice is %q, want %q", Main(pid), want)
	}
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("a clean end is told as %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the end of the successor stays untold")
	}
	if _, err := Successor([]string{filepath.Join(t.TempDir(), "absent")}, func(error) {}); err == nil {
		t.Fatal("a program that does not exist was started")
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
