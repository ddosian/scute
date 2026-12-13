package parser

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
)

// parseIf parses an if statement and any elif/else clauses. The current token
// is "if" or "elif"; an elif is represented as a nested If in Else.
func (p *parser) parseIf(start lexer.Token) (ast.Stmt, error) {
	p.advance() // if / elif
	test, err := p.parseNamedExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectOp(":"); err != nil {
		return nil, err
	}
	body, err := p.parseSuite()
	if err != nil {
		return nil, err
	}

	var elseBody []ast.Stmt
	end := bodyEnd(body, test.Span().End)
	switch {
	case p.atKeyword(lexer.KwElif):
		nested, err := p.parseIf(p.cur())
		if err != nil {
			return nil, err
		}
		elseBody = []ast.Stmt{nested}
		end = nested.Span().End
	case p.atKeyword(lexer.KwElse):
		p.advance()
		if _, err := p.expectOp(":"); err != nil {
			return nil, err
		}
		elseBody, err = p.parseSuite()
		if err != nil {
			return nil, err
		}
		end = bodyEnd(elseBody, end)
	}

	return &ast.If{
		Base: ast.Base{R: rng(start.Range.Start, end)},
		Test: test,
		Body: body,
		Else: elseBody,
	}, nil
}

// parseWhile parses a while loop with an optional else clause.
func (p *parser) parseWhile(start lexer.Token) (ast.Stmt, error) {
	p.advance() // while
	test, err := p.parseNamedExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectOp(":"); err != nil {
		return nil, err
	}
	body, err := p.parseSuite()
	if err != nil {
		return nil, err
	}

	var elseBody []ast.Stmt
	end := bodyEnd(body, test.Span().End)
	if p.atKeyword(lexer.KwElse) {
		p.advance()
		if _, err := p.expectOp(":"); err != nil {
			return nil, err
		}
		elseBody, err = p.parseSuite()
		if err != nil {
			return nil, err
		}
		end = bodyEnd(elseBody, end)
	}
	return &ast.While{
		Base: ast.Base{R: rng(start.Range.Start, end)},
		Test: test,
		Body: body,
		Else: elseBody,
	}, nil
}

// parseFor parses a for loop with an optional else clause. When async is true
// the async keyword was already consumed and start points at it.
func (p *parser) parseFor(start lexer.Token, async bool) (ast.Stmt, error) {
	p.advance() // for
	target, err := p.parseStarTargets()
	if err != nil {
		return nil, err
	}
	if err := p.assignTarget(target); err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword(lexer.KwIn); err != nil {
		return nil, err
	}
	iter, err := p.parseExpressionListStar()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectOp(":"); err != nil {
		return nil, err
	}
	body, err := p.parseSuite()
	if err != nil {
		return nil, err
	}

	var elseBody []ast.Stmt
	end := bodyEnd(body, iter.Span().End)
	if p.atKeyword(lexer.KwElse) {
		p.advance()
		if _, err := p.expectOp(":"); err != nil {
			return nil, err
		}
		elseBody, err = p.parseSuite()
		if err != nil {
			return nil, err
		}
		end = bodyEnd(elseBody, end)
	}
	return &ast.For{
		Base:   ast.Base{R: rng(start.Range.Start, end)},
		Target: target,
		Iter:   iter,
		Body:   body,
		Else:   elseBody,
		Async:  async,
	}, nil
}

// parseWith parses a with statement. Parenthesised item lists are accepted when
// the closing parenthesis is followed by ':'.
func (p *parser) parseWith(start lexer.Token, async bool) (ast.Stmt, error) {
	p.advance() // with

	var items []*ast.WithItem
	if p.atOp("(") && p.parenthesizedItemsFollow() {
		p.advance() // (
		for !p.atOp(")") {
			item, err := p.parseWithItem()
			if err != nil {
				return nil, err
			}
			items = append(items, item)
			if p.atOp(",") {
				p.advance()
				continue
			}
			break
		}
		if _, err := p.expectOp(")"); err != nil {
			return nil, err
		}
	} else {
		for {
			item, err := p.parseWithItem()
			if err != nil {
				return nil, err
			}
			items = append(items, item)
			if !p.atOp(",") {
				break
			}
			p.advance()
		}
	}

	if _, err := p.expectOp(":"); err != nil {
		return nil, err
	}
	body, err := p.parseSuite()
	if err != nil {
		return nil, err
	}
	end := bodyEnd(body, items[len(items)-1].Span().End)
	return &ast.With{
		Base:  ast.Base{R: rng(start.Range.Start, end)},
		Items: items,
		Body:  body,
		Async: async,
	}, nil
}

// parseWithItem parses one context manager and its optional as target.
func (p *parser) parseWithItem() (*ast.WithItem, error) {
	context, err := p.parseTest()
	if err != nil {
		return nil, err
	}
	item := &ast.WithItem{
		Base:    ast.Base{R: context.Span()},
		Context: context,
	}
	if p.atKeyword(lexer.KwAs) {
		p.advance()
		target, err := p.parseStarTarget()
		if err != nil {
			return nil, err
		}
		if err := p.assignTarget(target); err != nil {
			return nil, err
		}
		item.OptionalVars = target
		item.Base.R = rng(context.Span().Start, target.Span().End)
	}
	return item, nil
}

