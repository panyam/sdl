package runtime

import (
	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// maxExpectedIterations caps a loop on a Bool that is almost always true.
const maxExpectedIterations = 100

// expectation is an expression's mean over its outcomes. A Bool counts true
// as 1, so its mean is the chance it is true.
type expectation struct {
	Mean float64
	Bool bool
}

// expect works out e's expectation in scope's method, or reports false. A
// local has the expectation its let recorded, and a call that returns a Bool
// has its method's success rate (#231). A sampled dist has its
// weighted mean (#150). An expression with no locals or calls, such as a
// param or a literal, is evaluated on the current instance.
func expect(e ir.Expr, scope *FlowScope) (expectation, bool) {
	switch x := e.(type) {
	case *ir.LocalRef:
		v, ok := scope.VariableOutcomes[x.Local.Name]
		return v, ok
	case *ir.Sample:
		return expect(x.From, scope)
	case *ir.Unary:
		if x.Op == "not" {
			v, ok := expect(x.X, scope)
			return expectation{Mean: 1 - v.Mean, Bool: true}, ok && v.Bool
		}
		return expectation{}, false
	case *ir.Dist:
		return expectDist(x, scope)
	case *ir.Range:
		return expectRange(x, scope)
	case *ir.Binary:
		if t, ok := asKeyTest(x, scope); ok {
			yes, _ := t.split(scope)
			return expectation{Mean: yes.chance(), Bool: true}, true
		}
		if x.Op == "&&" || x.Op == "||" {
			l, lok := expect(x.Left, scope)
			r, rok := expect(x.Right, scope)
			if !lok || !rok {
				return expectation{}, false
			}
			if x.Op == "&&" {
				return expectation{Mean: l.Mean * r.Mean, Bool: true}, true
			}
			return expectation{Mean: l.Mean + r.Mean - l.Mean*r.Mean, Bool: true}, true
		}
	case *ir.Call:
		return expectCall(x, scope)
	case *ir.Go, *ir.Wait:
		return expectation{}, false
	case *ir.Len:
		if l := flowList(x.X, scope); l != nil {
			return expectation{Mean: float64(l.Count)}, true
		}
	}
	v, ok := staticValue(e, scope)
	if !ok {
		return expectation{}, false
	}
	return meanOf(v)
}

// expectCall gives a call that returns a Bool the method's success rate as
// its chance of being true, as trackLocal does for a let of the call (#231).
func expectCall(call *ir.Call, scope *FlowScope) (expectation, bool) {
	if t := call.Type(); t == nil || !t.Equals(BoolType) {
		return expectation{}, false
	}
	comp, method := extractCallTargetRuntime(call, scope)
	if comp == nil || method == "" {
		return expectation{}, false
	}
	return expectation{Mean: getMethodSuccessRateRuntime(comp, method, scope), Bool: true}, true
}

// expectDist gives each case its share of the total weight. A default case
// takes what the cases leave of Total.
func expectDist(d *ir.Dist, scope *FlowScope) (expectation, bool) {
	sum, total := 0.0, 0.0
	isBool := false
	add := func(weight float64, body ir.Expr) bool {
		b, ok := expect(body, scope)
		if !ok {
			return false
		}
		sum += weight * b.Mean
		total += weight
		isBool = b.Bool
		return true
	}
	for _, c := range d.Cases {
		w, ok := expect(c.Weight, scope)
		if !ok || !add(w.Mean, c.Body) {
			return expectation{}, false
		}
	}
	if d.Default != nil && d.Total != nil {
		t, ok := expect(d.Total, scope)
		if !ok {
			return expectation{}, false
		}
		if rest := t.Mean - total; rest > 0 && !add(rest, d.Default) {
			return expectation{}, false
		}
	}
	if total <= 0 {
		return expectation{}, false
	}
	return expectation{Mean: sum / total, Bool: isBool}, true
}

// expectRange gives a range's mean from its bounds' and family arguments'
// expectations (#201, #202).
func expectRange(n *ir.Range, scope *FlowScope) (expectation, bool) {
	low, lok := expect(n.Low, scope)
	high, hok := expect(n.High, scope)
	if !lok || !hok {
		return expectation{}, false
	}
	r := core.Range{Low: low.Mean, High: high.Mean}
	if n.Mode != nil {
		mode, ok := expect(n.Mode, scope)
		if !ok {
			return expectation{}, false
		}
		r.Mode, r.Triangular = mode.Mean, true
	}
	if n.Family != "" {
		for _, a := range n.Args {
			arg, ok := expect(a, scope)
			if !ok {
				return expectation{}, false
			}
			r.Args = append(r.Args, arg.Mean)
		}
		r.Family = core.Families[n.Family]
		if r.Family.Check(r.Low, r.High, r.Args) != nil {
			return expectation{}, false
		}
	}
	return expectation{Mean: r.Mean()}, true
}

// staticValue evaluates e on the current instance with no locals. It reports
// false for anything that reads a local or makes a call, which panics here.
func staticValue(e ir.Expr, scope *FlowScope) (v Value, ok bool) {
	if scope.CurrentComponent == nil {
		return v, false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	var tm core.Duration
	v, _ = staticEval.Exec(e, &frame{self: scope.CurrentComponent.self}, &tm)
	return v, true
}

// staticEval has no file, so a call it meets panics before it runs anything.
var staticEval = NewSimpleEvalWithSeed(nil, nil, 0)

// meanOf gives a number its value, a Bool 0 or 1, and outcomes their
// weighted mean.
func meanOf(v Value) (expectation, bool) {
	if v.Type == nil {
		return expectation{}, false
	}
	switch {
	case v.Type.Equals(IntType):
		return expectation{Mean: float64(v.IntVal())}, true
	case v.Type.Equals(FloatType):
		return expectation{Mean: v.FloatVal()}, true
	case v.Type.Equals(BoolType):
		if v.BoolVal() {
			return expectation{Mean: 1, Bool: true}, true
		}
		return expectation{Mean: 0, Bool: true}, true
	case v.Type.Tag == value.TypeTagRange:
		r, err := v.GetRange()
		if err != nil {
			return expectation{}, false
		}
		return expectation{Mean: r.Mean()}, true
	case v.Type.Tag == value.TypeTagOutcomes:
		outcomes, err := v.GetOutcomes()
		if err != nil {
			return expectation{}, false
		}
		sum, total := 0.0, 0.0
		isBool := false
		for _, b := range outcomes.Buckets {
			m, ok := meanOf(b.Value)
			if !ok {
				return expectation{}, false
			}
			sum += b.Weight * m.Mean
			total += b.Weight
			isBool = m.Bool
		}
		if total <= 0 {
			return expectation{}, false
		}
		return expectation{Mean: sum / total, Bool: isBool}, true
	}
	return expectation{}, false
}
