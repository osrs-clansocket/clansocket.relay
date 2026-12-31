package coordinators

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"relay/core/types"
	"relay/runtime/adapters"
)

type Run func(context.Context)

type Taker struct {
	Session    func(types.SessionState, *os.File, []byte) (func(context.Context), error)
	Subscriber func(types.SubscriberState, *os.File, []byte) (func(context.Context), error)
	Marks      func([]types.BatchMark)
	Revoked    func(map[string]int64)
	Figures    func(types.RelayFigures)
	Bounds     Bounds
}

type Taken struct {
	Listener *net.TCPListener
	runs     []Run
}

func (t *Taken) Count() int {
	return len(t.runs)
}

func (t *Taken) Run(ctx context.Context) {
	for _, run := range t.runs {
		go run(ctx)
	}
}

func (t Taker) Take(passage *adapters.Passage) (*Taken, error) {
	if err := passage.Send(types.RelayPart{Kind: types.PartAsk, Version: types.RelayStateVersion}, nil, t.Bounds.Answered); err != nil {
		return nil, err
	}
	taken := &Taken{}
	within := t.Bounds.Asked + t.Bounds.Proved + 3*t.Bounds.Rested + t.Bounds.Answered
	for {
		part, file, err := passage.Receive(within)
		if err != nil {
			return nil, err
		}
		within = t.Bounds.Answered
		if part.Kind == types.PartWhole {
			if part.Count != taken.Count() || taken.Listener == nil {
				return nil, errUncounted
			}
			return taken, confirmed(passage, part.Count, t.Bounds.Answered)
		}
		if err := t.took(taken, part, file); err != nil {
			return nil, err
		}
	}
}

func (t Taker) took(taken *Taken, part types.RelayPart, file *os.File) error {
	switch {
	case part.Kind == types.PartRefused:
		return ErrRefused
	case part.Kind == types.PartStay:
		return ErrStays
	case part.Kind == types.PartMarks:
		t.Marks(part.Marks)
	case part.Kind == types.PartRevoked:
		t.Revoked(part.Revoked)
	case part.Kind == types.PartFigures && part.Figures != nil:
		t.Figures(*part.Figures)
	case part.Kind == types.PartListener && file != nil:
		return taken.listens(file)
	case part.Kind == types.PartLine && file != nil:
		run, err := t.line(part, file)
		if err != nil {
			return err
		}
		taken.runs = append(taken.runs, run)
	default:
		return fmt.Errorf("%w: %q", errUnasked, part.Kind)
	}
	return nil
}

func (t *Taken) listens(file *os.File) error {
	listening, err := net.FileListener(file)
	_ = file.Close()
	if err != nil {
		return err
	}
	listener, ok := listening.(*net.TCPListener)
	if !ok {
		return errUnasked
	}
	t.Listener = listener
	return nil
}

func (t Taker) line(part types.RelayPart, file *os.File) (Run, error) {
	switch {
	case part.Subscriber != nil:
		return t.Subscriber(*part.Subscriber, file, part.Rest)
	case part.Session != nil:
		return t.Session(*part.Session, file, part.Rest)
	default:
		return nil, errUnasked
	}
}

func confirmed(passage *adapters.Passage, count int, within time.Duration) error {
	if err := passage.Send(types.RelayPart{Kind: types.PartReady, Count: count}, nil, within); err != nil {
		return err
	}
	answer, _, err := passage.Receive(2 * within)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	if answer.Kind != types.PartGo {
		return ErrStays
	}
	return nil
}
