# Stackfile

> Tracks which stack components this project uses and at what version.
> Updated automatically by `/stack-update` or manually.

## Stack Components

| Component | Module | Version | Updated |
|-----------|--------|---------|---------|
| goapplib | github.com/panyam/goapplib | v0.7.51 | 2026-12-02 |
| templar | github.com/panyam/templar | v0.1.4 | 2026-12-02 |
| goutils | github.com/panyam/goutils | v0.1.16 | 2026-12-02 |
| servicekit | github.com/panyam/servicekit | v0.0.11 | 2026-12-02 |
| tsappkit | npm @panyam/tsappkit | 0.7.51 | 2026-12-02 |
| protoc-gen-go-wasmjs | github.com/panyam/protoc-gen-go-wasmjs | v0.0.33 | 2026-03-21 |

## Project Conventions

- **grpc**: connectrpc
- **replace-pattern**: none
- **frontend**: vanilla
- **proto-build**: buf
- **wasm**: yes
- **template-vendoring**: templar (web/templates/templar.yaml pinned to the goapplib tag in go.mod, @goapplib/ prefix)
- **tsappkit**: from npm; keep its version in step with goapplib
