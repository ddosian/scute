package parser

import (
	"strings"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
)

// parseAtom parses a leaf expression or a bracketed display.
func (p *parser) parseAtom() (ast.Expr, error) {
	tok := p.cur()
	switch tok.Kind {
	case lexer.KindName:
		switch tok.Keyword {
		case lexer.KwTrue, lexer.KwFalse:
			p.advance()
			return &ast.Constant{
				Base: ast.Base{R: tok.Range},
				Kind: ast.Bool,
				Text: tok.Text,
			}, nil
		case lexer.KwNone:
			p.advance()
			return &ast.Constant{
				Base: ast.Base{R: tok.Range},
				Kind: ast.None,
				Text: tok.Text,
			}, nil
		}
		if tok.Keyword != "" {
			return nil, p.unexpected(tok)
		}
		p.advance()
		return &ast.Name{
			Base:    ast.Base{R: tok.Range},
			ID:      tok.Text,
			Context: ast.LoadContext,
		}, nil

	case lexer.KindNumber:
		p.advance()
		kind := numberKind(tok.Text)
		if kind == ast.Int && invalidLeadingZeros(tok.Text) {
			return nil, p.fail(tok, CodeInvalidLiteral,
				"leading zeros in decimal integer literals are not permitted; use an 0o prefix for octal integers")
		}
		return &ast.Constant{
			Base: ast.Base{R: tok.Range},
			Kind: kind,
			Text: tok.Text,
		}, nil

	case lexer.KindString, lexer.KindFStringStart:
		return p.parseStringAtom()

	case lexer.KindOp:
		switch tok.Text {
		case "(":
			return p.parseParenAtom()
		case "[":
			return p.parseListAtom()
		case "{":
			return p.parseDictSetAtom()
		case "...":
			p.advance()
			return &ast.Constant{
				Base: ast.Base{R: tok.Range},
				Kind: ast.Ellipsis,
				Text: tok.Text,
			}, nil
		}
	}
	return nil, p.unexpected(tok)
}

// numberKind classifies a numeric literal from its spelling. Values are
// decoded later; this only distinguishes int, float and complex constants.
func numberKind(text string) ast.ConstantKind {
	lower := strings.ToLower(text)
	if strings.HasSuffix(lower, "j") {
		return ast.Complex
	}
	if strings.HasPrefix(lower, "0x") || strings.HasPrefix(lower, "0o") || strings.HasPrefix(lower, "0b") {
		return ast.Int
	}
	if strings.ContainsAny(lower, ".e") {
		return ast.Float
	}
	return ast.Int
}

// invalidLeadingZeros reports whether text is a decimal integer literal with
// one or more leading zeros and a non-zero digit, which Python rejects. Values
// such as 0, 00 and 0_0 are allowed; base-prefixed literals allow leading zeros.
func invalidLeadingZeros(text string) bool {
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "0x") || strings.HasPrefix(lower, "0o") || strings.HasPrefix(lower, "0b") {
		return false
	}
	digits := strings.ReplaceAll(text, "_", "")
	if len(digits) < 2 || digits[0] != '0' {
		return false
	}
	for i := 1; i < len(digits); i++ {
		if digits[i] != '0' {
			return true
		}
	}
	return false
}

// parseParenAtom parses (), (expr), tuples and generator expressions.
func (p *parser) parseParenAtom() (ast.Expr, error) {
	start := p.advance() // (
	if p.atOp(")") {
		closeTok := p.advance()
		return &ast.Tuple{
			Base:    ast.Base{R: rng(start.Range.Start, closeTok.Range.End)},
			Elts:    nil,
			Context: ast.LoadContext,
		}, nil
	}

	if p.atKeyword(lexer.KwYield) {
		value, err := p.parseYield()
		if err != nil {
			return nil, err
		}
		closeTok, err := p.expectOp(")")
		if err != nil {
			return nil, err
		}
		setSpan(value, rng(start.Range.Start, closeTok.Range.End))
		return value, nil
	}

	first, err := p.parseStarNamedExpr()
	if err != nil {
		return nil, err
	}
	if p.comprehensionStart() {
		if _, starred := first.(*ast.Starred); starred {
			return nil, p.failRange(first.Span(), CodeUnexpectedToken,
				"iterable unpacking cannot be used in a generator expression")
		}
		gens, err := p.parseComprehension()
		if err != nil {
			return nil, err
		}
		closeTok, err := p.expectOp(")")
		if err != nil {
			return nil, err
		}
		return &ast.GeneratorExp{
			Base:       ast.Base{R: rng(start.Range.Start, closeTok.Range.End)},
			Elt:        first,
			Generators: gens,
		}, nil
	}
	if !p.atOp(",") {
		if _, err := p.expectOp(")"); err != nil {
			return nil, err
		}
		return first, nil
	}

	elts := []ast.Expr{first}
	for p.atOp(",") {
		p.advance()
		if p.atOp(")") {
			break
		}
		elt, err := p.parseStarNamedExpr()
		if err != nil {
			return nil, err
		}
		elts = append(elts, elt)
	}
	closeTok, err := p.expectOp(")")
	if err != nil {
		return nil, err
	}
	return &ast.Tuple{
		Base:    ast.Base{R: rng(start.Range.Start, closeTok.Range.End)},
		Elts:    elts,
		Context: ast.LoadContext,
	}, nil
}

