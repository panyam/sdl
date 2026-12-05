# Injections: faults and limits from the system

Design for #197. The build tickets are listed at the end.

## Problem

Say a problem asks what happens when 2% of disk reads fail. Today the Disk has to model that itself, with a param and a sampled dist, as `WorkerPool` does in `lib/patterns/compute.sdl`:

```
param FailureRate Float = 0.0

method Submit() Bool {
  ...
  return sample dist {
    1.0 - self.FailureRate => true
    self.FailureRate => false
  }
}
```

The other route is a wrapper component in front of the Disk. It shows up in the diagram and the call tree, and every caller has to be rewired through it.

Both put the scenario inside the design. A Disk shouldn't need to know how often it fails, and a scenario that turns a fault on shouldn't have to edit components. 110 of leetcoach's 126 problem write-ups mention failures or limits, so this comes up in most problems.

designsim, an earlier simulator, sketched decorators for this: a chain attached to a component from outside, which the component can't see. It leaned towards storing them in the world rather than in the component or its parent. The full notes are quoted in #197.

## Decisions

### An injection is a system body call, like generator (D1)

```
system S(app App) {
  generator("load", app.Get, rate(100))
  inject("flaky-disk", app.disk.Read, returns(0.02, false))
  inject("slow-db", app.db.Query, delays(20ms))
  inject("api-cap", app.api.Call, limit(rate(50), HttpStatusCode.TooManyRequests))
}
```

- The system body already holds the scenario: generators drive load and metrics watch it. An injection changes the conditions, so it sits beside them. This is designsim's "world".
- Each injection has a name, as a generator does. The CLI and the dashboard turn it on and off by name (D6).
- Components don't change, and the diagram gets no new node.
- The call is `inject`, not `fault`, because an injection can return any value, and some of those values aren't failures (D2).

Today the system body rejects the call:

```
f/disk.sdl:19:3: unknown system body function 'inject' (expected generator or metric)
```

### No value means failure, so an injection names what the call returns (D2)

SDL attaches no meaning to `false` or to `HttpStatusCode.ServiceUnavailable`. A caller branches on whatever comes back. So an injection that cuts a call short names the value it returns, and nothing defaults:

```
returns(0.02, false)                              // 2% of calls return false
returns(0.01, HttpStatusCode.ServiceUnavailable)  // 1% return a 503
returns(0.05, HttpStatusCode.GatewayTimeout, 1s)  // 5% take 1s, then return a 504
returns(1.0, false)                               // the target is down
```

- `returns(chance, value)` returns `value` without running the method's body. The call takes no time.
- An optional third argument gives the time the call takes before it returns. A timeout is a `returns` that takes the timeout's duration, so timeouts need no separate feature.
- Inference checks that `value` has the method's return type. A mismatch is a compile error at the `inject` call that names both types.
- We rejected a `fail(chance)` that would return `false` for Bool methods. It makes `false` special, and it has no answer for methods that return an enum, which covers most of `@patterns/`.

### Three effects (D3)

