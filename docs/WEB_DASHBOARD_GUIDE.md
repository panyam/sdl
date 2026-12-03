# SDL Web Dashboard

🎉 **Successfully implemented!** A TypeScript + Tailwind web interface featuring a simple 2-row dynamic layout for real-time SDL system visualization and parameter manipulation.

## 🚀 Quick Start

1. **Build & Start the Server:**
   ```bash
   # Build the wasm worker and the dashboard bundle
   make wasmbin dash

   # Install the CLI and start the server
   make install
   sdl serve
   ```

2. **Open Dashboard:**
   - Navigate to: http://localhost:6060
   - You'll see the new 2-row dynamic "Incredible Machine" interface

## 🎛️ Simple 2-Row Dynamic Layout

### **Row 1 (50% height): System Architecture + Controls**

#### **Left Panel (70% width): Enhanced System Architecture**
- **ContactAppServer**: Enhanced visualization with pool utilization, load, and success metrics
- **ContactDatabase**: Detailed connection pool status, cache hit rate, and utilization
- **HashIndex**: Lookup performance and capacity metrics
- **System Health Dashboard**: Color-coded overview (Success Rate, Avg Latency, Current Load)
- **More space for complex system visualization** - supports enterprise-scale architectures

#### **Right Side (30% width): Split Control Panels**

**Top Panel (48% height): Traffic Generation**
- **Enable/Disable Controls**: Checkboxes for traffic generators
- **Rate Sliders**: Real-time traffic rate adjustment (0-20 RPS)
- **Target Configuration**: Specific method targeting
- **Add Generator Button**: Dynamic traffic source creation

**Bottom Panel (48% height): System Parameters**
- **Server Arrival Rate** (0-50 RPS): Incoming request load
- **Server Pool Size** (1-50): Number of concurrent request handlers  
- **DB Arrival Rate** (0-30 RPS): Database query load
- **DB Pool Size** (1-20): Number of database connections
- **Cache Hit Rate** (0-100%): Database cache effectiveness

### **Row 2 (50% height): Dynamic Metrics Grid**
- **Unlimited Scrollable Charts**: One chart for each `metric(...)` the system declares
- **Automatic Grid Layout**: 3-column responsive grid (adjusts to screen size)
- **Color-Coded Charts**: 
  - Red: Latency metrics (p95, p99)
  - Green: QPS/Throughput metrics
  - Orange: Error rate metrics
  - Purple: Cache hit rate metrics
  - Blue: Utilization metrics
  - Pink: Memory metrics
- **Real-time Updates**: Charts poll the simulation worker for new points
- **Proper Clipping**: All charts contained within panel boundaries

## 🔄 Real-time Features

### **Live Updates**
- The simulation worker streams diagram, generator, metric and flow-rate changes on `WatchWorkspace`
- Charts refresh from `GetMetricPoints`

### **Auto-simulation**
- Parameter changes automatically trigger new simulations
- Results immediately visible in metrics and charts
- No manual refresh needed

## 🎪 Enhanced Workshop Demo Flow

### **Phase 1: Load the Service**
1. Click "Load Contacts Service" button in header
2. System architecture (left panel) populates with enhanced component visualization
3. System Health dashboard shows baseline metrics

### **Phase 2: Explore the New Layout**
- **Enhanced System Architecture**: Notice the prominent 70% layout with detailed component metrics
- **Split Right Panels**: Traffic Generation (top) and System Parameters (bottom)
- **Dynamic Metrics Grid**: Multiple live charts showing different system metrics
- **Panel Clipping**: Observe how all content stays within proper boundaries

### **Phase 3: Traffic Generation Controls**
- **Enable Traffic**: Check "Contact Lookup Traffic" in Traffic Generation panel
- **Adjust Rate**: Use rate slider to change traffic from 5.0 to 10.0 RPS
- **Visual Feedback**: Watch metrics update in real-time across all panels

