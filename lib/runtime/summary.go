package runtime

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// A batch summary is the distribution of one gobatch iteration's outcome: its
// latency, its result, and how likely each is. WaitAll and WaitQuorum sample
// a whole batch from it in one draw (orderstat.go), instead of running every
// iteration (#221).
//
// summarize builds it by following every path through the body at once. An
// `if` splits the paths, a native call fans each path out over the native's
// outcomes, and latencies add along a path. Paths that end in the same state
// merge, and each state keeps at most summaryPoints latencies.
//
// A body summarizes when it uses only lets, ifs, returns, samples, delay(),
// not, binary operators, and calls without arguments to SDL or native
// methods, which must follow the same rules. Anything else, such as a for
// loop, a nested go, or a call with arguments, leaves the batch to run every
// iteration.

// summaryPoints is the most latencies one end state keeps.
const summaryPoints = 128

// summaryRangePoints is how many points a sampled range splits into.
const summaryRangePoints = 64

// summaryMaxPaths caps the paths one summary may create, so a body with too
// many branches falls back to running its iterations.
const summaryMaxPaths = 200000

// summarySigs caps how many captured-value combinations one gobatch site
// keeps summaries for.
const summarySigs = 64

// outcomePoint is one outcome of an iteration.
type outcomePoint struct {
	weight   float64
	latency  core.Duration
	result   Value
	returned bool
}

// batchSummary holds an iteration's outcomes, sorted by latency, with
// weights that sum to 1.
type batchSummary struct {
	points []outcomePoint
	calls  []methodCall

	mu   sync.Mutex
	cdfs []codedCDF
}

// methodCall is a method on an instance that a summarized body calls.
type methodCall struct {
	comp   *ComponentInstance
	method string
}

// watched reports whether w watches a call the body makes.
func (b *batchSummary) watched(w Watcher) bool {
	return slices.ContainsFunc(b.calls, func(c methodCall) bool { return w.Watches(c.comp, c.method) })
}

type codedCDF struct {
	codes []Value
	cdf   *batchCDF
}

// cdf returns the summary's CDF for an aggregator that counts the results in
// codes as successes.
func (b *batchSummary) cdf(codes []Value) *batchCDF {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range b.cdfs {
		if slices.EqualFunc(c.codes, codes, func(x, y Value) bool { return x.Equals(&y) }) {
			return c.cdf
		}
	}
	out := &batchCDF{}
	var all, ok float64
	for _, p := range b.points {
		all += p.weight
		if p.returned && isSuccessCode(p.result, codes) {
			ok += p.weight
		}
		if n := len(out.times); n > 0 && out.times[n-1] == p.latency {
			out.all[n-1], out.ok[n-1] = all, ok
			continue
		}
		out.times = append(out.times, p.latency)
		out.all = append(out.all, all)
		out.ok = append(out.ok, ok)
	}
	// Rounding can leave the totals a hair off 1, and a sample searches for
	// a target up to the total.
	for i := range out.all {
		out.all[i] /= all
		out.ok[i] /= all
		out.fail = append(out.fail, out.all[i]-out.ok[i])
	}
	out.pOK = ok / all
	b.cdfs = append(b.cdfs, codedCDF{codes: codes, cdf: out})
	return out
}

func isSuccessCode(res Value, codes []Value) bool {
	for _, code := range codes {
		if res.Equals(&code) {
			return true
		}
	}
	return false
}

// batchSite holds the summaries of one gobatch body on one instance, keyed
// by the values of the outer locals the body reads. A nil summary marks a
// combination that can't be summarized.
type batchSite struct {
	captured []*ir.Local
	bySig    map[string]*batchSummary
}

// batchSummaryFor returns the summary of the gobatch body code holds, built
// once per Runtime.generation and per value of the outer locals it reads, or
// nil when the body can't be summarized.
func (ci *ComponentInstance) batchSummaryFor(eval *SimpleEval, code irCode) *batchSummary {
	gen := ci.File.Runtime.generation.Load()
	ci.summariesMu.Lock()
	defer ci.summariesMu.Unlock()
	if ci.summaries == nil || ci.summariesGen != gen {
		ci.summaries = map[ir.Node]*batchSite{}
		ci.summariesGen = gen
	}
	site := ci.summaries[code.node]
	if site == nil {
		site = &batchSite{captured: capturedLocals(code.node), bySig: map[string]*batchSummary{}}
		ci.summaries[code.node] = site
	}
	sig, ok := capturedSig(site.captured, code.frame)
	if !ok {
		return nil
	}
	if sum, ok := site.bySig[sig]; ok {
		return sum
	}
	if len(site.bySig) >= summarySigs {
		return nil
	}
	sum := summarize(eval, code)
	site.bySig[sig] = sum
	return sum
}

