package lexer

import (
	"strings"
)

// scanFString scans an f-string per PEP 701 and emits FSTRING_START,
// FSTRING_MIDDLE, expression tokens, FSTRING_END. Replacement fields are
// tokenized with ordinary Python token rules; the parser gives them meaning.
func (l *lexer) scanFString(start, prefixLen int, info StringInfo) {
	if l.fstringDepth >= maxNesting {
		l.errorf(sourceRange(start, start+prefixLen+1), CodeNesting,
			"too many nested f-strings (limit %d)", maxNesting)
		// Consume the literal as an ordinary string so lexing still makes
		// progress, then return. The accompanying error stops compilation.
		l.scanPlainString(start, prefixLen, info)
		return
	}
	l.fstringDepth++
	l.fstringOpen = append(l.fstringOpen, start)
	defer func() {
		l.fstringDepth--
		l.fstringOpen = l.fstringOpen[:len(l.fstringOpen)-1]
	}()

	quotePos := start + prefixLen
	content := quotePos + 1
	if info.Triple {
		content += 2
	}
	l.emit(KindFStringStart, string(l.src[start:content]), start, content)
	if tok := &l.tokens[len(l.tokens)-1]; info.Format {
		tok.Str = info
	}
	l.markCode()
	l.pos = content
	l.scanFStringLiteral(info)
}

// unterminatedFString reports an f-string that reaches a newline or end of
// file before its closing quote.
func (l *lexer) unterminatedFString(start, end int, triple bool) {
	message := "unterminated f-string literal"
	if triple {
		message = "unterminated triple-quoted f-string literal"
	}
	l.errorf(sourceRange(start, end), CodeUnterminatedString, "%s (detected at line %d)",
		message, l.file.Position(end).Line)
}

// scanFStringLiteral scans the literal portions of an f-string, including
// replacement fields, until the closing quote.
func (l *lexer) scanFStringLiteral(info StringInfo) bool {
	chunkStart := l.pos
	var text strings.Builder
	// nEscape records that the current chunk contains \N{ and that the next
	// '}' belongs to the character name rather than to a field. CPython's
	// tokenizer implements exactly this small special case.
	nEscape := false

	flush := func(force bool) {
		if !force && text.Len() == 0 {
			chunkStart = l.pos
			return
		}
		l.emit(KindFStringMiddle, text.String(), chunkStart, l.pos)
		text.Reset()
		chunkStart = l.pos
	}

	for l.pos < len(l.src) {
		if l.atFStringClose(info) {
			flush(false)
			l.emitFStringEnd(info)
			return true
		}

		c := l.src[l.pos]
		switch {
		case nEscape && c == '}':
			// The closing brace of \N{NAME} is literal text.
			text.WriteByte('}')
			l.pos++
			nEscape = false
			continue
		case c == '{':
			nEscape = false
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == '{' {
				// CPython ends a literal chunk after each escaped brace, so
				// "a{{b" yields MIDDLE "a{" then MIDDLE "b".
				text.WriteByte('{')
				l.pos += 2
				flush(false)
				continue
			}
			flush(false)
			l.emitOpAt(l.pos, l.pos+1)
			l.pos++
			if !l.scanFStringField(info) {
				return false
			}
			chunkStart = l.pos
		case c == '}':
			if l.pos+1 < len(l.src) && l.src[l.pos+1] == '}' {
				text.WriteByte('}')
				l.pos += 2
				flush(false)
				continue
			}
			l.errorf(l.spanAt(l.pos), CodeFString,
				"f-string: single '}' is not allowed")
			// Drop the rest of the malformed line so the closing quote is not
			// re-scanned as a new string and cannot cascade a second error.
			l.skipToLineEnd()
			return false
		case c == '\\':
			nEscape = l.copyFStringEscape(&text, info)
		case !info.Triple && isNewlineAt(l.src, l.pos):
			l.unterminatedFString(l.fstringStart(), l.pos, false)
			return false
		default:
			n := runeLen(l.src[l.pos:])
			text.Write(l.src[l.pos : l.pos+n])
			l.pos += n
		}
	}
	l.unterminatedFString(l.fstringStart(), len(l.src), info.Triple)
	l.pos = len(l.src)
	return false
}

