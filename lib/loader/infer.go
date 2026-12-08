package loader

import (
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"

	"github.com/panyam/goutils/fn"
	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/value"
	// "log" // Uncomment for debugging
)

// InfErrorf makes an inference error at pos. Validate fills in its file.
func InfErrorf(pos Location, format string, args ...any) *decl.SourceError {
	return &decl.SourceError{Pos: pos, Msg: fmt.Sprintf(format, args...)}
}

type Inference struct {
	ErrorCollector

	// Path of the file being inferred (if provided)
	filePath string

	// Inference starts the root file
	rootFile *FileDecl

	// facts receives what inference learns about the file.
	facts *Facts
}

func NewInference(fp string, fd *FileDecl, facts *Facts) *Inference {
	return &Inference{
		filePath: fp,
		rootFile: fd,
		facts:    facts,
	}
}

// Begins type inference starting at the root file
func (i *Inference) Eval(rootEnv *Env[Node]) bool {
	file := i.rootFile
	if file == nil {
		i.AddErrors(fmt.Errorf("cannot infer types for nil FileDecl"))
		return false
	}

	// Ensure file is resolved
	if err := file.Resolve(); err != nil {
		i.AddErrors(err)
		return false
	}

	rootScope := NewRootTypeScope(rootEnv, i.facts)

	components, _ := file.GetComponents()
	systems, _ := file.GetSystems()
	aggregators, _ := file.Aggregators()
	nativeMethods, _ := file.GetNativeMethods()

	// Handle Aggregators: Infer types for system declarations
	for _, agg := range aggregators {
		i.EvalForAggregator(agg, rootScope.Push()) // System scope can see globals/imports from rootEnv
	}

	// Handle native methods
	for _, method := range nativeMethods {
		i.EvalForMethodSignature(method, nil, rootScope) // No component context
	}

	// First pass: Resolve TypeDecls in component parameter defaults, method parameters, and method return types.
	scopes := map[*ComponentDecl]*TypeScope{}
	for _, compDecl := range components {
		// Parameter defaults
		// start a new scope here
		scope := rootScope.PushComponent(compDecl)
		scopes[compDecl] = scope
		i.EvalForComponent(compDecl, scope)
	}
	for _, compDecl := range components {
		i.checkDependencyOverrides(compDecl, scopes[compDecl])
	}

	// Second pass: Infer types for system declarations
	for _, sysDecl := range systems {
		i.EvalForSystemDecl(sysDecl, rootScope.Push()) // System scope can see globals/imports from rootEnv
	}
	return false
}

func (i *Inference) EvalForAggregator(agg *AggregatorDecl, rootScope *TypeScope) (success bool) {
	// TODO _ duplicate of EvalForMethodSignature (without compDecl) - may be dedup or compress
	for _, param := range agg.Parameters {
		if param.TypeDecl != nil {
			resolvedParamType := rootScope.ResolveType(param.TypeDecl)
			if resolvedParamType == nil {
				i.Errorf(param.TypeDecl.Pos(), "unresolved type '%s' for parameter '%s' in aggregator '%s'", param.TypeDecl.Name, param.Name.Value, agg.Name.Value)
			} else {
				i.facts.Types.Set(param.TypeDecl, resolvedParamType)
			}
		} else {
			i.Errorf(param.Pos(), "parameter '%s' of aggregator '%s' has no type declaration", param.Name.Value, agg.Name.Value)
		}
	}
	if agg.ReturnType != nil {
		resolvedReturnType := rootScope.ResolveType(agg.ReturnType)
		if resolvedReturnType == nil {
			i.Errorf(agg.ReturnType.Pos(), "unresolved return type '%s' for aggregator '%s'", agg.ReturnType.Name, agg.Name.Value)
		} else {
			i.facts.Types.Set(agg.ReturnType, resolvedReturnType)
		}
	}
	return
}

func (i *Inference) EvalForComponent(compDecl *ComponentDecl, rootScope *TypeScope) (success bool) {
	params, _ := compDecl.Params()

	for _, paramDecl := range params { // Assuming direct field access or appropriate getter
		i.EvalForParamDecl(paramDecl, compDecl, rootScope)
	}

	// Now look at "uses"
	usesDecls, _ := compDecl.Dependencies()
	for _, usesDecl := range usesDecls { // Assuming direct field access or appropriate getter
		if !i.checkUsesShape(usesDecl) {
			return false
		}
		compTypeNode, foundCompType := rootScope.env.Get(usesDecl.ComponentName.Value)
		if !foundCompType {
			i.Errorf(usesDecl.ComponentName.Pos(),
				"component type '%s' not found for dependency '%s'",
				usesDecl.ComponentName.Value, usesDecl.Name.Value)
			return false
		}
		compDefinition, ok := compTypeNode.(*ComponentDecl)
		if !ok {
			i.Errorf(usesDecl.ComponentName.Pos(), "identifier '%s' used as component type for instance '%s' is not a component declaration (got %T)", usesDecl.ComponentName.Value, usesDecl.Name.Value, compTypeNode)
			return false
		}
		if compDefinition.IsInterface && usesDecl.Overrides != nil {
			typeName := compDefinition.Name.Value
			if usesDecl.List {
				typeName = "List[" + typeName + "]"
			}
			i.Errorf(usesDecl.ComponentName.Pos(), "dependency '%s': '%s' is an interface, so it can't be constructed; declare a reference (uses %s %s) for a parent to wire",
				usesDecl.Name.Value, compDefinition.Name.Value, usesDecl.Name.Value, typeName)
			return false
		}
		instanceType := usesFieldType(usesDecl, compDefinition)
		i.facts.Types.Set(usesDecl.Name, instanceType)
		if usesDecl.List {
			// The scope types the bare name by its declaration, so a list
			// field's name carries its List type rather than the item's.
			rootScope.env.Set(usesDecl.Name.Value, usesDecl.Name)
		} else {
			rootScope.env.Set(usesDecl.Name.Value, compDefinition)
		}
		i.facts.Uses.Set(usesDecl, compDefinition)

		// An override sets a field the component declares, param or uses,
		// native components included (#117).
		for _, o := range usesDecl.Overrides {
			param, _ := compDefinition.GetParam(o.Var.Value)
			dep, _ := compDefinition.GetDependency(o.Var.Value)
			if param == nil && dep == nil {
				i.Errorf(o.Var.Pos(), "dependency '%s': component '%s' has no param or dependency '%s' to override",
					usesDecl.Name.Value, compDefinition.Name.Value, o.Var.Value)
				return false
			}
		}
	}

	// Method signatures
	methods, _ := compDecl.Methods()
	for _, method := range methods {
		// First see if signatures are well typed
		i.EvalForMethodSignature(method, compDecl, rootScope)

		// Then enter body with a new scope
		if method.Body != nil {
			methodScope := rootScope.PushMethod(compDecl, method)
			i.EvalForBlockStmt(method.Body, methodScope)
			if method.ReturnType != nil && !alwaysReturns(method.Body) {
				i.Errorf(method.Name.Pos(), "method '%s.%s' declares return type %s but can end without returning a value", compDecl.Name.Value, method.Name.Value, method.ReturnType.Name)
			}
		}
	}
	return
}

// checkDependencyOverrides checks that an override setting a param gives a
// value of the param's type, and that an override wiring a dependency
// (`Store(d = disk)`) names a reference field, not one the child owns (#187),
// and passes a component the dependency accepts. It runs after every
// component in the file, so a sibling `uses` declared below the override has
// its type, and so does a param of a component inferred later (#201). A field typed by an interface or a native accepts any component
// with its methods, and calls on it dispatch on the wired instance (#188).
// Any other field takes only its declared component, since calls on it run
// the declared type's methods (#130).
func (i *Inference) checkDependencyOverrides(compDecl *ComponentDecl, scope *TypeScope) bool {
	usesDecls, _ := compDecl.Dependencies()
	for _, usesDecl := range usesDecls {
		compDefinition := i.facts.Uses.Of(usesDecl)
		if compDefinition == nil {
			continue
		}
		if usesDecl.Count != nil {
			got, ok := i.EvalForExprType(usesDecl.Count, scope)
			if got = derefType(got); ok && got != nil && !got.Equals(IntType) {
				i.Errorf(usesDecl.Count.Pos(), "dependency '%s': a List's count must be an Int, got %s", usesDecl.Name.Value, got.String())
				return false
			}
		}
		for _, o := range usesDecl.Overrides {
			if param, _ := compDefinition.GetParam(o.Var.Value); param != nil {
				want := i.facts.Types.Of(param.Name)
				got, ok := i.EvalForExprType(o.Value, scope)
				got = derefType(got)
				if ok && want != nil && got != nil && !assignable(got, want) {
					i.Errorf(o.Value.Pos(), "dependency '%s': '%s' is %s, but the override gives %s",
						usesDecl.Name.Value, o.Var.Value, want.String(), got.String())
					return false
				}
				continue
			}
			dep, _ := compDefinition.GetDependency(o.Var.Value)
			if dep == nil {
				continue
			}
			if dep.Overrides != nil {
				i.Errorf(o.Pos(), "dependency '%s': '%s' is owned by %s, which constructs it, so a parent can't wire it. To share it, %s declares it as 'uses %s %s'",
					usesDecl.Name.Value, o.Var.Value, compDefinition.Name.Value, compDefinition.Name.Value, dep.Name.Value, dep.ComponentName.Value)
				return false
			}
			wantDecl := i.facts.Uses.Of(dep)
			if wantDecl == nil {
				continue
			}
			want := usesFieldType(dep, wantDecl)
			got, ok := i.EvalForExprType(o.Value, scope)
			got = derefType(got)
			if !ok || got == nil || got.Equals(want) {
				continue
			}
			if dep.List || got.Tag == value.TypeTagList {
				i.Errorf(o.Value.Pos(), "dependency '%s': '%s' is %s, but the override gives %s",
					usesDecl.Name.Value, o.Var.Value, want.String(), got.String())
				return false
			}
			if gotInfo, isComp := got.Info.(*ComponentTypeInfo); isComp && got.Tag == value.TypeTagComponent && (wantDecl.IsInterface || wantDecl.IsNative) {
				if reason := i.unsatisfiedMethod(wantDecl, gotInfo.Decl); reason != "" {
					i.Errorf(o.Value.Pos(), "dependency '%s': '%s' needs %s, but %s",
						usesDecl.Name.Value, o.Var.Value, wantDecl.Name.Value, reason)
					return false
				}
				continue
			}
			i.Errorf(o.Value.Pos(), "dependency '%s': '%s' is %s, but the override gives %s",
				usesDecl.Name.Value, o.Var.Value, want.String(), got.String())
			return false
		}
	}
	return true
}

