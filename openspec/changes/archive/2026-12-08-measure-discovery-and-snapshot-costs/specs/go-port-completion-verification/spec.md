## ADDED Requirements

### Requirement: Measure CLI, discovery and snapshot workloads independently

The project SHALL provide repeatable measurements of fresh-process CLI latency, cold and prewarmed core discovery, command costs for scoped OS discovery and public snapshot reads.

#### Scenario: Native CLI invocation

- **WHEN** maintainers run the native CLI benchmark
- **THEN** each timed operation MUST launch the prebuilt CLI for a version fact, OS name or full JSON inventory with an empty config, external sources and persistent caching disabled
- **AND** the benchmark MUST distinguish all three workloads and reject a failed invocation

#### Scenario: Session state and scoped command measurements

- **WHEN** maintainers measure discovery
- **THEN** first-use operations MUST use new sessions and warm reads MUST start with a populated session
- **AND** scoped native OS name discovery MUST report per-command counts and elapsed time per operation without recording host values

#### Scenario: Public reads on a resolved inventory

- **WHEN** maintainers run the snapshot benchmarks
- **THEN** scalar and subtree lookup, whole-tree copying and typed decoding MUST exercise the public API on an already resolved snapshot
- **AND** each workload MUST report time and allocation metrics separately
