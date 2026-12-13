// Package ast defines Scute's Python 3.12 abstract syntax tree.
//
// Nodes are interface values backed by pointers to concrete structs. Every
// node embeds a [Base] carrying a [source.Range], a half-open byte range into
// the source file. Positions are derived from that range only when a
// diagnostic is rendered; the AST itself never stores line or column numbers
// (ADR-0002).
//
// The node set mirrors CPython 3.12, with two documented internal
// divergences:
//
//   - async is folded into a boolean field on [FunctionDef], [For] and [With]
//     instead of duplicating the node types. Code that needs to distinguish
//     the async form checks the flag.
//   - [Try] carries one Star flag for the whole statement instead of a
//     separate TryStar node. In CPython, exception-group handlers use
//     except* and may not be mixed with except within one statement.
//
// [Constant] nodes record both a [ConstantKind] and a value. Integer values
// are *big.Int; strings and bytes are string and []byte; booleans are bool;
// [None] and [Ellipsis] have no value. Literal decoding is deliberately not
// part of this package: until the literal decoder lands, Constant.Value is
// nil and Constant.Text holds the verbatim source spelling. Consumers must
// not parse Text as a substitute for Value.
//
// Traversal is a single pre-order [Walk] with pruning. There are no per-node
// Accept methods. [Print] is a stable, deterministic dump used for golden
// tests and debugging; changing its format requires updating those goldens.
//
// The package depends only on [github.com/ddosian/scute/internal/source]; it
// never imports the lexer, parser or diagnostics packages.
package ast
