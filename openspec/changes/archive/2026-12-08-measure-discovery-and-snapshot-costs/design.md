## Context

The existing fixture compares scoped and full discovery under controlled inputs. Native CLI timing includes startup, host I/O, resolution, projection and encoding. A library caller can reuse a snapshot and pay only lookup, copying or typed decoding costs.

## Goals

Make the boundaries measurable independently. Permit repeated runs on native hosts and compare equivalent workloads on the same host and Go version. Treat native measurements as observations without a universal latency threshold.

## Decisions

- Build the real CLI once before timing. Execute a fresh child for each version, OS name or full JSON inventory sample. Use an empty configuration, disable external sources and persistent caching, isolate fact-specific environment overrides and discard inventory output. Check child exit status.
- Split first-use and prewarmed core resolution. Create a fresh session per cold operation and explicitly prime the warm session outside timing. A new session resets application memoization while OS caches may stay warm.
- Instrument the existing host seam in benchmark code for the scoped OS workload. Report command invocations per operation and cumulative command wall time per operation, including the kernel release probe when used. Identify commands without publishing their arguments, output or host identifiers. Filesystem work and other uninstrumented work remain part of the total elapsed time.
- Resolve a fixed nested inventory once for public snapshot benchmarks. Measure a scalar lookup, a copied subtree, a copied tree and typed decoding of the same subtree. Check representative values and report bytes and allocations per operation. Attribute process timing to the child workload and keep parent allocation counters separate.

## Risks and verification

Startup and probes vary with load and host configuration. Run packages serially during measurement, inspect repeated samples, and record platform and toolchain. Check that the real query resolves and avoid emitting host inventories in benchmark logs. Keep probe instrumentation out of production and compare instrumented timings separately from whole-process results.

## Initial observations

Six macOS/arm64 samples on Go 1.27.4 measured a median of 862 ms for a fresh `os.name` CLI process. In the separate scoped discovery benchmark, the hardware, software and Ethernet requests to `system_profiler` each ran once per operation, with medians of 277, 276 and 237 ms respectively. The instrumented total was 846 ms. These are elapsed times on one host. The version, OS name and full inventory workloads should be compared independently across future revisions.

On the synthetic 64-record snapshot, scalar lookup allocated 144 bytes/op, subtree lookup 46.4 KiB/op, whole-tree copying 47.1 KiB/op and typed subtree decoding 84.6 KiB/op on that toolchain.

On a Linux/arm64 guest with Go 1.26.5, six samples gave fresh CLI medians of 3.44 ms for the version fact, 16.0 ms for OS name and 176 ms for full inventory. The scoped OS benchmark measured 10.0 ms, including one 8.79 ms `lsb_release` call per operation. Differences in platform, host and Go version make each series a separate baseline.
