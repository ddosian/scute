package parser

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
)

// parseParameters parses a function or lambda parameter list. The current
// token is the first parameter or the closing token. The closing token is not
// consumed. Annotations are accepted only when annotations is true (lambda
// parameters have none).
func (p *parser) parseParameters(closeText string, annotations bool) (*ast.Arguments, error) {
	args := &ast.Arguments{}
	start := p.cur().Range.Start

	var positional []*ast.Arg
	var defaults []ast.Expr
	seenDefault := false
	seenSlash := false
	starSeen := false
	bareStar := false
	seenKwArg := false
	end := start

	for !p.atOp(closeText) {
		if seenKwArg {
			return nil, p.fail(p.cur(), CodeParameter,
				"no parameters may follow a **kwargs parameter")
		}

		switch {
		case p.atOp("/"):
			if seenSlash {
				return nil, p.fail(p.cur(), CodeParameter, "duplicate '/' in parameter list")
			}
			if starSeen {
				return nil, p.fail(p.cur(), CodeParameter,
					"'/' must appear before '*' in a parameter list")
			}
			if len(positional) == 0 {
				return nil, p.fail(p.cur(), CodeParameter,
					"'/' must follow at least one positional-only parameter")
			}
			slash := p.advance()
			args.PosOnlyArgs = positional
			positional = nil
			seenSlash = true
			end = slash.Range.End

		case p.atOp("*"):
			if starSeen {
				return nil, p.fail(p.cur(), CodeParameter, "duplicate '*' in parameter list")
			}
			star := p.advance()
			starSeen = true
			end = star.Range.End
			if isIdentifier(p.cur()) {
				arg, err := p.parseParameter(annotations, true)
				if err != nil {
					return nil, err
				}
				args.VarArg = arg
				end = arg.Span().End
				if p.atOp("=") {
					return nil, p.fail(p.cur(), CodeParameter,
						"a *args parameter cannot have a default value")
				}
			} else {
				bareStar = true
			}

		case p.atOp("**"):
			double := p.advance()
			starSeen = true
			arg, err := p.parseParameter(annotations, false)
			if err != nil {
				return nil, err
			}
			args.KwArg = arg
			seenKwArg = true
			end = arg.Span().End
			_ = double
			if p.atOp("=") {
				return nil, p.fail(p.cur(), CodeParameter,
					"a **kwargs parameter cannot have a default value")
			}
			if p.atOp(",") {
				p.advance()
				if !p.atOp(closeText) {
					return nil, p.fail(p.cur(), CodeParameter,
						"no parameters may follow a **kwargs parameter")
				}
			}
			break

		default:
			arg, err := p.parseParameter(annotations, false)
			if err != nil {
				return nil, err
			}
			end = arg.Span().End

			if p.atOp("=") {
				p.advance()
				def, err := p.parseTest()
				if err != nil {
					return nil, err
				}
				end = def.Span().End
				if starSeen {
					args.KwOnlyArgs = append(args.KwOnlyArgs, arg)
					args.KwDefaults = append(args.KwDefaults, def)
				} else {
					positional = append(positional, arg)
					defaults = append(defaults, def)
					seenDefault = true
				}
			} else if starSeen {
				args.KwOnlyArgs = append(args.KwOnlyArgs, arg)
				args.KwDefaults = append(args.KwDefaults, nil)
			} else {
				if seenDefault {
					return nil, p.failRange(arg.Span(), CodeParameter,
						"non-default parameter follows default parameter")
				}
				positional = append(positional, arg)
			}
		}

		if p.atOp(",") {
			p.advance()
			end = p.toks[p.pos-1].Range.End
			continue
		}
		if p.atOp(closeText) {
			break
		}
		return nil, p.expected(p.cur(), "\",\" or "+quoted(closeText))
	}

	if bareStar && len(args.KwOnlyArgs) == 0 {
		return nil, p.fail(p.cur(), CodeParameter,
			"named parameters must follow a bare '*'")
	}

	args.Args = positional
	args.Defaults = defaults
	if end < start {
		end = start
	}
	args.Base.R = rng(start, end)
	return args, nil
}

// parseParameter parses one parameter name with an optional annotation. A
// var-positional parameter's annotation may be a starred expression
// (*args: *Ts), which PEP 646 added.
func (p *parser) parseParameter(annotations, starAnnotation bool) (*ast.Arg, error) {
	nameTok, err := p.expectIdentifier("a parameter name")
	if err != nil {
		return nil, err
	}
	arg := &ast.Arg{
		Base: ast.Base{R: nameTok.Range},
		Name: nameTok.Text,
	}
	if annotations && p.atOp(":") {
		p.advance()
		var annotation ast.Expr
		if starAnnotation && p.atOp("*") {
			annotation, err = p.parseStarExpr()
		} else {
			annotation, err = p.parseTest()
		}
		if err != nil {
			return nil, err
		}
		arg.Annotation = annotation
		arg.Base.R = rng(nameTok.Range.Start, annotation.Span().End)
	}
	return arg, nil
}

