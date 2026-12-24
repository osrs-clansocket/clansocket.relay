package extractors

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"relay/core/types"
)

const (
	JavaRoot        = "src/main/java/"
	constantsSuffix = "SocketConstants.java"
	constantsClass  = "SocketConstants."
	payloadCall     = "new MessageTypes("
	singletonCall   = "singletonMap("
	sendCall        = "send("
	stringDecl      = "public static final String "
	intDecl         = "public static final int "
	protocolName    = "PROTOCOL_VERSION"
	typePrefix      = "WS_TYPE_"
	fieldPrefix     = "WS_FIELD_"
	fieldTypeName   = "WS_FIELD_TYPE"
	returnKeyword   = "return "
	callParentheses = "()"
)

type scan struct {
	files     map[string]string
	constants map[string]string
	sends     map[string]map[string]bool
	events    map[string]map[string]bool
}

func IsJavaSource(path string) bool {
	return strings.HasPrefix(path, JavaRoot) && strings.HasSuffix(path, ".java")
}

func Extract(files map[string]string) (types.Wire, error) {
	s := &scan{files: files, constants: map[string]string{}, sends: map[string]map[string]bool{}, events: map[string]map[string]bool{}}
	protocol, err := s.readConstants()
	if err != nil {
		return types.Wire{}, err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := s.readPayloads(files[name]); err != nil {
			return types.Wire{}, fmt.Errorf("%s: %w", name, err)
		}
		if err := s.readTypeOnlySends(files[name]); err != nil {
			return types.Wire{}, fmt.Errorf("%s: %w", name, err)
		}
	}
	if len(s.sends) == 0 || len(s.events) == 0 {
		return types.Wire{}, fmt.Errorf("the source holds %d sends and %d events: no %s call was read under %s", len(s.sends), len(s.events), payloadCall, JavaRoot)
	}
	return types.Wire{
		ProtocolVersion: protocol,
		Sends:           messages(s.sends),
		Events:          messages(s.events),
		Receives:        s.receives(),
		FieldNames:      s.constantValues(fieldPrefix),
	}, nil
}

func (s *scan) readConstants() (int, error) {
	protocol := -1
	for name, body := range s.files {
		if !strings.HasSuffix(name, constantsSuffix) {
			continue
		}
		for _, line := range strings.Split(body, "\n") {
			line = strings.TrimSpace(line)
			if rest, ok := strings.CutPrefix(line, stringDecl); ok {
				key, value, ok := strings.Cut(rest, " = ")
				if ok && strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\";") {
					s.constants[key] = value[1 : len(value)-2]
				}
			}
			if rest, ok := strings.CutPrefix(line, intDecl+protocolName+" = "); ok {
				n, err := strconv.Atoi(strings.TrimSuffix(rest, ";"))
				if err != nil {
					return 0, fmt.Errorf("protocol version %q is not a number", rest)
				}
				protocol = n
			}
		}
	}
	if protocol < 0 {
		return 0, fmt.Errorf("no %s%s declaration found", constantsClass, protocolName)
	}
	return protocol, nil
}

func (s *scan) readPayloads(body string) error {
	for at := strings.Index(body, payloadCall); at >= 0; at = nextIndex(body, payloadCall, at) {
		args, err := callArguments(body, at+len(payloadCall))
		if err != nil {
			return err
		}
		if len(args) == 0 || len(args)%2 == 0 {
			return fmt.Errorf("a Payload call carries %d arguments, want a type and key-value pairs", len(args))
		}
		frameTypes, err := s.resolveAll(args[0])
		if err != nil {
			return err
		}
		fields := make([]string, 0, len(args)/2)
		for i := 1; i < len(args); i += 2 {
			key, err := s.resolve(args[i])
			if err != nil {
				return err
			}
			fields = append(fields, key)
		}
		target := s.events
		if precededBySend(body, at) {
			target = s.sends
		}
		for _, t := range frameTypes {
			record(target, t, fields)
		}
	}
	return nil
}

func (s *scan) readTypeOnlySends(body string) error {
	for at := strings.Index(body, singletonCall); at >= 0; at = nextIndex(body, singletonCall, at) {
		args, err := callArguments(body, at+len(singletonCall))
		if err != nil {
			return err
		}
		if len(args) != 2 || strings.TrimSpace(args[0]) != constantsClass+fieldTypeName || !precededBySend(body, at) {
			continue
		}
		frameType, err := s.resolve(args[1])
		if err != nil {
			return err
		}
		record(s.sends, frameType, nil)
	}
	return nil
}

