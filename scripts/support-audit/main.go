// Command support-audit verifies that every supported row in the Native
// backend status table of docs/LANGUAGE_SUPPORT.md cites evidence that exists
// in the repository.
//
// The table is parsed from Markdown without external dependencies. Evidence
// cells contain comma-separated, backticked references in one of three forms:
//
//   - a repository-relative file path, e.g. tests/fixtures/semantics/a.py;
//   - a test function in a *_test.go file, e.g. internal/native/foo_test.go::TestFoo;
//   - a repository-relative glob pattern, e.g. tests/fixtures/semantics/native_*.py,
//     which must match at least one regular file.
//
// Rows whose status starts with "Tested" or "Fully supported" are support
// claims and require at least one valid reference. Other recognised statuses
// ("In progress", "Unsupported", "Explicit error", ...) are not claims and may
// use an em dash in the Evidence column.
//
// Use scripts/check-support-claims.sh as the supported entry point.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	defaultDoc = "docs/LANGUAGE_SUPPORT.md"

	tableHeading = "## Native backend status"
)

var (
	separatorCellPattern = regexp.MustCompile(`^:?-{3,}:?$`)
	testNamePattern      = regexp.MustCompile(`^(Test|Fuzz)[A-Za-z0-9_]*$`)
)

type options struct {
	root string
	doc  string
}

type tableRow struct {
	line     int
	feature  string
	status   string
	evidence string
}

type evidenceRef struct {
	raw      string
	path     string
	funcName string
	isFunc   bool
}

type auditResult struct {
	rows      int
	supported int
	problems  []string
}

func main() {
	var opts options
	flag.StringVar(&opts.root, "root", "", "repository root (default: discovered from the working directory)")
	flag.StringVar(&opts.doc, "doc", defaultDoc, "support matrix path relative to the repository root")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: support-audit [-root DIR] [-doc FILE]")
		os.Exit(2)
	}

	if err := run(opts); err != nil {
		fmt.Fprintln(os.Stderr, "support-audit:", err)
		os.Exit(1)
	}
}

func run(opts options) error {
	root, err := resolveRoot(opts.root)
	if err != nil {
		return err
	}
	docPath := opts.doc
	if docPath == "" {
		docPath = defaultDoc
	}
	if !filepath.IsAbs(docPath) {
		docPath = filepath.Join(root, filepath.FromSlash(docPath))
	}
	data, err := os.ReadFile(docPath)
	if err != nil {
		return fmt.Errorf("reading %s: %w", displayPath(root, docPath), err)
	}

	res, err := auditMarkdown(root, string(data))
	if err != nil {
		return fmt.Errorf("%s: %w", displayPath(root, docPath), err)
	}
	if len(res.problems) > 0 {
		var b strings.Builder
		fmt.Fprintf(&b, "%s: %d row(s) checked, %d support claim(s), %d problem(s):",
			displayPath(root, docPath), res.rows, res.supported, len(res.problems))
		for _, problem := range res.problems {
			fmt.Fprintf(&b, "\n  - %s", problem)
		}
		return errors.New(b.String())
	}

	fmt.Printf("support-audit: %d rows checked, %d supported claims, 0 problems\n", res.rows, res.supported)
	return nil
}

// resolveRoot finds the repository root by walking up from the working
// directory until it finds go.mod.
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

func displayPath(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(path)
}