// capturedSig keys the values of the captured locals in fr. It fails when one
// holds a value that can't be compared, such as a list or a component.
func capturedSig(captured []*ir.Local, fr *frame) (string, bool) {
	if len(captured) == 0 {
		return "", true
	}
	var sb strings.Builder
	for _, l := range captured {
		v := fr.locals[l.Slot]
		if v.Type == nil || !comparable(v) {
			return "", false
		}
		fmt.Fprintf(&sb, "%s=%v;", v.Type, v.Value)
	}
	return sb.String(), true
}

// capturedLocals lists the locals body reads without binding them itself:
// the outer locals every iteration shares. Iterations that read the same
// shared value are independent only given that value, so the summary is
// keyed by it.
func capturedLocals(body ir.Node) []*ir.Local {
	bound := map[*ir.Local]bool{}
	var read []*ir.Local
	var walk func(n ir.Node)
	walk = func(n ir.Node) {
		switch n := n.(type) {
		case *ir.Block:
			for _, s := range n.Stmts {
				walk(s)
			}
		case *ir.Let:
			walk(n.Value)
			for _, l := range n.Locals {
				bound[l] = true
			}
		case *ir.ExprStmt:
			walk(n.X)
		case *ir.Return:
			if n.Value != nil {
				walk(n.Value)
			}
		case *ir.If:
			walk(n.Cond)
			walk(n.Then)
			if n.Else != nil {
				walk(n.Else)
			}
		case *ir.LocalRef:
			if !bound[n.Local] && !slices.Contains(read, n.Local) {
				read = append(read, n.Local)
			}
		case *ir.FieldRef:
			walk(n.Recv)
		case *ir.Call:
			if n.Recv != nil {
				walk(n.Recv)
			}
			for _, a := range n.Args {
				walk(a)
			}
		case *ir.Binary:
			walk(n.Left)
			walk(n.Right)
		case *ir.Unary:
			walk(n.X)
		case *ir.Sample:
			walk(n.From)
		case *ir.Range:
			for _, e := range []ir.Expr{n.Low, n.Mode, n.High} {
				if e != nil {
					walk(e)
				}
			}
			for _, a := range n.Args {
				walk(a)
			}
		case *ir.Dist:
			if n.Total != nil {
				walk(n.Total)
			}
			for _, c := range n.Cases {
				walk(c.Weight)
				walk(c.Body)
			}
			if n.Default != nil {
				walk(n.Default)
			}
		case *ir.Tuple:
			for _, e := range n.Elems {
				walk(e)
			}
		}
	}
	walk(body)
	return read
}

// unsummarizable is the panic value that abandons a summary.
type unsummarizable struct{ why string }

// spath is one path through a body: how likely it is, the time it has taken,
// its locals, and what it returned once done. Paths share locals slices, and
// a let copies the slice before it binds.
type spath struct {
	w      float64
	t      core.Duration
	locals []Value
	done   bool
	ret    Value
}

// alt is one value an expression can take on a path, with its weight and
// the time evaluating it took.
type alt struct {
	w float64
	t core.Duration
	v Value
}

type summarizer struct {
	eval  *SimpleEval
	paths int
	calls []methodCall
}

// summarize returns code's body as a distribution of outcomes, or nil when
// the body uses something a summary can't follow.
func summarize(eval *SimpleEval, code irCode) (out *batchSummary) {
	defer func() {
		if r := recover(); r != nil {
			out = nil
		}
	}()
	sm := &summarizer{eval: eval}
	paths := sm.run(code.node, code.frame.self, []spath{{w: 1, locals: code.frame.locals}})
	paths = sm.merge(paths)
	out = &batchSummary{calls: sm.calls}
	total := 0.0
	for _, p := range paths {
		total += p.w
	}
	for _, p := range paths {
		out.points = append(out.points, outcomePoint{weight: p.w / total, latency: p.t, result: p.ret, returned: p.done})
	}
	slices.SortStableFunc(out.points, func(a, b outcomePoint) int {
		switch {
		case a.latency < b.latency:
			return -1
		case a.latency > b.latency:
			return 1
		}
		return 0
	})
	return out
}

