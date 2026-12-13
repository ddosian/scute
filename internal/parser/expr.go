package parser

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
)

// binaryEntry maps operator text to its AST operator at one precedence level.
type binaryEntry struct {
	text string
	op   ast.BinaryOp
}

// Binary precedence tables, one per grammar level.
var (
	bitOrOps   = []binaryEntry{{"|", ast.BitOr}}
	bitXorOps  = []binaryEntry{{"^", ast.BitXor}}
	bitAndOps  = []binaryEntry{{"&", ast.BitAnd}}
	shiftOps   = []binaryEntry{{"<<", ast.LShift}, {">>", ast.RShift}}
	arithOps   = []binaryEntry{{"+", ast.Add}, {"-", ast.Sub}}
	termOps    = []binaryEntry{{"*", ast.Mult}, {"@", ast.MatMult}, {"/", ast.Div}, {"%", ast.Mod}, {"//", ast.FloorDiv}}
	augmentOps = map[string]ast.BinaryOp{
		"+=": ast.Add, "-=": ast.Sub, "*=": ast.Mult, "@=": ast.MatMult,
		"/=": ast.Div, "%=": ast.Mod, "**=": ast.Pow, "<<=": ast.LShift,
		">>=": ast.RShift, "|=": ast.BitOr, "^=": ast.BitXor, "&=": ast.BitAnd,
		"//=": ast.FloorDiv,
	}
)

// augmentedOp reports whether tok is an augmented-assignment operator.
func augmentedOp(tok lexer.Token) (ast.BinaryOp, bool) {
	if tok.Kind != lexer.KindOp {
		return 0, false
	}
	op, ok := augmentOps[tok.Text]
	return op, ok
}

// parseNamedExpr parses test [':=' test], the grammar production used where
// unparenthesised assignment expressions are allowed.
func (p *parser) parseNamedExpr() (ast.Expr, error) {
	left, err := p.parseTest()
	if err != nil {
		return nil, err
	}
	if !p.atOp(":=") {
		return left, nil
	}
	op := p.advance()
	name, ok := left.(*ast.Name)
	if !ok {
		return nil, p.fail(op, CodeInvalidTarget,
			"cannot use %s as an assignment-expression target", targetDescription(left))
	}
	value, err := p.parseTest()
	if err != nil {
		return nil, err
	}
	name.Context = ast.StoreContext
	return &ast.NamedExpr{
		Base:   ast.Base{R: rng(left.Span().Start, value.Span().End)},
		Target: name,
		Value:  value,
	}, nil
}

// parseTest parses lambda, conditional expressions and everything below them.
func (p *parser) parseTest() (ast.Expr, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()

	if p.atKeyword(lexer.KwLambda) {
		return p.parseLambda()
	}

	body, err := p.parseOrTest()
	if err != nil {
		return nil, err
	}
	if !p.atKeyword(lexer.KwIf) {
		return body, nil
	}

	p.advance() // if
	test, err := p.parseOrTest()
	if err != nil {
		return nil, err
	}
	if _, err := p.expectKeyword(lexer.KwElse); err != nil {
		return nil, err
	}
	orelse, err := p.parseTest()
	if err != nil {
		return nil, err
	}
	return &ast.IfExp{
		Base:   ast.Base{R: rng(body.Span().Start, orelse.Span().End)},
		Test:   test,
		Body:   body,
		OrElse: orelse,
	}, nil
}

// parseLambda parses a lambda expression.
func (p *parser) parseLambda() (ast.Expr, error) {
	start := p.advance() // lambda
	args, err := p.parseParameters(":", false)
	if err != nil {
		return nil, err
	}
	if _, err := p.expectOp(":"); err != nil {
		return nil, err
	}
	body, err := p.parseTest()
	if err != nil {
		return nil, err
	}
	return &ast.Lambda{
		Base: ast.Base{R: rng(start.Range.Start, body.Span().End)},
		Args: args,
		Body: body,
	}, nil
}

