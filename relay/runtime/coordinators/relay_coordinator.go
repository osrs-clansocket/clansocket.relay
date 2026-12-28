package coordinators

import (
	"errors"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"relay/core/types"
	"relay/runtime/adapters"
	"relay/runtime/registries"
)

const partRows = 200

var (
	ErrOtherForm = errors.New("the other relay reads another form of the passed state")
	ErrAsking    = errors.New("a request for a consent or for data is open")
	ErrRefused   = errors.New("the running relay refused the handover")
	ErrStays     = errors.New("the running relay goes on")
	errUncounted = errors.New("the other relay counts other connections")
	errUnasked   = errors.New("a part arrived out of its order")
)

type Bounds struct {
	Asked    time.Duration
	Proved   time.Duration
	Rested   time.Duration
	Answered time.Duration
}

type Giver struct {
	Connections *registries.Connections
	Listener    interface{ File() (*os.File, error) }
	Marks       func() []types.BatchMark
	Revoked     func() map[string]int64
	Figures     func() types.RelayFigures
	Bounds      Bounds
}

type Given struct {
	Passed int
	Left   int
}

func (g Giver) Give(passage *adapters.Passage) (Given, error) {
	asked, _, err := passage.Receive(g.Bounds.Answered)
	if err != nil {
		return Given{}, err
	}
	if asked.Kind != types.PartAsk || asked.Version != types.RelayStateVersion {
		return Given{}, g.refused(passage, ErrOtherForm)
	}
	if !g.Connections.Hold(g.Bounds.Asked, g.Bounds.Proved) {
		return Given{}, g.refused(passage, ErrAsking)
	}
	lines := g.Connections.Lines()
	passed, err := g.pass(passage, g.rested(lines))
	if err != nil {
		_ = passage.Send(types.RelayPart{Kind: types.PartStay}, nil, g.Bounds.Answered)
		for _, line := range lines {
			line.Wire.Resume()
		}
		g.Connections.Free()
		return Given{}, err
	}
	for _, line := range passed {
		line.Wire.Give()
	}
	g.Connections.End()
	return Given{Passed: len(passed), Left: len(lines) - len(passed)}, nil
}

func (g Giver) refused(passage *adapters.Passage, reason error) error {
	return errors.Join(reason, passage.Send(types.RelayPart{Kind: types.PartRefused}, nil, g.Bounds.Answered))
}

func (g Giver) rested(lines []*registries.Line) []*registries.Line {
	for _, step := range []func(*registries.Line) bool{
		func(line *registries.Line) bool { return line.Wire.HoldReads(g.Bounds.Rested) },
		func(line *registries.Line) bool { return line.Flushed(g.Bounds.Rested) },
		func(line *registries.Line) bool { return line.Wire.HoldWrites(g.Bounds.Rested) },
	} {
		lines = kept(lines, step)
	}
	return lines
}

func kept(lines []*registries.Line, step func(*registries.Line) bool) []*registries.Line {
	holds := make([]bool, len(lines))
	var all sync.WaitGroup
	for i, line := range lines {
		all.Go(func() { holds[i] = step(line) })
	}
	all.Wait()
	rested := make([]*registries.Line, 0, len(lines))
	for i, line := range lines {
		if holds[i] {
			rested = append(rested, line)
		}
	}
	return rested
}

func (g Giver) pass(passage *adapters.Passage, lines []*registries.Line) ([]*registries.Line, error) {
	listening, err := g.Listener.File()
	if err != nil {
		return nil, err
	}
	err = passage.Send(types.RelayPart{Kind: types.PartListener}, listening, g.Bounds.Answered)
	_ = listening.Close()
	if err != nil {
		return nil, err
	}
	if err := g.passMemory(passage); err != nil {
		return nil, err
	}
	passed := make([]*registries.Line, 0, len(lines))
	for _, line := range lines {
		isPassed, err := g.passLine(passage, line)
		if err != nil {
			return nil, err
		}
		if isPassed {
			passed = append(passed, line)
		}
	}
	if err := passage.Send(types.RelayPart{Kind: types.PartWhole, Count: len(passed)}, nil, g.Bounds.Answered); err != nil {
		return nil, err
	}
	answer, _, err := passage.Receive(g.Bounds.Answered)
	if err != nil {
		return nil, err
	}
	if answer.Kind != types.PartReady || answer.Count != len(passed) {
		return nil, errUncounted
	}
	return passed, passage.Send(types.RelayPart{Kind: types.PartGo}, nil, g.Bounds.Answered)
}

func (g Giver) passMemory(passage *adapters.Passage) error {
	for rows := range slices.Chunk(g.Marks(), partRows) {
		if err := passage.Send(types.RelayPart{Kind: types.PartMarks, Marks: rows}, nil, g.Bounds.Answered); err != nil {
			return err
		}
	}
	revoked := g.Revoked()
	for grants := range slices.Chunk(slices.Collect(maps.Keys(revoked)), partRows) {
		rows := make(map[string]int64, len(grants))
		for _, grant := range grants {
			rows[grant] = revoked[grant]
		}
		if err := passage.Send(types.RelayPart{Kind: types.PartRevoked, Revoked: rows}, nil, g.Bounds.Answered); err != nil {
			return err
		}
	}
	figures := g.Figures()
	return passage.Send(types.RelayPart{Kind: types.PartFigures, Figures: &figures}, nil, g.Bounds.Answered)
}

func (g Giver) passLine(passage *adapters.Passage, line *registries.Line) (bool, error) {
	file, rest, err := line.Wire.File()
	if err != nil {
		return false, nil
	}
	defer func() { _ = file.Close() }()
	part := types.RelayPart{Kind: types.PartLine, Rest: rest}
	if line.Subscriber != nil {
		held := line.Subscriber.State()
		part.Subscriber = &held
	} else {
		held := line.Session.State()
		part.Session = &held
	}
	err = passage.Send(part, file, g.Bounds.Answered)
	if errors.Is(err, adapters.ErrPartTooLong) {
		return false, nil
	}
	return err == nil, err
}
