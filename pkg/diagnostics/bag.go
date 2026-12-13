package diagnostics

import (
	"fmt"
)

// DefaultLimit is the number of diagnostics a [Bag] retains before it stops
// collecting and marks itself as truncated. Unbounded error accumulation is a
// denial-of-service risk on pathological input and produces unusable output.
const DefaultLimit = 100

// Bag accumulates diagnostics for one compilation unit.
//
// A Bag is not safe for concurrent use; each compilation unit is processed by
// one goroutine.
type Bag struct {
	filename  string
	limit     int
	items     []Diagnostic
	truncated bool
}

// NewBag returns an empty Bag for the named source file.
func NewBag(filename string) *Bag {
	return &Bag{filename: filename, limit: DefaultLimit}
}

// SetLimit changes the maximum number of diagnostics retained. A limit <= 0
// means unlimited. SetLimit must be called before adding diagnostics.
func (b *Bag) SetLimit(n int) {
	if n <= 0 {
		b.limit = 0
		return
	}
	b.limit = n
}

// Filename returns the display name associated with the bag.
func (b *Bag) Filename() string { return b.filename }

// Add records d, filling in the filename when it has none.
func (b *Bag) Add(d Diagnostic) {
	if b.limit > 0 && len(b.items) >= b.limit {
		if !b.truncated {
			b.truncated = true
			// Anchor the note at the last reported problem so it sorts with
			// it instead of jumping to the top of the output.
			span := Span{}
			if len(b.items) > 0 {
				span = b.items[len(b.items)-1].Span
			}
			b.items = append(b.items, Diagnostic{
				Filename: b.filename,
				Severity: SeverityNote,
				Code:     "limit",
				Message:  fmt.Sprintf("too many diagnostics; reporting at most %d", b.limit),
				Span:     span,
			})
		}
		return
	}
	if d.Filename == "" {
		d.Filename = b.filename
	}
	b.items = append(b.items, d)
}

// Errorf adds an error diagnostic.
func (b *Bag) Errorf(span Span, code Code, format string, args ...any) {
	b.Add(Diagnostic{
		Severity: SeverityError,
		Code:     code,
		Message:  fmt.Sprintf(format, args...),
		Span:     span,
	})
}

// Warnf adds a warning diagnostic.
func (b *Bag) Warnf(span Span, code Code, format string, args ...any) {
	b.Add(Diagnostic{
		Severity: SeverityWarning,
		Code:     code,
		Message:  fmt.Sprintf(format, args...),
		Span:     span,
	})
}

// Extend appends all of ds.
func (b *Bag) Extend(ds []Diagnostic) {
	for _, d := range ds {
		b.Add(d)
	}
}

// Len reports how many diagnostics are stored, including the truncation note.
func (b *Bag) Len() int { return len(b.items) }

// Truncated reports whether the limit was reached and further diagnostics were
// discarded.
func (b *Bag) Truncated() bool { return b.truncated }

// All returns a sorted copy of the collected diagnostics.
func (b *Bag) All() []Diagnostic {
	out := make([]Diagnostic, len(b.items))
	copy(out, b.items)
	Sort(out)
	return out
}

// Errors returns the collected diagnostics with severity error, sorted.
func (b *Bag) Errors() []Diagnostic {
	var out []Diagnostic
	for _, d := range b.items {
		if d.Severity == SeverityError {
			out = append(out, d)
		}
	}
	Sort(out)
	return out
}

// HasErrors reports whether at least one error was collected.
func (b *Bag) HasErrors() bool {
	for _, d := range b.items {
		if d.Severity == SeverityError {
			return true
		}
	}
	return false
}
