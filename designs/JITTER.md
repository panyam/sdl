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

### A dist can hold ranges (D3)

```
delay(sample dist {
    95 => 8ms .. 12ms,
     5 => 50ms .. 2s using lognormal(200ms, 1s)
})
```

`sample` picks a bucket by weight. If the bucket holds a range, the same `sample` draws from it, so one `sample` gives one number. The weights stay exact for the analyses.

### Types (D4)

- Both bounds and the mode are Float or Duration, and `sample` on a range gives a `float`. A range types as `Range[float]`.
- When the bounds are constants, inference checks `low <= high`, `low <= mode <= high`, and the family's own parameters, such as `low <= median <= p99 <= high` for `lognormal`.
- Int ranges, such as `1 .. 5` retries giving a whole number, wait until a problem needs them.
- Ranges hold numbers only. `true .. false` is a type error, and a discrete `dist` covers Bools and enums.

### Grammar (D5)

- `..` binds looser than arithmetic, so `self.Base * 0.8 .. self.Base * 1.2` takes both products as bounds. `using` binds to the range before it.
- `sample` takes the whole range. Today `SAMPLE` has the highest precedence (`%right SAMPLE` in `lib/parser/grammar.y`), so `sample 8ms .. 12ms` would parse as `(sample 8ms) .. 12ms`. The operand of `sample` becomes a range or an expression.
- The lexer has `.` but no `..`. A number followed by `..` must end at the number, so `1..2` lexes as `1 .. 2`, not `1.` and `.2`.

### Runtime (D6)

- A range value holds its bounds, its mode or family, and the family's parameters, evaluated when the range is.
- Each family implements `Sample(rng)` with `SimpleEval.Rand`, which `NewSimpleEvalWithSeed` seeds. A file without ranges draws from the RNG exactly as before, so no existing golden changes.
- `delay` receives a number, as it does today. Ranges don't change `Native_delay`.

### Analyses (D7)

- Each family implements `Mean()`. A uniform range's mean is `(low + high) / 2`, and a triangle's is `(low + mode + high) / 3`. A cut-off log-normal's mean has a closed form.
- `expect` in `flowexpect.go` returns a range's `Mean()`, as it returns a numeric `dist`'s weighted mean. So `let t = sample self.Lat` records the mean for later expressions, as a sampled `dist` does.
- A comparison such as `if (sample self.Lat) > 50ms` still splits 50/50. `expect` handles `&&`, `||` and `not` but no comparisons, and that's already true for a sampled `dist` of numbers. Each family has a CDF, so a later comparison rule could get the exact share above a threshold for ranges, and the same rule could cover a `dist`'s buckets. It isn't part of these tickets.
- Path traversal and the neighbor walk visit a range's bounds and arguments, as they visit a `dist`'s weights and values.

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
