# Patterns

Leetcoach's problem library names 42 components in `problems/CATALOG.md` (panyam/leetcoach#20). Two of them are in the stdlib already: `Cache`, and `Queue` (as `MMCKQueue`). This page designs the other 40 as SDL components built from stdlib parts. It also lists what SDL has to gain before they can be built. #102 wrote it, and #103 builds it.

## How a pattern looks

A pattern is an ordinary SDL component. It lives in `lib/patterns/`, which is embedded, and it's imported as `@patterns/<file>.sdl`, the same way `@stdlib/` works (#35). There's one file per catalog section:

| File | Catalog section |
|---|---|
| `@patterns/edge.sdl` | Edge and routing |
| `@patterns/compute.sdl` | Compute |
| `@patterns/storage.sdl` | Storage |
| `@patterns/messaging.sdl` | Messaging and streams |
| `@patterns/coordination.sdl` | Coordination |

A problem imports what it uses: `import AppServer, KVStore from "@patterns/compute.sdl"`.

The rules:

- Names are the catalog's names, such as `KVStore` and `ShardRouter`. Leetcoach's problems already use them.
- Every catalog parameter is a `param` with a default. Its name says the unit where one applies (`ServiceTime` in seconds, written as `20ms`; `HitRate` from 0 to 1). A problem overrides the ones its table gives.
- Scale is a parameter rather than a component. Instances, shards, replicas and partitions set a `ResourcePool`'s `Instances`, and its `Size` is the concurrency of each one, so the rate splits evenly across `Instances` separate queues (#224). That queues more than one queue of `Instances × Size` slots: at 50% load, 3 servers of 1 slot wait 10ms on average, and one queue of 3 slots waits 1.6ms. A pool that every server pulls from, such as `WorkerPool`'s queue, keeps one queue. SDL has no arrays of components, so every instance is identical. The catalog says the same thing: "Sharding, replication and region count are parameters of a component."
- A hot key gets its own path. A sampled branch sends the hot share of traffic to a pool the size of one shard, so the hot shard saturates first, as it does in practice.
- A pattern is self-contained. It models its own capacity and latency, and constructs only its own internals, such as its pools and indexes. A problem chains calls to wire patterns together (`if self.jobs.Submit() { return self.resize.Run() }`), so no pattern injects another component. Nothing checks a `uses` field's type until #130, and this keeps that question out of the library (#154).

## Four shapes

Most patterns follow one of these four. The tier and the async stage are in `lib/patterns/` as written here. The front and the store are the designs for #155 and #156. They rely on two things #148 and #149 added. Operators work at runtime, and a parent's arguments reach a pattern before it sizes its parts.

A tier holds a pool sized by instances and concurrency for the service time. `AppServer` is the model, and `Hsm`, `DnsServer`, `Placer` and `IdAllocator` follow it.

```
component AppServer {
  param Instances Int = 4
  param Concurrency Int = 8
  param ServiceTime Float = 20ms

  uses pool = ResourcePool(Size = self.Instances * self.Concurrency, AvgHoldTime = self.ServiceTime)

  method Handle() Bool {
    let ok = self.pool.Acquire()
    if not ok {
      return false
    }
    delay(self.ServiceTime)
    return true
  }
}
```

`AppServer(Instances = 10)` gives a pool of 80, since the parent's 10 arrives before the pool is built.

A front puts a check or a cache in front of a slower path. `CDN` is the model, and `LoadBalancer`, `ApiGateway` and `RateLimiter` follow it.

```
component CDN {
  param HitRate Float = 0.9
  param EdgeLatency Float = 5ms
  param OriginLatency Float = 80ms

  uses edge = Cache(HitRate = self.HitRate)

  method Get() Bool {
    delay(self.EdgeLatency)
    let hit = self.edge.Read()
    if hit {
      return true
    }
    delay(self.OriginLatency)
    return true
  }
}
```

A store models its shards as one pool, adds a pool for the hot key, and uses a stdlib index for the access cost. `KVStore` is the model, and `RelationalDB`, `StorageNode` and the indexes follow it.

```
component KVStore {
  param Shards Int = 8
  param ConcurrencyPerShard Int = 16
  param ReadLatency Float = 2ms
  param HotKeyShare Float = 0.05

  uses shards = ResourcePool(Size = self.Shards * self.ConcurrencyPerShard, AvgHoldTime = self.ReadLatency)
  uses hot = ResourcePool(Size = self.ConcurrencyPerShard, AvgHoldTime = self.ReadLatency)
  uses index = HashIndex()

  method Get() Bool {
    let isHot = sample dist {
      self.HotKeyShare => true
      1.0 - self.HotKeyShare => false
    }
    if isHot {
      let ok = self.hot.Acquire()
      if not ok {
        return false
      }
    } else {
      let ok = self.shards.Acquire()
      if not ok {
        return false
      }
    }
    return self.index.Find()
  }
}
```

