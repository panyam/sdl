package runtime

import (
	"fmt"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

func ensureTypes(typ *Type, types ...*Type) {
	if !slices.ContainsFunc(types, func(t *Type) bool { return t.Equals(typ) }) {
		panic("Expected given type but failed")
	}
}

type Tracer interface {
	Enter(ts core.Duration, kind TraceEventKind, comp *ComponentInstance, method *ir.Method, args ...string) int64
	Exit(ts core.Duration, duration core.Duration, comp *ComponentInstance, method *ir.Method, retVal Value, err error)

	// PushParentID manually pushes a parent ID onto the stack.
	// Used by the aggregator to set the context for evaluating futures.
	PushParentID(id int64)

	// PopParent removes the most recent event ID from the stack.
	PopParent()
}

// SimpleEval runs ir method bodies (#116). Names resolve through Env frames,
// as they did on the AST: a block pushes a frame, `let` binds in the current
// one, and a `go` body captures its frame and reads it when the future runs.
// Slots replace the frames in #117.
type SimpleEval struct {
	ErrorCollector
	idgen    SimpleIDGen
	RootFile *FileInstance
	Rand     *rand.Rand
	Tracer   Tracer
	Errors   []error
}

func NewSimpleEval(fi *FileInstance, tracer Tracer) *SimpleEval {
	return NewSimpleEvalWithSeed(fi, tracer, time.Now().UnixMicro())
}

// NewSimpleEvalWithSeed creates an evaluator whose sampled outcomes come from
// a fixed seed, so the same calls on the same system give the same results.
// The golden traces (#118) depend on it.
func NewSimpleEvalWithSeed(fi *FileInstance, tracer Tracer, seed int64) *SimpleEval {
	out := &SimpleEval{
		RootFile: fi,
		Rand:     rand.New(rand.NewSource(seed)),
		Tracer:   tracer,
	}
	out.MaxErrors = 1
	return out
}

// irCode wraps an ir node so a future can carry it as value.Code.
type irCode struct{ node ir.Node }

func (c irCode) String() string { return fmt.Sprintf("%T", c.node) }

// EvalInitSystem creates an instance for each of the system's parameters,
// binds it in env by the parameter's name, and reports every uses field left
// unwired.
func (s *SimpleEval) EvalInitSystem(sys *SystemInstance, env *Env[Value], currTime *core.Duration) (result Value, returned bool) {
	var timeTaken core.Duration
	for _, param := range sys.IR.Params {
		env.Set(param.Name, s.newInstance(param.Component, &timeTaken))
	}
	*currTime += timeTaken
	result.Time = timeTaken

	// Now check if all things are initialized
	uninited := sys.GetUninitializedComponents(env)
	for _, unin := range uninited {
		out := unin.Attrib
		errorFile := s.RootFile.Module.Path
		errorLoc := unin.Pos
		curr := unin.From
		for curr != nil {
			errorLoc = curr.Pos
			out = curr.CompInst.Component.Name + "." + out
			curr = curr.From
		}
		s.AddErrors(fmt.Errorf("%s, Line: %d, Col: %d - Uninitialized Dependency: %s", errorFile, errorLoc.Line, errorLoc.Col, out))
	}
	return
}

// newInstance creates and initializes an instance of the component ref
// names. Initializing it adds its time to currTime.
func (s *SimpleEval) newInstance(ref ir.Ref, currTime *core.Duration) Value {
	compInst, result, err := NewComponentInstance(s.idgen.NextID("comp"), s.RootFile, ref)
	ensureNoErr(err)
	if !compInst.IsNative {
		var timeTaken core.Duration
		compInst.initialize(s, &timeTaken)
		*currTime += timeTaken
		result.Time += timeTaken
	}
	return result
}

// Call is CallPath for callers that must outlive a failing call, such as a
// generator or the server. The evaluator stops at its first error by
// panicking; Call recovers that panic, or any other from the call, and
// returns it as the error (#120).
func (s *SimpleEval) Call(env *Env[Value], path, method string, currTime *core.Duration) (result Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = panicError(r)
		}
	}()
	result, _ = s.CallPath(env, path, method, currTime)
	return result, nil
}

// panicError turns a recovered panic value into an error.
func panicError(r any) error {
	if err, ok := r.(error); ok {
		return err
	}
	return fmt.Errorf("%v", r)
}

