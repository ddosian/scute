package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// workPackage is one Phase 7 work package and the differential fixtures that
// provide its acceptance evidence.
//
// A package with no fixtures is a gap, not a pass. The report renders it as
// "no fixtures", and Evidence must explain precisely why no fixture family
// exists yet.
type workPackage struct {
	ID       string
	Title    string
	Fixtures []string
	Evidence string
}

// phase7Packages is the checked-in manifest of Phase 7 work packages P7.00 to
// P7.34. It maps each package to the execution fixtures under tests/fixtures
// that measure it. Counts in the conformance report are derived from these
// mappings and the harness results; a mapping is never a claim that the
// package is complete.
//
// Every fixture must be mapped to at least one package, and a fixture may be
// shared only when it is listed in intentionalSharedFixtures. The manifest is
// validated by the report tool and by tests so that a new fixture cannot land
// without a work-package owner.
var phase7Packages = []workPackage{
	{
		ID:    "P7.00",
		Title: "Native container baseline",
		Fixtures: []string{
			"semantics/arithmetic.py",
			"semantics/native_basics.py",
			"semantics/native_builtin_iteration.py",
			"semantics/native_builtins.py",
			"semantics/native_comprehensions.py",
			"semantics/native_container_repr.py",
			"semantics/native_conversions.py",
			"semantics/native_dict_comprehensions.py",
			"semantics/native_dict_methods.py",
			"semantics/native_dicts.py",
			"semantics/native_floats.py",
			"semantics/native_fstrings.py",
			"semantics/native_fstring_literals.py",
			"semantics/native_iteration.py",
			"semantics/native_list_methods.py",
			"semantics/native_lists.py",
			"semantics/native_ordering_union_slices.py",
			"semantics/native_ranges.py",
			"semantics/native_set_methods.py",
			"semantics/native_sets.py",
			"semantics/native_slicing.py",
			"semantics/native_sorted.py",
			"semantics/native_str_methods.py",
			"semantics/native_string_indexing.py",
			"semantics/native_string_literals.py",
			"semantics/native_string_ops.py",
			"semantics/native_tuples.py",
			"semantics/native_unpacking.py",
			"semantics/strings.py",
		},
		Evidence: "baseline `native_*` container fixtures; allocator, ordering and union unit tests",
	},
	{
		ID:       "P7.01",
		Title:    "Function values and indirect calls",
		Fixtures: []string{"semantics/native_function_values.py"},
		Evidence: "`native_function_values.py`; function-value runtime tests",
	},
	{
		ID:       "P7.02",
		Title:    "Cells, closures and nonlocal",
		Fixtures: []string{"semantics/native_closures.py", "semantics/scoping.py"},
		Evidence: "`native_closures.py`, `scoping.py`; cell and closure runtime tests",
	},
	{
		ID:       "P7.03",
		Title:    "Full indirect call binding",
		Fixtures: []string{"semantics/native_defaults.py", "semantics/native_kwargs.py", "semantics/native_varargs.py"},
		Evidence: "default, keyword and varargs fixtures; indirect-call binder tests",
	},
	{
		ID:       "P7.04a",
		Title:    "Function and class decorators",
		Fixtures: []string{"semantics/native_decorators.py"},
		Evidence: "`native_decorators.py`; decorator runtime tests",
	},
	{
		ID:       "P7.04b",
		Title:    "Descriptor-correct class decorators",
		Fixtures: []string{"semantics/native_decorator_descriptors.py"},
		Evidence: "`native_decorator_descriptors.py`; descriptor-decorator tests",
	},
	{
		ID:       "P7.05",
		Title:    "Type and instance core",
		Fixtures: []string{"semantics/native_classes_core.py"},
		Evidence: "`native_classes_core.py`; class runtime tests",
	},
	{
		ID:       "P7.06",
		Title:    "Methods and bound methods",
		Fixtures: []string{"semantics/native_methods.py"},
		Evidence: "`native_methods.py`; method runtime tests",
	},
	{
		ID:       "P7.07",
		Title:    "Attribute protocol and descriptors",
		Fixtures: []string{"semantics/native_descriptors.py"},
		Evidence: "`native_descriptors.py`; descriptor, property and slot tests",
	},
	{
		ID:       "P7.08",
		Title:    "Inheritance, C3 MRO and super()",
		Fixtures: []string{"semantics/native_inheritance.py", "semantics/classes.py"},
		Evidence: "`native_inheritance.py`, `classes.py`; MRO and super tests",
	},
	{
		ID:       "P7.09",
		Title:    "Metaclasses and class hooks",
		Fixtures: []string{"semantics/native_metaclasses.py"},
		Evidence: "`native_metaclasses.py`; metaclass runtime tests",
	},
	{
		ID:       "P7.10",
		Title:    "Operator overloading and conversions",
		Fixtures: []string{"semantics/native_operators.py"},
		Evidence: "`native_operators.py`; operator runtime tests",
	},
	{
		ID:       "P7.11",
		Title:    "Introspection and dynamic attributes",
		Fixtures: []string{"semantics/native_introspection.py", "semantics/native_container_identity.py"},
		Evidence: "`native_introspection.py`, `native_container_identity.py`; introspection runtime tests. Type identity survives dict/set growth through the superseded record",
	},
	{
		ID:       "P7.12",
		Title:    "Exception values and explicit raise",
		Fixtures: []string{"semantics/native_exception_values.py"},
		Evidence: "`native_exception_values.py` catches and inspects exception types/args; uncaught tracebacks are covered by native tests and `testdata/traceback_nested.*` because the harness requires exit 0",
	},
	{
		ID:       "P7.13a",
		Title:    "Cooperative error channel: lookup and call",
		Fixtures: []string{"exceptions/finally.py"},
		Evidence: "`exceptions/finally.py`; error-channel runtime and emitter tests",
	},
	{
		ID:       "P7.13b",
		Title:    "Cooperative error channel: remaining families",
		Fixtures: []string{"semantics/native_error_families.py"},
		Evidence: "`native_error_families.py` catches division/modulo, index/key, attribute/call, arithmetic/comparison, unpack and iteration failures; error-channel unit tests cover the uncaught paths",
	},
	{
		ID:       "P7.14",
		Title:    "try/except/else",
		Fixtures: []string{"semantics/native_try_except.py", "exceptions/custom.py"},
		Evidence: "`native_try_except.py`, `exceptions/custom.py`; try/except runtime tests",
	},
	{
		ID:       "P7.15",
		Title:    "finally and cleanup on transfer",
		Fixtures: []string{"exceptions/finally.py"},
		Evidence: "`exceptions/finally.py`; cleanup-on-transfer tests",
	},
	{
		ID:       "P7.16",
		Title:    "Tracebacks and uncaught reporting",
		Evidence: "no differential fixture: uncaught tracebacks exit 1, which the golden format does not cover",
	},
	{
		ID:       "P7.17",
		Title:    "Chaining, exception groups and add_note",
		Fixtures: []string{"exceptions/chaining.py", "exceptions/groups.py", "exceptions/groups_more.py"},
		Evidence: "chaining and exception-group fixtures; chaining/group runtime tests",
	},
	{
		ID:       "P7.18",
		Title:    "with and context managers",
		Fixtures: []string{"semantics/native_with.py", "semantics/context_managers.py"},
		Evidence: "`native_with.py`, `context_managers.py`; with runtime tests",
	},
	{
		ID:       "P7.19",
		Title:    "match runtime semantics",
		Fixtures: []string{"semantics/native_match.py", "semantics/control_flow.py"},
		Evidence: "`native_match.py`, `control_flow.py`; match runtime tests",
	},
	{
		ID:       "P7.20",
		Title:    "Generator state machine (yield)",
		Fixtures: []string{"semantics/native_generators.py"},
		Evidence: "`native_generators.py`; generator runtime tests",
	},
	{
		ID:       "P7.21",
		Title:    "yield from, send, throw, close",
		Fixtures: []string{"iterators/generators.py", "iterators/throw.py", "iterators/generator_delegation.py"},
		Evidence: "delegation/throw/send/close fixtures and generator runtime tests; `iterators/generators.py` now includes a P7.22 generator expression",
	},
	{
		ID:       "P7.22",
		Title:    "Generator expressions",
		Fixtures: []string{"iterators/generator_expressions.py", "iterators/generators.py"},
		Evidence: "`generator_expressions.py` covers single-pass, nested/filtered, tuple-target and closure forms; `generators.py` uses one as a `sum` argument; generator-expression runtime tests",
	},
	{
		ID:       "P7.23",
		Title:    "Coroutines and await",
		Fixtures: []string{"async/coroutines.py"},
		Evidence: "`coroutines.py` (single-shot coroutine driver); coroutine/await runtime tests. Custom `__await__` and real suspension remain gaps",
	},
	{
		ID:    "P7.24",
		Title: "Async generators and event loop",
		Fixtures: []string{
			"async/async_for.py",
			"async/async_generators.py",
			"async/async_with.py",
		},
		Evidence: "`async_for.py`, `async_generators.py`, `async_with.py` driven by the documented `send(None)`/`StopIteration.value` driver; async iteration, async context-manager and async-generator runtime tests. No scheduler: every await completes synchronously",
	},
	{
		ID:       "P7.25",
		Title:    "Big integer representation and core arithmetic",
		Fixtures: []string{"semantics/native_bigints.py"},
		Evidence: "`native_bigints.py`; bigint arithmetic and representation tests",
	},
	{
		ID:       "P7.26",
		Title:    "Big integer integration",
		Fixtures: []string{"semantics/native_bigints.py"},
		Evidence: "`native_bigints.py`; bitwise, shift, division and conversion tests",
	},
	{
		ID:       "P7.27",
		Title:    "Exact numeric semantics",
		Fixtures: []string{"semantics/exact_numerics.py", "semantics/numeric_matrix.py"},
		Evidence: "`exact_numerics.py`, `numeric_matrix.py`; exact numeric tests",
	},
	{
		ID:       "P7.28",
		Title:    "Import machinery",
		Evidence: "no single-file fixture: imports need multiple modules; covered by import and CLI integration tests",
	},
	{
		ID:       "P7.29",
		Title:    "Packages and relative imports",
		Evidence: "no single-file fixture: the harness materialises one file at a time; covered by package runtime tests",
	},
	{
		ID:    "P7.30",
		Title: "Standard-library strategy and core modules",
		Fixtures: []string{
			"semantics/native_format_specs.py",
			"semantics/native_stdlib.py",
			"semantics/native_time.py",
		},
		Evidence: "stdlib, time and format-spec fixtures; stdlib runtime tests",
	},
	{
		ID:       "P7.31",
		Title:    "Standard-library batch 1",
		Fixtures: []string{"semantics/native_stdlib_batch1.py", "semantics/native_instance_protocol.py"},
		Evidence: "batch-1 stdlib and instance-protocol fixtures; stdlib tests",
	},
	{
		ID:       "P7.32",
		Title:    "Standard-library batch 2",
		Fixtures: []string{"semantics/native_stdlib_batch2.py", "semantics/native_mutated_mapping_json.py"},
		Evidence: "`native_stdlib_batch2.py`, `native_mutated_mapping_json.py`; json/re/pathlib/dataclasses unit tests. File I/O, regex flags/lookaround, filesystem pathlib methods and frozen/slots dataclasses remain gaps",
	},
	{
		ID:       "P7.33",
		Title:    "Per-feature fixtures and published counts",
		Evidence: "measurement tooling: this report and the manifest validation tests, not a language fixture",
	},
	{
		ID:       "P7.34",
		Title:    "Real-world corpus and final report",
		Evidence: "no execution fixtures under tests/fixtures: the real-world corpus lives in tests/corpus and is measured by its own runner (`go test ./tests/corpus`), with results and pinned boundaries/defects recorded in docs/PHASE7_REPORT.md",
	},
}

