package ir

// Op identifies an IR instruction or terminator.
type Op uint8

// IR operations. Field usage for each op is documented in docs/IR.md and
// checked by Verify.
const (
	OpNop Op = iota

	OpConst

	OpLoadLocal
	OpStoreLocal
	OpDeleteLocal
	OpLoadCell
	OpStoreCell
	OpDeleteCell
	OpLoadFree
	OpStoreFree
	OpDeleteFree
	OpLoadGlobal
	OpStoreGlobal
	OpDeleteGlobal
	OpLoadName
	OpStoreName
	OpDeleteName

	OpLoadAttr
	OpStoreAttr
	OpDeleteAttr
	OpLoadItem
	OpStoreItem
	OpDeleteItem
	OpBuildSlice

	OpBuildList
	OpBuildTuple
	OpBuildSet
	OpBuildMap
	OpListAppend
	OpSetAdd
	OpMapSet

	OpUnary
	OpBinary
	OpCompare
	OpTruth

	OpCall
	OpBuildString
	OpFormattedValue

	OpMakeFunction
	OpBuildClass
	OpMakeTypeAlias
	OpStoreAnnotation

	OpGetIter
	OpIterNext
	OpUnpack

	OpYield
	OpYieldFrom
	OpAwait

	OpImport
	OpImportStar

	OpRaise
	OpReraise
	OpCatch
	OpPushExcept
	OpPopExcept
	OpSplitExceptionGroup
	OpMergeExceptionGroup
	OpMatchException
	OpMatchPattern
	OpWithEnter
	OpWithExit

	OpJump
	OpBranch
	OpReturn
	OpUnreachable

	// OpInPlaceBinary is the augmented-assignment form of OpBinary. It carries
	// the same operands and operator code. Backends may call an in-place
	// operator hook (__iadd__ and friends) before falling back to the binary
	// operation, as Python does for `a += b`.
	OpInPlaceBinary
)

var opNames = [...]string{
	OpNop:                 "NOP",
	OpConst:               "CONST",
	OpLoadLocal:           "LOAD_LOCAL",
	OpStoreLocal:          "STORE_LOCAL",
	OpDeleteLocal:         "DELETE_LOCAL",
	OpLoadCell:            "LOAD_CELL",
	OpStoreCell:           "STORE_CELL",
	OpDeleteCell:          "DELETE_CELL",
	OpLoadFree:            "LOAD_FREE",
	OpStoreFree:           "STORE_FREE",
	OpDeleteFree:          "DELETE_FREE",
	OpLoadGlobal:          "LOAD_GLOBAL",
	OpStoreGlobal:         "STORE_GLOBAL",
	OpDeleteGlobal:        "DELETE_GLOBAL",
	OpLoadName:            "LOAD_NAME",
	OpStoreName:           "STORE_NAME",
	OpDeleteName:          "DELETE_NAME",
	OpLoadAttr:            "LOAD_ATTR",
	OpStoreAttr:           "STORE_ATTR",
	OpDeleteAttr:          "DELETE_ATTR",
	OpLoadItem:            "LOAD_ITEM",
	OpStoreItem:           "STORE_ITEM",
	OpDeleteItem:          "DELETE_ITEM",
	OpBuildSlice:          "BUILD_SLICE",
	OpBuildList:           "BUILD_LIST",
	OpBuildTuple:          "BUILD_TUPLE",
	OpBuildSet:            "BUILD_SET",
	OpBuildMap:            "BUILD_MAP",
	OpListAppend:          "LIST_APPEND",
	OpSetAdd:              "SET_ADD",
	OpMapSet:              "MAP_SET",
	OpUnary:               "UNARY",
	OpBinary:              "BINARY",
	OpCompare:             "COMPARE",
	OpTruth:               "TRUTH",
	OpCall:                "CALL",
	OpBuildString:         "BUILD_STRING",
	OpFormattedValue:      "FORMATTED_VALUE",
	OpMakeFunction:        "MAKE_FUNCTION",
	OpBuildClass:          "BUILD_CLASS",
	OpMakeTypeAlias:       "MAKE_TYPE_ALIAS",
	OpStoreAnnotation:     "STORE_ANNOTATION",
	OpGetIter:             "GET_ITER",
	OpIterNext:            "ITER_NEXT",
	OpUnpack:              "UNPACK",
	OpYield:               "YIELD",
	OpYieldFrom:           "YIELD_FROM",
	OpAwait:               "AWAIT",
	OpImport:              "IMPORT",
	OpImportStar:          "IMPORT_STAR",
	OpRaise:               "RAISE",
	OpReraise:             "RERAISE",
	OpCatch:               "CATCH",
	OpPushExcept:          "PUSH_EXCEPT",
	OpPopExcept:           "POP_EXCEPT",
	OpSplitExceptionGroup: "SPLIT_EXCEPTION_GROUP",
	OpMergeExceptionGroup: "MERGE_EXCEPTION_GROUP",
	OpMatchException:      "MATCH_EXCEPTION",
	OpMatchPattern:        "MATCH_PATTERN",
	OpWithEnter:           "WITH_ENTER",
	OpWithExit:            "WITH_EXIT",
	OpJump:                "JUMP",
	OpBranch:              "BRANCH",
	OpReturn:              "RETURN",
	OpUnreachable:         "UNREACHABLE",
	OpInPlaceBinary:       "INPLACE_BINARY",
}

