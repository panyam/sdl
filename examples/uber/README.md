# Uber Architecture Evolution Demos

This directory contains SDL models and demo scripts showing how Uber's architecture evolved from a simple MVP to a globally distributed system.

## Overview

The demos illustrate three stages of architectural evolution:

1. **MVP (2009)** - A monolithic application with basic functionality
2. **Intermediate (2012)** - Service-oriented architecture with caching and better scaling
3. **Modern (2018+)** - Event-driven microservices with ML, real-time analytics, and global distribution

## Files

### SDL Models
- `mvp.sdl` - The original monolithic architecture
- `intermediate.sdl` - Service-oriented architecture with Redis caching
- `modern.sdl` - Modern microservices with event bus and ML

### Demo Scripts
- `mvp.recipe` - Interactive demo of the MVP system under load
- `intermediate.recipe` - Shows improvements from adding caching and services
- `modern.recipe` - Demonstrates modern architecture handling extreme scale
- `evolution.recipe` - Master script to run all demos

## Running the Demos

### Prerequisites
1. Start the SDL server:
   ```bash
   sdl serve
   ```

2. Open the dashboard in your browser:
   ```
   http://localhost:6060/workspaces/uber
   ```

Run the recipes from the repo root. Each one pauses between steps when `START_PROMPTING=true`, and runs straight through otherwise.

### In the Browser

The dashboard runs each design in the browser, so it needs no recipe.

1. Open http://localhost:6060/workspaces/uber/view and pick **UberMVP** in the Design selector.
2. In the **Generators** tab, press **Start all**. The **Metrics** panel on the right draws a p90 latency chart per metric, about 235 ms for `request_latency` at the declared 5 req/s.
3. Set `baseline` to 20 and press Tab. `request_latency` rises to about 550 ms within a few seconds.
4. Set `baseline` to 50. The database pool saturates, and `request_latency` and `db_query` hold at 1000 ms, the pool's `AcquireTimeout`.
5. Press **Stop all**.

### Individual Demos

Run any demo directly:
```bash
./examples/uber/mvp.recipe
./examples/uber/intermediate.recipe
./examples/uber/modern.recipe
```

### Complete Evolution Demo

For the full journey:
```bash
./examples/uber/evolution.recipe
```

### Side-by-Side Comparison

To see all three architectures simultaneously:

One server holds one running system, so each stage needs its own server on its own ports.
The CLI reads the same variables, so each recipe talks to its own server.

1. In three terminal pairs, run:
   ```bash
   # MVP
   CANVAS_GATEWAY_SERVER_ADDRESS=:6061 CANVAS_GRPC_SERVER_ADDRESS=:7071 sdl serve
   CANVAS_GATEWAY_SERVER_ADDRESS=:6061 CANVAS_GRPC_SERVER_ADDRESS=:7071 ./examples/uber/mvp.recipe

   # Intermediate
   CANVAS_GATEWAY_SERVER_ADDRESS=:6062 CANVAS_GRPC_SERVER_ADDRESS=:7072 sdl serve
   CANVAS_GATEWAY_SERVER_ADDRESS=:6062 CANVAS_GRPC_SERVER_ADDRESS=:7072 ./examples/uber/intermediate.recipe

   # Modern
   CANVAS_GATEWAY_SERVER_ADDRESS=:6063 CANVAS_GRPC_SERVER_ADDRESS=:7073 sdl serve
   CANVAS_GATEWAY_SERVER_ADDRESS=:6063 CANVAS_GRPC_SERVER_ADDRESS=:7073 ./examples/uber/modern.recipe
   ```

2. Open three browser tabs:
   - http://localhost:6061/workspaces/uber
   - http://localhost:6062/workspaces/uber
   - http://localhost:6063/workspaces/uber

## Key Metrics Compared

| Architecture | Max Load | Latency | Cost/Month | Key Features |
|-------------|----------|---------|------------|--------------|
| MVP | 20 RPS | 350ms | $50 | Simple monolith, single DB |
| Intermediate | 300 RPS | 150ms | $205 | Services, Redis cache, async notifications |
| Modern | 5000+ RPS | 50ms | $15,300 | Microservices, ML, event-driven, global |

## Learning Points

### MVP Architecture
- **Strengths**: Simple, cheap, fast to build
- **Weaknesses**: No caching, synchronous operations, limited scale
- **Breaking point**: ~20 RPS due to database bottlenecks

### Intermediate Architecture
- **Improvements**: 
  - Redis caching (70-90% hit rates)
  - Service boundaries for isolation
  - Geo-indexing for efficient queries
  - Async notifications
- **Trade-offs**: More complexity, higher cost
- **Capacity**: 15x improvement over MVP

### Modern Architecture
- **Advanced Features**:
  - Event-driven with Kafka-like bus
  - ML-powered matching
  - Real-time analytics
  - Circuit breakers and rate limiting
  - Global distribution
- **Scale**: 250x the MVP capacity
- **Cost**: Significant investment but handles millions of rides

## Demo Tips

1. **Start with Context**: Explain this is based on public information about Uber's architecture evolution

2. **Interactive Elements**: 
   - Ask audience what they would optimize first
   - Show what happens when components fail
   - Discuss cost vs. scale trade-offs

3. **Key Moments**:
   - MVP breaking under morning rush
   - Cache importance in intermediate version
   - Circuit breakers in modern architecture

4. **Timing**:
   - MVP demo: ~10 minutes
   - Intermediate demo: ~10 minutes  
   - Modern demo: ~12 minutes
   - Full evolution: ~35 minutes

## Technical Details

### Components Used

**SDL Native Components**:
- `ResourcePool` - Connection pooling and capacity modeling
- `Database` - Data persistence with latency simulation
- `Cache` - Redis-like caching with hit rates
- `ExternalService` - Third-party APIs (Maps, SMS)
- `Queue` / `PriorityQueue` - Async message processing
- `CircuitBreaker` - Fault tolerance
- `RateLimiter` - Request throttling

**Custom Components** (defined in modern.sdl):
- `EventBus` - Kafka-like event streaming
- `GeoCache` - Specialized location caching
- `StreamProcessor` - Real-time analytics

### Evolution Patterns

1. **Caching Evolution**:
   - MVP: No caching
   - Intermediate: Basic Redis caching
   - Modern: Multi-layer with geo-caching

2. **Database Evolution**:
   - MVP: Single database, full table scans
   - Intermediate: Indexed queries, better pooling
   - Modern: Sharded, CQRS, time-series

3. **Service Communication**:
   - MVP: Direct method calls
   - Intermediate: Service boundaries
   - Modern: Event-driven + REST

4. **Resilience Evolution**:
   - MVP: Single point of failure
   - Intermediate: Some isolation
   - Modern: Circuit breakers, rate limiting, graceful degradation

## Extending the Demos

To add new scenarios:

1. Modify the SDL files to add new components or behaviors
2. Update the recipe files with new test scenarios
3. Add new metrics to track specific behaviors

Example additions:
- Fraud detection service
- Dynamic routing based on traffic
- Driver incentive calculations
- Multi-modal transportation (bikes, scooters)
