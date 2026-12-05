# SDL Component Library Reference

This document describes the built-in SDL components. These components model common distributed system patterns and can be composed to create complex system architectures.

An SDL file can use the components `lib/stdlib/common.sdl` declares, imported from `@stdlib/common.sdl`. That file is the reference for their params and methods, and `TestNativeParamsMatchGoFields` keeps it in step with the Go structs (#136). An override must name a param or dependency the component declares; anything else is a compile error (#117). Sections below marked **Not available from SDL** describe Go models that SDL can't create or import yet.

## Table of Contents

1. [Storage Components](#storage-components)
2. [Caching Components](#caching-components)
3. [Index Components](#index-components)
4. [Queue Components](#queue-components)
5. [Resource Management](#resource-management)
6. [Network Components](#network-components)
7. [Batch Processing](#batch-processing)
8. [Usage Patterns](#usage-patterns)

## Storage Components

### Disk

**Purpose**: Models storage device performance with realistic latency distributions for SSD and HDD profiles.

**Parameters**: None (uses predefined profiles)

**Methods**:
- `Read() Outcomes[Bool]` - Performs a disk read operation
- `Write() Outcomes[Bool]` - Performs a disk write operation

**Behavior**:
- SSD Profile (default): ~100μs latency with low variance
- HDD Profile: ~5ms latency with higher variance
- Models occasional slow operations (tail latency)

**Example**:
```sdl
component StorageService {
    uses disk Disk
    
    method SaveData() Bool {
        return self.disk.Write()
    }
}
```

### DiskWithContention

**Not available from SDL.** The runtime can build it, but `common.sdl` doesn't declare it, so a file can't import it, and it has no settable params. Use `NativeDisk` for disk I/O.

**Purpose**: Models disk I/O with queueing and contention under load.

### SortedFile

**Purpose**: Models sorted file storage with binary search capabilities. Ideal for modeling indexes and sorted data structures.

**Parameters**:
- `ArrivalRate Float` - Request arrival rate
- `NumRecords Int` - Number of records in the file
- `RecordSize Int` - Size of each record in bytes
- `PageSize Int` - I/O page size in bytes

**Methods**:
- `Find() Bool` - Binary search for a record
- `Scan() Bool` - Sequential scan through records
- `Delete() Bool` - Delete a record

**Performance Characteristics**:
- Find: O(log N) I/O operations
- Scan: O(N) I/O operations
- Delete: O(log N) for finding + rewrite cost

**Example**:
```sdl
component IndexedTable {
    uses index = SortedFile(
        NumRecords = 1000000,    // 1M records
        RecordSize = 100,        // 100 bytes per record
        PageSize = 4096          // 4KB pages
    )
    
    method LookupById() Bool {
        return self.index.Find()
    }
}
```

### HeapFile

**Not available from SDL.** The runtime can build it, but `common.sdl` doesn't declare it, so a file can't import it. Its Go struct has the fields `NumRecords`, `RecordSize`, `PageSize` and `MaxOutcomeLen`.

**Purpose**: Models unordered heap file storage, suited to append-only workloads and full table scans.

### LSMTree

**Purpose**: Models Log-Structured Merge tree storage. Optimized for write-heavy workloads.

**Methods**:
- `Read() Bool` - Read operation
- `Write() Bool` - Write operation

**Behavior**:
- Writes are always fast (append to memory)
- Reads may require checking multiple levels
- Models compaction overhead implicitly

**Example**:
```sdl
component TimeSeriesDB {
    uses storage LSMTree
    
    method IngestMetric() Bool {
        return self.storage.Write()  // Fast append
    }
}
```

## Caching Components

### Cache

**Purpose**: Generic caching layer with configurable hit rate. Models cache effectiveness without implementation details.

**Parameters**:
- `HitRate Float` - Cache hit probability (0.0 to 1.0)
- `MaxThroughput Float` - Maximum operations per second

**Methods**:
- `Read() Bool` - Cache read attempt
- `Write() Bool` - Cache write operation

**Behavior**:
- Returns success based on HitRate probability
- Models zero latency for hits (in-memory)
- Caller must handle misses

**Example**:
```sdl
component CachedService {
    uses cache = Cache(HitRate = 0.85)  // 85% hit rate
    uses db Database
    
    method GetData() Bool {
        let hit = self.cache.Read()
        if hit {
            return true
        }
        // Cache miss - go to database
        let data = self.db.Query()
        if data {
            self.cache.Write()
        }
        return data
    }
}
```

### CacheWithContention

**Not available from SDL.** The runtime doesn't register a native component by this name. `Cache` covers caching from SDL.

**Purpose**: A cache model with connection pool contention and service time.

## Index Components

### HashIndex

**Purpose**: Hash-based index structure with O(1) average case performance.

**Methods**:
- `Find() Bool` - Point lookup
- `Insert() Bool` - Insert new entry
- `Delete() Bool` - Remove entry

**Behavior**:
- Constant time operations (average case)
- No range query support
- Models hash collisions implicitly

**Example**:
```sdl
component UserLookupService {
    uses userIndex HashIndex
    
    method FindUserById() Bool {
        return self.userIndex.Find()
    }
}
```

### BTreeIndex (BTree)

**Purpose**: B-tree index for ordered data with range query support.

**Methods**:
- `Find() Bool` - Point lookup
- `Range() Bool` - Range scan
- `Insert() Bool` - Insert maintaining order
- `Delete() Bool` - Delete maintaining balance

**Behavior**:
- O(log N) operations
- Efficient range queries
- Models page-based I/O

**Example**:
```sdl
component TimeRangeQuery {
    uses timeIndex BTree
    
    method GetEventsInRange() Bool {
        return self.timeIndex.Range()
    }
}
```

### BitmapIndex

**Purpose**: Bitmap index for set operations and analytics queries.

**Methods**:
- `Find() Bool` - Lookup operation
- `Insert() Bool` - Add to bitmap
- `Delete() Bool` - Remove from bitmap
- `Update() Bool` - Update bitmap entry

**Behavior**:
- Efficient for low-cardinality columns
- Fast boolean operations (AND, OR)
- High compression ratio

**Example**:
```sdl
component AnalyticsEngine {
    uses categoryIndex BitmapIndex
    
    method FilterByCategory() Bool {
        return self.categoryIndex.Find()
    }
}
```

## Queue Components

### ResourcePool

**Purpose**: Models a pool of limited resources using M/M/c queueing theory. Essential for connection pools, thread pools, and resource management.

**Parameters**:
- `Size Int` - Number of resources in pool
- `ArrivalRate Float` - Request arrival rate
- `AvgHoldTime Duration` - Average time resource is held

**Methods**:
- `Acquire() Bool` - Try to acquire a resource

**Behavior**:
- Uses Erlang-C formula for wait times
- Models both acquisition success and wait time
- Returns false when pool exhausted

**Utilization Tracking**:
- Provides real-time utilization metrics
- Identifies bottlenecks when utilization > 80%

**Example**:
```sdl
component DatabaseService {
    uses connPool = ResourcePool(
        Size = 20,              // 20 connections
        ArrivalRate = 100.0,    // 100 requests/sec
        AvgHoldTime = 50ms      // 50ms per query
    )
    
    method ExecuteQuery() Bool {
        let conn = self.connPool.Acquire()
        if not conn {
            return false  // Pool exhausted
        }
        delay(50ms)  // Simulate query
        return true
    }
}
```

### MM1Queue

**Purpose**: Single-server queue (M/M/1) for modeling sequential processing.

**Methods**:
- `Enqueue() Bool` - Add item to queue
- `Dequeue() Bool` - Process item from queue

**Behavior**:
- Unlimited queue capacity
- FIFO processing
- Exponential service times

**Example**:
```sdl
component MessageProcessor {
    uses queue MM1Queue
    
    method ProcessMessage() Bool {
        return self.queue.Enqueue()
    }
}
```

### MMCKQueue

**Purpose**: Multi-server queue with capacity limit (M/M/c/K).

**Methods**:
- `Enqueue() Bool` - Add to queue (may reject)
- `Dequeue() Bool` - Process from queue

**Behavior**:
- Multiple parallel servers
- Finite queue capacity
- Rejects when full

**Example**:
```sdl
component LoadBalancer {
    uses servers MMCKQueue  // c servers, K capacity
    
    method HandleRequest() Bool {
        return self.servers.Enqueue()
    }
}
```

### Queue

**Not available from SDL.** The runtime doesn't register a native component by this name. Use `MM1Queue`, or `MMCKQueue` with `Servers` and `Capacity`.

**Purpose**: A generic queue with configurable servers and capacity.

## Network Components

### Link (NetworkLink)

**Purpose**: Models network connection with latency, jitter, and packet loss.

**Parameters**:
- `BaseLatency Duration` - Baseline network latency
- `MaxJitter Duration` - Maximum latency variation
- `PacketLossProb Float` - Packet loss probability (0.0-1.0)

**Methods**:
- `Transfer() Bool` - Transfer data over network

**Behavior**:
- Latency = BaseLatency + random(0, MaxJitter)
- Models packet loss probabilistically
- Suitable for WAN/Internet connections

**Example**:
```sdl
component CrossRegionService {
    uses wan = Link(
        BaseLatency = 50ms,      // Cross-region baseline
        MaxJitter = 10ms,        // ±10ms variation
        PacketLossProb = 0.001   // 0.1% packet loss
    )
    
    method RemoteCall() Bool {
        return self.wan.Transfer()
    }
}
```

## Batch Processing

### Batcher

**Purpose**: Models the wait for a batch to form. A batch closes at `BatchSize` items or after `Timeout`, whichever comes first.

**Parameters**:
- `BatchSize Int` - Most items in a batch
- `Timeout Float` - Longest a batch stays open
- `ArrivalRate Float` - Items per second. Flow analysis sets it.

**Methods**:
- `Wait() Bool` - Always true, after the item's wait for its batch

**Behavior**:
- At rate λ, a batch holds `min(BatchSize, max(1, λ * Timeout))` items on average.
- An item waits `min((BatchSize - 1) / 2λ, Timeout / 2)` on average. With no known rate, as under `sdl run` without flow analysis, it waits `Timeout / 2`.
- Batcher doesn't run the batch's work. The caller does that after `Wait()`, and flow analysis runs the rest of the block once per batch: at the incoming rate divided by the average batch size (#151).

**Example**:
```sdl
component Inference {
    uses batcher = Batcher(BatchSize = 16, Timeout = 20ms)
    uses gpus = ResourcePool(Size = 8, AvgHoldTime = 300ms)

    method Infer() Bool {
        self.batcher.Wait()           // every request waits for its batch
        let ok = self.gpus.Acquire()  // flow analysis counts one acquire per batch
        if not ok {
            return false
        }
        delay(300ms)
        return true
    }
}
```

`@patterns/compute.sdl` has `Batched`, which runs any `BatchTarget` once per batch, and `ModelServer`, which batches with `MaxBatch` and `BatchTimeout`.

## Usage Patterns

### Pattern 1: Service with Cache and Database

```sdl
component UserService {
    uses cache = Cache(HitRate = 0.8)
    uses db Database
    uses pool = ResourcePool(Size = 10, AvgHoldTime = 20ms)
    
    method GetUser() Bool {
        // Try cache first
        let cached = self.cache.Read()
        if cached {
            return true
        }
        
        // Get database connection
        let conn = self.pool.Acquire()
        if not conn {
            return false
        }
        
        // Query database
        let result = self.db.Query()
        if result {
            self.cache.Write()  // Update cache
        }
        
        return result
    }
}
```

### Pattern 2: Multi-Tier Storage

```sdl
component StorageHierarchy {
    uses memCache = Cache(HitRate = 0.7)
    uses diskCache = Cache(HitRate = 0.9)
    uses disk = NativeDisk()
    
    method Read() Bool {
        // L1: Memory cache
        if self.memCache.Read() {
            return true
        }
        
        // L2: Disk cache
        if self.diskCache.Read() {
            self.memCache.Write()
            return true
        }
        
        // L3: Persistent storage
        self.disk.Read()
        self.diskCache.Write()
        self.memCache.Write()
        return true
    }
}
```

### Pattern 3: Load Balanced Service

```sdl
component LoadBalancedAPI {
    uses loadBalancer = MMCKQueue(Servers = 5, Capacity = 100, AvgServiceTime = 0.01)
    uses connPool = ResourcePool(Size = 50, AvgHoldTime = 10ms)
    
    method HandleRequest() Bool {
        // Load balancer queues request
        let queued = self.loadBalancer.Enqueue()
        if not queued {
            return false  // Rejected due to overload
        }
        
        // Get connection from pool
        let conn = self.connPool.Acquire()
        return conn
    }
}
```

## Best Practices

1. **Choose the Right Component**: 
   - Use Cache for simple hit/miss modeling
   - Use CacheWithContention for distributed caches
   - Use ResourcePool for connection pools

2. **Set Realistic Parameters**:
   - Base parameters on actual system measurements
   - Consider peak load scenarios
   - Account for network latencies

3. **Model Failure Modes**:
   - Set appropriate queue capacities
   - Model packet loss for network calls
   - Include timeout scenarios

4. **Compose Components**:
   - Build complex systems from simple components
   - Layer caches for realistic hierarchies
   - Chain queues for pipeline processing

5. **Monitor Utilization**:
   - ResourcePool and Queue components track utilization
   - High utilization (>80%) indicates bottlenecks
   - Use this data to identify scaling needs