// Package parser turns a Scute token stream into a Python 3.12 abstract syntax
// tree.
//
// The parser is a hand-written recursive-descent parser for statements and
// patterns, with precedence-climbing expression parsing. It consumes the token
// stream produced by [github.com/ddosian/scute/internal/lexer] and the
// [github.com/ddosian/scute/internal/source.File] used to render diagnostics.
//
// Parsing produces an [ast.Module] whose nodes carry byte ranges only
// (ADR-0002). The parser attaches expression contexts (Load, Store, Del) and
// validates assignment targets, patterns and decimal integer spellings, but it
// does not decode literal values or apply NFKC identifier normalisation:
// those are later stage work. [ast.Constant.Value] is nil for every literal;
// the verbatim spelling lives in [ast.Constant.Text], and names keep the
// token's raw spelling.
//
// Errors are diagnostics, not panics. Each syntax error records a primary
// diagnostic and the statement parser synchronises to the next logical line so
// that one malformed statement does not hide independent errors later in the
// file. The parser never loops without consuming a token.
package parser
