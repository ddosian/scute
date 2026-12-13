// Package lexer turns Python source text into a position-accurate token
// stream.
//
// The lexer implements Python 3.12 lexical structure: identifiers and
// keywords, every numeric and string literal form (including PEP 701
// f-strings), operators, comments, physical and logical lines, indentation
// with INDENT/DEDENT tokens, explicit and implicit line continuation, and
// lexical diagnostics with stable codes.
//
// Tokens carry [source.Range] byte offsets, never line/column pairs; positions
// are derived from the source file only when a diagnostic is rendered
// (ADR-0002). Literal values are not evaluated here. [Token.Text] keeps the
// exact source spelling and [Token.Str] records the string prefix and quote
// style so that a later literal-decoding stage does not have to re-lex string
// syntax. This mirrors CPython, whose tokenizer also leaves literal decoding
// to the compiler.
//
// The lexer never panics on malformed input and never silently drops bytes: an
// unexpected byte produces a diagnostic and recovery continues from the next
// character.
package lexer

import (
	"fmt"

	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// Kind classifies a token. The zero Kind is [KindEndMarker].
type Kind uint8

// Token kinds. The set mirrors CPython's tokenizer, with hard keywords folded
// into [KindName] plus a [Token.Keyword] value.
const (
	// KindEndMarker marks the end of the token stream.
	KindEndMarker Kind = iota
	// KindName is an identifier or a keyword. Hard keywords set Token.Keyword;
	// soft keywords such as match and case remain plain names.
	KindName
	// KindNumber is a numeric literal: integer, float, complex or imaginary.
	KindNumber
	// KindString is a string, bytes or raw string literal. It never includes
	// f-strings, which use the three FString kinds.
	KindString
	// KindFStringStart is the opening part of an f-string: prefix plus quote.
	KindFStringStart
	// KindFStringMiddle is a literal chunk inside an f-string. Doubled braces
	// are collapsed to one brace in Text, matching CPython's tokenizer.
	KindFStringMiddle
	// KindFStringEnd is the closing quote of an f-string.
	KindFStringEnd
	// KindOp is an operator or delimiter.
	KindOp
	// KindNewline terminates a logical line and covers the line terminator.
	KindNewline
	// KindNL is a non-logical newline: a blank line, a comment-only line, or a
	// newline inside brackets or an f-string replacement field.
	KindNL
	// KindIndent begins an indented block and carries the indentation text.
	KindIndent
	// KindDedent ends an indented block. Its text is empty.
	KindDedent
	// KindComment is a comment, including the leading '#', excluding the
	// newline.
	KindComment
)

var kindNames = [...]string{
	KindEndMarker:     "ENDMARKER",
	KindName:          "NAME",
	KindNumber:        "NUMBER",
	KindString:        "STRING",
	KindFStringStart:  "FSTRING_START",
	KindFStringMiddle: "FSTRING_MIDDLE",
	KindFStringEnd:    "FSTRING_END",
	KindOp:            "OP",
	KindNewline:       "NEWLINE",
	KindNL:            "NL",
	KindIndent:        "INDENT",
	KindDedent:        "DEDENT",
	KindComment:       "COMMENT",
}

// String returns the CPython token name for k, or "KIND(n)" for unknown kinds.
// The names match token.tok_name from CPython 3.12, which makes differential
// tests and dumps readable without a second mapping table.
func (k Kind) String() string {
	if int(k) < len(kindNames) && kindNames[k] != "" {
		return kindNames[k]
	}
	return fmt.Sprintf("KIND(%d)", int(k))
}

// Keyword identifies a Python hard keyword.
//
// Keywords are stored on [KindName] tokens rather than getting one token kind
// each. The empty Keyword means the name is not a hard keyword. Soft keywords
// (match, case, type and _) are deliberately not classified here: Python's
// tokenizer exposes them as names, and only the parser can decide whether they
// are keywords in context.
type Keyword string

// Python 3.12 hard keywords, in the order used by the language reference.
const (
	KwFalse    Keyword = "False"
	KwNone     Keyword = "None"
	KwTrue     Keyword = "True"
	KwAnd      Keyword = "and"
	KwAs       Keyword = "as"
	KwAssert   Keyword = "assert"
	KwAsync    Keyword = "async"
	KwAwait    Keyword = "await"
	KwBreak    Keyword = "break"
	KwClass    Keyword = "class"
	KwContinue Keyword = "continue"
	KwDef      Keyword = "def"
	KwDel      Keyword = "del"
	KwElif     Keyword = "elif"
	KwElse     Keyword = "else"
	KwExcept   Keyword = "except"
	KwFinally  Keyword = "finally"
	KwFor      Keyword = "for"
	KwFrom     Keyword = "from"
	KwGlobal   Keyword = "global"
	KwIf       Keyword = "if"
	KwImport   Keyword = "import"
	KwIn       Keyword = "in"
	KwIs       Keyword = "is"
	KwLambda   Keyword = "lambda"
	KwNonlocal Keyword = "nonlocal"
	KwNot      Keyword = "not"
	KwOr       Keyword = "or"
	KwPass     Keyword = "pass"
	KwRaise    Keyword = "raise"
	KwReturn   Keyword = "return"
	KwTry      Keyword = "try"
	KwWhile    Keyword = "while"
	KwWith     Keyword = "with"
	KwYield    Keyword = "yield"
)

// keywords is the immutable hard-keyword table. Values are the same strings as
// the Keyword constants so a token's Text and Keyword agree by construction.
var keywords = map[string]Keyword{
	string(KwFalse): KwFalse, string(KwNone): KwNone, string(KwTrue): KwTrue,
	string(KwAnd): KwAnd, string(KwAs): KwAs, string(KwAssert): KwAssert,
	string(KwAsync): KwAsync, string(KwAwait): KwAwait, string(KwBreak): KwBreak,
	string(KwClass): KwClass, string(KwContinue): KwContinue, string(KwDef): KwDef,
	string(KwDel): KwDel, string(KwElif): KwElif, string(KwElse): KwElse,
	string(KwExcept): KwExcept, string(KwFinally): KwFinally, string(KwFor): KwFor,
	string(KwFrom): KwFrom, string(KwGlobal): KwGlobal, string(KwIf): KwIf,
	string(KwImport): KwImport, string(KwIn): KwIn, string(KwIs): KwIs,
	string(KwLambda): KwLambda, string(KwNonlocal): KwNonlocal, string(KwNot): KwNot,
	string(KwOr): KwOr, string(KwPass): KwPass, string(KwRaise): KwRaise,
	string(KwReturn): KwReturn, string(KwTry): KwTry, string(KwWhile): KwWhile,
	string(KwWith): KwWith, string(KwYield): KwYield,
}

// LookupKeyword returns the keyword for s, or the empty Keyword when s is not
// a hard keyword.
func LookupKeyword(s string) Keyword { return keywords[s] }

// softKeywords is the immutable soft-keyword table from Python 3.12.
var softKeywords = map[string]struct{}{
	"match": {}, "case": {}, "type": {}, "_": {},
}

// IsSoftKeyword reports whether s is a Python soft keyword. The lexer still
// emits a plain [KindName] token for it; the parser decides its role.
func IsSoftKeyword(s string) bool {
	_, ok := softKeywords[s]
	return ok
}

// StringInfo describes the lexical shape of a string literal without decoding
// it.
type StringInfo struct {
	// Prefix is the prefix exactly as written, for example "r", "rb" or "Fr".
	// It is empty for unprefixed strings.
	Prefix string
	// Quote is the quote character, '\'' or '"'.
	Quote byte
	// Triple reports whether the literal uses three quotes.
	Triple bool
	// Raw reports whether escapes are literal (the r prefix is present).
	Raw bool
	// Bytes reports whether the literal is a bytes literal (the b prefix).
	Bytes bool
	// Unicode reports whether the literal carries the u prefix.
	Unicode bool
	// Format reports whether the literal is an f-string (the f prefix).
	Format bool
}

// Token is one lexical token.
type Token struct {
	// Kind classifies the token.
	Kind Kind
	// Text is the exact source spelling. For [KindFStringMiddle] it is the
	// literal chunk with doubled braces collapsed to one brace, as CPython's
	// tokenizer reports it; Range still covers the source bytes.
	Text string
	// Keyword is non-empty only for [KindName] tokens that are hard keywords.
	Keyword Keyword
	// Str describes the prefix and quote style of string and f-string tokens.
	// It is zero for other kinds.
	Str StringInfo
	// Range is the half-open byte range of the token in the source file.
	Range source.Range
}

// IsKeyword reports whether t is the hard keyword kw.
func (t Token) IsKeyword(kw Keyword) bool { return t.Kind == KindName && t.Keyword == kw }

// IsSoftKeyword reports whether t is a name whose text is a Python soft
// keyword.
func (t Token) IsSoftKeyword() bool { return t.Kind == KindName && IsSoftKeyword(t.Text) }

// IsLiteral reports whether t is a numeric or string literal.
func (t Token) IsLiteral() bool {
	switch t.Kind {
	case KindNumber, KindString, KindFStringStart, KindFStringMiddle, KindFStringEnd:
		return true
	default:
		return false
	}
}

// IsTrivia reports whether t is a comment or a non-logical newline. Trivia is
// retained in the stream so tools can reproduce layout, but the parser may
// skip it freely.
func (t Token) IsTrivia() bool { return t.Kind == KindComment || t.Kind == KindNL }

// String formats a token for debugging. It is not the stable golden format;
// use [Dump] for that.
func (t Token) String() string {
	text := t.Text
	if len(text) > 32 {
		text = text[:32] + "..."
	}
	return fmt.Sprintf("%s %q %s", t.Kind, text, t.Range)
}

// Result is the outcome of lexing one source file.
type Result struct {
	// Tokens covers the file from the first token through ENDMARKER.
	Tokens []Token
	// Diagnostics lists lexical problems in source order.
	Diagnostics []diagnostics.Diagnostic
}

// HasErrors reports whether the result contains at least one error diagnostic.
func (r Result) HasErrors() bool { return diagnostics.HasErrors(r.Diagnostics) }