// unsatisfiedMethod says why comp doesn't have each of iface's methods with
// the same parameter types and return type, or returns "" when it does.
func (i *Inference) unsatisfiedMethod(iface, comp *ComponentDecl) string {
	wantMethods, _ := iface.Methods()
	for _, name := range slices.Sorted(maps.Keys(wantMethods)) {
		want := wantMethods[name]
		got, _ := comp.GetMethod(name)
		if got == nil {
			return fmt.Sprintf("%s has no method '%s'", comp.Name.Value, name)
		}
		if wantSig, gotSig := i.signature(want), i.signature(got); wantSig != gotSig {
			return fmt.Sprintf("%s.%s is %s, and %s.%s is %s", comp.Name.Value, name, gotSig, iface.Name.Value, name, wantSig)
		}
	}
	return ""
}

// signature prints a method's parameter and return types, such as
// "(Int, String) Bool", for comparing two methods.
func (i *Inference) signature(m *MethodDecl) string {
	typeName := func(td *TypeDecl) string {
		if t := i.facts.Types.Of(td); t != nil {
			return t.String()
		}
		return td.Name
	}
	var params []string
	for _, p := range m.Parameters {
		if p.TypeDecl == nil {
			params = append(params, "?")
			continue
		}
		params = append(params, typeName(p.TypeDecl))
	}
	sig := "(" + strings.Join(params, ", ") + ")"
	if m.ReturnType != nil {
		sig += " " + typeName(m.ReturnType)
	}
	return sig
}

// derefType gives the type a Ref points at, such as Int for `self.Size`,
// and returns any other type unchanged.
func derefType(t *Type) *Type {
	if t != nil && t.Tag == value.TypeTagRef {
		if info, ok := t.Info.(*RefTypeInfo); ok && info.ParamType != nil {
			return info.ParamType
		}
	}
	return t
}

// assignable reports whether a value of type got can be a param's default or
// override value when the param has type want. An Int fits a Float param,
// and a Range[int] fits a Range[float] one. A plain value fits a Range param
// as the one-point range `V .. V`. The runtime builds that range, or makes an
// int range a float one, when it sets the field (#201).
func assignable(got, want *Type) bool {
	if got.Equals(want) || (got.Equals(IntType) && want.Equals(FloatType)) {
		return true
	}
	if want.Tag == value.TypeTagRange {
		if got.Tag == value.TypeTagRange {
			got = got.Info.(*Type)
		}
		return assignable(got, want.Info.(*Type))
	}
	return false
}

func (i *Inference) EvalForParamDecl(paramDecl *ParamDecl, compDecl *ComponentDecl, rootScope *TypeScope) (success bool) {
	var resolvedParamType *Type

	// Ensure that if all succeeds the type for the param is set in the root scope
	defer func() {
		if success && resolvedParamType != nil {
			rootScope.Set(paramDecl.Name.Value, paramDecl.Name, resolvedParamType) // Register the parameter type in the scope
		}
	}()

	if paramDecl.TypeDecl != nil { // Type is explicitly declared
		resolvedParamType = rootScope.ResolveType(paramDecl.TypeDecl)
		if resolvedParamType == nil {
			i.Errorf(paramDecl.TypeDecl.Pos(), "unresolved type '%s' for parameter '%s' in component '%s'", paramDecl.TypeDecl.Name, paramDecl.Name.Value, compDecl.Name.Value)
			// Even if unresolved, continue to check default value if present, but this param is problematic.
		} else {
			i.facts.Types.Set(paramDecl.TypeDecl, resolvedParamType)
			i.facts.Types.Set(paramDecl.Name, resolvedParamType)
		}
	} else if paramDecl.DefaultValue != nil { // No explicit type, but has default value
		// Infer type from default value
		resolvedParamType, success = i.EvalForExprType(paramDecl.DefaultValue, rootScope)
		resolvedParamType = derefType(resolvedParamType)
		if success {
			if resolvedParamType != nil {
				i.facts.Types.Set(paramDecl.Name, resolvedParamType)
			} else {
				// Default value's type could not be inferred.
				i.Errorf(paramDecl.DefaultValue.Pos(), "could not infer type from default value for parameter '%s' in component '%s'", paramDecl.Name.Value, compDecl.Name.Value)
			}
		}
	} else { // No explicit type AND no default value
		i.Errorf(paramDecl.Pos(), "parameter '%s' in component '%s' has no type declaration and no default value", paramDecl.Name.Value, compDecl.Name.Value)
		return // Cannot proceed with this parameter
	}

	// If a default value exists, check its type against the (now hopefully resolved) parameter type.
	if paramDecl.TypeDecl != nil && paramDecl.DefaultValue != nil {
		defaultValueActualType, success := i.EvalForExprType(paramDecl.DefaultValue, rootScope)
		defaultValueActualType = derefType(defaultValueActualType)
		if success {
			if defaultValueActualType != nil {
				// Now, `resolvedParamType` should hold the type of the parameter,
				// either from its TypeDecl or inferred from the default value itself.
				if resolvedParamType != nil { // If we have an expected type for the param
					if !defaultValueActualType.Equals(resolvedParamType) {
						if !assignable(defaultValueActualType, resolvedParamType) {
							i.Errorf(paramDecl.DefaultValue.Pos(), "type mismatch for default value of parameter '%s' in component '%s': parameter type is %s, default value type is %s", paramDecl.Name.Value, compDecl.Name.Value, resolvedParamType.String(), defaultValueActualType.String())
						}
					}
				} else if paramDecl.TypeDecl != nil {
					// This means paramDecl.TypeDecl was specified but couldn't be resolved earlier,
					// yet we have a default value. This is an inconsistent state.
					// The earlier error about unresolved type for paramDecl.TypeDecl should cover this.
				}
			}
		}
	}
	return
}

// Infer/Check types for a method signature.  The body is not evaluated here
func (i *Inference) EvalForMethodSignature(method *MethodDecl, compDecl *ComponentDecl, rootScope *TypeScope) (errors []error) {
	compName := "global"
	if compDecl != nil {
		compName = compDecl.Name.Value
	}
	for _, param := range method.Parameters {
		if param.TypeDecl != nil {
			resolvedParamType := rootScope.ResolveType(param.TypeDecl)
			if resolvedParamType == nil {
				i.Errorf(param.TypeDecl.Pos(), "unresolved type '%s' for parameter '%s' in method '%s.%s'", param.TypeDecl.Name, param.Name.Value, compName, method.Name.Value)
			} else {
				i.facts.Types.Set(param.TypeDecl, resolvedParamType)
			}
		} else {
			i.Errorf(param.Pos(), "parameter '%s' of method '%s.%s' has no type declaration", param.Name.Value, compName, method.Name.Value)
		}
	}
	if method.ReturnType != nil {
		resolvedReturnType := rootScope.ResolveType(method.ReturnType)
		if resolvedReturnType == nil {
			i.Errorf(method.ReturnType.Pos(), "unresolved return type '%s' for method '%s.%s'", method.ReturnType.Name, compName, method.Name.Value)
		} else {
			i.facts.Types.Set(method.ReturnType, resolvedReturnType)
		}
	}
	return
}

func (i *Inference) EvalForStmt(stmt Stmt, scope *TypeScope) (returnType *Type, ok bool) {
	ok = true
	switch s := stmt.(type) {
	case *LetStmt:
		return i.EvalForLetStmt(s, scope)
	case *SetStmt:
		return i.EvalForSetStmt(s, scope)
	case *ExprStmt:
		return i.EvalForExprType(s.Expression, scope)
	case *ReturnStmt:
		return i.EvalForReturnStmt(s, scope)
	case *IfStmt:
		return i.EvalForIfStmt(s, scope)
	case *ForStmt:
		return i.EvalForForStmt(s, scope)
	case *BlockStmt:
		return i.EvalForBlockStmt(s, scope)
	default:
		i.Errorf(stmt.Pos(), "type inference for statement type %T not implemented yet: %v", stmt, stmt)
	}
	return
}

// EvalForReturnStmt infers the returned value's type and checks it against the
// enclosing method's declared return type. An Int may return from a Float
// method, as it may be passed to a Float parameter. A return inside a go
// block gives the go's value instead, so it isn't checked.
func (i *Inference) EvalForReturnStmt(s *ReturnStmt, scope *TypeScope) (*Type, bool) {
	var want *Type
	var name string
	if method := scope.Method(); method != nil && method.ReturnType != nil && !scope.InGo() {
		want = i.facts.Types.Of(method.ReturnType)
		name = method.Name.Value
		if comp := scope.Component(); comp != nil {
			name = comp.Name.Value + "." + name
		}
	}
	if s.ReturnValue == nil {
		if want != nil {
			return nil, i.Errorf(s.Pos(), "method '%s' must return a %s value", name, want)
		}
		return NilType, true
	}
	got, ok := i.EvalForExprType(s.ReturnValue, scope)
	if !ok || got == nil || want == nil {
		return got, ok
	}
	got = derefType(got)
	if !got.Equals(want) && !(got.Equals(IntType) && want.Equals(FloatType)) {
		return nil, i.Errorf(s.Pos(), "method '%s' returns %s but declares %s", name, got, want)
	}
	return got, ok
}

