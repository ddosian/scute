package parser

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
)

// parseSimpleStatementLine parses simple statements separated by semicolons
// and consumes the terminating NEWLINE.
func (p *parser) parseSimpleStatementLine() ([]ast.Stmt, error) {
	var stmts []ast.Stmt
	for {
		stmt, err := p.parseSimpleStatement()
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, stmt)
		if !p.atOp(";") {
			break
		}
		p.advance()
		if p.at(lexer.KindNewline) || p.atEnd() {
			break
		}
	}

	if p.at(lexer.KindNewline) {
		p.advance()
		return stmts, nil
	}
	if p.atEnd() {
		return stmts, nil
	}
	return nil, p.unexpected(p.cur())
}

// parseSimpleStatement parses one simple statement without its terminator.
func (p *parser) parseSimpleStatement() (ast.Stmt, error) {
	tok := p.cur()
	if tok.Kind == lexer.KindName {
		switch tok.Keyword {
		case lexer.KwPass:
			p.advance()
			return &ast.Pass{Base: ast.Base{R: tok.Range}}, nil
		case lexer.KwBreak:
			p.advance()
			return &ast.Break{Base: ast.Base{R: tok.Range}}, nil
		case lexer.KwContinue:
			p.advance()
			return &ast.Continue{Base: ast.Base{R: tok.Range}}, nil
		case lexer.KwReturn:
			return p.parseReturn()
		case lexer.KwRaise:
			return p.parseRaise()
		case lexer.KwAssert:
			return p.parseAssert()
		case lexer.KwGlobal:
			return p.parseGlobal()
		case lexer.KwNonlocal:
			return p.parseNonlocal()
		case lexer.KwImport:
			return p.parseImport()
		case lexer.KwFrom:
			return p.parseImportFrom()
		case lexer.KwDel:
			return p.parseDel()
		}
	}
	return p.parseExprStatement()
}

// parseExprStatement parses an expression statement, assignment, augmented
// assignment or annotated assignment.
func (p *parser) parseExprStatement() (ast.Stmt, error) {
	start := p.cur()
	first, err := p.parseStatementExpr()
	if err != nil {
		return nil, err
	}

	if p.atOp(":") {
		return p.parseAnnAssign(start, first)
	}
	if op, ok := augmentedOp(p.cur()); ok {
		return p.parseAugAssign(start, first, op)
	}
	if p.atOp("=") {
		return p.parseAssign(start, first)
	}
	return &ast.ExprStmt{
		Base:  ast.Base{R: rng(start.Range.Start, first.Span().End)},
		Value: first,
	}, nil
}

// parseStatementExpr parses the leading expression of a simple statement.
// Unlike an ordinary expression list it may be a bare yield expression.
func (p *parser) parseStatementExpr() (ast.Expr, error) {
	if p.atKeyword(lexer.KwYield) {
		return p.parseYield()
	}
	return p.parseExpressionListStar()
}

// parseAssign parses chained assignment after the first target.
func (p *parser) parseAssign(start lexer.Token, first ast.Expr) (ast.Stmt, error) {
	targets := make([]ast.Expr, 0, 2)
	current := first
	for p.atOp("=") {
		p.advance()
		if err := p.assignTarget(current); err != nil {
			return nil, err
		}
		targets = append(targets, current)
		value, err := p.parseRHS()
		if err != nil {
			return nil, err
		}
		current = value
	}
	return &ast.Assign{
		Base:    ast.Base{R: rng(start.Range.Start, current.Span().End)},
		Targets: targets,
		Value:   current,
	}, nil
}

// parseAnnAssign parses an annotated assignment after its target.
func (p *parser) parseAnnAssign(start lexer.Token, target ast.Expr) (ast.Stmt, error) {
	p.advance() // ':'
	annotation, err := p.parseTest()
	if err != nil {
		return nil, err
	}
	if err := p.checkAnnotationTarget(target); err != nil {
		return nil, err
	}

	var value ast.Expr
	end := annotation.Span().End
	if p.atOp("=") {
		p.advance()
		value, err = p.parseRHS()
		if err != nil {
			return nil, err
		}
		end = value.Span().End
	}
	return &ast.AnnAssign{
		Base:       ast.Base{R: rng(start.Range.Start, end)},
		Target:     target,
		Annotation: annotation,
		Value:      value,
		Simple:     simpleNameTarget(p.file, target),
	}, nil
}

// parseAugAssign parses an augmented assignment after its operator.
func (p *parser) parseAugAssign(start lexer.Token, target ast.Expr, op ast.BinaryOp) (ast.Stmt, error) {
	p.advance() // operator
	if err := p.checkAugTarget(target); err != nil {
		return nil, err
	}
	value, err := p.parseRHSNoStar()
	if err != nil {
		return nil, err
	}
	return &ast.AugAssign{
		Base:   ast.Base{R: rng(start.Range.Start, value.Span().End)},
		Target: target,
		Op:     op,
		Value:  value,
	}, nil
}

