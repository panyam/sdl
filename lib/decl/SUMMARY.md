# SDL Declarations Package Summary (`decl`)

**Purpose:**

This package defines the core data structures for representing the System Design Language (SDL) Abstract Syntax Tree (AST). It provides the building blocks for all language constructs, including type definitions, expressions, statements, and top-level declarations like components and systems. Runtime values, types and `Env` live in `lib/value` (#114); `decl` imports them.

**Key Concepts & Components:**

*   **AST Node Hierarchy:**
    *   A comprehensive set of Go structs representing every element of the SDL grammar (e.g., `FileDecl`, `ComponentDecl`, `SystemDecl`, `MethodDecl`, `InstanceDecl`, `LetStmt`, `CallExpr`, `LiteralExpr`, `IdentifierExpr`, `BinaryExpr`, `IfStmt`, `ForStmt`, `DistributeExpr`, `SampleExpr`, `ImportDecl`, `EnumDecl`, etc.).
    *   Most AST nodes embed `NodeInfo` (or a similar structure) to track their source code position (line, column, byte offset) for error reporting and analysis.
    *   Nodes often have methods for resolving internal references (e.g., `FileDecl.Resolve()`, `FileDecl.GetSystem()`, `ComponentDecl.GetMethod()`) and for type inference support (e.g., `SetInferredType()`, `InferredType()`).

*   **Type System (`TypeDecl`, named types):**
    *   `TypeDecl`: Represents a type annotation as it appears in the source code (e.g., "Int", "MyComponent", "List[String]"). It can include arguments for generic-like types.
    *   The resolved `Type` lives in `lib/value`. `decl` keeps the constructors that build a `value.Type` around a declaration: `EnumType`, `ComponentType`, `MethodType`, `AggregatorType` and `RefType`. Their declarations implement `value.NamedTypeInfo`, so `value` prints and compares them without importing `decl`.

*   **Interfaces & Utilities:**
    *   `Node` interface (likely): Common interface for all AST nodes, providing methods like `Pos()`, `End()`, `String()`, `PrettyPrint()`.
    *   Helper functions for AST manipulation and inspection.

**Role in the Project:**

*   **Parser (`parser` package):** The parser's primary output is an AST composed of nodes defined in this `decl` package.
*   **Loader (`loader` package):** The loader traverses and validates the AST. Type inference (in `loader/infer.go` and `loader/typescope.go`) annotates AST nodes with `value.Type` information. The loader also uses `value.Env[Node]` to build type scopes.
*   **Runtime (`runtime` package):** The runtime evaluator (e.g., `SimpleEval`) interprets the AST nodes. It uses `lib/value` for computations and `value.Env[Value]` for runtime variable states.
*   **Commands (`cmd/sdl/commands`):** CLI commands interact with these AST structures to perform validation, listing, description, and diagramming.

**Current Status:**

*   The `decl` package appears to be well-established and provides a comprehensive representation of the SDL.
*   The type system is sophisticated enough to support features like generics (via `TypeDecl` arguments) and reference types.

**Key Dependencies:**

*   Relied upon by `parser`, `loader`, `runtime`, and `cmd/sdl`.
*   Has minimal external dependencies itself, focusing on core language structure.

**Future Considerations:**

*   Further refinement of the visitor pattern for AST traversal if not already comprehensive.
*   Serialization/deserialization of ASTs (e.g., for caching parsed files or for language server protocols) might be a future need.
