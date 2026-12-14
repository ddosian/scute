package semantic

import (
	"github.com/ddosian/scute/internal/ast"
)

// resolveAll resolves every occurrence, classifies functions and validates
// scope declarations.
func (b *builder) resolveAll() {
	for _, fi := range b.info.Functions {
		fi.HasYield = fi.Scope.HasYield
		fi.HasYieldFrom = fi.Scope.HasYieldFrom
		fi.HasAwait = fi.Scope.HasAwait
		switch {
		case fi.IsAsync && fi.HasYield:
			fi.Kind = AsyncGeneratorFunction
		case fi.IsAsync:
			fi.Kind = CoroutineFunction
		case fi.HasYield:
			fi.Kind = GeneratorFunction
		default:
			fi.Kind = PlainFunction
		}
	}

	for _, s := range b.scopes {
		for _, occurrence := range s.Occurrences {
			b.resolveOccurrence(occurrence)
		}
	}
	for _, s := range b.scopes {
		b.validateDeclarations(s)
	}
}

func (b *builder) resolveOccurrence(o *Occurrence) {
	s := o.Scope
	name := o.Name.ID

	if s.Kind == ModuleScope {
		o.Resolution = GlobalResolution
		o.Binding = s.Bindings[name]
		return
	}
	if binding := s.Bindings[name]; binding != nil {
		o.Binding = binding
		if s.Kind == ClassScope {
			o.Resolution = ClassLocalResolution
		} else {
			o.Resolution = LocalResolution
		}
		return
	}
	if _, ok := s.Globals[name]; ok {
		o.Resolution = GlobalResolution
		o.Binding = b.info.Module.Bindings[name]
		return
	}
	if _, ok := s.Nonlocals[name]; ok {
		target := b.nonlocalTarget(s, name)
		if target != nil {
			o.Resolution = FreeResolution
			o.Binding = target
			b.markFree(s, target.Scope, target, name)
		}
		return
	}
	b.resolveFree(o)
}

// resolveFree resolves a name that is not local to s by walking enclosing
// scopes. Class scopes are not lexical parents for functions; they are skipped,
// except for the implicit __class__ cell.
func (b *builder) resolveFree(o *Occurrence) {
	s := o.Scope
	name := o.Name.ID

	for parent := s.Parent; parent != nil; parent = parent.Parent {
		if parent.Kind == ClassScope {
			if name == "__class__" && parent.ImplicitClassCell {
				if target := parent.Bindings["__class__"]; target != nil {
					o.Resolution = FreeResolution
					o.Binding = target
					b.markFree(s, parent, target, name)
					return
				}
			}
			continue
		}
		if parent.Kind == ModuleScope {
			o.Resolution = GlobalResolution
			o.Binding = parent.Bindings[name]
			return
		}
		if _, global := parent.Globals[name]; global {
			o.Resolution = GlobalResolution
			o.Binding = b.info.Module.Bindings[name]
			return
		}
		if binding := parent.Bindings[name]; binding != nil {
			o.Resolution = FreeResolution
			o.Binding = binding
			b.markFree(s, parent, binding, name)
			return
		}
	}

	o.Resolution = GlobalResolution
	o.Binding = b.info.Module.Bindings[name]
}

// markFree marks target as a cell and records the free-variable path from start
// up to the scope that owns the binding. Intermediate function-like scopes need
// the free variable so the closure can be passed through; class scopes in the
// path do not.
func (b *builder) markFree(start, owner *Scope, target *Binding, name string) {
	for s := start; s != nil && s != owner; s = s.Parent {
		if s.Kind == ModuleScope {
			continue
		}
		// Class bodies need the free variable too: methods are created in the
		// class body frame and receive their closure through it.
		s.Free[name] = target
	}
	target.IsCell = true
	owner.Cells[name] = target
}

// nonlocalTarget finds the binding a nonlocal declaration refers to: a local
// binding in an enclosing function-like scope, skipping class and module scopes.
func (b *builder) nonlocalTarget(s *Scope, name string) *Binding {
	for parent := s.Parent; parent != nil; parent = parent.Parent {
		switch parent.Kind {
		case ModuleScope:
			return nil
		case ClassScope:
			continue
		}
		if binding := parent.Bindings[name]; binding != nil {
			return binding
		}
	}
	return nil
}

