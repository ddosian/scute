package optimizer

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

func traceProgram() *testBuilder {
	b := newTestModule()
	sum := b.binary(b.entry, ir.BinaryAdd, b.constInt(b.entry, 1), b.constInt(b.entry, 2))
	b.ret(b.entry, sum.Results[0])
	return b
}

func TestOptimizeWithTraceIsDeterministicAndOrdered(t *testing.T) {
	t.Parallel()
	first := traceProgram()
	second := traceProgram()
	if err := ir.Verify(first.program); err != nil {
		t.Fatalf("first program is invalid: %v", err)
	}
	if err := ir.Verify(second.program); err != nil {
		t.Fatalf("second program is invalid: %v", err)
	}

	var firstTrace, secondTrace strings.Builder
	if err := OptimizeWithTrace(first.program, &firstTrace); err != nil {
		t.Fatalf("OptimizeWithTrace first: %v", err)
	}
	if err := OptimizeWithTrace(second.program, &secondTrace); err != nil {
		t.Fatalf("OptimizeWithTrace second: %v", err)
	}
	if firstTrace.String() != secondTrace.String() {
		t.Fatalf("trace output is not deterministic:\n--- first ---\n%s\n--- second ---\n%s",
			firstTrace.String(), secondTrace.String())
	}
	if got, want := ir.Sprint(first.program), ir.Sprint(second.program); got != want {
		t.Fatalf("optimised IR differs between traced runs:\n--- first ---\n%s\n--- second ---\n%s", got, want)
	}

	trace := firstTrace.String()
	wantPasses := []string{
		"constant-fold changes=1",
		"constant-propagation changes=0",
		"constant-fold-again changes=0",
		"local-elimination changes=0",
		"inline changes=0",
		"control-flow-simplify changes=0",
		"loop-rotation changes=0",
		"dead-code-elimination changes=2",
		"constant-fold changes=0",
		"constant-propagation changes=0",
		"constant-fold-again changes=0",
		"local-elimination changes=0",
		"inline changes=0",
		"control-flow-simplify changes=0",
		"loop-rotation changes=0",
		"dead-code-elimination changes=0",
	}
	var gotPasses, gotRounds []string
	for _, line := range strings.Split(trace, "\n") {
		switch {
		case strings.HasPrefix(line, "pass "):
			rest := strings.TrimPrefix(line, "pass ")
			name, counts, ok := strings.Cut(rest, " ")
			if !ok || !strings.HasPrefix(counts, "changes=") {
				t.Fatalf("malformed pass trace line %q", line)
			}
			gotPasses = append(gotPasses, name+" "+counts)
		case strings.HasPrefix(line, "round "):
			gotRounds = append(gotRounds, line)
		}
	}
	if !slices.Equal(gotPasses, wantPasses) {
		t.Errorf("trace passes = %q, want %q", gotPasses, wantPasses)
	}
	if !slices.Equal(gotRounds, []string{"round 1", "round 2"}) {
		t.Errorf("trace rounds = %q, want [round 1 round 2]", gotRounds)
	}
	if got := strings.Count(trace, "--- ir begin ---"); got != len(wantPasses) {
		t.Errorf("IR begin markers = %d, want %d", got, len(wantPasses))
	}
	if got := strings.Count(trace, "--- ir end ---"); got != len(wantPasses) {
		t.Errorf("IR end markers = %d, want %d", got, len(wantPasses))
	}
	if !strings.Contains(trace, "CONST Int 3") {
		t.Errorf("trace does not contain the folded IR:\n%s", trace)
	}
	if !strings.HasSuffix(trace, "fixed point reached in 2 round(s)\n") {
		t.Errorf("trace does not end with a fixed-point summary:\n%s", trace)
	}
}

func TestOptimizeWithTraceNilAndWriterMatchOptimize(t *testing.T) {
	t.Parallel()
	plain := chainProgram()
	nilTrace := chainProgram()
	withTrace := chainProgram()
	if err := Optimize(plain.program); err != nil {
		t.Fatalf("Optimize: %v", err)
	}
	if err := OptimizeWithTrace(nilTrace.program, nil); err != nil {
		t.Fatalf("OptimizeWithTrace(nil): %v", err)
	}
	var buf strings.Builder
	if err := OptimizeWithTrace(withTrace.program, &buf); err != nil {
		t.Fatalf("OptimizeWithTrace(writer): %v", err)
	}
	if buf.Len() == 0 {
		t.Fatal("OptimizeWithTrace wrote no trace output")
	}
	want := ir.Sprint(plain.program)
	if got := ir.Sprint(nilTrace.program); got != want {
		t.Errorf("nil trace changed Optimize result:\n--- Optimize ---\n%s\n--- traced ---\n%s", want, got)
	}
	if got := ir.Sprint(withTrace.program); got != want {
		t.Errorf("traced Optimize changed result:\n--- Optimize ---\n%s\n--- traced ---\n%s", want, got)
	}
}

func TestOptimizeWithTraceRejectsNilProgram(t *testing.T) {
	t.Parallel()
	var buf strings.Builder
	if err := OptimizeWithTrace(nil, &buf); err == nil {
		t.Fatal("OptimizeWithTrace accepted a nil program")
	}
	if buf.Len() != 0 {
		t.Errorf("trace was written for a rejected program: %q", buf.String())
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestOptimizeWithTraceReturnsWriterError(t *testing.T) {
	t.Parallel()
	want := errors.New("trace sink failed")
	b := chainProgram()
	err := OptimizeWithTrace(b.program, failingWriter{err: want})
	if err == nil {
		t.Fatal("OptimizeWithTrace ignored a trace write error")
	}
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want wrapping %v", err, want)
	}
}