// i.EvalForExprType recursively infers the type of an expression and records it in i.facts.
func (i *Inference) EvalForExprType(expr Expr, scope *TypeScope) (inferred *Type, success bool) {
	if expr == nil {
		i.AddErrors(fmt.Errorf("cannot infer type for nil expression"))
		return nil, false
	}

	if i.facts.Types.Of(expr) != nil {
		return i.facts.Types.Of(expr), true
	}

	switch e := expr.(type) {
	case *LiteralExpr:
		inferred, success = i.EvalForLiteralExpr(e, scope)
	case *IdentifierExpr:
		inferred, success = i.EvalForIdentifierExpr(e, scope)
	case *BinaryExpr:
		inferred, success = i.EvalForBinaryExpr(e, scope)
	case *UnaryExpr:
		inferred, success = i.EvalForUnaryExpr(e, scope)
	case *MemberAccessExpr:
		inferred, success = i.EvalForMemberAccessExpr(e, scope)
	case *CallExpr:
		inferred, success = i.EvalForCallExpr(e, scope)
	case *TupleExpr:
		inferred, success = i.EvalForTupleExpr(e, scope)
	case *DistributeExpr:
		inferred, success = i.EvalForDistributeExpr(e, scope)
	case *SampleExpr:
		inferred, success = i.EvalForSampleExpr(e, scope)
	case *RangeExpr:
		inferred, success = i.EvalForRangeExpr(e, scope)
	case *IndexExpr:
		inferred, success = i.EvalForIndexExpr(e, scope)
	case *GoExpr:
		inferred, success = i.EvalForGoExpr(e, scope)
	case *WaitExpr:
		inferred, success = i.EvalForWaitExpr(e, scope)
		/*
			case *CaseExpr:
				if e.Body == nil {
					i.Errorf(e.Pos(), "CaseExpr at has no body")
					return nil, false
				}
				inferred, success = i.EvalForExprType(e.Body, scope)
		*/
	default:
		panic(fmt.Errorf("type inference not implemented for expression type %T at pos %s", expr, expr.Pos().LineColStr()))
	}

	if !success {
		return
	}

	i.facts.Types.Set(expr, inferred)
	return
}

func (i *Inference) EvalForLiteralExpr(expr *LiteralExpr, scope *TypeScope) (*Type, bool) {
	if LiteralValue(expr).IsNil() || LiteralValue(expr).Type == nil {
		log.Println("Value: ", LiteralValue(expr), LiteralValue(expr).Value)
		log.Println("Type: ", LiteralValue(expr).Type)
		log.Println("Expr: ", expr.Pos(), expr.String())
		i.Errorf(expr.Pos(), "literal expression has invalid internal Value or Type")
		return nil, false
	}
	return LiteralValue(expr).Type, true
}

func (i *Inference) EvalForIdentifierExpr(expr *IdentifierExpr, scope *TypeScope) (t *Type, ok bool) {
	t, ok = scope.Get(expr.Value)
	if !ok {
		return nil, i.Errorf(expr.Pos(), "identifier '%s' not found", expr.Value)
	}
	if t == nil {
		return nil, i.Errorf(expr.Pos(), "identifier '%s' resolved but its type is nil (internal error)", expr.Value)
	}
	return
}

func (i *Inference) EvalForMemberAccessExpr(expr *MemberAccessExpr, scope *TypeScope) (t *Type, ok bool) {
	receiverType, ok := i.EvalForExprType(expr.Receiver, scope)
	if !ok {
		return
	}
	if receiverType == nil {
		return nil, i.Errorf(expr.Pos(), "could not determine receiver type for member access '.%s'", expr.Member.Value)
	}
	memberName := expr.Member.Value

	// Enums are easy - they have a fixed set of values.
	if receiverType.Tag == value.TypeTagEnum {
		decl := receiverType.Info.(*EnumTypeInfo).Decl
		for _, valNode := range decl.Values {
			if valNode.Value == memberName {
				return receiverType, true
			}
		}
		return nil, i.Errorf(expr.Pos(), "value '%s' not found in enum '%s'", memberName, decl.Name.Value)
	}

	// before we drill into specific types, check if the receiver is a RefType
	// In this case resolve the specific component or value and then create a Ref value from this.
	// With memberAccessExpr, we always want to return References so they are resolved by the caller.
	// This will make Set statements work correctly.
	if receiverType.Tag == value.TypeTagRef {
		refTypeInfo := receiverType.Info.(*RefTypeInfo)
		if refTypeInfo.ParamType == nil {
			return nil, i.Errorf(expr.Pos(), "ref type '%s' has no parameter type declared", receiverType.String())
		}
		receiverType = refTypeInfo.ParamType // Use the parameter type as the receiver type
	}

	// Receiver MUST be a Component now
	if receiverType.Tag != value.TypeTagComponent {
		return nil, i.Errorf(expr.Pos(), "cannot access member '%s' on type %s; receiver is not an enum, component, or known type with this member", memberName, receiverType.String())
	}

	decl := receiverType.Info.(*ComponentTypeInfo).Decl
	if paramDecl, _ := decl.GetParam(memberName); paramDecl != nil {
		paramType := i.facts.Types.Of(paramDecl.Name)
		if paramType == nil {
			// Params are typed in declaration order, so this is a default that
			// refers to its own param or a later one (#149).
			return nil, i.Errorf(expr.Pos(), "'%s' is declared after this in component '%s'; a param's default can refer only to params declared before it", memberName, decl.Name.Value)
		}
		return RefType(decl, paramType), true
	}

	if usesDecl, _ := decl.GetDependency(memberName); usesDecl != nil {
		if scope.env == nil {
			return nil, i.Errorf(usesDecl.Pos(), "internal error: TypeScope.env is nil when resolving 'uses' dependency '%s' in component '%s'", memberName, decl.Name.Value)
		}

		depCompName := usesDecl.ComponentName.Value
		depCompDeclNode, found := scope.env.Get(depCompName)
		if !found {
			return nil, i.Errorf(usesDecl.Pos(), "'uses' dependency '%s' in component '%s' refers to unknown component type '%s'", memberName, decl.Name.Value, depCompName)
		}

		if depCompDecl, ok := depCompDeclNode.(*ComponentDecl); ok {
			i.facts.Uses.Set(usesDecl, depCompDecl)
			return RefType(decl, usesFieldType(usesDecl, depCompDecl)), true
		}
		return nil, i.Errorf(usesDecl.Pos(), "'uses' dependency '%s' in component '%s' resolved to a non-component type %T for '%s'", memberName, decl.Name.Value, depCompDeclNode, depCompName)
	}

	if methodDecl, _ := decl.GetMethod(memberName); methodDecl != nil {
		return MethodType(methodDecl), ok
	}

	return nil, i.Errorf(expr.Pos(), "member '%s' not found in component '%s' (type %s)", memberName, decl.Name.Value, receiverType)
}

func (i *Inference) EvalForBinaryExpr(expr *BinaryExpr, scope *TypeScope) (*Type, bool) {
	leftType, lok := i.EvalForExprType(expr.Left, scope)
	rightType, rok := i.EvalForExprType(expr.Right, scope)
	if !lok || !rok || leftType == nil || rightType == nil {
		return nil, i.Errorf(expr.Pos(), "could not determine type for one or both operands for binary expr ('%s')", expr.Operator)
	}
	leftType, rightType = derefType(leftType), derefType(rightType)

	switch expr.Operator {
	case "+", "-", "*", "/":
		if leftType.Equals(IntType) && rightType.Equals(IntType) {
			return IntType, true
		}
		if (leftType.Equals(IntType) || leftType.Equals(FloatType)) &&
			(rightType.Equals(IntType) || rightType.Equals(FloatType)) {
			return FloatType, true
		}
		if expr.Operator == "+" && leftType.Equals(StrType) && rightType.Equals(StrType) {
			return StrType, true
		}
		return nil, i.Errorf(expr.Pos(), "type mismatch for operator '%s': cannot apply to %s and %s", expr.Operator, leftType.String(), rightType.String())

	case "%":
		if leftType.Equals(IntType) && rightType.Equals(IntType) {
			return IntType, true
		}
		return nil, i.Errorf(expr.Pos(), "type mismatch for operator '%%': requires two integers, got %s and %s", leftType.String(), rightType.String())

	case "==", "!=", "<", "<=", ">", ">=":
		isLeftNumeric := leftType.Equals(IntType) || leftType.Equals(FloatType)
		isRightNumeric := rightType.Equals(IntType) || rightType.Equals(FloatType)

		if isLeftNumeric && isRightNumeric {
			return BoolType, true
		}
		if leftType.Equals(rightType) {
			/*
				if leftType.Tag == decl. TypeTagEnum {
					return BoolType, true
				}
				if leftType.Name == "List" || leftType.Name == "Tuple" || leftType.Name == "Outcomes" ||
					(leftType.OriginalDecl != nil && leftType.IsComponentType()) ||
					leftType.Name == "OpNode" || leftType.Name == "MethodReference" {
					return nil, i.Errorf(expr.Pos(), "type mismatch for comparison operator '%s': cannot compare complex type %s", expr.Operator, leftType.String())
				}
			*/
			return BoolType, true
		}
		return nil, i.Errorf(expr.Pos(), "type mismatch for comparison operator '%s': cannot compare %s and %s", expr.Operator, leftType.String(), rightType.String())

	case "&&", "||":
		if leftType.Equals(BoolType) && rightType.Equals(BoolType) {
			return BoolType, true
		}
		return nil, i.Errorf(expr.Pos(), "type mismatch for logical operator '%s': requires two booleans, got %s and %s", expr.Operator, leftType.String(), rightType.String())

	default:
		return nil, i.Errorf(expr.Pos(), "unsupported binary operator '%s'", expr.Operator)
	}
}

