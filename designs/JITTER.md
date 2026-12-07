# Ranges: jitter for delay() and other sampled values

Design for #88. The build tickets are listed at the end.

## Problem

A method that calls `delay(10ms)` takes exactly 10ms on every call. Real hops vary, so a design built from `delay` shows flat latency lines, and its percentiles sit on a few repeated values.

SDL can already vary a delay with a discrete `dist`:

```
delay(sample dist { 50 => 8ms  50 => 12ms })
```

Over 200 runs with `sdl run`, that gave 8ms 108 times and 12ms 92 times. Every call lands on one of the listed values, so percentiles still stack up.

A function that draws from a continuous distribution, say `uniform(8ms, 12ms)`, would fix the percentiles, but the analyses can't see inside it. Flow analysis gives up on any call (`expect` in `lib/runtime/flowexpect.go`), and path traversal sees only a native call. A `dist` is different, because its weights and values are part of the program. Flow analysis reads them to get a mean (#150).

A range keeps that property. Its family and parameters are visible, so an analysis can work out its mean, and later its CDF, without running it.

## Decisions

### A range is a sampled value with bounds (D1)

```
param Lat = 8ms .. 12ms                     // uniform between the bounds
delay(sample self.Lat)

delay(sample 8ms .. 9ms .. 12ms)            // triangular: low, mode, high
delay(sample 5ms .. 500ms using lognormal(20ms, 120ms))
```

- `low .. high` draws uniformly between `low` and `high`.
- `low .. mode .. high` draws from a triangle that peaks at `mode`. `core.SampleWithinRange` already does this.
- `low .. high using name(args)` draws from the named family, cut off at `low` and `high`.
- Every range has both bounds, so every draw lies between them. A long tail is a wide range, never an unbounded one.
- `using` on the three-part form is a compile error, since the mode already names the triangle.
- A range works like a `dist`. It can be a param's value or a local, and `sample` draws from it.

We rejected a `Range(...)` constructor and a `range` keyword. `..` is an operator rather than a word, so the language reserves no new name.

### `using` names the family, and family names aren't keywords (D2)

`using` already means "do this with the named strategy" in `wait replies using WaitQuorum(...)`. A range reuses the token with the same reading.

- A family name has meaning only after `using`. Inference looks it up in a fixed table, and each entry gives the parameter count and types, `Sample` and `Mean`. So `let uniform = 3` still works.
- An unknown name is a compile error at the name, and the error lists the known families: `8ms .. 12ms using unifrom()`.
- A new family is one table entry, with a test that pins its mean and its bounds. Families are added one at a time.
- The `wait` rule is `WAIT CommaIdentifierList USING CallExpr`. Only identifiers come before its `using`, so a range never parses there.

The first family is `lognormal(median, p99)`. Both numbers can be read off a latency chart. The bounds cut it off, so a draw never leaves `low .. high`.