// parseRHS parses the right-hand side of an assignment. It may be a yield
// expression or a starred expression list.
func (p *parser) parseRHS() (ast.Expr, error) {
	if p.atKeyword(lexer.KwYield) {
		return p.parseYield()
	}
	return p.parseExpressionListStar()
}

// parseRHSNoStar parses a right-hand side that does not allow starred
// elements, as required by augmented assignment.
func (p *parser) parseRHSNoStar() (ast.Expr, error) {
	if p.atKeyword(lexer.KwYield) {
		return p.parseYield()
	}
	return p.parseExpressionList()
}

// parseYield parses yield, yield value and yield from value.
func (p *parser) parseYield() (ast.Expr, error) {
	start := p.advance() // yield
	if p.cur().IsKeyword(lexer.KwFrom) {
		p.advance()
		value, err := p.parseTest()
		if err != nil {
			return nil, err
		}
		return &ast.YieldFrom{
			Base:  ast.Base{R: rng(start.Range.Start, value.Span().End)},
			Value: value,
		}, nil
	}
	if p.atTerminator() {
		return &ast.Yield{Base: ast.Base{R: start.Range}}, nil
	}
	value, err := p.parseExpressionListStar()
	if err != nil {
		return nil, err
	}
	return &ast.Yield{
		Base:  ast.Base{R: rng(start.Range.Start, value.Span().End)},
		Value: value,
	}, nil
}

// atTerminator reports whether the current token ends a statement, expression
// list or bracketed construct.
func (p *parser) atTerminator() bool {
	tok := p.cur()
	switch tok.Kind {
	case lexer.KindNewline, lexer.KindEndMarker, lexer.KindDedent:
		return true
	case lexer.KindOp:
		switch tok.Text {
		case ";", ")", "]", "}", ",", ":", "=":
			return true
		}
	}
	return false
}

// parseReturn parses return and return value.
func (p *parser) parseReturn() (ast.Stmt, error) {
	start := p.advance()
	var value ast.Expr
	var err error
	if !p.atTerminator() {
		value, err = p.parseExpressionListStar()
		if err != nil {
			return nil, err
		}
	}
	return &ast.Return{
		Base:  ast.Base{R: rng(start.Range.Start, endOf(value, start.Range.End))},
		Value: value,
	}, nil
}

// parseRaise parses raise, raise exc and raise exc from cause.
func (p *parser) parseRaise() (ast.Stmt, error) {
	start := p.advance()
	var exc, cause ast.Expr
	var err error
	end := start.Range.End
	if !p.atTerminator() {
		exc, err = p.parseTest()
		if err != nil {
			return nil, err
		}
		end = exc.Span().End
	}
	if p.atKeyword(lexer.KwFrom) {
		p.advance()
		cause, err = p.parseTest()
		if err != nil {
			return nil, err
		}
		end = cause.Span().End
	}
	return &ast.Raise{
		Base:  ast.Base{R: rng(start.Range.Start, end)},
		Exc:   exc,
		Cause: cause,
	}, nil
}

// parseAssert parses assert test and assert test, message.
func (p *parser) parseAssert() (ast.Stmt, error) {
	start := p.advance()
	test, err := p.parseTest()
	if err != nil {
		return nil, err
	}
	end := test.Span().End
	var msg ast.Expr
	if p.atOp(",") {
		p.advance()
		msg, err = p.parseTest()
		if err != nil {
			return nil, err
		}
		end = msg.Span().End
	}
	return &ast.Assert{
		Base: ast.Base{R: rng(start.Range.Start, end)},
		Test: test,
		Msg:  msg,
	}, nil
}

// parseGlobal parses a global declaration.
func (p *parser) parseGlobal() (ast.Stmt, error) {
	start := p.advance()
	names, end, err := p.parseNameList()
	if err != nil {
		return nil, err
	}
	return &ast.Global{
		Base:  ast.Base{R: rng(start.Range.Start, end)},
		Names: names,
	}, nil
}

// parseNonlocal parses a nonlocal declaration.
func (p *parser) parseNonlocal() (ast.Stmt, error) {
	start := p.advance()
	names, end, err := p.parseNameList()
	if err != nil {
		return nil, err
	}
	return &ast.Nonlocal{
		Base:  ast.Base{R: rng(start.Range.Start, end)},
		Names: names,
	}, nil
}

// parseNameList parses one or more identifiers separated by commas.
func (p *parser) parseNameList() ([]string, int, error) {
	var names []string
	end := p.cur().Range.Start
	for {
		tok, err := p.expectIdentifier("a name")
		if err != nil {
			return nil, 0, err
		}
		names = append(names, tok.Text)
		end = tok.Range.End
		if !p.atOp(",") {
			break
		}
		p.advance()
	}
	return names, end, nil
}

