package lexer

import (
	"unicode/utf8"

	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// indentation is one entry of Python's indentation stack. col counts columns
// with a tab size of eight; alt counts columns with a tab size of one and is
// used to detect ambiguous mixed tabs and spaces, exactly as CPython's
// tokenizer does.
type indentation struct {
	col int
	alt int
}

// bracket records an open delimiter so closing brackets can be matched and
// implicit line continuation can be tracked.
type bracket struct {
	ch  byte
	pos int
}

// lexer holds the mutable state for one Lex call.
type lexer struct {
	file *source.File
	src  []byte
	pos  int

	tokens []Token
	diags  *diagnostics.Bag

	indents      []indentation
	brackets     []bracket
	fstringOpen  []int
	fstringDepth int
	atLineStart  bool
	lineHasToken bool
	bracketError bool
}

// Lex tokenizes file.
//
// The returned token stream always ends with [KindEndMarker]. Lexing never
// panics: malformed input produces diagnostics and recovery continues. Callers
// must check [Result.HasErrors] before consuming the tokens for compilation.
func Lex(file *source.File) Result {
	l := &lexer{
		file:        file,
		src:         file.Text(),
		diags:       diagnostics.NewBag(file.Name()),
		indents:     []indentation{{}},
		atLineStart: true,
	}
	l.run()
	return Result{Tokens: l.tokens, Diagnostics: l.diags.All()}
}

func (l *lexer) run() {
	for l.pos < len(l.src) {
		if l.atLineStart && len(l.brackets) == 0 {
			if l.lineStart() {
				continue
			}
			if l.pos >= len(l.src) {
				break
			}
		}
		l.scanToken()
	}
	l.finish()
}

// lineStart handles indentation, blank lines and comment-only lines at the
// beginning of a physical line that may begin a logical line.
//
// It returns true when it consumed the whole line (blank or comment), and
// false when indentation was processed and the caller should scan code from
// the current position.
func (l *lexer) lineStart() bool {
	start := l.pos
	for l.pos < len(l.src) && isIndentSpace(l.src[l.pos]) {
		l.pos++
	}
	indentEnd := l.pos

	if l.pos >= len(l.src) {
		// A trailing whitespace-only line without a newline produces an empty
		// NL token, matching CPython.
		if indentEnd > start {
			l.emitEmpty(KindNL, l.pos)
		}
		return true
	}

	switch c := l.src[l.pos]; {
	case c == '#':
		l.scanComment()
		if l.pos >= len(l.src) {
			l.emitEmpty(KindNL, l.pos)
			return true
		}
		l.scanNewlineToken(true)
		return true
	case isNewlineAt(l.src, l.pos):
		l.scanNewlineToken(true)
		return true
	}

	l.applyIndentation(start, indentEnd)
	l.atLineStart = false
	l.lineHasToken = false
	return false
}

// scanToken scans one token or insignificant whitespace in code context.
func (l *lexer) scanToken() {
	if l.pos >= len(l.src) {
		return
	}
	c := l.src[l.pos]
	switch {
	case c == ' ' || c == '\t' || c == '\f':
		l.pos++
		return
	case isNewlineAt(l.src, l.pos):
		l.scanNewlineToken(false)
		return
	case c == '#':
		l.scanComment()
		return
	case c == '\\':
		l.scanLineContinuation()
		return
	case c == '\'' || c == '"':
		l.scanString(l.pos, 0)
		return
	}

	if prefixLen, ok := l.stringPrefixAt(l.pos); ok {
		l.scanString(l.pos, prefixLen)
		return
	}

	switch {
	case c == '.' && isDigitAt(l.src, l.pos+1):
		l.scanNumber()
	case isDigit(c):
		l.scanNumber()
	case isIdentStartAt(l.src, l.pos):
		l.scanName()
	default:
		l.scanOperator()
	}
}

// scanNewlineToken consumes one physical newline. blank reports whether the
// line carries no logical tokens, in which case the newline is NL rather than
// NEWLINE (or always NL inside brackets).
func (l *lexer) scanNewlineToken(blank bool) {
	start := l.pos
	n := newlineLen(l.src, l.pos)
	l.pos += n
	text := string(l.src[start:l.pos])
	kind := KindNewline
	if blank || len(l.brackets) > 0 || !l.lineHasToken {
		kind = KindNL
	}
	l.emit(kind, text, start, l.pos)
	if kind == KindNewline {
		l.lineHasToken = false
	}
	l.atLineStart = len(l.brackets) == 0
}

// skipToLineEnd advances to the next line terminator (or EOF). It is used to
// recover from a malformed literal without turning the remainder of the line
// into additional, misleading tokens.
func (l *lexer) skipToLineEnd() {
	for l.pos < len(l.src) && !isNewlineAt(l.src, l.pos) {
		l.pos++
	}
}

// scanComment consumes a comment up to, but not including, the line
// terminator.
func (l *lexer) scanComment() {
	start := l.pos
	for l.pos < len(l.src) && !isNewlineAt(l.src, l.pos) {
		l.pos++
	}
	l.emit(KindComment, string(l.src[start:l.pos]), start, l.pos)
}

// scanLineContinuation handles a backslash outside a string.
func (l *lexer) scanLineContinuation() {
	start := l.pos
	if start+1 < len(l.src) && isNewlineAt(l.src, start+1) {
		l.pos = start + 1 + newlineLen(l.src, start+1)
		if l.pos >= len(l.src) {
			// A continuation with nothing after it, not even whitespace, is an
			// incomplete statement. A whitespace-only following line is valid
			// and gets the synthetic NEWLINE in finish.
			l.errorf(source.Range{Start: start, End: start + 1}, CodeEOFInStatement,
				"unexpected end of file after line continuation character")
		}
		// The continuation is not a logical line boundary, so indentation on
		// the following physical line is insignificant.
		l.atLineStart = false
		return
	}
	if start+1 >= len(l.src) {
		l.errorf(source.Range{Start: start, End: start + 1}, CodeLineContinuation,
			"unexpected end of file after line continuation character")
		l.pos = len(l.src)
		return
	}
	l.errorf(l.spanRune(start+1), CodeLineContinuation,
		"unexpected character after line continuation character")
	l.pos++ // consume the backslash; the next character is scanned normally
}

// finish emits the synthetic end of a logical line, closes every open
// indentation level and appends ENDMARKER.
func (l *lexer) finish() {
	if len(l.brackets) > 0 && !l.bracketError {
		open := l.brackets[len(l.brackets)-1]
		l.diags.Add(diagnostics.Diagnostic{
			Severity: diagnostics.SeverityError,
			Code:     CodeEOFInStatement,
			Message:  "unexpected end of file in multi-line statement",
			Span:     l.file.DiagnosticSpan(sourceRange(len(l.src), len(l.src))),
			Notes: []diagnostics.Note{{
				Message: "the unmatched bracket is the '" + string(open.ch) + "' opened here",
				Span:    l.file.DiagnosticSpan(l.spanAt(open.pos)),
				HasSpan: true,
			}},
		})
	}
	if l.lineHasToken {
		// CPython reports an empty NEWLINE at end of file when the last
		// logical line has no terminator.
		l.emitEmpty(KindNewline, len(l.src))
	}
	for len(l.indents) > 1 {
		l.indents = l.indents[:len(l.indents)-1]
		l.emitEmpty(KindDedent, len(l.src))
	}
	l.emitEmpty(KindEndMarker, len(l.src))
}

// emit appends a token with text covering [start, end).
func (l *lexer) emit(kind Kind, text string, start, end int) {
	tok := Token{Kind: kind, Text: text, Range: source.Range{Start: start, End: end}}
	if kind == KindName {
		tok.Keyword = LookupKeyword(text)
	}
	l.tokens = append(l.tokens, tok)
}

// emitEmpty appends a zero-width synthetic token at offset.
func (l *lexer) emitEmpty(kind Kind, offset int) {
	l.tokens = append(l.tokens, Token{Kind: kind, Range: source.Range{Start: offset, End: offset}})
}

// markCode records that the current logical line contains a real token.
func (l *lexer) markCode() { l.lineHasToken = true }

// isDigit reports whether b is an ASCII decimal digit.
func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// isDigitAt reports whether src[i] is an ASCII decimal digit.
func isDigitAt(src []byte, i int) bool { return i < len(src) && isDigit(src[i]) }

// isIndentSpace reports whether b may appear in indentation.
func isIndentSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\f' }

// isNewlineAt reports whether a line terminator starts at i. Python accepts
// LF, CRLF and, in files, lone CR as universal newlines.
func isNewlineAt(src []byte, i int) bool {
	return i < len(src) && (src[i] == '\n' || src[i] == '\r')
}

// newlineLen returns the byte length of the line terminator at i.
func newlineLen(src []byte, i int) int {
	if src[i] == '\r' && i+1 < len(src) && src[i+1] == '\n' {
		return 2
	}
	return 1
}

// runeLen returns the byte length of the first rune in b. Invalid UTF-8 is
// treated as a single byte; encoding validation happens before lexing.
func runeLen(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	_, size := utf8.DecodeRune(b)
	return size
}