func (sm *summarizer) bail(why string, args ...any) {
	panic(unsummarizable{fmt.Sprintf(why, args...)})
}

func (sm *summarizer) add(paths []spath, p spath) []spath {
	sm.paths++
	if sm.paths > summaryMaxPaths {
		sm.bail("more than %d paths", summaryMaxPaths)
	}
	return append(paths, p)
}

// run follows statement n on every path that hasn't returned.
func (sm *summarizer) run(n ir.Node, self Value, paths []spath) []spath {
	var out, active []spath
	for _, p := range paths {
		if p.done {
			out = append(out, p)
		} else {
			active = append(active, p)
		}
	}
	if len(active) == 0 {
		return paths
	}
	switch n := n.(type) {
	case *ir.Block:
		for _, st := range n.Stmts {
			active = sm.merge(sm.run(st, self, active))
		}
		return append(out, active...)
	case *ir.Let:
		for _, p := range active {
			for _, a := range sm.expr(n.Value, self, p) {
				q := p
				q.w, q.t = p.w*a.w, p.t+a.t
				q.locals = slices.Clone(p.locals)
				if len(n.Locals) == 1 {
					q.locals[n.Locals[0].Slot] = a.v
				} else {
					vals, err := a.v.GetTuple()
					if err != nil {
						sm.bail("let unpacks a non-tuple")
					}
					for i, v := range vals {
						q.locals[n.Locals[i].Slot] = v
					}
				}
				out = sm.add(out, q)
			}
		}
	case *ir.ExprStmt:
		for _, p := range active {
			for _, a := range sm.expr(n.X, self, p) {
				q := p
				q.w, q.t = p.w*a.w, p.t+a.t
				out = sm.add(out, q)
			}
		}
	case *ir.Return:
		for _, p := range active {
			alts := []alt{{w: 1}}
			if n.Value != nil {
				alts = sm.expr(n.Value, self, p)
			}
			for _, a := range alts {
				q := p
				q.w, q.t = p.w*a.w, p.t+a.t
				q.done, q.ret = true, a.v
				out = sm.add(out, q)
			}
		}
	case *ir.If:
		var thens, elses []spath
		for _, p := range active {
			for _, a := range sm.drawn(sm.expr(n.Cond, self, p)) {
				q := p
				q.w, q.t = p.w*a.w, p.t+a.t
				if a.v.IsTrue() {
					thens = sm.add(thens, q)
				} else {
					elses = sm.add(elses, q)
				}
			}
		}
		if len(thens) > 0 {
			out = append(out, sm.run(n.Then, self, thens)...)
		}
		if n.Else != nil && len(elses) > 0 {
			elses = sm.run(n.Else, self, elses)
		}
		out = append(out, elses...)
	default:
		sm.bail("statement %T", n)
	}
	return out
}

// expr returns the values e can take on path p.
func (sm *summarizer) expr(e ir.Expr, self Value, p spath) []alt {
	switch e := e.(type) {
	case *ir.Call:
		return sm.call(e, self, p)
	case *ir.Sample:
		// A sample's draw adds no time, as SimpleEval's doesn't.
		var out []alt
		for _, a := range sm.expr(e.From, self, p) {
			for _, d := range sm.draws(a.v) {
				out = append(out, alt{w: a.w * d.w, t: a.t, v: d.v})
			}
		}
		return out
	case *ir.Unary:
		if e.Op != "not" {
			sm.bail("unary %s", e.Op)
		}
		var out []alt
		for _, a := range sm.drawn(sm.expr(e.X, self, p)) {
			if !a.v.Type.Equals(BoolType) {
				sm.bail("not on %s", a.v.Type)
			}
			a.v.Value = !a.v.Value.(bool)
			out = append(out, a)
		}
		return out
	case *ir.Binary:
		var out []alt
		for _, l := range sm.drawn(sm.expr(e.Left, self, p)) {
			if (e.Op == "&&" || e.Op == "||") && l.v.IsTrue() == (e.Op == "||") {
				out = append(out, alt{w: l.w, t: l.t, v: BoolValue(l.v.IsTrue())})
				continue
			}
			for _, r := range sm.drawn(sm.expr(e.Right, self, p)) {
				var v Value
				if e.Op == "&&" || e.Op == "||" {
					v = BoolValue(r.v.IsTrue())
				} else {
					var msg string
					if v, msg = binaryOp(e.Op, l.v, r.v); msg != "" {
						sm.bail("%s", msg)
					}
				}
				out = append(out, alt{w: l.w * r.w, t: l.t + r.t, v: v})
			}
		}
		return out
	}
	if !pureExpr(e) {
		sm.bail("expression %T", e)
	}
	var now core.Duration
	v, _ := sm.eval.Exec(e, &frame{locals: p.locals, self: self}, &now)
	return []alt{{w: 1, v: v}}
}

