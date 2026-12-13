package lexer

// scanNumber consumes a numeric literal. Python's tokenizer accepts a
// superset of the literals the compiler accepts (for example "09" and
// "123abc" tokenize as a number followed by a name); the lexer reports
// structural problems such as a base prefix without digits or a misplaced
// underscore, and leaves value validation such as leading zeros to the literal
// decoder.
func (l *lexer) scanNumber() {
	start := l.pos
	invalid := false

	if l.src[l.pos] == '.' {
		l.pos++
		l.scanDigitRun(10, true, &invalid)
		l.scanExponent(&invalid)
		l.scanImaginary()
		l.emitNumber(start)
		return
	}

	if l.src[l.pos] == '0' && l.pos+1 < len(l.src) && isBasePrefix(l.src[l.pos+1]) {
		base := baseFor(l.src[l.pos+1])
		l.pos += 2
		// Python allows a single underscore immediately after the prefix.
		if l.pos < len(l.src) && l.src[l.pos] == '_' {
			l.pos++
		}
		digits := false
		for l.pos < len(l.src) {
			c := l.src[l.pos]
			switch {
			case validDigit(c, base):
				digits = true
				l.pos++
			case c == '_':
				if l.pos+1 < len(l.src) && validDigit(l.src[l.pos+1], base) {
					l.pos++
					continue
				}
				l.errorf(l.spanAt(l.pos), CodeInvalidNumber,
					"invalid underscore in numeric literal")
				invalid = true
				l.pos++
			case isASCIIDigit(c) || base == 16 && isHexLetter(c):
				l.errorf(l.spanAt(l.pos), CodeInvalidNumber,
					"invalid digit %q for base %d literal", string(c), base)
				invalid = true
				l.pos++
			default:
				goto doneBase
			}
		}
	doneBase:
		if !digits && !invalid {
			l.errorf(sourceRange(start, l.pos), CodeInvalidNumber,
				"invalid base-%d literal: expected at least one digit", base)
			invalid = true
		}
		// A 'j' suffix is not part of an integer literal: CPython tokenizes
		// "0x1j" as NUMBER "0x1" followed by NAME "j".
		l.emitNumber(start)
		return
	}

	l.scanDigitRun(10, true, &invalid)
	if l.pos < len(l.src) && l.src[l.pos] == '.' {
		l.pos++
		l.scanDigitRun(10, false, &invalid)
	}
	l.scanExponent(&invalid)
	l.scanImaginary()
	// Leading zeros ("007") and a literal glued to a name ("1if") are
	// compile-stage checks, not tokenizer errors: CPython's tokenizer emits one
	// NUMBER token for them. Scute records the verbatim text and lets the
	// literal validator report the value problem.
	l.emitNumber(start)
}

// scanDigitRun consumes digits and underscores for the given base. When
// required is true at least one digit must be present; the caller usually
// guarantees it, but the check keeps the scanner total. An underscore that is
// not followed by a digit is reported and consumed so scanning always makes
// progress.
func (l *lexer) scanDigitRun(base int, required bool, invalid *bool) bool {
	digits := false
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case validDigit(c, base):
			digits = true
			l.pos++
		case c == '_':
			if !digits {
				// An underscore cannot start a digit run (for example the
				// "_5" after "1." is an identifier, matching CPython).
				return digits
			}
			if l.pos+1 < len(l.src) && validDigit(l.src[l.pos+1], base) {
				l.pos++
				continue
			}
			l.errorf(l.spanAt(l.pos), CodeInvalidNumber,
				"invalid underscore in numeric literal")
			*invalid = true
			l.pos++
		default:
			return digits
		}
	}
	if required && !digits {
		l.errorf(l.spanAt(l.pos), CodeInvalidNumber, "invalid numeric literal")
		*invalid = true
	}
	return digits
}

// scanExponent consumes an exponent if it is well formed. "1e" and "1e_5"
// deliberately leave the 'e' for the identifier scanner, matching CPython;
// "1e+" is malformed and reported.
func (l *lexer) scanExponent(invalid *bool) {
	if l.pos >= len(l.src) || (l.src[l.pos] != 'e' && l.src[l.pos] != 'E') {
		return
	}
	exp := l.pos
	p := exp + 1
	signed := false
	if p < len(l.src) && (l.src[p] == '+' || l.src[p] == '-') {
		signed = true
		p++
	}
	if p < len(l.src) && isASCIIDigit(l.src[p]) {
		l.pos = p
		l.scanDigitRun(10, true, invalid)
		return
	}
	if signed {
		l.errorf(sourceRange(exp, p), CodeInvalidNumber,
			"invalid exponent: expected a digit")
		*invalid = true
		l.pos = p
	}
}

// scanImaginary consumes an imaginary suffix when present.
func (l *lexer) scanImaginary() {
	if l.pos < len(l.src) && (l.src[l.pos] == 'j' || l.src[l.pos] == 'J') {
		l.pos++
	}
}

func (l *lexer) emitNumber(start int) {
	l.emit(KindNumber, string(l.src[start:l.pos]), start, l.pos)
	l.markCode()
}

// isASCIIDigit reports whether b is an ASCII decimal digit.
func isASCIIDigit(b byte) bool { return b >= '0' && b <= '9' }

func isBasePrefix(b byte) bool {
	switch b {
	case 'x', 'X', 'o', 'O', 'b', 'B':
		return true
	default:
		return false
	}
}

func baseFor(b byte) int {
	switch b {
	case 'x', 'X':
		return 16
	case 'o', 'O':
		return 8
	case 'b', 'B':
		return 2
	default:
		return 10
	}
}

func validDigit(b byte, base int) bool {
	switch base {
	case 2:
		return b == '0' || b == '1'
	case 8:
		return b >= '0' && b <= '7'
	case 10:
		return isASCIIDigit(b)
	case 16:
		return isASCIIDigit(b) || isHexLetter(b)
	default:
		return false
	}
}

func isHexLetter(b byte) bool {
	return b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}
