## 1. Pin query behavior

- [x] 1.1 Reproduce the extra calls with a Darwin fixture. Cover scoped OS, virtualization, explicit profiler and conservative discovery.
- [x] 1.2 Compare the public scoped OS name with full discovery and capture the macOS baseline.

## 2. Scope the probes and verify

- [x] 2.1 Move profiler assembly to its own descriptor and update the changelog.
- [x] 2.2 Verify output, probe counts, and before/after latency. Run the Linux benchmark suite, repository checks, and review the final diff.