func (s *scan) resolveAll(expr string) ([]string, error) {
	expr = strings.TrimSpace(expr)
	if name, ok := strings.CutSuffix(expr, callParentheses); ok && isIdentifier(name) {
		return s.methodReturns(name)
	}
	value, err := s.resolve(expr)
	if err != nil {
		return nil, err
	}
	return []string{value}, nil
}

func (s *scan) resolve(expr string) (string, error) {
	expr = strings.TrimSpace(expr)
	if strings.HasPrefix(expr, "\"") {
		value, err := strconv.Unquote(expr)
		if err != nil {
			return "", fmt.Errorf("string literal %s does not parse: %w", expr, err)
		}
		return value, nil
	}
	name := strings.TrimPrefix(expr, constantsClass)
	if value, ok := s.constants[name]; ok {
		return value, nil
	}
	return "", fmt.Errorf("argument %q is neither a string literal nor a %s constant", expr, constantsClass)
}

func (s *scan) methodReturns(method string) ([]string, error) {
	signature := " " + method + callParentheses
	var values []string
	for _, name := range slices.Sorted(maps.Keys(s.files)) {
		body := s.files[name]
		for at := strings.Index(body, signature); at >= 0; at = nextIndex(body, signature, at) {
			ret := strings.Index(body[at:], returnKeyword)
			end := strings.Index(body[at:], ";")
			if ret < 0 || end < ret {
				continue
			}
			value, err := s.resolve(body[at+ret+len(returnKeyword) : at+end])
			if err != nil {
				continue
			}
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("no implementation of %s() returns a resolvable frame type", method)
	}
	return values, nil
}

func (s *scan) receives() []string {
	sent := make(map[string]bool, len(s.sends))
	for t := range s.sends {
		sent[t] = true
	}
	var out []string
	for _, value := range s.constantValues(typePrefix) {
		if !sent[value] {
			out = append(out, value)
		}
	}
	return out
}

func (s *scan) constantValues(prefix string) []string {
	var out []string
	for name, value := range s.constants {
		if strings.HasPrefix(name, prefix) {
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

func record(target map[string]map[string]bool, messageType string, fields []string) {
	if target[messageType] == nil {
		target[messageType] = map[string]bool{}
	}
	for _, f := range fields {
		target[messageType][f] = true
	}
}

func messages(by map[string]map[string]bool) []types.WireMessage {
	out := make([]types.WireMessage, 0, len(by))
	for _, t := range slices.Sorted(maps.Keys(by)) {
		out = append(out, types.WireMessage{Type: t, Fields: slices.AppendSeq(make([]string, 0, len(by[t])), maps.Keys(by[t]))})
		slices.Sort(out[len(out)-1].Fields)
	}
	return out
}

func nextIndex(body, needle string, from int) int {
	next := strings.Index(body[from+1:], needle)
	if next < 0 {
		return -1
	}
	return from + 1 + next
}

func precededBySend(body string, at int) bool {
	before := strings.TrimRight(body[:at], " \t\r\n")
	before = strings.TrimRightFunc(before, func(r rune) bool {
		return r == '.' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
	})
	return strings.HasSuffix(strings.TrimRight(before, " \t\r\n"), sendCall)
}

func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		letter := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !letter && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func callArguments(body string, start int) ([]string, error) {
	var args []string
	depth := 0
	current := strings.Builder{}
	for i := start; i < len(body); i++ {
		c := body[i]
		switch {
		case c == '"' || c == '\'':
			end := literalEnd(body, i)
			current.WriteString(body[i : end+1])
			i = end
			continue
		case c == '(' || c == '[' || c == '{':
			depth++
		case (c == ')' || c == ']' || c == '}') && depth > 0:
			depth--
		case c == ')':
			if strings.TrimSpace(current.String()) != "" || len(args) > 0 {
				args = append(args, current.String())
			}
			return args, nil
		case c == ',' && depth == 0:
			args = append(args, current.String())
			current.Reset()
			continue
		}
		current.WriteByte(c)
	}
	return nil, fmt.Errorf("a call opened at offset %d never closes", start)
}

func literalEnd(body string, open int) int {
	quote := body[open]
	for i := open + 1; i < len(body); i++ {
		switch body[i] {
		case '\\':
			i++
		case quote:
			return i
		}
	}
	return len(body) - 1
}