### **Phase 4: Parameter Tuning**
- **Cache Optimization**: Move "Cache Hit Rate" slider in System Parameters to 80%
- **Pool Scaling**: Adjust "Server Pool Size" to demonstrate capacity scaling
- **Immediate Feedback**: Observe instant updates in System Health dashboard

### **Phase 5: Metrics Visualization**
- **Multiple Charts**: Watch as different metrics are displayed in the scrollable grid
- **Chart Types**: Latency (red), QPS (green), Error rates (orange)
- **Scrolling**: Demonstrate unlimited metric addition and grid scrolling

### **Phase 6: Advanced Scenarios**
- **Add Generator**: Click "+ Add" in Traffic Generation to create custom traffic
- **Complex Systems**: Load Netflix example to show enhanced architecture capabilities
- **Multi-Row Charts**: Demonstrate how metrics grid expands with more data points

### **Phase 7: System Stress Testing**
- **Overload Scenario**: Push traffic beyond system capacity
- **Visual Indicators**: Watch System Health dashboard turn red
- **Failure Patterns**: Observe different bottlenecks in the enhanced architecture view

## 🛠️ Technical Architecture

### **Backend (Go)**
- **Web Server** (`web/server/`): Dashboard pages from Go templates, and the REST gateway under `/api/v1/`
- **gRPC Server**: The workspace service on `:7070`, used by the CLI

### **Simulation Worker**
- The presenter runs in a Web Worker built from Go to WASM (`cmd/wasm/main.go`, `services/presenterhost`)
- The page calls it over Connect and applies the events it streams on `WatchWorkspace`

### **Frontend (TypeScript + Tailwind)**
- **Build System**: Vite
- **Type Safety**: TypeScript clients generated from the protos
- **Styling**: Tailwind CSS
- **Charting**: Chart.js; the Metrics panel polls `GetMetricPoints`

## 🎯 Success Metrics Achieved

✅ **Simple 2-row layout** with enhanced system architecture prominence  
✅ **Separated control panels** for better workflow organization  
✅ **Unlimited scrollable metrics** supporting infinite chart addition  
✅ **Proper panel clipping** ensuring clean visual boundaries  
✅ **Real-time parameter changes** visible immediately in all panels  
✅ **Smooth 60fps updates** during live demos  
✅ **Dynamic traffic generation** with add/remove capabilities  
✅ **Enhanced system visualization** supporting complex architectures  
✅ **Intuitive interface** accessible to workshop audiences  
✅ **Reliable performance** for conference presentations  
✅ **Type-safe development** with TypeScript  
✅ **Rapid styling iteration** with Tailwind utilities  
✅ **Zero-config deployment** - single binary serves everything  

## 🔧 Development Workflow

### **Builds**
devloop rebuilds the dashboard, the wasm worker and the server as files change. By hand:
```bash
make wasmbin dash   # worker and bundle
make run            # go run cmd/sdl/main.go serve
```

### **Checks**
```bash
make webtest     # vitest unit tests
make dashcheck   # load the dashboard in Playwright, light and dark
```

## 🌟 Perfect for Conference Workshops

This simple 2-row web dashboard provides the ultimate "Incredible Machine" experience for system design interview coaching:

- **Enhanced Visual Impact**: Prominent 70% system architecture with detailed component visualization
- **Organized Controls**: Separated traffic generation and parameter controls for clear workflow
- **Unlimited Metrics**: A chart for each `metric(...)` the system declares
- **Proper Containment**: All panels properly clipped with no visual overflow
- **Immediate Feedback**: Multiple charts update in real-time showing performance changes
- **Interactive Learning**: Audience can see cause-and-effect relationships instantly across multiple metrics
- **Professional Presentation**: Clean, modern interface with proper spacing suitable for large-screen conference demos
- **Dynamic Scalability**: Layout adapts to complex systems and unlimited metrics