// CallPath calls method on the component at the dotted path from env, such
// as "arch.app" and "Shorten", the way generators and the CLI call a target.
func (s *SimpleEval) CallPath(env *Env[Value], path, method string, currTime *core.Duration) (result Value, returned bool) {
	parts := strings.Split(path, ".")
	recv, ok := env.Get(parts[0])
	if !ok {
		panic(fmt.Errorf("identifier not found '%s'", parts[0]))
	}
	compInst := componentOf(recv)
	for _, part := range parts[1:] {
		compInst = s.dependency(compInst, part)
	}
	m := compInst.Component.Method(method)
	if m == nil {
		err := fmt.Errorf("in file %s: member '%s' not found on component of type '%s'", s.RootFile.Module.Path, method, compInst.Component.Name)
		s.AddErrors(err)
		panic(err)
	}
	return s.invoke(compInst, m, nil, env, currTime)
}

// dependency returns the instance in compInst's uses field name.
func (s *SimpleEval) dependency(compInst *ComponentInstance, name string) *ComponentInstance {
	used, _ := compInst.Get(name)
	if used.IsNil() {
		err := fmt.Errorf("Dependency %s not set. Either override it or set it", name)
		s.AddErrors(err)
		panic(err)
	}
	return componentOf(used)
}

// componentOf returns the instance a component value holds.
func componentOf(v Value) *ComponentInstance {
	if v.Type == nil || v.Type.Tag != value.TypeTagComponent {
		panic(fmt.Sprintf("Expected mae to be a component, found: %s -> %s", v.String(), v.Type))
	}
	compInst, _ := v.Value.(*ComponentInstance)
	if compInst == nil {
		panic(fmt.Sprintf("Expected mae to be a component, found: %s -> %s", v.String(), v.Type))
	}
	return compInst
}

// Exec runs an ir statement or evaluates an ir expression in env. returned
// reports that a return statement ran.
func (s *SimpleEval) Exec(node ir.Node, env *Env[Value], currTime *core.Duration) (result Value, returned bool) {
	switch n := node.(type) {
	// --- Statements ---
	case *ir.Block:
		// A block gets its own frame, so its lets go when it ends.
		return s.execBlock(n, env.Push(), currTime)
	case *ir.Let:
		return s.execLet(n, env, currTime)
	case *ir.For:
		return s.execFor(n, env, currTime)
	case *ir.Return:
		if n.Value != nil {
			result, _ = s.Exec(n.Value, env, currTime)
		}
		return result, true
	case *ir.ExprStmt:
		return s.Exec(n.X, env, currTime)
	case *ir.If:
		cond, _ := s.Exec(n.Cond, env, currTime)
		if cond.IsTrue() {
			return s.Exec(n.Then, env, currTime)
		} else if n.Else != nil {
			return s.Exec(n.Else, env, currTime)
		}
		return
	case *ir.Assign:
		panic("to be implemented")

	// --- Expressions ---
	case *ir.Const:
		return n.Value, false
	case *ir.EnumConst:
		result, err := NewValue(n.Type(), n.Index)
		ensureNoErr(err, "Error creating enum value: %v", err)
		return result, false
	case *ir.LocalRef:
		return s.lookup(env, n.Local.Name), false
	case *ir.SelfRef:
		return s.lookup(env, "self"), false
	case *ir.FieldRef:
		return s.evalField(n, env, currTime), false
	case *ir.Binary:
		return s.evalBinary(n, env, currTime), false
	case *ir.Unary:
		return s.evalUnary(n, env, currTime), false
	case *ir.Sample:
		from, _ := s.Exec(n.From, env, currTime)
		result, _ = from.OutcomesVal().Sample(s.Rand)
		return result, false
	case *ir.Dist:
		return s.evalDist(n, env, currTime), false
	case *ir.Tuple:
		var vals []Value
		for _, el := range n.Elems {
			v, _ := s.Exec(el, env, currTime)
			vals = append(vals, v)
		}
		return TupleValue(vals...), false
	case *ir.Call:
		return s.evalCall(n, env, currTime)
	case *ir.Go:
		return s.evalGo(n, env, currTime), false
	case *ir.Wait:
		return s.evalWait(n, env, currTime), false
	default:
		panic(fmt.Errorf("Eval not implemented for node type %T", node))
	}
}

func (s *SimpleEval) lookup(env *Env[Value], name string) Value {
	v, ok := env.Get(name)
	if !ok {
		panic(fmt.Errorf("identifier not found '%s'", name))
	}
	return v
}

func (s *SimpleEval) execBlock(b *ir.Block, env *Env[Value], currTime *core.Duration) (result Value, returned bool) {
	for _, stmt := range b.Stmts {
		result, returned = s.Exec(stmt, env, currTime)
		if returned {
			break
		}
	}
	return
}

