package lexer

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/source"
)

// Dump formats tokens as one deterministic line per token, for golden tests
// and debugging:
//
//	<start line>:<start col>-<end line>:<end col> <KIND> <quoted text>
//
// Columns are one-based Unicode code-point columns, like diagnostics. Byte
// offsets are omitted so the dump stays readable; use the token ranges in code
// when offsets matter.
func Dump(file *source.File, tokens []Token) string {
	var b strings.Builder
	for _, tok := range tokens {
		start := file.Position(tok.Range.Start)
		end := file.Position(tok.Range.End)
		fmt.Fprintf(&b, "%d:%d-%d:%d %s %q", start.Line, start.Column, end.Line, end.Column, tok.Kind, tok.Text)
		if tok.Keyword != "" {
			fmt.Fprintf(&b, " keyword=%s", tok.Keyword)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
