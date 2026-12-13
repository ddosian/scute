package lexer

import (
	"unicode"
	"unicode/utf8"
)

// isIdentStartAt reports whether a Python identifier may start at i.
//
// Python uses Unicode XID_Start plus the underscore. Go's unicode package does
// not expose XID tables, so this uses the equivalent categories Python's
// str.isidentifier documents (letters and letter numbers) plus Other_ID_Start.
// The approximation is documented in the package and exercised by differential
// tests; NFKC normalisation of identifiers is a parser concern, not a tokenizer
// one.
func isIdentStartAt(src []byte, i int) bool {
	if i >= len(src) {
		return false
	}
	b := src[i]
	if b == '_' {
		return true
	}
	if b < utf8.RuneSelf {
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
	}
	r, _ := utf8.DecodeRune(src[i:])
	return isIdentStartRune(r)
}

func isIdentStartRune(r rune) bool {
	return r == '_' ||
		unicode.IsLetter(r) ||
		unicode.Is(unicode.Nl, r) ||
		unicode.Is(unicode.Other_ID_Start, r)
}

// isIdentContinueRune reports whether r may continue a Python identifier.
func isIdentContinueRune(r rune) bool {
	return isIdentStartRune(r) ||
		unicode.Is(unicode.Mn, r) ||
		unicode.Is(unicode.Mc, r) ||
		unicode.Is(unicode.Nd, r) ||
		unicode.Is(unicode.Pc, r) ||
		unicode.Is(unicode.Other_ID_Continue, r)
}

// scanName consumes an identifier and emits a NAME token. Hard keywords are
// classified by [emit]; soft keywords deliberately remain names.
func (l *lexer) scanName() {
	start := l.pos
	for l.pos < len(l.src) {
		if l.src[l.pos] < utf8.RuneSelf {
			b := l.src[l.pos]
			if b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' {
				l.pos++
				continue
			}
			break
		}
		r, size := utf8.DecodeRune(l.src[l.pos:])
		if !isIdentContinueRune(r) {
			break
		}
		l.pos += size
	}
	l.emit(KindName, string(l.src[start:l.pos]), start, l.pos)
	l.markCode()
}
