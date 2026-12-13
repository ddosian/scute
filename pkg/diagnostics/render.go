package diagnostics

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// RenderOptions controls [Render].
type RenderOptions struct {
	// Filename is used when a diagnostic does not carry its own filename.
	Filename string
	// Color enables ANSI colors. Callers should enable it only for terminals.
	Color bool
	// TabWidth is the number of spaces a tab is expanded to in the rendered
	// source excerpt. Zero means 4.
	TabWidth int
	// Context is the number of source lines shown before and after each
	// diagnostic. Zero shows only the lines covered by the span.
	Context int
}

const (
	ansiReset   = "\x1b[0m"
	ansiBoldRed = "\x1b[1;31m"
	ansiYellow  = "\x1b[1;33m"
	ansiCyan    = "\x1b[1;36m"
	ansiBlue    = "\x1b[1;34m"
)

func (o RenderOptions) tabWidth() int {
	if o.TabWidth <= 0 {
		return 4
	}
	return o.TabWidth
}

func (o RenderOptions) colorize(code, s string) string {
	if !o.Color {
		return s
	}
	return code + s + ansiReset
}

func severityColor(s Severity) string {
	switch s {
	case SeverityError:
		return ansiBoldRed
	case SeverityWarning:
		return ansiYellow
	default:
		return ansiCyan
	}
}

// Render writes human-readable, rustc-style diagnostics for ds.
//
// src must be the complete source text the spans refer to. Diagnostics with
// invalid spans are rendered without a source excerpt. Render does not mutate
// ds, and sorts its output deterministically.
//
// The rendered form is part of Scute's user interface; tests assert on it.
func Render(w io.Writer, src []byte, ds []Diagnostic, opts RenderOptions) error {
	if len(ds) == 0 {
		return nil
	}
	ordered := make([]Diagnostic, len(ds))
	copy(ordered, ds)
	Sort(ordered)

	starts := lineStarts(src)
	for i, d := range ordered {
		if i > 0 {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, renderOne(src, starts, d, opts)); err != nil {
			return err
		}
	}
	return nil
}

// HasErrors reports whether any diagnostic in ds has severity error.
func HasErrors(ds []Diagnostic) bool {
	for _, d := range ds {
		if d.Severity == SeverityError {
			return true
		}
	}
	return false
}

// lineStarts returns the byte offset of the first character of each line.
// The result always starts with 0 and includes a final empty line when the
// source ends with a newline, matching source.File's universal-newline
// numbering (LF, CRLF and lone CR).
func lineStarts(src []byte) []int {
	starts := []int{0}
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '\n':
			starts = append(starts, i+1)
		case '\r':
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			starts = append(starts, i+1)
		}
	}
	return starts
}

func renderOne(src []byte, starts []int, d Diagnostic, opts RenderOptions) string {
	var b strings.Builder

	label := d.Severity.String()
	if d.Code != CodeNone {
		label += "[" + d.Code.String() + "]"
	}
	b.WriteString(opts.colorize(severityColor(d.Severity), label))
	b.WriteString(": ")
	b.WriteString(d.Message)
	b.WriteByte('\n')

	file := d.Filename
	if file == "" {
		file = opts.Filename
	}

	if !d.Span.IsValid() {
		renderNotes(&b, d.Notes, opts)
		return b.String()
	}

	b.WriteString(" ")
	b.WriteString(opts.colorize(ansiBlue, "-->"))
	b.WriteString(" ")
	if file != "" {
		b.WriteString(file)
		b.WriteByte(':')
	}
	b.WriteString(d.Span.Start.String())
	b.WriteByte('\n')

	renderFrame(&b, src, starts, d, opts, file)
	renderNotes(&b, d.Notes, opts)
	return b.String()
}

func renderNotes(b *strings.Builder, notes []Note, opts RenderOptions) {
	for _, n := range notes {
		b.WriteString("  ")
		b.WriteString(opts.colorize(ansiCyan, "= note:"))
		b.WriteString(" ")
		b.WriteString(n.Message)
		if n.HasSpan && n.Span.IsValid() {
			b.WriteString(" (")
			b.WriteString(n.Span.String())
			b.WriteByte(')')
		}
		b.WriteByte('\n')
	}
}

