// Package semantic resolves names and validates Python 3.12 programs before
// lowering.
//
// Analysis builds a scope tree for modules, functions, lambdas, classes,
// comprehensions, PEP 695 annotation scopes and the implicit __class__ cell. It
// records every binding, resolves each name occurrence to a local, free, class
// or global lookup, computes cells and free variables, and produces function,
// class and annotation metadata for later pipeline stages.
//
// Semantic analysis does not infer types, execute decorators, import modules or
// rewrite the AST. Unresolved module globals and builtins remain intentional
// runtime lookups. Diagnostics use the SEM code range.
package semantic

import (
	"sort"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// ScopeKind identifies the lexical kind of a scope.
type ScopeKind uint8

// Scope kinds. ModuleScope is the outermost scope.
const (
	ModuleScope ScopeKind = iota
	FunctionScope
	LambdaScope
	ClassScope
	ComprehensionScope
	AnnotationScope
)

var scopeKindNames = [...]string{
	ModuleScope:        "module",
	FunctionScope:      "function",
	LambdaScope:        "lambda",
	ClassScope:         "class",
	ComprehensionScope: "comprehension",
	AnnotationScope:    "annotation",
}

// String returns the scope kind's name.
func (k ScopeKind) String() string {
	if int(k) < len(scopeKindNames) {
		return scopeKindNames[k]
	}
	return "scope"
}

// BindingKind identifies how a name is bound.
type BindingKind uint8

// Binding kinds.
const (
	LocalBinding BindingKind = iota
	ParameterBinding
	ImportBinding
	FunctionBinding
	ClassBinding
	PatternBinding
	ComprehensionBinding
	TypeParamBinding
	ImplicitBinding
)

var bindingKindNames = [...]string{
	LocalBinding:         "local",
	ParameterBinding:     "parameter",
	ImportBinding:        "import",
	FunctionBinding:      "function",
	ClassBinding:         "class",
	PatternBinding:       "pattern",
	ComprehensionBinding: "comprehension",
	TypeParamBinding:     "type-param",
	ImplicitBinding:      "implicit",
}

// String returns the binding kind's name.
func (k BindingKind) String() string {
	if int(k) < len(bindingKindNames) {
		return bindingKindNames[k]
	}
	return "binding"
}

// Resolution identifies how a name occurrence was resolved.
type Resolution uint8

// Name resolutions.
const (
	UnknownResolution Resolution = iota
	LocalResolution
	ClassLocalResolution
	FreeResolution
	GlobalResolution
)

var resolutionNames = [...]string{
	UnknownResolution:    "unknown",
	LocalResolution:      "local",
	ClassLocalResolution: "class-local",
	FreeResolution:       "free",
	GlobalResolution:     "global",
}

// String returns the resolution's name.
func (r Resolution) String() string {
	if int(r) < len(resolutionNames) {
		return resolutionNames[r]
	}
	return "resolution"
}

// Binding is one name bound in a scope.
type Binding struct {
	Name  string
	Kind  BindingKind
	Scope *Scope
	// Def is the first source range that binds the name.
	Def source.Range
	// Defs lists every binding range for the name in this scope.
	Defs []source.Range
	// IsCell reports that a nested scope captures this binding.
	IsCell bool
}

// Declaration is a global or nonlocal declaration.
type Declaration struct {
	Name string
	Span source.Range
}

// Definition is one syntactic binding site, recorded even when the name is
// declared global or nonlocal and therefore has no local Binding.
type Definition struct {
	Name string
	Kind BindingKind
	Span source.Range
}

// Occurrence is one resolved name occurrence.
type Occurrence struct {
	Name       *ast.Name
	Scope      *Scope
	Context    ast.ExprContext
	Resolution Resolution
	// Binding is the target binding for local, class-local and free names, and
	// the module binding when one exists for globals. It is nil for unresolved
	// runtime globals and builtins.
	Binding *Binding
}

// Scope is one lexical scope in the symbol table.
type Scope struct {
	Kind     ScopeKind
	Node     ast.Node
	Parent   *Scope
	Children []*Scope

	// Name is the function/class/alias name, or an implicit label such as
	// "<lambda>", "<listcomp>" or "<generic parameters of f>".
	Name string
	// Qualname follows CPython's __qualname__ composition rules.
	Qualname string

	Bindings    map[string]*Binding
	Globals     map[string]Declaration
	Nonlocals   map[string]Declaration
	Annotated   map[string]source.Range
	Free        map[string]*Binding
	Cells       map[string]*Binding
	Defs        []Definition
	Occurrences []*Occurrence

	// ImplicitClassCell reports that this class scope owns the implicit
	// __class__ cell used by zero-argument super() and __class__ references.
	ImplicitClassCell bool

	// Direct yield/await information used for function classification. It only
	// covers code in this scope, not nested scopes.
	HasYield     bool
	HasYieldFrom bool
	HasAwait     bool
}

// ParamKind identifies a parameter's position in the signature.
type ParamKind uint8

// Parameter kinds.
const (
	PositionalOnlyParam ParamKind = iota
	PositionalParam
	VarArgParam
	KeywordOnlyParam
	KwArgParam
)

var paramKindNames = [...]string{
	PositionalOnlyParam: "positional-only",
	PositionalParam:     "positional",
	VarArgParam:         "vararg",
	KeywordOnlyParam:    "keyword-only",
	KwArgParam:          "kwarg",
}

// String returns the parameter kind's name.
func (k ParamKind) String() string {
	if int(k) < len(paramKindNames) {
		return paramKindNames[k]
	}
	return "parameter"
}

// ParamInfo describes one parameter.
type ParamInfo struct {
	Name          string
	Kind          ParamKind
	Default       ast.Expr
	Annotation    ast.Expr
	HasDefault    bool
	HasAnnotation bool
	Span          source.Range
}

// FunctionKind classifies a function's execution model.
type FunctionKind uint8

// Function kinds.
const (
	PlainFunction FunctionKind = iota
	GeneratorFunction
	CoroutineFunction
	AsyncGeneratorFunction
)

var functionKindNames = [...]string{
	PlainFunction:          "function",
	GeneratorFunction:      "generator",
	CoroutineFunction:      "coroutine",
	AsyncGeneratorFunction: "async-generator",
}

// String returns the function kind's name.
func (k FunctionKind) String() string {
	if int(k) < len(functionKindNames) {
		return functionKindNames[k]
	}
	return "function"
}

// FunctionInfo is the semantic metadata for a function or lambda.
type FunctionInfo struct {
	Node     ast.Node
	Scope    *Scope
	Name     string
	Qualname string
	IsLambda bool
	IsAsync  bool
	Kind     FunctionKind

	Params      []ParamInfo
	Defaults    int
	Annotations int
	Decorators  []ast.Expr
	Returns     ast.Expr
	TypeParams  []*ast.TypeParam

	HasYield     bool
	HasYieldFrom bool
	HasAwait     bool
}

// Cells returns the sorted list of cell names.
func (f *FunctionInfo) Cells() []string { return sortedKeys(f.Scope.Cells) }

// FreeVars returns the sorted list of free variable names.
func (f *FunctionInfo) FreeVars() []string { return sortedKeys(f.Scope.Free) }

// ClassInfo is the semantic metadata for a class definition.
type ClassInfo struct {
	Node     *ast.ClassDef
	Scope    *Scope
	Name     string
	Qualname string

	Bases     []ast.Expr
	Keywords  []*ast.Keyword
	Metaclass ast.Expr
	// HasSlots reports a class-level __slots__ assignment. Slots contains the
	// raw string-literal spellings until literal decoding lands; it is nil for
	// a dynamic __slots__ value.
	HasSlots bool
	Slots    []string
	// SetName lists class attributes assigned from calls, which are the
	// statically visible candidates for __set_name__ obligations. Runtime
	// descriptors remain authoritative.
	SetName []string

	// MRO is the statically computed C3 linearisation. It is nil when the
	// hierarchy depends on runtime values and MRODeferred is true.
	MRO         []string
	MRODeferred bool
}

// AnnotationKind identifies what an annotation scope belongs to.
type AnnotationKind uint8

// Annotation kinds.
const (
	FunctionAnnotation AnnotationKind = iota
	ClassAnnotation
	AliasAnnotation
)

var annotationKindNames = [...]string{
	FunctionAnnotation: "function",
	ClassAnnotation:    "class",
	AliasAnnotation:    "alias",
}

// String returns the annotation kind's name.
func (k AnnotationKind) String() string {
	if int(k) < len(annotationKindNames) {
		return annotationKindNames[k]
	}
	return "annotation"
}

// AnnotationInfo records a PEP 695 type-parameter or alias annotation scope.
type AnnotationInfo struct {
	Node       ast.Node
	Kind       AnnotationKind
	Scope      *Scope
	TypeParams []string
	// Value is the alias value expression for AliasAnnotation.
	Value ast.Expr
}

// Info is the complete semantic result for one module.
type Info struct {
	Module *Scope
	// ScopeOf maps function, lambda, class and comprehension nodes to their
	// code scope. Generic annotation scopes are reachable through Annotations.
	ScopeOf     map[ast.Node]*Scope
	Functions   map[ast.Node]*FunctionInfo
	Classes     map[*ast.ClassDef]*ClassInfo
	Annotations map[ast.Node]*AnnotationInfo
	// Names maps each name node to its resolution.
	Names map[*ast.Name]*Occurrence
}

// Result is the outcome of semantic analysis.
type Result struct {
	Info        *Info
	Diagnostics []diagnostics.Diagnostic
}

// HasErrors reports whether analysis produced at least one error diagnostic.
func (r Result) HasErrors() bool { return diagnostics.HasErrors(r.Diagnostics) }

// Analyze builds the symbol table for mod and validates it.
func Analyze(file *source.File, mod *ast.Module) Result {
	b := &builder{
		file:  file,
		diags: diagnostics.NewBag(file.Name()),
		info: &Info{
			ScopeOf:     make(map[ast.Node]*Scope),
			Functions:   make(map[ast.Node]*FunctionInfo),
			Classes:     make(map[*ast.ClassDef]*ClassInfo),
			Annotations: make(map[ast.Node]*AnnotationInfo),
			Names:       make(map[*ast.Name]*Occurrence),
		},
	}
	module := b.newScope(ModuleScope, mod, "<module>", "<module>", nil)
	b.info.Module = module
	b.buildScope(module)
	b.resolveAll()
	b.validateAll()
	b.computeMROs()
	return Result{Info: b.info, Diagnostics: b.diags.All()}
}

// newScope creates and registers a scope. Annotation scopes are not registered
// in Info.ScopeOf because their node also owns a code scope.
func (b *builder) newScope(kind ScopeKind, node ast.Node, name, qualname string, parent *Scope) *Scope {
	s := &Scope{
		Kind:      kind,
		Node:      node,
		Parent:    parent,
		Name:      name,
		Qualname:  qualname,
		Bindings:  make(map[string]*Binding),
		Globals:   make(map[string]Declaration),
		Nonlocals: make(map[string]Declaration),
		Annotated: make(map[string]source.Range),
		Free:      make(map[string]*Binding),
		Cells:     make(map[string]*Binding),
	}
	if parent != nil {
		parent.Children = append(parent.Children, s)
	}
	b.scopes = append(b.scopes, s)
	if kind != AnnotationScope && node != nil {
		b.info.ScopeOf[node] = s
	}
	return s
}

// addBinding records a binding. Names declared global or nonlocal in the scope
// are not local bindings; module scope still records them because module names
// are the global bindings.
func (b *builder) addBinding(s *Scope, name string, kind BindingKind, r source.Range) *Binding {
	s.Defs = append(s.Defs, Definition{Name: name, Kind: kind, Span: r})
	if name == "__debug__" {
		b.errorf(r, CodeCannotAssignDebug, "cannot assign to __debug__")
	}
	if _, global := s.Globals[name]; global && s.Kind != ModuleScope {
		return nil
	}
	if _, nonlocalDecl := s.Nonlocals[name]; nonlocalDecl {
		return nil
	}
	if existing := s.Bindings[name]; existing != nil {
		existing.Defs = append(existing.Defs, r)
		return existing
	}
	binding := &Binding{Name: name, Kind: kind, Scope: s, Def: r, Defs: []source.Range{r}}
	s.Bindings[name] = binding
	return binding
}

// addOccurrence records a name occurrence in s.
func (b *builder) addOccurrence(s *Scope, name *ast.Name, ctx ast.ExprContext) *Occurrence {
	occ := &Occurrence{Name: name, Scope: s, Context: ctx}
	s.Occurrences = append(s.Occurrences, occ)
	b.info.Names[name] = occ
	return occ
}

// sortedKeys returns map keys in sorted order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// nearestNonComprehension returns the scope where assignment expressions bind:
// the nearest enclosing scope that is not a comprehension scope.
func nearestNonComprehension(s *Scope) *Scope {
	for s != nil && s.Kind == ComprehensionScope {
		s = s.Parent
	}
	return s
}