func (i *Inference) EvalForUnaryExpr(expr *UnaryExpr, scope *TypeScope) (*Type, bool) {
	rightType, ok := i.EvalForExprType(expr.Right, scope)
	if !ok || rightType == nil {
		return nil, i.Errorf(expr.Pos(), "could not determine type for operand of unary expr ('%s')", expr.Operator)
	}

	switch expr.Operator {
	case "!", "not":
		if !rightType.Equals(BoolType) {
			return nil, i.Errorf(expr.Pos(), "type mismatch for operator '!': requires boolean, got %s", rightType.String())
		}
		return BoolType, true
	case "-":
		if rightType.Equals(IntType) || rightType.Equals(FloatType) {
			return rightType, true
		}
		return nil, i.Errorf(expr.Pos(), "type mismatch for operator '-': requires integer or float, got %s", rightType.String())
	default:
		return nil, i.Errorf(expr.Pos(), "unsupported unary operator '%s'", expr.Operator)
	}
}

func (i *Inference) EvalForCallExpr(expr *CallExpr, scope *TypeScope) (*Type, bool) {
	if isLenCall(expr, scope) {
		return i.evalForLen(expr, scope)
	}
	funcType, ok := i.EvalForExprType(expr.Function, scope)
	if !ok || funcType == nil {
		return nil, i.Errorf(expr.Function.Pos(), "could not determine type of function/method being called ('%s')", expr.Function.String())
	}

	var returnType *Type = NilType
	var expectedParamTypes []*Type
	var funcNameForError string = expr.Function.String()

	if funcType.Tag != value.TypeTagMethod {
		return nil, i.Errorf(expr.Function.Pos(), "calling non-method type '%s' as function is not supported or function not found", funcType.String())
	}

	methodTypeInfo := funcType.Info.(*MethodTypeInfo)
	methodDecl := methodTypeInfo.Method

	// Attempt to construct a more descriptive name for error messages
	if mae, isMae := expr.Function.(*MemberAccessExpr); isMae {
		receiverStr := mae.Receiver.String() // Assuming String() is safe for resolved expressions
		if receiverStr != "" {
			funcNameForError = fmt.Sprintf("%s.%s", receiverStr, methodDecl.Name.Value)
		} else { // Fallback if receiver string is empty (e.g. if it was complex and String() was minimal)
			funcNameForError = methodDecl.Name.Value
		}
	} else { // Not a MemberAccessExpr, use method name directly
		funcNameForError = methodDecl.Name.Value
	}

	if methodDecl.ReturnType != nil {
		// Use ResolveType for resolving TypeDecl within the method's component context if needed
		// However, return/param types are usually resolved using the global/import scope during the first pass.
		// For now, assume methodDecl.ReturnType.Type() is sufficient or TypeDecl.Type() handles resolution.
		resolvedReturnType := scope.ResolveType(methodDecl.ReturnType) // Pass current scope
		if resolvedReturnType == nil {
			return nil, i.Errorf(methodDecl.ReturnType.Pos(), "method '%s' return TypeDecl ('%s') did not resolve to a valid Type", funcNameForError, methodDecl.ReturnType.Name)
		}
		returnType = resolvedReturnType
	}

	for _, paramDecl := range methodDecl.Parameters {
		if paramDecl.TypeDecl == nil {
			return nil, i.Errorf(paramDecl.Pos(), "parameter '%s' of method '%s' has no type declaration", paramDecl.Name.Value, funcNameForError)
		}
		paramSDLType := scope.ResolveType(paramDecl.TypeDecl) // Pass current scope
		if paramSDLType == nil {
			return nil, i.Errorf(paramDecl.TypeDecl.Pos(), "parameter '%s' of method '%s' has invalid TypeDecl ('%s')", paramDecl.Name.Value, funcNameForError, paramDecl.TypeDecl.Name)
		}
		expectedParamTypes = append(expectedParamTypes, paramSDLType)
	}

	if expr.NumArgs() != len(expectedParamTypes) {
		return nil, i.Errorf(expr.Pos(), "argument count mismatch for call to '%s': expected %d, got %d", funcNameForError, len(expectedParamTypes), expr.NumArgs())
	}

	if expr.IsNamed {
		for argname, argExpr := range expr.ArgMap {
			argType, ok := i.EvalForExprType(argExpr, scope)
			if !ok || argType == nil {
				return nil, i.Errorf(argExpr.Pos(), "could not determine type for argument '%s' of call to '%s'", argname, funcNameForError)
			}
			/*TODO - match with method param names and types
			if !argType.Equals(expectedParamTypes[idx]) {
				isIntToFloat := argType.Equals(IntType) && expectedParamTypes[idx].Equals(FloatType)
				if !isIntToFloat {
					return nil, i.Errorf(argExpr.Pos(), "type mismatch for argument %d of call to '%s': expected %s, got %s", idx, funcNameForError, expectedParamTypes[idx].String(), argType.String())
				}
			}
			*/
		}
	} else {
		for idx, argExpr := range expr.ArgList {
			argType, ok := i.EvalForExprType(argExpr, scope)
			if !ok || argType == nil {
				return nil, i.Errorf(argExpr.Pos(), "could not determine type for argument %d of call to '%s'", idx+1, funcNameForError)
			}
			if !argType.Equals(expectedParamTypes[idx]) {
				isIntToFloat := argType.Equals(IntType) && expectedParamTypes[idx].Equals(FloatType)
				if !isIntToFloat && argType.Tag == value.TypeTagRef {
					rti := argType.Info.(*RefTypeInfo)
					if rti.ParamType.Equals(IntType) || rti.ParamType.Equals(FloatType) {
						isIntToFloat = true
					}
				}
				if !isIntToFloat {
					log.Println("Error Arg Type: ", argType)
					return nil, i.Errorf(argExpr.Pos(), "type mismatch for argument %d of call to '%s': expected %s, got %s%s", idx, funcNameForError, expectedParamTypes[idx].String(), argType.String(), sampleHint(argType, expectedParamTypes[idx]))
				}
			}
		}
	}
	return returnType, true
}

func (i *Inference) EvalForTupleExpr(expr *TupleExpr, scope *TypeScope) (*Type, bool) {
	if len(expr.Children) == 0 {
		return nil, i.Errorf(expr.Pos(), "tuple expression must have at least one child (empty tuples not supported)")
	}
	childTypes, ok := i.EvalForExprList(expr.Children, scope)
	if !ok {
		return nil, ok
	}
	return TupleType(childTypes...), ok
}

func (inf *Inference) EvalForExprList(exprlist []Expr, scope *TypeScope) ([]*Type, bool) {
	childTypes := make([]*Type, len(exprlist))
	for i, childExpr := range exprlist {
		childType, ok := inf.EvalForExprType(childExpr, scope)
		if !ok || childType == nil {
			return nil, inf.Errorf(childExpr.Pos(), "could not determine type for tuple element %d", i+1)
		}
		childTypes[i] = childType
	}
	return childTypes, true
}

func (inf *Inference) EvalForDistributeExpr(expr *DistributeExpr, scope *TypeScope) (*Type, bool) {
	var commonBodyType *Type
	if len(expr.Cases) == 0 && expr.Default == nil {
		return nil, inf.Errorf(expr.Pos(), "distribute expression must have at least one case or a default")
	}
	if expr.TotalProb != nil {
		totalProbType, ok := inf.EvalForExprType(expr.TotalProb, scope)
		totalProbType = derefType(totalProbType)
		if !ok || (totalProbType != nil && !(totalProbType.Equals(IntType) || totalProbType.Equals(FloatType))) {
			return nil, inf.Errorf(expr.TotalProb.Pos(), "total probability of distribute expr must be numeric, got %s", totalProbType.String())
		}
	}

	for i, caseExpr := range expr.Cases {
		if caseExpr.Condition == nil { // Should be caught by parser
			return nil, inf.Errorf(caseExpr.Pos(), "DistributeExpr case %d has no condition", i)
		}
		condType, ok := inf.EvalForExprType(caseExpr.Condition, scope)
		if !ok {
			return nil, false
		}
		condType = derefType(condType)
		if !(condType.Equals(FloatType) || condType.Equals(IntType)) {
			return nil, inf.Errorf(caseExpr.Condition.Pos(), "condition of distribute case %d must be numeric (for weight), got %s", i, condType.String())
		}
		if caseExpr.Body == nil { // Should be caught by parser
			return nil, inf.Errorf(caseExpr.Pos(), "DistributeExpr case %d has no body", i)
		}
		bodyType, ok := inf.EvalForExprType(caseExpr.Body, scope)
		if !ok {
			// return nil, inf.Errorf(caseExpr.Body.Pos(), "error inferring type for body of case %d in distribute expr: %w", i, err)
			return nil, ok
		}
		if bodyType == nil {
			return nil, inf.Errorf(caseExpr.Pos(), "could not determine type for body of case %d in distribute expr", i)
		}
		if commonBodyType == nil {
			commonBodyType = bodyType
		} else if unified := unifyDistBody(commonBodyType, bodyType); unified != nil {
			commonBodyType = unified
		} else {
			return nil, inf.Errorf(expr.Pos(), "type mismatch in distribute expr cases: expected %s (from case 0), got %s for case %d", commonBodyType.String(), bodyType.String(), i)
		}
	}

	if expr.Default != nil {
		defaultType, ok := inf.EvalForExprType(expr.Default, scope)
		if !ok || defaultType == nil {
			return nil, inf.Errorf(expr.Default.Pos(), "could not determine type for default case of distribute expr")
		}
		if commonBodyType == nil {
			commonBodyType = defaultType
		} else if unified := unifyDistBody(commonBodyType, defaultType); unified != nil {
			commonBodyType = unified
		} else {
			return nil, inf.Errorf(expr.Pos(), "type mismatch between distribute expr cases and default: expected %s, got %s for default", commonBodyType.String(), defaultType.String())
		}
	}
	if commonBodyType == nil {
		return nil, inf.Errorf(expr.Pos(), "distribute expr has no effective common type")
	}
	return OutcomesType(commonBodyType), true
}

