package semantic

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ast"
)

// Dump returns a stable textual symbol-table dump for golden tests and review.
func Dump(info *Info) string {
	if info == nil || info.Module == nil {
		return ""
	}
	var p dumper
	p.info = info
	p.scope(info.Module, 0)
	return p.b.String()
}

type dumper struct {
	info *Info
	b    strings.Builder
}

func (p *dumper) line(depth int, format string, args ...any) {
	p.b.WriteString(strings.Repeat("  ", depth))
	fmt.Fprintf(&p.b, format, args...)
	p.b.WriteByte('\n')
}

func (p *dumper) scope(s *Scope, depth int) {
	p.line(depth, "%s %q qualname=%q", s.Kind, s.Name, s.Qualname)
	if fi := p.functionInfo(s); fi != nil {
		async := ""
		if fi.IsAsync {
			async = " async"
		}
		lambda := ""
		if fi.IsLambda {
			lambda = " lambda"
		}
		p.line(depth+1, "function kind=%s%s%s defaults=%d annotations=%d decorators=%d",
			fi.Kind, async, lambda, fi.Defaults, fi.Annotations, len(fi.Decorators))
		for _, param := range fi.Params {
			flags := ""
			if param.HasDefault {
				flags += " default"
			}
			if param.HasAnnotation {
				flags += " annotated"
			}
			p.line(depth+2, "param %q %s%s @%s", param.Name, param.Kind, flags, param.Span)
		}
	}
	if ci := p.classInfo(s); ci != nil {
		p.line(depth+1, "class bases=%d metaclass=%t slots=%t set-name=%d mro=%s",
			len(ci.Bases), ci.Metaclass != nil, ci.HasSlots, len(ci.SetName), mroString(ci))
		if ci.HasSlots && len(ci.Slots) > 0 {
			p.line(depth+2, "slots %s", strings.Join(ci.Slots, ","))
		}
		if len(ci.SetName) > 0 {
			p.line(depth+2, "set-name-candidates %s", strings.Join(ci.SetName, ","))
		}
	}
	if ai := p.annotationInfo(s); ai != nil {
		p.line(depth+1, "annotation kind=%s type-params=%s", ai.Kind, strings.Join(ai.TypeParams, ","))
	}

	for _, name := range sortedKeys(s.Bindings) {
		binding := s.Bindings[name]
		flags := ""
		if binding.IsCell {
			flags += " cell"
		}
		p.line(depth+1, "binding %q %s%s @%s", binding.Name, binding.Kind, flags, binding.Def)
	}
	for _, name := range sortedKeys(s.Globals) {
		p.line(depth+1, "global %q @%s", name, s.Globals[name].Span)
	}
	for _, name := range sortedKeys(s.Nonlocals) {
		p.line(depth+1, "nonlocal %q @%s", name, s.Nonlocals[name].Span)
	}
	for _, name := range sortedKeys(s.Annotated) {
		p.line(depth+1, "annotated %q @%s", name, s.Annotated[name])
	}
	for _, name := range sortedKeys(s.Cells) {
		p.line(depth+1, "cell %q", name)
	}
	for _, name := range sortedKeys(s.Free) {
		target := s.Free[name]
		p.line(depth+1, "free %q -> %s %q", name, target.Scope.Kind, target.Scope.Name)
	}
	for _, occurrence := range s.Occurrences {
		binding := ""
		if occurrence.Binding != nil {
			binding = fmt.Sprintf(" -> %s %q", occurrence.Binding.Scope.Kind, occurrence.Binding.Scope.Name)
		}
		p.line(depth+1, "name %q %s @%s %s%s",
			occurrence.Name.ID, contextName(occurrence.Context),
			occurrence.Name.Span(), occurrence.Resolution, binding)
	}
	for _, child := range s.Children {
		p.scope(child, depth+1)
	}
}

func (p *dumper) functionInfo(s *Scope) *FunctionInfo {
	if s.Kind != FunctionScope && s.Kind != LambdaScope {
		return nil
	}
	return p.info.Functions[s.Node]
}

func (p *dumper) classInfo(s *Scope) *ClassInfo {
	if s.Kind != ClassScope {
		return nil
	}
	def, ok := s.Node.(*ast.ClassDef)
	if !ok {
		return nil
	}
	return p.info.Classes[def]
}

func (p *dumper) annotationInfo(s *Scope) *AnnotationInfo {
	if s.Kind != AnnotationScope || s.Node == nil {
		return nil
	}
	info := p.info.Annotations[s.Node]
	if info == nil || info.Scope != s {
		return nil
	}
	return info
}

func mroString(ci *ClassInfo) string {
	if ci.MRODeferred {
		return "deferred"
	}
	if ci.MRO == nil {
		return "none"
	}
	return strings.Join(ci.MRO, ",")
}

func contextName(ctx ast.ExprContext) string {
	switch ctx {
	case ast.LoadContext:
		return "load"
	case ast.StoreContext:
		return "store"
	case ast.DelContext:
		return "del"
	default:
		return "context"
	}
}