// parseStarNamedExpr parses a starred expression or a named expression in a
// display or tuple.
func (p *parser) parseStarNamedExpr() (ast.Expr, error) {
	if !p.atOp("*") {
		return p.parseNamedExpr()
	}
	start := p.advance()
	value, err := p.parseBitOr()
	if err != nil {
		return nil, err
	}
	return &ast.Starred{
		Base:    ast.Base{R: rng(start.Range.Start, value.Span().End)},
		Value:   value,
		Context: ast.LoadContext,
	}, nil
}

// parseListAtom parses list displays and list comprehensions.
func (p *parser) parseListAtom() (ast.Expr, error) {
	start := p.advance() // [
	if p.atOp("]") {
		closeTok := p.advance()
		return &ast.List{
			Base:    ast.Base{R: rng(start.Range.Start, closeTok.Range.End)},
			Elts:    nil,
			Context: ast.LoadContext,
		}, nil
	}

	first, err := p.parseStarNamedExpr()
	if err != nil {
		return nil, err
	}
	if p.comprehensionStart() {
		if _, starred := first.(*ast.Starred); starred {
			return nil, p.failRange(first.Span(), CodeUnexpectedToken,
				"iterable unpacking cannot be used in a list comprehension")
		}
		gens, err := p.parseComprehension()
		if err != nil {
			return nil, err
		}
		closeTok, err := p.expectOp("]")
		if err != nil {
			return nil, err
		}
		return &ast.ListComp{
			Base:       ast.Base{R: rng(start.Range.Start, closeTok.Range.End)},
			Elt:        first,
			Generators: gens,
		}, nil
	}

	elts := []ast.Expr{first}
	for p.atOp(",") {
		p.advance()
		if p.atOp("]") {
			break
		}
		elt, err := p.parseStarNamedExpr()
		if err != nil {
			return nil, err
		}
		elts = append(elts, elt)
	}
	closeTok, err := p.expectOp("]")
	if err != nil {
		return nil, err
	}
	return &ast.List{
		Base:    ast.Base{R: rng(start.Range.Start, closeTok.Range.End)},
		Elts:    elts,
		Context: ast.LoadContext,
	}, nil
}

// parseDictSetAtom parses dictionary and set displays and comprehensions.
func (p *parser) parseDictSetAtom() (ast.Expr, error) {
	start := p.advance() // {
	if p.atOp("}") {
		closeTok := p.advance()
		return &ast.Dict{
			Base: ast.Base{R: rng(start.Range.Start, closeTok.Range.End)},
		}, nil
	}

	if p.atOp("**") {
		p.advance()
		value, err := p.parseTest()
		if err != nil {
			return nil, err
		}
		return p.parseDictAtom(start, []ast.Expr{nil}, []ast.Expr{value})
	}

	first, err := p.parseStarNamedExpr()
	if err != nil {
		return nil, err
	}
	if !p.atOp(":") {
		if p.comprehensionStart() {
			if _, starred := first.(*ast.Starred); starred {
				return nil, p.failRange(first.Span(), CodeUnexpectedToken,
					"iterable unpacking cannot be used in a set comprehension")
			}
			gens, err := p.parseComprehension()
			if err != nil {
				return nil, err
			}
			closeTok, err := p.expectOp("}")
			if err != nil {
				return nil, err
			}
			return &ast.SetComp{
				Base:       ast.Base{R: rng(start.Range.Start, closeTok.Range.End)},
				Elt:        first,
				Generators: gens,
			}, nil
		}

		elts := []ast.Expr{first}
		for p.atOp(",") {
			p.advance()
			if p.atOp("}") {
				break
			}
			elt, err := p.parseStarNamedExpr()
			if err != nil {
				return nil, err
			}
			elts = append(elts, elt)
		}
		closeTok, err := p.expectOp("}")
		if err != nil {
			return nil, err
		}
		return &ast.Set{
			Base: ast.Base{R: rng(start.Range.Start, closeTok.Range.End)},
			Elts: elts,
		}, nil
	}

	if _, starred := first.(*ast.Starred); starred {
		return nil, p.failRange(first.Span(), CodeInvalidTarget,
			"a starred expression cannot be a dictionary key")
	}
	if _, named := first.(*ast.NamedExpr); named && !p.isParenthesized(first) {
		return nil, p.failRange(first.Span(), CodeUnexpectedToken,
			"cannot use an unparenthesised named expression as a dictionary key")
	}
	p.advance() // ':'
	value, err := p.parseTest()
	if err != nil {
		return nil, err
	}
	if p.comprehensionStart() {
		gens, err := p.parseComprehension()
		if err != nil {
			return nil, err
		}
		closeTok, err := p.expectOp("}")
		if err != nil {
			return nil, err
		}
		return &ast.DictComp{
			Base:       ast.Base{R: rng(start.Range.Start, closeTok.Range.End)},
			Key:        first,
			Value:      value,
			Generators: gens,
		}, nil
	}
	return p.parseDictAtom(start, []ast.Expr{first}, []ast.Expr{value})
}

