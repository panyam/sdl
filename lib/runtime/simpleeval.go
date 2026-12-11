package runtime

import (
	"fmt"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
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

// A Watcher is a Tracer that needs only some calls, such as the metric
// tracer. A wait samples a gobatch in one draw when nothing the batch calls is
// watched, and traces every iteration when something is. A Tracer that isn't
// a Watcher sees the first iteration of every batch (#221).
type Watcher interface {
	Watches(comp *ComponentInstance, method string) bool
}

// SimpleEval runs ir method bodies (#116). A method call gets a frame with
// one slot per local (#117); fields are read from the instance's slots.
type SimpleEval struct {
	ErrorCollector
	idgen    SimpleIDGen
	RootFile *FileInstance
	Rand     *rand.Rand
	Tracer   Tracer
	Errors   []error

	// WalkBatches makes a wait run every iteration of a gobatch, as a traced
	// call does, instead of sampling the batch from its summary (#221).
	WalkBatches bool
}

// NewSimpleEval creates an evaluator with its own seed. Evaluators made in
// the same instant, such as the workers of a batch run, draw different
// sequences (#201).
func NewSimpleEval(fi *FileInstance, tracer Tracer) *SimpleEval {
	return NewSimpleEvalWithSeed(fi, tracer, nextSeed())
}

// nextSeed gives each unseeded evaluator its own seed. evalBase, read once, makes them differ from
// one process to the next, and evalSeeds makes them differ within one. Adding the clock read at
// each call instead let two evaluators collide: one reads the clock 1ns later but takes a counter
// value one lower.
func nextSeed() int64 {
	return evalBase + evalSeeds.Add(1)
}

var (
	evalBase  = time.Now().UnixNano()
	evalSeeds atomic.Int64
)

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

// frame holds a running method's locals, indexed by ir.Local.Slot, and the
// instance it runs on.
type frame struct {
	locals []Value
	self   Value
}

// local reads a local's slot.
func (f *frame) local(l *ir.Local) Value {
	v := f.locals[l.Slot]
	if v.Type == nil {
		panic(fmt.Errorf("identifier not found '%s'", l.Name))
	}
	return v
}

// copy returns a frame with the same locals, for a go body to keep.
func (f *frame) copy() *frame {
	return &frame{locals: slices.Clone(f.locals), self: f.self}
}

// irCode carries a future's body and the frame it captured, as value.Code.
type irCode struct {
	node  ir.Node
	frame *frame
}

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
	result := s.allocInstance(ref)
	compInst := componentOf(result)
	if !compInst.IsNative {
		var timeTaken core.Duration
		compInst.initialize(s, nil, &timeTaken)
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

// allocInstance makes an instance of ref without initializing it, so its owner
// can apply overrides first (#149).
func (s *SimpleEval) allocInstance(ref ir.Ref) Value {
	_, result, err := NewComponentInstance(s.idgen.NextID("comp"), s.RootFile, ref)
	ensureNoErr(err)
	return result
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
	return s.invoke(compInst, m, nil, currTime)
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
	if l := componentListOf(v); l != nil {
		return l.Item
	}
	if v.Type == nil || v.Type.Tag != value.TypeTagComponent {
		panic(fmt.Sprintf("Expected mae to be a component, found: %s -> %s", v.String(), v.Type))
	}
	compInst, _ := instanceOK(v)
	if compInst == nil {
		panic(fmt.Sprintf("Expected mae to be a component, found: %s -> %s", v.String(), v.Type))
	}
	return compInst
}

// Exec runs an ir statement or evaluates an ir expression in frame fr. returned
// reports that a return statement ran.
func (s *SimpleEval) Exec(node ir.Node, fr *frame, currTime *core.Duration) (result Value, returned bool) {
	switch n := node.(type) {
	// --- Statements ---
	case *ir.Block:
		return s.execBlock(n, fr, currTime)
	case *ir.Let:
		return s.execLet(n, fr, currTime)
	case *ir.For:
		if n.Var != nil {
			return s.execForIn(n, fr, currTime)
		}
		return s.execFor(n, fr, currTime)
	case *ir.Len:
		return s.evalLen(n, fr, currTime), false
	case *ir.Return:
		if n.Value != nil {
			result, _ = s.Exec(n.Value, fr, currTime)
		}
		return result, true
	case *ir.ExprStmt:
		return s.Exec(n.X, fr, currTime)
	case *ir.If:
		cond, _ := s.Exec(n.Cond, fr, currTime)
		if cond.IsTrue() {
			return s.Exec(n.Then, fr, currTime)
		} else if n.Else != nil {
			return s.Exec(n.Else, fr, currTime)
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
		return fr.local(n.Local), false
	case *ir.SelfRef:
		return fr.self, false
	case *ir.FieldRef:
		return s.evalField(n, fr, currTime), false
	case *ir.Binary:
		return s.evalBinary(n, fr, currTime), false
	case *ir.Unary:
		return s.evalUnary(n, fr, currTime), false
	case *ir.Sample:
		from, _ := s.Exec(n.From, fr, currTime)
		result, _ = s.draw(from)
		return result, false
	case *ir.Range:
		return s.evalRange(n, fr, currTime), false
	case *ir.Dist:
		return s.evalDist(n, fr, currTime), false
	case *ir.Tuple:
		var vals []Value
		for _, el := range n.Elems {
			v, _ := s.Exec(el, fr, currTime)
			vals = append(vals, v)
		}
		return TupleValue(vals...), false
	case *ir.Call:
		return s.evalCall(n, fr, currTime)
	case *ir.Go:
		return s.evalGo(n, fr, currTime), false
	case *ir.Wait:
		return s.evalWait(n, fr, currTime), false
	default:
		panic(fmt.Errorf("Eval not implemented for node type %T", node))
	}
}

func (s *SimpleEval) execBlock(b *ir.Block, fr *frame, currTime *core.Duration) (result Value, returned bool) {
	for _, stmt := range b.Stmts {
		result, returned = s.Exec(stmt, fr, currTime)
		if returned {
			break
		}
	}
	return
}

func (s *SimpleEval) execLet(l *ir.Let, fr *frame, currTime *core.Duration) (result Value, returned bool) {
	result, returned = s.Exec(l.Value, fr, currTime)
	if len(l.Locals) == 1 {
		fr.locals[l.Locals[0].Slot] = result
	} else {
		tupleValues, err := result.GetTuple()
		ensureNoErr(err)
		for i, val := range tupleValues {
			fr.locals[l.Locals[i].Slot] = val
		}
	}
	return
}

func (s *SimpleEval) execFor(f *ir.For, fr *frame, currTime *core.Duration) (result Value, returned bool) {
	var err error
	counter := int64(0)
	for {
		condVal, _ := s.Exec(f.Cond, fr, currTime)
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
			if counter >= condIntVal {
				return
			}
		} else if !condBoolVal {
			return
		}
		bodyRes, bodyReturned := s.Exec(f.Body, fr, currTime)
		if bodyReturned {
			return bodyRes, bodyReturned
		}
		counter += 1
	}
}

// execForIn runs `for Var in xs` once for each item of xs, with Var bound to
// the item. A List of components keeps one item, so every pass binds it.
func (s *SimpleEval) execForIn(f *ir.For, fr *frame, currTime *core.Duration) (result Value, returned bool) {
	xs, _ := s.Exec(f.Cond.(*ir.Len).X, fr, currTime)
	l := componentListOf(xs)
	if l == nil {
		panic(fmt.Errorf("for %s in: expected a List of components, got %s", f.Var.Name, xs.Type))
	}
	for range l.Count {
		fr.locals[f.Var.Slot] = l.Item.self
		if res, ret := s.Exec(f.Body, fr, currTime); ret {
			return res, true
		}
	}
	return
}

// evalLen is the number of items in a List.
func (s *SimpleEval) evalLen(n *ir.Len, fr *frame, currTime *core.Duration) Value {
	xs, _ := s.Exec(n.X, fr, currTime)
	if l := componentListOf(xs); l != nil {
		return IntValue(l.Count)
	}
	items, err := xs.GetList()
	ensureNoErr(err)
	return IntValue(int64(len(items)))
}

// evalField reads a field of the instance Recv evaluates to, by its slot.
// An unwired uses field is an error.
func (s *SimpleEval) evalField(f *ir.FieldRef, fr *frame, currTime *core.Duration) Value {
	recv, _ := s.Exec(f.Recv, fr, currTime)
	compInst := componentOf(recv)
	if compInst.IsNative {
		v, ok := compInst.NativeInstance.Get(f.Name)
		if !ok {
			panic(fmt.Errorf("identifier not found '%s'", f.Name))
		}
		return v
	}
	v := compInst.fields[f.Slot]
	if v.IsNil() {
		if compInst.Component.Fields[f.Slot].Kind == ir.FieldUses {
			err := fmt.Errorf("Dependency %s not set. Either override it or set it", f.Name)
			s.AddErrors(err)
			panic(err)
		}
		if v.Type == nil {
			panic(fmt.Errorf("identifier not found '%s'", f.Name))
		}
	}
	return v
}

func (s *SimpleEval) evalUnary(u *ir.Unary, fr *frame, currTime *core.Duration) Value {
	lr, _ := s.Exec(u.X, fr, currTime)
	if u.Op != "not" {
		panic(fmt.Sprintf("Unary operator not supported: %s", u.Op))
	}
	// Handle both direct bool and Outcomes[Bool] types
	if lr.Type.Equals(BoolType) {
		lr.Value = !lr.Value.(bool)
	} else if lr.Type.Tag == value.TypeTagOutcomes {
		// Sample from outcomes and apply 'not' to the result
		sampledVal, ok := s.draw(lr)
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
func (s *SimpleEval) evalBinary(b *ir.Binary, fr *frame, currTime *core.Duration) Value {
	l := s.sampled(b, s.execValue(b.Left, fr, currTime), currTime)
	if b.Op == "&&" || b.Op == "||" {
		if l.IsTrue() == (b.Op == "||") {
			return BoolValue(l.IsTrue())
		}
		r := s.sampled(b, s.execValue(b.Right, fr, currTime), currTime)
		return BoolValue(r.IsTrue())
	}
	r := s.sampled(b, s.execValue(b.Right, fr, currTime), currTime)
	out, msg := binaryOp(b.Op, l, r)
	if msg != "" {
		s.binaryError(b, msg)
	}
	return out
}

// binaryOp applies op to l and r once both are drawn, and returns a message
// instead when op doesn't apply to them.
func binaryOp(op string, l, r Value) (Value, string) {
	lInt, rInt := l.Type.Equals(IntType), r.Type.Equals(IntType)
	numeric := (lInt || l.Type.Equals(FloatType)) && (rInt || r.Type.Equals(FloatType))
	switch op {
	case "+", "-", "*", "/", "%":
		if (op == "/" || op == "%") && numeric && numberOf(r) == 0 {
			return Value{}, "division by zero"
		}
		switch {
		case lInt && rInt:
			return IntValue(intOp(op, l.IntVal(), r.IntVal())), ""
		case numeric && op != "%":
			return FloatValue(floatOp(op, numberOf(l), numberOf(r))), ""
		case op == "+" && l.Type.Equals(StrType) && r.Type.Equals(StrType):
			return StringValue(l.StringVal() + r.StringVal()), ""
		}
	case "<", "<=", ">", ">=":
		if numeric {
			x, y := numberOf(l), numberOf(r)
			switch op {
			case "<":
				return BoolValue(x < y), ""
			case "<=":
				return BoolValue(x <= y), ""
			case ">":
				return BoolValue(x > y), ""
			default:
				return BoolValue(x >= y), ""
			}
		}
	case "==", "!=":
		switch {
		case numeric:
			return BoolValue((numberOf(l) == numberOf(r)) == (op == "==")), ""
		case l.Type.Equals(r.Type) && comparable(l):
			return BoolValue((l.Value == r.Value) == (op == "==")), ""
		default:
			return BoolValue(op == "!="), fmt.Sprintf("cannot compare %s and %s", l.Type, r.Type)
		}
	}
	return Value{}, fmt.Sprintf("operator '%s' does not apply to %s and %s", op, l.Type, r.Type)
}

func (s *SimpleEval) execValue(e ir.Expr, fr *frame, currTime *core.Duration) Value {
	v, _ := s.Exec(e, fr, currTime)
	return v
}

// draw takes one value from an Outcomes or a Range, and reports false for
// anything else. A bucket that holds a range is drawn from as well, so one
// draw from Outcomes[Range[T]] gives a T (#201).
func (s *SimpleEval) draw(v Value) (Value, bool) {
	if v.Type == nil {
		return v, false
	}
	if l := componentListOf(v); l != nil {
		// Every item is the stored one, so picking any takes no draw.
		return l.Item.self, true
	}
	switch v.Type.Tag {
	case value.TypeTagOutcomes:
		drawn, ok := v.OutcomesVal().Sample(s.Rand)
		if ok && drawn.Type != nil && drawn.Type.Tag == value.TypeTagRange {
			return s.draw(drawn)
		}
		return drawn, ok
	case value.TypeTagRange:
		r, err := v.GetRange()
		if err != nil {
			return v, false
		}
		x := r.Sample(s.Rand)
		if r.Integer {
			return IntValue(int64(x)), true
		}
		return FloatValue(x), true
	}
	return v, false
}

// evalRange evaluates the bounds in source order and builds the range. A
// computed low bound above the high bound, or a mode outside them, is an
// evaluation error; inference already rejects constant ones.
func (s *SimpleEval) evalRange(n *ir.Range, fr *frame, currTime *core.Duration) Value {
	r := &core.Range{Low: probability(s.execValue(n.Low, fr, currTime)), Integer: n.Int}
	if n.Mode != nil {
		r.Mode, r.Triangular = probability(s.execValue(n.Mode, fr, currTime)), true
	}
	r.High = probability(s.execValue(n.High, fr, currTime))
	var args []float64
	for _, a := range n.Args {
		args = append(args, probability(s.execValue(a, fr, currTime)))
	}
	start := n.Pos().Start
	if r.Low > r.High || (r.Triangular && (r.Mode < r.Low || r.Mode > r.High)) {
		s.AddErrors(fmt.Errorf("Line %d, Col %d: range %s has a bound out of order", start.Line, start.Col, r))
		r = &core.Range{Low: r.Low, Mode: r.Low, High: r.Low, Integer: n.Int}
	} else if n.Family != "" {
		family := core.Families[n.Family]
		if err := family.Check(r.Low, r.High, args); err != nil {
			s.AddErrors(fmt.Errorf("Line %d, Col %d: range %s: %v", start.Line, start.Col, r, err))
			r = &core.Range{Low: r.Low, Mode: r.Low, High: r.Low}
		} else {
			r.Family, r.Args = family, args
		}
	}
	elem := FloatType
	if n.Int {
		elem = IntType
	}
	out, err := NewValue(value.RangeType(elem), r)
	ensureNoErr(err, "unexpected error building a range")
	return out
}

// pointRange is the range `v .. v` of type t, for a plain value that sits
// where a Range is expected: a dist bucket next to range buckets, or a range
// param's default or override (#201).
func pointRange(v Value, t *value.Type) Value {
	x := probability(v)
	r := &core.Range{Low: x, Mode: x, High: x, Integer: t.Info.(*value.Type).Equals(IntType)}
	out, err := NewValue(t, r)
	ensureNoErr(err, "unexpected error building a point range")
	return out
}

// sampled draws a value from an Outcomes operand, adding the draw's time, so
// a binary operator sees the drawn value as unary not does.
func (s *SimpleEval) sampled(b *ir.Binary, v Value, currTime *core.Duration) Value {
	if v.Type == nil || v.Type.Tag != value.TypeTagOutcomes {
		return v
	}
	drawn, ok := s.draw(v)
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
func (s *SimpleEval) evalDist(dist *ir.Dist, fr *frame, currTime *core.Duration) Value {
	totalProb := 0.0
	if dist.Total != nil {
		totalValue, _ := s.Exec(dist.Total, fr, currTime)
		totalProb = probability(totalValue)
	}
	totalCasesProb := 0.0
	outcomes := &core.Outcomes[Value]{}
	var outcomeType, rangeType *value.Type
	add := func(prob float64, body Value) {
		if outcomeType == nil {
			outcomeType = body.Type
		}
		if rangeType == nil && body.Type.Tag == value.TypeTagRange {
			rangeType = body.Type
		}
		outcomes.Add(prob, body)
	}
	for _, c := range dist.Cases {
		condVal, _ := s.Exec(c.Weight, fr, currTime)
		condProb := probability(condVal)
		totalCasesProb += condProb
		bodyVal, _ := s.Exec(c.Body, fr, currTime)
		add(condProb, bodyVal)
	}
	if dist.Default != nil {
		if dist.Total == nil {
			panic("Default cannot exist when total prob exists - type checker cannot check this??")
		}
		defaultValue, _ := s.Exec(dist.Default, fr, currTime)
		if defaultProb := totalProb - totalCasesProb; defaultProb > 0 {
			add(defaultProb, defaultValue)
		}
	}
	// A plain bucket next to a range bucket becomes the range `V .. V` (#201).
	if rangeType != nil {
		outcomeType = rangeType
	}
	for i, b := range outcomes.Buckets {
		if rangeType != nil && b.Value.Type.Tag != value.TypeTagRange {
			outcomes.Buckets[i].Value = pointRange(b.Value, rangeType)
		} else if !b.Value.Type.Equals(outcomeType) {
			panic("type mismatch - should have been checked by type checker")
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
func (s *SimpleEval) evalCall(c *ir.Call, fr *frame, currTime *core.Duration) (result Value, returned bool) {
	var compInst *ComponentInstance
	if c.Recv != nil {
		recv, _ := s.Exec(c.Recv, fr, currTime)
		compInst = componentOf(recv)
	}
	m := s.method(c, compInst)
	args := make([]Value, len(c.Args))
	for i, a := range c.Args {
		args[i], _ = s.Exec(a, fr, currTime)
	}
	return s.invoke(compInst, m, args, currTime)
}

// method returns the method c runs on compInst: the instance's own method
// of that name when c dispatches, else the one c names.
func (s *SimpleEval) method(c *ir.Call, compInst *ComponentInstance) (m *ir.Method) {
	if c.Dispatch && compInst != nil {
		name := c.Method.Name[strings.LastIndex(c.Method.Name, ".")+1:]
		if m = compInst.Component.Method(name); m == nil {
			panic(fmt.Sprintf("%s has no method %s, which %s declares", compInst.Component.Name, name, c.Method))
		}
	} else if m, _ = s.RootFile.Program.Method(c.Method); m == nil {
		panic(fmt.Sprintf("method %s is not in the program", c.Method))
	}
	return m
}

// invoke runs m on compInst, or as a file-level function when compInst is
// nil, in a new frame with its parameters in their slots.
func (s *SimpleEval) invoke(compInst *ComponentInstance, m *ir.Method, args []Value, currTime *core.Duration) (result Value, returned bool) {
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

	if m.Native {
		if compInst != nil {
			result, err := compInst.invokeNative(m.Name, args, currTime, s.Rand)
			ensureNoErr(err, "Error calling method: ", err)
			return result, false
		}
		nativeFunc, found := s.RootFile.Runtime.nativeMethods[m.Name]
		if !found {
			panic(fmt.Sprintf("Global native method '%s' not found in runtime registry", m.Name))
		}
		return nativeFunc(s, currTime, args...)
	}

	callee := &frame{locals: make([]Value, len(m.Locals))}
	if compInst != nil {
		callee.self = compInst.self
	}
	copy(callee.locals, args)
	result, _ = s.Exec(m.Body, callee, currTime)
	return
}

// evalGo starts a future. Its body runs at wait time, in a copy of this
// frame taken now, so it sees the locals as they are when the go runs (#117).
func (s *SimpleEval) evalGo(g *ir.Go, fr *frame, currTime *core.Duration) Value {
	var traceID int64
	var loopValue Value
	if g.Loop != nil {
		loopValue, _ = s.Exec(g.Loop, fr, currTime)
	}
	if s.Tracer != nil {
		loopCount := "1"
		if !loopValue.IsNil() {
			if intVal, err := loopValue.GetInt(); err == nil {
				loopCount = strconv.FormatInt(intVal, 10)
			}
		}
		traceID = s.Tracer.Enter(*currTime, EventGo, nil, nil, loopCount)
	}
	bodyFrame := fr.copy()
	if g.Var != nil {
		xs, _ := s.Exec(g.Loop.(*ir.Len).X, fr, currTime)
		bodyFrame.locals[g.Var.Slot] = componentOf(xs).self
	}
	result, err := NewValue(g.Type(), &FutureValue{
		LoopValue: loopValue,
		StartedAt: *currTime,
		Body: ThunkValue{
			Stmt: irCode{node: g.Body, frame: bodyFrame},
		},
		TraceID: traceID,
	})
	ensureNoErr(err)
	return result
}

// evalWait evaluates the futures, then the aggregator's arguments, and
// lets the aggregator run the futures and combine their results.
func (s *SimpleEval) evalWait(w *ir.Wait, fr *frame, currTime *core.Duration) Value {
	var aggName string
	if w.Aggregator != nil {
		aggName = w.Aggregator.Name
	}
	var futureValues []Value
	for _, f := range w.Futures {
		v, _ := s.Exec(f, fr, currTime)
		futureValues = append(futureValues, v)
	}
	var aggParams []Value
	for _, a := range w.Args {
		v, _ := s.Exec(a.Value, fr, currTime)
		aggParams = append(aggParams, v)
	}
	aggregator := s.RootFile.Runtime.CreateAggregator(aggName, aggParams)
	result, _ := aggregator.Eval(s, currTime, futureValues)
	return result
}

// runFuture runs a future's body in the frame it captured.
func (s *SimpleEval) runFuture(body ThunkValue, currTime *core.Duration) (Value, bool) {
	c := body.Stmt.(irCode)
	return s.Exec(c.node, c.frame, currTime)
}
