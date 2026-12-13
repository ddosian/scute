package optimizer

import "errors"

// errNilProgram is returned by a pass that receives no program. The public
// Optimize entry point checks this first; the sentinel keeps pass functions
// individually safe when tests call them directly.
var errNilProgram = errors.New("nil program")
