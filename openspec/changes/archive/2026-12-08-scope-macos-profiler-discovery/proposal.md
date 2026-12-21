## Why

Requesting `os.name` on macOS launches three System Profiler commands for hardware, software and Ethernet details. Their results belong to a different fact root. Earlier native measurements attributed most of the scoped discovery latency to these commands.

## What Changes

Give `system_profiler` its own entry in core query planning. Resolve it for an explicit profiler root or full discovery. Keep the hardware probe available as an independent dependency of virtualization.

## Capabilities

### Modified Capabilities

- `facts-library-api` specifies which profiler probes scoped macOS discoveries need. The same engine serves the CLI.

## Impact

Affects the internal core descriptor table, macOS assembly and regression coverage. Existing fact names, values, group membership and output formats retain their contracts.
