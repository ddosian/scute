package compiler

import "github.com/ddosian/scute/internal/native"

// Target identifies a native executable target.
type Target = native.Target

// ParseTarget parses an os/arch target name. An empty name selects the host
// target.
func ParseTarget(spec string) (Target, error) {
	return native.ParseTarget(spec)
}

// HostTarget returns the target for the machine running Scute.
func HostTarget() Target {
	return native.HostTarget()
}

// SupportedTargets returns the native targets Scute can emit executables for.
func SupportedTargets() []Target {
	return native.SupportedTargets()
}
