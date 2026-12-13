package semantic

import (
	"strings"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// builder constructs the scope tree and semantic metadata.
type builder struct {
	file   *source.File
	info   *Info
	diags  *diagnostics.Bag
	scopes []*Scope
}

// collectDeclarations records global and nonlocal statements in a scope before
// bindings are collected, so declarations apply regardless of source order.
func (b *builder) collectDeclarations(s *Scope) {
	var body []ast.Stmt
	switch n := s.Node.(type) {
	case *ast.Module:
		body = n.Body
	case *ast.FunctionDef:
		body = n.Body
	case *ast.ClassDef:
		body = n.Body
	default:
		return
	}
	b.collectDeclStmts(s, body)
}

func (b *builder) collectDeclStmts(s *Scope, stmts []ast.Stmt) {
	for _, stmt := range stmts {
		switch n := stmt.(type) {
		case *ast.Global:
			for _, name := range n.Names {
				b.addDeclaration(s, s.Globals, s.Nonlocals, name, n.Span())
			}
		case *ast.Nonlocal:
			for _, name := range n.Names {
				b.addDeclaration(s, s.Nonlocals, s.Globals, name, n.Span())
			}
		case *ast.If:
			b.collectDeclStmts(s, n.Body)
			b.collectDeclStmts(s, n.Else)
		case *ast.While:
			b.collectDeclStmts(s, n.Body)
			b.collectDeclStmts(s, n.Else)
		case *ast.For:
			b.collectDeclStmts(s, n.Body)
			b.collectDeclStmts(s, n.Else)
		case *ast.With:
			b.collectDeclStmts(s, n.Body)
		case *ast.Try:
			b.collectDeclStmts(s, n.Body)
			for _, handler := range n.Handlers {
				b.collectDeclStmts(s, handler.Body)
			}
			b.collectDeclStmts(s, n.Else)
			b.collectDeclStmts(s, n.Finally)
		case *ast.Match:
			for _, c := range n.Cases {
				b.collectDeclStmts(s, c.Body)
			}
		}
	}
}

func (b *builder) addDeclaration(s *Scope, target, opposite map[string]Declaration, name string, span source.Range) {
	if _, exists := target[name]; exists {
		return
	}
	if _, conflict := opposite[name]; conflict {
		b.errorf(span, CodeGlobalNonlocalConflict, "name %q is both global and nonlocal", name)
		return
	}
	target[name] = Declaration{Name: name, Span: span}
}

// buildScope collects bindings and creates child scopes for one scope.
func (b *builder) buildScope(s *Scope) {
	b.collectDeclarations(s)
	switch n := s.Node.(type) {
	case *ast.Module:
		b.collectStmts(s, n.Body)
	case *ast.FunctionDef:
		b.collectStmts(s, n.Body)
	case *ast.ClassDef:
		b.collectStmts(s, n.Body)
	case *ast.Lambda:
		b.collectExpr(s, n.Body)
	case *ast.ListComp:
		b.buildComprehension(s, n.Elt, nil, nil, n.Generators)
	case *ast.SetComp:
		b.buildComprehension(s, n.Elt, nil, nil, n.Generators)
	case *ast.DictComp:
		b.buildComprehension(s, nil, n.Key, n.Value, n.Generators)
	case *ast.GeneratorExp:
		b.buildComprehension(s, n.Elt, nil, nil, n.Generators)
	}
}

func (b *builder) collectStmts(s *Scope, stmts []ast.Stmt) {
	for _, stmt := range stmts {
		b.collectStmt(s, stmt)
	}
}

func (b *builder) collectStmt(s *Scope, stmt ast.Stmt) {
	switch n := stmt.(type) {
	case *ast.ExprStmt:
		b.collectExpr(s, n.Value)
	case *ast.Assign:
		for _, target := range n.Targets {
			b.collectTarget(s, target, ast.StoreContext)
		}
		b.collectExpr(s, n.Value)
	case *ast.AugAssign:
		b.collectTarget(s, n.Target, ast.StoreContext)
		b.collectExpr(s, n.Value)
	case *ast.AnnAssign:
		b.collectAnnAssign(s, n)
	case *ast.Del:
		for _, target := range n.Targets {
			b.collectTarget(s, target, ast.DelContext)
		}
	case *ast.Pass, *ast.Break, *ast.Continue, *ast.Global, *ast.Nonlocal:
		// No expressions or bindings beyond declarations.
	case *ast.Return:
		b.collectExpr(s, n.Value)
	case *ast.Raise:
		b.collectExpr(s, n.Exc)
		b.collectExpr(s, n.Cause)
	case *ast.Assert:
		b.collectExpr(s, n.Test)
		b.collectExpr(s, n.Msg)
	case *ast.Import:
		for _, alias := range n.Names {
			b.bindAlias(s, alias)
		}
	case *ast.ImportFrom:
		for _, alias := range n.Names {
			if alias.Name == "*" {
				if s.Kind != ModuleScope {
					b.errorf(alias.Span(), CodeImportStarNotModule,
						"import * only allowed at module level")
				}
				continue
			}
			b.bindAlias(s, alias)
		}
	case *ast.If:
		b.collectExpr(s, n.Test)
		b.collectStmts(s, n.Body)
		b.collectStmts(s, n.Else)
	case *ast.While:
		b.collectExpr(s, n.Test)
		b.collectStmts(s, n.Body)
		b.collectStmts(s, n.Else)
	case *ast.For:
		b.collectTarget(s, n.Target, ast.StoreContext)
		b.collectExpr(s, n.Iter)
		b.collectStmts(s, n.Body)
		b.collectStmts(s, n.Else)
	case *ast.With:
		for _, item := range n.Items {
			b.collectExpr(s, item.Context)
			if item.OptionalVars != nil {
				b.collectTarget(s, item.OptionalVars, ast.StoreContext)
			}
		}
		b.collectStmts(s, n.Body)
	case *ast.FunctionDef:
		b.collectFunctionDef(s, n)
	case *ast.ClassDef:
		b.collectClassDef(s, n)
	case *ast.Try:
		b.collectStmts(s, n.Body)
		for _, handler := range n.Handlers {
			b.collectExpr(s, handler.Type)
			if handler.Name != "" {
				b.addBinding(s, handler.Name, LocalBinding, handler.Span())
			}
			b.collectStmts(s, handler.Body)
		}
		b.collectStmts(s, n.Else)
		b.collectStmts(s, n.Finally)
	case *ast.Match:
		b.collectExpr(s, n.Subject)
		for _, c := range n.Cases {
			b.collectPattern(s, c.Pattern)
			b.collectExpr(s, c.Guard)
			b.collectStmts(s, c.Body)
		}
	case *ast.TypeAlias:
		b.collectTypeAlias(s, n)
	}
}

func (b *builder) collectAnnAssign(s *Scope, n *ast.AnnAssign) {
	if name, ok := n.Target.(*ast.Name); ok {
		s.Annotated[name.ID] = name.Span()
		if n.Value != nil {
			b.collectTarget(s, n.Target, ast.StoreContext)
		} else if s.Kind == FunctionScope || s.Kind == LambdaScope {
			// Annotation-only locals still make the name local in a function.
			b.addBinding(s, name.ID, LocalBinding, name.Span())
		}
	} else {
		b.collectTarget(s, n.Target, ast.StoreContext)
	}
	b.collectExpr(s, n.Annotation)
	b.collectExpr(s, n.Value)
}

func (b *builder) bindAlias(s *Scope, alias *ast.Alias) {
	name := alias.AsName
	if name == "" {
		name = strings.SplitN(alias.Name, ".", 2)[0]
	}
	b.addBinding(s, name, ImportBinding, alias.Span())
}

func (b *builder) collectFunctionDef(parent *Scope, n *ast.FunctionDef) {
	b.addBinding(parent, n.Name, FunctionBinding, n.Span())
	for _, decorator := range n.Decorators {
		b.collectExpr(parent, decorator)
	}
	b.collectDefaults(parent, n.Args)

	qualname := b.qualname(parent, n.Name)
	var annotations *Scope
	if len(n.TypeParams) > 0 {
		annotations = b.newAnnotationScope(parent, n, FunctionAnnotation, "<generic parameters of "+n.Name+">", n.TypeParams, nil)
		b.collectAnnotationExprs(annotations, n.Args, n.Returns)
	} else {
		b.collectAnnotationExprs(parent, n.Args, n.Returns)
	}

	scopeParent := parent
	if annotations != nil {
		scopeParent = annotations
	}
	fs := b.newScope(FunctionScope, n, n.Name, qualname, scopeParent)
	fi := &FunctionInfo{
		Node:       n,
		Scope:      fs,
		Name:       n.Name,
		Qualname:   qualname,
		IsAsync:    n.Async,
		Decorators: n.Decorators,
		Returns:    n.Returns,
		TypeParams: n.TypeParams,
	}
	b.info.Functions[n] = fi
	b.populateParameters(fs, n.Args, fi)
	fi.Defaults = countDefaults(n.Args)
	fi.Annotations = countAnnotations(n.Args, n.Returns)
	b.buildScope(fs)
}

func (b *builder) collectClassDef(parent *Scope, n *ast.ClassDef) {
	b.addBinding(parent, n.Name, ClassBinding, n.Span())
	for _, decorator := range n.Decorators {
		b.collectExpr(parent, decorator)
	}

	qualname := b.qualname(parent, n.Name)
	scopeParent := parent
	var annotations *Scope
	if len(n.TypeParams) > 0 {
		annotations = b.newAnnotationScope(parent, n, ClassAnnotation, "<generic parameters of "+n.Name+">", n.TypeParams, nil)
		scopeParent = annotations
	}
	for _, base := range n.Bases {
		b.collectExpr(scopeParent, base)
	}
	for _, keyword := range n.Keywords {
		b.collectExpr(scopeParent, keyword.Value)
	}

	cs := b.newScope(ClassScope, n, n.Name, qualname, scopeParent)
	info := &ClassInfo{
		Node:     n,
		Scope:    cs,
		Name:     n.Name,
		Qualname: qualname,
		Bases:    append([]ast.Expr(nil), n.Bases...),
		Keywords: append([]*ast.Keyword(nil), n.Keywords...),
	}
	for _, keyword := range n.Keywords {
		if keyword.Arg == "metaclass" {
			info.Metaclass = keyword.Value
		}
	}
	info.HasSlots, info.Slots = classSlots(n.Body)
	info.SetName = classSetNameCandidates(n.Body)
	b.info.Classes[n] = info

	b.buildScope(cs)
	b.addImplicitClassCell(cs, n)
}

func (b *builder) collectTypeAlias(parent *Scope, n *ast.TypeAlias) {
	if name, ok := n.Name.(*ast.Name); ok {
		b.collectTarget(parent, name, ast.StoreContext)
	}
	ann := b.newAnnotationScope(parent, n, AliasAnnotation, "<type alias "+typeAliasName(n)+">", n.TypeParams, n.Value)
	b.info.ScopeOf[n] = ann
	b.collectExpr(ann, n.Value)
}

// newAnnotationScope creates a PEP 695 annotation scope and binds its type
// parameters. Bounds are resolved inside the annotation scope.
func (b *builder) newAnnotationScope(parent *Scope, node ast.Node, kind AnnotationKind, label string, params []*ast.TypeParam, value ast.Expr) *Scope {
	qualname := b.qualname(parent, label)
	s := b.newScope(AnnotationScope, node, label, qualname, parent)
	info := &AnnotationInfo{Node: node, Kind: kind, Scope: s, Value: value}
	b.info.Annotations[node] = info

	seen := make(map[string]source.Range, len(params))
	for _, param := range params {
		if _, exists := seen[param.Name]; exists {
			b.errorf(param.Span(), CodeDuplicateTypeParam,
				"duplicate type parameter %q", param.Name)
		} else {
			seen[param.Name] = param.Span()
		}
		info.TypeParams = append(info.TypeParams, param.Name)
		b.addBinding(s, param.Name, TypeParamBinding, param.Span())
		if param.Bound != nil {
			b.collectExpr(s, param.Bound)
		}
	}
	return s
}

func (b *builder) collectDefaults(s *Scope, args *ast.Arguments) {
	if args == nil {
		return
	}
	for _, def := range args.Defaults {
		b.collectExpr(s, def)
	}
	for _, def := range args.KwDefaults {
		b.collectExpr(s, def)
	}
}

func (b *builder) collectAnnotationExprs(s *Scope, args *ast.Arguments, returns ast.Expr) {
	if args != nil {
		for _, param := range allParams(args) {
			b.collectExpr(s, param.Annotation)
		}
	}
	b.collectExpr(s, returns)
}