// parenthesizedItemsFollow reports whether the '(' at the current position
// introduces a parenthesised with-item list, which requires the matching ')'
// to be followed by ':'.
func (p *parser) parenthesizedItemsFollow() bool {
	depth := 0
	for i := p.pos; i < len(p.toks); i++ {
		tok := p.toks[i]
		switch tok.Kind {
		case lexer.KindEndMarker, lexer.KindNewline:
			return false
		case lexer.KindOp:
			switch tok.Text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
				if depth == 0 {
					next := i + 1
					if next >= len(p.toks) {
						return false
					}
					return p.toks[next].Kind == lexer.KindOp && p.toks[next].Text == ":"
				}
			}
		}
	}
	return false
}

// parseTry parses try/except, except*, else and finally clauses.
func (p *parser) parseTry(start lexer.Token) (ast.Stmt, error) {
	p.advance() // try
	if _, err := p.expectOp(":"); err != nil {
		return nil, err
	}
	body, err := p.parseSuite()
	if err != nil {
		return nil, err
	}

	var handlers []*ast.ExceptHandler
	star := false
	sawStar := false
	sawPlain := false
	end := bodyEnd(body, start.Range.End)

	for p.atKeyword(lexer.KwExcept) {
		handler, isStar, err := p.parseExceptHandler()
		if err != nil {
			return nil, err
		}
		handlers = append(handlers, handler)
		if isStar {
			sawStar = true
			star = true
		} else {
			sawPlain = true
		}
		if sawStar && sawPlain {
			return nil, p.failRange(handler.Span(), CodeUnexpectedToken,
				"cannot mix except and except* handlers in one try statement")
		}
		end = handler.Span().End
	}

	var elseBody, finallyBody []ast.Stmt
	if p.atKeyword(lexer.KwElse) {
		if len(handlers) == 0 {
			return nil, p.fail(p.cur(), CodeUnexpectedToken,
				"a try statement with an else clause requires an except clause")
		}
		p.advance()
		if _, err := p.expectOp(":"); err != nil {
			return nil, err
		}
		elseBody, err = p.parseSuite()
		if err != nil {
			return nil, err
		}
		end = bodyEnd(elseBody, end)
	}
	if p.atKeyword(lexer.KwFinally) {
		p.advance()
		if _, err := p.expectOp(":"); err != nil {
			return nil, err
		}
		finallyBody, err = p.parseSuite()
		if err != nil {
			return nil, err
		}
		end = bodyEnd(finallyBody, end)
	}

	if len(handlers) == 0 && len(finallyBody) == 0 {
		return nil, p.fail(p.cur(), CodeUnexpectedToken,
			"a try statement requires an except or finally clause")
	}
	return &ast.Try{
		Base:     ast.Base{R: rng(start.Range.Start, end)},
		Body:     body,
		Handlers: handlers,
		Else:     elseBody,
		Finally:  finallyBody,
		Star:     star,
	}, nil
}

// parseExceptHandler parses one except or except* clause.
func (p *parser) parseExceptHandler() (*ast.ExceptHandler, bool, error) {
	start := p.advance() // except
	isStar := false
	if p.atOp("*") {
		p.advance()
		isStar = true
	}

	handler := &ast.ExceptHandler{Base: ast.Base{R: start.Range}}
	end := start.Range.End
	if !p.atOp(":") {
		typ, err := p.parseTest()
		if err != nil {
			return nil, false, err
		}
		handler.Type = typ
		end = typ.Span().End
		if p.atKeyword(lexer.KwAs) {
			p.advance()
			name, err := p.expectIdentifier("a name after 'as'")
			if err != nil {
				return nil, false, err
			}
			handler.Name = name.Text
			end = name.Range.End
		}
	} else if isStar {
		return nil, false, p.fail(p.cur(), CodeUnexpectedToken,
			"except* requires an exception type")
	}

	if _, err := p.expectOp(":"); err != nil {
		return nil, false, err
	}
	body, err := p.parseSuite()
	if err != nil {
		return nil, false, err
	}
	handler.Body = body
	handler.Base.R = rng(start.Range.Start, bodyEnd(body, end))
	return handler, isStar, nil
}

