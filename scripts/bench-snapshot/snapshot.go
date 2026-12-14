package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type sample struct {
	name        string
	iterations  int64
	nsPerOp     float64
	bytesPerOp  float64
	allocsPerOp float64
}

type headerInfo struct {
	goos   string
	goarch string
	cpu    string
}

var goMaxProcsSuffix = regexp.MustCompile(`-[0-9]+$`)

func parseBenchmarkOutput(data []byte) ([]sample, headerInfo, error) {
	var (
		samples []sample
		header  headerInfo
	)
	setHeader := func(field *string, value, name string) error {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil
		}
		if *field != "" && *field != value {
			return fmt.Errorf("conflicting %s headers in benchmark output: %q and %q", name, *field, value)
		}
		*field = value
		return nil
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case strings.HasPrefix(line, "goos:"):
			if err := setHeader(&header.goos, strings.TrimPrefix(line, "goos:"), "goos"); err != nil {
				return nil, headerInfo{}, err
			}
			continue
		case strings.HasPrefix(line, "goarch:"):
			if err := setHeader(&header.goarch, strings.TrimPrefix(line, "goarch:"), "goarch"); err != nil {
				return nil, headerInfo{}, err
			}
			continue
		case strings.HasPrefix(line, "cpu:"):
			if err := setHeader(&header.cpu, strings.TrimPrefix(line, "cpu:"), "cpu"); err != nil {
				return nil, headerInfo{}, err
			}
			continue
		}
		if !strings.HasPrefix(line, "Benchmark") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil, headerInfo{}, fmt.Errorf("malformed benchmark line: %q", line)
		}
		iterations, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, headerInfo{}, fmt.Errorf("malformed benchmark line: %q", line)
		}
		if len(fields) < 4 {
			return nil, headerInfo{}, fmt.Errorf("malformed benchmark line: %q", line)
		}
		name := goMaxProcsSuffix.ReplaceAllString(fields[0], "")
		if name == "" {
			return nil, headerInfo{}, fmt.Errorf("benchmark line has empty name: %q", line)
		}
		record := sample{name: name, iterations: iterations}
		gotNs := false
		for i := 2; i+1 < len(fields); i += 2 {
			value, err := strconv.ParseFloat(fields[i], 64)
			if err != nil {
				return nil, headerInfo{}, fmt.Errorf("malformed metric in benchmark line %q: %w", line, err)
			}
			switch fields[i+1] {
			case "ns/op":
				record.nsPerOp = value
				gotNs = true
			case "B/op":
				record.bytesPerOp = value
			case "allocs/op":
				record.allocsPerOp = value
			}
		}
		if !gotNs {
			return nil, headerInfo{}, fmt.Errorf("benchmark line has no ns/op metric: %q", line)
		}
		samples = append(samples, record)
	}
	if err := scanner.Err(); err != nil {
		return nil, headerInfo{}, fmt.Errorf("reading benchmark output: %w", err)
	}
	if len(samples) == 0 {
		return nil, headerInfo{}, errors.New("no benchmark records found in input")
	}
	return samples, header, nil
}

// aggregateSamples groups repeated runs of the same benchmark (for example with
// -count 3) and records the median of each metric in deterministic name order.
func aggregateSamples(samples []sample) []Benchmark {
	groups := make(map[string][]sample)
	for _, s := range samples {
		groups[s.name] = append(groups[s.name], s)
	}
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)

	benchmarks := make([]Benchmark, 0, len(names))
	for _, name := range names {
		group := groups[name]
		iterations := make([]float64, 0, len(group))
		ns := make([]float64, 0, len(group))
		bytes := make([]float64, 0, len(group))
		allocs := make([]float64, 0, len(group))
		for _, s := range group {
			iterations = append(iterations, float64(s.iterations))
			ns = append(ns, s.nsPerOp)
			bytes = append(bytes, s.bytesPerOp)
			allocs = append(allocs, s.allocsPerOp)
		}
		benchmarks = append(benchmarks, Benchmark{
			Name:        name,
			Iterations:  int64(math.Round(median(iterations))),
			Samples:     len(group),
			NsPerOp:     median(ns),
			BytesPerOp:  median(bytes),
			AllocsPerOp: median(allocs),
		})
	}
	return benchmarks
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

func encodeSnapshot(snapshot Snapshot) ([]byte, error) {
	encoded, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encoding snapshot: %w", err)
	}
	return append(encoded, '\n'), nil
}

func decodeSnapshot(data []byte) (*Snapshot, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var snapshot Snapshot
	if err := decoder.Decode(&snapshot); err != nil {
		return nil, fmt.Errorf("decoding snapshot: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("snapshot has trailing data")
	}
	if err := validateSnapshot(&snapshot); err != nil {
		return nil, err
	}
	return &snapshot, nil
}

func validateSnapshot(snapshot *Snapshot) error {
	if snapshot.SchemaVersion != schemaVersion {
		return fmt.Errorf("unsupported snapshot schema_version %d (want %d)", snapshot.SchemaVersion, schemaVersion)
	}
	meta := snapshot.Metadata
	if _, err := time.Parse("2006-01-02", meta.Date); err != nil {
		return fmt.Errorf("invalid metadata date %q (want YYYY-MM-DD)", meta.Date)
	}
	metaFields := []struct {
		name  string
		value string
	}{
		{"commit", meta.Commit},
		{"go_version", meta.GoVersion},
		{"goos", meta.GOOS},
		{"goarch", meta.GOARCH},
		{"cpu", meta.CPU},
		{"command", meta.Command},
	}
	for _, field := range metaFields {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("metadata %s is empty", field.name)
		}
	}
	if len(snapshot.Benchmarks) == 0 {
		return errors.New("snapshot contains no benchmarks")
	}
	seen := make(map[string]bool, len(snapshot.Benchmarks))
	for _, b := range snapshot.Benchmarks {
		if strings.TrimSpace(b.Name) == "" {
			return errors.New("snapshot contains a benchmark with an empty name")
		}
		if seen[b.Name] {
			return fmt.Errorf("snapshot contains duplicate benchmark %q", b.Name)
		}
		seen[b.Name] = true
		if b.Iterations < 1 {
			return fmt.Errorf("benchmark %q has invalid iterations %d", b.Name, b.Iterations)
		}
		if b.Samples < 1 {
			return fmt.Errorf("benchmark %q has invalid samples %d", b.Name, b.Samples)
		}
		metrics := []struct {
			name  string
			value float64
		}{
			{"ns_per_op", b.NsPerOp},
			{"bytes_per_op", b.BytesPerOp},
			{"allocs_per_op", b.AllocsPerOp},
		}
		for _, metric := range metrics {
			if math.IsNaN(metric.value) || math.IsInf(metric.value, 0) || metric.value < 0 {
				return fmt.Errorf("benchmark %q has invalid %s %v", b.Name, metric.name, metric.value)
			}
		}
	}
	return nil
}