// parseOrTest parses a short-circuiting or chain.
func (p *parser) parseOrTest() (ast.Expr, error) {
	first, err := p.parseAndTest()
	if err != nil {
		return nil, err
	}
	if !p.atKeyword(lexer.KwOr) {
		return first, nil
	}
	values := []ast.Expr{first}
	for p.atKeyword(lexer.KwOr) {
		p.advance()
		value, err := p.parseAndTest()
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return &ast.BoolOp{
		Base:   ast.Base{R: rng(first.Span().Start, values[len(values)-1].Span().End)},
		Op:     ast.Or,
		Values: values,
	}, nil
}

// parseAndTest parses a short-circuiting and chain.
func (p *parser) parseAndTest() (ast.Expr, error) {
	first, err := p.parseNotTest()
	if err != nil {
		return nil, err
	}
	if !p.atKeyword(lexer.KwAnd) {
		return first, nil
	}
	values := []ast.Expr{first}
	for p.atKeyword(lexer.KwAnd) {
		p.advance()
		value, err := p.parseNotTest()
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return &ast.BoolOp{
		Base:   ast.Base{R: rng(first.Span().Start, values[len(values)-1].Span().End)},
		Op:     ast.And,
		Values: values,
	}, nil
}

// parseNotTest parses not expressions, which bind less tightly than
// comparisons.
func (p *parser) parseNotTest() (ast.Expr, error) {
	if !p.atKeyword(lexer.KwNot) {
		return p.parseComparison()
	}
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()
	start := p.advance()
	if p.atKeyword(lexer.KwIn) {
		return nil, p.fail(start, CodeUnexpectedToken, "invalid syntax: 'not' cannot start an expression here")
	}
	operand, err := p.parseNotTest()
	if err != nil {
		return nil, err
	}
	return &ast.UnaryOp{
		Base:    ast.Base{R: rng(start.Range.Start, operand.Span().End)},
		Op:      ast.Not,
		Operand: operand,
	}, nil
}

// parseComparison parses comparisons, including chained comparisons.
func (p *parser) parseComparison() (ast.Expr, error) {
	left, err := p.parseBitOr()
	if err != nil {
		return nil, err
	}
	var ops []ast.CompareOp
	var comparators []ast.Expr
	for {
		op, n, ok := p.comparisonOperator()
		if !ok {
			break
		}
		for i := 0; i < n; i++ {
			p.advance()
		}
		right, err := p.parseBitOr()
		if err != nil {
			return nil, err
		}
		ops = append(ops, op)
		comparators = append(comparators, right)
	}
	if len(ops) == 0 {
		return left, nil
	}
	return &ast.Compare{
		Base:        ast.Base{R: rng(left.Span().Start, comparators[len(comparators)-1].Span().End)},
		Left:        left,
		Ops:         ops,
		Comparators: comparators,
	}, nil
}

// comparisonOperator reports the comparison operator at the current position
// and how many tokens it spans.
func (p *parser) comparisonOperator() (ast.CompareOp, int, bool) {
	tok := p.cur()
	if tok.Kind == lexer.KindOp {
		switch tok.Text {
		case "==":
			return ast.Eq, 1, true
		case "!=":
			return ast.NotEq, 1, true
		case "<":
			return ast.Lt, 1, true
		case "<=":
			return ast.LtE, 1, true
		case ">":
			return ast.Gt, 1, true
		case ">=":
			return ast.GtE, 1, true
		}
		return 0, 0, false
	}
	if tok.Kind != lexer.KindName {
		return 0, 0, false
	}
	switch tok.Keyword {
	case lexer.KwIn:
		return ast.In, 1, true
	case lexer.KwIs:
		if p.peek(1).IsKeyword(lexer.KwNot) {
			return ast.IsNot, 2, true
		}
		return ast.Is, 1, true
	case lexer.KwNot:
		if p.peek(1).IsKeyword(lexer.KwIn) {
			return ast.NotIn, 2, true
		}
	}
	return 0, 0, false
}

// parseBitOr parses bitwise-or expressions.
func (p *parser) parseBitOr() (ast.Expr, error) {
	return p.parseLeftAssoc(p.parseBitXor, bitOrOps)
}

// parseBitXor parses bitwise-xor expressions.
func (p *parser) parseBitXor() (ast.Expr, error) {
	return p.parseLeftAssoc(p.parseBitAnd, bitXorOps)
}

// parseBitAnd parses bitwise-and expressions.
func (p *parser) parseBitAnd() (ast.Expr, error) {
	return p.parseLeftAssoc(p.parseShift, bitAndOps)
}

// parseShift parses shift expressions.
func (p *parser) parseShift() (ast.Expr, error) {
	return p.parseLeftAssoc(p.parseArith, shiftOps)
}

// parseArith parses addition and subtraction.
func (p *parser) parseArith() (ast.Expr, error) {
	return p.parseLeftAssoc(p.parseTerm, arithOps)
}

// parseTerm parses multiplication, division, modulo, matrix multiplication and
// floor division.
func (p *parser) parseTerm() (ast.Expr, error) {
	return p.parseLeftAssoc(p.parseFactor, termOps)
}

// parseLeftAssoc parses one left-associative binary precedence level.
func (p *parser) parseLeftAssoc(next func() (ast.Expr, error), ops []binaryEntry) (ast.Expr, error) {
	left, err := next()
	if err != nil {
		return nil, err
	}
	for p.cur().Kind == lexer.KindOp {
		var found *binaryEntry
		for i := range ops {
			if ops[i].text == p.cur().Text {
				found = &ops[i]
				break
			}
		}
		if found == nil {
			break
		}
		p.advance()
		right, err := next()
		if err != nil {
			return nil, err
		}
		left = &ast.BinOp{
			Base:  ast.Base{R: rng(left.Span().Start, right.Span().End)},
			Left:  left,
			Op:    found.op,
			Right: right,
		}
	}
	return left, nil
}

// parseFactor parses unary +, - and ~, which bind tighter than multiplication
// but less tightly than power.
func (p *parser) parseFactor() (ast.Expr, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()

	tok := p.cur()
	if tok.Kind == lexer.KindOp {
		var op ast.UnaryOperator
		switch tok.Text {
		case "+":
			op = ast.UAdd
		case "-":
			op = ast.USub
		case "~":
			op = ast.Invert
		default:
			return p.parsePower()
		}
		p.advance()
		operand, err := p.parseFactor()
		if err != nil {
			return nil, err
		}
		return &ast.UnaryOp{
			Base:    ast.Base{R: rng(tok.Range.Start, operand.Span().End)},
			Op:      op,
			Operand: operand,
		}, nil
	}
	return p.parsePower()
}

// parsePower parses await primaries and right-associative exponentiation.
func (p *parser) parsePower() (ast.Expr, error) {
	left, err := p.parseAwaitPrimary()
	if err != nil {
		return nil, err
	}
	if !p.atOp("**") {
		return left, nil
	}
	p.advance()
	right, err := p.parseFactor()
	if err != nil {
		return nil, err
	}
	return &ast.BinOp{
		Base:  ast.Base{R: rng(left.Span().Start, right.Span().End)},
		Left:  left,
		Op:    ast.Pow,
		Right: right,
	}, nil
}

// parseAwaitPrimary parses await followed by a primary expression, or an
// ordinary primary expression.
func (p *parser) parseAwaitPrimary() (ast.Expr, error) {
	if !p.atKeyword(lexer.KwAwait) {
		return p.parsePrimary()
	}
	start := p.advance()
	value, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	return &ast.Await{
		Base:  ast.Base{R: rng(start.Range.Start, value.Span().End)},
		Value: value,
	}, nil
}
