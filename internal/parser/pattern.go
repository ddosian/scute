package parser

import (
	"strings"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
)

// parseNamePattern parses a capture pattern, a value pattern or a class
// pattern starting from an identifier.
func (p *parser) parseNamePattern() (ast.Pattern, error) {
	start := p.advance()
	var expr ast.Expr = &ast.Name{
		Base:    ast.Base{R: start.Range},
		ID:      start.Text,
		Context: ast.LoadContext,
	}
	dotted := false
	for p.atOp(".") {
		p.advance()
		attr, err := p.expectIdentifier("an attribute name after '.'")
		if err != nil {
			return nil, err
		}
		expr = &ast.Attribute{
			Base:    ast.Base{R: rng(expr.Span().Start, attr.Range.End)},
			Value:   expr,
			Attr:    attr.Text,
			Context: ast.LoadContext,
		}
		dotted = true
	}

	if p.atOp("(") {
		return p.parseClassPattern(expr)
	}
	if dotted {
		return &ast.MatchValue{Base: ast.Base{R: expr.Span()}, Value: expr}, nil
	}
	return &ast.MatchAs{
		Base: ast.Base{R: start.Range},
		Name: start.Text,
	}, nil
}

// parseParenPattern parses a group pattern or a parenthesised sequence
// pattern.
func (p *parser) parseParenPattern() (ast.Pattern, error) {
	open := p.advance() // (
	if p.atOp(")") {
		closeTok := p.advance()
		return &ast.MatchSequence{
			Base: ast.Base{R: rng(open.Range.Start, closeTok.Range.End)},
		}, nil
	}

	first, err := p.parseStarPatternOrPattern()
	if err != nil {
		return nil, err
	}
	if !p.atOp(",") {
		if _, err := p.expectOp(")"); err != nil {
			return nil, err
		}
		return first, nil
	}

	patterns := []ast.Pattern{first}
	for p.atOp(",") {
		p.advance()
		if p.atOp(")") {
			break
		}
		next, err := p.parseStarPatternOrPattern()
		if err != nil {
			return nil, err
		}
		patterns = append(patterns, next)
	}
	closeTok, err := p.expectOp(")")
	if err != nil {
		return nil, err
	}
	if err := p.checkSequenceStars(patterns, rng(open.Range.Start, closeTok.Range.End)); err != nil {
		return nil, err
	}
	return &ast.MatchSequence{
		Base:     ast.Base{R: rng(open.Range.Start, closeTok.Range.End)},
		Patterns: patterns,
	}, nil
}

// parseSequencePattern parses a bracketed sequence pattern.
func (p *parser) parseSequencePattern() (ast.Pattern, error) {
	open := p.advance() // [
	var patterns []ast.Pattern
	for !p.atOp("]") {
		next, err := p.parseStarPatternOrPattern()
		if err != nil {
			return nil, err
		}
		patterns = append(patterns, next)
		if !p.atOp(",") {
			break
		}
		p.advance()
	}
	closeTok, err := p.expectOp("]")
	if err != nil {
		return nil, err
	}
	if err := p.checkSequenceStars(patterns, rng(open.Range.Start, closeTok.Range.End)); err != nil {
		return nil, err
	}
	return &ast.MatchSequence{
		Base:     ast.Base{R: rng(open.Range.Start, closeTok.Range.End)},
		Patterns: patterns,
	}, nil
}

// parseStarPatternOrPattern parses a star pattern or an ordinary pattern.
func (p *parser) parseStarPatternOrPattern() (ast.Pattern, error) {
	if !p.atOp("*") {
		return p.parsePattern()
	}
	star := p.advance()
	name, end, err := p.captureName("star")
	if err != nil {
		return nil, err
	}
	return &ast.MatchStar{
		Base: ast.Base{R: rng(star.Range.Start, end)},
		Name: name,
	}, nil
}

