package ast

import "github.com/ddosian/scute/internal/source"

// Module is the root of a parsed file. It is a Node but not a Stmt, matching
// CPython's separate module category.
type Module struct {
	Base
	Body        []Stmt
	TypeIgnores []source.Range
}

func (*Module) node() {}

// ExprStmt is an expression used as a statement.
type ExprStmt struct {
	Base
	Value Expr
}

func (*ExprStmt) node()     {}
func (*ExprStmt) stmtNode() {}

// Assign is targets = value, including chained and tuple-unpacking forms.
type Assign struct {
	Base
	Targets []Expr
	Value   Expr
}

func (*Assign) node()     {}
func (*Assign) stmtNode() {}

// AugAssign is target op= value.
type AugAssign struct {
	Base
	Target Expr
	Op     BinaryOp
	Value  Expr
}

func (*AugAssign) node()     {}
func (*AugAssign) stmtNode() {}

// AnnAssign is target: annotation or target: annotation = value.
//
// Simple reports whether the target is a bare name: CPython uses the same flag
// to distinguish `x: T = v` from `(x): T = v` and `x.y: T = v`.
type AnnAssign struct {
	Base
	Target     Expr
	Annotation Expr
	Value      Expr
	Simple     bool
}

func (*AnnAssign) node()     {}
func (*AnnAssign) stmtNode() {}

// Del is del targets.
type Del struct {
	Base
	Targets []Expr
}

func (*Del) node()     {}
func (*Del) stmtNode() {}

// Pass is the pass statement.
type Pass struct{ Base }

func (*Pass) node()     {}
func (*Pass) stmtNode() {}

// Break is the break statement.
type Break struct{ Base }

func (*Break) node()     {}
func (*Break) stmtNode() {}

// Continue is the continue statement.
type Continue struct{ Base }

func (*Continue) node()     {}
func (*Continue) stmtNode() {}

// Return is return or return value.
type Return struct {
	Base
	Value Expr
}

func (*Return) node()     {}
func (*Return) stmtNode() {}

// Raise is raise, raise exc, or raise exc from cause.
type Raise struct {
	Base
	Exc   Expr
	Cause Expr
}

func (*Raise) node()     {}
func (*Raise) stmtNode() {}

// Assert is assert test or assert test, msg.
type Assert struct {
	Base
	Test Expr
	Msg  Expr
}

func (*Assert) node()     {}
func (*Assert) stmtNode() {}

// Global is a global declaration.
type Global struct {
	Base
	Names []string
}

func (*Global) node()     {}
func (*Global) stmtNode() {}

// Nonlocal is a nonlocal declaration.
type Nonlocal struct {
	Base
	Names []string
}

func (*Nonlocal) node()     {}
func (*Nonlocal) stmtNode() {}

// Import is import names.
type Import struct {
	Base
	Names []*Alias
}

func (*Import) node()     {}
func (*Import) stmtNode() {}

// ImportFrom is from module import names. Level is the number of leading dots;
// Module is empty for a purely relative import such as `from . import x`.
type ImportFrom struct {
	Base
	Module string
	Names  []*Alias
	Level  int
}

func (*ImportFrom) node()     {}
func (*ImportFrom) stmtNode() {}

// If is if test: body else: orelse. elif chains are nested If nodes in orelse.
type If struct {
	Base
	Test Expr
	Body []Stmt
	Else []Stmt
}

func (*If) node()     {}
func (*If) stmtNode() {}

// While is while test: body else: orelse.
type While struct {
	Base
	Test Expr
	Body []Stmt
	Else []Stmt
}

func (*While) node()     {}
func (*While) stmtNode() {}

// For is for target in iter: body else: orelse. Async is true for async for.
type For struct {
	Base
	Target Expr
	Iter   Expr
	Body   []Stmt
	Else   []Stmt
	Async  bool
}

func (*For) node()     {}
func (*For) stmtNode() {}

// With is with items: body. Async is true for async with.
type With struct {
	Base
	Items []*WithItem
	Body  []Stmt
	Async bool
}

func (*With) node()     {}
func (*With) stmtNode() {}

// FunctionDef is a function definition. Async is true for async def.
//
// Decorators are the expressions between '@' and the newline, outermost first.
// TypeParams is the PEP 695 type-parameter list, nil when absent.
type FunctionDef struct {
	Base
	Name       string
	TypeParams []*TypeParam
	Args       *Arguments
	Returns    Expr
	Body       []Stmt
	Decorators []Expr
	Async      bool
}

func (*FunctionDef) node()     {}
func (*FunctionDef) stmtNode() {}

// ClassDef is a class definition.
type ClassDef struct {
	Base
	Name       string
	TypeParams []*TypeParam
	Bases      []Expr
	Keywords   []*Keyword
	Body       []Stmt
	Decorators []Expr
}

func (*ClassDef) node()     {}
func (*ClassDef) stmtNode() {}

// Try is try/except/else/finally.
//
// Star reports that the handlers use except* (CPython's TryStar). CPython puts
// the distinction on the statement by choosing a different node; Scute folds
// it into this flag because except and except* cannot be mixed.
type Try struct {
	Base
	Body     []Stmt
	Handlers []*ExceptHandler
	Else     []Stmt
	Finally  []Stmt
	Star     bool
}

func (*Try) node()     {}
func (*Try) stmtNode() {}

// Match is a match statement.
type Match struct {
	Base
	Subject Expr
	Cases   []*MatchCase
}

func (*Match) node()     {}
func (*Match) stmtNode() {}

// TypeAlias is a PEP 695 `type` statement. Name is the alias target, normally
// a Name expression.
type TypeAlias struct {
	Base
	Name       Expr
	TypeParams []*TypeParam
	Value      Expr
}

func (*TypeAlias) node()     {}
func (*TypeAlias) stmtNode() {}