// parseNativeStatusTable extracts the first Markdown table after the
// "Native backend status" heading. Columns are located by header name so
// column order and widths are not hard-coded. Escaped pipes (\|) stay inside
// their cell.
func parseNativeStatusTable(markdown string) ([]tableRow, error) {
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	heading := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == tableHeading {
			heading = i
			break
		}
	}
	if heading < 0 {
		return nil, fmt.Errorf("heading %q not found", tableHeading)
	}

	headerLine := -1
	for i := heading + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
			headerLine = i
			break
		}
	}
	if headerLine < 0 {
		return nil, fmt.Errorf("no table found after heading %q", tableHeading)
	}

	headerCells := splitTableRow(lines[headerLine])
	columns := make(map[string]int, len(headerCells))
	for i, cell := range headerCells {
		name := strings.TrimSpace(cell)
		if name == "" {
			return nil, fmt.Errorf("line %d: table header has an empty column name", headerLine+1)
		}
		if _, exists := columns[name]; exists {
			return nil, fmt.Errorf("line %d: duplicate column %q in table header", headerLine+1, name)
		}
		columns[name] = i
	}
	for _, required := range []string{"Feature", "Status", "Evidence"} {
		if _, ok := columns[required]; !ok {
			return nil, fmt.Errorf("line %d: table header is missing required column %q", headerLine+1, required)
		}
	}

	separatorLine := headerLine + 1
	if separatorLine >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[separatorLine]), "|") {
		return nil, fmt.Errorf("line %d: table header is not followed by a separator row", headerLine+1)
	}
	separatorCells := splitTableRow(lines[separatorLine])
	if len(separatorCells) != len(headerCells) {
		return nil, fmt.Errorf("line %d: separator row has %d columns, want %d",
			separatorLine+1, len(separatorCells), len(headerCells))
	}
	for _, cell := range separatorCells {
		if !separatorCellPattern.MatchString(strings.TrimSpace(cell)) {
			return nil, fmt.Errorf("line %d: invalid table separator cell %q", separatorLine+1, cell)
		}
	}

	featureCol := columns["Feature"]
	statusCol := columns["Status"]
	evidenceCol := columns["Evidence"]

	var rows []tableRow
	for i := separatorLine + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || !strings.HasPrefix(trimmed, "|") {
			break
		}
		cells := splitTableRow(lines[i])
		if len(cells) != len(headerCells) {
			return nil, fmt.Errorf("line %d: row has %d columns, want %d",
				i+1, len(cells), len(headerCells))
		}
		rows = append(rows, tableRow{
			line:     i + 1,
			feature:  cells[featureCol],
			status:   cells[statusCol],
			evidence: cells[evidenceCol],
		})
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("table after heading %q has no data rows", tableHeading)
	}
	return rows, nil
}

// splitTableRow splits a Markdown table row on unescaped pipes. Leading and
// trailing pipes are optional; escaped pipes (\|) are unescaped into the cell
// text. Cell contents are trimmed of surrounding whitespace.
func splitTableRow(line string) []string {
	s := strings.TrimSpace(line)
	var cells []string
	var cell strings.Builder
	i := 0
	if strings.HasPrefix(s, "|") {
		i = 1
	}
	for ; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) && s[i+1] == '|' {
			cell.WriteByte('|')
			i++
			continue
		}
		if c == '|' {
			cells = append(cells, strings.TrimSpace(cell.String()))
			cell.Reset()
			continue
		}
		cell.WriteByte(c)
	}
	tail := strings.TrimSpace(cell.String())
	if tail != "" || !strings.HasSuffix(s, "|") {
		cells = append(cells, tail)
	}
	return cells
}

// statusAcceptance classifies a Native backend status cell. Supported statuses
// are support claims and need evidence; recognised non-claim statuses do not.
// Anything else is invalid so typos do not silently evade the audit.
func statusAcceptance(status string) (supported bool, err error) {
	trimmed := strings.TrimSpace(status)
	if trimmed == "" {
		return false, errors.New("status is empty")
	}
	base := trimmed
	if i := strings.IndexByte(base, '('); i >= 0 {
		base = strings.TrimSpace(base[:i])
	}
	switch base {
	case "Tested", "Fully supported":
		return true, nil
	case "In progress", "Unsupported", "Explicit error", "Not started", "Removed", "Frontend only":
		return false, nil
	default:
		return false, fmt.Errorf("unrecognised status %q", status)
	}
}

// parseEvidenceCell parses a comma-separated list of backticked references.
// Empty cells and an em dash (or hyphen) mean no evidence was supplied.
func parseEvidenceCell(cell string) ([]evidenceRef, error) {
	s := strings.TrimSpace(cell)
	if s == "" || s == "—" || s == "-" {
		return nil, nil
	}

	var refs []evidenceRef
	i := 0
	for {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			return nil, errors.New("evidence has a trailing comma or empty reference")
		}
		if s[i] != '`' {
			return nil, fmt.Errorf("evidence reference must be backticked: %q", s[i:])
		}
		i++
		start := i
		for i < len(s) && s[i] != '`' {
			i++
		}
		if i >= len(s) {
			return nil, errors.New("evidence has an unterminated backtick")
		}
		token := s[start:i]
		i++
		if token == "" {
			return nil, errors.New("evidence contains an empty backticked reference")
		}
		if strings.ContainsAny(token, " \t") {
			return nil, fmt.Errorf("evidence reference %q must not contain whitespace", token)
		}
		ref, err := parseEvidenceRef(token)
		if err != nil {
			return nil, err
		}
		refs = append(refs, ref)

		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			break
		}
		if s[i] != ',' {
			return nil, fmt.Errorf("expected ',' between evidence references near %q", s[i:])
		}
		i++
	}
	return refs, nil
}

