# lib/value

Runtime values and types, split out of `lib/decl` (#114) so the engine can run without the AST.

- `Value` holds a Go value (`Value.Value`), its `Type` and the simulated time (`Value.Time`) the operation took. `NewValue`, `IntValue`, `BoolValue` and the other helpers build them.
- `Type` has a `Tag` and an `Info`. Simple, tuple, list, outcomes, union and future types are defined here. Enum, component, method and ref types carry a `NamedTypeInfo`, which the front end fills with a declaration (`decl.EnumType` and so on).
- `RefValue`, `MethodValue`, `ThunkValue` and `FutureValue` are the engine's closures. `MethodValue.Method` and `ThunkValue.Stmt` are `Code`, an AST node today; #116 replaces them with `ir` nodes.
- `Env[T]` is a scoped symbol table. The loader uses `Env[Node]` for type scopes and the runtime uses `Env[Value]` for variables.

`lib/value` imports only `lib/core`. `go list -deps ./lib/value` must not list `lib/decl`.