// parseDictAtom finishes a dictionary display after its first entry.
func (p *parser) parseDictAtom(start lexer.Token, keys, values []ast.Expr) (ast.Expr, error) {
	for p.atOp(",") {
		p.advance()
		if p.atOp("}") {
			break
		}
		if p.atOp("**") {
			p.advance()
			value, err := p.parseTest()
			if err != nil {
				return nil, err
			}
			keys = append(keys, nil)
			values = append(values, value)
			continue
		}
		key, err := p.parseTest()
		if err != nil {
			return nil, err
		}
		if _, err := p.expectOp(":"); err != nil {
			return nil, err
		}
		value, err := p.parseTest()
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
		values = append(values, value)
	}
	closeTok, err := p.expectOp("}")
	if err != nil {
		return nil, err
	}
	return &ast.Dict{
		Base:   ast.Base{R: rng(start.Range.Start, closeTok.Range.End)},
		Keys:   keys,
		Values: values,
	}, nil
}

// comprehensionStart reports whether a comprehension clause starts here.
func (p *parser) comprehensionStart() bool {
	if p.atKeyword(lexer.KwFor) {
		return true
	}
	return p.atKeyword(lexer.KwAsync) && p.peek(1).IsKeyword(lexer.KwFor)
}

// parseComprehension parses one or more for/if clauses.
func (p *parser) parseComprehension() ([]*ast.Comprehension, error) {
	var gens []*ast.Comprehension
	for p.comprehensionStart() {
		start := p.cur()
		async := false
		if p.atKeyword(lexer.KwAsync) {
			p.advance()
			async = true
		}
		if _, err := p.expectKeyword(lexer.KwFor); err != nil {
			return nil, err
		}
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
		iter, err := p.parseOrTest()
		if err != nil {
			return nil, err
		}
		end := iter.Span().End

		var ifs []ast.Expr
		for p.atKeyword(lexer.KwIf) {
			p.advance()
			cond, err := p.parseOrTest()
			if err != nil {
				return nil, err
			}
			ifs = append(ifs, cond)
			end = cond.Span().End
		}
		gens = append(gens, &ast.Comprehension{
			Base:   ast.Base{R: rng(start.Range.Start, end)},
			Target: target,
			Iter:   iter,
			Ifs:    ifs,
			Async:  async,
		})
	}
	return gens, nil
}

// parseStringAtom parses adjacent string and f-string literals. Adjacent plain
// literals merge into one Constant; any f-string produces a JoinedStr.
func (p *parser) parseStringAtom() (ast.Expr, error) {
	start := p.cur().Range.Start
	var parts []ast.Expr
	bytesSeen := false
	strSeen := false
	hasFString := false
	end := start

	for p.at(lexer.KindString) || p.at(lexer.KindFStringStart) {
		if p.at(lexer.KindString) {
			tok := p.advance()
			kind := ast.Str
			if tok.Str.Bytes {
				kind = ast.Bytes
				bytesSeen = true
			} else {
				strSeen = true
			}
			parts = append(parts, &ast.Constant{
				Base: ast.Base{R: tok.Range},
				Kind: kind,
				Text: tok.Text,
			})
			end = tok.Range.End
			continue
		}

		fstr, err := p.parseFString()
		if err != nil {
			return nil, err
		}
		hasFString = true
		strSeen = true
		end = fstr.Span().End
		if joined, ok := fstr.(*ast.JoinedStr); ok {
			parts = append(parts, joined.Values...)
		} else {
			parts = append(parts, fstr)
		}
	}

	if bytesSeen && strSeen {
		return nil, p.failRange(rng(start, end), CodeUnexpectedToken,
			"cannot mix bytes and nonbytes literals")
	}
	if len(parts) == 0 && !hasFString {
		return nil, p.unexpected(p.cur())
	}
	if hasFString {
		return &ast.JoinedStr{
			Base:   ast.Base{R: rng(start, end)},
			Values: parts,
		}, nil
	}
	if len(parts) == 1 {
		return parts[0], nil
	}

	allConstants := true
	for _, part := range parts {
		if _, ok := part.(*ast.Constant); !ok {
			allConstants = false
			break
		}
	}
	if allConstants {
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
	return &ast.JoinedStr{
		Base:   ast.Base{R: rng(start, end)},
		Values: parts,
	}, nil
}
