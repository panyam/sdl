
# Default target
.PHONY: all test
# Build order: parser → WASM (into dist/wasm/) → dash (discovers WASM, updates hashes) → binary → run
all: parserbin wasmbin dash binary run

# Version information
VERSION := $(shell cat VERSION)
GIT_COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_DATE := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS := -X 'github.com/panyam/sdl/cmd/sdl/commands.Version=$(VERSION)' \
           -X 'github.com/panyam/sdl/cmd/sdl/commands.GitCommit=$(GIT_COMMIT)' \
           -X 'github.com/panyam/sdl/cmd/sdl/commands.BuildDate=$(BUILD_DATE)'

run:
	 go run cmd/sdl/main.go serve

# End-to-end check of the simulation loop (#58)
.PHONY: exercise
exercise:
	./scripts/exercise.sh

# Profile the engine benchmarks, native and wasm, into dist/profile/ (#112)
.PHONY: profile
profile:
	./scripts/profile.sh

# Compare the engine benchmarks against BASE (default origin/main) with benchstat (#112)
.PHONY: benchcmp
benchcmp:
	./scripts/benchcmp.sh

# Engine boundary mission exercise (#113): goldens, import checks, wasm size, exercise
.PHONY: enginecheck
enginecheck:
	./scripts/enginecheck.sh

# Load the dashboard pages in Playwright and fail on console errors (#82).
# Needs `make wasmbin dash` first.
.PHONY: dashcheck
dashcheck:
	./scripts/dashcheck.sh

# Run every demo recipe non-interactively against a fresh server (#62)
.PHONY: recipes
recipes:
	./scripts/check-recipes.sh

# CI (#56): GitHub's jobs call these, and so does a local run. See scripts/ci.sh.
.PHONY: ci ci-go ci-dash hooks
ci:
	./scripts/ci.sh all
ci-go:
	./scripts/ci.sh go
ci-dash:
	./scripts/ci.sh dash

# Install local-ci's pre-push hook into this clone
hooks:
	scripts/local-ci install-hook

# Build targets
binary: install

# Install the sdl CLI into GOBIN (or GOPATH/bin when GOBIN is unset)
install:
	go install -ldflags "$(LDFLAGS)" ./cmd/sdl

parserbin:
	cd lib/parser && make

wasmbin:
	cd cmd/wasm && make

# Installation targets
.PHONY: deps check-deps install-tools install setup

# Check prerequisites
check-deps:
	@echo "Checking prerequisites..."
	@command -v go >/dev/null 2>&1 || { echo "Error: Go is not installed. Visit https://golang.org/dl/"; exit 1; }
	@go version | grep -q "go1\.2[4-9]" || go version | grep -q "go1\.[3-9]" || { echo "Error: Go 1.24+ required"; exit 1; }
	@command -v node >/dev/null 2>&1 || { echo "Error: Node.js is not installed. Visit https://nodejs.org/"; exit 1; }
	@node --version | grep -q "v1[8-9]\|v[2-9]" || { echo "Error: Node.js 18+ required"; exit 1; }
	@command -v npm >/dev/null 2>&1 || { echo "Error: npm is not installed"; exit 1; }
	@command -v git >/dev/null 2>&1 || { echo "Error: git is not installed"; exit 1; }
	@command -v make >/dev/null 2>&1 || { echo "Error: make is not installed"; exit 1; }
	@echo "✓ All prerequisites found"

# Install required Go tools
install-tools:
	@echo "Installing required Go tools..."
	go install golang.org/x/tools/cmd/goyacc@latest
	go install github.com/bufbuild/buf/cmd/buf@latest
	@echo "✓ Go tools installed"

# Install Node dependencies
install-npm:
	@echo "Installing Node.js dependencies..."
	cd web && npm install
	@echo "✓ Node.js dependencies installed"

# Install everything needed for development
deps: check-deps install-tools install-npm
	@echo "✓ All dependencies installed successfully!"

# First-time setup: deps, full build, then start the server
setup: deps all
	@echo "✓ SDL set up successfully!"
	@echo "Run 'sdl --help' to get started"

# Display version
.PHONY: version
version:
	@echo "SDL version: $(VERSION)"
	@echo "Git commit: $(GIT_COMMIT)"
	@echo "Build will use: $(LDFLAGS)"

# Release management
.PHONY: release release-patch release-minor release-major

# Helper function to bump version
define bump_version
	$(eval CURRENT_VERSION := $(shell cat VERSION))
	$(eval VERSION_PARTS := $(subst ., ,$(CURRENT_VERSION)))
	$(eval MAJOR := $(word 1,$(VERSION_PARTS)))
	$(eval MINOR := $(word 2,$(VERSION_PARTS)))
	$(eval PATCH := $(word 3,$(VERSION_PARTS)))