func (s *SimpleEval) execLet(l *ir.Let, env *Env[Value], currTime *core.Duration) (result Value, returned bool) {
	result, returned = s.Exec(l.Value, env, currTime)
	if len(l.Locals) == 1 {
		env.Set(l.Locals[0].Name, result)
	} else {
		tupleValues, err := result.GetTuple()
		ensureNoErr(err)
		for i, val := range tupleValues {
			env.Set(l.Locals[i].Name, val)
		}
	}
	return
}

func (s *SimpleEval) execFor(f *ir.For, env *Env[Value], currTime *core.Duration) (result Value, returned bool) {
	var err error
	counter := int64(0)
	for {
		condVal, _ := s.Exec(f.Cond, env, currTime)
		isCondInt := condVal.Type.Equals(IntType)
		condIntVal := int64(0)
		condBoolVal := true
		if isCondInt {
			condIntVal, err = condVal.GetInt()
		} else {
			condBoolVal, err = condVal.GetBool()
		}
		ensureNoErr(err)
		if isCondInt {
			if condIntVal > 0 && counter >= condIntVal {
				return
			}
		} else if !condBoolVal {
			return
		}
		bodyRes, bodyReturned := s.Exec(f.Body, env, currTime)
		if bodyReturned {
			return bodyRes, bodyReturned
		}
		counter += 1
	}
}

// evalField reads a field of the instance Recv evaluates to.
func (s *SimpleEval) evalField(f *ir.FieldRef, env *Env[Value], currTime *core.Duration) Value {
	recv, _ := s.Exec(f.Recv, env, currTime)
	compInst := componentOf(recv)
	if field := compInst.Component.Field(f.Name); field != nil && field.Kind == ir.FieldUses {
		s.dependency(compInst, f.Name)
		v, _ := compInst.Get(f.Name)
		return v
	}
	v, ok := compInst.Get(f.Name)
	if !ok {
		panic(fmt.Errorf("identifier not found '%s'", f.Name))
	}
	return v
}

func (s *SimpleEval) evalUnary(u *ir.Unary, env *Env[Value], currTime *core.Duration) Value {
	lr, _ := s.Exec(u.X, env, currTime)
	if u.Op != "not" {
		panic(fmt.Sprintf("Unary operator not supported: %s", u.Op))
	}
	// Handle both direct bool and Outcomes[Bool] types
	if lr.Type.Equals(BoolType) {
		lr.Value = !lr.Value.(bool)
	} else if lr.Type.Tag == value.TypeTagOutcomes {
		// Sample from outcomes and apply 'not' to the result
		sampledVal, ok := lr.OutcomesVal().Sample(s.Rand)
		if !ok {
			panic("failed to sample from outcomes in unary not expression")
		}
		*currTime += sampledVal.Time // Add the sampled time
		if !sampledVal.Type.Equals(BoolType) {
			panic(fmt.Sprintf("Unary operator 'not' expected bool in outcomes, got: %s", sampledVal.Type))
		}
		sampledVal.Value = !sampledVal.Value.(bool)
		lr = sampledVal
	} else {
		panic(fmt.Sprintf("Unary operator not supported for type: %s", lr.Type))
	}
	return lr
}

// evalBinary applies b's operator, with the rules inference checks: Int with
// Int stays Int, Int with Float is Float, and + joins strings. && and || skip
// the right operand once the left decides, so a call there adds no time.
// Dividing by zero is an evaluation error (#120).
func (s *SimpleEval) evalBinary(b *ir.Binary, env *Env[Value], currTime *core.Duration) Value {
	l := s.sampled(b, s.execValue(b.Left, env, currTime), currTime)
	if b.Op == "&&" || b.Op == "||" {
		if l.IsTrue() == (b.Op == "||") {
			return BoolValue(l.IsTrue())
		}
		r := s.sampled(b, s.execValue(b.Right, env, currTime), currTime)
		return BoolValue(r.IsTrue())
	}
	r := s.sampled(b, s.execValue(b.Right, env, currTime), currTime)

	lInt, rInt := l.Type.Equals(IntType), r.Type.Equals(IntType)
	numeric := (lInt || l.Type.Equals(FloatType)) && (rInt || r.Type.Equals(FloatType))
	switch b.Op {
	case "+", "-", "*", "/", "%":
		if (b.Op == "/" || b.Op == "%") && numeric && numberOf(r) == 0 {
			s.binaryError(b, "division by zero")
		}
		switch {
		case lInt && rInt:
			return IntValue(intOp(b.Op, l.IntVal(), r.IntVal()))
		case numeric && b.Op != "%":
			return FloatValue(floatOp(b.Op, numberOf(l), numberOf(r)))
		case b.Op == "+" && l.Type.Equals(StrType) && r.Type.Equals(StrType):
			return StringValue(l.StringVal() + r.StringVal())
		}
	case "<", "<=", ">", ">=":
		if numeric {
			x, y := numberOf(l), numberOf(r)
			switch b.Op {
			case "<":
				return BoolValue(x < y)
			case "<=":
				return BoolValue(x <= y)
			case ">":
				return BoolValue(x > y)
			default:
				return BoolValue(x >= y)
			}
		}
	case "==", "!=":
		var eq bool
		switch {
		case numeric:
			eq = numberOf(l) == numberOf(r)
		case l.Type.Equals(r.Type) && comparable(l):
			eq = l.Value == r.Value
		default:
			s.binaryError(b, fmt.Sprintf("cannot compare %s and %s", l.Type, r.Type))
		}
		return BoolValue(eq == (b.Op == "=="))
	}
	s.binaryError(b, fmt.Sprintf("operator '%s' does not apply to %s and %s", b.Op, l.Type, r.Type))
	return Value{}
}

