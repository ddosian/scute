package parser

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/source"
)

// parsePrimary parses an atom followed by attribute, call and subscript
// trailers.
func (p *parser) parsePrimary() (ast.Expr, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()

	expr, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	for {
		switch {
		case p.atOp("("):
			expr, err = p.parseCall(expr)
		case p.atOp("["):
			expr, err = p.parseSubscript(expr)
		case p.atOp("."):
			p.advance()
			name, nameErr := p.expectIdentifier("an attribute name after '.'")
			if nameErr != nil {
				return nil, nameErr
			}
			expr = &ast.Attribute{
				Base:    ast.Base{R: rng(expr.Span().Start, name.Range.End)},
				Value:   expr,
				Attr:    name.Text,
				Context: ast.LoadContext,
			}
		default:
			return expr, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// parseSubscript parses subscription and slicing.
func (p *parser) parseSubscript(value ast.Expr) (ast.Expr, error) {
	p.advance() // [
	var components []ast.Expr
	trailingComma := false
	for {
		var component ast.Expr
		var err error
		switch {
		case p.atOp(":"):
			component, err = p.parseSlice(nil)
		case p.atOp("*"):
			star := p.advance()
			operand, starErr := p.parseBitOr()
			if starErr != nil {
				return nil, starErr
			}
			component = &ast.Starred{
				Base:    ast.Base{R: rng(star.Range.Start, operand.Span().End)},
				Value:   operand,
				Context: ast.LoadContext,
			}
		default:
			component, err = p.parseNamedExpr()
			if err == nil && p.atOp(":") {
				if _, named := component.(*ast.NamedExpr); named && !p.isParenthesized(component) {
					return nil, p.fail(p.cur(), CodeUnexpectedToken,
						"cannot use an unparenthesised named expression as a slice bound")
				}
				component, err = p.parseSlice(component)
			}
		}
		if err != nil {
			return nil, err
		}
		components = append(components, component)
		if !p.atOp(",") {
			break
		}
		p.advance()
		trailingComma = true
		if p.atOp("]") {
			break
		}
	}
	closeTok, err := p.expectOp("]")
	if err != nil {
		return nil, err
	}

	var slice ast.Expr
	if len(components) == 1 && !trailingComma {
		slice = components[0]
	} else {
		slice = &ast.Tuple{
			Base:    ast.Base{R: rng(components[0].Span().Start, components[len(components)-1].Span().End)},
			Elts:    components,
			Context: ast.LoadContext,
		}
	}
	return &ast.Subscript{
		Base:    ast.Base{R: rng(value.Span().Start, closeTok.Range.End)},
		Value:   value,
		Slice:   slice,
		Context: ast.LoadContext,
	}, nil
}

// parseSlice parses a slice after an optional lower bound. The current token
// must be ':'.
func (p *parser) parseSlice(lower ast.Expr) (ast.Expr, error) {
	colon := p.advance()
	start := colon.Range.Start
	if lower != nil {
		start = lower.Span().Start
	}
	var upper, step ast.Expr
	var err error
	if !p.atOp(":") && !p.atOp(",") && !p.atOp("]") {
		upper, err = p.parseTest()
		if err != nil {
			return nil, err
		}
	}
	end := colon.Range.End
	if upper != nil {
		end = upper.Span().End
	}
	if p.atOp(":") {
		p.advance()
		if !p.atOp(",") && !p.atOp("]") {
			step, err = p.parseTest()
			if err != nil {
				return nil, err
			}
			end = step.Span().End
		} else {
			end = p.toks[p.pos-1].Range.End
		}
	}
	return &ast.Slice{
		Base:  ast.Base{R: rng(start, end)},
		Lower: lower,
		Upper: upper,
		Step:  step,
	}, nil
}

// parseCall parses a call trailer.
func (p *parser) parseCall(fn ast.Expr) (ast.Expr, error) {
	p.advance() // (
	args, keywords, closeTok, err := p.parseArgumentList(")")
	if err != nil {
		return nil, err
	}
	return &ast.Call{
		Base:     ast.Base{R: rng(fn.Span().Start, closeTok.Range.End)},
		Func:     fn,
		Args:     args,
		Keywords: keywords,
	}, nil
}

// parseExpressionListStar parses a comma-separated expression list whose
// elements may be starred. A single unparenthesised element is returned as
// itself; a comma produces a Tuple.
func (p *parser) parseExpressionListStar() (ast.Expr, error) {
	start := p.cur().Range.Start
	first, err := p.parseStarExpr()
	if err != nil {
		return nil, err
	}
	if !p.atOp(",") {
		if _, starred := first.(*ast.Starred); starred {
			return nil, p.failRange(first.Span(), CodeInvalidTarget,
				"cannot use a starred expression here; it must be part of a list or tuple")
		}
		return first, nil
	}
	elts := []ast.Expr{first}
	end := first.Span().End
	for p.atOp(",") {
		p.advance()
		if p.atTerminator() {
			break
		}
		elt, err := p.parseStarExpr()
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

// parseStarExpr parses one element of an expression list.
func (p *parser) parseStarExpr() (ast.Expr, error) {
	if !p.atOp("*") {
		return p.parseTest()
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

// parseExpressionList parses a comma-separated expression list without starred
// elements.
func (p *parser) parseExpressionList() (ast.Expr, error) {
	start := p.cur().Range.Start
	first, err := p.parseTest()
	if err != nil {
		return nil, err
	}
	if !p.atOp(",") {
		return first, nil
	}
	elts := []ast.Expr{first}
	end := first.Span().End
	for p.atOp(",") {
		p.advance()
		if p.atTerminator() {
			break
		}
		elt, err := p.parseTest()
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

// setSpan replaces a node's source range.
func setSpan(n ast.Node, r source.Range) {
	if setter, ok := n.(interface{ SetSpan(source.Range) }); ok {
		setter.SetSpan(r)
	}
}
