package discardcomments

import "strings"

const (
	tokenText    = 0
	tokenComment = 1
)

type commentToken struct {
	kind  int
	start int
	end   int
}

// parseComments splits CSS text into text and comment spans. Comment spans
// cover the comment body, excluding the opening and closing markers.
// Comments inside quotes are left as text. This matches the comment scan used
// by postcss-discard-comments 9.0.3.
func parseComments(input string) []commentToken {
	const (
		stateNormal = iota
		stateSingle
		stateDouble
		stateComment
	)
	tokens := make([]commentToken, 0)
	state := stateNormal
	pos := 0
	tokenStart := 0
	commentStart := 0
	length := len(input)
	for pos < length {
		next := byte(0)
		if pos+1 < length {
			next = input[pos+1]
		}
		char := input[pos]
		switch state {
		case stateNormal:
			if char == '\\' && next != 0 {
				pos += 2
				continue
			}
			if char == '/' && next == '*' {
				if pos > tokenStart {
					tokens = append(tokens, commentToken{kind: tokenText, start: tokenStart, end: pos})
				}
				commentStart = pos
				state = stateComment
				pos += 2
				continue
			}
			if end := unquotedURLEnd(input, pos); end > 0 {
				pos = end
				continue
			}
			if char == '"' {
				state = stateDouble
			} else if char == '\'' {
				state = stateSingle
			}
		case stateSingle:
			if char == '\\' && next != 0 {
				pos += 2
				continue
			}
			if char == '\'' {
				state = stateNormal
			}
		case stateDouble:
			if char == '\\' && next != 0 {
				pos += 2
				continue
			}
			if char == '"' {
				state = stateNormal
			}
		case stateComment:
			if char == '*' && next == '/' {
				tokens = append(tokens, commentToken{kind: tokenComment, start: commentStart + 2, end: pos})
				tokenStart = pos + 2
				state = stateNormal
				pos += 2
				continue
			}
		}
		pos++
	}
	if state == stateComment {
		tokens = append(tokens, commentToken{kind: tokenComment, start: commentStart + 2, end: length})
	} else if tokenStart < length {
		tokens = append(tokens, commentToken{kind: tokenText, start: tokenStart, end: length})
	}
	return tokens
}

// unquotedURLEnd returns the offset just past an unquoted url(...) starting at
// pos, or 0. Its contents are not comments even when they contain "/*".
func unquotedURLEnd(input string, pos int) int {
	if len(input)-pos < 4 || !strings.EqualFold(input[pos:pos+4], "url(") || pos > 0 && isNameByte(input[pos-1]) {
		return 0
	}
	i := pos + 4
	for i < len(input) && strings.IndexByte(" \t\n\r\f", input[i]) >= 0 {
		i++
	}
	if i < len(input) && (input[i] == '"' || input[i] == '\'') {
		return 0
	}
	for ; i < len(input); i++ {
		switch input[i] {
		case '\\':
			i++
		case ')':
			return i + 1
		}
	}
	return 0
}

func isNameByte(c byte) bool {
	return c == '-' || c == '_' || c >= 0x80 || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func replaceComments(source string, remover *remover, separator string) string {
	if !strings.Contains(source, "/*") {
		return source
	}
	var builder strings.Builder
	for _, token := range parseComments(source) {
		if token.kind == tokenText {
			builder.WriteString(source[token.start:token.end])
			continue
		}
		contents := source[token.start:token.end]
		if remover.canRemove(contents) {
			builder.WriteString(separator)
			continue
		}
		builder.WriteString("/*")
		builder.WriteString(contents)
		builder.WriteString("*/")
	}
	return strings.Join(splitSpaces(builder.String()), " ")
}

// splitSpaces matches PostCSS list.space: split on U+0020 outside quotes and
// functions, then trim each piece.
func splitSpaces(input string) []string {
	var parts []string
	var current strings.Builder
	split := false
	funcDepth := 0
	var quote byte
	escaped := false
	for index := 0; index < len(input); index++ {
		letter := input[index]
		if escaped {
			escaped = false
		} else if letter == '\\' {
			escaped = true
		} else if quote != 0 {
			if letter == quote {
				quote = 0
			}
		} else if letter == '"' || letter == '\'' {
			quote = letter
		} else if letter == '(' {
			funcDepth++
		} else if letter == ')' {
			if funcDepth > 0 {
				funcDepth--
			}
		} else if funcDepth == 0 && letter == ' ' {
			split = true
		}
		if split {
			if current.Len() > 0 {
				parts = append(parts, strings.TrimSpace(current.String()))
			}
			current.Reset()
			split = false
			continue
		}
		current.WriteByte(letter)
	}
	if current.Len() > 0 {
		parts = append(parts, strings.TrimSpace(current.String()))
	}
	return parts
}

func commentRemains(source string) bool {
	for _, token := range parseComments(source) {
		if token.kind == tokenComment {
			return true
		}
	}
	return false
}
