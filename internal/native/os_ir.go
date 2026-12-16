package native

// osArity returns the fixed positional arity recorded on an os module function
// value. Optional parameters are still accepted by each binder at run time;
// the descriptor arity is the positional capacity used for bookkeeping.
func osArity(name string) int {
	switch name {
	case "getcwd", "environ":
		return 0
	case "chdir", "rmdir", "remove", "unlink", "listdir", "getenv":
		return 1
	case "mkdir":
		return 2
	case "rename", "replace", "putenv":
		return 2
	case "unsetenv", "stat":
		return 1
	default:
		return 1
	}
}