// parseTypeParams parses a PEP 695 type-parameter list.
func (p *parser) parseTypeParams() ([]*ast.TypeParam, error) {
	if _, err := p.expectOp("["); err != nil {
		return nil, err
	}
	var params []*ast.TypeParam
	for !p.atOp("]") {
		start := p.cur()
		var kind ast.TypeParamKind
		var name lexer.Token
		var err error

		switch {
		case p.atOp("*"):
			p.advance()
			kind = ast.TypeVarTuple
			name, err = p.expectIdentifier("a type variable tuple name")
		case p.atOp("**"):
			p.advance()
			kind = ast.ParamSpec
			name, err = p.expectIdentifier("a parameter specification name")
		default:
			kind = ast.TypeVar
			name, err = p.expectIdentifier("a type parameter name")
		}
		if err != nil {
			return nil, err
		}

		param := &ast.TypeParam{
			Base: ast.Base{R: rng(start.Range.Start, name.Range.End)},
			Kind: kind,
			Name: name.Text,
		}
		if p.atOp(":") {
			if kind != ast.TypeVar {
				return nil, p.fail(p.cur(), CodeParameter,
					"only a plain type variable can have a bound")
			}
			p.advance()
			bound, err := p.parseTest()
			if err != nil {
				return nil, err
			}
			param.Bound = bound
			param.Base.R = rng(start.Range.Start, bound.Span().End)
		}
		params = append(params, param)

		if p.atOp(",") {
			p.advance()
			continue
		}
		break
	}
	if len(params) == 0 {
		return nil, p.fail(p.cur(), CodeParameter,
			"a type parameter list cannot be empty")
	}
	if _, err := p.expectOp("]"); err != nil {
		return nil, err
	}
	return params, nil
}

// parseArgumentList parses call or class-definition arguments. The opening
// bracket has already been consumed; closeText is ")".
func (p *parser) parseArgumentList(closeText string) ([]ast.Expr, []*ast.Keyword, lexer.Token, error) {
	var args []ast.Expr
	var keywords []*ast.Keyword
	first := true
	seenKeyword := false
	seenDoubleStar := false
	sawGen := false

	for !p.atOp(closeText) {
		switch {
		case p.atOp("**"):
			start := p.advance()
			value, err := p.parseTest()
			if err != nil {
				return nil, nil, lexer.Token{}, err
			}
			keywords = append(keywords, &ast.Keyword{
				Base:  ast.Base{R: rng(start.Range.Start, value.Span().End)},
				Arg:   "",
				Value: value,
			})
			seenKeyword = true
			seenDoubleStar = true
			first = false

		case p.atOp("*"):
			if seenDoubleStar {
				return nil, nil, lexer.Token{}, p.fail(p.cur(), CodeUnexpectedToken,
					"iterable argument unpacking follows keyword argument unpacking")
			}
			start := p.advance()
			value, err := p.parseTest()
			if err != nil {
				return nil, nil, lexer.Token{}, err
			}
			args = append(args, &ast.Starred{
				Base:    ast.Base{R: rng(start.Range.Start, value.Span().End)},
				Value:   value,
				Context: ast.LoadContext,
			})
			first = false

		case isKeywordArgumentStart(p.cur(), p.peek(1)):
			nameTok := p.advance()
			p.advance() // '='
			value, err := p.parseTest()
			if err != nil {
				return nil, nil, lexer.Token{}, err
			}
			keywords = append(keywords, &ast.Keyword{
				Base:  ast.Base{R: rng(nameTok.Range.Start, value.Span().End)},
				Arg:   nameTok.Text,
				Value: value,
			})
			seenKeyword = true
			first = false

		default:
			if seenKeyword {
				return nil, nil, lexer.Token{}, p.fail(p.cur(), CodeUnexpectedToken,
					"positional argument follows keyword argument")
			}
			value, err := p.parseNamedExpr()
			if err != nil {
				return nil, nil, lexer.Token{}, err
			}
			if first && p.comprehensionStart() {
				if _, starred := value.(*ast.Starred); starred {
					return nil, nil, lexer.Token{}, p.failRange(value.Span(), CodeUnexpectedToken,
						"iterable unpacking cannot be used in a generator expression")
				}
				gens, err := p.parseComprehension()
				if err != nil {
					return nil, nil, lexer.Token{}, err
				}
				args = append(args, &ast.GeneratorExp{
					Base:       ast.Base{R: rng(value.Span().Start, gens[len(gens)-1].Span().End)},
					Elt:        value,
					Generators: gens,
				})
				sawGen = true
			} else {
				args = append(args, value)
			}
			first = false
		}

		if sawGen {
			if !p.atOp(closeText) {
				return nil, nil, lexer.Token{}, p.fail(p.cur(), CodeUnexpectedToken,
					"generator expression must be parenthesized")
			}
			break
		}
		if p.atOp(",") {
			p.advance()
			continue
		}
		break
	}

	closeTok, err := p.expectOp(closeText)
	if err != nil {
		return nil, nil, lexer.Token{}, err
	}
	return args, keywords, closeTok, nil
}

// isKeywordArgumentStart reports whether name followed by '=' begins a keyword
// argument. A hard keyword cannot be a keyword-argument name.
func isKeywordArgumentStart(name, next lexer.Token) bool {
	return isIdentifier(name) && next.Kind == lexer.KindOp && next.Text == "="
}
