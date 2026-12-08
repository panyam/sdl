package runtime

import (
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// maxSampledInts caps how many whole numbers an Int range expands to when
// flow analysis tracks a sampled local. A wider range isn't tracked.
const maxSampledInts = 4096

// choice is one value a sampled local can hold, with its chance. Inst is
// set when the value is a component, or the stored item of a List of
// components, so a call on the local can charge it.
type choice struct {
	V    Value
	Inst *ComponentInstance
	P    float64
}

// sampled is the distribution of a local that `let x = sample ...` set,
// or that `for x in xs` and `gobatch x in xs` bound (#224). Its chances add
// up to 1.
type sampled []choice

// trackSampled records the distribution a local sampled from, or forgets
// the local when its value isn't something flow analysis can follow.
func trackSampled(local *ir.Local, value ir.Expr, scope *FlowScope) {
	if s, ok := value.(*ir.Sample); ok && tracksSampled(s.Type()) {
		if d := sampledFrom(s.From, scope); d != nil {
			scope.setSampled(local.Name, d)
			return
		}
	}
	delete(scope.Sampled, local.Name)
}

// tracksSampled reports whether a sampled value of type t is worth a
// distribution: an Int or enum a test can compare, or a component or List a
// call can go to. A Bool's chance and a Float's mean already come from
// expect, so tracking them would only cost allocations.
func tracksSampled(t *value.Type) bool {
	if t != nil && t.Tag == value.TypeTagRef {
		if r, ok := t.Info.(*ir.RefTypeInfo); ok {
			t = r.ParamType
		}
	}
	if t == nil {
		return false
	}
	switch t.Tag {
	case value.TypeTagEnum, value.TypeTagComponent, value.TypeTagList:
		return true
	}
	return t.Equals(IntType)
}

// sampledFrom is the distribution `sample from` draws from:
//   - a List of components gives its stored item, with chance 1, since the
//     items are identical and callScale gives each its share;
//   - a local holding sampled Lists gives each List's item, with the List's
//     chance, so `let run = sample dist { ... lists ... }` then
//     `sample run` picks among the runs;
//   - a dist or a param holding one gives its buckets by weight, and a
//     bucket holding an Int range spreads its weight over the range.
func sampledFrom(from ir.Expr, scope *FlowScope) sampled {
	if l := flowList(from, scope); l != nil {
		return sampled{{V: l.Item.self, Inst: l.Item, P: 1}}
	}
	if ref, ok := from.(*ir.LocalRef); ok {
		var out sampled
		for _, c := range scope.Sampled[ref.Local.Name] {
			l := componentListOf(c.V)
			if l == nil {
				return nil
			}
			out = append(out, choice{V: l.Item.self, Inst: l.Item, P: c.P})
		}
		return out
	}
	v, ok := staticValue(from, scope)
	if !ok || v.Type == nil {
		return nil
	}
	var out sampled
	add := func(v Value, p float64) bool {
		if v.Type != nil && v.Type.Tag == value.TypeTagRange {
			r, err := v.GetRange()
			if err != nil || !r.Integer || r.Triangular || r.Family != nil {
				return false
			}
			lo, hi := int64(r.Low), int64(r.High)
			if hi < lo || hi-lo+1 > maxSampledInts {
				return false
			}
			each := p / float64(hi-lo+1)
			for k := lo; k <= hi; k++ {
				out = append(out, choice{V: IntValue(k), P: each})
			}
			return true
		}
		c := choice{V: v, P: p}
		if v.Type != nil && v.Type.Tag == value.TypeTagComponent {
			c.Inst = instanceIn(v)
		}
		out = append(out, c)
		return true
	}
	switch v.Type.Tag {
	case value.TypeTagOutcomes:
		o := v.OutcomesVal()
		total := o.TotalWeight()
		if total <= 0 {
			return nil
		}
		for _, b := range o.Buckets {
			if !add(b.Value, b.Weight/total) {
				return nil
			}
		}
	case value.TypeTagRange:
		if !add(v, 1) {
			return nil
		}
	default:
		return nil
	}
	return out
}

// setSampled records d for local name, making the map on first use so a
// method that samples nothing costs no map.
func (fs *FlowScope) setSampled(name string, d sampled) {
	if fs.Sampled == nil {
		fs.Sampled = map[string]sampled{}
	}
	fs.Sampled[name] = d
}

// receiverChoices are the components a call's receiver may stand for: a
// sampled local's components, or those of `sample xs` written in place.
func receiverChoices(recv ir.Expr, scope *FlowScope) sampled {
	var d sampled
	switch r := recv.(type) {
	case *ir.LocalRef:
		d = scope.Sampled[r.Local.Name]
	case *ir.Sample:
		d = sampledFrom(r.From, scope)
	}
	for _, c := range d {
		if c.Inst == nil {
			return nil
		}
	}
	return d
}

// keyTest is a condition that compares a sampled local with a constant:
// `r == Region.US`, `Region.US == r` or `r != k`.
type keyTest struct {
	local string
	key   Value
	neg   bool
}

// asKeyTest reads cond as a keyTest, or reports false.
func asKeyTest(cond ir.Expr, scope *FlowScope) (keyTest, bool) {
	b, ok := cond.(*ir.Binary)
	if !ok || (b.Op != "==" && b.Op != "!=") {
		return keyTest{}, false
	}
	l, k := b.Left, b.Right
	if _, isLocal := l.(*ir.LocalRef); !isLocal {
		l, k = k, l
	}
	ref, isLocal := l.(*ir.LocalRef)
	if !isLocal || scope.Sampled[ref.Local.Name] == nil {
		return keyTest{}, false
	}
	key, ok := staticValue(k, scope)
	if !ok || key.Type == nil {
		return keyTest{}, false
	}
	return keyTest{local: ref.Local.Name, key: key, neg: b.Op == "!="}, true
}

// split divides the local's distribution into the choices that make the
// test true and those that make it false, keeping each choice's chance.
func (t keyTest) split(scope *FlowScope) (yes, no sampled) {
	for _, c := range scope.Sampled[t.local] {
		if c.V.Equals(&t.key) != t.neg {
			yes = append(yes, c)
		} else {
			no = append(no, c)
		}
	}
	return yes, no
}

// chance is the total chance of d's choices.
func (d sampled) chance() float64 {
	sum := 0.0
	for _, c := range d {
		sum += c.P
	}
	return sum
}

// scaled multiplies every chance in d by f.
func (d sampled) scaled(f float64) sampled {
	out := make(sampled, 0, len(d))
	for _, c := range d {
		out = append(out, choice{V: c.V, Inst: c.Inst, P: c.P * f})
	}
	return out
}

// normalized rescales d so its chances add up to 1, or gives nil when they
// add up to 0.
func (d sampled) normalized() sampled {
	total := d.chance()
	if total <= 0 {
		return nil
	}
	return d.scaled(1 / total)
}

// snapshotSampled copies the scope's distributions, so a pass that narrows
// them, such as a loop's measuring pass, can be undone.
func (fs *FlowScope) snapshotSampled() map[string]sampled {
	if fs.Sampled == nil {
		return nil
	}
	out := make(map[string]sampled, len(fs.Sampled))
	for k, v := range fs.Sampled {
		out[k] = v
	}
	return out
}
