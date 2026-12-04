# SDL (System Design Language)

A specialized language and toolchain for modeling, simulating, and analyzing the performance characteristics of distributed systems.

## What is SDL?

SDL enables rapid analysis of system designs through:
- **Performance modeling** with latency and availability distributions
- **Capacity analysis** using queuing theory (M/M/c models)
- **Bottleneck identification** under different loads
- **SLO evaluation** and performance exploration
- **Interactive analysis** with parameter modification
- **Real-time visualization** with web dashboard
- **Connect API** that the CLI and scripts use to drive a running simulation
- **Diagram generation** from system definitions

## 🚀 Quick Start

### Prerequisites

Before installing SDL, ensure you have the following installed:

- **Go 1.24 or later** - [Download](https://golang.org/dl/)
- **Node.js 18 or later** - [Download](https://nodejs.org/)
- **npm** (comes with Node.js)
- **git** - [Download](https://git-scm.com/)
- **make** - Usually pre-installed on Unix systems

### Installation

```bash
# Clone the repository
git clone <repository-url>
cd sdl

# Install all dependencies, build everything and start the server
make setup

# Or install only the sdl CLI into GOBIN
make install

# This will:
# 1. Check all prerequisites
# 2. Install required Go tools (goyacc, buf)
# 3. Install Node.js dependencies
# 4. Build the SDL binary

# Verify installation
sdl version
```

#### Manual Installation Steps

If you prefer to install components separately:

```bash
# Check prerequisites
make check-deps

# Install Go tools only
make install-tools

# Install Node dependencies only
make install-npm

# Build SDL binary
make binary

# Run tests
make test
```

#### Troubleshooting

If you encounter issues:

1. **"Go is not installed"** - Install Go 1.24+ from https://golang.org/dl/
2. **"goyacc: command not found"** - Run `make install-tools` or `go install golang.org/x/tools/cmd/goyacc@latest`
3. **"$HOME/go/bin is not in PATH"** - Add to your shell profile: `export PATH="$HOME/go/bin:$PATH"`
4. **Build errors** - Run `make clean` then `make setup` again

### Your First SDL Model

Create a simple disk model (`mydisk.sdl`):

```sdl
import delay from "@stdlib/common.sdl"

// Define a disk component with realistic performance characteristics
component SimpleDisk {
    param ReadLatency = dist {
        90 => 5ms,    // 90% of reads: 5ms
         9 => 20ms,   // 9% of reads: 20ms  
         1 => 100ms   // 1% of reads: 100ms (outliers)
    }
    
    method Read() Bool {
        delay(sample self.ReadLatency)
        return sample dist {
            999 => true,   // 99.9% success rate
              1 => false   // 0.1% failure rate
        }
    }
}

component MySystemArch {
    uses disk = SimpleDisk()
}

system MySystem(arch MySystemArch) {
    generator("reads", arch.disk.Read, rate(50))
    metric("read_latency", arch.disk.Read, "latency", "p95", 5s)
}
```

### Run Performance Analysis

```bash
# Validate your model
sdl validate mydisk.sdl

# Run 1000 simulations and analyze latency
sdl run -f mydisk.sdl MySystem arch.disk Read --runs 1000 -o results.json

# Generate latency distribution plot
sdl plot --from results.json --y-axis latency -o latency.svg

# Create system architecture diagram
sdl diagram static MySystem -f mydisk.sdl --format svg -o architecture.svg
```

## 🏗️ Core Concepts

### Components and Systems

```sdl
// Define reusable components
component Database {
    param ConnectionPoolSize = 10
    param QueryLatency = 15ms
    
    uses cache Cache
    uses disk SimpleDisk
    
    method Query() Bool {
        // Try cache first
        let hit = self.cache.Read()
        if hit {
            return true
        }
        
        // Fall back to disk
        return self.disk.Read()
    }
}

// Compose into systems
component WebServiceArch {
    uses db = Database()
    uses loadBalancer = LoadBalancer()
}

system WebService(arch WebServiceArch) {
}
```

### Probabilistic Modeling

```sdl
// Use distributions to model real-world variability
param ResponseTime = dist {
    50 => 10ms,     // Median case
    30 => 25ms,     // Slower responses
    15 => 50ms,     // Even slower
     4 => 200ms,    // Outliers
     1 => 1000ms    // Rare tail latencies
}

// Sample from distributions in your logic
method ProcessRequest() Bool {
    delay(sample self.ResponseTime)
    return true
}
```

### Capacity Modeling with ResourcePool

```sdl
import ResourcePool from "./common.sdl"

component DiskWithCapacity {
    // Model disk IOPS capacity
    uses pool = ResourcePool(Size = 100)  // 100 IOPS capacity
    
    param ServiceTime = 10ms  // Time per I/O operation
    
    method Read() Bool {
        // Acquire capacity (may queue if busy)
        let acquired = self.pool.Acquire()
        if not acquired {
            return false  // Overloaded - request dropped
        }
        
        // Perform the actual I/O
        delay(self.ServiceTime)
        return true
    }
}
```

## 📊 Interactive Analysis

### Web Dashboard (New!)

Experience SDL through our powerful web interface with real-time visualization:

```bash
# Start the interactive web dashboard
sdl serve
```

Navigate to `http://localhost:6060` for the **"Incredible Machine"** experience:

- **Dockable panels:** Editor, System Diagram, Console, Generators, Metrics and Flow Rates
- **Real-time Parameter Controls:** Sliders for instant system modification
- **Dynamic Metrics Visualization:** Charts for the `metric(...)` declarations in the system
- **Live Performance Feedback:** The simulation runs in a browser worker and streams updates to the page

### Driving a Simulation from the CLI

With `sdl serve` running, the CLI talks to it over Connect on the web port (`:6060` by default):

```bash
sdl load examples/uber/mvp.sdl
sdl use UberMVP
sdl gen start                    # generators declared in the system block
sdl gen update baseline 20       # change a rate
sdl metrics list
sdl utilization
sdl flows show                   # arrival rate at each component method
```

Recipes in `examples/*/*.recipe` are bash scripts that chain these commands for demos.

## 🔧 CLI Commands

### Core Workflow Commands

```bash
# Validate SDL syntax and semantics
sdl validate <file.sdl>

# Run simulations
sdl run -f <file.sdl> <SystemName> <instance> <method> [options]
  --runs <n>         # Number of simulation runs (default 1000)
  --workers <n>      # Concurrent workers (default 50)
  -o, --out <file>   # JSON results file (required)

# Generate plots from simulation results
sdl plot --from <results.json> [options]
  --y-axis latency|count|histogram
  -o, --output <file.svg>
  --title "Custom Title"

# Create system diagrams
sdl diagram static <SystemName> -f <file.sdl> [options]
sdl diagram dynamic --from <trace.json>
  --format dot|mermaid|excalidraw|svg
  -o, --output <file>

# Single execution trace on a running server (after sdl load and sdl use)
sdl trace <component.method>
```

### Analysis and Inspection

```bash
# List components and systems
sdl list <file.sdl>

# Describe component details
sdl describe <file.sdl> <ComponentName>
```

## 📈 Capacity Analysis Example

Analyze how system performance degrades under increasing load:

```sdl
// High-capacity web server
component WebServer {
    uses pool = ResourcePool(Size = 50)  // 50 concurrent requests
    param ProcessingTime = 100ms
    
    method HandleRequest() Bool {
        let acquired = self.pool.Acquire()
        if not acquired {
            return false  // Server overloaded
        }
        
        delay(self.ProcessingTime)
        return true
    }
}
```

Load testing recipe:
```
load webserver.sdl
use WebSystem

# Test increasing arrival rates
set server.pool.ArrivalRate 10
run load_10rps server.HandleRequest --count 1000

set server.pool.ArrivalRate 30  
run load_30rps server.HandleRequest --count 1000

set server.pool.ArrivalRate 60  # Above capacity!
run load_60rps server.HandleRequest --count 1000

# Compare latency distributions
plot load_10rps,load_30rps,load_60rps --type comparison
```

Expected results:
- **10 RPS**: ~100ms latency, 100% success
- **30 RPS**: ~120ms latency, 100% success  
- **60 RPS**: ~300ms+ latency, failures occur

## 🏗️ Architecture

SDL is built as a modular Go system:

- **`parser`**: Converts SDL text to Abstract Syntax Tree
- **`loader`**: Resolves imports and performs type checking
- **`runtime`**: Executes simulations and manages component instances
- **`components`**: Library of pre-built system components (disk, cache, etc.)
- **`services`**: Workspace service, presenter and simulation environment (`DevEnv`)
- **`web/server`**: Dashboard pages and the Connect routes for `sdl serve`
- **`viz`**: Plotting and diagram generation
- **`cmd/sdl`**: Command-line interface

## 📚 Examples

Explore the `examples/` directory for complete system models:

- **`examples/capacity.sdl`**: Capacity modeling with ResourcePool
- **`examples/bitly/`**: URL shortener service architecture
- **`examples/twitter/`**: Social media platform components
- **`examples/leetcode/`**: Algorithm and data structure performance

## 🌐 Web Dashboard

The dashboard lays out its panels with dockview: Editor, System Diagram, Console, Generators, Metrics and Flow Rates. Panels can be moved and closed, and the layout is saved in the browser.

The simulation runs in a Web Worker built from the same Go code as the server (WASM). The page talks to it over Connect and gets updates on the `WatchWorkspace` stream.

```bash
sdl serve
```

Visit `http://localhost:6060`. For details, see [docs/WEB_DASHBOARD_GUIDE.md](docs/WEB_DASHBOARD_GUIDE.md).

## 🛠️ Development

### Building from Source

```bash
# Install dependencies
go mod download

# Generate parser (requires goyacc)
make parserbin

# Build and install the CLI
make install

# Run tests
go test ./...

# Run specific package tests
go test ./lib/components -v
go test ./services -v

# Build the wasm worker and the web dashboard
make wasmbin dash
```

### Project Structure

See `SUMMARY.md` files in each package for detailed technical documentation:

- **[Project Overview](SUMMARY.md)** - High-level architecture and status
- **[Core Package](lib/core/SUMMARY.md)** - Probabilistic modeling primitives
- **[Components](lib/components/SUMMARY.md)** - System component library
- **[Runtime](lib/runtime/SUMMARY.md)** - Simulation execution engine
- **[Services](services/SUMMARY.md)** - Workspace service, presenter and DevEnv
- **[CLI](cmd/sdl/SUMMARY.md)** - The `sdl` command

## 🎯 Use Cases

### Performance Engineering
- Model latency distributions under different loads
- Identify bottlenecks before they hit production
- Compare architectural alternatives quantitatively

### Capacity Planning  
- Determine system limits using queuing theory
- Plan for traffic growth and resource scaling
- Optimize resource allocation across components

### SLO Validation
- Verify that designs meet latency and availability targets
- Test resilience under failure scenarios
- Generate evidence for capacity and performance claims

### Architecture Documentation
- Create executable specifications of system behavior
- Generate diagrams that stay synchronized with models
- Share performance assumptions across teams

## Technical Architecture

### Server API

`sdl serve` serves the workspace service over Connect on the web port (`:6060`), under `/sdl.v1.WorkspaceService/`. The CLI uses it. Connect also accepts gRPC-Web and JSON over HTTP/1.1, e.g. `curl -H 'Content-Type: application/json' -d '{}' localhost:6060/sdl.v1.WorkspaceService/ListWorkspaces`. `CANVAS_GATEWAY_SERVER_ADDRESS` moves it, for the server and the CLI alike.

### Web Server Architecture

`web/server/` holds the server side of `sdl serve`:

- **`webapp.go`**: Dashboard pages, plus the Connect routes `sdl serve` registers in `RPCRoutes`, rendered from Go templates in `web/templates/`, and the built bundle in `dist/`

### Frontend Architecture

TypeScript + Tailwind, built with Vite:

- **Dock**: dockview panels for the editor, diagram, console, generators, metrics and flow rates
- **Simulation worker**: The presenter runs in a WASM Web Worker and streams `WatchWorkspace` events to the page
- **Type-safe Communication**: TypeScript clients generated from the same protos as the Go services

## Roadmap

Planning lives in a few places:

- [ROADMAP.md](ROADMAP.md) has the phases.
- Work items live in GitHub issues. NEXTSTEPS.md points at the active ones.

## 📄 License

[License information to be added]

## 🛠️ Development

### Hot Reload with Air

For development with automatic rebuilds:

```bash
# Install air (if not already installed)
go install github.com/cosmtrek/air@latest

# Run with hot reload
air

# Air will:
# - Watch for file changes
# - Rebuild automatically
# - Restart the server
# - Log output to /tmp/sdlserver.log
```

Note: The `.air.toml` configuration file is set up to work with the default installation. If you need custom paths, copy `.air.toml.template` to `.air.toml` and modify as needed.

### Running Tests

```bash
# Run all tests
make test

# Run specific package tests
go test -v ./lib/runtime/...

# Run benchmarks
make bench

# Run end-to-end checks
make exercise     # serve, load the Uber MVP, drive traffic, check metrics
make recipes      # run every demo recipe against a fresh server
make dashcheck    # load the dashboard in Playwright (needs make wasmbin dash)
```

### Building Documentation

```bash
# Generate protobuf documentation
buf generate

# Build web dashboard
make dash
```

## 🤝 Contributing

We welcome contributions! Please see our [Contributing Guide](CONTRIBUTING.md) for:

- Code style guidelines
- Pull request process
- Testing requirements
- Development workflow

Quick contribution checklist:
1. Fork the repository
2. Create a feature branch
3. Make your changes with tests
4. Run `make test` to ensure tests pass
5. Submit a pull request

---

**SDL**: Making system performance modeling accessible, interactive, and actionable.
