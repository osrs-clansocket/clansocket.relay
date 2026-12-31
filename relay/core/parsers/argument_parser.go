package parsers

import (
	"fmt"
	"strings"
)

func NextIndex(body, needle string, from int) int {
	next := strings.Index(body[from+1:], needle)
	if next < 0 {
		return -1
	}
	return from + 1 + next
}

func IsIdentifier(s string) bool {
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

func CallArguments(body string, start int) ([]string, error) {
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
