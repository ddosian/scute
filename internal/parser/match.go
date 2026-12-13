package parser

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/source"
)

// parseMatch parses a match statement.
func (p *parser) parseMatch(start lexer.Token) (ast.Stmt, error) {
	p.advance() // match
	subject, err := p.parseMatchSubject()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectOp(":"); err != nil {
		return nil, err
	}
	cases, err := p.parseMatchSuite()
	if err != nil {
		return nil, err
	}
	end := subject.Span().End
	if len(cases) > 0 {
		end = cases[len(cases)-1].Span().End
	}
	return &ast.Match{
		Base:    ast.Base{R: rng(start.Range.Start, end)},
		Subject: subject,
		Cases:   cases,
	}, nil
}

// parseMatchSubject parses a match subject expression, which may be a bare
// tuple without parentheses.
func (p *parser) parseMatchSubject() (ast.Expr, error) {
	start := p.cur().Range.Start
	first, err := p.parseStarNamedExpr()
	if err != nil {
		return nil, err
	}
	if !p.atOp(",") {
		if _, starred := first.(*ast.Starred); starred {
			return nil, p.failRange(first.Span(), CodeInvalidPattern,
				"cannot use a starred expression as a match subject")
		}
		return first, nil
	}

	elts := []ast.Expr{first}
	end := first.Span().End
	for p.atOp(",") {
		p.advance()
		if p.atOp(":") {
			break
		}
		elt, err := p.parseStarNamedExpr()
		if err != nil {
			return nil, err
		}
		elts = append(elts, elt)
		end = elt.Span().End
	}
	return &ast.Tuple{
		Base:    ast.Base{R: rng(start, end)},
		Elts:    elts,
		Context: ast.LoadContext,
	}, nil
}

// parseMatchSuite parses the indented case clauses of a match statement.
func (p *parser) parseMatchSuite() ([]*ast.MatchCase, error) {
	if !p.at(lexer.KindNewline) {
		return nil, p.expected(p.cur(), "an indented block of case clauses")
	}
	p.advance()
	if !p.at(lexer.KindIndent) {
		return nil, p.expected(p.cur(), "an indented block of case clauses")
	}
	p.advance()

	var cases []*ast.MatchCase
	for !p.at(lexer.KindDedent) && !p.atEnd() {
		if p.at(lexer.KindNewline) {
			p.advance()
			continue
		}
		if !p.atName("case") {
			p.fail(p.cur(), CodeUnexpectedToken,
				"expected a \"case\" clause, found %s", describe(p.cur()))
			p.synchronize()
			continue
		}

		before := p.pos
		c, err := p.parseCase()
		if err != nil {
			p.synchronize()
		} else {
			cases = append(cases, c)
		}
		if p.pos == before {
			p.advance()
		}
	}
	if p.at(lexer.KindDedent) {
		p.advance()
	}
	if len(cases) == 0 {
		return nil, p.fail(p.cur(), CodeUnexpectedToken,
			"a match statement requires at least one case clause")
	}
	return cases, nil
}

// parseCase parses one case clause.
func (p *parser) parseCase() (*ast.MatchCase, error) {
	start := p.advance() // case
	pattern, err := p.parsePatterns()
	if err != nil {
		return nil, err
	}
	var guard ast.Expr
	if p.atKeyword(lexer.KwIf) {
		p.advance()
		guard, err = p.parseNamedExpr()
		if err != nil {
			return nil, err
		}
	}
	if _, err := p.expectOp(":"); err != nil {
		return nil, err
	}
	body, err := p.parseSuite()
	if err != nil {
		return nil, err
	}
	return &ast.MatchCase{
		Base:    ast.Base{R: rng(start.Range.Start, bodyEnd(body, pattern.Span().End))},
		Pattern: pattern,
		Guard:   guard,
		Body:    body,
	}, nil
}

