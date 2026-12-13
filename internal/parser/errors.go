package parser

import (
	"errors"
	"fmt"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// Parser diagnostic codes. Codes are part of Scute's user-facing interface:
// tests assert on them and documentation lists them, so a change is a
// compatibility change.
const (
	// CodeUnexpectedToken reports a token that cannot begin the construct the
	// grammar requires here.
	CodeUnexpectedToken diagnostics.Code = "PAR001"
	// CodeExpectedToken reports a missing required token.
	CodeExpectedToken diagnostics.Code = "PAR002"
	// CodeInvalidTarget reports an assignment, deletion, loop or with target
	// that cannot be bound.
	CodeInvalidTarget diagnostics.Code = "PAR003"
	// CodeInvalidPattern reports a malformed or unsupported match pattern.
	CodeInvalidPattern diagnostics.Code = "PAR004"
	// CodeNesting reports that nested expressions exceed the parser limit.
	CodeNesting diagnostics.Code = "PAR005"
	// CodeFString reports a malformed f-string replacement field.
	CodeFString diagnostics.Code = "PAR006"
	// CodeParameter reports a malformed parameter list.
	CodeParameter diagnostics.Code = "PAR007"
	// CodeInvalidLiteral reports a numeric literal whose spelling the compiler
	// rejects even though the tokenizer accepts it, such as leading zeros.
	CodeInvalidLiteral diagnostics.Code = "PAR008"
)

// errSyntax is the value returned by parsing functions after they have
// recorded a primary diagnostic. It carries no message: the diagnostic is the
// user-facing error, and callers only need to know that parsing failed.
var errSyntax = errors.New("syntax error")

// fail records an error diagnostic for tok and returns errSyntax.
func (p *parser) fail(tok lexer.Token, code diagnostics.Code, format string, args ...any) error {
	return p.failRange(tok.Range, code, format, args...)
}

// failRange records an error diagnostic for r and returns errSyntax.
func (p *parser) failRange(r source.Range, code diagnostics.Code, format string, args ...any) error {
	p.diags.Add(diagnostics.Diagnostic{
		Severity: diagnostics.SeverityError,
		Code:     code,
		Message:  fmt.Sprintf(format, args...),
		Span:     p.file.DiagnosticSpan(r),
	})
	return errSyntax
}

// expected records a "expected X" diagnostic at tok.
func (p *parser) expected(tok lexer.Token, what string) error {
	return p.fail(tok, CodeExpectedToken, "expected %s, found %s", what, describe(tok))
}

// unexpected records an "unexpected X" diagnostic at tok.
func (p *parser) unexpected(tok lexer.Token) error {
	return p.fail(tok, CodeUnexpectedToken, "invalid syntax: unexpected %s", describe(tok))
}

// describe renders a token for a diagnostic message.
func describe(t lexer.Token) string {
	switch t.Kind {
	case lexer.KindEndMarker:
		return "end of file"
	case lexer.KindNewline:
		return "end of line"
	case lexer.KindIndent:
		return "an indented block"
	case lexer.KindDedent:
		return "the end of an indented block"
	case lexer.KindName, lexer.KindOp:
		return fmt.Sprintf("%q", t.Text)
	case lexer.KindNumber:
		return fmt.Sprintf("number %q", t.Text)
	case lexer.KindString:
		return "a string literal"
	case lexer.KindFStringStart:
		return "an f-string"
	case lexer.KindFStringMiddle:
		return "f-string text"
	case lexer.KindFStringEnd:
		return "the end of an f-string"
	default:
		return fmt.Sprintf("%s %q", t.Kind, t.Text)
	}
}
