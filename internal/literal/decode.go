// Package literal decodes Python source literal spellings shared by the
// optimiser and the native backend.
//
// The decoders here are target-independent and depend only on the standard
// library, so both the middle-end and code generation can agree on the runtime
// value of a literal without importing each other.
package literal

import (
	"strconv"
	"strings"
)

// DecodeString decodes the runtime value of a source-level string literal span.
//
// The parser merges implicitly concatenated string literals into a single
// Constant whose text is the source span from the first token to the last.
// That span contains one or more literal chunks plus the whitespace, comments
// and line continuations between them, and each chunk carries its own prefix
// and quote style. DecodeString therefore scans the span chunk by chunk,
// decodes each chunk with its own prefix, and concatenates the values.
//
// Text that does not start with a literal (an f-string format-spec chunk or
// debug text, whose token text carries no quotes) is returned unchanged.
func DecodeString(text string) string {
	var value strings.Builder
	rest := text
	chunks := 0
	for {
		rest = trimLiteralTrivia(rest)
		if rest == "" {
			break
		}
		chunk, remainder, ok := scanLiteralChunk(rest)
		if !ok {
			// Not a well-formed literal span. The lexer already validated the
			// source, so this only happens for non-literal text; leave it
			// untouched rather than emitting a half-decoded value.
			return text
		}
		value.WriteString(chunk)
		rest = remainder
		chunks++
	}
	if chunks == 0 {
		return text
	}
	return value.String()
}

// trimLiteralTrivia removes the whitespace, comments and escaped newlines that
// can appear between implicitly concatenated literals. Comments are only
// possible between chunks, never inside a literal, so it is safe to skip from
// '#' to the end of the line here.
func trimLiteralTrivia(text string) string {
	i := 0
	for i < len(text) {
		switch text[i] {
		case ' ', '\t', '\n', '\r', '\f', '\v':
			i++
		case '#':
			for i < len(text) && text[i] != '\n' && text[i] != '\r' {
				i++
			}
		case '\\':
			if i+1 < len(text) && (text[i+1] == '\n' || text[i+1] == '\r') {
				i += 2
				if text[i-1] == '\r' && i < len(text) && text[i] == '\n' {
					i++
				}
				continue
			}
			return text[i:]
		default:
			return text[i:]
		}
	}
	return text[i:]
}

// scanLiteralChunk decodes one prefixed string literal at the start of text and
// returns the decoded value together with the unconsumed remainder.
func scanLiteralChunk(text string) (value, rest string, ok bool) {
	i := 0
	raw := false
	for i < len(text) && i < 2 && isPrefix(text[i]) {
		if text[i]|0x20 == 'r' {
			raw = true
		}
		i++
	}
	if i >= len(text) || (text[i] != '\'' && text[i] != '"') {
		return "", "", false
	}
	quote := text[i]
	i++
	triple := i+1 < len(text) && text[i] == quote && text[i+1] == quote
	if triple {
		i += 2
	}

	var valueBuilder strings.Builder
	for i < len(text) {
		if triple {
			if i+2 < len(text) && text[i] == quote && text[i+1] == quote && text[i+2] == quote {
				return valueBuilder.String(), text[i+3:], true
			}
		} else if text[i] == quote {
			return valueBuilder.String(), text[i+1:], true
		}

		c := text[i]
		if c != '\\' {
			valueBuilder.WriteByte(c)
			i++
			continue
		}
		if i+1 >= len(text) {
			return "", "", false
		}
		next := text[i+1]
		if raw {
			// Raw literals keep the backslash. It still shields the next byte
			// from ending the literal, so copy both bytes verbatim.
			valueBuilder.WriteByte('\\')
			valueBuilder.WriteByte(next)
			i += 2
			continue
		}
		switch next {
		case '\n':
			// A backslash-newline is a line continuation inside a literal:
			// both bytes disappear from the value.
			i += 2
		case '\r':
			i += 2
			if i < len(text) && text[i] == '\n' {
				i++
			}
		case 'n':
			valueBuilder.WriteByte('\n')
			i += 2
		case 'r':
			valueBuilder.WriteByte('\r')
			i += 2
		case 't':
			valueBuilder.WriteByte('\t')
			i += 2
		case '\\', '\'', '"':
			valueBuilder.WriteByte(next)
			i += 2
		case 'x':
			if i+3 < len(text) {
				if decoded, err := strconv.ParseUint(text[i+2:i+4], 16, 8); err == nil {
					valueBuilder.WriteByte(byte(decoded))
					i += 4
					continue
				}
			}
			valueBuilder.WriteByte('\\')
			valueBuilder.WriteByte('x')
			i += 2
		default:
			// Unknown escapes keep the backslash, matching CPython's
			// preserved-escape behaviour for the supported subset.
			valueBuilder.WriteByte('\\')
			valueBuilder.WriteByte(next)
			i += 2
		}
	}
	return "", "", false
}

// isPrefix reports whether c is a letter that can appear in a string prefix.
func isPrefix(c byte) bool {
	switch c {
	case 'r', 'R', 'b', 'B', 'u', 'U', 'f', 'F':
		return true
	default:
		return false
	}
}