// pureExpr reports whether e evaluates to the same value every time, with no
// draws and no calls.
func pureExpr(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Const, *ir.EnumConst, *ir.LocalRef, *ir.SelfRef:
		return true
	case *ir.FieldRef:
		return pureExpr(e.Recv)
	case *ir.Range:
		for _, x := range append([]ir.Expr{e.Low, e.Mode, e.High}, e.Args...) {
			if x != nil && !pureExpr(x) {
				return false
			}
		}
		return true
	case *ir.Dist:
		if (e.Total != nil && !pureExpr(e.Total)) || (e.Default != nil && !pureExpr(e.Default)) {
			return false
		}
		for _, c := range e.Cases {
			if !pureExpr(c.Weight) || !pureExpr(c.Body) {
				return false
			}
		}
		return true
	case *ir.Tuple:
		for _, x := range e.Elems {
			if !pureExpr(x) {
				return false
			}
		}
		return true
	}
	return false
}

// drawn expands each alt holding an outcomes value into its buckets, adding
// each bucket's time, the way an operator samples an outcomes operand.
func (sm *summarizer) drawn(alts []alt) []alt {
	var out []alt
	for _, a := range alts {
		if a.v.Type == nil || a.v.Type.Tag != value.TypeTagOutcomes {
			out = append(out, a)
			continue
		}
		for _, d := range sm.draws(a.v) {
			out = append(out, alt{w: a.w * d.w, t: a.t + d.v.Time, v: d.v})
		}
	}
	return out
}

// draws splits v into the values a draw from it can give, with their
// weights. An outcomes value gives its buckets, and a range gives points at
// evenly spaced quantiles, or every whole number when it's a small uniform
// int range.
func (sm *summarizer) draws(v Value) []alt {
	if v.Type == nil {
		return []alt{{w: 1, v: v}}
	}
	switch v.Type.Tag {
	case value.TypeTagOutcomes:
		o := v.OutcomesVal()
		total := o.TotalWeight()
		if total <= 0 {
			sm.bail("empty outcomes")
		}
		var out []alt
		for _, b := range o.Buckets {
			w := b.Weight / total
			if b.Value.Type != nil && b.Value.Type.Tag == value.TypeTagRange {
				for _, d := range sm.draws(b.Value) {
					out = append(out, alt{w: w * d.w, v: d.v})
				}
				continue
			}
			out = append(out, alt{w: w, v: b.Value})
		}
		return out
	case value.TypeTagRange:
		r, err := v.GetRange()
		if err != nil {
			sm.bail("range: %v", err)
		}
		mk := func(x float64) Value {
			if r.Integer {
				return IntValue(int64(x))
			}
			return FloatValue(x)
		}
		if r.Low == r.High {
			return []alt{{w: 1, v: mk(r.Low)}}
		}
		if n := r.High - r.Low + 1; r.Integer && !r.Triangular && r.Family == nil && n <= 1024 {
			out := make([]alt, 0, int(n))
			for x := r.Low; x <= r.High; x++ {
				out = append(out, alt{w: 1 / n, v: mk(x)})
			}
			return out
		}
		out := make([]alt, 0, summaryRangePoints)
		for i := range summaryRangePoints {
			q := r.Quantile((float64(i) + 0.5) / summaryRangePoints)
			out = append(out, alt{w: 1.0 / summaryRangePoints, v: mk(q)})
		}
		return out
	}
	return []alt{{w: 1, v: v}}
}

