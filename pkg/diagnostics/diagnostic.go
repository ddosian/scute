// Package diagnostics defines Scute's structured compiler diagnostics.
//
// A diagnostic is a message anchored to a span of source text. Every
// compiler stage reports problems through this package so that errors look
// the same whether they come from the lexer, the parser, semantic analysis,
// the IR verifier or the backend.
//
// Diagnostics are values, not control flow: stages accumulate them in a
// [Bag] and the driver decides whether compilation can continue. This keeps
// error recovery local to each stage and makes it possible to report several
// independent errors in a single run.
//
// Diagnostic codes are stable, short strings. Each producing package owns a
// range of prefixes (for example "SRC" for package source, "LEX" for the
// lexer) and documents its codes next to the code constants.
package diagnostics

import (
	"fmt"
	"sort"
	"strings"
)

// Severity classifies a diagnostic.
type Severity int

const (
	// SeverityError marks a problem that prevents successful compilation.
	SeverityError Severity = iota
	// SeverityWarning marks a problem that does not prevent compilation.
	SeverityWarning
	// SeverityNote marks supplemental information attached to a diagnostic.
	SeverityNote
)

// String returns the lowercase name of the severity.
func (s Severity) String() string {
	switch s {
	case SeverityError:
		return "error"
	case SeverityWarning:
		return "warning"
	case SeverityNote:
		return "note"
	default:
		return fmt.Sprintf("severity(%d)", int(s))
	}
}

// Position is a location in a source file.
//
// Offset is a zero-based byte offset into the UTF-8 source text. Line and
// Column are one-based for display; Column counts Unicode code points, not
// bytes, matching how Python reports positions.
//
// The zero Position is invalid; use [Position.IsValid] to test.
type Position struct {
	Offset int
	Line   int
	Column int
}

// IsValid reports whether p refers to a real location.
func (p Position) IsValid() bool { return p.Line > 0 && p.Column > 0 && p.Offset >= 0 }

// Before reports whether p starts before q in the source text.
func (p Position) Before(q Position) bool { return p.Offset < q.Offset }

// String formats the position as "line:column".
func (p Position) String() string {
	if !p.IsValid() {
		return "?"
	}
	return fmt.Sprintf("%d:%d", p.Line, p.Column)
}

// Span is a half-open range of source text, [Start, End).
//
// A zero-width span (Start == End) denotes an insertion point; diagnostics
// use it to point at a single character boundary. An invalid span means the
// diagnostic is not tied to source text.
type Span struct {
	Start Position
	End   Position
}

// IsValid reports whether the span has a valid start position.
func (s Span) IsValid() bool { return s.Start.IsValid() }

// IsEmpty reports whether the span covers no text.
func (s Span) IsEmpty() bool { return s.Start.Offset == s.End.Offset }

// String formats the span as "line:column" or "line:column-line:column".
func (s Span) String() string {
	if !s.IsValid() {
		return "?"
	}
	if s.IsEmpty() || s.Start == s.End {
		return s.Start.String()
	}
	if s.Start.Line == s.End.Line {
		return fmt.Sprintf("%d:%d-%d", s.Start.Line, s.Start.Column, s.End.Column)
	}
	return fmt.Sprintf("%d:%d-%s", s.Start.Line, s.Start.Column, s.End.String())
}

// Code is a stable identifier for a class of diagnostic, such as "SRC001".
//
// Codes are part of Scute's user-facing interface: tests assert on them and
// documentation lists them, so changing a code is a compatibility change.
type Code string

// String returns the code itself.
func (c Code) String() string { return string(c) }

// CodeNone marks a diagnostic that has no specific code.
const CodeNone Code = ""

// Note is supplemental information attached to a diagnostic, such as a hint
// or the location of a related declaration.
type Note struct {
	Message string
	Span    Span
	// HasSpan indicates that Span should be shown to the user.
	HasSpan bool
}

// Diagnostic is a single compiler message.
type Diagnostic struct {
	// Filename is the display name of the source file, if known.
	Filename string
	Severity Severity
	Code     Code
	Message  string
	Span     Span
	Notes    []Note
}

// Error implements the error interface so a diagnostic can be returned
// directly from code that only needs a single failure. The format matches
// the first line produced by [Render].
func (d Diagnostic) Error() string {
	var b strings.Builder
	if d.Filename != "" {
		b.WriteString(d.Filename)
		b.WriteByte(':')
	}
	if d.Span.IsValid() {
		b.WriteString(d.Span.Start.String())
		b.WriteString(": ")
	}
	b.WriteString(d.Severity.String())
	if d.Code != CodeNone {
		b.WriteByte('[')
		b.WriteString(d.Code.String())
		b.WriteByte(']')
	}
	b.WriteString(": ")
	b.WriteString(d.Message)
	return b.String()
}

// Sort orders diagnostics by source position, keeping related messages
// adjacent, and finally by severity. The result is deterministic, which
// matters for golden tests.
func Sort(ds []Diagnostic) {
	sort.SliceStable(ds, func(i, j int) bool {
		a, b := ds[i], ds[j]
		if a.Span.Start.Offset != b.Span.Start.Offset {
			return a.Span.Start.Offset < b.Span.Start.Offset
		}
		if a.Severity != b.Severity {
			return a.Severity < b.Severity
		}
		return a.Message < b.Message
	})
}
