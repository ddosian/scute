package semantic

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/source"
)

func (b *builder) populateParameters(s *Scope, args *ast.Arguments, fi *FunctionInfo) {
	if args == nil {
		return
	}
	positional := make([]*ast.Arg, 0, len(args.PosOnlyArgs)+len(args.Args))
	positional = append(positional, args.PosOnlyArgs...)
	positional = append(positional, args.Args...)
	positionalDefaultStart := len(positional) - len(args.Defaults)
	positionalOnlyCount := len(args.PosOnlyArgs)

	seen := make(map[string]source.Range)
	add := func(arg *ast.Arg, kind ParamKind, def ast.Expr) {
		if first, exists := seen[arg.Name]; exists {
			b.errorf(arg.Span(), CodeDuplicateParameter,
				"duplicate argument %q in function definition", arg.Name)
			b.notef(first, CodeDuplicateParameter,
				"first %q parameter defined here", arg.Name)
		} else {
			seen[arg.Name] = arg.Span()
		}
		b.addBinding(s, arg.Name, ParameterBinding, arg.Span())
		fi.Params = append(fi.Params, ParamInfo{
			Name:          arg.Name,
			Kind:          kind,
			Default:       def,
			Annotation:    arg.Annotation,
			HasDefault:    def != nil,
			HasAnnotation: arg.Annotation != nil,
			Span:          arg.Span(),
		})
	}

	for i, arg := range positional {
		kind := PositionalParam
		if i < positionalOnlyCount {
			kind = PositionalOnlyParam
		}
		var def ast.Expr
		if i >= positionalDefaultStart {
			def = args.Defaults[i-positionalDefaultStart]
		}
		add(arg, kind, def)
	}
	if args.VarArg != nil {
		add(args.VarArg, VarArgParam, nil)
	}
	for i, arg := range args.KwOnlyArgs {
		var def ast.Expr
		if i < len(args.KwDefaults) {
			def = args.KwDefaults[i]
		}
		add(arg, KeywordOnlyParam, def)
	}
	if args.KwArg != nil {
		add(args.KwArg, KwArgParam, nil)
	}
}

func countDefaults(args *ast.Arguments) int {
	if args == nil {
		return 0
	}
	n := len(args.Defaults)
	for _, def := range args.KwDefaults {
		if def != nil {
			n++
		}
	}
	return n
}

func countAnnotations(args *ast.Arguments, returns ast.Expr) int {
	n := 0
	if args != nil {
		for _, param := range allParams(args) {
			if param.Annotation != nil {
				n++
			}
		}
	}
	if returns != nil {
		n++
	}
	return n
}

func allParams(args *ast.Arguments) []*ast.Arg {
	var out []*ast.Arg
	out = append(out, args.PosOnlyArgs...)
	out = append(out, args.Args...)
	if args.VarArg != nil {
		out = append(out, args.VarArg)
	}
	out = append(out, args.KwOnlyArgs...)
	if args.KwArg != nil {
		out = append(out, args.KwArg)
	}
	return out
}
