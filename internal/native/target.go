package native

import (
	"fmt"
	"runtime"
	"strings"
)

// Target identifies a native executable target using Go's GOOS/GOARCH names.
type Target struct {
	GOOS   string
	GOARCH string
}

// String returns the canonical os/arch spelling.
func (t Target) String() string {
	return t.GOOS + "/" + t.GOARCH
}

// IsHost reports whether the target matches the machine running Scute.
func (t Target) IsHost() bool {
	return t == HostTarget()
}

// HostTarget returns the target for the machine running Scute.
func HostTarget() Target {
	return Target{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
}

var supportedTargets = []Target{
	{GOOS: "darwin", GOARCH: "arm64"},
	{GOOS: "darwin", GOARCH: "amd64"},
	{GOOS: "linux", GOARCH: "arm64"},
	{GOOS: "linux", GOARCH: "amd64"},
	{GOOS: "windows", GOARCH: "amd64"},
	{GOOS: "windows", GOARCH: "arm64"},
}

// SupportedTargets returns the native targets Scute can emit executables for.
func SupportedTargets() []Target {
	targets := make([]Target, len(supportedTargets))
	copy(targets, supportedTargets)
	return targets
}

// ParseTarget parses an os/arch target name. An empty name selects the host
// target.
func ParseTarget(spec string) (Target, error) {
	if spec == "" {
		target := HostTarget()
		if !isSupportedTarget(target) {
			return Target{}, fmt.Errorf("native: host target %s is not supported (supported: %s)", target, supportedTargetList())
		}
		return target, nil
	}
	for _, target := range supportedTargets {
		if spec == target.String() {
			return target, nil
		}
	}
	return Target{}, fmt.Errorf("native: unsupported target %q (supported: %s)", spec, supportedTargetList())
}

func isSupportedTarget(target Target) bool {
	for _, candidate := range supportedTargets {
		if candidate == target {
			return true
		}
	}
	return false
}

func supportedTargetList() string {
	names := make([]string, len(supportedTargets))
	for i, target := range supportedTargets {
		names[i] = target.String()
	}
	return strings.Join(names, ", ")
}

func (t Target) runtimeName() string {
	return t.GOOS + "_" + t.GOARCH + ".s"
}

func (t Target) llvmTriple() string {
	switch t.String() {
	case "darwin/arm64":
		return "arm64-apple-macos11"
	case "darwin/amd64":
		return "x86_64-apple-macos11"
	case "linux/arm64":
		return "aarch64-unknown-linux-gnu"
	case "linux/amd64":
		return "x86_64-unknown-linux-gnu"
	case "windows/amd64":
		return "x86_64-pc-windows-msvc"
	case "windows/arm64":
		return "aarch64-pc-windows-msvc"
	default:
		return ""
	}
}