// parseMappingPattern parses a mapping pattern.
func (p *parser) parseMappingPattern() (ast.Pattern, error) {
	open := p.advance() // {
	var keys []ast.Expr
	var patterns []ast.Pattern
	rest := ""
	for !p.atOp("}") {
		if p.atOp("**") {
			p.advance()
			if rest != "" {
				return nil, p.fail(p.cur(), CodeInvalidPattern,
					"a mapping pattern can have only one **rest capture")
			}
			name, _, err := p.captureName("rest")
			if err != nil {
				return nil, err
			}
			if name == "" {
				return nil, p.fail(p.cur(), CodeInvalidPattern,
					"a mapping pattern cannot use '_' as the **rest capture")
			}
			rest = name
		} else {
			key, err := p.parseMappingKey()
			if err != nil {
				return nil, err
			}
			if _, err := p.expectOp(":"); err != nil {
				return nil, err
			}
			value, err := p.parsePattern()
			if err != nil {
				return nil, err
			}
			keys = append(keys, key)
			patterns = append(patterns, value)
		}
		if !p.atOp(",") {
			break
		}
		p.advance()
	}
	closeTok, err := p.expectOp("}")
	if err != nil {
		return nil, err
	}
	return &ast.MatchMapping{
		Base:     ast.Base{R: rng(open.Range.Start, closeTok.Range.End)},
		Keys:     keys,
		Patterns: patterns,
		Rest:     rest,
	}, nil
}

// parseClassPattern parses a class pattern after its dotted class name.
func (p *parser) parseClassPattern(class ast.Expr) (ast.Pattern, error) {
	p.advance() // (
	var positional []ast.Pattern
	var kwAttrs []string
	var kwPatterns []ast.Pattern

	for !p.atOp(")") {
		if isKeywordArgumentStart(p.cur(), p.peek(1)) {
			name := p.advance()
			p.advance() // '='
			pattern, err := p.parsePattern()
			if err != nil {
				return nil, err
			}
			kwAttrs = append(kwAttrs, name.Text)
			kwPatterns = append(kwPatterns, pattern)
		} else {
			if p.atOp("*") {
				return nil, p.fail(p.cur(), CodeInvalidPattern,
					"a star pattern is not allowed in a class pattern")
			}
			pattern, err := p.parsePattern()
			if err != nil {
				return nil, err
			}
			positional = append(positional, pattern)
		}
		if !p.atOp(",") {
			break
		}
		p.advance()
	}
	closeTok, err := p.expectOp(")")
	if err != nil {
		return nil, err
	}
	return &ast.MatchClass{
		Base:        ast.Base{R: rng(class.Span().Start, closeTok.Range.End)},
		Class:       class,
		Patterns:    positional,
		KwdAttrs:    kwAttrs,
		KwdPatterns: kwPatterns,
	}, nil
}

// parseLiteralPattern parses a literal pattern such as 1, -2, 1+2j or "x".
func (p *parser) parseLiteralPattern() (ast.Pattern, error) {
	value, err := p.parsePatternLiteral()
	if err != nil {
		return nil, err
	}
	return &ast.MatchValue{
		Base:  ast.Base{R: value.Span()},
		Value: value,
	}, nil
}

// parseMappingKey parses a mapping-pattern key.
func (p *parser) parseMappingKey() (ast.Expr, error) {
	tok := p.cur()
	switch {
	case tok.Kind == lexer.KindString:
		return p.parsePatternString()
	case tok.Kind == lexer.KindNumber:
		return p.parsePatternNumber()
	case tok.Kind == lexer.KindOp && (tok.Text == "+" || tok.Text == "-"):
		return p.parsePatternNumber()
	case tok.Kind == lexer.KindName && (tok.Keyword == lexer.KwTrue || tok.Keyword == lexer.KwFalse):
		p.advance()
		return &ast.Constant{
			Base: ast.Base{R: tok.Range},
			Kind: ast.Bool,
			Text: tok.Text,
		}, nil
	case tok.Kind == lexer.KindName && tok.Keyword == lexer.KwNone:
		p.advance()
		return &ast.Constant{
			Base: ast.Base{R: tok.Range},
			Kind: ast.None,
			Text: tok.Text,
		}, nil
	case isIdentifier(tok):
		start := p.advance()
		var expr ast.Expr = &ast.Name{
			Base:    ast.Base{R: start.Range},
			ID:      start.Text,
			Context: ast.LoadContext,
		}
		dotted := false
		for p.atOp(".") {
			p.advance()
			attr, err := p.expectIdentifier("an attribute name after '.'")
			if err != nil {
				return nil, err
			}
			expr = &ast.Attribute{
				Base:    ast.Base{R: rng(expr.Span().Start, attr.Range.End)},
				Value:   expr,
				Attr:    attr.Text,
				Context: ast.LoadContext,
			}
			dotted = true
		}
		if !dotted {
			return nil, p.fail(start, CodeInvalidPattern,
				"a mapping-pattern key must be a literal or a dotted name")
		}
		return expr, nil
	}
	return nil, p.fail(tok, CodeInvalidPattern,
		"invalid mapping-pattern key: unexpected %s", describe(tok))
}