// parseDecorated parses decorators followed by a function or class definition.
func (p *parser) parseDecorated() ([]ast.Stmt, error) {
	start := p.cur()
	var decorators []ast.Expr
	for p.atOp("@") {
		p.advance()
		expr, err := p.parseNamedExpr()
		if err != nil {
			return nil, err
		}
		decorators = append(decorators, expr)
		if p.at(lexer.KindNewline) {
			p.advance()
			continue
		}
		if p.atEnd() {
			break
		}
		return nil, p.expected(p.cur(), "end of line after decorator")
	}

	if p.atKeyword(lexer.KwDef) {
		return one(p.parseFunctionDef(start, false, decorators))
	}
	if p.atKeyword(lexer.KwAsync) && p.peek(1).IsKeyword(lexer.KwDef) {
		p.advance() // async
		return one(p.parseFunctionDef(start, true, decorators))
	}
	if p.atKeyword(lexer.KwClass) {
		return one(p.parseClassDef(start, decorators))
	}
	return nil, p.fail(p.cur(), CodeUnexpectedToken,
		"expected a function or class definition after decorators, found %s", describe(p.cur()))
}

// parseFunctionDef parses a function definition. start is the first token of
// the definition (def, async or the first decorator).
func (p *parser) parseFunctionDef(start lexer.Token, async bool, decorators []ast.Expr) (ast.Stmt, error) {
	p.advance() // def
	nameTok, err := p.expectIdentifier("a function name")
	if err != nil {
		return nil, err
	}

	var typeParams []*ast.TypeParam
	if p.atOp("[") {
		typeParams, err = p.parseTypeParams()
		if err != nil {
			return nil, err
		}
	}

	if _, err := p.expectOp("("); err != nil {
		return nil, err
	}
	args, err := p.parseParameters(")", true)
	if err != nil {
		return nil, err
	}
	if _, err := p.expectOp(")"); err != nil {
		return nil, err
	}

	var returns ast.Expr
	if p.atOp("->") {
		p.advance()
		returns, err = p.parseTest()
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

	return &ast.FunctionDef{
		Base:       ast.Base{R: rng(start.Range.Start, bodyEnd(body, nameTok.Range.End))},
		Name:       nameTok.Text,
		TypeParams: typeParams,
		Args:       args,
		Returns:    returns,
		Body:       body,
		Decorators: decorators,
		Async:      async,
	}, nil
}

// parseClassDef parses a class definition. start is the first token of the
// definition (class or the first decorator).
func (p *parser) parseClassDef(start lexer.Token, decorators []ast.Expr) (ast.Stmt, error) {
	p.advance() // class
	nameTok, err := p.expectIdentifier("a class name")
	if err != nil {
		return nil, err
	}

	var typeParams []*ast.TypeParam
	if p.atOp("[") {
		typeParams, err = p.parseTypeParams()
		if err != nil {
			return nil, err
		}
	}

	var bases []ast.Expr
	var keywords []*ast.Keyword
	if p.atOp("(") {
		p.advance()
		bases, keywords, _, err = p.parseArgumentList(")")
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

	return &ast.ClassDef{
		Base:       ast.Base{R: rng(start.Range.Start, bodyEnd(body, nameTok.Range.End))},
		Name:       nameTok.Text,
		TypeParams: typeParams,
		Bases:      bases,
		Keywords:   keywords,
		Body:       body,
		Decorators: decorators,
	}, nil
}

// parseTypeAlias parses a PEP 695 type alias statement.
func (p *parser) parseTypeAlias(start lexer.Token) (ast.Stmt, error) {
	p.advance() // type
	nameTok, err := p.expectIdentifier("a type alias name")
	if err != nil {
		return nil, err
	}
	name := &ast.Name{
		Base:    ast.Base{R: nameTok.Range},
		ID:      nameTok.Text,
		Context: ast.StoreContext,
	}

	var typeParams []*ast.TypeParam
	if p.atOp("[") {
		typeParams, err = p.parseTypeParams()
		if err != nil {
			return nil, err
		}
	}
	if _, err := p.expectOp("="); err != nil {
		return nil, err
	}
	value, err := p.parseTest()
	if err != nil {
		return nil, err
	}
	return &ast.TypeAlias{
		Base:       ast.Base{R: rng(start.Range.Start, value.Span().End)},
		Name:       name,
		TypeParams: typeParams,
		Value:      value,
	}, nil
}

// isTypeAliasStart reports whether the current "type" token begins a PEP 695
// type alias rather than an expression using a name called type.
func (p *parser) isTypeAliasStart() bool {
	if !p.atName("type") || !isIdentifier(p.peek(1)) {
		return false
	}
	next := p.peek(2)
	if next.Kind != lexer.KindOp {
		return false
	}
	return next.Text == "=" || next.Text == "["
}

// isMatchStatementStart reports whether the current "match" token begins a
// match statement. It looks for a top-level ':' ending the header line.
func (p *parser) isMatchStatementStart() bool {
	if !p.atName("match") {
		return false
	}
	depth := 0
	for i := p.pos + 1; i < len(p.toks); i++ {
		tok := p.toks[i]
		switch tok.Kind {
		case lexer.KindEndMarker:
			return false
		case lexer.KindNewline:
			if depth == 0 {
				return false
			}
		case lexer.KindOp:
			switch tok.Text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				if depth > 0 {
					depth--
				}
			case ":":
				if depth == 0 && i+1 < len(p.toks) && p.toks[i+1].Kind == lexer.KindNewline {
					return true
				}
			}
		}
	}
	return false
}