func (s *SimpleEval) execValue(e ir.Expr, env *Env[Value], currTime *core.Duration) Value {
	v, _ := s.Exec(e, env, currTime)
	return v
}

// sampled draws a value from an Outcomes operand, adding the draw's time, so
// a binary operator sees the drawn value as unary not does.
func (s *SimpleEval) sampled(b *ir.Binary, v Value, currTime *core.Duration) Value {
	if v.Type == nil || v.Type.Tag != value.TypeTagOutcomes {
		return v
	}
	drawn, ok := v.OutcomesVal().Sample(s.Rand)
	if !ok {
		s.binaryError(b, "could not sample an operand")
	}
	*currTime += drawn.Time
	return drawn
}

func (s *SimpleEval) binaryError(b *ir.Binary, msg string) {
	start := b.Pos().Start
	s.AddErrors(fmt.Errorf("Line %d, Col %d: %s: %s", start.Line, start.Col, b.Op, msg))
}

func intOp(op string, x, y int64) int64 {
	switch op {
	case "+":
		return x + y
	case "-":
		return x - y
	case "*":
		return x * y
	case "/":
		return x / y
	default:
		return x % y
	}
}

func floatOp(op string, x, y float64) float64 {
	switch op {
	case "+":
		return x + y
	case "-":
		return x - y
	case "*":
		return x * y
	default:
		return x / y
	}
}

func numberOf(v Value) float64 {
	if v.Type.Equals(IntType) {
		return float64(v.IntVal())
	}
	return v.FloatVal()
}

// comparable reports whether == can compare v's Go value: bools, strings,
// numbers and enum variants, but not lists, tuples or components.
func comparable(v Value) bool {
	switch v.Value.(type) {
	case bool, string, int, int64, float64:
		return true
	}
	return false
}

// evalDist evaluates each case's weight and then its body, case by case, so
// any draws inside them happen in source order.
func (s *SimpleEval) evalDist(dist *ir.Dist, env *Env[Value], currTime *core.Duration) Value {
	totalProb := 0.0
	if dist.Total != nil {
		totalValue, _ := s.Exec(dist.Total, env, currTime)
		totalProb = probability(totalValue)
	}
	totalCasesProb := 0.0
	outcomes := &core.Outcomes[Value]{}
	var outcomeType *value.Type
	for idx, c := range dist.Cases {
		condVal, _ := s.Exec(c.Weight, env, currTime)
		condProb := probability(condVal)
		totalCasesProb += condProb
		bodyVal, _ := s.Exec(c.Body, env, currTime)
		if idx == 0 {
			outcomeType = bodyVal.Type
		} else if !bodyVal.Type.Equals(outcomeType) {
			panic("type mismatch - should have been checked by type checker")
		}
		outcomes.Add(condProb, bodyVal)
	}
	if dist.Default != nil {
		if dist.Total == nil {
			panic("Default cannot exist when total prob exists - type checker cannot check this??")
		}
		defaultValue, _ := s.Exec(dist.Default, env, currTime)
		if !defaultValue.Type.Equals(outcomeType) {
			panic("type mismatch - should have been checked by type checker")
		}
		if defaultProb := totalProb - totalCasesProb; defaultProb > 0 {
			outcomes.Add(defaultProb, defaultValue)
		}
	}
	outVal, err := NewValue(value.OutcomesType(outcomeType), outcomes)
	ensureNoErr(err, "unexpected error.  should have been caught by validator?")
	return outVal
}

