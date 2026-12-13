package parser

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/source"
)

// parseStarTargets parses one or more binding targets. A comma-separated list
// becomes a Tuple in Store context; a single target is returned unchanged.
func (p *parser) parseStarTargets() (ast.Expr, error) {
	start := p.cur().Range.Start
	first, err := p.parseStarTarget()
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
		if p.atTargetTerminator() {
			break
		}
		elt, err := p.parseStarTarget()
		if err != nil {
			return nil, err
		}
		elts = append(elts, elt)
		end = elt.Span().End
	}
	return &ast.Tuple{
		Base:    ast.Base{R: rng(start, end)},
		Elts:    elts,
		Context: ast.StoreContext,
	}, nil
}

// atTargetTerminator reports whether the current token ends a target list.
func (p *parser) atTargetTerminator() bool {
	if p.atKeyword(lexer.KwIn) {
		return true
	}
	tok := p.cur()
	switch tok.Kind {
	case lexer.KindNewline, lexer.KindEndMarker, lexer.KindDedent:
		return true
	case lexer.KindOp:
		switch tok.Text {
		case ":", ")", "]", "}", "=":
			return true
		}
	}
	return false
}

// parseStarTarget parses one target, which may be starred or a parenthesised
// or bracketed target list.
func (p *parser) parseStarTarget() (ast.Expr, error) {
	if p.atOp("*") {
		start := p.advance()
		value, err := p.parseStarTarget()
		if err != nil {
			return nil, err
		}
		if _, nested := value.(*ast.Starred); nested {
			return nil, p.failRange(value.Span(), CodeInvalidTarget,
				"a starred assignment target cannot contain another starred target")
		}
		return &ast.Starred{
			Base:    ast.Base{R: rng(start.Range.Start, value.Span().End)},
			Value:   value,
			Context: ast.StoreContext,
		}, nil
	}

	if p.atOp("(") {
		open := p.advance()
		if p.atOp(")") {
			closeTok := p.advance()
			return &ast.Tuple{
				Base:    ast.Base{R: rng(open.Range.Start, closeTok.Range.End)},
				Context: ast.StoreContext,
			}, nil
		}
		inner, err := p.parseStarTargets()
		if err != nil {
			return nil, err
		}
		closeTok, err := p.expectOp(")")
		if err != nil {
			return nil, err
		}
		if tuple, ok := inner.(*ast.Tuple); ok {
			tuple.Base.R = rng(open.Range.Start, closeTok.Range.End)
			return tuple, nil
		}
		return inner, nil
	}

	if p.atOp("[") {
		open := p.advance()
		var elts []ast.Expr
		for !p.atOp("]") {
			elt, err := p.parseStarTarget()
			if err != nil {
				return nil, err
			}
			elts = append(elts, elt)
			if !p.atOp(",") {
				break
			}
			p.advance()
		}
		closeTok, err := p.expectOp("]")
		if err != nil {
			return nil, err
		}
		return &ast.List{
			Base:    ast.Base{R: rng(open.Range.Start, closeTok.Range.End)},
			Elts:    elts,
			Context: ast.StoreContext,
		}, nil
	}

	return p.parsePrimary()
}

// assignTarget validates e as a binding target and sets Store contexts. A
// starred target is only valid inside a tuple or list target.
func (p *parser) assignTarget(e ast.Expr) error {
	switch n := e.(type) {
	case *ast.Name:
		n.Context = ast.StoreContext
		return nil
	case *ast.Attribute:
		n.Context = ast.StoreContext
		return nil
	case *ast.Subscript:
		n.Context = ast.StoreContext
		return nil
	case *ast.Starred:
		return p.failRange(n.Span(), CodeInvalidTarget,
			"starred assignment target must be in a list or tuple")
	case *ast.Tuple:
		n.Context = ast.StoreContext
		return p.assignSequence(n.Elts)
	case *ast.List:
		n.Context = ast.StoreContext
		return p.assignSequence(n.Elts)
	default:
		return p.failRange(e.Span(), CodeInvalidTarget,
			"cannot assign to %s", targetDescription(e))
	}
}

// assignElement validates one element of a tuple or list target.
func (p *parser) assignElement(e ast.Expr) error {
	star, ok := e.(*ast.Starred)
	if !ok {
		return p.assignTarget(e)
	}
	star.Context = ast.StoreContext
	return p.assignTarget(star.Value)
}

// assignSequence validates the elements of a tuple or list target and enforces
// the single-star rule.
func (p *parser) assignSequence(elts []ast.Expr) error {
	stars := 0
	for _, elt := range elts {
		if _, ok := elt.(*ast.Starred); ok {
			stars++
			if stars > 1 {
				return p.failRange(elt.Span(), CodeInvalidTarget,
					"multiple starred expressions in assignment")
			}
		}
		if err := p.assignElement(elt); err != nil {
			return err
		}
	}
	return nil
}

