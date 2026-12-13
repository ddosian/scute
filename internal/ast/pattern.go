package ast

// MatchValue matches a dotted name or other value expression.
type MatchValue struct {
	Base
	Value Expr
}

func (*MatchValue) node()        {}
func (*MatchValue) patternNode() {}

// MatchSingleton matches True, False or None. Kind names the matched
// singleton and Value holds it: a bool for True/False, nil for None. The value
// is needed because Kind alone cannot distinguish True from False.
type MatchSingleton struct {
	Base
	Kind  ConstantKind
	Value any
}

func (*MatchSingleton) node()        {}
func (*MatchSingleton) patternNode() {}

// MatchSequence matches a sequence pattern.
type MatchSequence struct {
	Base
	Patterns []Pattern
}

func (*MatchSequence) node()        {}
func (*MatchSequence) patternNode() {}

// MatchMapping matches a mapping pattern. Keys and Patterns are parallel. Rest
// is the name bound by a trailing **rest capture, or empty when absent.
type MatchMapping struct {
	Base
	Keys     []Expr
	Patterns []Pattern
	Rest     string
}

func (*MatchMapping) node()        {}
func (*MatchMapping) patternNode() {}

// MatchClass matches a class pattern. Patterns are positional patterns;
// KwdAttrs and KwdPatterns are parallel keyword patterns.
type MatchClass struct {
	Base
	Class       Expr
	Patterns    []Pattern
	KwdAttrs    []string
	KwdPatterns []Pattern
}

func (*MatchClass) node()        {}
func (*MatchClass) patternNode() {}

// MatchStar matches the *name sequence capture. Name is empty for the
// wildcard form `*_`.
type MatchStar struct {
	Base
	Name string
}

func (*MatchStar) node()        {}
func (*MatchStar) patternNode() {}

// MatchAs matches Pattern with an optional `as name` capture. Either Pattern
// or Name may be empty/nil: a bare name pattern has no subpattern, and the
// wildcard `_` has no name.
type MatchAs struct {
	Base
	Pattern Pattern
	Name    string
}

func (*MatchAs) node()        {}
func (*MatchAs) patternNode() {}

// MatchOr matches any one of Patterns.
type MatchOr struct {
	Base
	Patterns []Pattern
}

func (*MatchOr) node()        {}
func (*MatchOr) patternNode() {}
