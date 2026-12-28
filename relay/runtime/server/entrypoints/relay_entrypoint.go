package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	"relay/core/constants"
	"relay/runtime/coordinators"
	"relay/runtime/listeners"
	"relay/runtime/signals"
)

var bounds = coordinators.Bounds{
	Asked: constants.HandoverAsked, Proved: constants.HandoverProved, Rested: constants.HandoverRested, Answered: constants.HandoverAnswered,
}

func listening(addr, handoverPath string, taker coordinators.Taker) (*net.TCPListener, *coordinators.Taken, error) {
	if handoverPath != "" {
		passage, err := listeners.RunningRelay(handoverPath)
		if err != nil {
			return nil, nil, err
		}
		if passage != nil {
			defer func() { _ = passage.Close() }()
			taken, err := taker.Take(passage)
			if err != nil {
				return nil, nil, err
			}
			return taken.Listener, taken, nil
		}
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	return listener.(*net.TCPListener), nil, nil
}

func giving(log *slog.Logger, handoverPath string, giver coordinators.Giver, srv *http.Server) <-chan struct{} {
	ended := make(chan struct{})
	if handoverPath == "" {
		return ended
	}
	handover, err := listeners.NewRelayListener(handoverPath, giver)
	if err != nil {
		log.Error("the handover has no socket, and this relay serves without one", "err", err)
		return ended
	}
	next := succeeded(log)
	go func() {
		given, err := handover.Serve(func(err error) { log.Error("handover failed, and this relay goes on", "err", err) })
		if err != nil {
			log.Error("the handover socket ended", "err", err)
			return
		}
		log.Info("gave the connections to the next relay", "passed", given.Passed, "left", given.Left)
		if pid := next.Load(); pid != 0 {
			if err := signals.Notify(os.Getenv(signals.NoticeSocketVar), signals.Main(int(pid))); err != nil {
				log.Error("systemd notice failed", "err", err)
			}
		}
		within, cancel := context.WithTimeout(context.Background(), constants.HandoverAnswered)
		defer cancel()
		_ = srv.Shutdown(within)
		close(ended)
	}()
	return ended
}

func succeeded(log *slog.Logger) *atomic.Int64 {
	next := new(atomic.Int64)
	asked := make(chan os.Signal, 1)
	signal.Notify(asked, syscall.SIGHUP)
	go func() {
		for range asked {
			if next.Load() != 0 {
				continue
			}
			pid, err := signals.Successor(os.Args, func(err error) {
				log.Error("the next relay ended ahead of this one", "err", err)
				next.Store(0)
			})
			if err != nil {
				log.Error("the next relay did not start", "err", err)
				continue
			}
			next.Store(int64(pid))
			log.Info("started the next relay", "pid", pid)
		}
	}()
	return next
}
