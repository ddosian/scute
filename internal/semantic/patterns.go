package semantic

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/source"
)

// collectPattern records the names bound by a match pattern in s and validates
// that a name is not bound twice within one pattern path and that or-pattern
// alternatives bind the same names.
func (b *builder) collectPattern(s *Scope, pattern ast.Pattern) {
	names := b.patternNames(pattern)
	for _, name := range sortedKeys(names) {
		b.addBinding(s, name, PatternBinding, names[name])
	}
}

// patternNames returns the names bound by pattern with their first source
// range. It reports duplicate captures and inconsistent or-patterns.
func (b *builder) patternNames(pattern ast.Pattern) map[string]source.Range {
	names := make(map[string]source.Range)
	if pattern == nil {
		return names
	}
	b.patternNamesInto(pattern, names)
	return names
}

func (b *builder) patternNamesInto(pattern ast.Pattern, names map[string]source.Range) {
	if pattern == nil {
		return
	}
	switch n := pattern.(type) {
	case *ast.MatchValue, *ast.MatchSingleton:
		// No captures.
	case *ast.MatchAs:
		if n.Name != "" {
			b.addPatternName(names, n.Name, n.Span())
		}
		b.patternNamesInto(n.Pattern, names)
	case *ast.MatchStar:
		if n.Name != "" {
			b.addPatternName(names, n.Name, n.Span())
		}
	case *ast.MatchSequence:
		for _, sub := range n.Patterns {
			b.patternNamesInto(sub, names)
		}
	case *ast.MatchMapping:
		if n.Rest != "" {
			b.addPatternName(names, n.Rest, n.Span())
		}
		for _, sub := range n.Patterns {
			b.patternNamesInto(sub, names)
		}
	case *ast.MatchClass:
		for _, sub := range n.Patterns {
			b.patternNamesInto(sub, names)
		}
		for _, sub := range n.KwdPatterns {
			b.patternNamesInto(sub, names)
		}
	case *ast.MatchOr:
		first := b.collectOrPattern(n)
		for name, span := range first {
			b.addPatternName(names, name, span)
		}
	}
}

func (b *builder) collectOrPattern(n *ast.MatchOr) map[string]source.Range {
	var first map[string]source.Range
	consistent := true
	for i, alt := range n.Patterns {
		names := make(map[string]source.Range)
		b.patternNamesInto(alt, names)
		if i == 0 {
			first = names
			continue
		}
		if !sameNameSet(first, names) {
			consistent = false
		}
	}
	if !consistent {
		b.errorf(n.Span(), CodeOrPatternNames,
			"alternative patterns bind different names")
	}
	if first == nil {
		first = make(map[string]source.Range)
	}
	return first
}

func (b *builder) addPatternName(names map[string]source.Range, name string, span source.Range) {
	if _, exists := names[name]; exists {
		b.errorf(span, CodeDuplicatePatternCapture,
			"multiple assignments to name %q in pattern", name)
		return
	}
	names[name] = span
}

func sameNameSet(a, b map[string]source.Range) bool {
	if len(a) != len(b) {
		return false
	}
	for name := range a {
		if _, ok := b[name]; !ok {
			return false
		}
	}
	return true
}