func parseEvidenceRef(token string) (evidenceRef, error) {
	if strings.Contains(token, "::") {
		parts := strings.Split(token, "::")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return evidenceRef{}, fmt.Errorf("malformed test reference %q (want path_test.go::TestName)", token)
		}
		if !strings.HasSuffix(parts[0], "_test.go") {
			return evidenceRef{}, fmt.Errorf("test reference %q must name a *_test.go file", token)
		}
		if !testNamePattern.MatchString(parts[1]) {
			return evidenceRef{}, fmt.Errorf("invalid test function name %q in %q", parts[1], token)
		}
		if err := validateRelativePath(parts[0]); err != nil {
			return evidenceRef{}, fmt.Errorf("reference %q: %w", token, err)
		}
		return evidenceRef{raw: token, path: parts[0], funcName: parts[1], isFunc: true}, nil
	}
	if err := validateRelativePath(token); err != nil {
		return evidenceRef{}, fmt.Errorf("reference %q: %w", token, err)
	}
	return evidenceRef{raw: token, path: token}, nil
}

func validateRelativePath(p string) error {
	if p == "" {
		return errors.New("path is empty")
	}
	clean := filepath.Clean(filepath.FromSlash(p))
	if filepath.IsAbs(clean) {
		return errors.New("path must be relative to the repository root")
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return errors.New("path must stay within the repository root")
	}
	return nil
}

func hasGlobMeta(pattern string) bool {
	return strings.ContainsAny(pattern, "*?[")
}

func validateEvidenceRef(root string, ref evidenceRef) error {
	if ref.isFunc {
		full := filepath.Join(root, filepath.FromSlash(ref.path))
		if err := requireRegularFile(ref.path, full); err != nil {
			return err
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return fmt.Errorf("reading evidence test file %q: %w", ref.path, err)
		}
		pattern := regexp.MustCompile(`(?m)^func[ \t]+` + regexp.QuoteMeta(ref.funcName) + `[ \t]*\(`)
		if !pattern.Match(data) {
			return fmt.Errorf("test function %s not found in %s", ref.funcName, ref.path)
		}
		return nil
	}

	if hasGlobMeta(ref.path) {
		fullPattern := filepath.Join(root, filepath.FromSlash(ref.path))
		matches, err := filepath.Glob(fullPattern)
		if err != nil {
			return fmt.Errorf("invalid evidence glob %q: %w", ref.path, err)
		}
		sort.Strings(matches)
		for _, match := range matches {
			info, err := os.Stat(match)
			if err != nil {
				continue
			}
			if info.Mode().IsRegular() {
				return nil
			}
		}
		return fmt.Errorf("evidence glob %q matches no regular files", ref.path)
	}

	full := filepath.Join(root, filepath.FromSlash(ref.path))
	return requireRegularFile(ref.path, full)
}

func requireRegularFile(display, full string) error {
	info, err := os.Stat(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("evidence path %q does not exist", display)
		}
		return fmt.Errorf("checking evidence path %q: %w", display, err)
	}
	if info.IsDir() {
		return fmt.Errorf("evidence path %q is a directory, not a file", display)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("evidence path %q is not a regular file", display)
	}
	return nil
}

func auditMarkdown(root, markdown string) (auditResult, error) {
	rows, err := parseNativeStatusTable(markdown)
	if err != nil {
		return auditResult{}, err
	}
	res := auditResult{rows: len(rows)}
	for _, row := range rows {
		supported, statusErr := statusAcceptance(row.status)
		if statusErr != nil {
			res.problems = append(res.problems, fmt.Sprintf(
				"line %d (%s): invalid status %q: %v", row.line, row.feature, row.status, statusErr))
			continue
		}
		if supported {
			res.supported++
		}

		refs, evidenceErr := parseEvidenceCell(row.evidence)
		if evidenceErr != nil {
			res.problems = append(res.problems, fmt.Sprintf(
				"line %d (%s): malformed evidence: %v", row.line, row.feature, evidenceErr))
			continue
		}
		if supported && len(refs) == 0 {
			res.problems = append(res.problems, fmt.Sprintf(
				"line %d (%s): supported status %q requires at least one evidence reference in the Evidence column",
				row.line, row.feature, row.status))
			continue
		}
		for _, ref := range refs {
			if err := validateEvidenceRef(root, ref); err != nil {
				res.problems = append(res.problems, fmt.Sprintf(
					"line %d (%s): %v", row.line, row.feature, err))
			}
		}
	}
	return res, nil
}
