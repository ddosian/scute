package ir

import "github.com/ddosian/scute/internal/source"

// PatternKind identifies one match-pattern form.
type PatternKind uint8

// Pattern kinds.
const (
	PatternValue PatternKind = iota
	PatternSingleton
	PatternSequence
	PatternMapping
	PatternClass
	PatternStar
	PatternAs
	PatternOr
)

var patternKindNames = [...]string{
	PatternValue:     "value",
	PatternSingleton: "singleton",
	PatternSequence:  "sequence",
	PatternMapping:   "mapping",
	PatternClass:     "class",
	PatternStar:      "star",
	PatternAs:        "as",
	PatternOr:        "or",
}

// String returns the pattern kind name.
func (k PatternKind) String() string {
	if int(k) < len(patternKindNames) {
		return patternKindNames[k]
	}
	return "pattern"
}

// StoreKind says where a pattern capture is written.
type StoreKind uint8

// Capture stores.
const (
	StoreLocal StoreKind = iota
	StoreCell
	StoreFree
	StoreGlobal
	StoreName
)

var storeKindNames = [...]string{
	StoreLocal: "local", StoreCell: "cell", StoreFree: "free",
	StoreGlobal: "global", StoreName: "name",
}

// String returns the store kind name.
func (k StoreKind) String() string {
	if int(k) < len(storeKindNames) {
		return storeKindNames[k]
	}
	return "store"
}

// Capture is one name bound by a successful pattern match.
type Capture struct {
	Name  string
	Store StoreKind
	Slot  *Slot
}

// Pattern is a match-pattern descriptor. It is data, not an AST: lowering has
// already resolved class expressions, value patterns and mapping keys to IR
// values and captures to frame locations.
type Pattern struct {
	Kind PatternKind
	Span source.Range

	// PatternValue uses Value.
	Value *Value
	// PatternSingleton uses Type NoneType or BoolType and Bool.
	Type Type
	Bool bool
	// PatternSequence, PatternOr and PatternClass positional patterns.
	Patterns []*Pattern
	// PatternMapping keys (parallel to Patterns) and Rest capture.
	Keys []*Value
	Rest *Capture
	// PatternClass uses Class and keyword patterns.
	Class       *Value
	KwdAttrs    []string
	KwdPatterns []*Pattern
	// PatternAs, PatternStar captures.
	Capture *Capture
}
