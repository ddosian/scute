package lexer

// threeCharOps are the three-byte operators Python recognises. Ordering is
// longest-first so maximal munch is a simple linear scan.
var threeCharOps = []string{"**=", "//=", ">>=", "<<=", "..."}

// twoCharOps are the two-byte operators Python recognises.
var twoCharOps = []string{
	"**", "//", ">>", "<<", "<=", ">=", "==", "!=", ":=", "->",
	"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "@=", "<>",
}

// oneCharOps are the one-byte operators and delimiters. '<>' is retained
// because CPython's tokenizer emits it as an operator and lets the parser
// reject it; '!' likewise appears in f-string conversions and malformed input.
const oneCharOps = "+-*/%@&|^~<>=,:.!;()[]{}"

// scanOperator consumes one operator or delimiter using maximal munch and
// maintains the bracket stack used for implicit line continuation.
func (l *lexer) scanOperator() {
	start := l.pos
	for _, op := range threeCharOps {
		if hasPrefixAt(l.src, l.pos, op) {
			l.pos += len(op)
			l.emitOp(start)
			return
		}
	}
	for _, op := range twoCharOps {
		if hasPrefixAt(l.src, l.pos, op) {
			l.pos += len(op)
			l.emitOp(start)
			return
		}
	}
	c := l.src[l.pos]
	if !isOneCharOp(c) {
		r := l.spanRune(l.pos)
		l.errorf(r, CodeUnexpectedCharacter, "invalid character %q", string(l.src[r.Start:r.End]))
		l.pos = r.End
		return
	}
	l.pos++
	l.emitOp(start)
}

func (l *lexer) emitOp(start int) {
	text := string(l.src[start:l.pos])
	l.emit(KindOp, text, start, l.pos)
	l.markCode()
	switch text {
	case "(", "[", "{":
		if len(l.brackets) >= maxNesting {
			l.errorf(sourceRange(start, l.pos), CodeNesting,
				"too many nested parentheses (limit %d)", maxNesting)
			return
		}
		l.brackets = append(l.brackets, bracket{ch: text[0], pos: start})
	case ")", "]", "}":
		l.closeBracket(text[0], start)
	}
}

// closeBracket matches c against the bracket stack.
func (l *lexer) closeBracket(c byte, start int) {
	if len(l.brackets) == 0 {
		l.bracketFault(start, "unmatched %q", string(c))
		return
	}
	open := l.brackets[len(l.brackets)-1]
	if matchingBracket(open.ch) == c {
		l.brackets = l.brackets[:len(l.brackets)-1]
		return
	}
	l.bracketFault(start, "closing bracket %q does not match opening bracket %q",
		string(c), string(open.ch))
	// Recover by discarding the mismatched opener so later closers do not
	// produce a cascade of secondary errors.
	l.brackets = l.brackets[:len(l.brackets)-1]
	if len(l.brackets) > 0 && matchingBracket(l.brackets[len(l.brackets)-1].ch) == c {
		l.brackets = l.brackets[:len(l.brackets)-1]
	}
}

// bracketFault reports at most one bracket diagnostic per file. Everything
// after the first mismatch is a consequence of the same recovery and would
// only add noise.
func (l *lexer) bracketFault(start int, format string, args ...any) {
	if l.bracketError {
		return
	}
	l.bracketError = true
	l.errorf(sourceRange(start, start+1), CodeBracket, format, args...)
}

func matchingBracket(open byte) byte {
	switch open {
	case '(':
		return ')'
	case '[':
		return ']'
	case '{':
		return '}'
	default:
		return 0
	}
}

func isOneCharOp(c byte) bool {
	for i := 0; i < len(oneCharOps); i++ {
		if oneCharOps[i] == c {
			return true
		}
	}
	return false
}

func hasPrefixAt(src []byte, i int, s string) bool {
	if i+len(s) > len(src) {
		return false
	}
	return string(src[i:i+len(s)]) == s
}