// intentionalSharedFixtures records fixtures that legitimately provide
// evidence for more than one work package. Any other duplicate ownership is a
// manifest error.
var intentionalSharedFixtures = map[string]string{
	"exceptions/finally.py":       "P7.13a error channel and P7.15 finally",
	"iterators/generators.py":     "P7.21 delegation fixture also exercises a P7.22 generator expression",
	"semantics/native_bigints.py": "P7.25 representation and P7.26 integration",
}

var packageIDPattern = regexp.MustCompile(`^P7\.([0-9]{2})([a-z]?)$`)

// parsePackageID splits a work-package id such as P7.04b into its numeric part
// and optional letter suffix.
func parsePackageID(id string) (number int, suffix string, ok bool) {
	match := packageIDPattern.FindStringSubmatch(id)
	if match == nil {
		return 0, "", false
	}
	number, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, "", false
	}
	return number, match[2], true
}

// sortedPackages returns a copy of packages ordered by numeric id and then by
// letter suffix, so rendering never depends on declaration order.
func sortedPackages(packages []workPackage) []workPackage {
	out := append([]workPackage(nil), packages...)
	sort.SliceStable(out, func(i, j int) bool {
		ni, si, _ := parsePackageID(out[i].ID)
		nj, sj, _ := parsePackageID(out[j].ID)
		if ni != nj {
			return ni < nj
		}
		return si < sj
	})
	return out
}

