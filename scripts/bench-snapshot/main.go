// Command bench-snapshot records and compares versioned Scute benchmark
// snapshots.
//
// A snapshot is a deterministic JSON document containing the host/toolchain
// metadata and the Go benchmark records for a deliberate measurement. Recording
// a snapshot runs the existing Go benchmarks (or converts existing `go test
// -bench` output); comparing two snapshots renders a deterministic Markdown
// regression table. Comparison is informational by default and only fails with
// -fail-on-regression.
//
// Use scripts/bench-snapshot.sh as the supported entry point. See
// docs/PERFORMANCE_TRACKING.md for the workflow and policy.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// schemaVersion is the snapshot format version. Incompatible changes bump
	// it; additive metadata fields can be introduced within a version.
	schemaVersion = 1

	defaultPackages  = "./internal/optimizer,./internal/native,./internal/lexer,./internal/source"
	defaultBenchTime = "1s"
)

// Snapshot is the versioned JSON representation of one deliberate benchmark
// measurement.
type Snapshot struct {
	SchemaVersion int         `json:"schema_version"`
	Metadata      Metadata    `json:"metadata"`
	Benchmarks    []Benchmark `json:"benchmarks"`
}

// Metadata records the environment and provenance needed to reproduce or
// interpret a snapshot. The date is explicit metadata, not a run timestamp.
type Metadata struct {
	Date      string `json:"date"`
	Commit    string `json:"commit"`
	GoVersion string `json:"go_version"`
	GOOS      string `json:"goos"`
	GOARCH    string `json:"goarch"`
	CPU       string `json:"cpu"`
	Command   string `json:"command"`
}

// Benchmark is one measured benchmark, keyed by its name with Go's trailing
// -GOMAXPROCS suffix stripped. When multiple samples were aggregated, Samples
// is their count and the metric fields are their median.
type Benchmark struct {
	Name        string  `json:"name"`
	Iterations  int64   `json:"iterations"`
	Samples     int     `json:"samples"`
	NsPerOp     float64 `json:"ns_per_op"`
	BytesPerOp  float64 `json:"bytes_per_op"`
	AllocsPerOp float64 `json:"allocs_per_op"`
}

func main() {
	code, err := execute(os.Args[1:], os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench-snapshot:", err)
	}
	if code != 0 {
		os.Exit(code)
	}
}

func execute(args []string, stdout, stderr io.Writer) (int, error) {
	if len(args) == 0 {
		usage(stderr)
		return 2, nil
	}
	switch args[0] {
	case "record":
		err := runRecord(args[1:], stdout, stderr)
		if errors.Is(err, flag.ErrHelp) {
			return 0, nil
		}
		if err != nil {
			return 1, err
		}
		return 0, nil
	case "compare":
		err := runCompare(args[1:], stdout, stderr)
		if errors.Is(err, flag.ErrHelp) {
			return 0, nil
		}
		if err != nil {
			return 1, err
		}
		return 0, nil
	case "-h", "--help", "help":
		usage(stdout)
		return 0, nil
	default:
		fmt.Fprintf(stderr, "bench-snapshot: unknown subcommand %q\n", args[0])
		usage(stderr)
		return 2, nil
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `usage: scripts/bench-snapshot.sh <command> [flags]

commands:
  record   run benchmarks (or parse existing output) and write a snapshot
  compare  compare two snapshots and render a Markdown regression table

Run "scripts/bench-snapshot.sh record -h" or "compare -h" for flags.
See docs/PERFORMANCE_TRACKING.md for schema, thresholds and policy.
`)
}

type recordOptions struct {
	root      string
	out       string
	from      string
	bench     string
	benchtime string
	count     int
	packages  string

	commit    string
	date      string
	goVersion string
	goos      string
	goarch    string
	cpu       string
	command   string
}

