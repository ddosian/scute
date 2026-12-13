package ast

// Name is a variable reference: id in CPython's AST.
type Name struct {
	Base
	ID      string
	Context ExprContext
}

func (*Name) node()     {}
func (*Name) exprNode() {}

// Constant is a literal. Kind names the Python type; Value holds the decoded
// value once literal decoding exists. Value is nil for None and Ellipsis, and
// also nil for every kind until the decoder lands. Text is the verbatim source
// spelling for ordinary literals; for a literal chunk inside an f-string it is
// the chunk text as the lexer reports it (doubled braces collapsed). Text is
// not a substitute for a decoded Value.
type Constant struct {
	Base
	Kind  ConstantKind
	Value any
	Text  string
}

func (*Constant) node()     {}
func (*Constant) exprNode() {}

// Attribute is value.attr.
type Attribute struct {
	Base
	Value   Expr
	Attr    string
	Context ExprContext
}

func (*Attribute) node()     {}
func (*Attribute) exprNode() {}

// Subscript is value[slice].
type Subscript struct {
	Base
	Value   Expr
	Slice   Expr
	Context ExprContext
}

func (*Subscript) node()     {}
func (*Subscript) exprNode() {}

// Slice is a slice expression inside a subscript, e.g. lower:upper:step. Any
// component may be nil.
type Slice struct {
	Base
	Lower Expr
	Upper Expr
	Step  Expr
}

func (*Slice) node()     {}
func (*Slice) exprNode() {}

// Call is func(args..., **keywords).
//
// Starred arguments appear in Args. A Keyword with an empty Arg field is a
// **kwargs expansion; otherwise Arg is the keyword name.
type Call struct {
	Base
	Func     Expr
	Args     []Expr
	Keywords []*Keyword
}

func (*Call) node()     {}
func (*Call) exprNode() {}

// BinOp is left op right.
type BinOp struct {
	Base
	Left  Expr
	Op    BinaryOp
	Right Expr
}

func (*BinOp) node()     {}
func (*BinOp) exprNode() {}

// UnaryOp is op operand.
type UnaryOp struct {
	Base
	Op      UnaryOperator
	Operand Expr
}

func (*UnaryOp) node()     {}
func (*UnaryOp) exprNode() {}

// BoolOp is a short-circuiting chain of values with one operator.
type BoolOp struct {
	Base
	Op     BoolOperator
	Values []Expr
}

func (*BoolOp) node()     {}
func (*BoolOp) exprNode() {}

// Compare is a possibly chained comparison: left ops[0] comparators[0] ops[1]
// comparators[1] .... Ops and Comparators have the same length.
type Compare struct {
	Base
	Left        Expr
	Ops         []CompareOp
	Comparators []Expr
}

func (*Compare) node()     {}
func (*Compare) exprNode() {}

// IfExp is body if test else orelse.
type IfExp struct {
	Base
	Test   Expr
	Body   Expr
	OrElse Expr
}

func (*IfExp) node()     {}
func (*IfExp) exprNode() {}

// Lambda is a lambda expression.
type Lambda struct {
	Base
	Args *Arguments
	Body Expr
}

func (*Lambda) node()     {}
func (*Lambda) exprNode() {}

// List is a list display. Context is Store or Del when it is an assignment
// target.
type List struct {
	Base
	Elts    []Expr
	Context ExprContext
}

func (*List) node()     {}
func (*List) exprNode() {}

// Tuple is a tuple display. Context is Store or Del when it is an assignment
// target.
type Tuple struct {
	Base
	Elts    []Expr
	Context ExprContext
}

func (*Tuple) node()     {}
func (*Tuple) exprNode() {}

// Set is a set display.
type Set struct {
	Base
	Elts []Expr
}

func (*Set) node()     {}
func (*Set) exprNode() {}

// Dict is a dictionary display. Keys and Values are parallel: Keys[i] maps to
// Values[i]. A nil key represents a **mapping expansion, with the mapping
// expression in Values[i].
type Dict struct {
	Base
	Keys   []Expr
	Values []Expr
}

func (*Dict) node()     {}
func (*Dict) exprNode() {}

// ListComp is a list comprehension.
type ListComp struct {
	Base
	Elt        Expr
	Generators []*Comprehension
}

func (*ListComp) node()     {}
func (*ListComp) exprNode() {}

// SetComp is a set comprehension.
type SetComp struct {
	Base
	Elt        Expr
	Generators []*Comprehension
}

func (*SetComp) node()     {}
func (*SetComp) exprNode() {}

// DictComp is a dictionary comprehension.
type DictComp struct {
	Base
	Key        Expr
	Value      Expr
	Generators []*Comprehension
}

func (*DictComp) node()     {}
func (*DictComp) exprNode() {}

// GeneratorExp is a generator expression.
type GeneratorExp struct {
	Base
	Elt        Expr
	Generators []*Comprehension
}

func (*GeneratorExp) node()     {}
func (*GeneratorExp) exprNode() {}

// Starred is *value in a display, call or assignment target.
type Starred struct {
	Base
	Value   Expr
	Context ExprContext
}

func (*Starred) node()     {}
func (*Starred) exprNode() {}

// Await is await value.
type Await struct {
	Base
	Value Expr
}

func (*Await) node()     {}
func (*Await) exprNode() {}

// Yield is yield or yield value.
type Yield struct {
	Base
	Value Expr
}

func (*Yield) node()     {}
func (*Yield) exprNode() {}

// YieldFrom is yield from value.
type YieldFrom struct {
	Base
	Value Expr
}

func (*YieldFrom) node()     {}
func (*YieldFrom) exprNode() {}

// NamedExpr is the assignment expression (walrus) target := value.
type NamedExpr struct {
	Base
	Target Expr
	Value  Expr
}

func (*NamedExpr) node()     {}
func (*NamedExpr) exprNode() {}

// JoinedStr is an f-string. Values contains literal Constant nodes and
// FormattedValue nodes in source order.
type JoinedStr struct {
	Base
	Values []Expr
}

func (*JoinedStr) node()     {}
func (*JoinedStr) exprNode() {}

// FormattedValue is one replacement field inside an f-string. Conversion is
// NoConversion or the character conversion. FormatSpec is the optional format
// specification expression, usually a JoinedStr.
type FormattedValue struct {
	Base
	Value      Expr
	Conversion Conversion
	FormatSpec Expr
}

func (*FormattedValue) node()     {}
func (*FormattedValue) exprNode() {}
