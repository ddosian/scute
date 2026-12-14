// Package source loads Python source text and translates byte offsets into
// diagnostics positions.
//
// A [File] owns the immutable source bytes and a line index. Compiler stages
// work with byte offsets internally and convert to [diagnostics.Position] only
// when reporting a problem, which keeps the hot paths free of line bookkeeping
// while preserving accurate user-facing locations.
package source

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/ddosian/scute/pkg/diagnostics"
)

// Diagnostic codes produced by this package.
const (
	// CodeInvalidUTF8 reports source bytes that are not valid UTF-8.
	CodeInvalidUTF8 diagnostics.Code = "SRC001"
	// CodeNULByte reports a NUL byte in the source, which CPython rejects.
	CodeNULByte diagnostics.Code = "SRC002"
	// CodeUnsupportedEncoding reports a PEP 263 coding cookie that names an
	// encoding other than UTF-8, which Scute does not support yet.
	CodeUnsupportedEncoding diagnostics.Code = "SRC003"
)

// utf8BOM is the byte order mark CPython accepts at the start of a UTF-8
// source file. It is stripped from the text Scute compiles so that offsets
// refer to real source characters.
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// File is a loaded Python source file.
//
// The zero value is not usable; use [Load] or [FromBytes].
type File struct {
	name   string
	path   string
	text   []byte
	lines  []int // byte offset of the start of each line
	hadBOM bool
}

// Range is a half-open range of byte offsets into a File's text: [Start, End).
//
// Tokens and AST nodes carry Ranges rather than line/column positions. Byte
// offsets are compact, copy cheaply, and avoid duplicating line bookkeeping in
// every node. Line and column numbers are derived with [File.Span] when a
// diagnostic is rendered. See ADR-0002.
type Range struct {
	Start int
	End   int
}

// IsEmpty reports whether the range covers no bytes.
func (r Range) IsEmpty() bool { return r.Start == r.End }

// Len returns the number of bytes covered by the range. Malformed reversed
// ranges report zero.
func (r Range) Len() int {
	if r.End < r.Start {
		return 0
	}
	return r.End - r.Start
}

// String formats the range as "start:end" byte offsets.
func (r Range) String() string { return fmt.Sprintf("%d:%d", r.Start, r.End) }

// Load reads the file at path. The path is used as the display name.
//
// Load performs I/O, BOM handling and line indexing. Encoding validation is
// separate so callers can choose whether to compile or merely display the
// file: call [File.Validate] for source diagnostics.
//
// The returned error is a plain I/O error and is meant to be reported by the
// caller as an operational failure, not as a compiler diagnostic.
func Load(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	f := FromBytes(path, data)
	f.path = path
	return f, nil
}

// FromBytes builds a File from in-memory source. The slice is copied, so the
// caller may reuse it afterwards.
func FromBytes(name string, src []byte) *File {
	text := make([]byte, len(src))
	copy(text, src)
	f := &File{name: name, text: text}
	if bytes.HasPrefix(text, utf8BOM) {
		f.text = text[len(utf8BOM):]
		f.hadBOM = true
	}
	f.lines = buildLineIndex(f.text)
	return f
}

// Name returns the display name passed to Load or FromBytes.
func (f *File) Name() string { return f.name }

// Path returns the filesystem path, or an empty string for in-memory sources.
func (f *File) Path() string { return f.path }

// Text returns the source text with any UTF-8 BOM removed. The returned slice
// must not be modified.
func (f *File) Text() []byte { return f.text }

// Len returns the length of the source text in bytes.
func (f *File) Len() int { return len(f.text) }

// HadBOM reports whether the source started with a UTF-8 byte order mark.
func (f *File) HadBOM() bool { return f.hadBOM }

// NumLines returns the number of lines in the source, including a final empty
// line when the text ends with a newline.
func (f *File) NumLines() int { return len(f.lines) }

// LineStarts returns a copy of the byte offset of each physical line's start.
// Element i is the start of line i+1. Consumers that must map offsets to lines
// without holding the file — generated code carrying runtime line metadata, for
// example — can binary search the returned slice. A copy is returned so the
// file's index cannot be mutated through it.
func (f *File) LineStarts() []int {
	return append([]int(nil), f.lines...)
}

