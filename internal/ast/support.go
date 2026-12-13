package ast

import "fmt"

// Arguments describes a function or lambda parameter list.
//
// PosOnlyArgs precedes the `/` marker, Args follows it, and KwOnlyArgs follows
// the bare `*` marker. VarArg is the *args parameter and KwArg is the **kwargs
// parameter, either of which may be nil. Defaults applies to the trailing
// positional parameters (PosOnlyArgs followed by Args); KwDefaults is parallel
// to KwOnlyArgs and may contain nil entries for parameters without a default.
type Arguments struct {
	Base
	PosOnlyArgs []*Arg
	Args        []*Arg
	VarArg      *Arg
	KwOnlyArgs  []*Arg
	KwDefaults  []Expr
	KwArg       *Arg
	Defaults    []Expr
}

func (*Arguments) node() {}

// Arg is one parameter: its name plus an optional annotation.
type Arg struct {
	Base
	Name       string
	Annotation Expr
}

func (*Arg) node() {}

// Comprehension is one `for target in iter if ifs...` clause.
type Comprehension struct {
	Base
	Target Expr
	Iter   Expr
	Ifs    []Expr
	Async  bool
}

func (*Comprehension) node() {}

// Keyword is one call keyword argument. An empty Arg field denotes a
// **kwargs expansion; otherwise Arg is the keyword name.
type Keyword struct {
	Base
	Arg   string
	Value Expr
}

func (*Keyword) node() {}

// Alias is one name in an import statement. AsName is empty when there is no
// `as` clause.
type Alias struct {
	Base
	Name   string
	AsName string
}

func (*Alias) node() {}

// ExceptHandler is one except or except* clause. Type is nil for a bare
// `except:`. Name is empty when the exception is not bound.
type ExceptHandler struct {
	Base
	Type Expr
	Name string
	Body []Stmt
}

func (*ExceptHandler) node() {}

// WithItem is one context manager in a with statement. OptionalVars is the
// `as` target and may be nil.
type WithItem struct {
	Base
	Context      Expr
	OptionalVars Expr
}

func (*WithItem) node() {}

// MatchCase is one case clause of a match statement.
type MatchCase struct {
	Base
	Pattern Pattern
	Guard   Expr
	Body    []Stmt
}

func (*MatchCase) node() {}

// TypeParamKind identifies the form of a PEP 695 type parameter.
type TypeParamKind uint8

// Type parameter kinds.
const (
	// TypeVar is a plain type variable.
	TypeVar TypeParamKind = iota
	// ParamSpec is a parameter specification variable.
	ParamSpec
	// TypeVarTuple is a type variable tuple.
	TypeVarTuple
)

var typeParamKindNames = [...]string{
	TypeVar:      "TypeVar",
	ParamSpec:    "ParamSpec",
	TypeVarTuple: "TypeVarTuple",
}

// String returns the type parameter kind's name.
func (k TypeParamKind) String() string {
	if int(k) < len(typeParamKindNames) {
		return typeParamKindNames[k]
	}
	return fmt.Sprintf("TypeParamKind(%d)", int(k))
}

// TypeParam is one PEP 695 type parameter. Bound is only meaningful for
// TypeVar; ParamSpec and TypeVarTuple have no bound.
type TypeParam struct {
	Base
	Kind  TypeParamKind
	Name  string
	Bound Expr
}

func (*TypeParam) node() {}
