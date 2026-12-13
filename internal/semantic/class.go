package semantic

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/source"
)

func (b *builder) addImplicitClassCell(cs *Scope, def *ast.ClassDef) {
	if !needsClassCell(def) {
		return
	}
	binding := &Binding{
		Name:   "__class__",
		Kind:   ImplicitBinding,
		Scope:  cs,
		Def:    def.Span(),
		Defs:   []source.Range{def.Span()},
		IsCell: true,
	}
	cs.Bindings["__class__"] = binding
	cs.Cells["__class__"] = binding
	cs.ImplicitClassCell = true
}

// needsClassCell reports whether a class needs the implicit __class__ cell.
// Only nested function/lambda code can capture it: direct class-body reads use
// LOAD_NAME and comprehensions in the class body skip class scope. Nested
// classes get their own cell.
func needsClassCell(def *ast.ClassDef) bool {
	for _, stmt := range def.Body {
		switch n := stmt.(type) {
		case *ast.FunctionDef:
			if functionNeedsClassCell(n.Body) {
				return true
			}
		case *ast.ClassDef:
			// Nested class supplies its own cell.
		default:
			if classBodyExprNeedsClassCell(stmt) {
				return true
			}
		}
	}
	return false
}

// functionNeedsClassCell scans a function body for __class__ or zero-argument
// super(). Nested classes have their own cell and are pruned.
func functionNeedsClassCell(stmts []ast.Stmt) bool {
	needed := false
	for _, stmt := range stmts {
		ast.Walk(stmt, func(node ast.Node) bool {
			if needed {
				return false
			}
			if class, ok := node.(*ast.ClassDef); ok {
				_ = class
				return false
			}
			if usesClassCell(node) {
				needed = true
				return false
			}
			return true
		})
	}
	return needed
}

// classBodyExprNeedsClassCell scans class-body statements for lambda bodies
// that use the class cell. Direct __class__ reads and comprehensions do not
// create a cell.
func classBodyExprNeedsClassCell(root ast.Node) bool {
	needed := false
	ast.Walk(root, func(node ast.Node) bool {
		if needed {
			return false
		}
		switch n := node.(type) {
		case *ast.FunctionDef, *ast.ClassDef:
			return false
		case *ast.ListComp, *ast.SetComp, *ast.DictComp, *ast.GeneratorExp:
			return false
		case *ast.Lambda:
			if functionNeedsClassCell([]ast.Stmt{&ast.ExprStmt{Value: n.Body}}) {
				needed = true
			}
			return false
		}
		return true
	})
	return needed
}

// usesClassCell reports whether node is a __class__ load or zero-argument
// super() call.
func usesClassCell(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.Name:
		return n.ID == "__class__" && n.Context == ast.LoadContext
	case *ast.Call:
		return isZeroArgSuper(n)
	}
	return false
}

// isZeroArgSuper reports whether call is super() with no arguments.
func isZeroArgSuper(call *ast.Call) bool {
	name, ok := call.Func.(*ast.Name)
	return ok && name.ID == "super" && len(call.Args) == 0 && len(call.Keywords) == 0
}

// addImplicitClassReference records the hidden __class__ free variable created
// by zero-argument super() in nested function code.
func (b *builder) addImplicitClassReference(start *Scope) {
	var classScope *Scope
	for s := start; s != nil; s = s.Parent {
		if s.Kind == ClassScope && s.ImplicitClassCell {
			classScope = s
			break
		}
	}
	if classScope == nil {
		return
	}
	binding := classScope.Bindings["__class__"]
	if binding == nil {
		return
	}
	for s := start; s != nil && s != classScope; s = s.Parent {
		if s.Kind == ClassScope || s.Kind == ModuleScope {
			continue
		}
		s.Free["__class__"] = binding
	}
}

func (b *builder) qualname(parent *Scope, name string) string {
	if parent == nil || parent.Kind == ModuleScope {
		return name
	}
	switch parent.Kind {
	case ClassScope:
		return parent.Qualname + "." + name
	default:
		return parent.Qualname + ".<locals>." + name
	}
}

func comprehensionLabel(node ast.Node) string {
	switch node.(type) {
	case *ast.ListComp:
		return "<listcomp>"
	case *ast.SetComp:
		return "<setcomp>"
	case *ast.DictComp:
		return "<dictcomp>"
	case *ast.GeneratorExp:
		return "<genexpr>"
	default:
		return "<comprehension>"
	}
}

func typeAliasName(n *ast.TypeAlias) string {
	if name, ok := n.Name.(*ast.Name); ok {
		return name.ID
	}
	return "<alias>"
}

func classSlots(body []ast.Stmt) (bool, []string) {
	for _, stmt := range body {
		assign, ok := stmt.(*ast.Assign)
		if !ok {
			continue
		}
		for _, target := range assign.Targets {
			name, ok := target.(*ast.Name)
			if !ok || name.ID != "__slots__" {
				continue
			}
			return true, slotNames(assign.Value)
		}
	}
	return false, nil
}

func slotNames(value ast.Expr) []string {
	switch n := value.(type) {
	case *ast.Constant:
		if n.Kind == ast.Str {
			return []string{n.Text}
		}
	case *ast.Tuple:
		return slotList(n.Elts)
	case *ast.List:
		return slotList(n.Elts)
	case *ast.Set:
		return slotList(n.Elts)
	}
	return nil
}

func slotList(elts []ast.Expr) []string {
	var out []string
	for _, elt := range elts {
		constant, ok := elt.(*ast.Constant)
		if !ok || constant.Kind != ast.Str {
			return nil
		}
		out = append(out, constant.Text)
	}
	return out
}

func classSetNameCandidates(body []ast.Stmt) []string {
	var out []string
	for _, stmt := range body {
		assign, ok := stmt.(*ast.Assign)
		if !ok {
			continue
		}
		if _, isCall := assign.Value.(*ast.Call); !isCall {
			continue
		}
		for _, target := range assign.Targets {
			if name, ok := target.(*ast.Name); ok {
				out = append(out, name.ID)
			}
		}
	}
	return out
}