// Position converts a byte offset into a source position. Offsets outside the
// file are clamped to the nearest valid position, which keeps diagnostics
// rendering safe for buggy offsets.
func (f *File) Position(offset int) diagnostics.Position {
	if offset < 0 {
		offset = 0
	}
	if offset > len(f.text) {
		offset = len(f.text)
	}
	line := sort.Search(len(f.lines), func(i int) bool {
		return f.lines[i] > offset
	})
	// line is the number of line starts <= offset, so it is one-based.
	start := f.lines[line-1]
	column := runeCount(f.text[start:offset]) + 1
	return diagnostics.Position{Offset: offset, Line: line, Column: column}
}

// runeCount counts Unicode code points without allocating. utf8.RuneCount
// allocates for non-ASCII input on the slow path, which matters because
// Position is called while reporting invalid source full of arbitrary bytes.
func runeCount(b []byte) int {
	n := 0
	for len(b) > 0 {
		_, size := utf8.DecodeRune(b)
		b = b[size:]
		n++
	}
	return n
}

// Span converts a half-open byte range into a span.
func (f *File) Span(start, end int) diagnostics.Span {
	if end < start {
		start, end = end, start
	}
	return diagnostics.Span{Start: f.Position(start), End: f.Position(end)}
}

// DiagnosticSpan converts a token or AST range into a diagnostic span.
func (f *File) DiagnosticSpan(r Range) diagnostics.Span { return f.Span(r.Start, r.End) }

// LineBounds returns the byte range of line n (one-based), excluding the line
// terminator.
func (f *File) LineBounds(n int) (start, end int, ok bool) {
	if n < 1 || n > len(f.lines) {
		return 0, 0, false
	}
	start = f.lines[n-1]
	end = len(f.text)
	if n < len(f.lines) {
		end = f.lines[n] - 1
	}
	if end > start && f.text[end-1] == '\n' {
		end--
	}
	if end > start && f.text[end-1] == '\r' {
		end--
	}
	return start, end, true
}

// Validate checks the source for encoding problems that every consumer would
// otherwise have to handle. It returns at most diagnostics.DefaultLimit error
// diagnostics in source order, followed by a truncation note when more were
// found. Bounding the result is necessary: arbitrary binary input can contain
// a diagnostic-worthy byte at every offset.
func (f *File) Validate() []diagnostics.Diagnostic {
	return f.ValidateLimit(diagnostics.DefaultLimit)
}

// ValidateLimit is [File.Validate] with an explicit error limit. A limit <= 0
// uses diagnostics.DefaultLimit. Positions are tracked incrementally so
// validation is linear even for a single very long line.
func (f *File) ValidateLimit(limit int) []diagnostics.Diagnostic {
	if limit <= 0 {
		limit = diagnostics.DefaultLimit
	}

	// A PEP 263 cookie that asks for a non-UTF-8 encoding is refused with one
	// precise diagnostic instead of a flood of invalid-UTF-8 errors caused by
	// decoding the file with the wrong codec.
	if d, ok := f.unsupportedEncoding(); ok {
		return []diagnostics.Diagnostic{d}
	}

	var ds []diagnostics.Diagnostic
	truncated := false
	line, col := 1, 1

	add := func(offset int, code diagnostics.Code, message, note string) {
		if len(ds) >= limit {
			truncated = true
			return
		}
		ds = append(ds, diagnostics.Diagnostic{
			Filename: f.name,
			Severity: diagnostics.SeverityError,
			Code:     code,
			Message:  message,
			Span: diagnostics.Span{
				Start: diagnostics.Position{Offset: offset, Line: line, Column: col},
				End:   diagnostics.Position{Offset: offset + 1, Line: line, Column: col + 1},
			},
			Notes: []diagnostics.Note{{Message: note}},
		})
	}

	for i := 0; i < len(f.text) && !truncated; {
		b := f.text[i]
		switch {
		case b == 0:
			add(i, CodeNULByte,
				"source code cannot contain null bytes",
				"CPython rejects source files containing NUL characters")
			i++
			col++
		case b == '\n':
			i++
			line++
			col = 1
		case b == '\r':
			// Universal newlines: CRLF is one terminator, lone CR another.
			i++
			if i < len(f.text) && f.text[i] == '\n' {
				i++
			}
			line++
			col = 1
		default:
			r, size := utf8.DecodeRune(f.text[i:])
			if r == utf8.RuneError && size == 1 {
				add(i, CodeInvalidUTF8,
					fmt.Sprintf("invalid UTF-8 byte 0x%02X", b),
					"Python source must be valid UTF-8 unless a PEP 263 encoding declaration is used (not yet supported)")
				i++
				col++
				continue
			}
			i += size
			col++
		}
	}

	if truncated {
		span := diagnostics.Span{}
		if len(ds) > 0 {
			span = ds[len(ds)-1].Span
		}
		ds = append(ds, diagnostics.Diagnostic{
			Filename: f.name,
			Severity: diagnostics.SeverityNote,
			Code:     "limit",
			Message:  fmt.Sprintf("too many diagnostics; reporting at most %d", limit),
			Span:     span,
		})
	}
	return ds
}

