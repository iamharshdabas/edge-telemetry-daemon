# Zero-Allocation Edge Telemetry Daemon

A high-throughput, zero-allocation UDP telemetry ingestion engine written in Go.

The project focus is simple: capture high-frequency hardware sensor arrays (1000Hz+) on low-power edge devices and flush them to disk without ever triggering the Go Garbage Collector (GC).

## Motivation & Problem Solved

When processing shooting hardware metrics and micro-movements at 1000Hz on constrained edge devices, traditional databases introduce too much overhead. Standard telemetry ingestion often suffers from memory fragmentation and unpredictable Garbage Collection pauses. When the GC stops the world on an edge device, the OS UDP receive buffer overflows, and critical sensor packets are permanently dropped.

This daemon solves that by bypassing the heap. It uses pre-allocated memory pools and strict binary appending to guarantee absolute continuous uptime, operating as a localized "server per user."

## What this project does

- Listens for high-frequency UDP telemetry traffic.
- Eliminates dynamic memory allocation using `sync.Pool` for byte buffers.
- Rejects stale/out-of-order packets via monotonic timestamp tracking.
- Flushes data strictly as a continuous Write-Ahead Log (Binary Append) to bypass indexing overhead during ingestion.
- Provides a standalone sequential Verification CLI to assert data integrity, bounding, and time-monotonicity without loading the file into heap memory.

## Main goal

Optimize for infinite ingestion uptime with a zero-allocation hot path and microsecond latency on constrained hardware.

## Out of scope (for now)

This repository intentionally skips traditional database features to prioritize the ingestion bottleneck.

Features considered out of scope for this daemon:

- **Query Parsing (SQL/PromQL):** Designed for write-heavy edge workloads, not complex read analytics.
- **Dynamic Compaction / Time-bucketing:** Data is appended raw.
- **Network Retries:** UDP is utilized as "fire-and-forget" to prevent sender-side blocking.

## Setup & Run Locally

1. **Clone and tidy:**

```bash
go mod tidy
```

1. **Start the Ingestion Server:**

```bash
go run cmd/server/main.go
```

1. **Run the Hardware Simulator (Client):**
   In a separate terminal, simulate 1000Hz hardware metrics:

```bash
go run cmd/client/main.go
```

1. **Verify Data Integrity:**
   Once stopped, run the inspection tool to prove structural alignment and bounds:

```bash
go run cmd/verify/main.go
```

## Performance & Benchmark Results

Measured on: Linux (amd64), AMD Ryzen 5 5600H
Date: 2026-05-11

### 24-Hour Stress Autopsy

Tested over a continuous 24-hour network barrage, proving the zero-allocation architecture holds up under sustained load:

```text
=======================================
       PERFORMANCE AUTOPSY REPORT
=======================================
[EXECUTION METRICS]
Total Run Time       : 24h0m0.001219672s
Total Rows Saved     : 81368675

[DATA INGESTION]
Packets Received     : 16273735
Bytes Received       : 1627373500 (1551.98 MB)

[DISK STORAGE]
Packets Written      : 16273735
Bytes Written        : 1627373500 (1551.98 MB)

[PIPELINE INTEGRITY]
Internal Drops       : 0 (Perfect Transfer)

Heap Objects (Total) : 920 (Expect < 500 from startup)
Live Heap RAM        : 646.02 KB

[GARBAGE COLLECTION & MEMORY]
Total GC Cycles Run  : 0
>> RESULT: ZERO-ALLOCATION ACHIEVED <<
=======================================
```

### Disk Writer Benchmark

Benchmark command used to measure the `bufio` disk-flush pipeline:

```bash
go test -bench=. -benchmem ./internal/writer
```

Observed benchmark output:

```text
goos: linux
goarch: amd64
pkg: github.com/iamharshdabas/edge-telemetry-daemon/internal/writer
cpu: AMD Ryzen 5 5600H with Radeon Graphics
BenchmarkDiskWriter-12      7592066        166.5 ns/op  600.45 MB/s        0 B/op        0 allocs/op
PASS
ok   github.com/iamharshdabas/edge-telemetry-daemon/internal/writer 1.448s
```

## How the Architecture Works

```mermaid
flowchart TD
A[Hardware Sensors] -->|UDP Packets 1000Hz| B[OS UDP Read Buffer]
B --> C[reader.UDPReader]

subgraph memory_bounded_zone["Memory Bounded Zone"]
C -->|Acquires byte buffer pointer| D[sync Pool]
C -->|Verifies Monotonic Time| E{Is Packet New?}
E -->|Yes| F[packetBuffer Channel]
E -->|No| G[Drop & Return to Pool]
end

F --> H[writer.DiskWriter]
H --> I[bufio.Writer 32KB]
I -->|Periodic Flush| J[(data.bin Binary Append)]
H -->|Releases| D
```

## What's Next: The Read Path

Currently, this project successfully solves the **Ingestion and Storage** phases.

The next architectural evolution is to implement the **Query Engine**. Raw binary appending is optimal for zero-allocation writes, but to query telemetry data efficiently, the underlying storage format will need to be adapted to support chunking, time-bucketing, and indexing without compromising the existing high-speed ingestion pipeline.