// parsePatterns parses one or more comma-separated patterns. A comma produces
// an open sequence pattern.
func (p *parser) parsePatterns() (ast.Pattern, error) {
	start := p.cur().Range.Start
	first, err := p.parseStarPatternOrPattern()
	if err != nil {
		return nil, err
	}
	if !p.atOp(",") {
		if _, starred := first.(*ast.MatchStar); starred {
			return nil, p.failRange(first.Span(), CodeInvalidPattern,
				"a star pattern is only allowed inside a sequence pattern")
		}
		return first, nil
	}

	patterns := []ast.Pattern{first}
	end := first.Span().End
	for p.atOp(",") {
		p.advance()
		if p.patternListTerminator() {
			break
		}
		next, err := p.parseStarPatternOrPattern()
		if err != nil {
			return nil, err
		}
		patterns = append(patterns, next)
		end = next.Span().End
	}
	if err := p.checkSequenceStars(patterns, rng(start, end)); err != nil {
		return nil, err
	}
	return &ast.MatchSequence{
		Base:     ast.Base{R: rng(start, end)},
		Patterns: patterns,
	}, nil
}

// patternListTerminator reports whether the current token ends an open pattern
// list.
func (p *parser) patternListTerminator() bool {
	if p.atKeyword(lexer.KwIf) {
		return true
	}
	tok := p.cur()
	if tok.Kind == lexer.KindOp {
		switch tok.Text {
		case ":", ")", "]", "}":
			return true
		}
	}
	return false
}

// parsePattern parses one pattern, including an optional as capture.
func (p *parser) parsePattern() (ast.Pattern, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()

	pattern, err := p.parseOrPattern()
	if err != nil {
		return nil, err
	}
	if !p.atKeyword(lexer.KwAs) {
		return pattern, nil
	}
	p.advance()
	name, end, err := p.captureName("as")
	if err != nil {
		return nil, err
	}
	return &ast.MatchAs{
		Base:    ast.Base{R: rng(pattern.Span().Start, end)},
		Pattern: pattern,
		Name:    name,
	}, nil
}

// parseOrPattern parses alternatives separated by '|'.
func (p *parser) parseOrPattern() (ast.Pattern, error) {
	first, err := p.parseClosedPattern()
	if err != nil {
		return nil, err
	}
	if !p.atOp("|") {
		return first, nil
	}
	alts := []ast.Pattern{first}
	for p.atOp("|") {
		p.advance()
		alt, err := p.parseClosedPattern()
		if err != nil {
			return nil, err
		}
		alts = append(alts, alt)
	}
	return &ast.MatchOr{
		Base:     ast.Base{R: rng(first.Span().Start, alts[len(alts)-1].Span().End)},
		Patterns: alts,
	}, nil
}

// parseClosedPattern parses one pattern without top-level '|' or 'as'.
func (p *parser) parseClosedPattern() (ast.Pattern, error) {
	tok := p.cur()
	switch tok.Kind {
	case lexer.KindName:
		switch tok.Keyword {
		case lexer.KwTrue, lexer.KwFalse:
			p.advance()
			return &ast.MatchSingleton{
				Base:  ast.Base{R: tok.Range},
				Kind:  ast.Bool,
				Value: tok.Keyword == lexer.KwTrue,
			}, nil
		case lexer.KwNone:
			p.advance()
			return &ast.MatchSingleton{Base: ast.Base{R: tok.Range}, Kind: ast.None}, nil
		}
		if tok.Keyword != "" {
			return nil, p.fail(tok, CodeInvalidPattern,
				"invalid pattern: unexpected %s", describe(tok))
		}
		if tok.Text == "_" {
			p.advance()
			return &ast.MatchAs{Base: ast.Base{R: tok.Range}}, nil
		}
		return p.parseNamePattern()

	case lexer.KindNumber:
		return p.parseLiteralPattern()
	case lexer.KindString:
		return p.parseLiteralPattern()

	case lexer.KindOp:
		switch tok.Text {
		case "+", "-":
			return p.parseLiteralPattern()
		case "(":
			return p.parseParenPattern()
		case "[":
			return p.parseSequencePattern()
		case "{":
			return p.parseMappingPattern()
		case "*":
			return nil, p.fail(tok, CodeInvalidPattern,
				"a star pattern is only allowed inside a sequence pattern")
		}
	}
	return nil, p.fail(tok, CodeInvalidPattern,
		"invalid pattern: unexpected %s", describe(tok))
}

// checkSequenceStars enforces the single-star rule for sequence patterns.
func (p *parser) checkSequenceStars(patterns []ast.Pattern, r source.Range) error {
	stars := 0
	for _, pattern := range patterns {
		if _, ok := pattern.(*ast.MatchStar); !ok {
			continue
		}
		stars++
		if stars > 1 {
			return p.failRange(pattern.Span(), CodeInvalidPattern,
				"multiple starred names in sequence pattern")
		}
	}
	return nil
}
