package adapters

import (
	"context"
	"net"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

const takerVar = "CLANSOCKET_TEST_TAKER"

func TestTheTakingRelay(t *testing.T) {
	if os.Getenv(takerVar) == "" {
		t.Skip("runs as the second process of the handover")
	}
	link, err := net.FileConn(os.NewFile(3, "link"))
	if err != nil {
		t.Fatal(err)
	}
	rest, rights := make([]byte, 1<<16), make([]byte, 64)
	n, held, _, _, err := link.(*net.UnixConn).ReadMsgUnix(rest, rights)
	if err != nil {
		t.Fatal(err)
	}
	file, err := descriptor(rights[:held])
	if err != nil || file == nil {
		t.Fatalf("the descriptor is read as %v: %v", file, err)
	}
	conn, _, err := Receive(file, rest[1:n])
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(1 << 20)
	echo(context.Background(), conn, "second")
}

func TestASecondProcessGoesOnWithAnOpenConnection(t *testing.T) {
	g := grounded(t)
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	near, far := os.NewFile(uintptr(pair[0]), "near"), os.NewFile(uintptr(pair[1]), "far")
	taker := exec.Command(os.Args[0], "-test.run=^TestTheTakingRelay$")
	taker.Env, taker.ExtraFiles = append(os.Environ(), takerVar+"=1"), []*os.File{far}
	if err := taker.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = taker.Process.Kill(), taker.Wait() })
	_ = far.Close()

	const count, answered = 4000, 40
	answers, sent := g.stream(t, count)
	for ends := time.Now().Add(patience); len(answers) < answered; time.Sleep(time.Millisecond) {
		if time.Now().After(ends) {
			t.Fatalf("the first relay answered %d messages", len(answers))
		}
	}
	if !g.server.HoldReads(patience) || !g.server.HoldWrites(patience) {
		t.Fatal("the connection comes to no rest")
	}
	file, rest, err := g.server.File()
	if err != nil {
		t.Fatal(err)
	}
	link, err := net.FileConn(near)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	payload := append([]byte{0}, rest...)
	if _, _, err := link.(*net.UnixConn).WriteMsgUnix(payload, syscall.UnixRights(int(file.Fd())), nil); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	g.server.Give()
	<-g.ended

	by := inOrder(t, answers)
	sent.Wait()
	if by["first"] == 0 || by["second"] == 0 || by["first"]+by["second"] != count {
		t.Errorf("the answers come from %v, want both and %d in all", by, count)
	}
	t.Logf("answers %v, unread bytes carried %d", by, len(rest))
}
