// Package optimizer implements deterministic, semantics-preserving
// transformations over Scute's verified IR.
//
// The package works exclusively on *ir.Program and never inspects the AST, the
// parser or a backend. Folding covers exact arbitrary-precision integers up to
// the runtime's result-size bound, decoded string literals, and numeric
// operations whose Python semantics and exception contract match the runtime;
// the rest is left to the runtime. It never changes the meaning of a program:
// evaluation order, exception regions, source spans and the IR verifier's
// invariants are preserved by every pass.
//
// Optimize runs the default pipeline and calls ir.Verify after every pass, so a
// bug in a transformation is reported as an internal compiler error instead of
// reaching a code generator. Analyses are cached per optimisation run and
// explicitly invalidated when a pass mutates the IR; OptimizeWithTrace exposes a
// deterministic dump of every pass for inspection.
package optimizer

import (
	"fmt"
	"io"

	"github.com/ddosian/scute/internal/ir"
)

// Pass is one named IR transformation. Run returns the number of changes it
// made, which is useful for tests and debug output; a zero count means the pass
// did not fire.
type Pass struct {
	// Name identifies the pass in errors and diagnostics.
	Name string
	// Run applies the transformation.
	Run func(*ir.Program) (int, error)
}

// analysisPass is the internal form of a pass that shares one analysis cache
// with the rest of the pipeline. DefaultPasses wraps these for callers running
// a single pass in isolation.
type analysisPass struct {
	name string
	run  func(*ir.Program, *programAnalysis) (int, error)
}

func defaultPipeline() []analysisPass {
	return []analysisPass{
		{name: "constant-fold", run: foldConstantsWith},
		{name: "constant-propagation", run: propagateConstantsWith},
		{name: "constant-fold-again", run: foldConstantsWith},
		{name: "local-elimination", run: eliminateLocalsWith},
		{name: "inline", run: inlineFunctionsWith},
		{name: "control-flow-simplify", run: simplifyControlFlowWith},
		{name: "loop-rotation", run: rotateLoopsWith},
		{name: "dead-code-elimination", run: eliminateDeadCodeWith},
	}
}

// DefaultPasses returns the default pipeline in deterministic order. Each Pass
// runs with a fresh analysis cache, matching an isolated pass invocation.
//
// Constant propagation runs after folding and is followed by another folding
// pass so constants discovered through local slots participate in folding.
// Local elimination then removes dead ordinary-local stores and redundant
// loads, and exposes single-definition local function values as direct
// callees. Selective inlining expands bounded, non-raising direct calls;
// control-flow simplification cleans up the split blocks, loop rotation moves
// top-tested loop conditions to the bottom with a guarded first iteration, and
// dead code elimination removes unreachable blocks together with unused
// constants.
func DefaultPasses() []Pass {
	pipeline := defaultPipeline()
	passes := make([]Pass, 0, len(pipeline))
	for _, stage := range pipeline {
		stage := stage
		passes = append(passes, Pass{
			Name: stage.name,
			Run: func(p *ir.Program) (int, error) {
				return stage.run(p, newProgramAnalysis())
			},
		})
	}
	return passes
}

// Optimize applies the default pass pipeline to p and verifies the program
// after every pass. p must be a program previously accepted by ir.Verify; the
// driver verifies lowering output before calling this function.
//
// Rounds repeat until the pipeline reaches a fixed point, because a later pass
// can expose an opportunity for an earlier one (folding a constant can enable
// propagation, removing an unreachable block can simplify a join, and so on).
// The iteration bound is computed from the program size; exceeding it is a
// compiler bug, not a reason to silently stop optimising.
//
// Optimize is equivalent to OptimizeWithTrace(p, nil).
func Optimize(p *ir.Program) error {
	return OptimizeWithTrace(p, nil)
}

// OptimizeWithTrace behaves like Optimize and, when trace is non-nil, writes a
// deterministic record of every pass execution. For each round it records the
// 1-based round number and, for each pass in order, the pass name, change count
// and the verified IR dump after the pass. Output ends with a fixed-point
// summary line. There are no timestamps or map-dependent fields. A writer error
// aborts optimisation and is returned; a nil trace performs no trace work.
func OptimizeWithTrace(p *ir.Program, trace io.Writer) error {
	if p == nil {
		return fmt.Errorf("optimizer: nil program")
	}
	pipeline := defaultPipeline()
	analysis := newProgramAnalysis()
	limit := fixedPointLimit(p)
	for round := 0; ; round++ {
		if round > limit {
			return fmt.Errorf("optimizer: pipeline did not reach a fixed point after %d rounds", limit)
		}
		changes := 0
		if trace != nil {
			if err := writeTrace(trace, "round %d\n", round+1); err != nil {
				return err
			}
		}
		for _, pass := range pipeline {
			n, err := pass.run(p, analysis)
			if err != nil {
				return fmt.Errorf("optimizer: %s: %w", pass.name, err)
			}
			changes += n
			if n > 0 {
				analysis.invalidateAll()
			}
			if err := ir.Verify(p); err != nil {
				return fmt.Errorf("optimizer: %s produced invalid IR: %w", pass.name, err)
			}
			if trace != nil {
				if err := writeTrace(trace, "pass %s changes=%d\n--- ir begin ---\n%s--- ir end ---\n",
					pass.name, n, ir.Sprint(p)); err != nil {
					return err
				}
			}
		}
		if changes == 0 {
			if trace != nil {
				if err := writeTrace(trace, "fixed point reached in %d round(s)\n", round+1); err != nil {
					return err
				}
			}
			return nil
		}
	}
}

func writeTrace(w io.Writer, format string, args ...any) error {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return fmt.Errorf("optimizer: writing trace: %w", err)
	}
	return nil
}

// fixedPointLimit bounds pipeline rounds by the number of IR units a pass can
// change. Every change either rewrites an instruction once (folding, load
// propagation, branch simplification), removes an instruction, block or region
// (dead code and local elimination), consumes one call site through inlining
// (inlining never creates new call instructions or calls inside a callee),
// shortens a jump chain, or rotates a loop. Loop rotation duplicates one
// single-block condition header per rotated loop and may insert one guard block
// and a slot store/load pair, so instruction and block counts can at most
// roughly double; the doubled unit budget and the factor-four quadratic term
// cover worst-case jump threading over the grown CFG.
func fixedPointLimit(p *ir.Program) int {
	units := 1
	blocks := 0
	for _, fn := range p.Functions {
		blocks += len(fn.Blocks)
		units += len(fn.Regions)
		for _, block := range fn.Blocks {
			units += len(block.Instructions)
		}
	}
	return 2*units + 4*blocks*blocks + 16
}
