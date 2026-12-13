package lexer

import (
	"strings"
	"unicode/utf8"
)

// stringPrefixAt reports whether a valid string prefix starts at pos,
// returning its byte length. A sequence of letters followed by a quote that is
// not a valid prefix is left for the identifier scanner, which is exactly how
// CPython tokenizes "bf\"x\"" (NAME "bf" then STRING "\"x\"").
func (l *lexer) stringPrefixAt(pos int) (int, bool) {
	if pos >= len(l.src) {
		return 0, false
	}
	if isQuote(l.src[pos]) {
		return 0, true
	}
	n := 0
	for n < 2 && pos+n < len(l.src) && isASCIILetter(l.src[pos+n]) {
		n++
	}
	if n == 0 || pos+n >= len(l.src) || !isQuote(l.src[pos+n]) {
		return 0, false
	}
	if !validStringPrefix(l.src[pos : pos+n]) {
		return 0, false
	}
	return n, true
}

// validStringPrefix reports whether prefix (case-insensitive) is a legal
// Python 3.12 string prefix.
func validStringPrefix(prefix []byte) bool {
	switch strings.ToLower(string(prefix)) {
	case "", "r", "u", "b", "f", "br", "rb", "fr", "rf":
		return true
	default:
		return false
	}
}

// stringFlags extracts the meaning of a prefix.
func stringFlags(prefix string) StringInfo {
	info := StringInfo{Prefix: prefix}
	for i := 0; i < len(prefix); i++ {
		switch prefix[i] | 0x20 { // ASCII lowercase
		case 'r':
			info.Raw = true
		case 'b':
			info.Bytes = true
		case 'u':
			info.Unicode = true
		case 'f':
			info.Format = true
		}
	}
	return info
}

// scanString scans a string literal whose prefix starts at start and whose
// opening quote is at start+prefixLen.
func (l *lexer) scanString(start, prefixLen int) {
	info := stringFlags(string(l.src[start : start+prefixLen]))
	quotePos := start + prefixLen
	info.Quote = l.src[quotePos]
	info.Triple = quotePos+2 < len(l.src) &&
		l.src[quotePos+1] == info.Quote && l.src[quotePos+2] == info.Quote
	if info.Format {
		l.scanFString(start, prefixLen, info)
		return
	}
	l.scanPlainString(start, prefixLen, info)
}

// scanPlainString scans a non-f string and emits a single STRING token.
func (l *lexer) scanPlainString(start, prefixLen int, info StringInfo) {
	quotePos := start + prefixLen
	quote := info.Quote
	content := quotePos + 1
	if info.Triple {
		content += 2
	}

	reportedNonASCII := false
	i := content
	for i < len(l.src) {
		if info.Triple {
			if l.hasTripleQuoteAt(i, quote) {
				end := i + 3
				l.pos = end
				l.emitString(start, end, info)
				return
			}
		} else if l.src[i] == quote {
			end := i + 1
			l.pos = end
			l.emitString(start, end, info)
			return
		}

		c := l.src[i]
		if c == '\\' {
			if !info.Raw {
				l.validateEscape(i, info.Bytes, quote)
			}
			i = l.escapedEnd(i)
			continue
		}
		if !info.Triple && isNewlineAt(l.src, i) {
			l.unterminatedString(start, i, false)
			l.pos = i
			return
		}
		r, size := utf8.DecodeRune(l.src[i:])
		if info.Bytes && r >= utf8.RuneSelf && !reportedNonASCII {
			l.errorf(sourceRange(i, i+size), CodeInvalidString,
				"bytes can only contain ASCII literal characters")
			reportedNonASCII = true
		}
		i += size
	}
	l.unterminatedString(start, len(l.src), info.Triple)
	l.pos = len(l.src)
}

func (l *lexer) emitString(start, end int, info StringInfo) {
	l.emit(KindString, string(l.src[start:end]), start, end)
	tok := &l.tokens[len(l.tokens)-1]
	tok.Str = info
	l.markCode()
}

// unterminatedString reports a string that reaches a newline or end of file
// before its closing quote.
func (l *lexer) unterminatedString(start, end int, triple bool) {
	message := "unterminated string literal"
	if triple {
		message = "unterminated triple-quoted string literal"
	}
	l.errorf(sourceRange(start, end), CodeUnterminatedString, "%s (detected at line %d)",
		message, l.file.Position(end).Line)
}

// escapedEnd returns the offset just past a backslash and the character it
// escapes. A backslash followed by CRLF consumes both newline bytes.
func (l *lexer) escapedEnd(i int) int {
	i++ // backslash
	if i >= len(l.src) {
		return i
	}
	if isNewlineAt(l.src, i) {
		return i + newlineLen(l.src, i)
	}
	return i + runeLen(l.src[i:])
}