endef

release-patch:
	$(call bump_version)
	$(eval NEW_PATCH := $(shell echo $$(($(PATCH) + 1))))
	$(eval NEW_VERSION := $(MAJOR).$(MINOR).$(NEW_PATCH))
	@$(MAKE) release VERSION=$(NEW_VERSION)

release-minor:
	$(call bump_version)
	$(eval NEW_MINOR := $(shell echo $$(($(MINOR) + 1))))
	$(eval NEW_VERSION := $(MAJOR).$(NEW_MINOR).0)
	@$(MAKE) release VERSION=$(NEW_VERSION)

release-major:
	$(call bump_version)
	$(eval NEW_MAJOR := $(shell echo $$(($(MAJOR) + 1))))
	$(eval NEW_VERSION := $(NEW_MAJOR).0.0)
	@$(MAKE) release VERSION=$(NEW_VERSION)

release:
	@if [ -z "$(VERSION)" ]; then \
		echo "Error: VERSION not specified"; \
		echo "Usage: make release VERSION=1.0.0"; \
		echo "   or: make release-patch|release-minor|release-major"; \
		exit 1; \
	fi
	@echo "Preparing release for SDL v$(VERSION)"
	@echo "$(VERSION)" > VERSION
	@echo "✓ Updated VERSION file"
	@if [ -f CHANGELOG.md ]; then \
		DATE=$$(date +"%Y-%m-%d"); \
		echo "## Version $(VERSION) - $$DATE\n" > CHANGELOG.tmp; \
		cat CHANGELOG.md >> CHANGELOG.tmp; \
		mv CHANGELOG.tmp CHANGELOG.md; \
		echo "✓ Updated CHANGELOG.md"; \
	fi
	@git add VERSION CHANGELOG.md
	@git commit -m "Release v$(VERSION)" || true
	@git tag -a "v$(VERSION)" -m "Release version $(VERSION)"
	@echo "✓ Created git tag v$(VERSION)"
	@echo ""
	@echo "Release preparation complete!"
	@echo ""
	@echo "Next steps:"
	@echo "1. Push changes: git push origin main"
	@echo "2. Push tag: git push origin v$(VERSION)"
	@echo "3. Build release: make clean && make"

cleanall: clean
	cd protos && make cleanall

reload: buf

dash:
	cd web && pnpm i && pnpm build

test:
	go test ./...

cover:
	go test -count=1 -coverprofile=coverage.out ./lib/... ./services/ || true
	@go tool cover -func=coverage.out | tail -1
	@echo "Full report: go tool cover -html=coverage.out"

webtest:
	cd web && npx vitest run

testall: test webtest

bench:
	cd core && go test -bench=Benchmark -benchmem

watch:
	while true; do clear	; make run ; fswatch  -o ../ | echo "Files changed, re-testing..."; sleep 1 ; done

testall: test bench

# Clean build artifacts
.PHONY: clean
clean:
	@echo "Cleaning build artifacts..."
	rm -f ${GOBIN}/sdl
	rm -rf web/dist
	rm -rf web/node_modules
	rm -rf node_modules
	cd parser && make clean || true
	@echo "✓ Clean complete"

# Deep clean (including dependencies)
.PHONY: distclean
distclean: clean
	@echo "Removing all downloaded dependencies..."
	go clean -modcache
	@echo "✓ Deep clean complete"

buf:
	cd protos && make buf

setupdev:
	cd protos && make setupdev

setupprod:
	cd protos && make setupprod

# Recreate symlinks to local newstack packages
resymlink:
	mkdir -p locallinks
	rm -Rf locallinks/*
	cd locallinks && ln -s ~/newstack

# =============================================================================
# Security audit
# =============================================================================

# Full security audit: dependency vulns + code patterns + secrets
audit:
	@echo "=== govulncheck ==="
	govulncheck ./...
	@echo ""
	@echo "=== gosec ==="
	gosec -quiet -severity=medium ./... || true
	@echo ""
	@echo "=== gitleaks ==="
	gitleaks detect --source . -v 2>/dev/null || echo "gitleaks not installed (go install github.com/gitleaks/gitleaks/v8@latest)"
	@echo ""
	@echo "=== Audit complete ==="

.PHONY: audit

# devci runs this after a green run on main, in a worktree detached at that commit. It tags
# the next patch version without a GitHub release; `dagbump publish` makes the release later.
# The flags are in dagbump's README, "Staged releases".
tag-next:
	go run github.com/panyam/devloop/cmd/dagbump@v0.8.4 release --next-patch --no-github-release --allow-lagging --branch $(LOCAL_CI_BRANCH)
