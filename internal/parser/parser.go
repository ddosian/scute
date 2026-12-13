package parser

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// maxParseDepth bounds recursive-descent nesting. The lexer already rejects
// more than 200 nested brackets; this second limit protects the parser from
// pathological expression nesting built out of recursion without brackets.
const maxParseDepth = 200

// Result is the outcome of parsing one file.
type Result struct {
	// Module is the parsed module. It is non-nil even when diagnostics contain
	// errors; statements that failed to parse are omitted.
	Module *ast.Module
	// Diagnostics lists syntax and recovery problems in source order.
	Diagnostics []diagnostics.Diagnostic
}

// HasErrors reports whether the result contains at least one error diagnostic.
func (r Result) HasErrors() bool { return diagnostics.HasErrors(r.Diagnostics) }

// Parse builds the module for file from tokens. The token stream must end with
// [lexer.KindEndMarker]; comments and non-logical newlines are ignored here.
//
// Parse never panics on malformed input: each problem becomes a diagnostic and
// parsing recovers at the next logical line.
func Parse(file *source.File, tokens []lexer.Token) Result {
	sig := make([]lexer.Token, 0, len(tokens))
	for _, tok := range tokens {
		if tok.IsTrivia() {
			continue
		}
		sig = append(sig, tok)
	}
	if len(sig) == 0 || sig[len(sig)-1].Kind != lexer.KindEndMarker {
		sig = append(sig, lexer.Token{
			Kind:  lexer.KindEndMarker,
			Range: source.Range{Start: file.Len(), End: file.Len()},
		})
	}

	p := &parser{file: file, toks: sig, diags: diagnostics.NewBag(file.Name())}
	mod := p.parseModule()
	return Result{Module: mod, Diagnostics: p.diags.All()}
}

// parser holds the mutable state for one Parse call.
type parser struct {
	file  *source.File
	toks  []lexer.Token
	pos   int
	depth int
	diags *diagnostics.Bag
}

// cur returns the current token. Past the end of the stream it reports a
// synthetic end marker at end of file so callers never index out of range.
func (p *parser) cur() lexer.Token {
	if p.pos >= len(p.toks) {
		return lexer.Token{
			Kind:  lexer.KindEndMarker,
			Range: source.Range{Start: p.file.Len(), End: p.file.Len()},
		}
	}
	return p.toks[p.pos]
}

// peek returns the token n positions ahead, or the synthetic end marker.
func (p *parser) peek(n int) lexer.Token {
	i := p.pos + n
	if i >= len(p.toks) {
		return lexer.Token{
			Kind:  lexer.KindEndMarker,
			Range: source.Range{Start: p.file.Len(), End: p.file.Len()},
		}
	}
	return p.toks[i]
}

// advance consumes and returns the current token. It stops at the end marker.
func (p *parser) advance() lexer.Token {
	tok := p.cur()
	if tok.Kind != lexer.KindEndMarker {
		p.pos++
	}
	return tok
}

// atEnd reports whether the stream is exhausted.
func (p *parser) atEnd() bool { return p.cur().Kind == lexer.KindEndMarker }

// at reports whether the current token has kind k.
func (p *parser) at(k lexer.Kind) bool { return p.cur().Kind == k }

// atOp reports whether the current token is the operator text.
func (p *parser) atOp(text string) bool {
	tok := p.cur()
	return tok.Kind == lexer.KindOp && tok.Text == text
}

// atKeyword reports whether the current token is the hard keyword kw.
func (p *parser) atKeyword(kw lexer.Keyword) bool { return p.cur().IsKeyword(kw) }

// atName reports whether the current token is a name (keyword or not) equal to
// text. It is used for soft keywords.
func (p *parser) atName(text string) bool {
	tok := p.cur()
	return tok.Kind == lexer.KindName && tok.Text == text
}

// isIdentifier reports whether tok can be used as a Python identifier: a NAME
// token that is not a hard keyword. Soft keywords are identifiers outside
// their special contexts.
func isIdentifier(tok lexer.Token) bool {
	return tok.Kind == lexer.KindName && tok.Keyword == ""
}

// expectOp consumes the operator text or records an error.
func (p *parser) expectOp(text string) (lexer.Token, error) {
	if p.atOp(text) {
		return p.advance(), nil
	}
	return lexer.Token{}, p.expected(p.cur(), quoted(text))
}

// expectKeyword consumes the hard keyword kw or records an error.
func (p *parser) expectKeyword(kw lexer.Keyword) (lexer.Token, error) {
	if p.atKeyword(kw) {
		return p.advance(), nil
	}
	return lexer.Token{}, p.expected(p.cur(), quoted(string(kw)))
}

// expectIdentifier consumes a non-keyword name or records an error.
func (p *parser) expectIdentifier(what string) (lexer.Token, error) {
	if isIdentifier(p.cur()) {
		return p.advance(), nil
	}
	return lexer.Token{}, p.expected(p.cur(), what)
}

// quoted renders token text for a diagnostic message.
func quoted(text string) string { return "\"" + text + "\"" }

// enter increments the recursion depth and reports an error when the limit is
// reached. Every successful enter must be paired with leave.
func (p *parser) enter() error {
	p.depth++
	if p.depth > maxParseDepth {
		r := p.cur().Range
		p.depth--
		return p.failRange(r, CodeNesting, "expression nests too deeply (limit %d)", maxParseDepth)
	}
	return nil
}

