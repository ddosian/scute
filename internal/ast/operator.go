package ast

import "fmt"

// BinaryOp identifies a binary operator. String returns the CPython AST field
// name (Add, Sub, Mult, ...).
//
// The node type using it is [BinOp]; the operator type is named BinaryOp to
// avoid adding a second "Op" suffix to every reference.
type BinaryOp uint8

// Binary operators.
const (
	// Add is +.
	Add BinaryOp = iota
	// Sub is -.
	Sub
	// Mult is *.
	Mult
	// MatMult is @.
	MatMult
	// Div is /.
	Div
	// Mod is %.
	Mod
	// Pow is **.
	Pow
	// LShift is <<.
	LShift
	// RShift is >>.
	RShift
	// BitOr is |.
	BitOr
	// BitXor is ^.
	BitXor
	// BitAnd is &.
	BitAnd
	// FloorDiv is //.
	FloorDiv
)

var binaryOpNames = [...]string{
	Add:      "Add",
	Sub:      "Sub",
	Mult:     "Mult",
	MatMult:  "MatMult",
	Div:      "Div",
	Mod:      "Mod",
	Pow:      "Pow",
	LShift:   "LShift",
	RShift:   "RShift",
	BitOr:    "BitOr",
	BitXor:   "BitXor",
	BitAnd:   "BitAnd",
	FloorDiv: "FloorDiv",
}

// String returns the CPython name of op.
func (op BinaryOp) String() string {
	if int(op) < len(binaryOpNames) {
		return binaryOpNames[op]
	}
	return fmt.Sprintf("BinaryOp(%d)", int(op))
}

// UnaryOperator identifies a unary operator. It is named UnaryOperator rather
// than UnaryOp because [UnaryOp] is the node type. String returns the CPython
// AST field name (Invert, Not, UAdd, USub).
type UnaryOperator uint8

// Unary operators.
const (
	// Invert is ~.
	Invert UnaryOperator = iota
	// Not is not.
	Not
	// UAdd is unary +.
	UAdd
	// USub is unary -.
	USub
)

var unaryOperatorNames = [...]string{
	Invert: "Invert",
	Not:    "Not",
	UAdd:   "UAdd",
	USub:   "USub",
}

// String returns the CPython name of op.
func (op UnaryOperator) String() string {
	if int(op) < len(unaryOperatorNames) {
		return unaryOperatorNames[op]
	}
	return fmt.Sprintf("UnaryOperator(%d)", int(op))
}

// BoolOperator identifies a short-circuiting boolean operator. It is named
// BoolOperator rather than BoolOp because [BoolOp] is the node type. String
// returns And or Or.
type BoolOperator uint8

// Boolean operators.
const (
	// And is the short-circuiting and operator.
	And BoolOperator = iota
	// Or is the short-circuiting or operator.
	Or
)

var boolOperatorNames = [...]string{
	And: "And",
	Or:  "Or",
}

// String returns the CPython name of op.
func (op BoolOperator) String() string {
	if int(op) < len(boolOperatorNames) {
		return boolOperatorNames[op]
	}
	return fmt.Sprintf("BoolOperator(%d)", int(op))
}

// CompareOp identifies a comparison operator. String returns the CPython AST
// field name (Eq, NotEq, Lt, ...).
type CompareOp uint8

// Comparison operators.
const (
	// Eq is ==.
	Eq CompareOp = iota
	// NotEq is !=.
	NotEq
	// Lt is <.
	Lt
	// LtE is <=.
	LtE
	// Gt is >.
	Gt
	// GtE is >=.
	GtE
	// Is is is.
	Is
	// IsNot is is not.
	IsNot
	// In is in.
	In
	// NotIn is not in.
	NotIn
)

var compareOpNames = [...]string{
	Eq:    "Eq",
	NotEq: "NotEq",
	Lt:    "Lt",
	LtE:   "LtE",
	Gt:    "Gt",
	GtE:   "GtE",
	Is:    "Is",
	IsNot: "IsNot",
	In:    "In",
	NotIn: "NotIn",
}

// String returns the CPython name of op.
func (op CompareOp) String() string {
	if int(op) < len(compareOpNames) {
		return compareOpNames[op]
	}
	return fmt.Sprintf("CompareOp(%d)", int(op))
}

// ExprContext identifies how a name or container expression is used:
// Load, Store or Del.
type ExprContext uint8

// Expression contexts.
const (
	// LoadContext reads a value.
	LoadContext ExprContext = iota
	// StoreContext binds a value.
	StoreContext
	// DelContext deletes a binding or item.
	DelContext
)

var exprContextNames = [...]string{
	LoadContext:  "Load",
	StoreContext: "Store",
	DelContext:   "Del",
}

// String returns the CPython name of the context.
func (c ExprContext) String() string {
	if int(c) < len(exprContextNames) {
		return exprContextNames[c]
	}
	return fmt.Sprintf("ExprContext(%d)", int(c))
}

// ConstantKind identifies the Python type of a [Constant].
type ConstantKind uint8

// Constant kinds. The zero kind is [UnknownConstant]; a well-formed Constant
// always names its kind explicitly.
const (
	// UnknownConstant is the zero kind, used when a Constant was not filled in.
	UnknownConstant ConstantKind = iota
	// Int is an arbitrary-precision integer stored as *big.Int.
	Int
	// Float is a float64.
	Float
	// Complex is a complex128.
	Complex
	// Str is a string.
	Str
	// Bytes is a []byte.
	Bytes
	// Bool is a bool.
	Bool
	// None is the None singleton and has no Value.
	None
	// Ellipsis is the Ellipsis singleton and has no Value.
	Ellipsis
)

var constantKindNames = [...]string{
	UnknownConstant: "Unknown",
	Int:             "Int",
	Float:           "Float",
	Complex:         "Complex",
	Str:             "Str",
	Bytes:           "Bytes",
	Bool:            "Bool",
	None:            "None",
	Ellipsis:        "Ellipsis",
}

// String returns the kind's name (Int, Float, Str, ...).
func (k ConstantKind) String() string {
	if int(k) < len(constantKindNames) {
		return constantKindNames[k]
	}
	return fmt.Sprintf("ConstantKind(%d)", int(k))
}

// Conversion identifies the conversion applied by a [FormattedValue].
type Conversion int8

// Formatted-value conversions, matching CPython's -1 and the characters
// 's', 'r' and 'a'.
const (
	// NoConversion applies no conversion.
	NoConversion Conversion = -1
	// StrConversion is !s.
	StrConversion Conversion = 's'
	// ReprConversion is !r.
	ReprConversion Conversion = 'r'
	// ASCIIConversion is !a.
	ASCIIConversion Conversion = 'a'
)

// String returns the conversion name used by the AST dump.
func (c Conversion) String() string {
	switch c {
	case NoConversion:
		return "None"
	case StrConversion:
		return "Str"
	case ReprConversion:
		return "Repr"
	case ASCIIConversion:
		return "ASCII"
	}
	return fmt.Sprintf("Conversion(%d)", int(c))
}