// checkAnnotationTarget validates an annotated-assignment target and sets its
// Store context.
func (p *parser) checkAnnotationTarget(e ast.Expr) error {
	switch n := e.(type) {
	case *ast.Name:
		n.Context = ast.StoreContext
		return nil
	case *ast.Attribute:
		n.Context = ast.StoreContext
		return nil
	case *ast.Subscript:
		n.Context = ast.StoreContext
		return nil
	default:
		return p.failRange(e.Span(), CodeInvalidTarget,
			"cannot annotate %s", targetDescription(e))
	}
}

// checkAugTarget validates an augmented-assignment target and sets its Store
// context.
func (p *parser) checkAugTarget(e ast.Expr) error {
	switch n := e.(type) {
	case *ast.Name:
		n.Context = ast.StoreContext
		return nil
	case *ast.Attribute:
		n.Context = ast.StoreContext
		return nil
	case *ast.Subscript:
		n.Context = ast.StoreContext
		return nil
	default:
		return p.failRange(e.Span(), CodeInvalidTarget,
			"cannot assign to %s in an augmented assignment", targetDescription(e))
	}
}

// delTarget validates a deletion target and sets Del contexts.
func (p *parser) delTarget(e ast.Expr) error {
	switch n := e.(type) {
	case *ast.Name:
		n.Context = ast.DelContext
		return nil
	case *ast.Attribute:
		n.Context = ast.DelContext
		return nil
	case *ast.Subscript:
		n.Context = ast.DelContext
		return nil
	case *ast.Tuple:
		n.Context = ast.DelContext
		for _, elt := range n.Elts {
			if err := p.delTarget(elt); err != nil {
				return err
			}
		}
		return nil
	case *ast.List:
		n.Context = ast.DelContext
		for _, elt := range n.Elts {
			if err := p.delTarget(elt); err != nil {
				return err
			}
		}
		return nil
	case *ast.Starred:
		return p.failRange(n.Span(), CodeInvalidTarget,
			"cannot delete a starred expression")
	default:
		return p.failRange(e.Span(), CodeInvalidTarget,
			"cannot delete %s", targetDescription(e))
	}
}

// flattenTargets turns an unparenthesised target list into its individual
// elements, matching CPython's Delete.targets shape.
func (p *parser) flattenTargets(target ast.Expr) []ast.Expr {
	tuple, ok := target.(*ast.Tuple)
	if !ok {
		return []ast.Expr{target}
	}
	if p.file.Text()[tuple.Span().Start] == '(' {
		return []ast.Expr{target}
	}
	return tuple.Elts
}

// isParenthesized reports whether the source immediately before n is an
// opening parenthesis. It distinguishes `(x := 1)` from an unparenthesised
// named expression in contexts where the grammar does not allow the latter.
func (p *parser) isParenthesized(n ast.Node) bool {
	text := p.file.Text()
	for i := n.Span().Start - 1; i >= 0; i-- {
		switch text[i] {
		case ' ', '\t', '\f':
			continue
		case '(':
			return true
		default:
			return false
		}
	}
	return false
}

// simpleNameTarget reports whether target is a bare name not wrapped in
// parentheses, matching CPython's AnnAssign.simple flag.
func simpleNameTarget(file *source.File, target ast.Expr) bool {
	if _, ok := target.(*ast.Name); !ok {
		return false
	}
	text := file.Text()
	for i := target.Span().Start - 1; i >= 0; i-- {
		switch text[i] {
		case ' ', '\t', '\f':
			continue
		case '(':
			return false
		default:
			return true
		}
	}
	return true
}

// targetDescription names an expression for an invalid-target diagnostic.
func targetDescription(e ast.Expr) string {
	switch e.(type) {
	case *ast.Constant:
		return "a literal"
	case *ast.Call:
		return "a function call"
	case *ast.BinOp, *ast.UnaryOp, *ast.BoolOp, *ast.Compare, *ast.IfExp:
		return "an expression"
	case *ast.JoinedStr, *ast.FormattedValue:
		return "an f-string"
	case *ast.ListComp, *ast.SetComp, *ast.DictComp, *ast.GeneratorExp:
		return "a comprehension"
	case *ast.Lambda:
		return "a lambda"
	case *ast.NamedExpr:
		return "a named expression"
	case *ast.Yield, *ast.YieldFrom:
		return "a yield expression"
	default:
		return "this expression"
	}
}
