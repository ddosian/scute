// Package version exposes build metadata for the scute binary.
//
// The variables are intended to be set at link time:
//
//	go build -ldflags "-X github.com/ddosian/scute/internal/version.Version=0.1.0"
//
// When a link-time value is absent, package init falls back to Go build info
// (useful for `go install ...@vX.Y.Z`) and finally to development defaults.
package version

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

const (
	defaultVersion   = "0.0.0-dev"
	defaultCommit    = "none"
	defaultBuildDate = "unknown"
	shortCommitLen   = 12
)

// Build metadata. Link-time -X assignments take precedence; missing values are
// resolved from Go build info or the development defaults during init.
var (
	// Version is the semantic version of the build.
	Version string
	// Commit is the short Git commit hash, or "none".
	Commit string
	// BuildDate is the UTC build timestamp, or "unknown".
	BuildDate string
)

type metadata struct {
	version   string
	commit    string
	buildDate string
}

func init() {
	resolved := resolve(metadata{
		version:   Version,
		commit:    Commit,
		buildDate: BuildDate,
	}, readBuildInfo())
	Version = resolved.version
	Commit = resolved.commit
	BuildDate = resolved.buildDate
}

func readBuildInfo() *debug.BuildInfo {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil
	}
	return info
}

// resolve merges link-time metadata with Go build info. Link-time values win;
// empty fields fall back to build info and then to the development defaults.
func resolve(link metadata, info *debug.BuildInfo) metadata {
	out := link

	var mainVersion, vcsRevision, vcsTime string
	var vcsStamped bool
	if info != nil {
		mainVersion = info.Main.Version
		for _, setting := range info.Settings {
			if setting.Key == "vcs" || strings.HasPrefix(setting.Key, "vcs.") {
				vcsStamped = true
			}
			switch setting.Key {
			case "vcs.revision":
				vcsRevision = setting.Value
			case "vcs.time":
				vcsTime = setting.Value
			}
		}
		// Go 1.27+ synthesizes a VCS-derived version for local main-module
		// builds (Main.Sum is empty because the module was not downloaded).
		// Treat that as development metadata rather than a release version.
		if info.Main.Sum == "" && vcsStamped {
			mainVersion = ""
		}
	}

	if out.version == "" {
		out.version = fallbackVersion(mainVersion)
	}
	if out.commit == "" {
		out.commit = fallbackCommit(vcsRevision)
	}
	if out.buildDate == "" {
		out.buildDate = fallbackBuildDate(vcsTime)
	}
	return out
}

func fallbackVersion(buildInfoVersion string) string {
	v := strings.TrimSpace(buildInfoVersion)
	v = strings.TrimPrefix(v, "v")
	if v == "" || v == "(devel)" {
		return defaultVersion
	}
	return v
}

func fallbackCommit(revision string) string {
	rev := strings.TrimSpace(revision)
	if rev == "" {
		return defaultCommit
	}
	if len(rev) > shortCommitLen {
		return rev[:shortCommitLen]
	}
	return rev
}

func fallbackBuildDate(vcsTime string) string {
	t := strings.TrimSpace(vcsTime)
	if t == "" {
		return defaultBuildDate
	}
	return t
}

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
