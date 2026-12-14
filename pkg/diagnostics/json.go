package diagnostics

import (
	"encoding/json"
	"io"
)

// JSONSchema names Scute's machine-readable diagnostics envelope. Consumers
// can use it to reject output from an incompatible producer.
const JSONSchema = "scute.diagnostics"

// JSONSchemaVersion is the version of the JSON diagnostics schema emitted by
// [RenderJSON].
const JSONSchemaVersion = 1

// JSONOptions controls [RenderJSON].
type JSONOptions struct {
	// Filename is used when a diagnostic does not carry its own filename.
	Filename string
}

type jsonEnvelope struct {
	Schema      string           `json:"schema"`
	Version     int              `json:"version"`
	Diagnostics []jsonDiagnostic `json:"diagnostics"`
}

type jsonDiagnostic struct {
	File     string     `json:"file"`
	Severity string     `json:"severity"`
	Code     string     `json:"code"`
	Message  string     `json:"message"`
	Range    *jsonRange `json:"range"`
	Notes    []jsonNote `json:"notes"`
}

type jsonNote struct {
	Message string     `json:"message"`
	Range   *jsonRange `json:"range"`
}

type jsonRange struct {
	Start jsonPosition `json:"start"`
	End   jsonPosition `json:"end"`
}

type jsonPosition struct {
	Offset int `json:"offset"`
	Line   int `json:"line"`
	Column int `json:"column"`
}

// RenderJSON writes a deterministic machine-readable envelope for ds.
//
// The envelope carries a schema name and version so consumers can pin the
// format. Diagnostics are sorted with [Sort], exactly as in [Render], and each
// item carries its file, severity, code, message, byte/line/column range and
// attached notes. An empty slice of diagnostics still produces a complete
// envelope with an empty array. Ranges that are not valid are encoded as null.
// RenderJSON does not mutate ds and does not include colors, source excerpts
// or any build metadata.
func RenderJSON(w io.Writer, ds []Diagnostic, opts JSONOptions) error {
	ordered := make([]Diagnostic, len(ds))
	copy(ordered, ds)
	Sort(ordered)

	envelope := jsonEnvelope{
		Schema:      JSONSchema,
		Version:     JSONSchemaVersion,
		Diagnostics: make([]jsonDiagnostic, 0, len(ordered)),
	}
	for _, d := range ordered {
		file := d.Filename
		if file == "" {
			file = opts.Filename
		}
		item := jsonDiagnostic{
			File:     file,
			Severity: d.Severity.String(),
			Code:     d.Code.String(),
			Message:  d.Message,
			Range:    jsonRangeFor(d.Span),
			Notes:    make([]jsonNote, 0, len(d.Notes)),
		}
		for _, note := range d.Notes {
			jn := jsonNote{Message: note.Message}
			if note.HasSpan {
				jn.Range = jsonRangeFor(note.Span)
			}
			item.Notes = append(item.Notes, jn)
		}
		envelope.Diagnostics = append(envelope.Diagnostics, item)
	}

	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(envelope)
}

func jsonRangeFor(span Span) *jsonRange {
	if !span.IsValid() {
		return nil
	}
	start := jsonPosition{
		Offset: span.Start.Offset,
		Line:   span.Start.Line,
		Column: span.Start.Column,
	}
	end := jsonPosition{Offset: span.Start.Offset, Line: span.Start.Line, Column: span.Start.Column}
	if span.End.IsValid() {
		end = jsonPosition{
			Offset: span.End.Offset,
			Line:   span.End.Line,
			Column: span.End.Column,
		}
	}
	return &jsonRange{Start: start, End: end}
}
