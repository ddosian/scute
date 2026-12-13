// Package optimizer implements deterministic, semantics-preserving
// transformations over Scute's verified IR.
//
// The package works exclusively on *ir.Program and never inspects the AST, the
// parser or a backend. Integer folding is deliberately limited to the 61-bit
// range the current native runtime represents; the rest of the pipeline is
// backend-agnostic. It never changes the meaning of a program: evaluation
// order, exception regions, source spans and the IR verifier's invariants are
// preserved by every pass.
//
// Optimize runs the default pipeline and calls ir.Verify after every pass, so a
// bug in a transformation is reported as an internal compiler error instead of
// reaching a code generator.
package optimizer

import (
	"fmt"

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

// DefaultPasses returns the default pipeline in deterministic order.
//
// Constant propagation runs after folding and is followed by another folding
// pass so constants discovered through local slots participate in folding.
// Control-flow simplification then exposes unreachable blocks, and dead code
// elimination removes them together with unused constants.
func DefaultPasses() []Pass {
	return []Pass{
		{Name: "constant-fold", Run: foldConstants},
		{Name: "constant-propagation", Run: propagateConstants},
		{Name: "constant-fold-again", Run: foldConstants},
		{Name: "control-flow-simplify", Run: simplifyControlFlow},
		{Name: "dead-code-elimination", Run: eliminateDeadCode},
	}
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
func Optimize(p *ir.Program) error {
	if p == nil {
		return fmt.Errorf("optimizer: nil program")
	}
	passes := DefaultPasses()
	limit := fixedPointLimit(p)
	for round := 0; ; round++ {
		if round > limit {
			return fmt.Errorf("optimizer: pipeline did not reach a fixed point after %d rounds", limit)
		}
		changes := 0
		for _, pass := range passes {
			n, err := pass.Run(p)
			if err != nil {
				return fmt.Errorf("optimizer: %s: %w", pass.Name, err)
			}
			changes += n
			if err := ir.Verify(p); err != nil {
				return fmt.Errorf("optimizer: %s produced invalid IR: %w", pass.Name, err)
			}
		}
		if changes == 0 {
			return nil
		}
	}
}

// fixedPointLimit bounds pipeline rounds by the number of IR units a pass can
// change. Every change either rewrites an instruction once (folding, load
// propagation, branch simplification), removes a block or region, or shortens
// a jump chain; the quadratic term covers worst-case jump threading.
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
	return units + blocks*blocks + 16
}