func (i *Inference) EvalForSampleExpr(expr *SampleExpr, scope *TypeScope) (*Type, bool) {
	fromType, ok := i.EvalForExprType(expr.FromExpr, scope)
	if !ok || fromType == nil {
		return nil, i.Errorf(expr.Pos(), "could not determine type for 'from' expression of sample expr")
	}

	// If the 'from' expression is a reference, we need to look at the type it refers to.
	if fromType.Tag == value.TypeTagRef {
		refInfo, ok := fromType.Info.(*RefTypeInfo)
		if !ok || refInfo == nil || refInfo.ParamType == nil {
			return nil, i.Errorf(expr.Pos(), "internal error: invalid RefType information for sample expression")
		}
		fromType = refInfo.ParamType // Dereference to the actual type of the parameter/dependency
	}

	if drawn := sampledType(fromType); drawn != nil {
		return drawn, true
	}
	if elem := componentListElem(fromType); elem != nil {
		return elem, true
	}
	return nil, i.Errorf(expr.Pos(), "type mismatch for sample expression: 'from' expression must be Outcomes[T], Range[T] or a List of components, got %s", fromType.String())
}

// sampledType is the type `sample` gives for a value of type t, or nil when
// t can't be sampled. A dist whose buckets hold ranges draws a bucket and
// then draws from its range, so Outcomes[Range[T]] gives T (#201).
func sampledType(t *Type) *Type {
	if t == nil || t.Info == nil || (t.Tag != value.TypeTagOutcomes && t.Tag != value.TypeTagRange) {
		return nil
	}
	elem := t.Info.(*Type)
	if t.Tag == value.TypeTagOutcomes && elem.Tag == value.TypeTagRange {
		return elem.Info.(*Type)
	}
	return elem
}

// sampleHint suggests `sample` when got is a dist or range whose draws would
// fit want, as in `delay(8ms .. 12ms)`.
func sampleHint(got, want *Type) string {
	if drawn := sampledType(got); drawn != nil && assignable(drawn, want) {
		return "; draw a value from it with 'sample'"
	}
	return ""
}

// unifyDistBody gives the bucket type for a dist with buckets of types a and
// b, or nil if they don't fit together. A T bucket next to a Range[T] bucket
// becomes the range `V .. V`, so the dist is Outcomes[Range[T]] (#201).
func unifyDistBody(a, b *Type) *Type {
	if a.Equals(b) {
		return a
	}
	if a.Tag == value.TypeTagRange && b.Equals(a.Info.(*Type)) {
		return a
	}
	if b.Tag == value.TypeTagRange && a.Equals(b.Info.(*Type)) {
		return b
	}
	return nil
}

// EvalForRangeExpr types `low .. high` and `low .. mode .. high` (#201). Every
// bound is an Int or a Float. The range is Range[int] when every bound is an
// Int, and Range[float] otherwise. When every bound is a constant, it checks
// low <= mode <= high here; the runtime checks computed bounds.
func (i *Inference) EvalForRangeExpr(expr *RangeExpr, scope *TypeScope) (*Type, bool) {
	elem := IntType
	bounds := []Expr{expr.Low, expr.Mode, expr.High}
	if expr.Mode == nil {
		bounds = []Expr{expr.Low, expr.High}
	}
	consts := make([]float64, 0, len(bounds))
	for _, b := range bounds {
		t, ok := i.EvalForExprType(b, scope)
		if !ok || t == nil {
			return nil, false
		}
		t = derefType(t)
		if t.Equals(FloatType) {
			elem = FloatType
		} else if !t.Equals(IntType) {
			return nil, i.Errorf(b.Pos(), "a range bound must be an Int or a Float, got %s", t.String())
		}
		if c, ok := constantNumber(b); ok {
			consts = append(consts, c)
		}
	}
	if len(consts) == len(bounds) {
		low, high := consts[0], consts[len(consts)-1]
		if low > high {
			return nil, i.Errorf(expr.Pos(), "range %s has its low bound above its high bound", expr.String())
		}
		if expr.Mode != nil && (consts[1] < low || consts[1] > high) {
			return nil, i.Errorf(expr.Mode.Pos(), "range %s has its mode outside its bounds", expr.String())
		}
	}
	if expr.Family != nil {
		if !i.checkRangeFamily(expr, elem, consts, len(consts) == len(bounds), scope) {
			return nil, false
		}
	}
	return RangeType(elem), true
}

// checkRangeFamily checks `low .. high using name(args)` (#202): the name is
// in core.Families, the arguments are numbers and match its parameters, and
// the range is a Float range. With constant bounds and arguments it runs the
// family's own check, such as low <= median < p99 <= high for lognormal.
func (i *Inference) checkRangeFamily(expr *RangeExpr, elem *Type, bounds []float64, constBounds bool, scope *TypeScope) bool {
	call := expr.Family
	if expr.Mode != nil {
		return i.Errorf(call.Pos(), "a triangle range takes no 'using'; drop the mode or the family")
	}
	name, err := usingName(call.Function)
	if err != nil {
		return i.Errorf(call.Function.Pos(), "%v", err)
	}
	if call.IsNamed {
		return i.Errorf(call.Pos(), "'using' on a range takes a family and its arguments, such as lognormal(20ms, 120ms)")
	}
	family := core.Families[name.Value]
	if family == nil {
		return i.Errorf(name.Pos(), "unknown range family '%s'; the known families are %s", name.Value, core.FamilyNames())
	}
	if len(call.ArgList) != len(family.Params) {
		return i.Errorf(call.Pos(), "%s takes %d arguments (%s), got %d", family.Name, len(family.Params), strings.Join(family.Params, ", "), len(call.ArgList))
	}
	args := make([]float64, 0, len(call.ArgList))
	for k, a := range call.ArgList {
		t, ok := i.EvalForExprType(a, scope)
		if !ok || t == nil {
			return false
		}
		if t = derefType(t); !t.Equals(FloatType) && !t.Equals(IntType) {
			return i.Errorf(a.Pos(), "%s's %s must be an Int or a Float, got %s", family.Name, family.Params[k], t.String())
		}
		if c, ok := constantNumber(a); ok {
			args = append(args, c)
		}
	}
	if !elem.Equals(FloatType) {
		return i.Errorf(expr.Pos(), "range %s has Int bounds, and 'using' takes a Float range; write the bounds as floats or durations", expr.String())
	}
	if constBounds && len(args) == len(call.ArgList) {
		if err := family.Check(bounds[0], bounds[1], args); err != nil {
			return i.Errorf(call.Pos(), "range %s: %v", expr.String(), err)
		}
	}
	return true
}

// constantNumber gives the value of a numeric literal, negated or not.
func constantNumber(e Expr) (float64, bool) {
	neg := 1.0
	if u, ok := e.(*UnaryExpr); ok && u.Operator == "-" {
		neg, e = -1, u.Right
	}
	lit, ok := e.(*LiteralExpr)
	if !ok {
		return 0, false
	}
	v := LiteralValue(lit)
	switch {
	case v.Type.Equals(IntType):
		return neg * float64(v.IntVal()), true
	case v.Type.Equals(FloatType):
		return neg * v.FloatVal(), true
	}
	return 0, false
}

// EvalForGoExpr infers the type of an GoExpr (e.g., list[0], string[1]).
// For Go expressions the block statement MUST contain a return statement which indicates the value of the future
// If there are multiple return statements (due to multiple paths) they all should be the same
// Return type is the Future[ReturnType]
func (i *Inference) EvalForGoExpr(expr *GoExpr, scope *TypeScope) (returnType *Type, ok bool) {
	var loopType *Type
	ok = true
	if expr.LoopExpr != nil {
		loopType, ok = i.EvalForExprType(expr.LoopExpr, scope)
		loopType = derefType(loopType)
	}
	bodyScope := scope.PushGo()
	if expr.Var != nil {
		elem := componentListElem(loopType)
		if loopType != nil && elem == nil {
			return nil, i.Errorf(expr.LoopExpr.Pos(), "'gobatch %s in' takes a List of components, got %s", expr.Var.Value, loopType.String())
		}
		if elem != nil {
			if err := bodyScope.Set(expr.Var.Value, expr.Var, elem); err != nil {
				ok = i.Errorf(expr.Var.Pos(), "%v", err)
			}
		}
		loopType = IntType
	}

	var bodyType *Type
	var ok2 bool
	if expr.Stmt != nil {
		bodyType, ok2 = i.EvalForStmt(expr.Stmt, bodyScope)
	} else {
		bodyType, ok2 = i.EvalForExprType(expr.Expr, scope)
	}
	ok = ok && ok2
	if bodyType == nil {
		return nil, i.Errorf(expr.Pos(), "Go body must be a call expression or a block statment that returns a value")
	}
	i.facts.Types.Set(expr, bodyType)
	return FutureType(bodyType, loopType), ok
}