// hasTripleQuoteAt reports whether the three quote bytes start at i.
func (l *lexer) hasTripleQuoteAt(i int, quote byte) bool {
	return i+2 < len(l.src) && l.src[i] == quote && l.src[i+1] == quote && l.src[i+2] == quote
}

// validateEscape checks one backslash escape. Malformed numeric escapes are
// errors, as in CPython; unknown letter escapes are warnings because CPython
// reports SyntaxWarning and still compiles the program.
func (l *lexer) validateEscape(i int, bytesLiteral bool, quote byte) {
	if i+1 >= len(l.src) {
		return // the unterminated-string diagnostic is more useful here
	}
	c := l.src[i+1]
	switch c {
	case '\n', '\r', '\\', '\'', '"', 'a', 'b', 'f', 'n', 'r', 't', 'v':
		return
	case '0', '1', '2', '3', '4', '5', '6', '7':
		l.validateOctalEscape(i)
	case 'x':
		l.validateHexEscape(i, 'x', 2)
	case 'u':
		if bytesLiteral {
			l.invalidEscapeWarning(i)
			return
		}
		l.validateHexEscape(i, 'u', 4)
	case 'U':
		if bytesLiteral {
			l.invalidEscapeWarning(i)
			return
		}
		l.validateHexEscape(i, 'U', 8)
	case 'N':
		if bytesLiteral {
			l.invalidEscapeWarning(i)
			return
		}
		l.validateNamedEscape(i, quote)
	default:
		l.invalidEscapeWarning(i)
	}
}

func (l *lexer) invalidEscapeWarning(i int) {
	l.warnf(sourceRange(i, l.escapedEnd(i)), CodeInvalidEscape,
		"invalid escape sequence '%s'", string(l.src[i:l.escapedEnd(i)]))
}

// validateOctalEscape accepts one to three octal digits. Values above 0o377 are
// deprecated in Python 3.12.
func (l *lexer) validateOctalEscape(i int) {
	value := 0
	n := 0
	for n < 3 && i+1+n < len(l.src) {
		c := l.src[i+1+n]
		if c < '0' || c > '7' {
			break
		}
		value = value*8 + int(c-'0')
		n++
	}
	if value > 0o377 {
		l.warnf(sourceRange(i, i+1+n), CodeInvalidEscape,
			"octal escape value %d is outside the range 0-0o377", value)
	}
}

// validateHexEscape checks \xXX, \uXXXX and \UXXXXXXXX escapes.
func (l *lexer) validateHexEscape(i int, introducer byte, digits int) {
	for n := 0; n < digits; n++ {
		j := i + 2 + n
		if j >= len(l.src) || !isHexDigit(l.src[j]) {
			l.errorf(sourceRange(i, min(j, len(l.src))), CodeInvalidEscape,
				"truncated \\%c escape: expected %d hexadecimal digits", introducer, digits)
			return
		}
	}
	if introducer == 'u' || introducer == 'U' {
		var value rune
		for n := 0; n < digits; n++ {
			value = value*16 + rune(hexValue(l.src[i+2+n]))
		}
		if value > utf8.MaxRune || value >= 0xD800 && value <= 0xDFFF {
			l.errorf(sourceRange(i, i+2+digits), CodeInvalidEscape,
				"illegal Unicode character %U in escape", value)
		}
	}
}

// validateNamedEscape checks the syntax of \N{NAME}. Validating the Unicode
// name itself needs the Unicode name database and belongs to literal decoding.
func (l *lexer) validateNamedEscape(i int, quote byte) {
	if i+2 >= len(l.src) || l.src[i+2] != '{' {
		l.errorf(sourceRange(i, l.escapedEnd(i)), CodeInvalidEscape,
			"malformed \\N character escape: expected '{'")
		return
	}
	depth := i + 3
	for depth < len(l.src) && l.src[depth] != '}' && l.src[depth] != quote &&
		!isNewlineAt(l.src, depth) {
		depth++
	}
	if depth >= len(l.src) || l.src[depth] != '}' {
		l.errorf(sourceRange(i, depth), CodeInvalidEscape,
			"malformed \\N character escape: missing '}'")
		return
	}
	if depth == i+3 {
		l.errorf(sourceRange(i, depth+1), CodeInvalidEscape,
			"malformed \\N character escape: empty name")
	}
}

func isQuote(b byte) bool { return b == '\'' || b == '"' }

func isASCIILetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

func isHexDigit(b byte) bool { return isASCIIDigit(b) || isHexLetter(b) }

func hexValue(b byte) int {
	switch {
	case b >= '0' && b <= '9':
		return int(b - '0')
	case b >= 'a' && b <= 'f':
		return int(b-'a') + 10
	default:
		return int(b-'A') + 10
	}
}
