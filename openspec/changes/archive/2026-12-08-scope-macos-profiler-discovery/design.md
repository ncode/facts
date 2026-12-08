## Context

The OS descriptor currently advertises four roots. Only its last three macOS collectors contribute to `system_profiler`. The `virtual` resolver independently reads the hardware report through the session cache.

## Goals

Remove profiler command latency from OS-only queries. Preserve full inventory, explicit profiler output, wildcard fallback, and joint requests that need hardware for virtualization.

## Decisions

Split assembly at the fact-root boundary using the existing descriptor table. Keep the OS, kernel and filesystem assembly together. Group the three profiler collectors in a descriptor adjacent to the OS descriptor and reuse their existing session accessors. Use the existing shared-probe classification to preserve disable semantics and cache sharing. Root selection continues to happen before assembly. This also covers a query containing an unrelated literal root without adding a CLI fast path.

## Risks and verification

A change in descriptor ownership could drop profiler output from full or mixed requests, or run the hardware command twice. Test with an injected Darwin host, count each report, and compare the emitted values with the corresponding full discovery values. Exercise a scoped read at the public library boundary. Compare eight fresh-process samples and eight scoped probe samples on the same macOS host. Treat full inventory and the version query as controls. Run the existing benchmark workloads on a native Linux host as a portability check.

## Measurements

On macOS/arm64 with Go 1.27.4, eight one-operation samples per revision (30cbff20 and bd1dd1b4, before the independent identity-query optimization on main) gave the following medians. The same harness built the binary once and started a fresh process for every timed CLI invocation.

| Workload | Before | After |
| --- | ---: | ---: |
| CLI version fact | 4.70 ms | 4.89 ms |
| CLI OS name | 262.72 ms | 16.27 ms |
| CLI full inventory | 405.5 ms | 399.0 ms |
| Scoped OS discovery in the engine | 281.71 ms | 12.69 ms |

The OS name query took 93.8% less wall time. All eight baseline samples invoked each of the three System Profiler commands once. All eight optimized samples omitted them. Benchstat found no significant difference for either control. Reproduce with `go test -p 1 -run '^$' -bench '^Benchmark(FactsProcess|NativeOSNameProbes)$' -benchtime=1x -count=8 ./cmd/facts ./internal/engine`.

On Linux/amd64 with Go 1.26.10, all 13 CLI, discovery, JSON formatting and snapshot benchmark cases completed six samples each. Fresh-process medians were 2.48 ms for the version query, 9.11 ms for OS name and 101.52 ms for full inventory. These are native Linux baselines.