// EvalForWaitExpr ensures that the Aggregator input types matches the future types.
func (i *Inference) EvalForWaitExpr(expr *WaitExpr, scope *TypeScope) (returnedType *Type, ok bool) {
	ok = true
	var futureTypes []*Type
	for _, ftIdent := range expr.FutureNames {
		ftType, ok2 := i.EvalForExprType(ftIdent, scope)
		ok = ok && ok2
		if ftType.Tag != value.TypeTagFuture {
			i.Errorf(ftIdent.Pos(), "Expected Future type, found: %T", ftType)
		} else {
			resFutureType := value.ResolvedFutureType(ftType)
			futureTypes = append(futureTypes, resFutureType)
		}
	}

	if expr.AggregatorName == nil {
		if len(futureTypes) == 1 {
			return futureTypes[0], ok
		} else {
			return TupleType(futureTypes...), ok
		}
	}

	if _, err := usingName(expr.AggregatorName); err != nil {
		return nil, i.Errorf(expr.AggregatorName.Pos(), "%v", err)
	}
	aggType, ok2 := i.EvalForExprType(expr.AggregatorName, scope)
	ok = ok && ok2
	for _, arg := range expr.AggregatorArgs {
		_, ok2 = i.EvalForExprType(arg, scope)
		ok = ok && ok2
	}
	for _, arg := range expr.AggregatorParams {
		_, ok2 = i.EvalForExprType(arg, scope)
		ok = ok && ok2
	}

	// TODO - ensure aggType's inputs are same as the tuple's
	if aggType.Tag != value.TypeTagMethod {
		i.Errorf(expr.AggregatorName.Pos(), "Aggregator must be a method, Found: %T", aggType)
		return nil, false
	}

	// Return the method's return type for now

	returnedType = i.facts.Types.Of(aggType.Info.(*MethodTypeInfo).Aggregator.ReturnType)
	return
}

// EvalForIndexExpr infers the type of an IndexExpr (e.g., list[0], string[1]).
func (i *Inference) EvalForIndexExpr(expr *IndexExpr, scope *TypeScope) (*Type, bool) {
	receiverType, ok := i.EvalForExprType(expr.Receiver, scope)
	if !ok || receiverType == nil {
		return nil, i.Errorf(expr.Receiver.Pos(), "could not determine type of receiver for index expression")
	}

	keyType, ok := i.EvalForExprType(expr.Key, scope)
	if !ok || keyType == nil {
		return nil, i.Errorf(expr.Key.Pos(), "could not determine type of key for index expression")
	}

	receiverType = derefType(receiverType)
	if componentListElem(receiverType) != nil {
		return nil, i.Errorf(expr.Pos(), "an index into a List of components isn't supported yet; pick an item with 'sample %s' (#224)", expr.Receiver.String())
	}
	switch receiverType.Tag {
	case value.TypeTagList:
		if !keyType.Equals(IntType) {
			return nil, i.Errorf(expr.Key.Pos(), "list index must be an integer, got %s", keyType.String())
		}
		// The element type is stored in receiverType.Info for ListType
		elementType, isType := receiverType.Info.(*Type)
		if !isType || elementType == nil {
			return nil, i.Errorf(expr.Receiver.Pos(), "internal error: ListType has invalid element type information")
		}
		return elementType, true

	case value.TypeTagSimple:
		if !receiverType.Equals(value.StrType) {
			return nil, i.Errorf(expr.Key.Pos(), "receiver for Simple types must be a string, got %s", receiverType.String())
		}

		if !keyType.Equals(IntType) {
			return nil, i.Errorf(expr.Key.Pos(), "string index must be an integer, got %s", keyType.String())
		}
		// Indexing a string results in a string (character)
		return StrType, true

	case value.TypeTagTuple:
		if !keyType.Equals(IntType) {
			return nil, i.Errorf(expr.Key.Pos(), "tuple index must be an integer, got %s", keyType.String())
		}
		// For tuples, we can only determine the specific element type if the key is a compile-time integer literal.
		if keyLiteral, isLiteral := expr.Key.(*LiteralExpr); isLiteral && LiteralValue(keyLiteral).Type.Equals(IntType) {
			indexVal, err := LiteralValue(keyLiteral).GetInt()
			if err != nil {
				// Should not happen if type is IntType, but defensive
				return nil, i.Errorf(expr.Key.Pos(), "internal error: could not get int value from int literal for tuple index")
			}

			tupleElementTypes, isTypeList := receiverType.Info.([]*Type)
			if !isTypeList {
				return nil, i.Errorf(expr.Receiver.Pos(), "internal error: TupleType has invalid element type information")
			}

			if indexVal < 0 || int(indexVal) >= len(tupleElementTypes) {
				return nil, i.Errorf(expr.Key.Pos(), "tuple index %d out of bounds (len %d)", indexVal, len(tupleElementTypes))
			}
			return tupleElementTypes[indexVal], true
		}
		// If the key is not an integer literal, we cannot statically determine which tuple element is accessed.
		// For now, we'll disallow non-literal integer indexing for tuples in type inference.
		// A more advanced system might return a union type or a generic "any_tuple_element" type.
		return nil, i.Errorf(expr.Key.Pos(), "tuple index must be an integer literal for precise type inference")

	case value.TypeTagOutcomes:
		// It's generally an error to directly index an Outcomes[T] type.
		// The user should use 'sample' first to get a concrete value.
		return nil, i.Errorf(expr.Receiver.Pos(), "cannot directly index an Outcomes type; use 'sample' first to get a concrete value (e.g., 'let concrete_list = sample my_outcomes_list; concrete_list[0]')")

	default:
		return nil, i.Errorf(expr.Receiver.Pos(), "type %s is not indexable", receiverType.String())
	}
}

// --- Statement Type Inference ---

func (i *Inference) EvalForSetStmt(s *SetStmt, scope *TypeScope) (returnType *Type, ok bool) {
	valType, ok := i.EvalForExprType(s.Value, scope)
	if !ok || valType == nil {
		return
	}

	// Evaluate the lhs type
	lhsType, ok := i.EvalForExprType(s.TargetExpr, scope)
	if !ok || lhsType == nil {
		return
	}

	// LHS MUST be a RefType
	if lhsType.Tag != value.TypeTagRef {
		return nil, i.Errorf(s.Pos(), "Cannot assign to a non ref type lhs.  Found: %s", lhsType.String())
	}

	// Make sure lhs ref type's param type and valtype match
	if !lhsType.Info.(*RefTypeInfo).ParamType.Equals(valType) {
		return nil, i.Errorf(s.Pos(), "LHS Type (%s) != RHS Type (%s)", lhsType.String(), valType.String())
	}
	return
}

func (i *Inference) EvalForLetStmt(l *LetStmt, scope *TypeScope) (returnType *Type, ok bool) {
	valType, ok := i.EvalForExprType(l.Value, scope)
	if !ok || valType == nil {
		i.Errorf(l.Pos(), "cannot infer types for (%s) in Let stmt", strings.Join(fn.Map(l.Variables, func(v *IdentifierExpr) string { return v.Value }), ", "))
		return nil, false
	}
	if len(l.Variables) == 1 {
		varIdent := l.Variables[0]
		if errSet := scope.Set(varIdent.Value, varIdent, valType); errSet != nil {
			ok = ok && i.Errorf(varIdent.Pos(), "%v", errSet)
		}
	} else if len(l.Variables) > 1 {
		if valType.Tag == value.TypeTagTuple && len(valType.Info.([]*Type)) == len(l.Variables) {
			childTypes := valType.Info.([]*Type)
			for idx, varIdent := range l.Variables {
				elemType := childTypes[idx]
				if errSet := scope.Set(varIdent.Value, varIdent, elemType); errSet != nil {
					ok = i.Errorf(varIdent.Pos(), "%v", errSet)
				}
			}
		} else {
			i.Errorf(l.Pos(), "let statement assigns to %d variables, but value type %s is not a matching tuple of %d elements", len(l.Variables), valType.String(), len(l.Variables))
		}
	}
	return
}

func (i *Inference) EvalForIfStmt(s *IfStmt, scope *TypeScope) (returnType *Type, ok bool) {
	condType, ok2 := i.EvalForExprType(s.Condition, scope)
	ok = ok2
	if ok2 && condType != nil && !condType.Equals(BoolType) {
		i.Errorf(s.Condition.Pos(), "if condition must be boolean, got %s", condType.String())
	}

	var thenType, elseType *Type
	if s.Then != nil {
		thenType, ok2 = i.EvalForStmt(s.Then, scope)
		ok = ok && ok2
	}
	if s.Else != nil {
		elseType, ok2 = i.EvalForStmt(s.Else, scope)
		ok = ok && ok2
	}

	return thenType.Union(elseType), ok
}

func (i *Inference) EvalForForStmt(f *ForStmt, scope *TypeScope) (returnType *Type, ok bool) {
	ok = true
	condType, condOk := i.EvalForExprType(f.Condition, scope)
	if !condOk {
		return nil, false
	}
	condType = derefType(condType)
	bodyScope := scope.Push()
	if f.Var != nil {
		elem := componentListElem(condType)
		if elem == nil {
			return nil, i.Errorf(f.Condition.Pos(), "'for %s in' takes a List of components, got %s", f.Var.Value, condType.String())
		}
		if err := bodyScope.Set(f.Var.Value, f.Var, elem); err != nil {
			ok = i.Errorf(f.Var.Pos(), "%v", err)
		}
	} else if !condType.Equals(BoolType) && !condType.Equals(IntType) {
		ok = i.Errorf(f.Pos(), "For loop condition can be bool or int, found: %s", condType.String())
	}

	// Evaluate block
	bodyType, ok2 := i.EvalForStmt(f.Body, bodyScope)
	ok = ok && ok2
	returnType = ListType(bodyType)
	return
}