// packageAreas reports the distinct feature areas of a package's fixtures in
// deterministic order. It returns an em dash when the package has no fixtures.
func packageAreas(fixtures []string) string {
	if len(fixtures) == 0 {
		return "—"
	}
	seen := make(map[string]bool, len(fixtures))
	var areas []string
	for _, fixture := range fixtures {
		area := areaOf(fixture)
		if seen[area] {
			continue
		}
		seen[area] = true
		areas = append(areas, area)
	}
	sort.Strings(areas)
	return strings.Join(areas, ", ")
}

// validatePackageManifest checks the checked-in manifest against the fixtures
// discovered on disk. It returns human-readable problems sorted
// deterministically; an empty result means the manifest is valid.
func validatePackageManifest(packages []workPackage, fixtures []string) []string {
	return validatePackageManifestWithShared(packages, fixtures, intentionalSharedFixtures)
}

func validatePackageManifestWithShared(packages []workPackage, fixtures []string, shared map[string]string) []string {
	var problems []string
	known := make(map[string]bool, len(fixtures))
	for _, fixture := range fixtures {
		known[fixture] = true
	}

	seenID := make(map[string]bool, len(packages))
	owners := make(map[string][]string, len(fixtures))
	for _, pkg := range packages {
		number, _, ok := parsePackageID(pkg.ID)
		if !ok {
			problems = append(problems, fmt.Sprintf("package %q is not a P7.NN id", pkg.ID))
		} else if number > 34 {
			problems = append(problems, fmt.Sprintf("package %s is outside P7.00-P7.34", pkg.ID))
		}
		if seenID[pkg.ID] {
			problems = append(problems, fmt.Sprintf("duplicate package id %s", pkg.ID))
		}
		seenID[pkg.ID] = true
		if strings.TrimSpace(pkg.Title) == "" {
			problems = append(problems, fmt.Sprintf("package %s has no title", pkg.ID))
		}
		if strings.TrimSpace(pkg.Evidence) == "" {
			problems = append(problems, fmt.Sprintf("package %s has no acceptance evidence note", pkg.ID))
		}

		seenFixture := make(map[string]bool, len(pkg.Fixtures))
		for _, fixture := range pkg.Fixtures {
			if seenFixture[fixture] {
				problems = append(problems, fmt.Sprintf("package %s lists fixture %s twice", pkg.ID, fixture))
			}
			seenFixture[fixture] = true
			if !known[fixture] {
				problems = append(problems, fmt.Sprintf("package %s maps missing fixture %s", pkg.ID, fixture))
			}
			owners[fixture] = append(owners[fixture], pkg.ID)
		}
	}

	for _, fixture := range fixtures {
		if len(owners[fixture]) == 0 {
			problems = append(problems, fmt.Sprintf("fixture %s is not mapped to any work package", fixture))
		}
	}
	for fixture, ids := range owners {
		if len(ids) < 2 {
			continue
		}
		if _, ok := shared[fixture]; !ok {
			sorted := append([]string(nil), ids...)
			sort.Strings(sorted)
			problems = append(problems, fmt.Sprintf(
				"fixture %s is owned by %s without an intentional-sharing entry",
				fixture, strings.Join(sorted, ", "),
			))
		}
	}
	for fixture := range shared {
		if len(owners[fixture]) < 2 {
			problems = append(problems, fmt.Sprintf(
				"fixture %s is listed as shared but owned by %d package(s)",
				fixture, len(owners[fixture]),
			))
		}
	}

	sort.Strings(problems)
	return problems
}