// nonlocalCandidates returns the names bound in enclosing function-like
// scopes, which are the possible targets of a nonlocal declaration.
func (b *builder) nonlocalCandidates(s *Scope) []string {
	var names []string
	for parent := s.Parent; parent != nil; parent = parent.Parent {
		switch parent.Kind {
		case ModuleScope:
			return names
		case ClassScope:
			continue
		}
		for name := range parent.Bindings {
			names = append(names, name)
		}
	}
	return names
}

// validateDeclarations checks global/nonlocal rules for one scope.
func (b *builder) validateDeclarations(s *Scope) {
	if s.Kind == ModuleScope {
		for _, decl := range s.Nonlocals {
			b.errorf(decl.Span, CodeNonlocalAtModule,
				"nonlocal declaration not allowed at module level")
		}
	} else {
		for _, decl := range s.Nonlocals {
			target := b.nonlocalTarget(s, decl.Name)
			if target == nil {
				hint := suggestionHint(decl.Name, b.nonlocalCandidates(s))
				b.errorfHint(decl.Span, CodeNonlocalNoBinding, hint,
					"no binding for nonlocal %q found", decl.Name)
				continue
			}
			if target.Kind == TypeParamBinding {
				b.errorf(decl.Span, CodeNonlocalTypeParam,
					"nonlocal binding not allowed for type parameter %q", decl.Name)
				continue
			}
			// A nonlocal declaration itself makes the name a free variable and
			// the enclosing binding a cell, even without a later use.
			b.markFree(s, target.Scope, target, decl.Name)
		}
	}

	fi := b.info.Functions[s.Node]
	if fi != nil {
		for _, param := range fi.Params {
			if decl, ok := s.Globals[param.Name]; ok {
				b.errorf(decl.Span, CodeParameterGlobal,
					"name %q is parameter and global", param.Name)
			}
			if decl, ok := s.Nonlocals[param.Name]; ok {
				b.errorf(decl.Span, CodeParameterNonlocal,
					"name %q is parameter and nonlocal", param.Name)
			}
		}
	}

	for name, span := range s.Annotated {
		if _, ok := s.Globals[name]; ok {
			b.errorf(span, CodeAnnotatedGlobal,
				"annotated name %q can't be global", name)
		}
		if _, ok := s.Nonlocals[name]; ok {
			b.errorf(span, CodeAnnotatedGlobal,
				"annotated name %q can't be nonlocal", name)
		}
	}

	for _, decl := range s.Globals {
		b.checkPriorDeclaration(s, decl, true)
	}
	for _, decl := range s.Nonlocals {
		b.checkPriorDeclaration(s, decl, false)
	}
}

func (b *builder) checkPriorDeclaration(s *Scope, decl Declaration, global bool) {
	if _, annotated := s.Annotated[decl.Name]; annotated {
		return
	}
	if binding := s.Bindings[decl.Name]; binding != nil && binding.Kind == ParameterBinding {
		return
	}

	assigned := false
	for _, def := range s.Defs {
		if def.Name != decl.Name || def.Span.Start >= decl.Span.Start {
			continue
		}
		// Imports may legally precede a global/nonlocal declaration.
		if def.Kind == ImportBinding {
			continue
		}
		assigned = true
		break
	}
	if assigned {
		if global {
			b.errorf(decl.Span, CodeAssignedBeforeGlobal,
				"name %q is assigned to before global declaration", decl.Name)
		} else {
			b.errorf(decl.Span, CodeAssignedBeforeNonlocal,
				"name %q is assigned to before nonlocal declaration", decl.Name)
		}
		return
	}

	for _, occurrence := range s.Occurrences {
		if occurrence.Name.ID != decl.Name || occurrence.Context != ast.LoadContext {
			continue
		}
		if occurrence.Name.Span().Start >= decl.Span.Start {
			continue
		}
		if global {
			b.errorf(decl.Span, CodeUsedBeforeGlobal,
				"name %q is used prior to global declaration", decl.Name)
		} else {
			b.errorf(decl.Span, CodeUsedBeforeNonlocal,
				"name %q is used prior to nonlocal declaration", decl.Name)
		}
		return
	}
}