/*
	if currentMethod := scope.Method(); currentMethod != nil {
		var expectedReturnType *Type = NilType
		if currentMethod.ReturnType != nil {
			// Ensure the method's ReturnType (a TypeDecl) is resolved to a *Type
			resolvedExpectedType := i.facts.Types.Of(currentMethod.ReturnType) // Or .ResolveType(scope)
			if resolvedExpectedType == nil {
				i.Errorf(currentMethod.ReturnType.Pos(), "method '%s' has an unresolvable return TypeDecl", currentMethod.Name.Value)
				return false
			}
			expectedReturnType = resolvedExpectedType
		}
		if !actualReturnType.Equals(expectedReturnType) {
			isPromotion := actualReturnType.Equals(IntType) && expectedReturnType.Equals(FloatType)
			if !isPromotion {
				i.Errorf(s.Pos(), "return type mismatch for method '%s': expected %s, got %s", currentMethod.Name.Value, expectedReturnType.String(), actualReturnType.String())
			}
		}
	} else {
		i.Errorf(s.Pos(), "return statement found outside of a method definition")
	}
*/

func (i *Inference) EvalForBlockStmt(block *BlockStmt, parentScope *TypeScope) (returnType *Type, ok bool) {
	ok = true
	returnType = value.VoidType
	blockScope := parentScope.Push()
	for _, stmt := range block.Statements {
		r1, ok2 := i.EvalForStmt(stmt, blockScope)
		ok = ok && ok2
		if _, ok3 := stmt.(*ReturnStmt); ok3 {
			returnType = r1
			break
		}
	}
	return
}

func (i *Inference) EvalForSystemDecl(systemDecl *SystemDecl, nodeScope *TypeScope) (returnType *Type, ok bool) {
	ok = true

	// Resolve system parameters: each parameter is a typed component reference
	for _, param := range systemDecl.Parameters {
		if param.TypeDecl == nil {
			return nil, i.Errorf(param.Pos(), "system parameter '%s' has no type", param.Name.Value)
		}
		compTypeNode, foundCompType := nodeScope.env.Get(param.TypeDecl.Name)
		if !foundCompType {
			return nil, i.Errorf(param.Pos(), "component type '%s' not found for system parameter '%s'", param.TypeDecl.Name, param.Name.Value)
		}
		compDefinition, ok2 := compTypeNode.(*ComponentDecl)
		if !ok2 {
			return nil, i.Errorf(param.Pos(), "type '%s' for system parameter '%s' is not a component declaration (got %T)", param.TypeDecl.Name, param.Name.Value, compTypeNode)
		}
		if compDefinition.IsInterface {
			return nil, i.Errorf(param.TypeDecl.Pos(), "system parameter '%s': '%s' is an interface, so the system can't construct it", param.Name.Value, compDefinition.Name.Value)
		}
		instanceType := ComponentType(compDefinition)
		nodeScope.env.Set(param.Name.Value, compDefinition)
		i.facts.Types.Set(param.Name, instanceType)
	}

	// Every uses field on the components these parameters create must be
	// wired by the component that creates its owner (#163).
	for _, param := range systemDecl.Parameters {
		comp, _ := nodeScope.env.Get(param.Name.Value)
		if !i.checkWiring(systemDecl.Name.Value, nodeScope, param.Name.Value, comp.(*ComponentDecl), nil, nil) {
			return nil, false
		}
	}

	// Process body items — only ExprStmt (generator/metric calls) allowed
	for _, item := range systemDecl.Body {
		switch it := item.(type) {
		case *ExprStmt:
			callExpr, isCall := it.Expression.(*CallExpr)
			if !isCall {
				i.Errorf(it.Pos(), "system body only allows function calls (generator, metric), got %T", it.Expression)
				ok = false
				continue
			}
			funcIdent, isIdent := callExpr.Function.(*IdentifierExpr)
			if !isIdent {
				i.Errorf(it.Pos(), "system body call must be a simple name (generator, metric), got %T", callExpr.Function)
				ok = false
				continue
			}
			switch funcIdent.Value {
			case "generator":
				spec, err := resolveGeneratorCall(callExpr)
				if err == nil {
					err = checkSystemTarget(nodeScope, spec.ComponentPath, spec.MethodName, false)
				}
				if err != nil {
					i.Errorf(callExpr.Pos(), "invalid generator() call: %s", err.Error())
					ok = false
				} else {
					spec.NodeInfo = it.NodeInfo
					i.facts.Generators[systemDecl] = append(i.facts.Generators[systemDecl], spec)
				}
			case "metric":
				spec, err := resolveMetricCall(callExpr)
				if err == nil {
					err = checkSystemTarget(nodeScope, spec.ComponentPath, spec.MethodName, spec.MetricType == "utilization")
				}
				if err != nil {
					i.Errorf(callExpr.Pos(), "invalid metric() call: %s", err.Error())
					ok = false
				} else {
					spec.NodeInfo = it.NodeInfo
					i.facts.Metrics[systemDecl] = append(i.facts.Metrics[systemDecl], spec)
				}
			default:
				i.Errorf(it.Pos(), "unknown system body function '%s' (expected generator or metric)", funcIdent.Value)
				ok = false
			}
		default:
			i.Errorf(item.Pos(), "invalid system body item type: %T", item)
			ok = false
		}
	}
	return
}

// checkWiring reports a uses field the system leaves unset. A field written
// without parens (`uses store Store`) takes its instance from whoever creates
// its owner, through an override (`Owner(store = ...)`). wired holds the
// field names the creator of comp sets: none for a system parameter. A field
// written with parens creates its own instance, which is checked the same
// way against its overrides. path is comp's dotted path from the system.
// visiting stops a component that constructs itself.
func (i *Inference) checkWiring(system string, scope *TypeScope, path string, comp *ComponentDecl, wired map[string]bool, visiting map[*ComponentDecl]bool) bool {
	if visiting[comp] {
		return true
	}
	visiting = maps.Clone(visiting)
	if visiting == nil {
		visiting = map[*ComponentDecl]bool{}
	}
	visiting[comp] = true
	deps, _ := comp.Dependencies()
	for _, dep := range deps {
		depPath := path + "." + dep.Name.Value
		if dep.Overrides == nil {
			if wired == nil {
				i.Errorf(dep.Pos(), "dependency '%s' of component '%s' is never wired: system %s creates %s as a parameter, which can't set %s",
					dep.Name.Value, comp.Name.Value, system, path, depPath)
				return false
			}
			if !wired[dep.Name.Value] {
				i.Errorf(dep.Pos(), "dependency '%s' of component '%s' is never wired: system %s reaches it as %s, and the uses that creates %s doesn't set it",
					dep.Name.Value, comp.Name.Value, system, depPath, path)
				return false
			}
			continue
		}
		child := i.facts.Uses.Of(dep)
		if child == nil {
			if n, ok := scope.env.Get(dep.ComponentName.Value); ok {
				child, _ = n.(*ComponentDecl)
			}
		}
		if child == nil {
			continue
		}
		childWired := map[string]bool{}
		for _, o := range dep.Overrides {
			childWired[o.Var.Value] = true
		}
		if !i.checkWiring(system, scope, depPath, child, childWired, visiting) {
			return false
		}
	}
	return true
}

// checkSystemTarget checks that a generator or metric target names a real
// method, walking from a system parameter through each component's `uses`.
// A utilization metric may also name a component instead of a method.
func checkSystemTarget(scope *TypeScope, componentPath, methodName string, componentOK bool) error {
	parts := strings.Split(componentPath, ".")
	node, found := scope.env.Get(parts[0])
	comp, isComp := node.(*ComponentDecl)
	if !found || !isComp {
		return fmt.Errorf("target %s.%s: '%s' is not a system parameter", componentPath, methodName, parts[0])
	}
	for _, part := range parts[1:] {
		uses, _ := comp.GetDependency(part)
		if uses == nil {
			return fmt.Errorf("target %s.%s: component '%s' has no dependency '%s'", componentPath, methodName, comp.Name.Value, part)
		}
		next := scope.facts.Uses.Of(uses)
		if next == nil {
			if n, ok := scope.env.Get(uses.ComponentName.Value); ok {
				next, _ = n.(*ComponentDecl)
			}
		}
		if next == nil {
			return fmt.Errorf("target %s.%s: unknown component type '%s'", componentPath, methodName, uses.ComponentName.Value)
		}
		comp = next
	}
	if method, _ := comp.GetMethod(methodName); method != nil {
		return nil
	}
	if componentOK {
		if uses, _ := comp.GetDependency(methodName); uses != nil {
			return nil
		}
	}
	return fmt.Errorf("target %s.%s: component '%s' has no method '%s'", componentPath, methodName, comp.Name.Value, methodName)
}