- `returns(chance, value [, took])` is D2.
- `delays(d)` adds `d` before the method runs, on every call. Once ranges land (#201), `d` can be a range: `delays(sample 10ms .. 30ms)`.
- `limit(rate(n [, interval]), value)` admits `n` calls per interval, and the rest return `value` without running. Calls over the limit take no time.

A limit admits a share of the calls. With 100 calls/s against `limit(rate(50), ...)`, half run and half return `value`. That is the share an ideal limiter passes. The `RateLimiter` pattern in `lib/patterns/edge.sdl` is coarser: once overloaded it fails every call. The pattern stays for designs that want a limiter in the call tree.

### A target is a method or a whole component (D4)

- `app.disk.Read` targets one method on one instance.
- `app.disk` targets every method of that instance. With `returns` or `limit`, every method must return the value's type. Otherwise it's a compile error that names the first method that doesn't.
- Targets name instances through the system's params, like generator targets do, and are checked by the same `checkSystemTarget` in `lib/loader/infer.go`. Two instances of one component type are injected separately.
- Native components can be targets. `SimpleEval.invoke` runs natives through the same path (D5).

### Order (D5)

Several injections on one target apply in the order they appear in the system body, top to bottom, like designsim's decorator stack:

- Each `delays` adds its time.
- Each `returns` and `limit` draws in turn. The first one that fires sets the result, and the rest are skipped.
- If none fires, the method runs.

`SimpleEval.invoke` in `lib/runtime/simpleeval.go` runs every component method call, SDL and native. It checks the instance's injections for the method before the body runs. Draws use `SimpleEval.Rand`, so a seeded run repeats.

A `limit` needs the arrival rate. The flow solve already gives each method's rate, and #199 pushes it into the Batcher the same way. The runtime admits each call with chance `min(1, n / rate)`.

### Live on and off (D6)

- A declared injection starts on, as a declared generator does.
- `sdl inject start|stop <name>` and `sdl inject list` mirror `sdl gen`. The dashboard lists injections beside generators, each with a toggle.
- Turning an injection on or off reruns the flow solve, as a generator change does.
- Adding an injection from the CLI, without editing the file, mirrors `sdl gen add` and can come later. The first build covers the declared ones.

### Analyses (D7)

Flow analysis already keeps a success rate for each (component, method) in `scope.SuccessRates` (`lib/runtime/flowrteval.go`), and a local assigned from a call takes that rate (`trackLocal`).

- `returns(p, v)`: the method's body, and every call inside it, runs at `(1 - p)` of the arrival rate. For a Bool method, the success rate becomes `(1 - p) * s + p * [v]`, where `s` is the rate without the injection and `[v]` is 1 for `true` and 0 for `false`. A non-Bool value changes no rate in the caller, which matches how a guard on an enum result works today (#150).
- `limit(rate(n), v)`: the body runs at `min(rate, n)`. A Bool `v` folds into the success rate the same way, with `p = max(0, 1 - n / rate)`. The solver already iterates rates for back-pressure, so a limit converges with the rest.
- `delays(d)`: rates don't change. Latency estimates add `d`.
- Path traces and the diagram show an injected target as a badge on its node, not a new node. A trace marks a call an injection cut short with the injection's name.

## Questions from #197 that didn't need a decision

- **Where injections are stored.** designsim weighed the world, the component and the parent system. The system body is SDL's world: it already holds generators and metrics, and components can't see it.
- **Whether decorators change ordering.** They don't. An injection runs at the start of the call and adds no queue. A queue stays a component (`MMCKQueue`) when a design wants one.
- **Failures carried on the message.** `returns` with a duration covers timeouts and outages without a message model.

## Later

- A param or `uses` default can't refer to an injection, and patterns keep their `FailureRate` params. Whether patterns should drop them once injections exist can wait until a few problems use both.
- Thrown failures, a `fail` that unwinds to the nearest handler, would let an injection fail any method without naming a value, and would give metrics an error count. We're sticking to values for now (#209).
- Duplicate deliveries, and dropped calls that never return, need a caller-side model. They're out of scope here.

## Tickets

1. Parse and infer `inject(name, target, effect)`, with `returns`, `delays` and `limit`, and their compile errors (D1 to D4). Done when the examples here validate, and a wrong value type, a bad target and an unknown effect each give an error at the right position (`lib/loader/testdata/errors/`).
2. Runtime and flow analysis for `returns` and `delays` (D5, D7). Done when a seeded run of `returns(0.02, false)` on a Bool method returns `false` close to 2% of the time, the flow solve shows the body's calls at 98% of the rate, and every existing golden is unchanged.
3. `limit` (D3, D5, D7). Done when 100/s against `limit(rate(50), false)` runs the body at 50/s in the flow solve and in a seeded run.
4. On and off from the CLI and the dashboard (D6). Done when `sdl inject stop <name>` changes the solved rates and the dashboard toggles match.
5. Badges in the diagram and markers in traces (D7). This ticket can wait.
