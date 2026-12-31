package extractors

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"relay/core/parsers"
	"relay/core/types"
)

const (
	switchCall    = "new SwitchRegistry("
	switchClass   = "SwitchRegistry."
	hiddenSet     = "HIDDEN = Set.of("
	compactSet    = "COMPACT = Set.of("
	unswitchedSet = "UNSWITCHED = Set.of("
	assignment    = "="
	keyArgument   = 2
	eventArgument = 4
)

var errNoSwitch = errors.New("the source registers no stream switch")

func (s *scan) switches() ([]types.WireSwitch, error) {
	var found []types.WireSwitch
	places := map[string]int{}
	err := s.calls(switchCall, func(before string, args []string) error {
		if len(args) <= keyArgument {
			return fmt.Errorf("a switch is registered with %d arguments", len(args))
		}
		name, err := s.resolve(args[0])
		if err != nil {
			return err
		}
		key, err := s.resolve(args[keyArgument])
		if err != nil {
			return err
		}
		words := strings.Fields(strings.TrimSuffix(strings.TrimSpace(before), assignment))
		if len(words) == 0 {
			return fmt.Errorf("the switch %q is bound to no name", key)
		}
		events := []string{}
		for at := eventArgument; at < len(args); at++ {
			event, err := s.resolve(args[at])
			if err != nil {
				return err
			}
			events = append(events, event)
		}
		slices.Sort(events)
		places[words[len(words)-1]] = len(found)
		found = append(found, types.WireSwitch{Name: name, Key: key, Events: events})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, errNoSwitch
	}
	at := func(arg string) (int, error) {
		name, ok := strings.CutPrefix(strings.TrimSpace(arg), switchClass)
		place, held := places[name]
		if !ok || !held {
			return 0, fmt.Errorf("%q names no registered switch", arg)
		}
		return place, nil
	}
	for call, mark := range map[string]func(*types.WireSwitch){
		hiddenSet:  func(held *types.WireSwitch) { held.Hidden = true },
		compactSet: func(held *types.WireSwitch) { held.Compact = true },
	} {
		err = s.calls(call, func(_ string, args []string) error {
			for _, arg := range args {
				place, err := at(arg)
				if err != nil {
					return err
				}
				mark(&found[place])
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return found, nil
}

func (s *scan) agrees(switches []types.WireSwitch) error {
	declared := map[string]bool{}
	for _, held := range switches {
		for _, event := range held.Events {
			declared[event] = true
		}
	}
	err := s.calls(unswitchedSet, func(_ string, args []string) error {
		for _, arg := range args {
			event, err := s.resolve(arg)
			if err != nil {
				return err
			}
			declared[event] = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	var apart []string
	for event := range s.events {
		if !declared[event] {
			apart = append(apart, event+" is sent and not declared")
		}
	}
	for event := range declared {
		if _, sent := s.events[event]; !sent {
			apart = append(apart, event+" is declared and never built")
		}
	}
	if len(apart) == 0 {
		return nil
	}
	slices.Sort(apart)
	return fmt.Errorf("the events and the registry differ: %s", strings.Join(apart, "; "))
}

func (s *scan) calls(call string, read func(before string, args []string) error) error {
	for _, name := range slices.Sorted(maps.Keys(s.files)) {
		body := s.files[name]
		for at := strings.Index(body, call); at >= 0; at = parsers.NextIndex(body, call, at) {
			args, err := parsers.CallArguments(body, at+len(call))
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if err := read(body[:at], args); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return nil
}