// parsePatternLiteral parses a literal pattern value expression.
func (p *parser) parsePatternLiteral() (ast.Expr, error) {
	tok := p.cur()
	switch {
	case tok.Kind == lexer.KindString:
		return p.parsePatternString()
	case tok.Kind == lexer.KindNumber:
		return p.parsePatternNumber()
	case tok.Kind == lexer.KindOp && (tok.Text == "+" || tok.Text == "-"):
		return p.parsePatternNumber()
	}
	return nil, p.fail(tok, CodeInvalidPattern,
		"invalid literal pattern: unexpected %s", describe(tok))
}

// parsePatternString parses adjacent string literals in a pattern. F-strings
// are not patterns.
func (p *parser) parsePatternString() (ast.Expr, error) {
	start := p.cur().Range.Start
	var parts []ast.Expr
	bytesSeen := false
	strSeen := false
	end := start
	for p.at(lexer.KindString) {
		tok := p.advance()
		kind := ast.Str
		if tok.Str.Bytes {
			kind = ast.Bytes
			bytesSeen = true
		} else {
			strSeen = true
		}
		parts = append(parts, &ast.Constant{Base: ast.Base{R: tok.Range}, Kind: kind, Text: tok.Text})
		end = tok.Range.End
	}
	if bytesSeen && strSeen {
		return nil, p.failRange(rng(start, end), CodeInvalidPattern,
			"cannot mix bytes and nonbytes literals in a pattern")
	}
	if len(parts) == 0 {
		return nil, p.fail(p.cur(), CodeInvalidPattern, "expected a string literal pattern")
	}
	if len(parts) == 1 {
		return parts[0], nil
	}
	kind := ast.Str
	if bytesSeen {
		kind = ast.Bytes
	}
	return &ast.Constant{
		Base: ast.Base{R: rng(start, end)},
		Kind: kind,
		Text: string(p.file.Text()[start:end]),
	}, nil
}

// parsePatternNumber parses a signed real number, an imaginary literal or a
// complex number in a pattern.
func (p *parser) parsePatternNumber() (ast.Expr, error) {
	start := p.cur()
	var sign ast.UnaryOperator
	hasSign := false
	if p.atOp("+") || p.atOp("-") {
		tok := p.advance()
		hasSign = true
		if tok.Text == "+" {
			sign = ast.UAdd
		} else {
			sign = ast.USub
		}
	}
	numTok := p.cur()
	if numTok.Kind != lexer.KindNumber {
		return nil, p.fail(numTok, CodeInvalidPattern,
			"expected a number in a literal pattern, found %s", describe(numTok))
	}
	p.advance()

	var value ast.Expr = &ast.Constant{
		Base: ast.Base{R: numTok.Range},
		Kind: numberKind(numTok.Text),
		Text: numTok.Text,
	}
	if hasSign {
		value = &ast.UnaryOp{
			Base:    ast.Base{R: rng(start.Range.Start, numTok.Range.End)},
			Op:      sign,
			Operand: value,
		}
	}

	// A complex pattern continues with '+' or '-' and an imaginary literal.
	if (p.atOp("+") || p.atOp("-")) && p.peek(1).Kind == lexer.KindNumber &&
		strings.HasSuffix(strings.ToLower(p.peek(1).Text), "j") {
		opTok := p.advance()
		imagTok := p.advance()
		op := ast.Add
		if opTok.Text == "-" {
			op = ast.Sub
		}
		imag := &ast.Constant{
			Base: ast.Base{R: imagTok.Range},
			Kind: ast.Complex,
			Text: imagTok.Text,
		}
		value = &ast.BinOp{
			Base:  ast.Base{R: rng(value.Span().Start, imagTok.Range.End)},
			Left:  value,
			Op:    op,
			Right: imag,
		}
	}
	return value, nil
}

// captureName parses a capture name, rejecting keywords and the wildcard.
func (p *parser) captureName(context string) (string, int, error) {
	tok := p.cur()
	if !isIdentifier(tok) {
		return "", 0, p.expected(tok, "a capture name after "+quoted(context))
	}
	if tok.Text == "_" {
		if context == "star" || context == "rest" {
			p.advance()
			return "", tok.Range.End, nil
		}
		return "", 0, p.fail(tok, CodeInvalidPattern,
			"cannot use '_' as a capture name")
	}
	p.advance()
	return tok.Text, tok.Range.End, nil
}
