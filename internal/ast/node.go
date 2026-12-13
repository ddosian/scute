package ast

import "github.com/ddosian/scute/internal/source"

// Base is embedded in every concrete node. It carries the node's byte range.
type Base struct {
	// R is the half-open source byte range covered by the node.
	R source.Range
}

// Span returns the node's source range.
func (b Base) Span() source.Range { return b.R }

// SetSpan sets the node's source range. Parsers use it while a node is being
// built; downstream stages must treat spans as read-only.
func (b *Base) SetSpan(r source.Range) { b.R = r }

// Node is implemented by every AST node. The unexported method keeps the
// interface closed: only types in this package can be nodes.
type Node interface {
	Span() source.Range
	node()
}

// Expr is implemented by expression nodes.
type Expr interface {
	Node
	exprNode()
}

// Stmt is implemented by statement nodes.
type Stmt interface {
	Node
	stmtNode()
}

// Pattern is implemented by structural-pattern nodes used by match
// statements.
type Pattern interface {
	Node
	patternNode()
}