// leave decrements the recursion depth.
func (p *parser) leave() { p.depth-- }

// rng builds a node range from two byte offsets.
func rng(start, end int) source.Range {
	if end < start {
		start, end = end, start
	}
	return source.Range{Start: start, End: end}
}

// endOf returns the end offset of a node, or fallback for a nil node.
func endOf(n ast.Node, fallback int) int {
	if n == nil {
		return fallback
	}
	return n.Span().End
}

// bodyEnd returns the end offset of the last statement, or fallback.
func bodyEnd(body []ast.Stmt, fallback int) int {
	if len(body) == 0 {
		return fallback
	}
	return body[len(body)-1].Span().End
}

// parseModule parses the file input up to ENDMARKER.
func (p *parser) parseModule() *ast.Module {
	mod := &ast.Module{Base: ast.Base{R: source.Range{Start: 0, End: p.file.Len()}}}
	for !p.atEnd() {
		if p.at(lexer.KindNewline) {
			p.advance()
			continue
		}
		if p.at(lexer.KindIndent) || p.at(lexer.KindDedent) {
			p.fail(p.cur(), CodeUnexpectedToken, "invalid syntax: unexpected %s", describe(p.cur()))
			p.advance()
			continue
		}

		before := p.pos
		stmts, err := p.parseStatement()
		if err != nil {
			p.synchronize()
		} else {
			mod.Body = append(mod.Body, stmts...)
		}
		if p.pos == before {
			p.advance()
		}
	}
	return mod
}

// parseStatement parses one logical statement, returning one statement or the
// several statements of a semicolon-separated line.
func (p *parser) parseStatement() ([]ast.Stmt, error) {
	tok := p.cur()

	if tok.Kind == lexer.KindOp && tok.Text == "@" {
		return p.parseDecorated()
	}
	if tok.Kind == lexer.KindName {
		switch tok.Keyword {
		case lexer.KwIf:
			return one(p.parseIf(tok))
		case lexer.KwWhile:
			return one(p.parseWhile(tok))
		case lexer.KwFor:
			return one(p.parseFor(tok, false))
		case lexer.KwTry:
			return one(p.parseTry(tok))
		case lexer.KwWith:
			return one(p.parseWith(tok, false))
		case lexer.KwDef:
			return one(p.parseFunctionDef(tok, false, nil))
		case lexer.KwClass:
			return one(p.parseClassDef(tok, nil))
		case lexer.KwAsync:
			return p.parseAsyncStatement(tok)
		}
		if tok.Keyword == "" {
			if tok.Text == "match" && p.isMatchStatementStart() {
				return one(p.parseMatch(tok))
			}
			if tok.Text == "type" && p.isTypeAliasStart() {
				return one(p.parseTypeAlias(tok))
			}
		}
		switch tok.Keyword {
		case "", lexer.KwPass, lexer.KwBreak, lexer.KwContinue, lexer.KwReturn,
			lexer.KwRaise, lexer.KwAssert, lexer.KwGlobal, lexer.KwNonlocal,
			lexer.KwImport, lexer.KwFrom, lexer.KwDel, lexer.KwYield,
			lexer.KwLambda, lexer.KwNot, lexer.KwAwait, lexer.KwTrue,
			lexer.KwFalse, lexer.KwNone:
			return p.parseSimpleStatementLine()
		default:
			return nil, p.unexpected(tok)
		}
	}
	return p.parseSimpleStatementLine()
}

// one adapts a single-statement parser to the statement-list result.
func one(stmt ast.Stmt, err error) ([]ast.Stmt, error) {
	if err != nil {
		return nil, err
	}
	return []ast.Stmt{stmt}, nil
}

// parseSuite parses an indented block or a one-line suite.
func (p *parser) parseSuite() ([]ast.Stmt, error) {
	if !p.at(lexer.KindNewline) {
		return p.parseSimpleStatementLine()
	}

	p.advance() // NEWLINE
	if !p.at(lexer.KindIndent) {
		return nil, p.expected(p.cur(), "an indented block")
	}
	p.advance() // INDENT

	var body []ast.Stmt
	for !p.at(lexer.KindDedent) && !p.atEnd() {
		if p.at(lexer.KindNewline) {
			p.advance()
			continue
		}
		if p.at(lexer.KindIndent) {
			p.fail(p.cur(), CodeUnexpectedToken, "invalid syntax: unexpected %s", describe(p.cur()))
			p.advance()
			continue
		}
		before := p.pos
		stmts, err := p.parseStatement()
		if err != nil {
			p.synchronize()
		} else {
			body = append(body, stmts...)
		}
		if p.pos == before {
			p.advance()
		}
	}
	if p.at(lexer.KindDedent) {
		p.advance()
	}
	return body, nil
}

// synchronize skips tokens after a syntax error. It stops at the end of the
// current logical line, at a DEDENT (so the enclosing suite can continue) or at
// end of file. A nested block that follows the error is skipped as a unit.
func (p *parser) synchronize() {
	for !p.atEnd() {
		switch p.cur().Kind {
		case lexer.KindNewline:
			p.advance()
			return
		case lexer.KindDedent:
			return
		case lexer.KindIndent:
			depth := 0
			for !p.atEnd() {
				switch p.cur().Kind {
				case lexer.KindIndent:
					depth++
				case lexer.KindDedent:
					depth--
					if depth == 0 {
						p.advance()
						return
					}
				}
				p.advance()
			}
			return
		}
		p.advance()
	}
}