"Cut off" means a draw outside the bounds is dropped and the rest of the curve is rescaled to fill the range (#202). `Quantile` maps p into the kept share of the curve, so a draw still takes one number from the RNG. The arguments describe the curve before the cut. Bounds well outside the curve's body move the median and p99 by a few percent, and a bound that cuts into the body moves them more:

![5ms .. 500ms: the cut moves p50 from 20ms to 20.7ms; a clamp puts 3.6% of draws at exactly 5ms](jitter/lognormal-cut-5ms.svg)

![15ms .. 500ms: the cut moves p50 to 28.5ms; a clamp puts 35% of draws at exactly 15ms](jitter/lognormal-cut-15ms.svg)

We rejected clamping, which turns a draw below `low` into `low`. It keeps the median and p99 exact, but a tight `low` makes a spike at the floor that no real latency chart shows. `median < p99` is strict, since equal arguments give a curve of width zero, and the plain value says that.

### A dist can hold ranges (D3)

```
delay(sample dist {
    95 => 8ms .. 12ms,
     5 => 50ms .. 2s using lognormal(200ms, 1s)
})
```

`sample` picks a bucket by weight. If the bucket holds a range, the same `sample` draws from it, so one `sample` gives one number. The weights stay exact for the analyses.

When any bucket is a `Range[T]`, every plain T bucket becomes the one-point range `V .. V`, and the dist types as `Outcomes[Range[T]]`. `sample` on that gives a T. So every bucket of a dist has one type, and a plain value is a range of width zero, as in D8's mixture. A dist with no range bucket stays `Outcomes[T]`. A one-point range returns its value without drawing from the RNG, so a plain bucket costs no extra draw.

### Types (D4)

- A range types as `Range[T]`, and T is `int` or `float`. If both bounds are ints, the range is `Range[int]`, and `1 .. 5` draws a whole number from 1 to 5, both ends included. If either bound is a float or a duration, the range is `Range[float]`. Durations are floats, so `8ms .. 12ms` is `Range[float]`.
- `sample` on a `Range[T]` gives a T. An int triangle rounds its draw.
- `using` families take float ranges only for now. `1 .. 5 using lognormal(2, 4)` is a compile error.
- A bound can be any numeric expression, such as `self.Base * 0.8 .. self.Base * 1.2` or `X.y() .. Y.z()`. The bounds are evaluated each time the range expression runs, and a call in a bound adds its latency as any call does.
- A bound must be a number. `dist { ... } .. 5` is a type error, and `(sample d) .. 5` works. Operators on a `dist` follow the same rule.
- When the bounds are constants, inference checks `low <= high`, `low <= mode <= high`, and the family's own parameters, such as `low <= median < p99 <= high` for `lognormal`. When a bound is computed, the runtime checks the same order and raises an error.
- Ranges hold numbers only. `true .. false` is a type error, and a discrete `dist` covers Bools and enums.
- A `Range[T]` param accepts a plain T as its default or override, and the runtime stores the range `V .. V`. So `Hop(Lat = 10ms)` gives a fixed 10ms on a param declared `Range[Float]`. A `Range[int]` fits a `Range[float]` param and draws floats there. These are the only places a plain value becomes a range: dist buckets and range params.
- The type is written `Range[Int]`, `Range[Float]` or `Range[Duration]`. `Duration` names Float, as duration literals already are.

### Grammar (D5)

- `..` binds looser than arithmetic, so `self.Base * 0.8 .. self.Base * 1.2` takes both products as bounds. `using` binds to the range before it.
- `sample` takes the whole expression to its right, ranges included, so `sample 8ms .. 12ms` is `sample (8ms .. 12ms)` with no grammar change for `sample`. That was already true: `sample d + 1` parses as `sample (d + 1)`.
- The lexer has `.` but no `..`. A number followed by `..` must end at the number, so `1..2` lexes as `1 .. 2`, not `1.` and `.2`.

### Runtime (D6)

- A range value holds its bounds, its mode or family, and the family's parameters, evaluated when the range is.
- Each family implements `Sample(rng)`, `Mean()` and `Quantile(p)`. `Sample` draws with `SimpleEval.Rand`, which `NewSimpleEvalWithSeed` seeds. A file without ranges draws from the RNG exactly as before, so no existing golden changes.
- `delay` receives a number, as it does today. Ranges don't change `Native_delay`.

### Analyses (D7)

- Each family implements `Mean()`. A uniform range's mean is `(low + high) / 2`, and a triangle's is `(low + mode + high) / 3`. A cut-off log-normal's mean has a closed form.
- When a bound is a call, flow analysis can't know the mean and treats the range as unknown, as it treats the call.
- `expect` in `flowexpect.go` returns a range's `Mean()`, as it returns a numeric `dist`'s weighted mean. So `let t = sample self.Lat` records the mean for later expressions, as a sampled `dist` does.
- A comparison such as `if (sample self.Lat) > 50ms` still splits 50/50. `expect` handles `&&`, `||` and `not` but no comparisons, and that's already true for a sampled `dist` of numbers. Each family has `Quantile`, which gives its CDF. A later comparison rule could use it to get the exact share above a threshold for ranges, and the same rule could cover a `dist`'s buckets. It isn't part of these tickets.
- Path traversal and the neighbor walk visit a range's bounds and arguments, as they visit a `dist`'s weights and values.

### Ranges and `Outcomes` share an interface, not a type (D8)

A `dist` types as `Outcomes[T]`. SDL applies no operators to it: `let x = dist { 50 => 1  50 => 2 }` then `return x + 1` fails with `cannot apply to Outcomes[int] and int`, and `(sample x) + 1` works.

- `core.Range` implements `Sample`, `Mean` and `Quantile`. The runtime has one `draw` for both kinds, used by `sample`, by operands from natives and by `not`. Inference has one check that asks whether a type is sampleable and what `sample` gives. `sample` and `dist` buckets accept either kind, and flow analysis reads a mean from either. `Outcomes` gets Go `Mean` and `Quantile` methods when the comparison rule in D7 needs them.
- They stay two types. `Outcomes[T]` holds any T, including bools, enums and tuples, and `Range[T]` holds numbers. The natives' bucket algebra (`Split`, `If`, `And`, `Then`) works on discrete buckets, and a continuous bucket has no closed form under `And`.
- A range takes no operators, so `r + 5` is a compile error and `(sample r) + 5` works. Lifting would give exact answers for shift and scale, then fail at `r1 + r2`, whose sum is no longer a range. The one operator worth lifting later is comparison: `r > 50ms` would give an `Outcomes[bool]` weighted by the CDF, for ranges and `dist` alike.

An analytical evaluator would need a single representation. The SDL evaluator samples today, but the natives in `lib/components` still combine `Outcomes[AccessResult]` with `And` and shrink it with `TrimToSize`, and `core.RangedResult` already holds a bucket with a min/mode/max triangle. Such an evaluator would treat every value as a mixture, where each bucket holds a weight and either a point or a range. It would expand each range into K buckets with `Quantile`, take cross products and reduce. So `Quantile` is the one thing this design adds for it, and the merge would happen in the runtime representation rather than the surface types. Such an evaluator also has to know when two uses come from one draw: after `let x = sample r`, `x - x` is always 0, and treating the uses as independent gives a spread. Sampling gets that right without tracking anything. That's one reason to keep sampling as the default.

## Questions from #88 that didn't need a decision

- **Determinism (Q4).** Every draw already comes from `SimpleEval.Rand`.
- **The bucket evaluator (Q5).** `delay` receives a sampled number, never an `Outcomes`, so no bucket count multiplies.
- **Flow analysis (Q6).** The flow solver reads a native call's delay and discards it (`_ = delay` in `lib/runtime/flowrteval.go`). A range in a `delay` changes no rate.
- **Queueing (Q7).** `ResourcePool` takes its service time from its `AvgHoldTime` param, not from the `delay` calls in the method holding it. A jittered `delay` doesn't change the pool's M/M/c numbers, and the two can disagree. That was already true of fixed delays.
- **Default (Q3).** `delay(10ms)` stays exact, and jitter is opt-in. The goldens and `make exercise` keep their numbers.

## Related

`WaitAll` runs a `gobatch` body once and uses that one latency for every iteration (`lib/runtime/aggregator.go`). `WaitQuorum` already runs the body once per iteration and records each latency. With fixed delays the difference doesn't show. With ranges, waiting for all of `gobatch n` should take the slowest of n draws.

## Tickets

- #201: `..` ranges with uniform and triangular draws, `sample` on ranges and inside `dist`, `Mean()` in flow analysis, the language reference, and goldens.
- #202: `using` families, with `lognormal(median, p99)` as the first.
- #203: `WaitAll` over `gobatch n` takes the slowest of n draws.
