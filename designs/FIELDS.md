# Owned and reference fields

Design for #130. #187 implements Phase 1, and #188 adds interfaces. Phase 2 (moves) has leanings only. The examples under Problem use the syntax from before #187.

## Problem

`uses` covers two kinds of field, and two characters tell them apart.

- `uses disk Disk()` constructs a child. The component owns it.
- `uses otel Otel` takes an instance from whoever creates the component. It's a reference.

A parent can replace a field its child constructs, and nothing reports it. `Server` builds its own `DB`, `Arch` swaps in a shared one, and the file validates:

```
component Server { uses db DB() }
component Arch {
    uses server Server(db = database)
    uses database DB()
}
```

Before this PR a parent could also wire a component of the wrong type into a reference field. Calls on the field still ran the declared type's methods. In this example `Get` returned 1, though the wired `MyDisk` returns 2:

```
component Disk   { method Read() Int { return 1 } }
component MyDisk { method Read() Int { return 2 } }
component Store  { uses d Disk  method Get() Int { return self.d.Read() } }
component Arch   { uses disk MyDisk()  uses store Store(d = disk) }
```

Lowering resolves `self.d.Read()` to `Disk.Read` from the field's declared type, and stores it in `ir.Call.Method`. The runtime never looks at the wired instance's type. This PR makes the wiring a compile error: `dependency 'store': 'd' is Component(Disk), but the override gives Component(MyDisk)`.

## Decisions

### Syntax: `=` marks construction (D1)

```
component Cache {
    param Capacity Int = 1000          // value
    uses disk = Disk(Profile = "SSD")  // owned: Cache constructs it
    uses otel OtelEndpoint             // reference: a parent wires it
}
```

- `uses x = Foo(...)` constructs an instance, and the component owns it.
- `uses x Foo` declares a reference. Whoever creates the component wires it, as `Cache(otel = collector)`.
- A parent can't wire an owned field. `Server(db = database)` above becomes a compile error, because `Server` owns `db`. To make `db` shareable, `Server` declares it as a reference.
- `param` keeps values: Int, Float, Duration, String, enums and distributions. Values are copied.

We rejected one `param` keyword with `&Foo` for references. Ownership here means one thing: who configures the instance, and who may hand it off later. A mark on the field says that, and a type distinction doesn't add anything. `=` also changes fewer lines (see Migration).

### Nested overrides stay out (D2)

`DB(pool.Size = 10)` stays a syntax error. A component exposes the knobs a parent may turn as its own params, and #149 lets a default or a constructor argument read them:

```
component DB {
    param PoolSize Int = 3
    uses pool = ResourcePool(Size = self.PoolSize)
}
component Arch { uses database = DB(PoolSize = 10) }
```

This also settles the question of a path through a reference. A parent can't reach through `Server`'s reference to change a pool that every other user of `database` shares.

### Interfaces type reference fields (D3)

Built in #188, except `&`, which waits on #192.

```
interface Disk { method Read() Bool  method Write() Bool }
interface Log  { method Append() Bool }

component Store {
    uses d Disk         // any component with Read and Write
    uses w Disk & Log   // must satisfy both
}
```

- Satisfaction is structural. A component satisfies an interface when it has each of the interface's methods with the same signature. An `implements` clause isn't needed.
- A native component also serves as the interface for its own methods. `uses d NativeDisk` accepts any component with `NativeDisk`'s methods. The stdlib doesn't need `interface` plus `native component` pairs.
- The check runs where a parent wires the field, and it reports the span of `d = disk`. A field typed by a plain SDL component still takes only that component, so a misspelled type can't match an unrelated component by its methods.
- An owned field names a concrete component, since it constructs one. An interface applies to reference fields only.
- Interfaces declare methods, not params. A parent configures what it owns, and it owns concrete components.
- A call through an interface-typed or native-typed field dispatches on the wired instance. Lowering sets `ir.Call.Dispatch`, and the runtime resolves the method by name on the instance's component. The flow solver and the neighbor walk already follow the wired instance (`receiverFields` in `lib/runtime/component.go`). Path traversal follows declared types, so its trace stops at the interface's method (#193).

### Copying a component (Q5)

`uses d = otherDisk` is a compile error. Only a constructor call constructs, so a component is never copied. Cloning, if we ever want it, gets its own syntax.

### Defaults that read fields (Q1)

Settled in #149. A parent's arguments apply first, then defaults and constructed `uses` in declaration order.

## Phase 2: moves

Today a system's topology is fixed once it loads. Moving an instance needs dynamic topology in the engine first. These are leanings, to be decided with that work.

- **Borrowers after a move (Q3).** A reference keeps pointing at the same instance. A disk moved from `cacheA` to `cacheB` is still the disk `monitor` reads.
- **Names after a move (Q4).** Instances get stable ids, and a path such as `arch.cacheA.disk` is one way to find an id. A metric keeps following the instance it started on. `FindComponent` and the metric tracer both assume paths are fixed, so they change too.
- **Lifetime (Q6).** Reachability decides how long an instance lives. Decommissioning `cacheA` leaves `disk1` alive while `monitor` still reaches it. Ownership only decides who configures an instance and who may move it.
- **Failure.** "The box loses power, so its disks go down" describes a failure domain. It gets its own declaration, separate from both lifetime and ownership.

## Migration

The repo has 48 `.sdl` files, with 244 `uses` lines and 212 `param` lines. leetcoach has no `.sdl` files yet.

- 191 `uses x Foo(...)` lines become `uses x = Foo(...)`. A script does this.
- 35 `uses x Foo` lines stay as they are.
- `param` lines don't change.
- No file in the repo wires a field its child constructs, so the new error breaks nothing. A throwaway scan over every tracked `.sdl` file found none, and it flagged the `Server`/`Arch` example above.
- The old form became a syntax error right away, with no deprecation release, since SDL has no outside users yet.
- The proto field `FlowState.manual_overrides` (`protos/sdl/v1/models/models.proto`) is never set. It goes when this work regenerates the protos.
