# SDL Tools & Scripts

## livetest.sh

Reruns `go test ./...` whenever a file changes. Needs `fswatch`.

The end-to-end checks live in `scripts/` and run through `make`: `make exercise`, `make recipes` and `make dashcheck`.