// call returns what calling c can give on path p.
func (sm *summarizer) call(c *ir.Call, self Value, p spath) []alt {
	if len(c.Args) > 0 && !(c.Recv == nil && c.Method.Name == "delay") {
		sm.bail("call with arguments")
	}
	var compInst *ComponentInstance
	if c.Recv != nil {
		recv := sm.expr(c.Recv, self, p)
		if len(recv) != 1 || recv[0].t != 0 {
			sm.bail("receiver isn't fixed")
		}
		compInst = componentOf(recv[0].v)
	}
	m := sm.eval.method(c, compInst)
	if compInst != nil {
		if call := (methodCall{compInst, m.Name}); !slices.Contains(sm.calls, call) {
			sm.calls = append(sm.calls, call)
		}
	}
	if m.Native {
		if compInst == nil {
			return sm.delay(c, self, p)
		}
		val, err := compInst.nativeOutcomes(m.Name)
		if err != nil {
			sm.bail("%v", err)
		}
		if val.Type != nil && val.Type.Tag == value.TypeTagOutcomes {
			o := val.OutcomesVal()
			total := o.TotalWeight()
			if total <= 0 {
				sm.bail("empty outcomes from %s", m.Name)
			}
			out := make([]alt, 0, len(o.Buckets))
			for _, b := range o.Buckets {
				out = append(out, alt{w: b.Weight / total, t: b.Value.Time, v: b.Value})
			}
			return out
		}
		return []alt{{w: 1, t: val.Time, v: val}}
	}
	var calleeSelf Value
	if compInst != nil {
		calleeSelf = compInst.self
	}
	paths := sm.merge(sm.run(m.Body, calleeSelf, []spath{{w: 1, locals: make([]Value, len(m.Locals))}}))
	out := make([]alt, 0, len(paths))
	for _, q := range paths {
		out = append(out, alt{w: q.w, t: q.t, v: q.ret})
	}
	return out
}

// delay follows the global native delay(), the one file-level native a
// summary knows. It returns its argument with the delay added to its time.
func (sm *summarizer) delay(c *ir.Call, self Value, p spath) []alt {
	if c.Method.Name != "delay" || len(c.Args) != 1 {
		sm.bail("native function %s", c.Method.Name)
	}
	var out []alt
	for _, a := range sm.expr(c.Args[0], self, p) {
		var d float64
		if i, err := a.v.GetInt(); err == nil {
			d = float64(i)
		} else if f, err := a.v.GetFloat(); err == nil {
			d = f
		} else {
			sm.bail("delay of %s", a.v.Type)
		}
		v := a.v
		v.Time += d
		out = append(out, alt{w: a.w, t: a.t + d, v: v})
	}
	return out
}

// merge joins paths that end in the same state, and cuts each state down to
// summaryPoints latencies.
func (sm *summarizer) merge(paths []spath) []spath {
	if len(paths) <= 1 {
		return paths
	}
	groups := map[string][]spath{}
	var order []string
	for _, p := range paths {
		k := pathKey(p)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], p)
	}
	out := make([]spath, 0, len(paths))
	for _, k := range order {
		out = append(out, reduceTimes(groups[k])...)
	}
	return out
}

func pathKey(p spath) string {
	var sb strings.Builder
	if p.done {
		sb.WriteString("R:")
		sb.WriteString(p.ret.String())
	}
	for _, l := range p.locals {
		sb.WriteByte('|')
		sb.WriteString(l.String())
	}
	return sb.String()
}

// reduceTimes merges paths of one state whose latencies fall in the same
// bin, binning on a log scale between the smallest and largest latency, so
// the slowest outcomes keep their place in the tail. A bin's path takes the
// bin's weight and weighted mean latency.
func reduceTimes(group []spath) []spath {
	if len(group) <= summaryPoints {
		return group
	}
	lo, hi := math.Inf(1), 0.0
	for _, p := range group {
		if p.t > 0 {
			lo = math.Min(lo, p.t)
		}
		hi = math.Max(hi, p.t)
	}
	bins := make([]spath, summaryPoints+1)
	span := math.Log(hi / lo)
	for _, p := range group {
		i := 0
		if p.t > 0 {
			i = 1
			if span > 0 {
				i += int(math.Log(p.t/lo) / span * float64(summaryPoints-1))
			}
		}
		b := &bins[i]
		if b.w == 0 {
			*b = p
			b.t *= p.w
			continue
		}
		b.w += p.w
		b.t += p.t * p.w
	}
	out := make([]spath, 0, summaryPoints)
	for _, b := range bins {
		if b.w > 0 {
			b.t /= b.w
			out = append(out, b)
		}
	}
	return out
}
