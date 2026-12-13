package lexer

import (
	"fmt"

	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// Lexical diagnostic codes. Codes are part of Scute's user-facing interface:
// tests assert on them and documentation lists them, so a change is a
// compatibility change.
const (
	// CodeUnexpectedCharacter reports a byte or rune that cannot begin a token.
	CodeUnexpectedCharacter diagnostics.Code = "LEX001"
	// CodeUnterminatedString reports a string literal that reaches a newline
	// or end of file before its closing quote.
	CodeUnterminatedString diagnostics.Code = "LEX002"
	// CodeInvalidNumber reports a malformed numeric literal.
	CodeInvalidNumber diagnostics.Code = "LEX003"
	// CodeInvalidEscape reports an invalid escape sequence. CPython treats most
	// of these as SyntaxWarning rather than SyntaxError, so this is a warning.
	CodeInvalidEscape diagnostics.Code = "LEX004"
	// CodeIndentation reports an indentation level that does not match any
	// enclosing level.
	CodeIndentation diagnostics.Code = "LEX005"
	// CodeTabError reports ambiguous mixed tabs and spaces, matching CPython's
	// TabError.
	CodeTabError diagnostics.Code = "LEX006"
	// CodeEOFInStatement reports end of file inside brackets or after an
	// explicit line continuation.
	CodeEOFInStatement diagnostics.Code = "LEX007"
	// CodeBracket reports an unmatched or mismatched closing bracket.
	CodeBracket diagnostics.Code = "LEX008"
	// CodeLineContinuation reports a backslash not followed by a newline.
	CodeLineContinuation diagnostics.Code = "LEX009"
	// CodeFString reports an f-string syntax error that the lexer can detect,
	// such as a single '}' or an unterminated replacement field.
	CodeFString diagnostics.Code = "LEX011"
	// CodeNesting reports that delimiters or f-strings exceed the supported
	// nesting limit.
	CodeNesting diagnostics.Code = "LEX012"
	// CodeInvalidString reports a string literal that is structurally invalid,
	// such as a bytes literal containing non-ASCII text.
	CodeInvalidString diagnostics.Code = "LEX014"
)

// maxNesting bounds bracket and f-string nesting so pathological input cannot
// exhaust the Go stack. CPython's compiler uses a similar limit (200) for
// nested parentheses.
const maxNesting = 200

// errorf records an error diagnostic for r.
func (l *lexer) errorf(r source.Range, code diagnostics.Code, format string, args ...any) {
	l.add(diagnostics.SeverityError, r, code, format, args...)
}

// warnf records a warning diagnostic for r.
func (l *lexer) warnf(r source.Range, code diagnostics.Code, format string, args ...any) {
	l.add(diagnostics.SeverityWarning, r, code, format, args...)
}

func (l *lexer) add(severity diagnostics.Severity, r source.Range, code diagnostics.Code, format string, args ...any) {
	l.diags.Add(diagnostics.Diagnostic{
		Severity: severity,
		Code:     code,
		Message:  fmt.Sprintf(format, args...),
		Span:     l.file.DiagnosticSpan(r),
	})
}

// sourceRange is a small constructor used where a range is not derived from
// the scanner's current state.
func sourceRange(start, end int) source.Range { return source.Range{Start: start, End: end} }

// spanAt returns a one-byte range at offset, clamped to the file. It is used
// for diagnostics that point at a single character.
func (l *lexer) spanAt(offset int) source.Range {
	if offset < 0 {
		offset = 0
	}
	end := offset + 1
	if end > len(l.src) {
		end = len(l.src)
	}
	return source.Range{Start: offset, End: end}
}

// spanRune returns the range of the UTF-8 rune starting at offset.
func (l *lexer) spanRune(offset int) source.Range {
	if offset >= len(l.src) {
		return source.Range{Start: len(l.src), End: len(l.src)}
	}
	return source.Range{Start: offset, End: offset + runeLen(l.src[offset:])}
}
