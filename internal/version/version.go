// Package version exposes build metadata for the scute binary.
//
// The variables are intended to be set at link time:
//
//	go build -ldflags "-X github.com/ddosian/scute/internal/version.Version=0.1.0"
//
// When they are not set, the defaults describe a development build.
package version

import (
	"fmt"
	"runtime"
)

// Build metadata. Override with -ldflags at build time.
var (
	// Version is the semantic version of the build.
	Version = "0.0.0-dev"
	// Commit is the short Git commit hash, or "none".
	Commit = "none"
	// BuildDate is the UTC build timestamp, or "unknown".
	BuildDate = "unknown"
)

// Short returns the one-line human-readable version, such as
// "scute 0.0.0-dev".
func Short() string { return "scute " + Version }

// GoToolchain returns the Go runtime description, such as
// "go1.24.0 darwin/arm64".
func GoToolchain() string {
	return fmt.Sprintf("%s %s/%s", runtime.Version(), runtime.GOOS, runtime.GOARCH)
}

// String returns detailed build information, one field per line.
func String() string {
	return fmt.Sprintf(
		"%s\ncommit:  %s\nbuilt:   %s\ngo:      %s\n",
		Short(), Commit, BuildDate, GoToolchain(),
	)
}