// resolveGeneratorCall validates and extracts a GeneratorSpec from a generator(...) CallExpr.
//
// Supported forms:
//
//	generator("name", target.path.Method, rate(count))
//	generator("name", target.path.Method, rate(count, interval))
//	generator("name", target.path.Method, rate(count), duration)
//	generator("name", target.path.Method, rate(count, interval), duration)
func resolveGeneratorCall(call *CallExpr) (*GeneratorSpec, error) {
	args := call.ArgList
	if len(args) < 3 || len(args) > 4 {
		return nil, fmt.Errorf("expected 3-4 arguments (name, target, rate [, duration]), got %d", len(args))
	}

	spec := &GeneratorSpec{
		RateInterval: 1.0, // default: per second
	}

	// Arg 1: name (string literal)
	nameLit, ok := args[0].(*LiteralExpr)
	if !ok {
		return nil, fmt.Errorf("first argument (name) must be a string literal, got %T", args[0])
	}
	nameStr, err := LiteralValue(nameLit).GetString()
	if err != nil {
		return nil, fmt.Errorf("first argument (name) must be a string, got %s", LiteralValue(nameLit).Type.String())
	}
	spec.Name = nameStr

	// Arg 2: target (MemberAccessExpr — e.g., arch.webserver.RequestRide)
	spec.ComponentPath, spec.MethodName = SplitMemberAccessTarget(args[1])
	if spec.ComponentPath == "" || spec.MethodName == "" {
		return nil, fmt.Errorf("second argument (target) must be a dotted path like arch.component.Method, got %s", args[1])
	}

	// Arg 3: rate(...) call
	rateCall, ok := args[2].(*CallExpr)
	if !ok {
		return nil, fmt.Errorf("third argument must be rate(count) or rate(count, interval), got %T", args[2])
	}
	rateFuncIdent, ok := rateCall.Function.(*IdentifierExpr)
	if !ok || rateFuncIdent.Value != "rate" {
		return nil, fmt.Errorf("third argument must be rate(...), got %s", rateCall.Function)
	}
	if len(rateCall.ArgList) < 1 || len(rateCall.ArgList) > 2 {
		return nil, fmt.Errorf("rate() expects 1-2 arguments (count [, interval]), got %d", len(rateCall.ArgList))
	}

	// rate count (first arg)
	spec.Rate, err = extractNumericValue(rateCall.ArgList[0])
	if err != nil {
		return nil, fmt.Errorf("rate count: %w", err)
	}

	// rate interval (optional second arg — duration literal)
	if len(rateCall.ArgList) == 2 {
		spec.RateInterval, err = extractNumericValue(rateCall.ArgList[1])
		if err != nil {
			return nil, fmt.Errorf("rate interval: %w", err)
		}
	}

	// Arg 4: optional duration
	if len(args) == 4 {
		spec.Duration, err = extractNumericValue(args[3])
		if err != nil {
			return nil, fmt.Errorf("duration: %w", err)
		}
	}

	return spec, nil
}

// extractNumericValue gets a float64 from a LiteralExpr (int or float or duration).
func extractNumericValue(expr Expr) (float64, error) {
	lit, ok := expr.(*LiteralExpr)
	if !ok {
		return 0, fmt.Errorf("expected numeric literal, got %T", expr)
	}
	if val, err := LiteralValue(lit).GetFloat(); err == nil {
		return val, nil
	}
	if val, err := LiteralValue(lit).GetInt(); err == nil {
		return float64(val), nil
	}
	return 0, fmt.Errorf("expected numeric value, got %s", LiteralValue(lit).Type.String())
}

// resolveMetricCall validates and extracts a MetricSpec from a metric(...) CallExpr.
//
// Supported forms:
//
//	metric("name", target.path.Method, "type", "aggregation", window)
//	metric("name", target.path.Method, "type", "aggregation")  // default window 10s
//	metric("name", target.path.Method, "type")                 // default aggregation + window
func resolveMetricCall(call *CallExpr) (*MetricSpec, error) {
	args := call.ArgList
	if len(args) < 3 || len(args) > 5 {
		return nil, fmt.Errorf("expected 3-5 arguments (name, target, type [, aggregation [, window]]), got %d", len(args))
	}

	spec := &MetricSpec{
		Window: 10.0, // default window: 10 seconds
	}

	// Arg 1: name (string literal)
	nameLit, ok := args[0].(*LiteralExpr)
	if !ok {
		return nil, fmt.Errorf("first argument (name) must be a string literal, got %T", args[0])
	}
	nameStr, err := LiteralValue(nameLit).GetString()
	if err != nil {
		return nil, fmt.Errorf("first argument (name) must be a string, got %s", LiteralValue(nameLit).Type.String())
	}
	spec.Name = nameStr

	// Arg 2: target (MemberAccessExpr — e.g., arch.webserver.RequestRide)
	spec.ComponentPath, spec.MethodName = SplitMemberAccessTarget(args[1])
	if spec.ComponentPath == "" {
		return nil, fmt.Errorf("second argument (target) must be a dotted path, got %s", args[1])
	}

	// Arg 3: metric type (string literal — "count", "latency", "utilization")
	typeLit, ok := args[2].(*LiteralExpr)
	if !ok {
		return nil, fmt.Errorf("third argument (type) must be a string literal, got %T", args[2])
	}
	typeStr, err := LiteralValue(typeLit).GetString()
	if err != nil {
		return nil, fmt.Errorf("third argument (type) must be a string, got %s", LiteralValue(typeLit).Type.String())
	}
	validTypes := map[string]bool{"count": true, "latency": true, "utilization": true}
	if !validTypes[typeStr] {
		return nil, fmt.Errorf("invalid metric type %q (expected count, latency, or utilization)", typeStr)
	}
	spec.MetricType = typeStr

	// Set default aggregation based on type
	switch typeStr {
	case "latency":
		spec.Aggregation = "avg"
	case "count":
		spec.Aggregation = "sum"
	case "utilization":
		spec.Aggregation = "avg"
	}

	// Arg 4: optional aggregation (string literal)
	if len(args) >= 4 {
		aggLit, ok := args[3].(*LiteralExpr)
		if !ok {
			return nil, fmt.Errorf("fourth argument (aggregation) must be a string literal, got %T", args[3])
		}
		aggStr, err := LiteralValue(aggLit).GetString()
		if err != nil {
			return nil, fmt.Errorf("fourth argument (aggregation) must be a string, got %s", LiteralValue(aggLit).Type.String())
		}
		validAggs := map[string]bool{
			"sum": true, "avg": true, "min": true, "max": true, "count": true,
			"p50": true, "p90": true, "p95": true, "p99": true,
		}
		if !validAggs[aggStr] {
			return nil, fmt.Errorf("invalid aggregation %q", aggStr)
		}
		spec.Aggregation = aggStr
	}

	// Arg 5: optional window (duration literal)
	if len(args) == 5 {
		spec.Window, err = extractNumericValue(args[4])
		if err != nil {
			return nil, fmt.Errorf("window: %w", err)
		}
	}

	return spec, nil
}

// alwaysReturns reports whether every path through stmt ends in a return.
func alwaysReturns(stmt Stmt) bool {
	switch s := stmt.(type) {
	case *ReturnStmt:
		return true
	case *BlockStmt:
		if s == nil {
			return false
		}
		for _, st := range s.Statements {
			if alwaysReturns(st) {
				return true
			}
		}
	case *IfStmt:
		return s.Else != nil && alwaysReturns(s.Then) && alwaysReturns(s.Else)
	}
	return false
}

// usesFieldType is the type of the field a uses declaration makes: the
// component, or a List of it (#224).
func usesFieldType(u *UsesDecl, d *ComponentDecl) *Type {
	if u.List {
		return ListType(ComponentType(d))
	}
	return ComponentType(d)
}

// componentListElem is the item type of a List of components, or nil when t
// is something else.
func componentListElem(t *Type) *Type {
	if t == nil || t.Tag != value.TypeTagList {
		return nil
	}
	elem, _ := t.Info.(*Type)
	if elem == nil || elem.Tag != value.TypeTagComponent {
		return nil
	}
	return elem
}

// isLenCall reports whether expr calls the builtin len, which a name in
// scope can shadow.
func isLenCall(expr *CallExpr, scope *TypeScope) bool {
	id, ok := expr.Function.(*IdentifierExpr)
	if !ok || id.Value != "len" {
		return false
	}
	_, shadowed := scope.Get("len")
	return !shadowed
}

// evalForLen types len(xs): one argument, a List, giving an Int.
func (i *Inference) evalForLen(expr *CallExpr, scope *TypeScope) (*Type, bool) {
	if len(expr.ArgList) != 1 {
		return nil, i.Errorf(expr.Pos(), "len takes one List, got %d arguments", len(expr.ArgList))
	}
	t, ok := i.EvalForExprType(expr.ArgList[0], scope)
	if t = derefType(t); !ok || t == nil {
		return nil, false
	}
	if t.Tag != value.TypeTagList {
		return nil, i.Errorf(expr.ArgList[0].Pos(), "len takes a List, got %s", t.String())
	}
	return IntType, true
}

// checkUsesShape checks the type a uses declaration writes: a component, or
// a List of one, and a count exactly when it constructs a List (#224).
func (i *Inference) checkUsesShape(u *UsesDecl) bool {
	t := u.Type
	if t == nil {
		return true
	}
	if len(t.Args) > 0 {
		if !u.List {
			return i.Errorf(t.Pos(), "dependency '%s': %s isn't a type a dependency can have; write a component, or List[Component]", u.Name.Value, t.Source())
		}
		if len(t.Args) != 1 {
			return i.Errorf(t.Pos(), "dependency '%s': List takes one item type, got %s", u.Name.Value, t.Source())
		}
		if item := t.Args[0]; len(item.Args) > 0 {
			return i.Errorf(item.Pos(), "dependency '%s': a List's item must be a component, got %s", u.Name.Value, item.Source())
		}
	}
	if u.Overrides == nil {
		return true
	}
	if u.List && u.Count == nil {
		return i.Errorf(t.Pos(), "dependency '%s': %s(...) needs a count first, as in %s(3)", u.Name.Value, t.Source(), t.Source())
	}
	if !u.List && u.Count != nil {
		return i.Errorf(u.Count.Pos(), "dependency '%s': %s(...) takes named overrides, not a count; a count goes with List[%s](n)", u.Name.Value, t.Source(), t.Source())
	}
	return true
}

// usingName returns the name after `using`. The grammar allows a qualified
// name such as stats.lognormal, but SDL has no namespaces yet, so only a
// plain name resolves.
func usingName(e Expr) (*IdentifierExpr, error) {
	if id, ok := e.(*IdentifierExpr); ok {
		return id, nil
	}
	if m, ok := e.(*MemberAccessExpr); ok {
		return nil, fmt.Errorf("'using %s': qualified names aren't supported yet; import %s and write %s", m.String(), m.Member.Value, m.Member.Value)
	}
	return nil, fmt.Errorf("'using' takes a name, such as WaitAll or lognormal, got %s", e.String())
}
