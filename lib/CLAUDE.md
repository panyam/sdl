# lib/ notes

Loaded when a session works in `lib/`. The root CLAUDE.md covers builds and repo-wide rules.

## Value Type System (lib/value)

- Type names are lowercase: `"bool"`, `"int"`, `"float"`, `"string"`, `"nil"`
- `Value.String()` format: `RV(type: value)` — e.g., `RV(int: 10)`
- List type string uses brackets: `List[int]`, `Outcomes[string]`
- `NilType` is a `SimpleType` (tag `TypeTagSimple`), not `TypeTagNil` — check with `r.Type == NilType`, not `r.Type.Tag == TypeTagNil`
- `Value.Deref()` returns `(r, error)` not `(nil, error)` for nil values — prevents nil pointer panics in callers
- `lib/value` must not import `lib/decl` (#113). AST pointers go behind `NamedTypeInfo` and `Code`, and the runtime asserts them back to decl types.

## Loader and @stdlib (lib/loader, lib/stdlib)

- `lib/stdlib` embeds the standard library. `loader.NewLoader` resolves `@stdlib/` from it before its resolver, so callers never mount it. `Loader.MountPrefix` overrides a prefix (#35).
- `lib/patterns` embeds the pattern library the same way, under `@patterns/` (#154). Patterns are self-contained, and `docs/PATTERNS.md` is the design; `lib/patterns/patterns_test.go` checks each one's latency and pool rate.
- `CompositeFS.findFS()` strips the mount prefix before calling the underlying FS (`@examples/x.sdl` → `x.sdl`). URL mounts (`://`, `.com/`) keep the full path.
- `Validate` puts every inference error in `FileStatus.Errors`, for the editor's markers (#110). Import errors sit at the import. Parse and inference errors are `decl.SourceError`, which prints `path:line:col: message` with the path relative to the working directory (#194).
- A `generator(...)` or `metric(...)` target must resolve to a method, from the system parameter through each `uses` (`checkSystemTarget`, #118).
- URL and `github.com/` imports read through a `loader.Fetcher`. The server passes `lib/loader/httpfetch`, and the worker passes `loader.FetchFunc(wasmhost.Fetch)`. `lib/loader` must not import `net/http` (enginecheck checks it, #127).

## IR and lowering (lib/ir, lib/loader/lower.go)

- Each file lowers to its own `ir.Module` after inference (`Loader.LowerModules`). Names in other files are symbolic `ir.Ref`s; `ir.Link` keeps what a system's targets reach and assigns program-wide ids (#115).
- Lowering never reads another module's AST, only its `ir.Interface`, so a body change can't change a dependent module (`TestLowerBodyChangeKeepsDependents`).
- Snapshots: `go test ./lib/loader -run Lower -update` rewrites `testdata/ir/`.
- `LoadFile` reads every file again on each call, and keeps a file's `FileStatus` while its source hash and its imports' statuses are unchanged. A changed file gets a new status, and so does everything that imports it. `LowerModules` reuses a module whose `Hash` (source hash plus reached interface hashes) is unchanged, and `FileSource` returns the same program when no module changed (#135, `cache_test.go`). `Runtime.Refresh` asks again for every other loaded file, so an importer relinks after a file it imports is saved. `DevEnv.LoadFile` drops an importer that no longer loads, stops its active system and logs a `warning` to the page (#181).
- The AST is read-only after parsing (#131). What the loader learns lives in each `FileStatus.Facts`: types, `uses` targets, resolved imports and system specs. A lookup there falls back to the other loaded files' tables. `TestValidateLeavesTheASTAlone` checks it. `lib/decl` holds only the parse tree and imports only `lib/core` (enginecheck's "decl imports"): a literal keeps its kind and text, `loader.LiteralValue` builds its value, and the types inference uses (`EnumType`, `ComponentType`, ...) live in `lib/loader/typeinfo.go`. Enums, top-level functions, components and aggregators record their file (`ParentFileDecl`), which `declRef` uses for a declaration the file doesn't import by name.

## Runtime (lib/runtime)

- The runtime imports no loader, parser or proto models (enginecheck check 2). `loader.FileSource()` gives it a file's linked `*ir.Program`, and `services/conversions.go` converts its `GeneratorConfig`, `MetricConfig` and path traces to protos (#116).
- `SimpleEval.Exec` runs ir nodes; `CallPath(env, "arch.app", "Shorten", ...)` calls a target. A call gets a frame with one slot per local, and fields live in each instance's slot array; name-based `Get`/`Set` map onto it for the dashboard and the flow solver (#117). A `go` body captures a copy of its frame, so a later `let` of the same name isn't seen (`capture_test.go`). The runtime never sees the AST: enginecheck bans `lib/decl` from it (#116).
- The flow solver and the path traversal count a call anywhere in an expression, and the flow gives the right side of `&&` or `||` only the rate past the left (#231). Calls in a `for` condition, a `dist` case or a range bound aren't counted. `testdata/flows/shapes.sdl` and `testdata/golden/paths/` pin what each does with every shape. A port of an analysis records its goldens on `origin/main` first, in a separate worktree, so the port has something to match (#147).
- Goldens pin engine behavior (#113): `go test ./lib/runtime -run Golden -update` and `go test ./lib/loader -run CompileErrorPositions -update` rewrite them. A golden changes only with a reason in the PR body, in its own commit. `NewSimpleEvalWithSeed` gives reproducible runs. Goldens print floats in full and CI runs amd64: wrap a multiply-add in `float64()` so arm64 doesn't fuse it (#201), and keep `math.Exp`/`math.Log` draws out of traced examples, since amd64 runs them in assembly (#212).
- Benchmarks (`bench_test.go`) run the golden workloads through the goldens' helpers, so a port updates both (#112). `make profile` writes native and wasm numbers and CPU and allocation profiles to `dist/profile/`. An engine PR pastes the `make benchcmp` table (base `origin/main`, same machine).
- Natives declare their settable Go fields as params in `lib/stdlib/common.sdl`, with no defaults so the Go constructor's values apply. `TestNativeParamsMatchGoFields` fails when the two drift, so a new Go field needs a param (#136). An override must name a declared param or dependency, natives included; inference rejects anything else (#117). A dependency override must pass the declared component, unless the field's type is an interface or a native: then any component with its methods fits, and lowering marks calls on the field `Dispatch` so the runtime resolves them on the wired instance (`checkDependencyOverrides`, #188). A test fixture that redeclares a native drifts from common.sdl, so import it instead. A native method without arguments must return the same outcomes for the same params and arrival rates, because the runtime caches them per instance and only `ComponentInstance.Set` and `SetArrivalRate` clear it, for every native in the same `Runtime` (#214).
- A wait over a `gobatch` samples the whole batch in one draw from the body's outcome distribution (`summary.go`, `orderstat.go`, #221). A non-`Watcher` tracer, or `SimpleEval.WalkBatches`, runs every iteration and traces the first. The metric tracer is a `Watcher`: a batch draws unless it calls a watched method, and then traces every iteration. A body the summarizer can't follow runs every iteration. Every `Set` bumps `Runtime.generation`, which rebuilds both caches.
- `initialize` allocates a component's constructed `uses`, then applies each child's overrides before the child's own defaults and `uses` run, so `Size = self.Instances` sees the parent's value (#149). A default can use only params declared above it. `Set` on an SDL instance evaluates again every default and child override that reads the field (`refreshDerived`, #224).
- `self.X` types as a Ref in inference. Anything that checks an operand's type unwraps it with `derefType` (binary operators, defaults, override values, `dist` weights, return values).
- Systems take parameters, so component paths are dotted (`arch.database`). Anything that splits a `"comp.method"` key must split on the last dot (#69).
- `Generator.Enabled` means its loop is running. `Start()` is a no-op on an enabled generator, so declared generators are created stopped (#59, #68).
- The evaluator stops at its first error by panicking. Entry points a server reaches recover: `SimpleEval.Call`, and `FileInstance.NewSystem`, which returns the error. A generator whose call fails stops and reports once through `SimulationContext.GeneratorFailed` (#120). DevEnv holds its generators lock around every `Start`/`Stop`. Its flow state has no lock (#163).
- Flow solver: fixed-point iteration, 30 max iterations, 0.01 threshold, 0.3 damping. Loops and `go` bodies multiply by their expected count, and statements after a `return` see the rate that gets past it. An `if` splits by its condition's expectation (`flowexpect.go`): a local's tracked outcome, a Bool call's success rate, a `dist`'s weights or a param. Anything else splits 50/50 and doesn't count its returns, so a guard on an enum result doesn't cut the rate (#150). A call to a native `RateScaler` method, such as `Batcher.Wait`, scales the rate of the statements after it in its block (#151).
- Above 100 RPS a generator runs batched, which calls the system and ignores `GenFunc`. A test generator without a system stays at or below 100 (#125).
- Utilization: natives only know their type name, so `collectUtilization` sets each resource's path from the walk. A `ResourcePool` without `AvgHoldTime` defaults to 1ns and reads 0% (#69).
- `ResourcePool.Acquire` never returns a latency above `AcquireTimeout` (default 30s). Waits past it, and every acquire on an overloaded pool, fail at the timeout (#72).
- A metric window is stamped with the start time of its first call, not its completion (#80).
- Tests reach components inside system parameters with `sys.FindComponent("arch.X")`. `NewDisk("HDD")` / `NewDiskWithContention("HDD")` pick a profile (default SSD). `WrappedComponent.Init()` takes no args; use `SetProfile()` after.