// scanFStringField scans a replacement field after its '{' has been consumed.
// It stops at a top-level '}' or ':'.
func (l *lexer) scanFStringField(info StringInfo) bool {
	var stack []byte
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\f':
			l.pos++
			continue
		case isNewlineAt(l.src, l.pos):
			start := l.pos
			n := newlineLen(l.src, l.pos)
			l.pos += n
			l.emit(KindNL, string(l.src[start:l.pos]), start, l.pos)
			continue
		case c == '#':
			l.scanComment()
			continue
		case c == '\\':
			l.scanFieldLineContinuation()
			continue
		}

		if len(stack) == 0 {
			if c == '}' {
				l.emitOpAt(l.pos, l.pos+1)
				l.pos++
				return true
			}
			if c == ':' {
				l.emitOpAt(l.pos, l.pos+1)
				l.pos++
				return l.scanFStringFormatSpec(info)
			}
		}

		if c == '\'' || c == '"' {
			l.scanString(l.pos, 0)
			continue
		}
		if prefixLen, ok := l.stringPrefixAt(l.pos); ok {
			l.scanString(l.pos, prefixLen)
			continue
		}
		switch {
		case c == '.' && isDigitAt(l.src, l.pos+1):
			l.scanNumber()
		case isDigit(c):
			l.scanNumber()
		case isIdentStartAt(l.src, l.pos):
			l.scanName()
		default:
			l.scanFieldOperator(&stack)
		}
	}
	l.errorf(sourceRange(len(l.src), len(l.src)), CodeFString,
		"unterminated f-string replacement field")
	return false
}

// scanFStringFormatSpec scans a format specification after its ':' has been
// consumed. Literal chunks become FSTRING_MIDDLE tokens; nested fields are
// full replacement fields.
//
// In a format spec a '{' always starts a nested field (there is no '{{'
// escape), and the first '}' closes the field. This mirrors CPython 3.12.
func (l *lexer) scanFStringFormatSpec(info StringInfo) bool {
	chunkStart := l.pos
	var text strings.Builder
	nEscape := false

	flush := func(force bool) {
		if !force && text.Len() == 0 {
			chunkStart = l.pos
			return
		}
		l.emit(KindFStringMiddle, text.String(), chunkStart, l.pos)
		text.Reset()
		chunkStart = l.pos
	}

	for l.pos < len(l.src) {
		if l.atFStringClose(info) {
			l.errorf(sourceRange(l.pos, min(l.pos+1, len(l.src))), CodeFString,
				"f-string: expecting '}' before the closing quote")
			l.pos += l.fstringQuoteLen(info)
			l.skipToLineEnd()
			return false
		}
		c := l.src[l.pos]
		switch {
		case nEscape && c == '}':
			text.WriteByte('}')
			l.pos++
			nEscape = false
			continue
		case c == '{':
			nEscape = false
			flush(false)
			l.emitOpAt(l.pos, l.pos+1)
			l.pos++
			if !l.scanFStringField(info) {
				return false
			}
			chunkStart = l.pos
		case c == '}':
			flush(true)
			l.emitOpAt(l.pos, l.pos+1)
			l.pos++
			return true
		case c == '\\':
			nEscape = l.copyFStringEscape(&text, info)
		case !info.Triple && isNewlineAt(l.src, l.pos):
			l.errorf(sourceRange(l.pos, l.pos+newlineLen(l.src, l.pos)), CodeFString,
				"f-string: expecting '}' before the end of the line")
			return false
		default:
			n := runeLen(l.src[l.pos:])
			text.Write(l.src[l.pos : l.pos+n])
			l.pos += n
		}
	}
	l.errorf(sourceRange(len(l.src), len(l.src)), CodeFString,
		"unterminated f-string format specification")
	return false
}