func renderFrame(b *strings.Builder, src []byte, starts []int, d Diagnostic, opts RenderOptions, file string) {
	startLine := d.Span.Start.Line
	endLine := d.Span.End.Line
	if !d.Span.End.IsValid() {
		endLine = startLine
	}
	if endLine < startLine {
		endLine = startLine
	}
	first := startLine - opts.Context
	if first < 1 {
		first = 1
	}
	last := endLine + opts.Context
	if last > len(starts) {
		last = len(starts)
	}
	if startLine > len(starts) {
		// The span points past the end of the source (for example a missing
		// token at EOF on the last line). Nothing to excerpt.
		return
	}

	numWidth := len(strconv.Itoa(last))
	gutter := strings.Repeat(" ", numWidth)
	b.WriteString(gutter)
	b.WriteString(" ")
	b.WriteString(opts.colorize(ansiBlue, "|"))
	b.WriteByte('\n')

	for line := first; line <= last; line++ {
		text, ok := lineText(src, starts, line)
		if !ok {
			continue
		}
		display := expandTabs(text, opts.tabWidth())

		fmt.Fprintf(b, "%*d %s %s\n", numWidth, line, opts.colorize(ansiBlue, "|"), display)

		underline, ok := underlineFor(line, d.Span, text, opts.tabWidth())
		if !ok {
			continue
		}
		b.WriteString(gutter)
		b.WriteString(" ")
		b.WriteString(opts.colorize(ansiBlue, "|"))
		b.WriteByte(' ')
		b.WriteString(strings.Repeat(" ", underline.col))
		b.WriteString(opts.colorize(severityColor(d.Severity), strings.Repeat("^", underline.width)))
		b.WriteByte('\n')
	}

	if len(d.Notes) > 0 || opts.Context > 0 {
		b.WriteString(gutter)
		b.WriteString(" ")
		b.WriteString(opts.colorize(ansiBlue, "|"))
		b.WriteByte('\n')
	}
}

type underline struct {
	col   int // display columns before the caret
	width int // display columns of the caret run
}

// underlineFor computes the caret for one line of a (possibly multi-line)
// span. col is zero-based here because it is used as a padding count.
func underlineFor(line int, span Span, text []byte, tabWidth int) (underline, bool) {
	if line < span.Start.Line || line > span.End.Line {
		return underline{}, false
	}
	lineRunes := runeCount(text) + 1

	startCol := 1
	if line == span.Start.Line {
		startCol = span.Start.Column
	}
	if startCol < 1 {
		startCol = 1
	}

	// An empty span is an insertion point: exactly one caret, never an
	// underline reaching to the end of the line.
	endCol := startCol
	switch {
	case span.IsEmpty():
		// endCol already equals startCol; the width floor below makes the caret.
	case line == span.Start.Line && line == span.End.Line:
		endCol = span.End.Column
	case line == span.Start.Line:
		endCol = lineRunes
	case line == span.End.Line:
		endCol = span.End.Column
	default:
		endCol = lineRunes
	}
	if endCol <= startCol {
		endCol = startCol + 1
	}

	col := displayWidth(text, startCol-1, tabWidth)
	width := displayWidth(text, endCol-1, tabWidth) - col
	if width < 1 {
		width = 1
	}
	return underline{col: col, width: width}, true
}

// runeCount counts Unicode code points without allocating. utf8.RuneCount
// allocates for non-ASCII input on its slow path.
func runeCount(b []byte) int {
	n := 0
	for len(b) > 0 {
		_, size := utf8.DecodeRune(b)
		b = b[size:]
		n++
	}
	return n
}

// displayWidth returns the number of display columns occupied by the first n
// runes of text, expanding tabs to tabWidth spaces.
func displayWidth(text []byte, n, tabWidth int) int {
	width := 0
	runeIndex := 0
	for len(text) > 0 && runeIndex < n {
		r, size := utf8.DecodeRune(text)
		if r == '\t' {
			width += tabWidth
		} else {
			width++
		}
		text = text[size:]
		runeIndex++
	}
	return width
}

func expandTabs(text []byte, tabWidth int) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range string(text) {
		if r == '\t' {
			b.WriteString(strings.Repeat(" ", tabWidth))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// lineText returns line n (one-based), without its trailing newline or CR.
func lineText(src []byte, starts []int, n int) ([]byte, bool) {
	if n < 1 || n > len(starts) {
		return nil, false
	}
	start := starts[n-1]
	end := len(src)
	if n < len(starts) {
		end = starts[n] - 1 // drop '\n'
	}
	if end > start && src[end-1] == '\n' {
		end-- // last line may still carry its terminator
	}
	if end > start && src[end-1] == '\r' {
		end--
	}
	return src[start:end], true
}
