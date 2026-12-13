package lexer

import (
	"github.com/ddosian/scute/internal/source"
)

// indentationTabSize is Python's indentation tab stop. It is fixed by the
// language and by CPython's tokenizer.
const indentationTabSize = 8

// maxIndentLevels is CPython's MAXINDENT. The base level is not an INDENT, so
// 99 nested blocks are accepted and the hundredth is an error.
const maxIndentLevels = 100

// applyIndentation compares the indentation of a code line with the stack and
// emits INDENT or DEDENT tokens. start..end is the whitespace prefix; end is
// the byte offset of the first non-whitespace character.
//
// The algorithm mirrors CPython's tokenizer: col counts columns with tab stops
// of eight, and alt counts a tab as one column. A level that compares equal by
// col but not by alt is an ambiguous tab/space mix and is a TabError.
func (l *lexer) applyIndentation(start, end int) {
	col, alt := l.indentColumns(start, end)
	top := l.indents[len(l.indents)-1]

	switch {
	case col == top.col:
		if alt != top.alt {
			l.tabError(end)
		}
	case col > top.col:
		if alt <= top.alt {
			l.tabError(end)
		}
		if len(l.indents) >= maxIndentLevels {
			l.errorf(source.Range{Start: start, End: end}, CodeIndentation,
				"too many levels of indentation (limit %d)", maxIndentLevels-1)
		}
		l.indents = append(l.indents, indentation{col: col, alt: alt})
		l.emit(KindIndent, string(l.src[start:end]), start, end)
	default:
		for len(l.indents) > 1 && col < l.indents[len(l.indents)-1].col {
			l.indents = l.indents[:len(l.indents)-1]
			l.emitEmpty(KindDedent, end)
		}
		top = l.indents[len(l.indents)-1]
		if col != top.col {
			l.errorf(source.Range{Start: end, End: end}, CodeIndentation,
				"unindent does not match any outer indentation level")
			return
		}
		if alt != top.alt {
			l.tabError(end)
		}
	}
}

// indentColumns computes the indentation width of src[start:end] using
// Python's tab stops.
func (l *lexer) indentColumns(start, end int) (col, alt int) {
	for _, b := range l.src[start:end] {
		switch b {
		case ' ':
			col++
			alt++
		case '\t':
			col = (col/indentationTabSize + 1) * indentationTabSize
			alt++
		case '\f':
			// A form feed resets the column count, matching CPython.
			col = 0
			alt = 0
		}
	}
	return col, alt
}

// tabError reports ambiguous indentation at the first non-whitespace byte.
func (l *lexer) tabError(offset int) {
	l.errorf(source.Range{Start: offset, End: offset}, CodeTabError,
		"inconsistent use of tabs and spaces in indentation")
}
