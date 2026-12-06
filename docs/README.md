# SDL Documentation

Welcome to the SDL (System Design Language) documentation. This guide will help you understand and effectively use SDL for modeling distributed systems.

## 📚 Documentation Structure

### Getting Started
1. **[SDL Language Reference](SDL_LANGUAGE_REFERENCE.md)** - Complete syntax and language features
2. **[Component Library](COMPONENT_LIBRARY.md)** - All built-in components with examples
3. **[Core Concepts](SDL_CORE_CONCEPTS.md)** - Fundamental ideas and design philosophy
4. **[Patterns](PATTERNS.md)** - The `@patterns/` components the problem library needs, and what blocks each one

### Understanding SDL
5. **[SDL vs Programming Languages](SDL_VS_PROGRAMMING.md)** - Key differences from traditional programming
6. **[Queueing Theory Guide](SDL_QUEUEING_THEORY.md)** - Mathematical foundations of SDL
7. **[System Design Guide](SDL_SYSTEM_DESIGN_GUIDE.md)** - Using SDL for architecture and interviews

### Using SDL Tools
8. **[Web Dashboard Guide](WEB_DASHBOARD_GUIDE.md)** - Using the interactive dashboard
9. **[Embedding](EMBED.md)** - Live simulations inside a static page, with the `<sdl>` element

## 🎯 Learning Path

### For Beginners
1. Start with [Core Concepts](SDL_CORE_CONCEPTS.md) to understand SDL's philosophy
2. Read [SDL vs Programming](SDL_VS_PROGRAMMING.md) to avoid common misconceptions
3. Work through the [Language Reference](SDL_LANGUAGE_REFERENCE.md) with examples
4. Try the [Web Dashboard Guide](WEB_DASHBOARD_GUIDE.md)

### For System Designers
1. Jump to the [System Design Guide](SDL_SYSTEM_DESIGN_GUIDE.md)
2. Review the [Component Library](COMPONENT_LIBRARY.md) for modeling patterns
3. Understand [Queueing Theory](SDL_QUEUEING_THEORY.md) for capacity planning
4. Use the [Web Dashboard](WEB_DASHBOARD_GUIDE.md) for visualization

### For Performance Engineers
1. Deep dive into [Queueing Theory](SDL_QUEUEING_THEORY.md)
2. Read the `generator(...)` and `metric(...)` declarations in [the Uber examples](../examples/uber/)
3. Drive traffic and read metrics from the CLI with `sdl gen` and `sdl metrics` (see [cmd/sdl/SUMMARY.md](../cmd/sdl/SUMMARY.md))

## 🔑 Key Concepts

### What SDL IS:
- A **modeling language** for distributed systems
- A **simulation framework** for performance analysis
- A **capacity planning tool** based on queueing theory
- A **validation system** for architectural decisions

### What SDL IS NOT:
- Not a programming language
- Not a configuration tool
- Not a monitoring system
- Not an implementation framework

### Core Principles:
1. **Model behavior, not implementation**
2. **Embrace uncertainty with probabilistic modeling**
3. **Use virtual time for fast simulations**
4. **Focus on interactions between components**

## 💡 Quick Examples

### Simple Service Model
```sdl
component WebService {
    uses db Database
    uses cache = Cache(HitRate = 0.8)
    
    method HandleRequest() Bool {
        // Check cache first
        if self.cache.Get() {
            return true
        }
        
        // Cache miss - query database
        return self.db.Query()
    }
}
```

### System with Load Balancing
```sdl
component ScalableAPIArch {
    uses lb = LoadBalancer()
    uses api1 = APIServer(db = database)
    uses api2 = APIServer(db = database)
    uses api3 = APIServer(db = database)
    uses database = Database(ConnectionPoolSize = 100)
}

system ScalableAPI(arch ScalableAPIArch) {
}
```

### Performance Testing
```bash
# Load the system
sdl load system.sdl

# Pick the system, which also registers its generators and metrics
sdl use ScalableAPI

# Start traffic generation
sdl gen add normal arch.lb.HandleRequest 100  # 100 RPS
sdl gen start

# Measure performance
sdl metrics add latency arch.lb HandleRequest --type latency --aggregation p95
sdl metrics add requests arch.lb HandleRequest --type count --aggregation sum

# View results
sdl metrics list
sdl metrics query latency
```

## 🛠️ Common Use Cases

1. **Capacity Planning** - Determine how many servers you need
2. **Bottleneck Analysis** - Find system limits before building
3. **Architecture Validation** - Compare design alternatives
4. **Performance Prediction** - Estimate latencies under load
5. **Failure Analysis** - Understand cascading failures
6. **Cost Optimization** - Right-size infrastructure

## 📖 Example Systems

The SDL repository includes several complete examples:

- **Uber** - Ride-sharing platform evolution (MVP → Modern)
- **Netflix** - Video streaming with CDN
- **Twitter** - Social media timeline generation
- **Bitly** - URL shortener with caching
- **Contacts** - Simple microservice example

Find these in the `examples/` directory.

## 🚀 Next Steps

1. **Install SDL** - Follow the [README](../README.md) installation guide
2. **Try the Examples** - Run the demo systems in `examples/`
3. **Build Your Own** - Model a system you're familiar with
4. **Join the Community** - Share your models and learn from others

## 📝 Contributing

See our [Contributing Guide](../CONTRIBUTING.md) for:
- Documentation improvements
- New component implementations
- Example systems
- Bug fixes and features

Remember: SDL is about understanding systems, not building them. Focus on modeling what matters for performance and capacity.