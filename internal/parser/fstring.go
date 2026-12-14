package parser

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
)

// parseFString parses one f-string from FSTRING_START through FSTRING_END.
func (p *parser) parseFString() (ast.Expr, error) {
	start := p.advance() // FSTRING_START
	open, close := fstringDelimiters(start.Text)
	values := []ast.Expr{}

	for {
		tok := p.cur()
		switch {
		case tok.Kind == lexer.KindFStringMiddle:
			p.advance()
			// The lexer stores the raw literal chunk (escapes and quotes
			// preserved, doubled braces collapsed). Re-wrap it in the original
			// delimiters so the shared string-literal decoder produces the
			// same value as a normal literal, including escapes and embedded
			// quote characters.
			values = append(values, &ast.Constant{
				Base: ast.Base{R: tok.Range},
				Kind: ast.Str,
				Text: open + tok.Text + close,
			})
		case tok.Kind == lexer.KindOp && tok.Text == "{":
			field, debug, err := p.parseFStringField()
			if err != nil {
				return nil, err
			}
			if debug != nil {
				values = append(values, debug)
			}
			values = append(values, field)
		case tok.Kind == lexer.KindFStringEnd:
			end := p.advance()
			return &ast.JoinedStr{
				Base:   ast.Base{R: rng(start.Range.Start, end.Range.End)},
				Values: values,
			}, nil
		default:
			return nil, p.fail(tok, CodeFString, "f-string: unexpected %s", describe(tok))
		}
	}
}

// parseFStringExpr parses a replacement-field expression. PEP 701 permits a
// full expression list (including an unparenthesised tuple) and a bare yield
// expression here.
func (p *parser) parseFStringExpr() (ast.Expr, error) {
	if p.atKeyword(lexer.KwYield) {
		return p.parseYield()
	}
	return p.parseExpressionListStar()
}

// parseFStringField parses one replacement field, including its closing brace.
// The current token is '{'. The second result is the literal text produced by
// the debug '=' form, which the caller inserts before the formatted value.
func (p *parser) parseFStringField() (*ast.FormattedValue, *ast.Constant, error) {
	open := p.advance() // {
	if p.atOp("}") {
		return nil, nil, p.fail(p.cur(), CodeFString,
			"f-string: replacement field cannot be empty")
	}

	value, err := p.parseFStringExpr()
	if err != nil {
		return nil, nil, err
	}

	debug := false
	var debugEnd int
	if p.atOp("=") {
		next := p.peek(1)
		if next.Kind == lexer.KindOp && (next.Text == "}" || next.Text == ":" || next.Text == "!") {
			p.advance()
			debug = true
			debugEnd = p.cur().Range.Start
		}
	}

	conversion := ast.NoConversion
	if p.atOp("!") {
		p.advance()
		convTok, err := p.expectIdentifier("a conversion character")
		if err != nil {
			return nil, nil, err
		}
		switch convTok.Text {
		case "s":
			conversion = ast.StrConversion
		case "r":
			conversion = ast.ReprConversion
		case "a":
			conversion = ast.ASCIIConversion
		default:
			return nil, nil, p.fail(convTok, CodeFString,
				"f-string: invalid conversion character %q", convTok.Text)
		}
	}

	var formatSpec ast.Expr
	if p.atOp(":") {
		p.advance()
		formatSpec, err = p.parseFStringFormatSpec()
		if err != nil {
			return nil, nil, err
		}
	}

	closeTok, err := p.expectOp("}")
	if err != nil {
		return nil, nil, err
	}

	var debugText *ast.Constant
	if debug {
		if conversion == ast.NoConversion && formatSpec == nil {
			conversion = ast.ReprConversion
		}
		text := string(p.file.Text()[open.Range.End:debugEnd])
		debugText = &ast.Constant{
			Base: ast.Base{R: rng(open.Range.End, debugEnd)},
			Kind: ast.Str,
			Text: text,
		}
	}

	return &ast.FormattedValue{
		Base:       ast.Base{R: rng(open.Range.Start, closeTok.Range.End)},
		Value:      value,
		Conversion: conversion,
		FormatSpec: formatSpec,
	}, debugText, nil
}

// fstringDelimiters splits an FSTRING_START token's source text into the
// opening delimiter (prefix plus quote run) and the closing quote run. The
// lexer has already validated the token, so a missing quote is impossible in a
// parsed f-string.
func fstringDelimiters(open string) (string, string) {
	if open == "" {
		return "", ""
	}
	quote := open[len(open)-1]
	run := 0
	for run < len(open) && open[len(open)-1-run] == quote {
		run++
	}
	if run > 3 {
		run = 3
	}
	return open, open[len(open)-run:]
}

// parseFStringFormatSpec parses the literals and nested fields of a format
// specification. It stops before the closing '}' of the enclosing field.
func (p *parser) parseFStringFormatSpec() (ast.Expr, error) {
	start := p.cur().Range.Start
	values := []ast.Expr{}
	end := start

	for {
		tok := p.cur()
		switch {
		case tok.Kind == lexer.KindFStringMiddle:
			p.advance()
			values = append(values, &ast.Constant{
				Base: ast.Base{R: tok.Range},
				Kind: ast.Str,
				Text: tok.Text,
			})
			end = tok.Range.End
		case tok.Kind == lexer.KindOp && tok.Text == "{":
			field, debug, err := p.parseFStringField()
			if err != nil {
				return nil, err
			}
			if debug != nil {
				values = append(values, debug)
			}
			values = append(values, field)
			end = field.Span().End
		case tok.Kind == lexer.KindOp && tok.Text == "}":
			return &ast.JoinedStr{
				Base:   ast.Base{R: rng(start, end)},
				Values: values,
			}, nil
		case tok.Kind == lexer.KindFStringEnd:
			return nil, p.fail(tok, CodeFString,
				"f-string: expecting '}' before the end of the string")
		default:
			return nil, p.fail(tok, CodeFString,
				"f-string: invalid format specification token %s", describe(tok))
		}
	}
}
