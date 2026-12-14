package semantic

import (
	"fmt"

	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// Semantic diagnostic codes. Codes are part of Scute's user-facing interface:
// tests assert on them and documentation lists them.
const (
	CodeDuplicateParameter        diagnostics.Code = "SEM001"
	CodeReturnOutsideFunction     diagnostics.Code = "SEM002"
	CodeBreakOutsideLoop          diagnostics.Code = "SEM003"
	CodeContinueOutsideLoop       diagnostics.Code = "SEM004"
	CodeAwaitOutsideAsync         diagnostics.Code = "SEM005"
	CodeYieldOutsideFunction      diagnostics.Code = "SEM006"
	CodeYieldInComprehension      diagnostics.Code = "SEM007"
	CodeYieldFromInAsync          diagnostics.Code = "SEM008"
	CodeReturnValueAsyncGenerator diagnostics.Code = "SEM009"
	CodeNonlocalAtModule          diagnostics.Code = "SEM010"
	CodeNonlocalNoBinding         diagnostics.Code = "SEM011"
	CodeGlobalNonlocalConflict    diagnostics.Code = "SEM012"
	CodeParameterGlobal           diagnostics.Code = "SEM013"
	CodeParameterNonlocal         diagnostics.Code = "SEM014"
	CodeAnnotatedGlobal           diagnostics.Code = "SEM015"
	CodeUsedBeforeGlobal          diagnostics.Code = "SEM016"
	CodeAssignedBeforeGlobal      diagnostics.Code = "SEM017"
	CodeUsedBeforeNonlocal        diagnostics.Code = "SEM018"
	CodeAssignedBeforeNonlocal    diagnostics.Code = "SEM019"
	CodeImportStarNotModule       diagnostics.Code = "SEM020"
	CodeDuplicateTypeParam        diagnostics.Code = "SEM021"
	CodeDuplicateKeyword          diagnostics.Code = "SEM022"
	CodeWalrusInIterable          diagnostics.Code = "SEM023"
	CodeWalrusInClassComp         diagnostics.Code = "SEM024"
	CodeAsyncCompOutsideAsync     diagnostics.Code = "SEM025"
	CodeAsyncForOutsideAsync      diagnostics.Code = "SEM026"
	CodeAsyncWithOutsideAsync     diagnostics.Code = "SEM027"
	CodeDuplicatePatternCapture   diagnostics.Code = "SEM028"
	CodeOrPatternNames            diagnostics.Code = "SEM029"
	CodeMROConflict               diagnostics.Code = "SEM030"
	CodeInheritanceCycle          diagnostics.Code = "SEM031"
	CodeDuplicateBase             diagnostics.Code = "SEM032"
	CodeWalrusRebindComprehension diagnostics.Code = "SEM033"
	CodeAnnotationYield           diagnostics.Code = "SEM034"
	CodeAnnotationAwait           diagnostics.Code = "SEM035"
	CodeAnnotationNamedExpr       diagnostics.Code = "SEM036"
	CodeNonlocalTypeParam         diagnostics.Code = "SEM037"
	CodeCannotAssignDebug         diagnostics.Code = "SEM038"
	CodeControlFlowInExceptStar   diagnostics.Code = "SEM039"
)

// errorf records an error diagnostic for r.
func (b *builder) errorf(r source.Range, code diagnostics.Code, format string, args ...any) {
	b.errorfHint(r, code, "", format, args...)
}

// errorfHint records an error diagnostic for r with an optional attached hint
// rendered as a secondary note.
func (b *builder) errorfHint(r source.Range, code diagnostics.Code, hint, format string, args ...any) {
	d := diagnostics.Diagnostic{
		Severity: diagnostics.SeverityError,
		Code:     code,
		Message:  fmt.Sprintf(format, args...),
		Span:     b.file.DiagnosticSpan(r),
	}
	if hint != "" {
		d.Notes = []diagnostics.Note{{Message: hint}}
	}
	b.diags.Add(d)
}

// notef records a secondary note diagnostic anchored at r.
func (b *builder) notef(r source.Range, code diagnostics.Code, format string, args ...any) {
	b.diags.Add(diagnostics.Diagnostic{
		Severity: diagnostics.SeverityNote,
		Code:     code,
		Message:  fmt.Sprintf(format, args...),
		Span:     b.file.DiagnosticSpan(r),
	})
}

// suggestionHint returns a "did you mean" hint when name has a close match, or
// the empty string when no candidate is close enough.
func suggestionHint(name string, candidates []string) string {
	if candidate, ok := diagnostics.Suggest(name, candidates); ok {
		return fmt.Sprintf("did you mean %q?", candidate)
	}
	return ""
}
