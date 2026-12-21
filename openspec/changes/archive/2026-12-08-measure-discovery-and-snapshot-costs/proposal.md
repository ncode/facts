## Why

A fresh CLI process, a first discovery and a read from an existing snapshot have different costs. The current CLI benchmarks use an in-process version query. The full-core benchmark shares one session across samples. Neither explains the observed cost of requesting `os.name` on a real host, and collection benchmarks end before the public snapshot read methods run.

## What Changes

Add repeatable measurements at the process, discovery and snapshot boundaries. Report the native commands used by scoped OS discovery and their cumulative elapsed time per operation. Document reproduction and interpretation with environment controls.

## Capabilities

### Modified Capabilities

- `go-port-completion-verification` defines representative discovery and snapshot workloads and the metrics each produces.

## Impact

Changes benchmark code and contributor guidance. The production library and CLI need no diagnostics flag or extra logging.
