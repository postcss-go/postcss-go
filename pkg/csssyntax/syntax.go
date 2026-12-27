// Package csssyntax provides lossless lexical trees for selectors and values.
// Offsets are byte offsets. Strings, escapes, comments and balanced groups are
// preserved verbatim; callers can distinguish syntax from quoted content.
package csssyntax

import (
	"fmt"
	"strings"
)

type Token struct {
	Kind       string
	Start, End int
	Text       string
	Children   []Token
}

func Parse(input string) ([]Token, error) {
	tokens, end, err := parse(input, 0, 0)
	if err != nil {
		return nil, err
	}
	if end != len(input) {
		return nil, fmt.Errorf("unexpected closing delimiter at %d", end)
	}
	return tokens, nil
}
func parse(input string, start int, closing byte) ([]Token, int, error) {
	out := []Token{}
	for i := start; i < len(input); {
		c := input[i]
		if closing != 0 && c == closing {
			return out, i + 1, nil
		}
		begin := i
		kind := "text"
		var children []Token
		switch {
		case c == '\\':
			i++
			if i < len(input) {
				i++
			}
			kind = "escape"
		case c == '\'' || c == '"':
			quote := c
			i++
			closed := false
			for i < len(input) {
				if input[i] == '\\' {
					i += 2
					continue
				}
				if input[i] == quote {
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return nil, i, fmt.Errorf("unclosed string at %d", begin)
			}
			kind = "string"
		case c == '/' && i+1 < len(input) && input[i+1] == '*':
			end := strings.Index(input[i+2:], "*/")
			if end < 0 {
				return nil, i, fmt.Errorf("unclosed comment at %d", i)
			}
			i += end + 4
			kind = "comment"
		case c == '(' || c == '[' || c == '{':
			close := byte(')')
			if c == '[' {
				close = ']'
			}
			if c == '{' {
				close = '}'
			}
			var err error
			children, i, err = parse(input, i+1, close)
			if err != nil {
				return nil, i, err
			}
			kind = "group"
		case c == ')' || c == ']' || c == '}':
			return nil, i, fmt.Errorf("unexpected delimiter at %d", i)
		default:
			i++
			if c == ',' {
				kind = "comma"
			}
			if c == '&' {
				kind = "nesting"
			}
		}
		out = append(out, Token{Kind: kind, Start: begin, End: i, Text: input[begin:i], Children: children})
	}
	if closing != 0 {
		return nil, len(input), fmt.Errorf("unclosed group at %d", start-1)
	}
	return out, len(input), nil
}
func Stringify(tokens []Token) string {
	var out strings.Builder
	for _, t := range tokens {
		out.WriteString(t.Text)
	}
	return out.String()
}
func SplitList(input string) ([]string, error) {
	tokens, err := Parse(input)
	if err != nil {
		return nil, err
	}
	start := 0
	out := []string{}
	for _, t := range tokens {
		if t.Kind == "comma" {
			out = append(out, strings.TrimSpace(input[start:t.Start]))
			start = t.End
		}
	}
	out = append(out, strings.TrimSpace(input[start:]))
	return out, nil
}

// Nest expands a Sass-style nested selector list, preserving quoted ampersands.
func Nest(parent, child string) (string, error) {
	parents, err := SplitList(parent)
	if err != nil {
		return "", err
	}
	children, err := SplitList(child)
	if err != nil {
		return "", err
	}
	out := []string{}
	for _, p := range parents {
		for _, c := range children {
			tokens, err := Parse(c)
			if err != nil {
				return "", err
			}
			positions := []int{}
			var collect func([]Token)
			collect = func(ts []Token) {
				for _, t := range ts {
					if t.Kind == "nesting" {
						positions = append(positions, t.Start)
					}
					if t.Kind == "group" && strings.HasPrefix(t.Text, "(") {
						collect(t.Children)
					}
				}
			}
			collect(tokens)
			if len(positions) == 0 {
				out = append(out, p+" "+c)
				continue
			}
			var value strings.Builder
			last := 0
			for _, pos := range positions {
				value.WriteString(c[last:pos])
				value.WriteString(p)
				last = pos + 1
			}
			value.WriteString(c[last:])
			out = append(out, value.String())
		}
	}
	return strings.Join(out, ", "), nil
}