// probability reads an int or float weight.
func probability(v Value) float64 {
	ensureTypes(v.Type, IntType, FloatType)
	if v.Type.Equals(IntType) {
		return float64(v.IntVal())
	}
	return v.FloatVal()
}

// evalCall evaluates the receiver, then the arguments, then runs the method.
func (s *SimpleEval) evalCall(c *ir.Call, env *Env[Value], currTime *core.Duration) (result Value, returned bool) {
	var compInst *ComponentInstance
	if c.Recv != nil {
		recv, _ := s.Exec(c.Recv, env, currTime)
		compInst = componentOf(recv)
	}
	m, _ := s.RootFile.Program.Method(c.Method)
	if m == nil {
		panic(fmt.Sprintf("method %s is not in the program", c.Method))
	}
	args := make([]Value, len(c.Args))
	for i, a := range c.Args {
		args[i], _ = s.Exec(a, env, currTime)
	}
	return s.invoke(compInst, m, args, env, currTime)
}

// invoke runs m on compInst, or as a file-level function when compInst is
// nil, with its parameters bound by name in a new frame. env is the
// caller's, which native component methods receive.
func (s *SimpleEval) invoke(compInst *ComponentInstance, m *ir.Method, args []Value, env *Env[Value], currTime *core.Duration) (result Value, returned bool) {
	if s.Tracer != nil {
		argStrings := make([]string, len(args))
		for i, v := range args {
			argStrings[i] = v.String()
		}
		s.Tracer.Enter(*currTime, EventEnter, compInst, m, argStrings...)
		startTime := *currTime
		defer func() {
			s.Tracer.Exit(*currTime, *currTime-startTime, compInst, m, result, nil)
		}()
	}

	var newenv *Env[Value]
	if compInst != nil {
		newenv = compInst.Env.Push().Push()
	} else {
		newenv = value.NewEnv[Value](nil)
	}
	for i, p := range m.Params() {
		newenv.Set(p.Name, args[i])
	}

	if m.Native {
		if compInst != nil {
			result, err := InvokeMethod(compInst.NativeInstance, m.Name, args, env, currTime, s.Rand, true)
			ensureNoErr(err, "Error calling method: ", err)
			return result, false
		}
		nativeFunc, found := s.RootFile.Runtime.nativeMethods[m.Name]
		if !found {
			panic(fmt.Sprintf("Global native method '%s' not found in runtime registry", m.Name))
		}
		return nativeFunc(s, newenv, currTime, args...)
	}
	result, _ = s.Exec(m.Body, newenv, currTime)
	return
}

// evalGo starts a future. Its body runs at wait time, in a frame pushed on
// this one, so it sees what this frame holds then.
func (s *SimpleEval) evalGo(g *ir.Go, env *Env[Value], currTime *core.Duration) Value {
	var traceID int64
	loopValue, _ := s.Exec(g.Loop, env, currTime)
	if s.Tracer != nil {
		loopCount := "1"
		if !loopValue.IsNil() {
			if intVal, err := loopValue.GetInt(); err == nil {
				loopCount = strconv.FormatInt(intVal, 10)
			}
		}
		traceID = s.Tracer.Enter(*currTime, EventGo, nil, nil, loopCount)
	}
	result, err := NewValue(g.Type(), &FutureValue{
		LoopValue: loopValue,
		StartedAt: *currTime,
		Body: ThunkValue{
			Stmt:     irCode{g.Body},
			SavedEnv: env.Push(),
		},
		TraceID: traceID,
	})
	ensureNoErr(err)
	return result
}

// evalWait evaluates the futures, then the aggregator's arguments, and
// lets the aggregator run the futures and combine their results.
func (s *SimpleEval) evalWait(w *ir.Wait, env *Env[Value], currTime *core.Duration) Value {
	var aggName string
	if w.Aggregator != nil {
		aggName = w.Aggregator.Name
	}
	var futureValues []Value
	for _, f := range w.Futures {
		v, _ := s.Exec(f, env, currTime)
		futureValues = append(futureValues, v)
	}
	var aggParams []Value
	for _, a := range w.Args {
		v, _ := s.Exec(a.Value, env, currTime)
		aggParams = append(aggParams, v)
	}
	aggregator := s.RootFile.Runtime.CreateAggregator(aggName, aggParams)
	result, _ := aggregator.Eval(s, env, currTime, futureValues)
	return result
}

// runFuture runs a future's body in its saved frame.
func (s *SimpleEval) runFuture(body ThunkValue, currTime *core.Duration) (Value, bool) {
	return s.Exec(body.Stmt.(irCode).node, body.SavedEnv, currTime)
}