// unsupportedEncoding finds a PEP 263 coding cookie in the first two lines and
// reports it when it names an encoding Scute cannot read. UTF-8 spellings and
// files without a cookie are accepted.
func (f *File) unsupportedEncoding() (diagnostics.Diagnostic, bool) {
	name, r, ok := f.codingCookie()
	if !ok {
		return diagnostics.Diagnostic{}, false
	}
	normalized := strings.ToLower(strings.ReplaceAll(name, "_", "-"))
	switch normalized {
	case "utf-8", "utf8", "utf-8-sig":
		return diagnostics.Diagnostic{}, false
	}
	return diagnostics.Diagnostic{
		Filename: f.name,
		Severity: diagnostics.SeverityError,
		Code:     CodeUnsupportedEncoding,
		Message:  fmt.Sprintf("unsupported source encoding %q", name),
		Span:     f.DiagnosticSpan(r),
		Notes: []diagnostics.Note{{
			Message: "Scute reads Python source as UTF-8 only; PEP 263 encodings other than UTF-8 are not implemented yet",
		}},
	}, true
}

// codingCookie implements the PEP 263 declaration rule closely enough to
// classify a file: a comment on the first or second physical line matching
//
//	^[ \t\f]*#.*?coding[:=][ \t]*([-_.a-zA-Z0-9]+)
//
// The second line is only considered when the first is blank or a comment.
func (f *File) codingCookie() (name string, r Range, ok bool) {
	line1Start, line1End, haveLine1 := f.LineBounds(1)
	for line := 1; line <= 2; line++ {
		start, end, ok := f.LineBounds(line)
		if !ok {
			return "", Range{}, false
		}
		if line == 2 {
			if !haveLine1 {
				return "", Range{}, false
			}
			first := bytes.TrimLeft(f.text[line1Start:line1End], " \t\f")
			if len(first) != 0 && first[0] != '#' {
				return "", Range{}, false
			}
		}
		text := f.text[start:end]
		trimmed := bytes.TrimLeft(text, " \t\f")
		if len(trimmed) == 0 || trimmed[0] != '#' {
			continue
		}
		if nameStart, nameEnd, found := findCodingCookie(trimmed); found {
			base := start + len(text) - len(trimmed)
			return string(trimmed[nameStart:nameEnd]), Range{Start: base + nameStart, End: base + nameEnd}, true
		}
	}
	return "", Range{}, false
}

// findCodingCookie locates the encoding name in a comment line.
func findCodingCookie(comment []byte) (start, end int, ok bool) {
	const marker = "coding"
	for i := 0; i+len(marker) < len(comment); i++ {
		if string(comment[i:i+len(marker)]) != marker {
			continue
		}
		j := i + len(marker)
		if j >= len(comment) || comment[j] != ':' && comment[j] != '=' {
			continue
		}
		j++
		for j < len(comment) && (comment[j] == ' ' || comment[j] == '\t') {
			j++
		}
		start = j
		for j < len(comment) && isEncodingNameByte(comment[j]) {
			j++
		}
		if j > start {
			return start, j, true
		}
	}
	return 0, 0, false
}

// isEncodingNameByte reports whether b can appear in a PEP 263 encoding name.
func isEncodingNameByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' ||
		b >= '0' && b <= '9' || b == '-' || b == '_' || b == '.'
}

// buildLineIndex records the start offset of every line. Python source uses
// universal newlines: LF, CRLF and lone CR all terminate a line. A trailing
// newline starts a final empty line, which makes an offset at end-of-file map
// to the line after the last content line, where the tokenizer's ENDMARKER
// sits.
func buildLineIndex(text []byte) []int {
	lines := []int{0}
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\n':
			lines = append(lines, i+1)
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			lines = append(lines, i+1)
		}
	}
	return lines
}
