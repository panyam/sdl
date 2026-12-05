# Faults: failures and limits as component values

Design for #197. The build tickets are listed at the end. Thrown failures (#209) build on this design, so the two are decided together.

## Problem

Say a problem asks what happens when 2% of database queries return a 503. Today only a few patterns can fail at all. `WorkerPool`, `ExternalService` and `WorkflowEngine` carry a failure param and sample it:

```
param FailureRate Float = 0.01

method Call() Bool {
  ...
  return sample dist {
    1.0 - self.FailureRate => true
    self.FailureRate => false
  }
}
```

`KVStore`, `RelationalDB`, `LoadBalancer` and the natives (`Disk`, `Cache`) can't fail, apart from a `ResourcePool` timeout. A problem that wants a flaky database has to write its own. Most failures in real systems also carry a reason, such as a 502, a 503 or a 504, and a Bool can't say which.

110 of leetcoach's 126 problem write-ups mention failures or limits, so this comes up in most problems.

## Decisions

### A component models its own faults (D1)

A component that can fail says so with params and a sampled `dist`, as `ExternalService` does. The engine gets no new construct for faults.

- The fault lives where it happens, so a reader of the component sees how it fails.
- It uses what already exists: params, `dist`, `sample` and enums. Inference, the runtime and the flow solver handle all four today.
- `sdl set arch.db.Unavailable 0.1` changes a fault while the simulation runs, as it changes any param.
- A design that wants a healthy and a broken run sets the params in each run's overrides.

We considered an `inject(name, target, effect)` call in the system body, next to `generator` and `metric`. It would let a fault hit any method without editing the component. It also needs a new system body call, a check before every method call in `SimpleEval.invoke`, its own case in the flow solver, and new CLI and dashboard controls. That's a new engine construct for a case problems rarely need, since a problem's author can edit its components. It moves to "Later".

### No value means failure (D2)

SDL attaches no meaning to `false` or to `HttpStatusCode.ServiceUnavailable`. A caller branches on whatever comes back. So a fault is a return value, and a component picks the values that fit its methods:

```
param Unavailable Float = 0.0
param BadGateway Float = 0.0

method Query() HttpStatusCode {
  ...
  return sample dist {
    1.0 - self.Unavailable - self.BadGateway => HttpStatusCode.Ok
    self.Unavailable => HttpStatusCode.ServiceUnavailable
    self.BadGateway => HttpStatusCode.BadGateway
  }
}
```

- A Bool method fails with `false`, as the patterns do today.
- `HttpStatusCode` in `lib/stdlib/common.sdl` gains `BadGateway` (502) and `GatewayTimeout` (504). It already has `ServiceUnavailable` (503) and `TooManyRequests` (429).
- Each fault param defaults to 0, so existing designs and goldens don't change.

### A slow failure is a branch that waits (D3)

A timeout waits, then fails. A component writes it as a branch:

```
let timedOut = sample dist {
  self.TimeoutRate => true
  1.0 - self.TimeoutRate => false
}
if timedOut {
  delay(self.Timeout)
  return HttpStatusCode.GatewayTimeout
}
```

Extra latency needs nothing new either. #201's ranges give `delay(sample 8ms .. 12ms)`.

### Patterns and natives gain fault params (D4)

- The storage and edge patterns that can't fail today gain fault params. Those are `KVStore`, `RelationalDB`, `ObjectStore`, `StorageNode`, `SearchIndex`, `LoadBalancer`, `CDN` and `DnsServer`. Methods that return `HttpStatusCode` get one param per status they model. Bool methods get one `FailureRate`.
- `Disk` gains a `FailureRate`, declared in `common.sdl` and set from Go, as #136 requires. `Cache` doesn't: a miss already models it.
- `docs/PATTERNS.md` lists each pattern's fault params, and `lib/patterns/patterns_test.go` checks each one's failure share.

### The flow solver tracks enum outcomes (D5)

Today the solver keeps one mean for each expression (`expectation` in `lib/runtime/flowexpect.go`). A Bool's mean is the chance it's true. An enum has no mean, so a guard on one doesn't count its returns, and the statements after it run at the full rate (#150).

Here's an example:

```
let status = self.db.Query()
if status != HttpStatusCode.Ok {
  return false
}
self.cache.Write()
```

With 3% `ServiceUnavailable`, `cache.Write` runs at 97% of the rate. Today the solver says 100%.

The change:

- An expectation holds a chance for each enum value, next to the Bool mean.
- A sampled `dist` over enum values records those chances. A local takes them from its `let`, and a call takes them from the method's returns.
- `x == V` and `x != V` become Bools with that chance, so `if`, `not`, `&&` and `||` work as they do for Bools.

A method's success rate in `scope.SuccessRates` keeps its meaning for Bool methods. An enum method gets the chance of each value instead.

### Limits admit their share (D6)

The `RateLimiter` pattern in `lib/patterns/edge.sdl` is a pool of `LimitPerWindow` slots. Once it's overloaded, every check fails. An ideal limiter at 100 calls/s against a limit of 50 admits half.

`RateLimiter` admits each call with chance `min(1, n / rate)`, from the solved arrival rate. #199 pushes the rate into the `Batcher` the same way. The rest get `false`, or `TooManyRequests` from `ApiGateway`.

## Thrown failures (#209)

Every caller propagates a failure by hand today (`if not ok { return false }`). #209 adds a `fail` that unwinds to the nearest handler. It has to choose what a thrown failure carries:

- **(a)** a separate failure type, as in Java;
- **(b)** a value of the method's own return type, with different control flow, closer to Go. We lean towards this one.

This design keeps (b) cheap. A component written to D2 returns `HttpStatusCode.ServiceUnavailable`. Under (b) the same fault becomes `fail HttpStatusCode.ServiceUnavailable`. The params, the values and the dist stay. Only `return` becomes `fail`. D5's outcome tracking also gives the solver what (b) needs, which is the chance that a call ends with each value. Under (b), "unwinds" is one more kind of ending.

Under (a), every fault written to D2 changes type, and the solver needs a second result kind.

#209 records its decision in this file, as a new section, with its build tickets.

## Later

- `inject`, for faults in components a problem can't edit, such as a third party's library. The D1 notes above keep the design.
- Duplicate deliveries, and dropped calls that never return, need a caller-side model. They're out of scope here.

## Tickets

1. `HttpStatusCode` gains `BadGateway` and `GatewayTimeout` (D2). Patterns and `Disk` gain fault params (D4). Done when each pattern's test checks its failure share, and every existing golden is unchanged.
2. The flow solver tracks enum outcomes (D5). Done when the example in D5 solves `cache.Write` at 97% of the rate, and a golden in `testdata/flows/` pins it.
3. `RateLimiter` admits `min(1, n / rate)` (D6). Done when 100/s against a limit of 50 admits 50/s in the flow solve and in a seeded run.