// String returns the opcode mnemonic.
func (op Op) String() string {
	if int(op) < len(opNames) {
		return opNames[op]
	}
	return "OP"
}

// IsTerminator reports whether op ends a basic block.
func (op Op) IsTerminator() bool {
	switch op {
	case OpJump, OpBranch, OpReturn, OpRaise, OpReraise, OpMatchException, OpMatchPattern, OpUnreachable:
		return true
	default:
		return false
	}
}

// UnaryOp identifies a unary operation.
type UnaryOp uint8

// Unary operations.
const (
	UnaryInvert UnaryOp = iota
	UnaryNot
	UnaryUAdd
	UnaryUSub
)

var unaryNames = [...]string{UnaryInvert: "invert", UnaryNot: "not", UnaryUAdd: "uadd", UnaryUSub: "usub"}

// String returns the operation name.
func (op UnaryOp) String() string {
	if int(op) < len(unaryNames) {
		return unaryNames[op]
	}
	return "unary"
}

// BinaryOp identifies a binary operation.
type BinaryOp uint8

// Binary operations.
const (
	BinaryAdd BinaryOp = iota
	BinarySub
	BinaryMult
	BinaryMatMult
	BinaryDiv
	BinaryMod
	BinaryPow
	BinaryLShift
	BinaryRShift
	BinaryBitOr
	BinaryBitXor
	BinaryBitAnd
	BinaryFloorDiv
)

var binaryNames = [...]string{
	BinaryAdd: "add", BinarySub: "sub", BinaryMult: "mult",
	BinaryMatMult: "matmult", BinaryDiv: "div", BinaryMod: "mod",
	BinaryPow: "pow", BinaryLShift: "lshift", BinaryRShift: "rshift",
	BinaryBitOr: "bitor", BinaryBitXor: "bitxor", BinaryBitAnd: "bitand",
	BinaryFloorDiv: "floordiv",
}

// String returns the operation name.
func (op BinaryOp) String() string {
	if int(op) < len(binaryNames) {
		return binaryNames[op]
	}
	return "binary"
}

// CompareOp identifies a comparison operation.
type CompareOp uint8

// Comparison operations.
const (
	CompareEq CompareOp = iota
	CompareNotEq
	CompareLt
	CompareLtE
	CompareGt
	CompareGtE
	CompareIs
	CompareIsNot
	CompareIn
	CompareNotIn
)

var compareNames = [...]string{
	CompareEq: "eq", CompareNotEq: "ne", CompareLt: "lt", CompareLtE: "le",
	CompareGt: "gt", CompareGtE: "ge", CompareIs: "is", CompareIsNot: "isnot",
	CompareIn: "in", CompareNotIn: "notin",
}

// String returns the operation name.
func (op CompareOp) String() string {
	if int(op) < len(compareNames) {
		return compareNames[op]
	}
	return "compare"
}