// copyFStringEscape copies one backslash sequence to the literal chunk. A
// backslash before a brace is kept as text but does not hide the brace from
// field parsing, matching CPython. The return value reports whether the
// sequence was \N{ in a non-raw literal, in which case the next '}' is part of
// the character name.
func (l *lexer) copyFStringEscape(text *strings.Builder, info StringInfo) bool {
	start := l.pos
	if !info.Raw {
		l.validateEscape(start, info.Bytes, info.Quote)
		if hasPrefixAt(l.src, start, `\N{`) {
			text.WriteString(`\N{`)
			l.pos = start + 3
			return true
		}
	}
	end := l.escapedEnd(start)
	next := start + 1
	if next < len(l.src) && (l.src[next] == '{' || l.src[next] == '}') {
		end = next
	}
	text.Write(l.src[start:end])
	l.pos = end
	return false
}

// scanFieldLineContinuation handles a backslash inside a replacement field.
func (l *lexer) scanFieldLineContinuation() {
	start := l.pos
	if start+1 < len(l.src) && isNewlineAt(l.src, start+1) {
		l.pos = start + 1 + newlineLen(l.src, start+1)
		return
	}
	if start+1 >= len(l.src) {
		l.errorf(sourceRange(start, start+1), CodeLineContinuation,
			"unexpected end of file after line continuation character")
		l.pos = len(l.src)
		return
	}
	l.errorf(l.spanRune(start+1), CodeLineContinuation,
		"unexpected character after line continuation character")
	l.pos++
}

// scanFieldOperator consumes an operator inside a replacement field while
// maintaining the field's own bracket stack.
func (l *lexer) scanFieldOperator(stack *[]byte) {
	start := l.pos
	for _, op := range threeCharOps {
		if hasPrefixAt(l.src, l.pos, op) {
			l.pos += len(op)
			l.emitOpAt(start, l.pos)
			return
		}
	}
	for _, op := range twoCharOps {
		if hasPrefixAt(l.src, l.pos, op) {
			l.pos += len(op)
			l.emitOpAt(start, l.pos)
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
	text := string(l.src[start:l.pos])
	l.emitOpAt(start, l.pos)
	switch text {
	case "(", "[", "{":
		if len(*stack) >= maxNesting {
			l.errorf(sourceRange(start, l.pos), CodeNesting,
				"too many nested parentheses (limit %d)", maxNesting)
			return
		}
		*stack = append(*stack, text[0])
	case ")", "]", "}":
		if len(*stack) == 0 {
			l.errorf(sourceRange(start, l.pos), CodeBracket, "unmatched %q", text)
			return
		}
		open := (*stack)[len(*stack)-1]
		if matchingBracket(open) != text[0] {
			l.errorf(sourceRange(start, l.pos), CodeBracket,
				"closing bracket %q does not match opening bracket %q", text, string(open))
		}
		*stack = (*stack)[:len(*stack)-1]
	}
}

// atFStringClose reports whether the closing quote of info starts at the
// current position.
func (l *lexer) atFStringClose(info StringInfo) bool {
	if info.Triple {
		return l.hasTripleQuoteAt(l.pos, info.Quote)
	}
	return l.pos < len(l.src) && l.src[l.pos] == info.Quote
}

// fstringQuoteLen returns the byte length of the closing quote.
func (l *lexer) fstringQuoteLen(info StringInfo) int {
	if info.Triple {
		return 3
	}
	return 1
}

// emitFStringEnd emits the closing quote token.
func (l *lexer) emitFStringEnd(info StringInfo) {
	start := l.pos
	l.pos += l.fstringQuoteLen(info)
	l.emit(KindFStringEnd, string(l.src[start:l.pos]), start, l.pos)
	tok := &l.tokens[len(l.tokens)-1]
	tok.Str = info
	l.markCode()
}

// emitOpAt emits an operator token covering [start, end) and marks the
// logical line as non-empty.
func (l *lexer) emitOpAt(start, end int) {
	l.emit(KindOp, string(l.src[start:end]), start, end)
	l.markCode()
}

// fstringStart returns the byte offset where the innermost f-string being
// scanned begins, including its prefix. It anchors diagnostics for
// unterminated literals.
func (l *lexer) fstringStart() int {
	if len(l.fstringOpen) == 0 {
		return 0
	}
	return l.fstringOpen[len(l.fstringOpen)-1]
}