func runRecord(args []string, stdout, stderr io.Writer) error {
	var opts recordOptions
	fs := flag.NewFlagSet("bench-snapshot record", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.root, "root", "", "repository root (default: discovered from the working directory)")
	fs.StringVar(&opts.out, "out", "-", "snapshot file to write, or - for standard output")
	fs.StringVar(&opts.from, "from", "", "parse existing go test benchmark output instead of running benchmarks; - reads stdin")
	fs.StringVar(&opts.bench, "bench", ".", "benchmark pattern passed to go test -bench")
	fs.StringVar(&opts.benchtime, "benchtime", defaultBenchTime, "benchtime passed to go test")
	fs.IntVar(&opts.count, "count", 1, "number of samples per benchmark (median is recorded)")
	fs.StringVar(&opts.packages, "packages", defaultPackages, "comma- or space-separated package list")
	fs.StringVar(&opts.commit, "commit", "", "commit metadata override (default: git short HEAD)")
	fs.StringVar(&opts.date, "date", "", "measurement date YYYY-MM-DD (default: today in UTC)")
	fs.StringVar(&opts.goVersion, "go-version", "", "Go version metadata override (default: current runtime)")
	fs.StringVar(&opts.goos, "goos", "", "GOOS metadata override (default: parsed output or runtime)")
	fs.StringVar(&opts.goarch, "goarch", "", "GOARCH metadata override (default: parsed output or runtime)")
	fs.StringVar(&opts.cpu, "cpu", "", "CPU metadata override (default: parsed benchmark header)")
	fs.StringVar(&opts.command, "command", "", "exact benchmark command metadata override")
	fs.Usage = func() {
		fmt.Fprint(stderr, `usage: scripts/bench-snapshot.sh record [flags]

Runs Scute's Go benchmarks with -benchmem and writes a versioned JSON snapshot.
With -from FILE it parses existing go test benchmark output instead of running.
`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if opts.count < 1 {
		return errors.New("-count must be at least 1")
	}
	if opts.bench == "" || opts.benchtime == "" {
		return errors.New("-bench and -benchtime must not be empty")
	}

	root, err := resolveRoot(opts.root)
	if err != nil {
		return err
	}

	var (
		data       []byte
		command    string
		header     headerInfo
		samples    []sample
		parseError error
	)
	if opts.from != "" {
		if opts.from == "-" {
			data, err = io.ReadAll(os.Stdin)
			if err != nil {
				return fmt.Errorf("reading benchmark output from stdin: %w", err)
			}
		} else {
			data, err = os.ReadFile(opts.from)
			if err != nil {
				return fmt.Errorf("reading benchmark output: %w", err)
			}
		}
		if opts.command != "" {
			command = opts.command
		} else {
			command = "parsed from " + displayPath(opts.from)
		}
	} else {
		goArgs := []string{
			"test", "-run", "^$", "-bench", opts.bench, "-benchmem",
			"-count", strconv.Itoa(opts.count),
			"-benchtime", opts.benchtime,
		}
		goArgs = append(goArgs, splitPackages(opts.packages)...)
		command = commandString(goArgs)
		cmd := exec.Command("go", goArgs...)
		cmd.Dir = root
		var stdoutBuf, stderrBuf bytes.Buffer
		cmd.Stdout = &stdoutBuf
		cmd.Stderr = &stderrBuf
		if err := cmd.Run(); err != nil {
			output := strings.TrimSpace(stderrBuf.String() + stdoutBuf.String())
			if output != "" {
				return fmt.Errorf("running %s: %w\n%s", command, err, output)
			}
			return fmt.Errorf("running %s: %w", command, err)
		}
		data = stdoutBuf.Bytes()
	}
	samples, header, parseError = parseBenchmarkOutput(data)
	if parseError != nil {
		return parseError
	}

	metadata, err := buildMetadata(root, opts, header, command)
	if err != nil {
		return err
	}
	snapshot := Snapshot{
		SchemaVersion: schemaVersion,
		Metadata:      metadata,
		Benchmarks:    aggregateSamples(samples),
	}
	if err := validateSnapshot(&snapshot); err != nil {
		return fmt.Errorf("generated snapshot is invalid: %w", err)
	}
	encoded, err := encodeSnapshot(snapshot)
	if err != nil {
		return err
	}

	if opts.out == "-" {
		_, err = stdout.Write(encoded)
		return err
	}
	if dir := filepath.Dir(opts.out); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating snapshot directory: %w", err)
		}
	}
	if err := os.WriteFile(opts.out, encoded, 0o644); err != nil {
		return fmt.Errorf("writing snapshot: %w", err)
	}
	fmt.Fprintf(stderr, "bench-snapshot: wrote %s (%d benchmarks)\n", opts.out, len(snapshot.Benchmarks))
	return nil
}

func buildMetadata(root string, opts recordOptions, header headerInfo, command string) (Metadata, error) {
	date := opts.date
	if date == "" {
		date = time.Now().UTC().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return Metadata{}, fmt.Errorf("invalid -date %q (want YYYY-MM-DD)", date)
	}
	commit := opts.commit
	if commit == "" {
		commit = gitCommit(root)
	}
	goVersion := opts.goVersion
	if goVersion == "" {
		goVersion = runtime.Version()
	}
	goos := opts.goos
	if goos == "" {
		goos = header.goos
	}
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := opts.goarch
	if goarch == "" {
		goarch = header.goarch
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	cpu := opts.cpu
	if cpu == "" {
		cpu = header.cpu
	}
	if cpu == "" {
		cpu = "unknown"
	}
	if opts.command != "" {
		command = opts.command
	}
	return Metadata{
		Date:      date,
		Commit:    commit,
		GoVersion: goVersion,
		GOOS:      goos,
		GOARCH:    goarch,
		CPU:       cpu,
		Command:   command,
	}, nil
}

func splitPackages(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n'
	})
}

func commandString(args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, "go")
	for _, arg := range args {
		if arg == "" || strings.ContainsAny(arg, " \t\n'\"$`\\") {
			parts = append(parts, "'"+strings.ReplaceAll(arg, "'", `'\''`)+"'")
		} else {
			parts = append(parts, arg)
		}
	}
	return strings.Join(parts, " ")
}

// parseBenchmarkOutput parses Go benchmark lines and the per-package
// environment header emitted by `go test -bench`. Non-record lines are ignored;
// malformed benchmark records fail loudly instead of silently disappearing.
func resolveRoot(explicit string) (string, error) {
	if explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err != nil {
			return "", fmt.Errorf("resolving -root: %w", err)
		}
		if _, err := os.Stat(filepath.Join(abs, "go.mod")); err != nil {
			return "", fmt.Errorf("%s is not a repository root: %w", abs, err)
		}
		return abs, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("working directory: %w", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("could not find go.mod above the working directory; pass -root")
		}
		dir = parent
	}
}

func gitCommit(root string) string {
	out, err := exec.Command("git", "-C", root, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func displayPath(path string) string {
	if path == "-" {
		return "stdin"
	}
	return path
}