A replicated store writes to all `Replicas` in a `gobatch` and waits with `WaitQuorum(self.WriteQuorum, HttpStatusCode.Ok)`, and a read asks `ReadQuorum` of them (#152). `Coordinator` commits at a majority, `Replicas / 2 + 1`.

An async stage puts a queue in front of workers. `WorkerPool` is the model, and `DelayQueue`, `StreamProcessor` and `BatchJob` follow it.

```
component WorkerPool {
  param Workers Int = 16
  param ServiceTime Float = 50ms
  param QueueCapacity Int = 0

  uses queue = MMCKQueue(Servers = self.Workers, AvgServiceTime = self.ServiceTime, Capacity = self.QueueCapacity)

  method Submit() Bool {
    let queued = self.queue.Enqueue()
    if not queued {
      return false
    }
    self.queue.Dequeue()
    delay(self.ServiceTime)
    return true
  }
}
```

Retries are a `for` loop. A loop on a sampled condition, such as `for sample self.Retry { ... }`, runs until the sample comes up false, and a `for` over a count with a `return` on success stops early. Flow analysis counts the expected number of tries either way (#150). `WorkflowEngine` retries its steps this way.

A fan-out runs its writes in a `gobatch` and waits for them, so the event takes about one write's latency. Flow analysis multiplies the writes by the expected count, as it does a loop's. `Fanout` and `PubSub` work this way.

A batch calls `self.batcher.Wait()` and then does the batch's work. Each caller waits for its batch to form and then for the work, and flow analysis runs the work once per batch (#151). `ModelServer` and `ShardRouter`'s `Route` batch this way, with `MaxBatch` and `BatchTimeout`. Both default to `MaxBatch = 1`, which doesn't batch. `Batched` runs any `BatchTarget` once per batch.

A problem wires them by calling one after another. `examples/patterns/inference.sdl` puts a `LoadBalancer` in front of an `AppServer`, then calls a `ModelServer` and appends to a `Log`:

```
component InferenceService {
  uses lb = LoadBalancer(AddedLatency = 1ms)
  uses api = AppServer(Instances = 4, Concurrency = 32, ServiceTime = 5ms)
  uses model = ModelServer(Devices = 8, ConcurrencyPerDevice = 4, RequestLatency = 400ms)
  uses requests = Log(Partitions = 6, AppendLatency = 3ms)

  method Complete() Bool {
    self.lb.Route()
    let accepted = self.api.Handle()
    if not accepted {
      return false
    }
    let answered = self.model.Infer()
    if not answered {
      return false
    }
    return self.requests.Append()
  }
}
```

## Blockers

| Ticket | What's missing | Patterns it blocks |
|---|---|---|
| #27, #28 | Gauges: memory held, and levels that build up | `ModelServer` (GPU and KV-cache memory), `Log` (consumer lag), `Sandbox` (warm pool), `ConnectionGateway` (open connections) |
| #202 | Ranges (`8ms .. 12ms`, #201) give `delay()` jitter, but not long tails (`using lognormal(...)`, #202). Design in `designs/JITTER.md` | Optional everywhere; tail latency looks too clean without them |

Every entry is built. The open tickets add detail to a pattern that already runs, such as a gauge for `Log`'s consumer lag.

## Every catalog entry

"Parts" lists the stdlib pieces a pattern composes, and "Waits on" lists the open tickets it needs.

| Entry | Used by | Shape | Parts | Waits on |
|---|---|---|---|---|
| `LoadBalancer` | 80 | front | `delay` | |
| `ApiGateway` | 14 | front | `delay`, `ResourcePool` as a rate limit | |
| `CDN` | 23 | front | `Cache`, `delay` | |
| `ConnectionGateway` | 23 | tier | `ResourcePool` per server, `delay` | #28 for connections held |
| `MediaForwarder` | 2 | tier | `ResourcePool`, `delay` | |
| `RateLimiter` | 4 | front | a sampled reject share computed from limit and rate | |
| `ShardRouter` | 14 | front | `delay`, a replica pool, `WaitQuorum`, `Batcher` | |
| `DnsServer` | 2 | tier | `ResourcePool`, `delay` | |
| `AppServer` | 95 | tier | `ResourcePool`, `delay` | |
| `WorkerPool` | 52 | async | `MMCKQueue`, `delay` | |
| `Placer` | 4 | tier | `ResourcePool`, `delay` per pass | |
| `Fanout` | 10 | async | `gobatch` over a sampled count | |
| `ModelServer` | 29 | tier | `ResourcePool` per device, `Batcher` | #27, #28 |
| `StatefulShard` | 13 | store | shard pool, hot-key pool | |
| `ExternalService` | 24 | tier | `delay`, a success `dist`, `ResourcePool` as a rate limit | |
| `Hsm` | 1 | tier | `ResourcePool` per device, `delay` | |
| `Sandbox` | 3 | tier | `ResourcePool`, warm and cold start `dist` | #28 for the warm pool |
| `Cache` | 57 | stdlib | `Cache` | |
| `KVStore` | 68 | store | shard pool, hot-key pool, `WaitQuorum` over replicas | |
| `StorageNode` | 10 | store | `ResourcePool`, `WaitQuorum` over replicas | |
| `RelationalDB` | 43 | store | shard pool, `BTreeIndex`, `delay` per transaction | |
| `ObjectStore` | 45 | store | `delay` for first byte plus size over throughput | |
| `SearchIndex` | 13 | store | scatter over shards, `delay` | |
| `GeoIndex` | 5 | store | `ResourcePool`, `delay` | |
| `VectorIndex` | 10 | store | `ResourcePool`, `delay`, a recall `dist` | |
| `TimeSeriesStore` | 2 | store | `ResourcePool`, `delay` | |
| `OlapStore` | 3 | store | `ResourcePool`, `delay` | |
| `SortedSet` | 5 | store | `ResourcePool`, `delay` | |
| `PrefixIndex` | 1 | store | `delay` | |
| `GraphIndex` | 2 | store | `ResourcePool`, `delay` | |
| `Queue` | 42 | stdlib | `MMCKQueue` | |
| `Log` | 42 | async | `ResourcePool` per partition, `delay` | #28 for consumer lag |
| `PubSub` | 9 | async | `gobatch` over subscribers | |
| `RelayTree` | 1 | async | `gobatch` over receivers, `delay` per hop | |
| `DelayQueue` | 12 | async | `MMCKQueue`, `delay` | |
| `StreamProcessor` | 21 | async | `MMCKQueue`, `delay` for the window | |
| `BatchJob` | 40 | async | a slow `generator` rate, `delay` for the run | |
| `IdAllocator` | 6 | tier | `ResourcePool`, `delay` | |
| `Coordinator` | 13 | store | `delay`, `WaitQuorum` over a majority | |
| `Membership` | 11 | tier | heartbeat rate computed from members and interval | |
| `WorkflowEngine` | 4 | async | `for` over steps, retried | |

`Coordinator` models latency only. The simulation can't show consensus correctness, and the catalog says so too.

## Build order

#103's sub-issues follow the catalog sections, ordered by how many problems each unblocks: compute (#154), edge and routing (#155), storage (#156), messaging and streams (#158), and coordination (#159). #154 also creates `lib/patterns/` and the `@patterns/` embed, so the others wait on it. Each sub-issue is blocked by the tickets in its rows above. Every pattern gets a test that loads it, runs its generator and checks the flow rates. The patterns used by 40 or more problems also appear in an example under `examples/patterns/`: `inference.sdl`, `pastebin.sdl` and `orders.sdl` (#103).

## What's built

| File | Patterns | Still to come |
|---|---|---|
| `@patterns/compute.sdl` | `AppServer`, `WorkerPool`, `ExternalService`, `StatefulShard`, `Placer`, `Hsm`, `Sandbox`, `ModelServer`, `Fanout`, `Batched` | |
| `@patterns/messaging.sdl` | `Log`, `BatchJob`, `StreamProcessor`, `DelayQueue`, `PubSub`, `RelayTree` | |
| `@patterns/edge.sdl` | `LoadBalancer`, `CDN`, `ApiGateway`, `ConnectionGateway`, `RateLimiter`, `DnsServer`, `MediaForwarder`, `ShardRouter` | |
| `@patterns/storage.sdl` | `KVStore`, `RelationalDB`, `ObjectStore`, `StorageNode`, `SearchIndex`, `GeoIndex`, `VectorIndex`, `TimeSeriesStore`, `OlapStore`, `SortedSet`, `PrefixIndex`, `GraphIndex` | |
| `@patterns/coordination.sdl` | `IdAllocator`, `Membership`, `WorkflowEngine`, `Coordinator` | |

With the stdlib's `Cache` and `Queue`, these cover all 123 leetcoach problems.

A few patterns approximate what they can't model yet:
- `Sandbox` uses a warm-hit share until #28 gives it a pool level.
- The patterns use fixed delays, so every replica takes the same time, and a quorum differs from waiting for all only when a replica fails. A problem can give a replica a range (#201), and `WaitAll` then takes the slowest of the n draws (#203).
- `SearchIndex` runs a query on every shard by holding its slot for `Shards` times the per-shard latency, which keeps utilization exact without a loop.
- `Fanout` has no cap param. A problem caps it by giving a `Size` dist whose largest case is the cap, since a `let` can't be reassigned and a comparison of a sampled count splits 50/50 in flow analysis.
- `RelayTree` takes `ReceiversPerRegion` as well as `Children` and `Depth`, since SDL has no power operator to work it out.
- `RateLimiter` is a pool of `LimitPerWindow` slots held for `Window`. Past the limit the pool is overloaded and every check fails, so it shows "over the limit" rather than the share an ideal limiter would admit.

Flow analysis splits an `if` by its condition's chance when it knows it: a sampled `dist`'s weights, a call's success rate, or a param. Any other condition, such as a comparison of a call's result, splits 50/50, and a `return` under it doesn't reduce the rate after it (#150).

`lib/patterns/patterns_test.go` checks each pattern's latency under light load and the rate its pool or queue receives.