// parseDel parses a del statement and validates its targets.
func (p *parser) parseDel() (ast.Stmt, error) {
	start := p.advance()
	target, err := p.parseStarTargets()
	if err != nil {
		return nil, err
	}
	if err := p.delTarget(target); err != nil {
		return nil, err
	}
	return &ast.Del{
		Base:    ast.Base{R: rng(start.Range.Start, target.Span().End)},
		Targets: p.flattenTargets(target),
	}, nil
}

// parseImport parses import a, b as c.
func (p *parser) parseImport() (ast.Stmt, error) {
	start := p.advance()
	var names []*ast.Alias
	end := start.Range.End
	for {
		alias, err := p.parseAlias(true)
		if err != nil {
			return nil, err
		}
		names = append(names, alias)
		end = alias.Span().End
		if !p.atOp(",") {
			break
		}
		p.advance()
	}
	return &ast.Import{
		Base:  ast.Base{R: rng(start.Range.Start, end)},
		Names: names,
	}, nil
}

// parseAlias parses a dotted module name with an optional as clause. Dotted
// names are only accepted when dotted is true.
func (p *parser) parseAlias(dotted bool) (*ast.Alias, error) {
	start := p.cur()
	name, err := p.expectIdentifier("a name")
	if err != nil {
		return nil, err
	}
	full := name.Text
	end := name.Range.End
	if dotted {
		for p.atOp(".") {
			p.advance()
			part, err := p.expectIdentifier("a name after '.'")
			if err != nil {
				return nil, err
			}
			full += "." + part.Text
			end = part.Range.End
		}
	}
	asName := ""
	if p.atKeyword(lexer.KwAs) {
		p.advance()
		alias, err := p.expectIdentifier("a name after 'as'")
		if err != nil {
			return nil, err
		}
		asName = alias.Text
		end = alias.Range.End
	}
	return &ast.Alias{
		Base:   ast.Base{R: rng(start.Range.Start, end)},
		Name:   full,
		AsName: asName,
	}, nil
}

// parseImportFrom parses from ... import ...
func (p *parser) parseImportFrom() (ast.Stmt, error) {
	start := p.advance() // from

	level := 0
	for p.atOp(".") || p.atOp("...") {
		tok := p.advance()
		if tok.Text == "..." {
			level += 3
		} else {
			level++
		}
	}

	module := ""
	end := start.Range.End
	if !p.atKeyword(lexer.KwImport) {
		name, err := p.expectIdentifier("a module name")
		if err != nil {
			return nil, err
		}
		module = name.Text
		end = name.Range.End
		for p.atOp(".") {
			p.advance()
			part, err := p.expectIdentifier("a name after '.'")
			if err != nil {
				return nil, err
			}
			module += "." + part.Text
			end = part.Range.End
		}
	}
	if _, err := p.expectKeyword(lexer.KwImport); err != nil {
		return nil, err
	}

	var names []*ast.Alias
	if p.atOp("*") {
		star := p.advance()
		names = append(names, &ast.Alias{Base: ast.Base{R: star.Range}, Name: "*"})
		end = star.Range.End
	} else if p.atOp("(") {
		p.advance()
		for !p.atOp(")") {
			alias, err := p.parseAlias(false)
			if err != nil {
				return nil, err
			}
			names = append(names, alias)
			end = alias.Span().End
			if p.atOp(",") {
				p.advance()
				continue
			}
			break
		}
		if len(names) == 0 {
			return nil, p.fail(p.cur(), CodeUnexpectedToken,
				"expected at least one name in the import list")
		}
		closeTok, err := p.expectOp(")")
		if err != nil {
			return nil, err
		}
		end = closeTok.Range.End
	} else {
		for {
			alias, err := p.parseAlias(false)
			if err != nil {
				return nil, err
			}
			names = append(names, alias)
			end = alias.Span().End
			if !p.atOp(",") {
				break
			}
			p.advance()
		}
	}
	return &ast.ImportFrom{
		Base:   ast.Base{R: rng(start.Range.Start, end)},
		Module: module,
		Names:  names,
		Level:  level,
	}, nil
}

// parseAsyncStatement parses async def, async for and async with.
func (p *parser) parseAsyncStatement(asyncTok lexer.Token) ([]ast.Stmt, error) {
	p.advance() // async
	switch {
	case p.atKeyword(lexer.KwDef):
		return one(p.parseFunctionDef(asyncTok, true, nil))
	case p.atKeyword(lexer.KwFor):
		return one(p.parseFor(asyncTok, true))
	case p.atKeyword(lexer.KwWith):
		return one(p.parseWith(asyncTok, true))
	default:
		return nil, p.fail(p.cur(), CodeUnexpectedToken,
			"expected \"def\", \"for\" or \"with\" after \"async\", found %s", describe(p.cur()))
	}
}
